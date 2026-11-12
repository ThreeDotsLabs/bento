package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/diffimage"
)

const remoteImageRetry = time.Minute

const remoteImageEntries = 256

type remoteImages struct {
	mu      sync.Mutex
	entries map[string]*remoteImage
	retry   time.Duration
}

type remoteImage struct {
	pic     diffimage.Picture
	ok      bool
	reading bool
	failed  time.Time
}

func (a *App) RemoteImage(url string) (pic diffimage.Picture, ok bool) {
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
	pic, ok = e.pic, e.ok
	start := !e.reading && (!e.ok || stale)
	if start {
		e.reading = true
	}
	a.remote.mu.Unlock()
	if !start {
		return pic, ok
	}
	fetch := a.FetchImage
	if fetch == nil {
		fetch = fetchImage
	}
	a.background(func() {
		var p diffimage.Picture
		b, err := fetch(url)
		if err != nil {
			p = diffimage.Picture{Err: err.Error()}
		} else {
			p = diffimage.Decode(b, false)
		}
		a.post(func() {
			a.remote.mu.Lock()
			defer a.remote.mu.Unlock()
			e.pic, e.ok, e.reading, e.failed = p, true, false, time.Time{}
			if err != nil {
				e.failed = a.now()
			}
		})
	})
	return pic, ok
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

func fetchImage(url string) ([]byte, error) { return fetchImageWith(imageClient, url) }

func fetchImageWith(c *http.Client, url string) ([]byte, error) {
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, diffimage.Limit+1))
}
