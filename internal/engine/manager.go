package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Manager struct {
	mu         sync.RWMutex
	tasks      map[string]*DownloadTask
	cancels    map[string]context.CancelFunc
	settings   AppSettings
	configPath string
	onUpdate   func(task DownloadTask)
	ffmpegPath string
	ytdlpPath  string
}

func userBinDir() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return ""
	}
	return filepath.Join(cfgDir, "Velt", "bin")
}

func NewManager(onUpdate func(task DownloadTask)) *Manager {
	home, _ := os.UserHomeDir()
	defaultDL := filepath.Join(home, "Downloads", "Velt")
	cfgDir, _ := os.UserConfigDir()
	cfgPath := filepath.Join(cfgDir, "Velt", "settings.json")

	m := &Manager{
		tasks:      make(map[string]*DownloadTask),
		cancels:    make(map[string]context.CancelFunc),
		configPath: cfgPath,
		onUpdate:   onUpdate,
		settings: AppSettings{
			DownloadDir: defaultDL,
			Connections: 8,
			HlsWorkers:  6,
		},
	}
	m.loadSettings()
	m.ffmpegPath = findBinary("ffmpeg.exe", "ffmpeg")
	m.ytdlpPath = findBinary("yt-dlp.exe", "yt-dlp")
	return m
}

func isDirWritable(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	f, err := os.CreateTemp(dir, ".velt_w_*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func findBinary(names ...string) string {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	cwd, _ := os.Getwd()
	exeBin := filepath.Join(exeDir, "bin")
	uBin := userBinDir()

	var searchDirs []string
	if isDirWritable(exeBin) {
		// Installed in a user-writable folder (e.g. %LocalAppData%\Programs\Velt\bin):
		// keep ffmpeg.exe and yt-dlp.exe together in the app's own bin folder.
		searchDirs = append(searchDirs, exeBin, exeDir, filepath.Join(cwd, "bin"), cwd)
		if uBin != "" {
			searchDirs = append(searchDirs, uBin)
		}
	} else {
		// Read-only install (e.g. Program Files): prefer user-writable %AppData%\Velt\bin
		// so self-updated yt-dlp.exe overrides the bundled copy.
		if uBin != "" {
			searchDirs = append(searchDirs, uBin)
		}
		searchDirs = append(searchDirs, exeBin, exeDir, filepath.Join(cwd, "bin"), cwd)
	}

	for _, dir := range searchDirs {
		for _, name := range names {
			candidate := filepath.Join(dir, name)
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
		}
	}
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func (m *Manager) loadSettings() {
	b, err := os.ReadFile(m.configPath)
	if err != nil {
		return
	}
	var s AppSettings
	if err := json.Unmarshal(b, &s); err == nil {
		if s.DownloadDir != "" {
			m.settings.DownloadDir = s.DownloadDir
		}
		if s.Connections >= 1 && s.Connections <= 16 {
			m.settings.Connections = s.Connections
		}
		if s.HlsWorkers >= 1 && s.HlsWorkers <= 16 {
			m.settings.HlsWorkers = s.HlsWorkers
		}
	}
}

func (m *Manager) SaveSettings(s AppSettings) error {
	m.mu.Lock()
	if s.DownloadDir != "" {
		m.settings.DownloadDir = s.DownloadDir
	}
	if s.Connections >= 1 && s.Connections <= 16 {
		m.settings.Connections = s.Connections
	}
	if s.HlsWorkers >= 1 && s.HlsWorkers <= 16 {
		m.settings.HlsWorkers = s.HlsWorkers
	}
	copySettings := m.settings
	m.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(m.configPath), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(copySettings, "", "  ")
	return os.WriteFile(m.configPath, b, 0o644)
}

func (m *Manager) GetSettings() AppSettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

func (m *Manager) ToolStatus() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return map[string]string{
		"ffmpeg": m.ffmpegPath,
		"ytdlp":  m.ytdlpPath,
	}
}

func (m *Manager) UpdateYtDlp(ctx context.Context) (string, error) {
	m.mu.RLock()
	curPath := m.ytdlpPath
	m.mu.RUnlock()

	newPath, msg, err := UpdateYtDlp(ctx, curPath)
	if newPath != "" && newPath != curPath {
		m.mu.Lock()
		m.ytdlpPath = newPath
		m.mu.Unlock()
	}
	return msg, err
}

func (m *Manager) ProbeURL(ctx context.Context, targetURL string) (*MediaProbe, error) {
	m.mu.RLock()
	ytdlpPath := m.ytdlpPath
	m.mu.RUnlock()
	return ProbeYtDlpFormats(ctx, ytdlpPath, targetURL)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func detectEngine(req DownloadRequest) string {
	if req.Engine != "" && req.Engine != "auto" {
		return req.Engine
	}
	u := strings.ToLower(req.URL)
	if strings.Contains(u, ".m3u8") {
		return "hls"
	}
	ytDomains := []string{
		"youtube.com", "youtu.be", "twitch.tv", "vimeo.com",
		"tiktok.com", "instagram.com", "x.com", "twitter.com",
		"facebook.com", "reddit.com", "soundcloud.com",
	}
	for _, d := range ytDomains {
		if strings.Contains(u, d) {
			return "ytdlp"
		}
	}
	if len(req.Headers) > 0 || strings.Contains(u, ".mp4") || strings.Contains(u, ".webm") || strings.Contains(u, ".mkv") {
		return "direct"
	}
	return "ytdlp"
}

// uniquePathLocked picks a collision-free output path while holding m.mu.
// It checks both existing files on disk, active .part files, and paths already
// reserved by in-flight tasks so concurrent downloads with the same name never clash.
func (m *Manager) uniquePathLocked(dir, filename string) string {
	reserved := make(map[string]struct{}, len(m.tasks))
	for _, t := range m.tasks {
		if t.Status == StatusQueued || t.Status == StatusDownloading || t.Status == StatusMerging {
			if t.FilePath != "" {
				reserved[strings.ToLower(filepath.Clean(t.FilePath))] = struct{}{}
			}
		}
	}

	isTaken := func(candidate string) bool {
		clean := strings.ToLower(filepath.Clean(candidate))
		if _, ok := reserved[clean]; ok {
			return true
		}
		if _, err := os.Stat(candidate); err == nil {
			return true
		}
		if _, err := os.Stat(candidate + ".part"); err == nil {
			return true
		}
		return false
	}

	base := filepath.Join(dir, filename)
	if !isTaken(base) {
		return base
	}
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	for i := 1; i < 1000; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if !isTaken(candidate) {
			return candidate
		}
	}
	return base
}

func (m *Manager) emit(t *DownloadTask) {
	if m.onUpdate != nil {
		m.onUpdate(*t)
	}
}

func (m *Manager) StartDownload(req DownloadRequest) DownloadTask {
	m.mu.Lock()
	settings := m.settings
	saveDir := req.SaveDir
	if saveDir == "" {
		saveDir = settings.DownloadDir
	}
	_ = os.MkdirAll(saveDir, 0o755)

	chosenEngine := detectEngine(req)
	var displayName, destPath string
	if chosenEngine == "ytdlp" {
		if strings.TrimSpace(req.Filename) != "" {
			displayName = req.Filename
		} else {
			displayName = "Fetching video info..."
		}
		destPath = saveDir
	} else {
		filename := SanitizeFilename(req.Filename, req.URL, ".mp4")
		destPath = m.uniquePathLocked(saveDir, filename)
		displayName = filepath.Base(destPath)
	}

	task := &DownloadTask{
		ID:        newID(),
		URL:       req.URL,
		Filename:  displayName,
		FilePath:  destPath,
		Engine:    chosenEngine,
		Status:    StatusQueued,
		TotalSize: -1,
		ETA:       -1,
		Message:   "Starting...",
		Headers:   req.Headers,
		AudioOnly: req.AudioOnly,
		Quality:   req.Quality,
		FormatID:  req.FormatID,
		CreatedAt: nowMillis(),
		UpdatedAt: nowMillis(),
	}

	ctx, cancel := context.WithCancel(context.Background())

	m.tasks[task.ID] = task
	m.cancels[task.ID] = cancel
	snapshot := *task
	m.mu.Unlock()

	m.emit(&snapshot)
	go m.runTask(ctx, task, saveDir, settings)
	return snapshot
}

func (m *Manager) runTask(ctx context.Context, task *DownloadTask, saveDir string, settings AppSettings) {
	update := func(fn func(t *DownloadTask)) {
		m.mu.Lock()
		fn(task)
		task.UpdatedAt = nowMillis()
		snap := *task
		m.mu.Unlock()
		m.emit(&snap)
	}

	update(func(t *DownloadTask) {
		t.Status = StatusDownloading
		t.Message = "Connecting..."
	})

	m.mu.RLock()
	ffmpegPath := m.ffmpegPath
	ytdlpPath := m.ytdlpPath
	m.mu.RUnlock()

	var err error
	switch task.Engine {
	case "direct":
		err = DownloadDirect(ctx, task.URL, task.FilePath, task.Headers, settings.Connections, func(dl, total int64, speed float64, workers int) {
			update(func(t *DownloadTask) {
				t.Downloaded = dl
				t.TotalSize = total
				t.Speed = speed
				t.Connections = workers
				if total > 0 {
					t.Progress = float64(dl) / float64(total) * 100.0
					if speed > 0 {
						t.ETA = int64(float64(total-dl) / speed)
					}
				}
				t.Message = fmt.Sprintf("Direct (%d connections)", workers)
			})
		})

	case "hls":
		err = DownloadHLS(ctx, task.URL, task.FilePath, task.Headers, settings.HlsWorkers, ffmpegPath, func(pct float64, dl int64, speed float64, msg string) {
			update(func(t *DownloadTask) {
				t.Progress = pct
				t.Downloaded = dl
				t.Speed = speed
				t.Message = msg
				if pct >= 96 && pct < 100 {
					t.Status = StatusMerging
				}
			})
		})

	default:
		var finalPath string
		finalPath, err = DownloadWithYtDlp(ctx, ytdlpPath, ffmpegPath, task.URL, saveDir, task.AudioOnly, task.Quality, task.FormatID, task.Headers, func(p ytdlpProgress) {
			update(func(t *DownloadTask) {
				if p.Title != "" {
					t.Filename = p.Title
				}
				if p.Percent > 0 {
					t.Progress = p.Percent
				}
				if p.Downloaded > 0 {
					t.Downloaded = p.Downloaded
				}
				if p.Total > 0 {
					t.TotalSize = p.Total
				}
				if p.Speed >= 0 {
					t.Speed = p.Speed
				}
				if p.ETA >= 0 {
					t.ETA = p.ETA
				}
				if p.Message != "" {
					t.Message = p.Message
					if strings.Contains(strings.ToLower(p.Message), "merging") {
						t.Status = StatusMerging
					}
				}
			})
		})
		if err == nil && finalPath != "" {
			update(func(t *DownloadTask) {
				t.FilePath = finalPath
				t.Filename = filepath.Base(finalPath)
			})
		}
	}

	m.mu.Lock()
	delete(m.cancels, task.ID)
	m.mu.Unlock()

	if err != nil {
		if ctx.Err() != nil {
			update(func(t *DownloadTask) {
				t.Status = StatusCancelled
				t.Speed = 0
				t.Message = "Cancelled"
			})
		} else {
			update(func(t *DownloadTask) {
				t.Status = StatusFailed
				t.Speed = 0
				t.Message = err.Error()
			})
		}
		return
	}

	update(func(t *DownloadTask) {
		if info, statErr := os.Stat(t.FilePath); statErr == nil && !info.IsDir() {
			t.Downloaded = info.Size()
			t.TotalSize = info.Size()
		}
		t.Status = StatusCompleted
		t.Progress = 100
		t.Speed = 0
		t.ETA = 0
		t.Message = "Completed"
	})
}

func (m *Manager) CancelDownload(id string) {
	m.mu.Lock()
	if cancel, ok := m.cancels[id]; ok {
		cancel()
	}
	m.mu.Unlock()
}

func (m *Manager) RemoveTask(id string) {
	m.CancelDownload(id)
	m.mu.Lock()
	delete(m.tasks, id)
	m.mu.Unlock()
}

func (m *Manager) ListTasks() []DownloadTask {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]DownloadTask, 0, len(m.tasks))
	for _, t := range m.tasks {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}
