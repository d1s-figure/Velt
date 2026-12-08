package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

var contentRangeTotalRe = regexp.MustCompile(`/(\d+)\s*$`)

const (
	// Dynamic chunk bounds: 4 MB keeps each range request inside typical CDN initial burst windows
	// while enabling automatic work-stealing so fast workers never sit idle waiting on slow ones.
	dynamicChunkBytes = 4 * 1024 * 1024
	minChunkBytes     = 1 * 1024 * 1024

	// If a chunk averages below this speed over >2.5s, recycle the worker's TCP socket
	// before the next chunk to catch a fresh server burst window (auto-disabled on 401/403/429/503).
	slowSocketThresholdBps = 512 * 1024 // 512 KB/s
)

type probeResult struct {
	TotalSize      int64
	SupportsRanges bool
	ContentType    string
	WinningHeaders map[string]string
}

type chunkRange struct {
	Start int64
	End   int64
}

func tryProbeOnce(ctx context.Context, targetURL string, baseMediaHeaders map[string]string) (*probeResult, int, error) {
	client := NewProbeClient()
	defer client.Transport.CloseIdleConnections()

	reqHeaders := make(map[string]string, len(baseMediaHeaders)+1)
	for k, v := range baseMediaHeaders {
		reqHeaders[k] = v
	}
	reqHeaders["Range"] = "bytes=0-"

	resp, err := client.R().
		SetContext(ctx).
		SetHeaders(reqHeaders).
		Get(targetURL)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d from server", resp.StatusCode)
	}

	res := &probeResult{
		TotalSize:      -1,
		SupportsRanges: resp.StatusCode == 206,
		ContentType:    resp.Header.Get("Content-Type"),
		WinningHeaders: baseMediaHeaders,
	}

	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if m := contentRangeTotalRe.FindStringSubmatch(cr); len(m) == 2 {
			if total, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				res.TotalSize = total
			}
		}
	}
	if res.TotalSize <= 0 {
		if cl := resp.Header.Get("Content-Length"); cl != "" {
			if total, err := strconv.ParseInt(cl, 10, 64); err == nil && (resp.StatusCode == 200 || resp.StatusCode == 206) {
				res.TotalSize = total
			}
		}
	}
	return res, resp.StatusCode, nil
}

func probeDirectURL(ctx context.Context, targetURL string, headers map[string]string) (*probeResult, error) {
	// Attempt 1: Real Firefox User-Agent + exact media headers
	res, status, err := tryProbeOnce(ctx, targetURL, MediaHeaders(headers, targetURL))
	if err == nil {
		return res, nil
	}
	// Adaptive fallback on 401/403: retry with ImpersonateFirefox's built-in User-Agent
	if status == 401 || status == 403 {
		res2, _, err2 := tryProbeOnce(ctx, targetURL, MediaHeadersNoUA(headers, targetURL))
		if err2 == nil {
			return res2, nil
		}
	}
	return nil, err
}

// DownloadDirect downloads a direct media URL using parallel byte-range workers (IDM-style)
// with isolated per-worker TCP sockets and dynamic work-stealing chunks when the server
// supports HTTP 206, falling back cleanly to single-stream download otherwise.
func DownloadDirect(
	ctx context.Context,
	targetURL string,
	destPath string,
	headers map[string]string,
	workers int,
	onProgress func(downloaded, total int64, speed float64, activeWorkers int),
) error {
	if workers < 1 {
		workers = 8
	}

	probe, err := probeDirectURL(ctx, targetURL, headers)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	partPath := destPath + ".part"

	if !probe.SupportsRanges || probe.TotalSize < 2*1024*1024 {
		return downloadSingleStream(ctx, targetURL, partPath, destPath, probe.WinningHeaders, probe.TotalSize, onProgress)
	}

	return downloadMultiStream(ctx, targetURL, partPath, destPath, probe.WinningHeaders, probe.TotalSize, workers, onProgress)
}

func downloadSingleStream(
	ctx context.Context,
	targetURL, partPath, destPath string,
	baseHeaders map[string]string,
	totalSize int64,
	onProgress func(downloaded, total int64, speed float64, activeWorkers int),
) error {
	client := NewIsolatedWorkerClient(0)
	defer client.Transport.CloseIdleConnections()

	reqHeaders := make(map[string]string, len(baseHeaders)+1)
	for k, v := range baseHeaders {
		reqHeaders[k] = v
	}
	reqHeaders["Range"] = "bytes=0-"

	resp, err := client.R().
		SetContext(ctx).
		SetHeaders(reqHeaders).
		Get(targetURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d from server", resp.StatusCode)
	}

	if totalSize <= 0 {
		if cl := resp.Header.Get("Content-Length"); cl != "" {
			if n, err := strconv.ParseInt(cl, 10, 64); err == nil {
				totalSize = n
			}
		}
	}

	f, err := os.Create(partPath)
	if err != nil {
		return err
	}

	buf := make([]byte, 128*1024)
	var downloaded int64
	lastTick := time.Now()
	var lastBytes int64
	smoothedSpeed := 0.0

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				f.Close()
				os.Remove(partPath)
				return wErr
			}
			downloaded += int64(n)
			now := time.Now()
			if now.Sub(lastTick) >= 250*time.Millisecond {
				dt := now.Sub(lastTick).Seconds()
				instant := float64(downloaded-lastBytes) / dt
				if smoothedSpeed == 0 {
					smoothedSpeed = instant
				} else {
					smoothedSpeed = 0.6*smoothedSpeed + 0.4*instant
				}
				onProgress(downloaded, totalSize, smoothedSpeed, 1)
				lastTick = now
				lastBytes = downloaded
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			f.Close()
			os.Remove(partPath)
			return readErr
		}
	}

	if err := f.Close(); err != nil {
		return err
	}
	onProgress(downloaded, downloaded, 0, 0)
	return os.Rename(partPath, destPath)
}

func buildDynamicChunks(totalSize int64, workers int) []chunkRange {
	chunkSize := int64(dynamicChunkBytes)
	// Ensure we have at least `workers` chunks even on smaller files (e.g. 8-20 MB)
	if perWorker := totalSize / int64(workers); perWorker < chunkSize {
		chunkSize = perWorker
	}
	if chunkSize < minChunkBytes {
		chunkSize = minChunkBytes
	}

	var chunks []chunkRange
	for start := int64(0); start < totalSize; start += chunkSize {
		end := start + chunkSize - 1
		if end >= totalSize {
			end = totalSize - 1
		}
		chunks = append(chunks, chunkRange{Start: start, End: end})
	}
	return chunks
}

func downloadMultiStream(
	ctx context.Context,
	targetURL, partPath, destPath string,
	baseHeaders map[string]string,
	totalSize int64,
	workers int,
	onProgress func(downloaded, total int64, speed float64, activeWorkers int),
) error {
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := f.Truncate(totalSize); err != nil {
		f.Close()
		os.Remove(partPath)
		return err
	}

	dlCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	chunks := buildDynamicChunks(totalSize, workers)
	if workers > len(chunks) {
		workers = len(chunks)
	}

	jobs := make(chan chunkRange, len(chunks))
	for _, c := range chunks {
		jobs <- c
	}
	close(jobs)

	var downloaded atomic.Int64
	var active atomic.Int32
	var recycleDisabled atomic.Bool
	var firstErr error
	var errOnce sync.Once
	setErr := func(e error) {
		errOnce.Do(func() {
			firstErr = e
			cancel()
		})
	}

	doneProgress := make(chan struct{})
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		lastBytes := int64(0)
		lastTime := time.Now()
		smoothedSpeed := 0.0
		for {
			select {
			case <-doneProgress:
				return
			case <-dlCtx.Done():
				return
			case now := <-ticker.C:
				cur := downloaded.Load()
				dt := now.Sub(lastTime).Seconds()
				if dt > 0 {
					instant := float64(cur-lastBytes) / dt
					if smoothedSpeed == 0 {
						smoothedSpeed = instant
					} else {
						smoothedSpeed = 0.6*smoothedSpeed + 0.4*instant
					}
				}
				onProgress(cur, totalSize, smoothedSpeed, int(active.Load()))
				lastBytes = cur
				lastTime = now
			}
		}
	}()

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			active.Add(1)
			defer active.Add(-1)

			// Each worker owns its own isolated transport & TCP socket so HTTP/2
			// cannot collapse all workers onto one server-throttled connection.
			client := NewIsolatedWorkerClient(0)
			defer func() {
				if client != nil {
					client.Transport.CloseIdleConnections()
				}
			}()

			buf := make([]byte, 128*1024)
			const maxRetries = 6

			for chunk := range jobs {
				if dlCtx.Err() != nil {
					return
				}

				offset := chunk.Start
				segEnd := chunk.End
				chunkStart := time.Now()
				var chunkBytes int64

				for attempt := 0; attempt < maxRetries; attempt++ {
					if dlCtx.Err() != nil {
						return
					}

					reqHeaders := make(map[string]string, len(baseHeaders)+1)
					for k, v := range baseHeaders {
						reqHeaders[k] = v
					}
					reqHeaders["Range"] = fmt.Sprintf("bytes=%d-%d", offset, segEnd)

					resp, err := client.R().
						SetContext(dlCtx).
						SetHeaders(reqHeaders).
						Get(targetURL)
					if err != nil {
						if attempt == maxRetries-1 {
							setErr(err)
							return
						}
						// Reset broken socket before retrying
						client.Transport.CloseIdleConnections()
						client = NewIsolatedWorkerClient(0)
						time.Sleep(time.Duration(attempt+1) * 600 * time.Millisecond)
						continue
					}

					if resp.StatusCode != 206 && resp.StatusCode != 200 {
						code := resp.StatusCode
						resp.Body.Close()
						// If a strict host rate-limits or rejects new sockets, stop recycling sockets
						if code == 401 || code == 403 || code == 429 || code == 503 {
							recycleDisabled.Store(true)
						}
						if attempt == maxRetries-1 {
							setErr(fmt.Errorf("chunk HTTP %d", code))
							return
						}
						backoff := time.Duration(attempt+1) * 700 * time.Millisecond
						if code == 429 || code == 503 {
							backoff = time.Duration(attempt+1) * 1500 * time.Millisecond
						}
						time.Sleep(backoff)
						continue
					}

					var readErr error
					for offset <= segEnd {
						n, rErr := resp.Body.Read(buf)
						if n > 0 {
							remaining := segEnd - offset + 1
							if int64(n) > remaining {
								n = int(remaining)
							}
							if _, wErr := f.WriteAt(buf[:n], offset); wErr != nil {
								resp.Body.Close()
								setErr(wErr)
								return
							}
							offset += int64(n)
							chunkBytes += int64(n)
							downloaded.Add(int64(n))
						}
						if rErr == io.EOF {
							break
						}
						if rErr != nil {
							readErr = rErr
							break
						}
					}
					resp.Body.Close()

					if offset > segEnd {
						break
					}
					if readErr != nil && attempt == maxRetries-1 {
						setErr(readErr)
						return
					}
					time.Sleep(time.Duration(attempt+1) * 600 * time.Millisecond)
				}

				if offset <= segEnd {
					setErr(fmt.Errorf("incomplete range download at byte %d/%d", offset, segEnd))
					return
				}

				// Burst-riding: if this socket was throttled after its initial burst,
				// open a fresh TCP socket for the next 4 MB chunk (unless server pushed back).
				elapsed := time.Since(chunkStart).Seconds()
				if !recycleDisabled.Load() && elapsed >= 2.5 && chunkBytes > 0 {
					chunkSpeed := float64(chunkBytes) / elapsed
					if chunkSpeed < slowSocketThresholdBps {
						client.Transport.CloseIdleConnections()
						client = NewIsolatedWorkerClient(0)
					}
				}
			}
		}()
	}

	wg.Wait()
	close(doneProgress)

	if err := f.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	if firstErr != nil {
		os.Remove(partPath)
		return firstErr
	}
	if ctx.Err() != nil {
		os.Remove(partPath)
		return ctx.Err()
	}

	onProgress(totalSize, totalSize, 0, 0)
	return os.Rename(partPath, destPath)
}
