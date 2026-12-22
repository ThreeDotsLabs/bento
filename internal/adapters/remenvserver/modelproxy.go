package remenvserver

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/intercept"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const AgentModelSocket = "/run/bento/model.sock"

const AgentStandIn = "bento-puts-this-hosts-sign-in-here"

var modelUpstream = "https://api.anthropic.com"

const maxModelBody = 64 << 20

const maxResponsesBody = 16 << 20

var modelID = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func modelPath(r *http.Request) (string, bool) {
	target, _, _ := strings.Cut(r.RequestURI, "?")
	if r.URL.RawPath != "" || strings.Contains(target, "%") {
		return "", false
	}
	p, m := r.URL.Path, r.Method
	switch {
	case p == "/v1/messages" && m == http.MethodPost:
		return "/v1/messages", true
	case p == "/v1/messages/count_tokens" && m == http.MethodPost:
		return "/v1/messages/count_tokens", true
	case p == "/v1/models" && m == http.MethodGet:
		return "/v1/models", true
	case p == "/api/hello" && (m == http.MethodGet || m == http.MethodHead):
		return "/api/hello", true
	case m == http.MethodGet:
		id, ok := strings.CutPrefix(p, "/v1/models/")
		if ok && id != "." && id != ".." && modelID.MatchString(id) {
			return "/v1/models/" + id, true
		}
	}
	return "", false
}

func (s *Server) modelSocket(uid uint32, device string, route modelRoute) (string, func(), error) {
	ln, p, remove, err := s.agentSocket("model", "m.sock", uid)
	if err != nil {
		return "", nil, err
	}
	if ls, ok := s.socks.get(p); ok {
		ls.device = device
		ls.state = route
	}
	stop := s.serveModel(ln, uid, device, route)
	return p, func() {
		stop()
		remove()
	}, nil
}

func (s *Server) serveModel(ln net.Listener, uid uint32, device string, route modelRoute) func() {
	handler := s.gatedAnswers(route.owner, s.countedModel(device, route))
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 30 * time.Second}
	go func() {
		defer s.recovered("an agent's model socket", func() { _ = ln.Close() })
		_ = srv.Serve(limitConns(peerOnly{ln, uid}, modelConns, modelIdle))
	}()
	return func() { _ = srv.Close() }
}

type peerOnly struct {
	net.Listener
	uid uint32
}

func (l peerOnly) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if uc, ok := c.(*net.UnixConn); ok {
			if peer, err := PeerUID(uc); err == nil && uint32(peer) == l.uid {
				return c, nil
			}
		}
		_ = c.Close()
	}
}

func (s *Server) modelHandler(device string, acc *remenvv1.AgentAccount) http.Handler {
	if acc.GetAgent() == "codex" {
		return s.responsesHandler(device, acc)
	}
	return s.anthropicHandler(device, acc)
}

func (s *Server) anthropicHandler(device string, acc *remenvv1.AgentAccount) http.Handler {
	anthropic, _ := url.Parse(modelUpstream)
	var gw http.RoundTripper
	var gwOnce sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refuse := func(code int, kind, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":%q}}`, kind, "bento: "+msg)
		}
		if r.Header.Get("Authorization") != "Bearer "+AgentStandIn && r.Header.Get("X-Api-Key") != AgentStandIn {
			refuse(http.StatusUnauthorized, "authentication_error", "this agent's requests carry bento's stand-in only")
			return
		}
		p, ok := modelPath(r)
		if !ok {
			refuse(http.StatusForbidden, "permission_error", "bento passes only the model's requests, not "+r.Method+" "+r.URL.Path)
			return
		}
		up, header, value := anthropic, "Authorization", ""
		var transport http.RoundTripper
		if signInAccount(acc) {
			refuse(http.StatusForbidden, "permission_error", "a Claude plan signed in on this machine goes to Anthropic itself, not through bento's model socket")
			return
		}
		if !keyAccount(acc) {
			refuse(http.StatusUnauthorized, "authentication_error", "this agent has no account's key here: a Claude plan signs in on this machine itself")
			return
		}
		k, ok := s.keys.get(device, acc.GetId())
		if !ok {
			refuse(http.StatusUnauthorized, "authentication_error", "this remote environment holds no key for this agent's account: hand it over on its page")
			return
		}
		if k.agent == "codex" || k.kind == remenv.KeyChatGPT {
			refuse(http.StatusForbidden, "permission_error", "this account's key was handed over for Codex, not Claude Code")
			return
		}
		if k.kind == remenv.KeyOpencode {
			refuse(http.StatusForbidden, "permission_error", "this sign-in is OpenCode's own: it goes to opencode.ai alone")
			return
		}
		switch k.kind {
		case remenv.KeyGateway:
			gwOnce.Do(func() { gw = gatewayTransport() })
			up, header, value, transport = k.gateway, "Authorization", "Bearer "+k.key, gw
		default:
			header, value = "X-Api-Key", k.key
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(up)
				pr.Out.URL.Path, pr.Out.URL.RawPath = up.Path+p, ""
				pr.Out.Host = up.Host
				pr.Out.Header.Del("Authorization")
				pr.Out.Header.Del("X-Api-Key")
				pr.Out.Header.Del("Accept-Encoding")
				pr.Out.Header.Set(header, value)
			},
			Transport: transport,
			ModifyResponse: func(resp *http.Response) error {
				kept := http.Header{}
				copyAnswerHeader(kept, resp.Header)
				resp.Header = kept
				return nil
			},
			FlushInterval: -1,
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxModelBody)
		proxy.ServeHTTP(w, r)
	})
}

var silent = log.New(io.Discard, "", 0)

func forwardModel(ctx context.Context, ln net.Listener, sock string) {
	defer keptOn(func() { _ = ln.Close() })
	own := ln.Addr().String()
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: "model"})
		},
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		}},
		FlushInterval: -1,
		ErrorLog:      silent,
	}
	srv := &http.Server{ReadHeaderTimeout: 30 * time.Second, ErrorLog: silent, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != own {
			w.WriteHeader(http.StatusMisdirectedRequest)
			return
		}
		proxy.ServeHTTP(w, r)
	})}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	_ = srv.Serve(ln)
}

const (
	modelConns = 16
	modelIdle  = 2 * time.Minute
)

func limitConns(ln net.Listener, n int, idle time.Duration) net.Listener {
	return &connLimit{Listener: ln, slots: make(chan struct{}, n), idle: idle}
}

type connLimit struct {
	net.Listener
	slots chan struct{}
	idle  time.Duration
}

func (l *connLimit) Accept() (net.Conn, error) {
	l.slots <- struct{}{}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	return &idleConn{Conn: c, idle: l.idle, release: func() { <-l.slots }}, nil
}

type idleConn struct {
	net.Conn
	idle    time.Duration
	once    sync.Once
	release func()
}

func (c *idleConn) Read(b []byte) (int, error) {
	_ = c.SetReadDeadline(time.Now().Add(c.idle))
	return c.Conn.Read(b)
}

func (c *idleConn) Close() error {
	c.once.Do(c.release)
	return c.Conn.Close()
}

func (s *Server) countedModel(device string, route modelRoute) http.Handler {
	if len(route.providers) == 0 {
		return s.accountModel(device, route)
	}
	providers := s.providersHandler(device, route.providers, route.owner)
	if !route.shell {
		return providers
	}
	own := s.accountModel(device, route)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if slices.ContainsFunc(route.providers, func(p *remenvv1.ProviderAccount) bool { return p.GetProvider() == name }) {
			providers.ServeHTTP(w, r)
			return
		}
		own.ServeHTTP(w, r)
	})
}

func (s *Server) accountModel(device string, route modelRoute) http.Handler {
	if route.acc.GetAgent() == "codex" {
		return s.countedAnswers(device, route.owner, route.acc.GetId(), intercept.Responses{}, responsesAnswer, s.modelHandler(device, route.acc))
	}
	return s.countedAnswers(device, route.owner, route.acc.GetId(), intercept.Claude{}, anthropicAnswer, s.modelHandler(device, route.acc))
}

func copyAnswerHeader(to, from http.Header) {
	for name, vs := range from {
		if answerHeader(name) {
			to[name] = append([]string(nil), vs...)
		}
	}
}

func answerHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Content-Type", "Content-Length", "Content-Encoding", "Cache-Control", "Retry-After",
		"Request-Id", "X-Request-Id", "X-Should-Retry", "X-Reasoning-Included":
		return true
	}
	for _, prefix := range []string{"Anthropic-", "Openai-", "X-Codex-", "X-Ratelimit-"} {
		if strings.HasPrefix(http.CanonicalHeaderKey(name), prefix) {
			return true
		}
	}
	return false
}
