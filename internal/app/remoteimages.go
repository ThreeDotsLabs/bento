package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/videoframe"
)

const remoteImageRetry = time.Minute

const remoteImageEntries = 256

type remoteImages struct {
	mu      sync.Mutex
	entries map[string]*remoteImage
	retry   time.Duration
}

type remoteImage struct {
	media   diffimage.AttachmentPicture
	file    string
	ok      bool
	reading bool
	failed  time.Time
}

func (a *App) RemoteImage(url string) (pic diffimage.Picture, ok bool) {
	m, _, ok := a.RemoteMedia(url)
	return m.Pic, ok
}

func (a *App) RemoteMedia(url string) (m diffimage.AttachmentPicture, file string, ok bool) {
	a.remote.mu.Lock()
	if a.remote.entries == nil {
		a.remote.entries = map[string]*remoteImage{}
	}
	e, have := a.remote.entries[url]
	if !have {
		if len(a.remote.entries) >= remoteImageEntries {
			clear(a.remote.entries)
		}
		e = &remoteImage{}
		a.remote.entries[url] = e
	}
	retry := a.remote.retry
	if retry == 0 {
		retry = remoteImageRetry
	}
	stale := !e.failed.IsZero() && a.now().Sub(e.failed) >= retry
	m, file, ok = e.media, e.file, e.ok
	start := !e.reading && (!e.ok || stale)
	if start {
		e.reading = true
	}
	a.remote.mu.Unlock()
	if !start {
		return m, file, ok
	}
	fetch := a.FetchImage
	if fetch == nil {
		fetch = fetchImage
	}
	token := a.uploadToken(url)
	dir := filepath.Join(a.sandboxCache(), "github-pictures")
	a.background(func() {
		var m diffimage.AttachmentPicture
		var file string
		b, err := fetch(url, token)
		if err != nil {
			m.Pic = diffimage.Picture{Err: err.Error()}
		} else {
			m, file = a.keepRemote(dir, url, b)
		}
		a.post(func() {
			a.remote.mu.Lock()
			defer a.remote.mu.Unlock()
			e.media, e.file, e.ok, e.reading, e.failed = m, file, true, false, time.Time{}
			if err != nil {
				e.failed = a.now()
			}
		})
	})
	return m, file, ok
}

func (a *App) keepRemote(dir, link string, b []byte) (diffimage.AttachmentPicture, string) {
	m := diffimage.AttachmentPicture{Size: int64(len(b))}
	ext, video := mediaKind(b)
	file := filepath.Join(dir, remoteName(link)+ext)
	err := a.Files.MkdirAll(dir, 0o755)
	if err == nil {
		err = a.Files.WriteFile(file, b, 0o644)
	}
	if err != nil {
		file = ""
	}
	if !video {
		m.Pic = diffimage.Decode(b, false)
		return m, file
	}
	m.Video = true
	if file == "" {
		m.Pic = diffimage.Picture{Err: "could not keep the video: " + err.Error(), Size: len(b)}
		return m, ""
	}
	f, err := videoframe.Read(file)
	m.Length = f.Length
	m.Pic = diffimage.Picture{Image: f.Image, Size: len(b)}
	if err != nil {
		m.Pic.Err = err.Error()
	}
	return m, file
}

func (a *App) uploadToken(link string) string {
	if gitHubUpload(link) {
		return a.currentToken()
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	f := a.forgeForHost(u.Hostname())
	if !f.isOther() {
		return ""
	}
	if !slices.Contains(strings.Split(strings.Trim(u.Path, "/"), "/"), "uploads") {
		return ""
	}
	return f.Token()
}

func gitHubUpload(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		return false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case len(parts) >= 3 && parts[0] == "user-attachments" && parts[1] == "assets":
		return true
	case len(parts) >= 4 && parts[2] == "assets":
		return true
	}
	return false
}

func remoteName(link string) string {
	u, err := url.Parse(link)
	if err == nil {
		base := path.Base(u.Path)
		base = strings.TrimSuffix(base, path.Ext(base))
		if len(base) >= 4 && len(base) <= 80 && strings.Trim(base, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") == "" {
			return base
		}
	}
	sum := sha256.Sum256([]byte(link))
	return hex.EncodeToString(sum[:8])
}

func mediaKind(b []byte) (ext string, video bool) {
	if len(b) >= 12 && string(b[4:8]) == "ftyp" {
		if string(b[8:10]) == "qt" {
			return ".mov", true
		}
		return ".mp4", true
	}
	if bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return ".webm", true
	}
	switch http.DetectContentType(b) {
	case "image/png":
		return ".png", false
	case "image/jpeg":
		return ".jpg", false
	case "image/gif":
		return ".gif", false
	case "image/webp":
		return ".webp", false
	}
	if bytes.Contains(b[:min(len(b), 512)], []byte("<svg")) {
		return ".svg", false
	}
	return "", false
}

var imageClient = newImageClient(nil)

func newImageClient(rt http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: rt,
		Timeout:   20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			switch {
			case len(via) >= 5:
				return errors.New("too many redirects")
			case req.URL.Scheme != "https":
				return errors.New("redirected off https")
			}
			return nil
		},
	}
}

func fetchImage(url, token string) ([]byte, error) {
	return fetchImageWith(imageClient, url, token)
}

const videoLimit = 100 << 20

func fetchImageWith(c *http.Client, url, token string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	limit := int64(diffimage.Limit)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		limit = videoLimit
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit+1))
}
