package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ProbeOutcome int

const (
	ProbeInconclusive ProbeOutcome = iota
	ProbeMatched
	ProbeOther
)

type ProbeResult struct {
	Outcome ProbeOutcome
	Kind    Kind
	Err     error
}

var ErrProbeRedirect = errors.New("it redirected to a sign-in page")

const (
	probeTimeout      = 5 * time.Second
	probeMaxRedirects = 3
	probeMaxBodyBytes = 64 << 10
)

func ProbeHost(ctx context.Context, client *http.Client, host string) ProbeResult {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || strings.ContainsAny(h, "/ \t\r\n") {
		return ProbeResult{Outcome: ProbeInconclusive, Kind: KindUnknown, Err: fmt.Errorf("invalid host %q", host)}
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	var hc http.Client
	if client != nil {
		hc = *client
	}
	hc.Jar = nil
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > probeMaxRedirects {
			return fmt.Errorf("too many redirects on %s", h)
		}
		if req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Hostname(), h) {
			return ErrProbeRedirect
		}
		req.Header.Del("Authorization")
		req.Header.Del("Cookie")
		return nil
	}

	res, status, hdr, body := probeGET(ctx, &hc, h, "/api/v4/version", "application/json")
	if res != nil {
		return *res
	}
	if matchesGitLab(status, hdr, body) {
		return ProbeResult{Outcome: ProbeMatched, Kind: KindGitLab}
	}

	res, status, hdr, _ = probeGET(ctx, &hc, h, "/api/v3/meta", "application/vnd.github+json")
	if res != nil {
		return *res
	}
	if matchesGHES(status, hdr) {
		return ProbeResult{Outcome: ProbeMatched, Kind: KindGitHubEnterprise}
	}

	return ProbeResult{Outcome: ProbeOther, Kind: KindOther}
}

func probeGET(ctx context.Context, hc *http.Client, host, path, accept string) (inconclusive *ProbeResult, status int, hdr http.Header, body []byte) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+path, nil)
	if err != nil {
		return &ProbeResult{Outcome: ProbeInconclusive, Kind: KindUnknown, Err: err}, 0, nil, nil
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "bento")

	resp, err := hc.Do(req)
	if err != nil {
		if errors.Is(err, ErrProbeRedirect) {
			err = ErrProbeRedirect
		}
		return &ProbeResult{Outcome: ProbeInconclusive, Kind: KindUnknown, Err: err}, 0, nil, nil
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(io.LimitReader(resp.Body, probeMaxBodyBytes))
	if resp.StatusCode >= 500 {
		return &ProbeResult{
			Outcome: ProbeInconclusive,
			Kind:    KindUnknown,
			Err:     fmt.Errorf("%s answered %d", host, resp.StatusCode),
		}, resp.StatusCode, resp.Header, body
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return &ProbeResult{
			Outcome: ProbeInconclusive,
			Kind:    KindUnknown,
			Err:     ErrProbeRedirect,
		}, resp.StatusCode, resp.Header, body
	}
	return nil, resp.StatusCode, resp.Header, body
}

func isProbeHeaderStatus(status int) bool {
	return (status >= 200 && status < 300) || status == http.StatusUnauthorized || status == http.StatusForbidden
}

func matchesGitLab(status int, hdr http.Header, body []byte) bool {
	if isProbeHeaderStatus(status) {
		if hdr.Get("X-Gitlab-Meta") != "" || hdr.Get("X-Gitlab-Feature-Category") != "" {
			return true
		}
	}
	if status == http.StatusOK {
		var v struct {
			Version  string `json:"version"`
			Revision string `json:"revision"`
		}
		if json.Unmarshal(body, &v) == nil && strings.TrimSpace(v.Version) != "" && strings.TrimSpace(v.Revision) != "" {
			return true
		}
	}
	return false
}

func matchesGHES(status int, hdr http.Header) bool {
	if isProbeHeaderStatus(status) && hdr.Get("X-GitHub-Enterprise-Version") != "" {
		return true
	}
	if status == http.StatusOK {
		mt := strings.ToLower(strings.TrimSpace(hdr.Get("X-GitHub-Media-Type")))
		if strings.HasPrefix(mt, "github.v3") {
			return true
		}
	}
	return false
}
