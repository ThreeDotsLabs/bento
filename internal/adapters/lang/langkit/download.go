package langkit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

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

func MB(n int64) int64 { return max(1, (n+1<<19)>>20) }

func DownloadNote(a Asset, from string) string {
	return fmt.Sprintf("downloads %d MB from %s into bento's data folder, checked against its SHA-256", MB(a.Size), from)
}

func Install(ctx context.Context, fsys files.FS, fetch Fetch, a Asset, dir string, progress func(string)) error {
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
	if err := download(ctx, fsys, fetch, a, part, progress); err != nil {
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

func download(ctx context.Context, fsys files.FS, fetch Fetch, a Asset, part string, progress func(string)) error {
	total := MB(a.Size)
	progress(fmt.Sprintf("downloading 0 of %d MB", total))
	body, err := fetch(ctx, a.URL)
	if err != nil {
		return &server.DownloadError{Err: err}
	}
	defer body.Close()
	f, err := fsys.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	w := &counter{progress: progress, total: total}
	_, err = io.Copy(io.MultiWriter(f, h, w), body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return &server.DownloadError{Err: err}
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, a.SHA256) {
		return server.ErrHashMismatch
	}
	return nil
}

type counter struct {
	progress func(string)
	total    int64
	n        int64
	said     int64
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if mb := c.n >> 20; mb > c.said {
		c.said = mb
		c.progress(fmt.Sprintf("downloading %d of %d MB", min(mb, c.total), c.total))
	}
	return len(p), nil
}
