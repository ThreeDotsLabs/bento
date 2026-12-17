package mcp

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type AgentAuth struct {
	Proxy   *Proxy
	Now     func() time.Time
	Ready   func(ctx context.Context, t Target) error
	Deliver func(ctx context.Context, t Target, back *url.URL) (handled bool, err error)

	mu    sync.Mutex
	codes map[string]agentCode
}

const SwitchSentence = "MCP servers go through bento on this Mac: Settings › MCP Sign-ins › MCP servers, in bento. Choose Each agent on its own there to have agents sign in themselves."

var ErrSignInUnderWay = errors.New("the sign-in goes on in bento")

type agentCode struct {
	challenge, redirect string
	until               time.Time
}

const (
	agentCodeFor  = 10 * time.Minute
	agentTokenFor = 365 * 24 * time.Hour
	AgentAuthPoll = 2 * time.Second
)

type Where struct {
	Resource, Browser string
}

func (a *AgentAuth) Serve(w http.ResponseWriter, req *http.Request, t Target, at Where, sub string) {
	switch {
	case strings.HasPrefix(sub, "/.well-known/oauth-protected-resource"):
		writeJSON(w, http.StatusOK, map[string]any{
			"resource":                 at.Resource,
			"authorization_servers":    []string{at.Resource},
			"bearer_methods_supported": []string{"header"},
			"resource_name":            t.Server.Name + " through bento",
		})
	case strings.HasPrefix(sub, "/.well-known/oauth-authorization-server"), strings.HasPrefix(sub, "/.well-known/openid-configuration"):
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                at.Resource,
			"authorization_endpoint":                at.Browser + "/authorize",
			"token_endpoint":                        at.Resource + "/token",
			"registration_endpoint":                 at.Resource + "/register",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
			"client_id_metadata_document_supported": true,
		})
	case sub == "/register":
		a.register(w, req)
	case sub == "/authorize":
		a.authorize(w, req, t)
	case sub == "/token":
		a.token(w, req)
	default:
		http.NotFound(w, req)
	}
}

func (a *AgentAuth) register(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "register with POST", http.StatusMethodNotAllowed)
		return
	}
	var in map[string]any
	_ = json.NewDecoder(http.MaxBytesReader(w, req.Body, 64<<10)).Decode(&in)
	if in == nil {
		in = map[string]any{}
	}
	in["client_id"] = "bento-" + random(12)
	in["client_id_issued_at"] = a.now().Unix()
	in["token_endpoint_auth_method"] = "none"
	delete(in, "client_secret")
	writeJSON(w, http.StatusCreated, in)
}

func (a *AgentAuth) authorize(w http.ResponseWriter, req *http.Request, t Target) {
	q := req.URL.Query()
	redirect := q.Get("redirect_uri")
	back, err := url.Parse(redirect)
	if redirect == "" || err != nil || !loopback(back) {
		page(w, http.StatusBadRequest, "bento can't finish this sign-in", "", "It asked to go back to "+redirect+", which isn't an address on the agent's own machine.")
		return
	}
	if q.Get("response_type") != "code" || q.Get("code_challenge") == "" || cmp.Or(q.Get("code_challenge_method"), "plain") != "S256" {
		toClient(w, req, back, q.Get("state"), url.Values{"error": {"invalid_request"}, "error_description": {"bento takes the code grant with PKCE (S256)"}})
		return
	}
	ready := a.Ready
	if ready == nil {
		ready = a.Proxy.ReadyFor
	}
	err = ready(req.Context(), t)
	switch {
	case errors.Is(err, ErrSignInUnderWay):
		w.Header().Set("Retry-After", "2")
		page(w, http.StatusAccepted, "Sign in to "+t.Server.Name+" in bento", req.URL.String(),
			"Switch to bento: its sign-in to "+t.Server.Name+" waits on the agent's tab. Once you've signed in there, this page goes back to the agent by itself.",
			"Why in bento: the agent reaches "+t.Server.Name+" through bento, which keeps the sign-in in this Mac's Keychain and adds it to each call, so the agent never holds your token. bento renews it, and the same sign-in serves every agent and sandbox.",
			SwitchSentence)
		return
	case err != nil:
		toClient(w, req, back, q.Get("state"), url.Values{"error": {"access_denied"}, "error_description": {err.Error()}})
		return
	}
	code := random(24)
	a.mu.Lock()
	if a.codes == nil {
		a.codes = map[string]agentCode{}
	}
	now := a.now()
	for k, c := range a.codes {
		if now.After(c.until) {
			delete(a.codes, k)
		}
	}
	a.codes[code] = agentCode{challenge: q.Get("code_challenge"), redirect: redirect, until: now.Add(agentCodeFor)}
	a.mu.Unlock()
	if a.Deliver != nil {
		to := withValues(back, q.Get("state"), url.Values{"code": {code}})
		handled, err := a.Deliver(req.Context(), t, to)
		switch {
		case handled && err != nil:
			page(w, http.StatusBadGateway, "bento couldn't hand the sign-in back to the agent", "", err.Error()+" Choose Authenticate in the agent again: bento is signed in to "+t.Server.Name+", so it goes at once.")
			return
		case handled:
			page(w, http.StatusOK, t.Server.Name+" is ready", "", "bento handed the sign-in back to the agent. You can close this tab.")
			return
		}
	}
	toClient(w, req, back, q.Get("state"), url.Values{"code": {code}})
}

func DeliverOver(conn io.ReadWriteCloser, back *url.URL) error {
	defer conn.Close()
	req, err := http.NewRequest(http.MethodGet, back.String(), nil)
	if err != nil {
		return err
	}
	req.Close = true
	if err := req.Write(conn); err != nil {
		return fmt.Errorf("the agent's sign-in didn't take bento's answer: %w", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		return fmt.Errorf("the agent's sign-in didn't answer bento: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("the agent's sign-in answered %d: it may have stopped waiting", resp.StatusCode)
	}
	return nil
}

func (a *AgentAuth) token(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "ask for a token with POST", http.StatusMethodNotAllowed)
		return
	}
	if err := req.ParseForm(); err != nil {
		agentTokenError(w, "invalid_request", err.Error())
		return
	}
	switch req.PostForm.Get("grant_type") {
	case "refresh_token":
		a.tokens(w)
	case "authorization_code":
		code := req.PostForm.Get("code")
		a.mu.Lock()
		c, ok := a.codes[code]
		delete(a.codes, code)
		a.mu.Unlock()
		switch {
		case !ok || a.now().After(c.until):
			agentTokenError(w, "invalid_grant", "bento doesn't know this code (it ran out, or bento restarted): sign in again; it goes at once now")
		case req.PostForm.Get("redirect_uri") != "" && req.PostForm.Get("redirect_uri") != c.redirect:
			agentTokenError(w, "invalid_grant", "the code was given for another redirect_uri")
		case s256(req.PostForm.Get("code_verifier")) != c.challenge:
			agentTokenError(w, "invalid_grant", "the code_verifier doesn't match the code_challenge")
		default:
			a.tokens(w)
		}
	default:
		agentTokenError(w, "unsupported_grant_type", "bento gives tokens for authorization_code and refresh_token")
	}
}

func (a *AgentAuth) tokens(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  "bento-" + random(24),
		"token_type":    "Bearer",
		"expires_in":    int(agentTokenFor / time.Second),
		"refresh_token": "bento-" + random(24),
	})
}

func (a *AgentAuth) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (p *Proxy) ReadyFor(ctx context.Context, t Target) error {
	key := t.Key()
	p.mu.Lock()
	run := p.readying[key]
	if run != nil {
		select {
		case <-run.done:
			delete(p.readying, key)
			p.mu.Unlock()
			return run.err
		default:
			p.mu.Unlock()
			return ErrSignInUnderWay
		}
	}
	p.mu.Unlock()
	_, err := p.ListTools(ctx, t)
	var refused *KeyRefused
	switch {
	case errors.As(err, &refused):
		return fmt.Errorf("%s refused the key bento keeps for %s: change it in bento, Settings › MCP Sign-ins", refused.Host, refused.Server)
	case !errors.Is(err, ErrSignIn):
		return nil
	}
	if p.Holder == nil {
		return err
	}
	run = &readyRun{done: make(chan struct{})}
	p.mu.Lock()
	if other := p.readying[key]; other != nil {
		p.mu.Unlock()
		return ErrSignInUnderWay
	}
	if p.readying == nil {
		p.readying = map[string]*readyRun{}
	}
	p.readying[key] = run
	p.mu.Unlock()
	crash.Go("signing an agent in", func() {
		defer close(run.done)
		run.err = p.Holder.SignIn(context.WithoutCancel(ctx), t, "", func(string) {})
	})
	select {
	case <-run.done:
		p.mu.Lock()
		delete(p.readying, key)
		p.mu.Unlock()
		return run.err
	case <-time.After(AgentAuthPoll / 2):
		return ErrSignInUnderWay
	}
}

type readyRun struct {
	done chan struct{}
	err  error
}

func loopback(u *url.URL) bool {
	if u.Scheme != "http" {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func toClient(w http.ResponseWriter, req *http.Request, back *url.URL, state string, v url.Values) {
	http.Redirect(w, req, withValues(back, state, v).String(), http.StatusFound)
}

func withValues(back *url.URL, state string, v url.Values) *url.URL {
	q := back.Query()
	for k, vs := range v {
		q[k] = vs
	}
	if state != "" {
		q.Set("state", state)
	}
	u := *back
	u.RawQuery = q.Encode()
	return &u
}

func agentTokenError(w http.ResponseWriter, code, why string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": code, "error_description": why})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func page(w http.ResponseWriter, status int, title, again string, lines ...string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	refresh := ""
	if again != "" {
		refresh = `<meta http-equiv="refresh" content="2;url=` + html.EscapeString(again) + `">`
	}
	_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><meta charset="utf-8">` + refresh + `<title>` + html.EscapeString(title) + `</title>` +
		`<style>body{font:15px/1.5 -apple-system,Inter,sans-serif;background:#1f2024;color:#e6e6e6;display:flex;align-items:center;justify-content:center;height:90vh}main{max-width:34em}h1{font-size:18px}p+p{color:#9a9ca3;font-size:13px}</style>` +
		`</head><body><main><h1>` + html.EscapeString(title) + `</h1>` + paragraphs(lines) + `</main></body></html>`))
}

func paragraphs(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString("<p>" + html.EscapeString(l) + "</p>")
	}
	return b.String()
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
