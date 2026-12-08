package engine

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/imroc/req/v3"
)

type hlsKey struct {
	Bytes []byte
	IVHex string
}

type byteRange struct {
	Start int64
	End   int64
}

type hlsSegment struct {
	Index     int
	Seq       uint64
	URL       string
	Key       *hlsKey
	ByteRange *byteRange
}

var attrRe = regexp.MustCompile(`([A-Z0-9-]+)=(?:"([^"]*)"|([^,]*))`)

func parseAttrs(s string) map[string]string {
	out := make(map[string]string)
	for _, m := range attrRe.FindAllStringSubmatch(s, -1) {
		val := m[2]
		if val == "" {
			val = m[3]
		}
		out[strings.ToUpper(m[1])] = val
	}
	return out
}

func resolveURL(baseStr, rel string) (string, error) {
	base, err := url.Parse(baseStr)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(rel))
	if err != nil {
		return "", err
	}
	return base.ResolveReference(u).String(), nil
}

func cloneWithoutKey(m map[string]string, dropLower string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		if strings.ToLower(k) == dropLower {
			continue
		}
		out[k] = v
	}
	return out
}

func fetchHLSBytes(ctx context.Context, client *req.Client, targetURL string, baseHeaders map[string]string, br *byteRange) ([]byte, int, error) {
	const maxRetries = 5
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt < maxRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}

		hdrs := make(map[string]string, len(baseHeaders)+4)
		for k, v := range baseHeaders {
			hdrs[k] = v
		}
		hdrs["Accept"] = "*/*"
		hdrs["Sec-Fetch-Dest"] = "empty"
		hdrs["Sec-Fetch-Mode"] = "cors"
		if br != nil {
			hdrs["Range"] = fmt.Sprintf("bytes=%d-%d", br.Start, br.End)
		}

		resp, err := client.R().
			SetContext(ctx).
			SetHeaders(hdrs).
			Get(targetURL)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
			continue
		}

		lastStatus = resp.StatusCode
		if resp.StatusCode >= 400 {
			code := resp.StatusCode
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d from HLS server", code)
			if code == 401 || code == 403 || code == 404 || code == 410 {
				return nil, code, lastErr
			}
			backoff := time.Duration(attempt+1) * 500 * time.Millisecond
			if code == 429 || code == 503 {
				backoff = time.Duration(attempt+1) * 1200 * time.Millisecond
			}
			time.Sleep(backoff)
			continue
		}

		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
			continue
		}

		if clStr := resp.Header.Get("Content-Length"); clStr != "" {
			if cl, err := strconv.Atoi(clStr); err == nil && cl > 0 && len(data) < cl {
				lastErr = fmt.Errorf("truncated response (%d/%d bytes)", len(data), cl)
				time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
				continue
			}
		}

		if len(data) == 0 {
			lastErr = fmt.Errorf("empty response body")
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
			continue
		}

		return data, resp.StatusCode, nil
	}
	return nil, lastStatus, lastErr
}

// fetchPlaylistAdaptive tries the exact browser headers first (required by token-bound hosts
// like LuluVideo/LuluStream), then falls back cleanly if a CDN rejects User-Agent or Origin.
func fetchPlaylistAdaptive(ctx context.Context, client *req.Client, targetURL string, rawHeaders map[string]string) ([]byte, map[string]string, error) {
	candidates := []map[string]string{
		CleanHeaders(rawHeaders),
		CleanHeadersNoUA(rawHeaders),
		cloneWithoutKey(CleanHeaders(rawHeaders), "origin"),
	}
	var lastErr error
	for _, hdrs := range candidates {
		data, status, err := fetchHLSBytes(ctx, client, targetURL, hdrs, nil)
		if err == nil {
			return data, hdrs, nil
		}
		lastErr = err
		if status != 403 && status != 401 {
			break
		}
	}
	return nil, CleanHeaders(rawHeaders), lastErr
}

func decryptAES128(data []byte, key *hlsKey, seq uint64) ([]byte, error) {
	// Plaintext MPEG-TS sync-byte fallback (0x47 at byte 0 and byte 188)
	if len(data) >= 189 && data[0] == 0x47 && data[188] == 0x47 {
		return data, nil
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("encrypted segment length %d not a multiple of 16", len(data))
	}

	block, err := aes.NewCipher(key.Bytes)
	if err != nil {
		return nil, err
	}

	iv := make([]byte, 16)
	if key.IVHex != "" {
		clean := strings.TrimPrefix(strings.TrimPrefix(key.IVHex, "0x"), "0X")
		if len(clean) < 32 {
			clean = strings.Repeat("0", 32-len(clean)) + clean
		}
		decoded, err := hex.DecodeString(clean[:32])
		if err != nil {
			return nil, err
		}
		copy(iv, decoded)
	} else {
		binary.BigEndian.PutUint64(iv[8:], seq)
	}

	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, data)

	// Strip PKCS#7 padding if valid
	if len(plain) > 0 {
		pad := int(plain[len(plain)-1])
		if pad > 0 && pad <= aes.BlockSize && pad <= len(plain) {
			valid := true
			for i := len(plain) - pad; i < len(plain); i++ {
				if int(plain[i]) != pad {
					valid = false
					break
				}
			}
			if valid {
				plain = plain[:len(plain)-pad]
			}
		}
	}
	return plain, nil
}

// DownloadHLS downloads an HLS (.m3u8) stream concurrently using isolated per-worker
// Firefox-impersonating TCP sockets, adaptive header negotiation, hardware-accelerated
// AES-128 decryption, and FFmpeg remuxing.
func DownloadHLS(
	ctx context.Context,
	playlistURL string,
	destPath string,
	headers map[string]string,
	workers int,
	ffmpegPath string,
	onProgress func(progressPct float64, downloaded int64, speed float64, msg string),
) error {
	if workers < 1 {
		workers = 6
	}

	probeClient := NewProbeClient()
	defer probeClient.Transport.CloseIdleConnections()

	onProgress(0, 0, 0, "Fetching HLS playlist...")
	rawPlaylist, baseHeaders, err := fetchPlaylistAdaptive(ctx, probeClient, playlistURL, headers)
	if err != nil {
		return fmt.Errorf("playlist fetch failed: %w", err)
	}
	text := string(rawPlaylist)

	if strings.Contains(text, "#EXT-X-STREAM-INF") {
		lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		bestBW := -1
		bestVariant := ""
		for i := 0; i < len(lines); i++ {
			line := strings.TrimSpace(lines[i])
			if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
				attrs := parseAttrs(strings.TrimPrefix(line, "#EXT-X-STREAM-INF:"))
				bw, _ := strconv.Atoi(attrs["BANDWIDTH"])
				j := i + 1
				for j < len(lines) && (strings.TrimSpace(lines[j]) == "" || strings.HasPrefix(strings.TrimSpace(lines[j]), "#")) {
					j++
				}
				if j < len(lines) && bw >= bestBW {
					bestBW = bw
					if u, err := resolveURL(playlistURL, lines[j]); err == nil {
						bestVariant = u
					}
				}
			}
		}
		if bestVariant != "" {
			playlistURL = bestVariant
			rawPlaylist, _, err = fetchHLSBytes(ctx, probeClient, playlistURL, baseHeaders, nil)
			if err != nil {
				return fmt.Errorf("variant playlist fetch failed: %w", err)
			}
			text = string(rawPlaylist)
		}
	}

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var mediaSeq uint64
	var currentKey *hlsKey
	var initSegment []byte
	var hasInitMap bool
	var pendingBR *byteRange
	var lastBREnd int64
	keyCache := make(map[string][]byte)
	var segments []hlsSegment

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:") {
			v, _ := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-MEDIA-SEQUENCE:")), 10, 64)
			mediaSeq = v
		} else if strings.HasPrefix(line, "#EXT-X-KEY:") {
			attrs := parseAttrs(strings.TrimPrefix(line, "#EXT-X-KEY:"))
			method := strings.ToUpper(attrs["METHOD"])
			switch method {
			case "", "NONE":
				currentKey = nil
			case "AES-128":
				keyURL, err := resolveURL(playlistURL, attrs["URI"])
				if err != nil {
					return err
				}
				kb, ok := keyCache[keyURL]
				if !ok {
					kb, _, err = fetchHLSBytes(ctx, probeClient, keyURL, baseHeaders, nil)
					if err != nil {
						return fmt.Errorf("AES key fetch failed: %w", err)
					}
					keyCache[keyURL] = kb
				}
				currentKey = &hlsKey{Bytes: kb, IVHex: attrs["IV"]}
			default:
				return fmt.Errorf("unsupported encryption method: %s", method)
			}
		} else if strings.HasPrefix(line, "#EXT-X-MAP:") {
			attrs := parseAttrs(strings.TrimPrefix(line, "#EXT-X-MAP:"))
			if attrs["URI"] != "" {
				mapURL, err := resolveURL(playlistURL, attrs["URI"])
				if err != nil {
					return err
				}
				var mapBR *byteRange
				if brVal := attrs["BYTERANGE"]; brVal != "" {
					parts := strings.Split(brVal, "@")
					length, _ := strconv.ParseInt(parts[0], 10, 64)
					var start int64
					if len(parts) > 1 {
						start, _ = strconv.ParseInt(parts[1], 10, 64)
					}
					mapBR = &byteRange{Start: start, End: start + length - 1}
				}
				initSegment, _, err = fetchHLSBytes(ctx, probeClient, mapURL, baseHeaders, mapBR)
				if err != nil {
					return fmt.Errorf("init map fetch failed: %w", err)
				}
				hasInitMap = true
			}
		} else if strings.HasPrefix(line, "#EXT-X-BYTERANGE:") {
			brVal := strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-BYTERANGE:"))
			parts := strings.Split(brVal, "@")
			length, _ := strconv.ParseInt(parts[0], 10, 64)
			start := lastBREnd
			if len(parts) > 1 {
				start, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			pendingBR = &byteRange{Start: start, End: start + length - 1}
			lastBREnd = start + length
		} else if !strings.HasPrefix(line, "#") {
			segURL, err := resolveURL(playlistURL, line)
			if err != nil {
				return err
			}
			segments = append(segments, hlsSegment{
				Index:     len(segments),
				Seq:       mediaSeq + uint64(len(segments)),
				URL:       segURL,
				Key:       currentKey,
				ByteRange: pendingBR,
			})
			pendingBR = nil
		}
	}

	if len(segments) == 0 {
		return fmt.Errorf("no segments found in HLS playlist")
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp(filepath.Dir(destPath), "velt_hls_*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	dlCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	segJobs := make(chan hlsSegment, len(segments))
	for _, s := range segments {
		segJobs <- s
	}
	close(segJobs)

	var completedCount atomic.Int64
	var totalBytes atomic.Int64
	var recycleDisabled atomic.Bool
	var firstErr error
	var errOnce sync.Once
	setErr := func(e error) {
		errOnce.Do(func() {
			firstErr = e
			cancel()
		})
	}

	// Real-time smoothed speed ticker (replaces stale cumulative average)
	doneProgress := make(chan struct{})
	go func() {
		ticker := time.NewTicker(300 * time.Millisecond)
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
				cur := totalBytes.Load()
				done := completedCount.Load()
				dt := now.Sub(lastTime).Seconds()
				if dt > 0 {
					instant := float64(cur-lastBytes) / dt
					if smoothedSpeed == 0 {
						smoothedSpeed = instant
					} else {
						smoothedSpeed = 0.6*smoothedSpeed + 0.4*instant
					}
				}
				pct := (float64(done) / float64(len(segments))) * 95.0
				onProgress(pct, cur, smoothedSpeed, fmt.Sprintf("Segment %d / %d (%d sockets)", done, len(segments), workers))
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

			// Each HLS worker owns its own isolated transport & TCP socket so HTTP/2
			// doesn't funnel all segment workers onto one throttled connection.
			workerClient := NewIsolatedWorkerClient(30 * time.Second)
			defer func() {
				if workerClient != nil {
					workerClient.Transport.CloseIdleConnections()
				}
			}()

			for seg := range segJobs {
				if dlCtx.Err() != nil {
					return
				}

				segStart := time.Now()
				var decrypted []byte
				var segErr error
				for attempt := 0; attempt < 5; attempt++ {
					raw, status, err := fetchHLSBytes(dlCtx, workerClient, seg.URL, baseHeaders, seg.ByteRange)
					if err != nil {
						if status == 401 || status == 403 || status == 429 || status == 503 {
							recycleDisabled.Store(true)
						}
						segErr = err
						continue
					}
					if seg.Key != nil {
						dec, dErr := decryptAES128(raw, seg.Key, seg.Seq)
						if dErr != nil {
							segErr = dErr
							time.Sleep(time.Duration(attempt+1) * 400 * time.Millisecond)
							continue
						}
						decrypted = dec
					} else {
						decrypted = raw
					}
					segErr = nil
					break
				}

				if segErr != nil {
					setErr(fmt.Errorf("segment %d failed: %w", seg.Index, segErr))
					return
				}

				segFile := filepath.Join(tmpDir, fmt.Sprintf("seg_%06d.bin", seg.Index))
				if err := os.WriteFile(segFile, decrypted, 0o644); err != nil {
					setErr(err)
					return
				}

				completedCount.Add(1)
				totalBytes.Add(int64(len(decrypted)))

				// Recycle throttled socket if a segment took >2.5s at <300 KB/s
				elapsed := time.Since(segStart).Seconds()
				if !recycleDisabled.Load() && elapsed >= 2.5 && len(decrypted) > 0 {
					if float64(len(decrypted))/elapsed < 300*1024 {
						workerClient.Transport.CloseIdleConnections()
						workerClient = NewIsolatedWorkerClient(30 * time.Second)
					}
				}
			}
		}()
	}

	wg.Wait()
	close(doneProgress)

	if firstErr != nil {
		return firstErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	onProgress(96, totalBytes.Load(), 0, "Remuxing to MP4...")
	rawOutPath := filepath.Join(tmpDir, "combined.ts")
	if hasInitMap {
		rawOutPath = filepath.Join(tmpDir, "combined.mp4")
	}

	outFile, err := os.Create(rawOutPath)
	if err != nil {
		return err
	}
	if len(initSegment) > 0 {
		if _, err := outFile.Write(initSegment); err != nil {
			outFile.Close()
			return err
		}
	}
	for i := 0; i < len(segments); i++ {
		segFile := filepath.Join(tmpDir, fmt.Sprintf("seg_%06d.bin", i))
		b, err := os.ReadFile(segFile)
		if err != nil {
			outFile.Close()
			return err
		}
		if _, err := outFile.Write(b); err != nil {
			outFile.Close()
			return err
		}
	}
	if err := outFile.Close(); err != nil {
		return err
	}

	if ffmpegPath != "" {
		args := []string{"-y", "-i", rawOutPath, "-c", "copy", "-movflags", "+faststart", destPath}
		cmd := exec.CommandContext(ctx, ffmpegPath, args...)
		hideCmdWindow(cmd)
		if err := cmd.Run(); err == nil {
			onProgress(100, totalBytes.Load(), 0, "Completed")
			return nil
		}
	}

	if err := os.Rename(rawOutPath, destPath); err != nil {
		return err
	}
	onProgress(100, totalBytes.Load(), 0, "Completed")
	return nil
}
