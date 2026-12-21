package langkit

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type Format int

const (
	Raw Format = iota
	Gz
	TarGz
	Zip
)

type Asset struct {
	URL    string
	SHA256 string
	SHA512 string
	Size   int64
	Format Format
	File   string
}

type Pins map[Platform]Asset

type Fetch func(ctx context.Context, url string) (io.ReadCloser, error)

func HTTPFetch(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	return resp.Body, nil
}

func HTTPSize(ctx context.Context, url string) int64 {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return 0
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return max(0, resp.ContentLength)
}

func MB(n int64) int64 { return max(1, (n+1<<19)>>20) }

func DownloadNote(a Asset, from string) string {
	return fmt.Sprintf("downloads %d MB from %s into bento's data folder, checked against its SHA-256", MB(a.Size), from)
}

func Install(ctx context.Context, fsys files.FS, fetch Fetch, a Asset, dir string, progress func(string)) error {
	return install(ctx, fsys, fetch, a, dir, progress, time.Now)
}

func install(ctx context.Context, fsys files.FS, fetch Fetch, a Asset, dir string, progress func(string), now func() time.Time) error {
	if progress == nil {
		progress = func(string) {}
	}
	if fetch == nil {
		fetch = HTTPFetch
	}
	parent := filepath.Dir(dir)
	if err := fsys.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	part := filepath.Join(parent, path.Base(a.URL)+".part")
	if err := download(ctx, fsys, fetch, a, part, progress, now); err != nil {
		_ = fsys.Remove(part)
		return err
	}
	defer fsys.Remove(part)
	progress("unpacking")
	staging := dir + ".part"
	if err := fsys.RemoveAll(staging); err != nil {
		return err
	}
	if err := fsys.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	if err := unpack(fsys, a, part, staging); err != nil {
		_ = fsys.RemoveAll(staging)
		return fmt.Errorf("unpacking %s: %w", path.Base(a.URL), err)
	}
	if err := fsys.RemoveAll(dir); err != nil {
		return err
	}
	return fsys.Rename(staging, dir)
}

func download(ctx context.Context, fsys files.FS, fetch Fetch, a Asset, part string, progress func(string), now func() time.Time) error {
	w := &counter{progress: progress, size: a.Size, total: MB(a.Size), now: now}
	w.say(0)
	body, err := fetch(ctx, a.URL)
	if err != nil {
		return &server.DownloadError{Err: err}
	}
	defer body.Close()
	f, err := fsys.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h, want := sha256.New(), a.SHA256
	if a.SHA512 != "" {
		h, want = sha512.New(), a.SHA512
	}
	_, err = io.Copy(io.MultiWriter(f, h, w), body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return &server.DownloadError{Err: err}
	}
	if got := hex.EncodeToString(h.Sum(nil)); want == "" || !strings.EqualFold(got, want) {
		return server.ErrHashMismatch
	}
	return nil
}

type counter struct {
	progress func(string)
	size     int64
	total    int64
	now      func() time.Time
	n        int64
	said     int64
	rate     core.CountRate
	wait     core.StepWait
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if mb := c.n >> 20; mb > c.said {
		c.said = mb
		c.say(mb)
	}
	return len(p), nil
}

func (c *counter) say(mb int64) {
	now := c.now()
	c.rate.Count(&c.wait, c.n, c.size, core.WaitBytes, now)
	line := fmt.Sprintf("downloading %d of %d MB", min(mb, c.total), c.total)
	if c.size == 0 {
		line = fmt.Sprintf("downloading, %d MB so far", mb)
	}
	if c.wait.Rate > 0 {
		line += " · " + speed(c.wait.Rate)
		if left, ok := core.WaitLeft(c.wait, now); ok && left > 0 {
			line += " · " + core.LeftWords(left)
		}
	}
	c.progress(line)
}

func speed(perSecond float64) string {
	mb := perSecond / (1 << 20)
	if mb < 10 {
		return fmt.Sprintf("%.1f MB/s", mb)
	}
	return fmt.Sprintf("%.0f MB/s", mb)
}
