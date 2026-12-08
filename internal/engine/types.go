package engine

import "time"

type DownloadStatus string

const (
	StatusQueued      DownloadStatus = "queued"
	StatusDownloading DownloadStatus = "downloading"
	StatusMerging     DownloadStatus = "merging"
	StatusCompleted   DownloadStatus = "completed"
	StatusFailed      DownloadStatus = "failed"
	StatusCancelled   DownloadStatus = "cancelled"
)

type FormatOption struct {
	Label     string `json:"label"`
	Height    int    `json:"height"`
	FormatID  string `json:"formatId"`
	SizeBytes int64  `json:"sizeBytes"`
	AudioOnly bool   `json:"audioOnly"`
}

type MediaProbe struct {
	URL       string         `json:"url"`
	Title     string         `json:"title"`
	Thumbnail string         `json:"thumbnail"`
	Duration  int64          `json:"duration"`
	Uploader  string         `json:"uploader"`
	Formats   []FormatOption `json:"formats"`
}

type DownloadRequest struct {
	URL       string            `json:"url"`
	Filename  string            `json:"filename"`
	Headers   map[string]string `json:"headers"`
	Engine    string            `json:"engine"`    // "auto", "direct", "hls", "ytdlp"
	AudioOnly bool              `json:"audioOnly"` // for yt-dlp
	Quality   string            `json:"quality"`   // e.g. "best", "1080", "720"
	FormatID  string            `json:"formatId"`  // exact yt-dlp -f selector from ProbeURL
	SaveDir   string            `json:"saveDir"`   // optional override
}

type DownloadTask struct {
	ID          string            `json:"id"`
	URL         string            `json:"url"`
	Filename    string            `json:"filename"`
	FilePath    string            `json:"filePath"`
	Engine      string            `json:"engine"`
	Status      DownloadStatus    `json:"status"`
	Progress    float64           `json:"progress"`    // 0..100
	Downloaded  int64             `json:"downloaded"`  // bytes
	TotalSize   int64             `json:"totalSize"`   // bytes (-1 if unknown)
	Speed       float64           `json:"speed"`       // bytes/sec
	ETA         int64             `json:"eta"`         // seconds (-1 if unknown)
	Message     string            `json:"message"`     // status or error text
	Connections int               `json:"connections"` // active parallel workers
	Headers     map[string]string `json:"-"`
	AudioOnly   bool              `json:"audioOnly"`
	Quality     string            `json:"quality"`
	FormatID    string            `json:"formatId"`
	CreatedAt   int64             `json:"createdAt"`
	UpdatedAt   int64             `json:"updatedAt"`
}

type AppSettings struct {
	DownloadDir string `json:"downloadDir"`
	Connections int    `json:"connections"` // parallel workers for direct MP4 (default 8)
	HlsWorkers  int    `json:"hlsWorkers"`  // parallel segment workers for HLS (default 6)
}

func nowMillis() int64 {
	return time.Now().UnixMilli()
}
