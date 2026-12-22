package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
)

type AccessFunc func(ctx context.Context, id string, fresh bool) (string, error)

type RefuseFunc func(w http.ResponseWriter, code int, kind, msg string)

type CarriedRefusal struct{ Msg string }

func (e CarriedRefusal) Error() string { return e.Msg }

const carriedMaxBody = 256 << 20

func ThroughBentoHandler(host string, to *url.URL, base http.RoundTripper, access AccessFunc, refuse RefuseFunc) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, host
			if to != nil {
				pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
			}
			pr.Out.Header.Del("Proxy-Authorization")
			if carriedConfig(pr.Out) {
				pr.Out.Header.Del("Accept-Encoding")
			}
		},
		Transport:      &standInTransport{access: access, base: base},
		ModifyResponse: carriedAnswer,
		FlushInterval:  -1,
		ErrorLog:       log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(r.Context().Err(), context.Canceled) {
				return
			}
			var cr CarriedRefusal
			if errors.As(err, &cr) {
				refuse(w, http.StatusUnauthorized, "authentication_error", cr.Msg)
				return
			}
			refuse(w, http.StatusBadGateway, "api_error", "bento couldn't reach "+host+": "+err.Error())
		},
	}
}

func carriedConfig(r *http.Request) bool {
	_, standIn := StandInID(r.Header.Get("Authorization"))
	return standIn && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/api/v2/config")
}

func carriedAnswer(resp *http.Response) error {
	if resp.Request == nil || !carriedConfig(resp.Request) || resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Encoding") != "" {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	resp.Body.Close()
	if err != nil {
		return err
	}
	b = ThroughBentoConfig(b)
	resp.Body = io.NopCloser(bytes.NewReader(b))
	resp.ContentLength = int64(len(b))
	resp.Header.Set("Content-Length", strconv.Itoa(len(b)))
	return nil
}

type standInTransport struct {
	access AccessFunc
	base   http.RoundTripper
}

func (t *standInTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	id, ok := StandInID(r.Header.Get("Authorization"))
	if !ok {
		return t.base.RoundTrip(r)
	}
	if !carriedPath(r.URL.Path) {
		return nil, CarriedRefusal{"bento puts this Mac's OpenCode sign-in only on OpenCode's console, models and usage, not on " + r.URL.Path}
	}
	var body []byte
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, carriedMaxBody+1))
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		if len(b) > carriedMaxBody {
			return nil, errors.New("request too large to send through bento")
		}
		body = b
	}
	send := func(fresh bool) (*http.Response, error) {
		tok, err := t.access(r.Context(), id, fresh)
		if err != nil {
			return nil, CarriedRefusal{err.Error()}
		}
		out := r.Clone(r.Context())
		out.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			out.Body, out.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		}
		resp, err := t.base.RoundTrip(out)
		if resp != nil {
			resp.Request = r
		}
		return resp, err
	}
	resp, err := send(false)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	resp.Body.Close()
	return send(true)
}

func carriedPath(path string) bool {
	return strings.HasPrefix(path, "/console/") || strings.HasPrefix(path, "/inference/") || path == opencodeGoUsagePath
}

const opencodeGoUsagePath = "/zen/go/v1/usage"
