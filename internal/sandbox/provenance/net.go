package provenance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type Getter interface {
	Get(ctx context.Context, url string) ([]byte, error)
}

type Hopper interface {
	Hop(ctx context.Context, url string) (status int, location string, err error)
}

type StatusError struct {
	URL  string
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s answered %d %s", e.URL, e.Code, http.StatusText(e.Code))
}

func notFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

const maxBody = 32 << 20

type HTTP struct {
	Client      *http.Client
	GitHubToken string
}

func (h HTTP) client() *http.Client {
	c := http.DefaultClient
	if h.Client != nil {
		c = h.Client
	}
	cc := *c
	cc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cc
}

func (h HTTP) Get(ctx context.Context, raw string) ([]byte, error) {
	for range 5 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		h.authorize(req)
		resp, err := h.client().Do(req)
		if err != nil {
			return nil, err
		}
		if loc := resp.Header.Get("Location"); isRedirect(resp.StatusCode) && loc != "" {
			resp.Body.Close()
			next, err := resolve(raw, loc)
			if err != nil {
				return nil, err
			}
			raw = next
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, &StatusError{URL: raw, Code: resp.StatusCode}
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", raw, err)
		}
		if len(b) > maxBody {
			return nil, fmt.Errorf("%s answered more than %d MB", raw, maxBody>>20)
		}
		return b, nil
	}
	return nil, fmt.Errorf("%s redirected more than 5 times", raw)
}

func (h HTTP) Hop(ctx context.Context, raw string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, raw, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := h.client().Do(req)
	if err != nil {
		return 0, "", err
	}
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location"), nil
}

func (h HTTP) authorize(req *http.Request) {
	if h.GitHubToken == "" || req.URL.Scheme != "https" || req.URL.Hostname() != "api.github.com" {
		return
	}
	req.Header.Set("Authorization", "Bearer "+h.GitHubToken)
	req.Header.Set("Accept", "application/vnd.github+json")
}

func isRedirect(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func resolve(base, loc string) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	l, err := url.Parse(loc)
	if err != nil {
		return "", fmt.Errorf("%s redirected to an address that doesn't read: %w", base, err)
	}
	return b.ResolveReference(l).String(), nil
}
