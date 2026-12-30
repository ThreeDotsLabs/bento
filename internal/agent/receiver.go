package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"github.com/ThreeDotsLabs/bento/internal/noio"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Event struct {
	PaneID          core.ID
	At              time.Time
	SessionID       string
	Hook            string
	AgentID         string
	AgentType       string
	SubagentEnded   string
	Notification    string
	Prompt          string
	Source          string
	Reason          string
	Cwd             string
	ToolName        string
	ToolUseID       string
	ToolPath        string
	ToolCommand     string
	ToolDescription string
	ToolOutput      string
	Failed          bool
	StopFailed      bool
	StopRefused     bool
	ToolResponse    json.RawMessage
	ToolCron        string
	Questions       []string
	Plan            string
	Message         string
	Reply           string
	Running         []string
	SessionName     string
	Model           string
	ContextUsed     int
	Effort          string
	Cost            float64
	CostKnown       bool
	APIDuration     time.Duration
	Limits          []core.UsageLimit
	Agent           core.AgentKind
	Up              bool
}

type Receiver struct {
	ln             net.Listener
	also           map[string]net.Listener
	socket         string
	socketLn       net.Listener
	ended          bool
	inAddr         string
	srv            *http.Server
	onEvent        func()
	now            func() time.Time
	OnActivate     func()
	OnRestart      func(claim string) bool
	OnOpen         func(claim, folder string) (line string, code int, ok bool)
	mcp            func(paneID core.ID, w http.ResponseWriter, req *http.Request)
	key            func(ctx context.Context, paneID core.ID) (string, error)
	anthropic      func(paneID core.ID, path string, w http.ResponseWriter, req *http.Request)
	responses      func(paneID core.ID, path string, w http.ResponseWriter, req *http.Request)
	typed          func(ctx context.Context, paneID core.ID, req TypedRequest) (TypedLaunch, error)
	connect        func(paneID core.ID, w http.ResponseWriter, req *http.Request)
	ships          func(paneID core.ID) bool
	turnNotes      func(paneID core.ID) string
	rewake         func(paneID core.ID) string
	promptNote     func(paneID core.ID) string
	pushOff        func(paneID core.ID) string
	sessionContext func(paneID core.ID) string
	refusal        func(ev Event) string
	ask            func(ctx context.Context, paneID core.ID, payload []byte) []byte
	proxy          func(paneID core.ID, server string, w http.ResponseWriter, req *http.Request)
	proxyAuth      func(paneID core.ID, server string, at ProxyAuthAt, w http.ResponseWriter, req *http.Request)
	mcpConfig      func(core.ID, http.ResponseWriter, *http.Request)
	mcpSandbox     func(core.ID, http.ResponseWriter, *http.Request)

	counter Counter
	closed  context.Context
	close   context.CancelFunc

	mu            sync.Mutex
	hooks         map[string]core.ID
	tools         map[string]core.ID
	panes         map[core.ID]Tokens
	aliases       map[core.ID]map[string]string
	boots         map[string]boot
	queue         []Event
	channels      map[core.ID]*channelConn
	codexControls map[core.ID]*codexRemote
}

func Listen(onEvent func()) (*Receiver, error) {
	noio.Check("net")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening for agent hooks: %w", err)
	}
	r := &Receiver{ln: ln, onEvent: onEvent, now: time.Now, hooks: map[string]core.ID{}, tools: map[string]core.ID{}, panes: map[core.ID]Tokens{}, boots: map[string]boot{}}
	r.srv = &http.Server{Handler: crash.Handler("answering an agent", http.HandlerFunc(r.serve)), ReadHeaderTimeout: 5 * time.Second}
	r.serveOn(ln)
	return r, nil
}

const (
	relistenWait = 100 * time.Millisecond
	relistenMax  = 30 * time.Second
)

func (r *Receiver) serveOn(ln net.Listener) {
	crash.Go("receiving agent hooks", func() {
		network, addr := ln.Addr().Network(), ln.Addr().String()
		wait := relistenWait
		for {
			began := time.Now()
			err := r.srv.Serve(ln)
			if errors.Is(err, http.ErrServerClosed) {
				return
			}
			if time.Since(began) > relistenMax {
				wait = relistenWait
			}
			slog.Warn("agent hooks: the listener failed; listening again", "address", addr, "error", err)
			for {
				time.Sleep(wait)
				wait = min(2*wait, relistenMax)
				r.mu.Lock()
				ended := r.ended
				r.mu.Unlock()
				if ended {
					return
				}
				next, err := relisten(network, addr)
				if err == nil {
					ln = next
					break
				}
			}
			r.mu.Lock()
			if network == "unix" {
				r.socketLn = ln
			}
			r.mu.Unlock()
		}
	})
}

func relisten(network, addr string) (net.Listener, error) {
	noio.Check("net")
	if network != "unix" {
		return net.Listen(network, addr)
	}
	_ = os.Remove(addr)
	ln, err := net.Listen(network, addr)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(addr, 0o666); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return ln, nil
}

func (r *Receiver) AlsoOn(ip string) error {
	if r.ln == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.also == nil {
		r.also = map[string]net.Listener{}
	}
	if _, ok := r.also[ip]; ok {
		return nil
	}
	noio.Check("net")
	ln, err := net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(r.Port())))
	if err != nil {
		return fmt.Errorf("listening for agent hooks on %s: %w", ip, err)
	}
	r.also[ip] = ln
	r.serveOn(ln)
	return nil
}

func (r *Receiver) AlsoServe(ln net.Listener) {
	if r.srv == nil {
		return
	}
	r.mu.Lock()
	if ln.Addr().Network() == "unix" {
		r.socket, r.socketLn = ln.Addr().String(), ln
	}
	r.mu.Unlock()
	r.serveOn(ln)
}

func (r *Receiver) KeepSocket() {
	r.mu.Lock()
	path, ln := r.socket, r.socketLn
	r.mu.Unlock()
	if ln == nil {
		return
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	_ = ln.Close()
}

func (r *Receiver) Socket() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.socket
}

func (r *Receiver) Addr() string {
	if r.ln == nil {
		if r.inAddr != "" {
			return r.inAddr
		}
		return inProcessAddr
	}
	return r.ln.Addr().String()
}

func (r *Receiver) Listening() bool { return r.ln != nil }

type Tokens struct{ Hook, Tools string }

func (t Tokens) HookURL(base string) string { return base + "/hook/" + t.Hook }

func (t Tokens) ToolsURL(base string) string {
	if t.Tools == "" {
		return ""
	}
	return base + "/mcp/" + t.Tools
}

func (r *Receiver) Base() string { return "http://" + r.Addr() }

func (r *Receiver) Port() int {
	if r.ln == nil {
		_, port, _ := net.SplitHostPort(r.Addr())
		n, _ := strconv.Atoi(port)
		return n
	}
	return r.ln.Addr().(*net.TCPAddr).Port
}

func (r *Receiver) Issue(paneID core.ID, tools bool) Tokens {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forget(paneID)
	t := Tokens{Hook: newToken()}
	r.hooks[t.Hook] = paneID
	if tools {
		t.Tools = newToken()
		r.tools[t.Tools] = paneID
	}
	r.panes[paneID] = t
	return t
}

func (r *Receiver) Adopt(paneID core.ID, t Tokens) {
	if t.Hook == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if had, ok := r.panes[paneID]; ok && had.Hook == t.Hook {
		delete(r.tools, had.Tools)
	} else {
		r.forget(paneID)
	}
	r.hooks[t.Hook] = paneID
	if t.Tools != "" {
		r.tools[t.Tools] = paneID
	}
	r.panes[paneID] = t
}

func (r *Receiver) TokensOf(paneID core.ID) (Tokens, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.panes[paneID]
	return t, ok
}

func (r *Receiver) IssuedTokens() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, t := range r.panes {
		for _, tok := range []string{t.Hook, t.Tools} {
			if tok != "" {
				out = append(out, tok)
			}
		}
	}
	return out
}

func (r *Receiver) Grant(paneID core.ID, tools bool) Tokens {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.panes[paneID]
	if !ok {
		return Tokens{}
	}
	delete(r.tools, t.Tools)
	t.Tools = ""
	if tools {
		t.Tools = newToken()
		r.tools[t.Tools] = paneID
	}
	r.panes[paneID] = t
	return t
}

func (r *Receiver) SetTyped(h func(ctx context.Context, paneID core.ID, req TypedRequest) (TypedLaunch, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.typed = h
}

func (r *Receiver) Deliver(t Tokens, event string, body []byte) []byte {
	return r.DeliverCtx(context.Background(), t, event, body)
}

func (r *Receiver) DeliverCtx(ctx context.Context, t Tokens, event string, body []byte) []byte {
	if !hookevent.Sent(event) && event != HookBlocked {
		return nil
	}
	req := httptest.NewRequest(http.MethodPost, "/hook/"+t.Hook+"/"+event, bytes.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.serve(rec, req)
	return rec.Body.Bytes()
}

func (r *Receiver) Register(paneID core.ID) string {
	return r.Issue(paneID, false).HookURL(r.Base())
}

func newToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func (r *Receiver) forget(paneID core.ID) {
	if control := r.codexControls[paneID]; control != nil {
		_ = control.Close()
		delete(r.codexControls, paneID)
	}
	delete(r.aliases, paneID)
	if t, ok := r.panes[paneID]; ok {
		delete(r.hooks, t.Hook)
		delete(r.tools, t.Tools)
		delete(r.panes, paneID)
	}
}

func (r *Receiver) SetMCP(h func(paneID core.ID, w http.ResponseWriter, req *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mcp = h
}

func (r *Receiver) SetAsk(h func(ctx context.Context, paneID core.ID, payload []byte) []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ask = h
}

const MCPProxyPath = "/mcp-proxy/"

func (r *Receiver) SetProxy(h func(paneID core.ID, server string, w http.ResponseWriter, req *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.proxy = h
}

type ProxyAuthAt struct {
	Sub, Resource, Path string
}

func (r *Receiver) SetProxyAuth(h func(paneID core.ID, server string, at ProxyAuthAt, w http.ResponseWriter, req *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.proxyAuth = h
}

type agentPathKey struct{}

func (r *Receiver) serveProxyAuth(w http.ResponseWriter, req *http.Request, parts []string) bool {
	var tok, server, sub string
	switch {
	case len(parts) == 6 && parts[0] == ".well-known" && parts[2] == "hook" && "/"+parts[4]+"/" == MCPProxyPath:
		tok, server, sub = parts[3], parts[5], "/.well-known/"+parts[1]
	case len(parts) >= 5 && parts[0] == "hook" && "/"+parts[2]+"/" == MCPProxyPath:
		tok, server, sub = parts[1], parts[3], "/"+strings.Join(parts[4:], "/")
	default:
		return false
	}
	r.mu.Lock()
	paneID, ok := r.hooks[tok]
	handler := r.proxyAuth
	r.mu.Unlock()
	if !ok || handler == nil {
		http.NotFound(w, req)
		return true
	}
	path := "/hook/" + tok + MCPProxyPath + server
	agentPath := path
	if p, ok := req.Context().Value(agentPathKey{}).(string); ok {
		agentPath = p
	}
	handler(paneID, server, ProxyAuthAt{Sub: sub, Resource: "http://" + req.Host + agentPath, Path: path}, w, req)
	return true
}

func (r *Receiver) SetKey(h func(ctx context.Context, paneID core.ID) (string, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.key = h
}

const AnthropicPath = "/anthropic"

const ResponsesPath = "/responses"

func (r *Receiver) SetResponses(h func(paneID core.ID, path string, w http.ResponseWriter, req *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.responses = h
}

func (r *Receiver) SetAnthropic(h func(paneID core.ID, path string, w http.ResponseWriter, req *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.anthropic = h
}

func (r *Receiver) SetConnect(h func(paneID core.ID, w http.ResponseWriter, req *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.connect = h
}

const ProxyUser = "bento"

func ProxyURL(hookURL string) string {
	u, err := url.Parse(hookURL)
	if err != nil {
		return ""
	}
	tok := strings.TrimPrefix(u.Path, "/hook/")
	if tok == u.Path || tok == "" || strings.Contains(tok, "/") {
		return ""
	}
	return (&url.URL{Scheme: "http", User: url.UserPassword(ProxyUser, tok), Host: u.Host}).String()
}

func (r *Receiver) serveConnect(w http.ResponseWriter, req *http.Request) {
	user, tok, ok := proxyAuth(req.Header.Get("Proxy-Authorization"))
	r.mu.Lock()
	paneID, known := r.hooks[tok]
	handler := r.connect
	r.mu.Unlock()
	if !ok || user != ProxyUser || !known {
		w.Header().Set("Proxy-Authenticate", `Basic realm="bento"`)
		http.Error(w, "bento's proxy is for the agents bento starts", http.StatusProxyAuthRequired)
		return
	}
	if handler == nil {
		http.Error(w, "bento's proxy is off", http.StatusMethodNotAllowed)
		return
	}
	handler(paneID, w, req)
}

func proxyAuth(h string) (user, pass string, ok bool) {
	scheme, enc, found := strings.Cut(h, " ")
	if !found || !strings.EqualFold(scheme, "Basic") {
		return "", "", false
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(enc))
	if err != nil {
		return "", "", false
	}
	return strings.Cut(string(b), ":")
}

type boot struct {
	payload []byte
	before  func() error
}

func (r *Receiver) SetBoot(payload []byte, before func() error) string {
	tok := newToken()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.boots[tok] = boot{payload: payload, before: before}
	return tok
}

func (r *Receiver) ReplaceBoot(token string, payload []byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.boots[token]
	if !ok {
		return false
	}
	b.payload = payload
	r.boots[token] = b
	return true
}

func (r *Receiver) DropBoot(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.boots, token)
}

func (r *Receiver) Unregister(paneID core.ID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forget(paneID)
}

func (r *Receiver) Drain() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.queue
	r.queue = nil
	return out
}

func (r *Receiver) Publish(ev Event) bool {
	r.mu.Lock()
	if _, ok := r.panes[ev.PaneID]; !ok || ev.Hook == "" {
		r.mu.Unlock()
		return false
	}
	if ev.At.IsZero() {
		ev.At = r.now()
	}
	r.queue = append(r.queue, ev)
	r.mu.Unlock()
	if r.onEvent != nil {
		r.onEvent()
	}
	return true
}

func (r *Receiver) Close() error {
	r.end()
	if r.srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return r.srv.Shutdown(ctx)
}

func (r *Receiver) CloseNow() error {
	r.end()
	if r.srv == nil {
		return nil
	}
	return r.srv.Close()
}

func (r *Receiver) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = true
	for _, control := range r.codexControls {
		_ = control.Close()
	}
	if r.close != nil {
		r.close()
	}
}

func (r *Receiver) serve(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodPost {
		parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
		if len(parts) == 3 && parts[0] == "hook" && (parts[2] == "mcp-config" || "/"+parts[2] == MCPSandboxPath) {
			r.mu.Lock()
			pane, known := r.hooks[parts[1]]
			handler := r.mcpConfig
			if "/"+parts[2] == MCPSandboxPath {
				handler = r.mcpSandbox
			}
			r.mu.Unlock()
			if !known || handler == nil {
				http.NotFound(w, req)
				return
			}
			handler(pane, w, req)
			return
		}
	}
	if req.Method == http.MethodConnect {
		r.serveConnect(w, req)
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == "/activate" {
		w.WriteHeader(http.StatusOK)
		if r.OnActivate != nil {
			crash.Go("raising the window", r.OnActivate)
		}
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == "/restart" {
		if r.OnRestart == nil {
			http.NotFound(w, req)
			return
		}
		claim, err := io.ReadAll(io.LimitReader(req.Body, 1<<10))
		if err != nil || !r.OnRestart(string(claim)) {
			http.Error(w, "not this bento's claim", http.StatusForbidden)
		}
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == OpenPath {
		r.serveOpen(w, req)
		return
	}
	parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
	if len(parts) >= 3 && parts[0] == "hook" && "/"+parts[2] == ResponsesPath {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		handler := r.responses
		r.mu.Unlock()
		if !ok || handler == nil {
			http.NotFound(w, req)
			return
		}
		handler(paneID, "/"+strings.Join(parts[3:], "/"), w, req)
		return
	}
	if len(parts) >= 3 && parts[0] == "hook" && "/"+parts[2] == AnthropicPath {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		handler := r.anthropic
		r.mu.Unlock()
		if !ok || handler == nil {
			http.NotFound(w, req)
			return
		}
		handler(paneID, "/"+strings.Join(parts[3:], "/"), w, req)
		return
	}
	if r.serveProxyAuth(w, req, parts) {
		return
	}
	if len(parts) == 4 && parts[0] == "hook" && "/"+parts[2]+"/" == MCPProxyPath {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		handler := r.proxy
		r.mu.Unlock()
		if !ok || handler == nil {
			http.NotFound(w, req)
			return
		}
		handler(paneID, parts[3], w, req)
		return
	}
	if req.Method == http.MethodGet && len(parts) == 2 && parts[0] == "boot" {
		r.mu.Lock()
		b, ok := r.boots[parts[1]]
		delete(r.boots, parts[1])
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		if b.before != nil {
			if err := b.before(); err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b.payload)
		return
	}
	if len(parts) == 2 && parts[0] == "mcp" {
		r.mu.Lock()
		paneID, ok := r.tools[parts[1]]
		handler := r.mcp
		r.mu.Unlock()
		if !ok || handler == nil {
			http.NotFound(w, req)
			return
		}
		handler(paneID, w, req)
		return
	}
	if req.Method == http.MethodGet && len(parts) == 3 && parts[0] == "hook" && parts[2] == "key" {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		handler := r.key
		r.mu.Unlock()
		if !ok {
			MarkRefused(w, RefusedUnknownTab)
		}
		if !ok || handler == nil {
			http.NotFound(w, req)
			return
		}
		key, err := handler(req.Context(), paneID)
		if err != nil {
			if errors.Is(err, ErrNotRegistered) {
				MarkRefused(w, RefusedNotRegistered)
			}
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, key)
		return
	}
	if req.Method == http.MethodPost && len(parts) == 3 && parts[0] == "hook" && "/"+parts[2] == TypedPath {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		handler := r.typed
		r.mu.Unlock()
		var tr TypedRequest
		if !ok || handler == nil || json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(&tr) != nil {
			http.NotFound(w, req)
			return
		}
		l, err := handler(req.Context(), paneID, tr)
		if err != nil {
			http.Error(w, typedRefusal(err), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(l)
		return
	}
	if req.Method == http.MethodPost && len(parts) == 3 && parts[0] == "hook" && parts[2] == HookCheck {
		r.mu.Lock()
		_, ok := r.hooks[parts[1]]
		r.mu.Unlock()
		_, _ = io.Copy(io.Discard, io.LimitReader(req.Body, 1<<20))
		if !ok {
			http.NotFound(w, req)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	if req.Method == http.MethodPost && len(parts) == 3 && parts[0] == "hook" && parts[2] == HookRewake {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		take := r.rewake
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(req.Body, 1<<20))
		words := ""
		if take != nil {
			words = take(paneID)
		}
		writeRewake(w, words)
		return
	}
	if req.Method == http.MethodGet && len(parts) == 3 && parts[0] == "hook" && parts[2] == "channel" {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		r.serveChannel(w, req, paneID)
		return
	}
	if req.Method == http.MethodGet && len(parts) == 3 && parts[0] == "hook" && parts[2] == "codex-control" {
		r.mu.Lock()
		paneID, ok := r.hooks[parts[1]]
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		r.serveCodexControl(w, req, paneID)
		return
	}
	if req.Method != http.MethodPost || len(parts) != 3 || parts[0] != "hook" {
		http.NotFound(w, req)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	paneID, ok := r.hooks[parts[1]]
	r.mu.Unlock()
	if !ok {
		http.NotFound(w, req)
		return
	}
	body = r.originalMCPPayload(paneID, body)
	ev, err := parse(parts[2], body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ev.PaneID, ev.At = paneID, r.now()
	if answer := r.decide(req.Context(), ev, body, false); answer != nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(answer)
		return
	}
	r.mu.Lock()
	r.queue = append(r.queue, ev)
	r.mu.Unlock()
	if r.onEvent != nil {
		r.onEvent()
	}
	if answer := r.decide(req.Context(), ev, body, true); answer != nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(answer)
		return
	}
	if ev.Hook == HookPostToolUse {
		var said []string
		r.mu.Lock()
		refusal := r.refusal
		r.mu.Unlock()
		if refusal != nil {
			if text := refusal(ev); text != "" {
				said = append(said, text)
			}
		}
		if ev.Agent != core.AgentCodex {
			if text := r.takeNotes(paneID); text != "" {
				said = append(said, text)
			}
		}
		if len(said) > 0 {
			writeContext(w, parts[2], strings.Join(said, "\n\n"))
			return
		}
	}
	if ev.Hook == HookUserPromptSubmit {
		writeContext(w, HookUserPromptSubmit, joinContext(r.PromptContext(paneID), r.takeNotes(paneID)))
		return
	}
	if ev.Hook == HookSessionStart {
		writeContext(w, HookSessionStart, joinContext(r.SessionContext(paneID), r.takeNotes(paneID)))
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (r *Receiver) takeNotes(paneID core.ID) string {
	r.mu.Lock()
	notes := r.turnNotes
	r.mu.Unlock()
	if notes == nil {
		return ""
	}
	return notes(paneID)
}

func joinContext(parts ...string) string {
	var said []string
	for _, p := range parts {
		if p != "" {
			said = append(said, p)
		}
	}
	return strings.Join(said, "\n\n")
}

func writeContext(w http.ResponseWriter, event, text string) {
	if text == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":     event,
		"additionalContext": text,
	}})
}

const HookRewake = hookevent.Rewake

const HookCheck = hookevent.Check

const RewakeMark = "bento-rewake: "

func writeRewake(w http.ResponseWriter, words string) {
	if words == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, RewakeMark+words)
}

func (r *Receiver) SessionContext(paneID core.ID) string {
	r.mu.Lock()
	f := r.sessionContext
	r.mu.Unlock()
	if f == nil {
		return ""
	}
	return f(paneID)
}

func (r *Receiver) SetSessionContext(f func(paneID core.ID) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessionContext = f
}

func (r *Receiver) SetRefusal(f func(ev Event) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refusal = f
}

func (r *Receiver) PromptContext(paneID core.ID) string {
	context := ToolSelectionInstructions
	r.mu.Lock()
	note := r.promptNote
	r.mu.Unlock()
	if note != nil {
		if line := note(paneID); line != "" {
			context += " " + line
		}
	}
	return context
}

type PermissionAnswer struct {
	Allow   bool
	Message string
}

func (r *Receiver) DecidePermission(ctx context.Context, ev Event, input json.RawMessage, mayWait bool) (PermissionAnswer, bool) {
	ev.Hook = HookPermissionRequest
	if words := r.pushWords(ev); words != "" {
		return PermissionAnswer{Message: words}, true
	}
	if !mayWait {
		return PermissionAnswer{}, false
	}
	if _, _, mcpTool := SplitMCPTool(ev.ToolName); !mcpTool {
		return PermissionAnswer{}, false
	}
	r.mu.Lock()
	ask := r.ask
	r.mu.Unlock()
	if ask == nil {
		return PermissionAnswer{}, false
	}
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	payload, _ := json.Marshal(map[string]any{"hook_event_name": HookPermissionRequest, "session_id": ev.SessionID, "tool_name": ev.ToolName, "tool_input": input})
	answer := ask(ctx, ev.PaneID, payload)
	if answer == nil || unanswered(answer) {
		return PermissionAnswer{}, false
	}
	var response struct {
		Output struct {
			Decision struct {
				Behavior string `json:"behavior"`
				Message  string `json:"message"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(answer, &response) != nil {
		return PermissionAnswer{Message: "bento could not confirm permission"}, true
	}
	d := response.Output.Decision
	return PermissionAnswer{Allow: d.Behavior == "allow", Message: d.Message}, true
}

func (r *Receiver) SetTurnNotes(f func(paneID core.ID) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turnNotes = f
}

func (r *Receiver) SetRewake(f func(paneID core.ID) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rewake = f
}

func (r *Receiver) SetPromptNote(f func(paneID core.ID) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.promptNote = f
}

func (r *Receiver) SetShips(f func(paneID core.ID) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ships = f
}

func (r *Receiver) SetPushOff(f func(paneID core.ID) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pushOff = f
}

const PushToShip = "bento: don't push with git here. Stage the push with bento's push tool (below your commit steps, with open_pr and the replies after it if they belong to it), then call request_approval: the user approves the list on one card, and bento pushes what they approved (a push the space allows runs at once, and the answer says so)."

func (r *Receiver) pushDenial(ev Event) []byte {
	words := r.pushWords(ev)
	if words == "" {
		return nil
	}
	return denial(ev.Hook, words)
}

func (r *Receiver) pushWords(ev Event) string {
	if !isPushHook(ev) {
		return ""
	}
	r.mu.Lock()
	ships, off, hasTools := r.ships, r.pushOff, r.panes[ev.PaneID].Tools != ""
	r.mu.Unlock()
	if !hasTools || ships == nil || !ships(ev.PaneID) {
		return ""
	}
	if off != nil {
		if words := off(ev.PaneID); words != "" {
			return "bento: don't push with git here. " + words
		}
	}
	return PushToShip
}

const (
	HookClipboard = hookevent.Clipboard
	HookBrowser   = hookevent.Browser
	HookBlocked   = "blocked"
	HookPassword  = hookevent.Password
)

func parse(event string, body []byte) (Event, error) {
	ev := Event{Hook: event, ContextUsed: -1}
	if event == HookClipboard || event == HookBrowser || event == HookBlocked || event == HookPassword {
		ev.Prompt = string(body)
		return ev, nil
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return ev, nil
	}
	if event == "statusline" {
		var p struct {
			SessionID   string `json:"session_id"`
			SessionName string `json:"session_name"`
			Model       struct {
				DisplayName string `json:"display_name"`
			} `json:"model"`
			Context struct {
				UsedPercentage *float64 `json:"used_percentage"`
			} `json:"context_window"`
			Effort struct {
				Level string `json:"level"`
			} `json:"effort"`
			Cost struct {
				TotalUSD *float64 `json:"total_cost_usd"`
				APIms    float64  `json:"total_api_duration_ms"`
			} `json:"cost"`
			RateLimits map[string]rateLimit `json:"rate_limits"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, fmt.Errorf("status line payload: %w", err)
		}
		ev.SessionID, ev.SessionName, ev.Model, ev.Effort = p.SessionID, p.SessionName, p.Model.DisplayName, p.Effort.Level
		if p.Context.UsedPercentage != nil {
			ev.ContextUsed = int(*p.Context.UsedPercentage)
		}
		if p.Cost.TotalUSD != nil {
			ev.Cost, ev.CostKnown = *p.Cost.TotalUSD, true
		}
		ev.APIDuration = time.Duration(p.Cost.APIms * float64(time.Millisecond))
		ev.Limits = statusLimits(p.RateLimits)
		return ev, nil
	}
	var p struct {
		SessionID        string `json:"session_id"`
		HookEventName    string `json:"hook_event_name"`
		Cwd              string `json:"cwd"`
		AgentID          string `json:"agent_id"`
		AgentType        string `json:"agent_type"`
		NotificationType string `json:"notification_type"`
		Prompt           string `json:"prompt"`
		Reason           string `json:"reason"`
		Source           string `json:"source"`
		Message          string `json:"message"`
		Reply            string `json:"last_assistant_message"`
		BackgroundTasks  []struct {
			Status      string `json:"status"`
			Description string `json:"description"`
			Command     string `json:"command"`
		} `json:"background_tasks"`
		ToolName     string          `json:"tool_name"`
		ToolUseID    string          `json:"tool_use_id"`
		ToolResponse json.RawMessage `json:"tool_response"`
		Error        json.RawMessage `json:"error"`
		Model        json.RawMessage `json:"model"`
		TurnID       string          `json:"turn_id"`
		PromptID     string          `json:"prompt_id"`
		ToolInput    struct {
			FilePath     string          `json:"file_path"`
			Command      string          `json:"command"`
			Cmd          string          `json:"cmd"`
			Input        string          `json:"input"`
			Description  string          `json:"description"`
			Cron         json.RawMessage `json:"cron"`
			NotebookPath string          `json:"notebook_path"`
			Path         string          `json:"path"`
			Plan         string          `json:"plan"`
			Questions    []struct {
				Question string `json:"question"`
			} `json:"questions"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return ev, fmt.Errorf("hook payload: %w", err)
	}
	if p.HookEventName != "" && event != HookPromptLate {
		ev.Hook = p.HookEventName
	}
	if ev.Hook == HookPostToolUseFailure {
		ev.Hook, ev.Failed = HookPostToolUse, true
	}
	if ev.Hook == HookStopFailure {
		ev.Hook, ev.StopFailed = HookStop, true
		var kind string
		_ = json.Unmarshal(p.Error, &kind)
		ev.StopRefused = kind == "authentication_failed"
	}
	ev.SessionID, ev.AgentID, ev.Notification, ev.Prompt, ev.Cwd = p.SessionID, p.AgentID, p.NotificationType, p.Prompt, p.Cwd
	ev.AgentType = p.AgentType
	if p.HookEventName == HookSessionEnd {
		ev.Reason = p.Reason
	}
	if p.HookEventName == HookSessionStart {
		ev.Source = p.Source
	}
	ev.ToolName, ev.ToolCommand, ev.ToolDescription = p.ToolName, p.ToolInput.Command, p.ToolInput.Description
	ev.ToolUseID = p.ToolUseID
	if ev.ToolCommand == "" {
		ev.ToolCommand = p.ToolInput.Cmd
	}
	if ev.ToolCommand == "" && p.ToolName == "apply_patch" {
		ev.ToolCommand = p.ToolInput.Input
	}
	ev.Message, ev.Reply, ev.Plan = p.Message, p.Reply, p.ToolInput.Plan
	ev.ToolOutput = toolOutput(p.ToolResponse)
	if ev.Failed && ev.ToolOutput == "" {
		ev.ToolOutput = toolOutput(p.Error)
	}
	if Schedules(p.ToolName) {
		ev.ToolResponse = p.ToolResponse
		_ = json.Unmarshal(p.ToolInput.Cron, &ev.ToolCron)
	}
	ev.SubagentEnded = subagentEnded(ev.Hook, p.ToolName, p.ToolResponse)
	for _, bt := range p.BackgroundTasks {
		if bt.Status != "running" {
			continue
		}
		what := strings.TrimSpace(bt.Description)
		if what == "" {
			what = strings.TrimSpace(bt.Command)
		}
		if what != "" {
			ev.Running = append(ev.Running, what)
		}
	}
	for _, q := range p.ToolInput.Questions {
		ev.Questions = append(ev.Questions, q.Question)
	}
	ev.ToolPath = p.ToolInput.FilePath
	if ev.ToolPath == "" {
		ev.ToolPath = p.ToolInput.NotebookPath
	}
	if ev.ToolPath == "" {
		ev.ToolPath = p.ToolInput.Path
	}
	if ev.ToolPath == "" && p.ToolName == "apply_patch" {
		if files := PatchFiles(ev.ToolCommand); len(files) > 0 {
			ev.ToolPath = files[0]
		}
		ev.ToolCommand = ""
	}
	var model string
	claudes := p.PromptID != "" && p.TurnID == ""
	if json.Unmarshal(p.Model, &model) == nil && model != "" && !claudes {
		ev.Model, ev.Agent = model, core.AgentCodex
	}
	return NormalizeCodexEvent(ev), nil
}

func (e Event) MayHaveFailed() bool {
	return e.Hook == HookPostToolUse && (e.Failed || e.Agent == core.AgentCodex)
}

const ToolOutputMax = 16 << 10

func subagentEnded(hook, tool string, response json.RawMessage) string {
	if hook != HookPostToolUse || tool != "Agent" && tool != "Task" || len(response) == 0 {
		return ""
	}
	var r struct {
		Status  string `json:"status"`
		AgentID string `json:"agentId"`
	}
	if json.Unmarshal(response, &r) != nil || r.Status != "completed" {
		return ""
	}
	return r.AgentID
}

func toolOutput(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		var o struct{ Stdout, Stderr, Output string }
		if json.Unmarshal(raw, &o) != nil {
			return ""
		}
		text = strings.Join(slices.DeleteFunc([]string{o.Stdout, o.Stderr, o.Output}, func(s string) bool { return s == "" }), "\n")
	}
	if len(text) > ToolOutputMax {
		text = text[len(text)-ToolOutputMax:]
	}
	return text
}

type rateLimit struct {
	UsedPercentage *float64        `json:"used_percentage"`
	Utilization    *float64        `json:"utilization"`
	ResetsAt       json.RawMessage `json:"resets_at"`
}

func statusLimits(in map[string]rateLimit) []core.UsageLimit {
	var out []core.UsageLimit
	for name, w := range in {
		used := w.UsedPercentage
		if used == nil {
			used = w.Utilization
		}
		if used == nil {
			continue
		}
		l := core.UsageLimit{Percent: *used, ResetsAt: resetTime(w.ResetsAt)}
		switch {
		case name == "five_hour":
			l.Kind = "session"
		case name == "seven_day":
			l.Kind = "weekly_all"
		case name == "spend_limit":
			l.Kind = "spend"
		case strings.HasPrefix(name, "seven_day_"):
			model := strings.TrimPrefix(name, "seven_day_")
			l.Kind, l.Scope = "weekly_scoped", strings.ToUpper(model[:1])+model[1:]
		default:
			l.Kind = name
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return limitOrder(out[i]) < limitOrder(out[j]) })
	return out
}

func limitOrder(l core.UsageLimit) string {
	switch l.Kind {
	case "session":
		return "0"
	case "weekly_all":
		return "1"
	}
	return "2" + l.Key()
}

func resetTime(raw json.RawMessage) time.Time {
	var secs float64
	if json.Unmarshal(raw, &secs) == nil && secs > 0 {
		return time.Unix(int64(secs), 0)
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		if t, err := time.Parse(time.RFC3339, text); err == nil {
			return t
		}
	}
	return time.Time{}
}
