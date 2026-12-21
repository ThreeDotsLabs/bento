package app

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/changelog"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const feedLimit = 4 << 20

const feedRefreshAfter = time.Minute

type whatsNewFeed struct {
	mu      sync.Mutex
	got     changelog.Fetched
	etag    string
	reading bool
	read    time.Time
}

func (a *App) WhatsNewFeed(refresh bool) changelog.Fetched {
	w := &a.whatsNew
	w.mu.Lock()
	got := w.got
	start := !w.reading && (w.read.IsZero() || refresh && a.now().Sub(w.read) >= feedRefreshAfter || refresh && got.Err != "")
	if start {
		w.reading = true
		got.Loading = true
		w.got.Loading = true
	}
	etag := w.etag
	w.mu.Unlock()
	if !start {
		return got
	}
	fetch := a.FetchFeed
	if fetch == nil {
		fetch = fetchFeed
	}
	a.background(func() {
		body, newETag, same, err := fetch(etag)
		var f changelog.Feed
		if err == nil && !same {
			f, err = changelog.Decode(body)
		}
		a.post(func() {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.reading, w.read = false, a.now()
			w.got.Loading = false
			switch {
			case err != nil:
				w.got.Err = err.Error()
			case same:
				w.got.Err = ""
			default:
				w.got = changelog.Fetched{Feed: f, Have: true}
				w.etag = newETag
			}
		})
	})
	return got
}

var feedClient = &http.Client{Timeout: 20 * time.Second}

func fetchFeed(etag string) ([]byte, string, bool, error) {
	req, err := http.NewRequest(http.MethodGet, changelog.FeedURL, nil)
	if err != nil {
		return nil, "", false, err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := feedClient.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		return nil, etag, true, nil
	case http.StatusOK:
	default:
		return nil, "", false, fmt.Errorf("%s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, feedLimit))
	return b, resp.Header.Get("ETag"), false, err
}

func (a *App) whatsNewRow(row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if err := strayParams(p, core.TabWhatsNew, core.TabParamWorktree, core.TabParamAgent, core.TabParamSpace, core.TabParamPR, core.TabParamCommit); err != nil {
		return row, err
	}
	row.Title, row.Verb = "Open What's New", "Open What's New"
	return row, nil
}

func (a *App) executeWhatsNewTab(now time.Time, done rowDone) {
	if err := a.Dispatch(now, core.OpenWhatsNew{}); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Note: "opened What's New"})
}
