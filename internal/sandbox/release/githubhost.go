package release

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

func GitHubHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Port() != "" {
		return false
	}
	if u.Host != u.Hostname() {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || host == "api.github.com" || host == "codeload.github.com" ||
		strings.HasSuffix(host, ".githubusercontent.com")
}

var errTooManyRedirects = errors.New("stopped after 10 redirects")

func KeepSignIn(names []string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errTooManyRedirects
		}
		from := via[0].URL
		if req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Host, from.Host) {
			for _, n := range names {
				req.Header.Del(n)
			}
		}
		return nil
	}
}
