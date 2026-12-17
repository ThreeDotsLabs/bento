package mcp

import (
	"errors"
	"net/url"
	"strconv"
	"time"
)

const BrowserShim = "xdg-open"

const BrowserOpenFor = 5 * time.Minute

type BrowserPage struct {
	URL  string
	Host string
	Port int
}

func BrowserSignIn(raw string) (BrowserPage, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return BrowserPage{}, errors.New("bento opens only a sign-in page from a sandbox, and this isn't an address")
	}
	if u.Scheme != "https" {
		return BrowserPage{}, errors.New("bento opens only an https sign-in page from a sandbox, not " + u.Scheme)
	}
	back := u.Query().Get("redirect_uri")
	if back == "" {
		return BrowserPage{}, errors.New("bento opens only a sign-in page from a sandbox: this one has no way back (redirect_uri) to the agent")
	}
	r, err := url.Parse(back)
	if err != nil || r.Scheme != "http" || r.Hostname() != "localhost" && r.Hostname() != "127.0.0.1" {
		return BrowserPage{}, errors.New("bento opens only a sign-in page from a sandbox whose way back is the agent's own localhost, not " + back)
	}
	port, err := strconv.Atoi(r.Port())
	if err != nil || port < 1024 || port > 65535 {
		return BrowserPage{}, errors.New("bento opens only a sign-in page from a sandbox whose way back names a port of the agent's localhost (1024–65535), not " + back)
	}
	return BrowserPage{URL: raw, Host: u.Hostname(), Port: port}, nil
}
