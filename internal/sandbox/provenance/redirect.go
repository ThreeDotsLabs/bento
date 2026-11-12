package provenance

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

var fileStorage = map[string][]string{
	"github.com": {"release-assets.githubusercontent.com", "objects.githubusercontent.com"},
}

const maxHops = 5

type RedirectError struct {
	URL      string
	From, To string
}

func (e *RedirectError) Error() string {
	return fmt.Sprintf("%s redirected to %s, which isn't where %s keeps its files: bento stopped the download", e.URL, e.To, e.From)
}

func FollowRedirects(ctx context.Context, h Hopper, raw string) (Download, error) {
	d := Download{URL: raw}
	start, err := url.Parse(raw)
	if err != nil {
		return Download{}, fmt.Errorf("the address %q doesn't read: %w", raw, err)
	}
	cur := raw
	for range maxHops + 1 {
		status, loc, err := h.Hop(ctx, cur)
		if err != nil {
			return Download{}, fmt.Errorf("asking %s: %w", cur, err)
		}
		if !isRedirect(status) {
			if status != http.StatusOK {
				return Download{}, &StatusError{URL: cur, Code: status}
			}
			d.Final = cur
			return d, nil
		}
		next, err := resolve(cur, loc)
		if err != nil {
			return Download{}, err
		}
		nu, err := url.Parse(next)
		if err != nil {
			return Download{}, fmt.Errorf("%s redirected to %q: %w", cur, next, err)
		}
		if nu.Scheme != "https" && start.Scheme == "https" {
			return Download{}, fmt.Errorf("%s redirected to %s without https: bento stopped the download", raw, next)
		}
		if !allowedHop(start.Hostname(), nu.Hostname()) {
			return Download{}, &RedirectError{URL: raw, From: start.Hostname(), To: nu.Hostname()}
		}
		d.Hops = append(d.Hops, Hop{From: cur, To: next, Status: status})
		cur = next
	}
	return Download{}, fmt.Errorf("%s redirected more than %d times", raw, maxHops)
}

func allowedHop(from, to string) bool {
	if from == to {
		return true
	}
	for _, s := range fileStorage[from] {
		if s == to {
			return true
		}
	}
	return false
}
