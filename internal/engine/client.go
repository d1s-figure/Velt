package engine

import (
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/imroc/req/v3"
)

// NewFirefoxClient builds a pooled HTTP/2 client with real Firefox TLS fingerprinting.
// AutoReadResponse is disabled so large downloads stream without buffering in RAM.
func NewFirefoxClient() *req.Client {
	return req.C().
		ImpersonateFirefox().
		SetTimeout(0). // per-request context handles timeouts/cancels
		DisableAutoReadResponse()
}

// NewIsolatedWorkerClient builds a standalone Firefox-impersonating client with its own
// dedicated transport and TCP connection pool. Giving each parallel worker its own client
// prevents HTTP/2 from multiplexing all workers onto a single rate-limited TCP socket.
func NewIsolatedWorkerClient(timeout time.Duration) *req.Client {
	return req.C().
		ImpersonateFirefox().
		SetTimeout(timeout).
		DisableAutoReadResponse()
}

// NewProbeClient builds a Firefox-impersonating client with a bounded timeout for metadata/playlist fetches.
func NewProbeClient() *req.Client {
	return req.C().
		ImpersonateFirefox().
		SetTimeout(25 * time.Second).
		DisableAutoReadResponse()
}

// CleanHeaders forwards safe browser headers (including User-Agent and Accept-Language for
// token-bound hosts like LuluStream/LuluVideo) while letting req/v3 manage decompression.
func CleanHeaders(raw map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range raw {
		if strings.TrimSpace(v) == "" {
			continue
		}
		lk := strings.ToLower(strings.TrimSpace(k))
		switch lk {
		case "referer", "cookie", "origin", "authorization", "accept-language", "user-agent":
			out[k] = v
		}
	}
	return out
}

// CleanHeadersNoUA is used as an adaptive fallback if a CDN prefers ImpersonateFirefox's built-in User-Agent.
func CleanHeadersNoUA(raw map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range raw {
		if strings.TrimSpace(v) == "" {
			continue
		}
		lk := strings.ToLower(strings.TrimSpace(k))
		switch lk {
		case "referer", "cookie", "origin", "authorization", "accept-language":
			out[k] = v
		}
	}
	return out
}

func buildMediaHeaders(base map[string]string, targetURL string) map[string]string {
	out := make(map[string]string, len(base)+5)
	for k, v := range base {
		out[k] = v
	}

	out["Accept"] = "video/webm,video/ogg,video/*;q=0.9,application/ogg;q=0.7,audio/*;q=0.6,*/*;q=0.5"
	out["Accept-Encoding"] = "identity"
	out["Sec-Fetch-Dest"] = "video"
	out["Sec-Fetch-Mode"] = "no-cors"
	out["Sec-Fetch-Site"] = "cross-site"

	// Match Firefox's strict-origin-when-cross-origin Referer behavior
	var refKey, refVal string
	for k, v := range out {
		if strings.ToLower(k) == "referer" {
			refKey, refVal = k, v
			break
		}
	}
	if refKey != "" {
		tU, err1 := url.Parse(targetURL)
		rU, err2 := url.Parse(refVal)
		if err1 == nil && err2 == nil && rU.Scheme != "" && rU.Host != "" {
			if strings.EqualFold(tU.Host, rU.Host) {
				out["Sec-Fetch-Site"] = "same-origin"
			} else {
				delete(out, refKey)
				out["Referer"] = rU.Scheme + "://" + rU.Host + "/"
			}
		}
	}

	return out
}

// MediaHeaders builds Firefox HTML5 <video> headers including the user's real Firefox User-Agent.
func MediaHeaders(raw map[string]string, targetURL string) map[string]string {
	return buildMediaHeaders(CleanHeaders(raw), targetURL)
}

// MediaHeadersNoUA builds Firefox HTML5 <video> headers using ImpersonateFirefox's built-in User-Agent.
func MediaHeadersNoUA(raw map[string]string, targetURL string) map[string]string {
	return buildMediaHeaders(CleanHeadersNoUA(raw), targetURL)
}

var invalidFilenameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

func SanitizeFilename(name, fallbackURL, defaultExt string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		if u, err := url.Parse(fallbackURL); err == nil {
			base := filepath.Base(u.Path)
			if base != "" && base != "/" && base != "." {
				name = base
			}
		}
	}
	if name == "" {
		name = "video"
	}

	name = invalidFilenameChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, " .")
	if len(name) > 120 {
		ext := filepath.Ext(name)
		if len(ext) <= 6 {
			name = strings.TrimSpace(name[:120-len(ext)]) + ext
		} else {
			name = name[:120]
		}
	}

	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" || len(ext) > 6 {
		if defaultExt != "" {
			if !strings.HasPrefix(defaultExt, ".") {
				defaultExt = "." + defaultExt
			}
			name += defaultExt
		}
	}
	return name
}
