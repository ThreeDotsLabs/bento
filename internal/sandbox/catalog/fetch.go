package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Fetcher interface {
	Fetch(ctx context.Context, url string) ([]byte, error)
}

type NotFound struct{ URL string }

func (e NotFound) Error() string { return e.URL + " isn't there (404)" }

type HTTPS struct {
	Client   *http.Client
	MaxBytes int64
	Retries  int
	Wait     time.Duration
}

const maxFetch = 64 << 20

func (h HTTPS) Fetch(ctx context.Context, addr string) ([]byte, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("bento fetches the catalogue over HTTPS only, not %s", addr)
	}
	for try := 0; ; try++ {
		b, status, err := h.once(ctx, u)
		if err == nil {
			return b, nil
		}
		if try >= h.Retries || (status != http.StatusBadGateway && status != http.StatusServiceUnavailable && status != http.StatusGatewayTimeout) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(h.Wait):
		}
	}
}

func (h HTTPS) once(ctx context.Context, u *url.URL) ([]byte, int, error) {
	client := h.Client
	if client == nil {
		client = http.DefaultClient
	}
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Host != u.Host || req.URL.Scheme != "https" {
			return fmt.Errorf("%s sent the download to %s: bento stops there", u.Host, req.URL.Host)
		}
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, resp.StatusCode, NotFound{URL: u.String()}
	case resp.StatusCode != http.StatusOK:
		return nil, resp.StatusCode, fmt.Errorf("%s answered %s", u.String(), resp.Status)
	}
	limit := h.MaxBytes
	if limit <= 0 {
		limit = maxFetch
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("reading %s: %w", u.String(), err)
	}
	if int64(len(b)) > limit {
		return nil, resp.StatusCode, fmt.Errorf("%s is over %d bytes: bento stopped reading it", u.String(), limit)
	}
	return b, resp.StatusCode, nil
}

type Cache struct {
	Files files.FS
	Dir   string
}

func (c Cache) read(key string) ([]byte, bool) {
	if c.Files == nil {
		return nil, false
	}
	b, err := c.Files.ReadFile(filepath.Join(c.Dir, filepath.FromSlash(key)))
	return b, err == nil
}

func (c Cache) write(key string, b []byte) error {
	if c.Files == nil {
		return nil
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(key))
	if err := c.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := c.Files.WriteFile(path+".part", b, 0o644); err != nil {
		return err
	}
	return c.Files.Rename(path+".part", path)
}
