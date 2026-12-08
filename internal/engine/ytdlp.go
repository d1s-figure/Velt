package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ytdlpProgress struct {
	Percent    float64
	Downloaded int64
	Total      int64
	Speed      float64
	ETA        int64
	Title      string
	Message    string
}

type ytdlpJSON struct {
	Title     string  `json:"title"`
	Thumbnail string  `json:"thumbnail"`
	Duration  float64 `json:"duration"`
	Uploader  string  `json:"uploader"`
	Formats   []struct {
		FormatID       string  `json:"format_id"`
		Height         int     `json:"height"`
		VCodec         string  `json:"vcodec"`
		ACodec         string  `json:"acodec"`
		Filesize       int64   `json:"filesize"`
		FilesizeApprox int64   `json:"filesize_approx"`
		TBR            float64 `json:"tbr"`
	} `json:"formats"`
}

var (
	mergerDestRe   = regexp.MustCompile(`\[Merger\]\s+Merging formats into "(.+)"`)
	extractDestRe  = regexp.MustCompile(`\[ExtractAudio\]\s+Destination:\s+(.+)`)
	downloadDestRe = regexp.MustCompile(`\[download\]\s+Destination:\s+(.+)`)
	alreadyDlRe    = regexp.MustCompile(`\[download\]\s+(.+)\s+has already been downloaded`)
)

func resolutionLabel(h int) string {
	switch {
	case h >= 4320:
		return fmt.Sprintf("8K (%dp)", h)
	case h >= 2160:
		return fmt.Sprintf("4K (%dp)", h)
	case h >= 1440:
		return fmt.Sprintf("2K (%dp)", h)
	default:
		return fmt.Sprintf("%dp", h)
	}
}

// ProbeYtDlpFormats inspects a URL with yt-dlp -J and returns exact available resolutions + sizes.
func ProbeYtDlpFormats(ctx context.Context, ytdlpPath, targetURL string) (*MediaProbe, error) {
	if ytdlpPath == "" {
		return nil, fmt.Errorf("yt-dlp.exe not found (place it in Velt's bin folder or PATH)")
	}

	cmd := exec.CommandContext(ctx, ytdlpPath, "-J", "--no-playlist", "--no-warnings", targetURL)
	hideCmdWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("could not fetch video info: %w", err)
	}

	var info ytdlpJSON
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("invalid metadata from yt-dlp: %w", err)
	}

	var bestAudioSize int64
	heightSize := make(map[int]int64)
	heightTBR := make(map[int]float64)

	for _, f := range info.Formats {
		sz := f.Filesize
		if sz <= 0 {
			sz = f.FilesizeApprox
		}
		if sz <= 0 && f.TBR > 0 && info.Duration > 0 {
			sz = int64((f.TBR * 1000 / 8) * info.Duration)
		}

		isVideo := f.VCodec != "" && f.VCodec != "none" && f.Height >= 144
		isAudioOnly := (f.VCodec == "" || f.VCodec == "none") && f.ACodec != "" && f.ACodec != "none"

		if isAudioOnly && sz > bestAudioSize {
			bestAudioSize = sz
		}
		if isVideo {
			if f.TBR >= heightTBR[f.Height] || sz > heightSize[f.Height] {
				heightTBR[f.Height] = f.TBR
				heightSize[f.Height] = sz
			}
		}
	}

	heights := make([]int, 0, len(heightSize))
	for h := range heightSize {
		heights = append(heights, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(heights)))

	options := make([]FormatOption, 0, len(heights)+1)
	for _, h := range heights {
		est := heightSize[h]
		if est > 0 && bestAudioSize > 0 {
			est += bestAudioSize
		}
		options = append(options, FormatOption{
			Label:     resolutionLabel(h),
			Height:    h,
			FormatID:  fmt.Sprintf("bv*[height=%d]+ba/b[height=%d]/bv*[height<=%d]+ba/best", h, h, h),
			SizeBytes: est,
			AudioOnly: false,
		})
	}

	if len(options) == 0 {
		options = append(options, FormatOption{
			Label:    "Best Video",
			Height:   0,
			FormatID: "bv*+ba/best",
		})
	}

	options = append(options, FormatOption{
		Label:     "Audio (MP3)",
		Height:    0,
		FormatID:  "bestaudio/best",
		SizeBytes: bestAudioSize,
		AudioOnly: true,
	})

	return &MediaProbe{
		URL:       targetURL,
		Title:     info.Title,
		Thumbnail: info.Thumbnail,
		Duration:  int64(info.Duration),
		Uploader:  info.Uploader,
		Formats:   options,
	}, nil
}

func parseOptFloat(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	if s == "" || s == "NA" || s == "None" {
		return -1
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return -1
	}
	return v
}

func parseOptInt64(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "NA" || s == "None" {
		return -1
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f)
	}
	return -1
}

func findNewestDownloadedFile(dir string, since time.Time) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var bestPath string
	var bestMod time.Time
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".part") || strings.HasSuffix(lower, ".ytdl") || strings.HasSuffix(lower, ".tmp") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(since) {
			continue
		}
		if bestPath == "" || info.ModTime().After(bestMod) {
			bestPath = filepath.Join(dir, name)
			bestMod = info.ModTime()
		}
	}
	return bestPath
}

// DownloadWithYtDlp runs yt-dlp with UTF-8 output, --print-to-file final path tracking,
// real-time structured progress, and filesystem fallback so the merged file size is always exact.
func DownloadWithYtDlp(
	ctx context.Context,
	ytdlpPath string,
	ffmpegPath string,
	targetURL string,
	saveDir string,
	audioOnly bool,
	quality string,
	formatID string,
	headers map[string]string,
	onProgress func(p ytdlpProgress),
) (string, error) {
	if ytdlpPath == "" {
		return "", fmt.Errorf("yt-dlp.exe not found (place it in Velt's bin folder or PATH)")
	}

	// Create and immediately close a temp file so Windows allows yt-dlp to write UTF-8 final filepath to it
	tmpFile, err := os.CreateTemp("", "velt_path_*.txt")
	var pathFile string
	if err == nil {
		pathFile = tmpFile.Name()
		tmpFile.Close()
		defer os.Remove(pathFile)
	}

	startTime := time.Now()
	outTemplate := filepath.Join(saveDir, "%(title).100s.%(ext)s")
	args := []string{
		"--progress",
		"--newline",
		"--no-playlist",
		"--progress-template", "download:VELT_PROG:%(progress._percent_str)s|%(progress.downloaded_bytes)s|%(progress.total_bytes)s|%(progress.total_bytes_estimate)s|%(progress.speed)s|%(progress.eta)s",
		"--print", "before_dl:VELT_TITLE:%(title)s",
		"-o", outTemplate,
	}
	if pathFile != "" {
		args = append(args, "--print-to-file", "after_move:%(filepath)s", pathFile)
	} else {
		args = append(args, "--print", "after_move:VELT_FINAL_PATH:%(filepath)s")
	}

	if ffmpegPath != "" {
		args = append(args, "--ffmpeg-location", filepath.Dir(ffmpegPath))
	}

	if audioOnly {
		args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "0")
	} else if formatID != "" {
		args = append(args, "-f", formatID, "--merge-output-format", "mp4")
	} else {
		switch quality {
		case "2160":
			args = append(args, "-f", "bv*[height<=2160]+ba/b[height<=2160]/best", "--merge-output-format", "mp4")
		case "1080":
			args = append(args, "-f", "bv*[height<=1080]+ba/b[height<=1080]/best", "--merge-output-format", "mp4")
		case "720":
			args = append(args, "-f", "bv*[height<=720]+ba/b[height<=720]/best", "--merge-output-format", "mp4")
		default:
			args = append(args, "-f", "bv*+ba/best", "--merge-output-format", "mp4")
		}
	}

	for k, v := range CleanHeaders(headers) {
		args = append(args, "--add-header", fmt.Sprintf("%s:%s", k, v))
	}
	args = append(args, targetURL)

	cmd := exec.CommandContext(ctx, ytdlpPath, args...)
	hideCmdWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return "", err
	}

	var finalPath string
	var fallbackDest string
	var lastLine string
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	for scanner.Scan() {
		raw := scanner.Text()
		for _, sub := range strings.Split(raw, "\r") {
			line := strings.TrimSpace(sub)
			if line == "" {
				continue
			}

			if idx := strings.Index(line, "VELT_FINAL_PATH:"); idx >= 0 {
				p := strings.Trim(strings.TrimSpace(line[idx+len("VELT_FINAL_PATH:"):]), `"`)
				if p != "" && p != "NA" {
					finalPath = p
				}
				continue
			}
			if idx := strings.Index(line, "VELT_TITLE:"); idx >= 0 {
				title := strings.TrimSpace(line[idx+len("VELT_TITLE:"):])
				if title != "" {
					onProgress(ytdlpProgress{Title: title, Message: "Downloading..."})
				}
				continue
			}
			if idx := strings.Index(line, "VELT_PROG:"); idx >= 0 {
				parts := strings.Split(line[idx+len("VELT_PROG:"):], "|")
				if len(parts) >= 6 {
					pct := parseOptFloat(parts[0])
					dl := parseOptInt64(parts[1])
					tot := parseOptInt64(parts[2])
					if tot <= 0 {
						tot = parseOptInt64(parts[3])
					}
					spd := parseOptFloat(parts[4])
					eta := parseOptInt64(parts[5])
					if pct < 0 {
						pct = 0
					}
					if spd < 0 {
						spd = 0
					}
					onProgress(ytdlpProgress{
						Percent:    pct,
						Downloaded: dl,
						Total:      tot,
						Speed:      spd,
						ETA:        eta,
						Message:    "Downloading...",
					})
				}
				continue
			}

			if m := mergerDestRe.FindStringSubmatch(line); len(m) == 2 {
				finalPath = strings.TrimSpace(m[1])
				onProgress(ytdlpProgress{Percent: 98, Message: "Merging audio & video..."})
				continue
			}
			if m := extractDestRe.FindStringSubmatch(line); len(m) == 2 {
				finalPath = strings.TrimSpace(m[1])
				onProgress(ytdlpProgress{Percent: 98, Message: "Extracting MP3 audio..."})
				continue
			}
			if m := alreadyDlRe.FindStringSubmatch(line); len(m) == 2 {
				fallbackDest = strings.TrimSpace(m[1])
			} else if m := downloadDestRe.FindStringSubmatch(line); len(m) == 2 {
				fallbackDest = strings.TrimSpace(m[1])
			}

			lastLine = line
		}
	}

	if err := cmd.Wait(); err != nil {
		if lastLine != "" {
			return "", fmt.Errorf("%s", lastLine)
		}
		return "", err
	}

	// 1. Prefer UTF-8 path written directly by yt-dlp's --print-to-file after_move hook
	if pathFile != "" {
		if b, err := os.ReadFile(pathFile); err == nil {
			lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
			for i := len(lines) - 1; i >= 0; i-- {
				p := strings.Trim(strings.TrimSpace(lines[i]), `"`)
				if p != "" && p != "NA" {
					finalPath = p
					break
				}
			}
		}
	}

	if finalPath == "" {
		finalPath = fallbackDest
	}

	// 2. Final safety net: if finalPath is missing or doesn't exist on disk, find the newest output file in saveDir
	if finalPath == "" {
		finalPath = findNewestDownloadedFile(saveDir, startTime.Add(-2*time.Second))
	} else if info, err := os.Stat(finalPath); err != nil || info.IsDir() {
		if newest := findNewestDownloadedFile(saveDir, startTime.Add(-2*time.Second)); newest != "" {
			finalPath = newest
		}
	}

	return finalPath, nil
}

func extractUpToDateLine(out string) string {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		l := strings.TrimSpace(line)
		if strings.Contains(strings.ToLower(l), "is up to date") {
			return l
		}
	}
	return "yt-dlp is already up to date."
}

func downloadLatestYtDlp(ctx context.Context, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	client := NewIsolatedWorkerClient(90 * time.Second)
	defer client.Transport.CloseIdleConnections()

	const latestURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe"
	resp, err := client.R().SetContext(ctx).Get(latestURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("GitHub download returned HTTP %d", resp.StatusCode)
	}

	tmpPath := destPath + ".new"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	_ = os.Remove(destPath)
	return os.Rename(tmpPath, destPath)
}

func getYtDlpVersion(ctx context.Context, binPath string) string {
	cmd := exec.CommandContext(ctx, binPath, "--version")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// UpdateYtDlp runs `yt-dlp -U` for 1-click self-updates. If yt-dlp lives in a read-only
// directory (such as Program Files) or was installed via pip/package manager, it falls back
// cleanly to downloading the latest standalone yt-dlp.exe into %AppData%\Velt\bin.
func UpdateYtDlp(ctx context.Context, ytdlpPath string) (string, string, error) {
	uBin := userBinDir()
	userYtDlp := ""
	if uBin != "" {
		userYtDlp = filepath.Join(uBin, "yt-dlp.exe")
	}

	if ytdlpPath == "" {
		if userYtDlp == "" {
			return "", "", fmt.Errorf("yt-dlp.exe not found")
		}
		if err := downloadLatestYtDlp(ctx, userYtDlp); err != nil {
			return "", "", fmt.Errorf("failed to install yt-dlp: %w", err)
		}
		ver := getYtDlpVersion(ctx, userYtDlp)
		if ver != "" {
			return userYtDlp, fmt.Sprintf("Installed latest yt-dlp (%s)", ver), nil
		}
		return userYtDlp, "Installed latest yt-dlp", nil
	}

	cmd := exec.CommandContext(ctx, ytdlpPath, "-U")
	hideCmdWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	rawOut, err := cmd.CombinedOutput()
	out := strings.TrimSpace(string(rawOut))
	lower := strings.ToLower(out)

	// Always treat "is up to date" as a clean success even if a warning caused a non-zero exit
	if strings.Contains(lower, "is up to date") {
		return ytdlpPath, extractUpToDateLine(out), nil
	}

	if err == nil {
		if out == "" {
			return ytdlpPath, "yt-dlp updated successfully.", nil
		}
		return ytdlpPath, out, nil
	}

	// Fallback for Program Files read-only permissions or pip/winget installs
	needsUserBinFallback := strings.Contains(lower, "permission") ||
		strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "unable to write") ||
		strings.Contains(lower, "winerror 5") ||
		strings.Contains(lower, "read-only") ||
		strings.Contains(lower, "installed yt-dlp with")

	if needsUserBinFallback && userYtDlp != "" {
		if dlErr := downloadLatestYtDlp(ctx, userYtDlp); dlErr == nil {
			ver := getYtDlpVersion(ctx, userYtDlp)
			if ver != "" {
				return userYtDlp, fmt.Sprintf("Updated yt-dlp to %s (saved to user folder)", ver), nil
			}
			return userYtDlp, "Updated yt-dlp to latest release (saved to user folder)", nil
		} else {
			return ytdlpPath, "", fmt.Errorf("update failed: %w", dlErr)
		}
	}

	if out != "" {
		return ytdlpPath, "", fmt.Errorf("%s", out)
	}
	return ytdlpPath, "", err
}
