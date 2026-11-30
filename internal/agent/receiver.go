package agent

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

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
	Notification    string
	Prompt          string
	Reason          string
	Cwd             string
	ToolName        string
	ToolPath        string
	ToolCommand     string
	ToolDescription string
	ToolOutput      string
	Questions       []string
	Plan            string
	Message         string
	Reply           string
	Running         []string
	SessionName     string
	Model           string
	ContextUsed     int
	Cost            float64
	CostKnown       bool
	APIDuration     time.Duration
	Limits          []core.UsageLimit
	Agent           core.AgentKind
	Up              bool
}

type Receiver struct {
	ln         net.Listener
	also       map[string]net.Listener
	socket     string
	inAddr     string
	srv        *http.Server
	onEvent    func()
	now        func() time.Time
	OnActivate func()
	mcp        func(paneID core.ID, w http.ResponseWriter, req *http.Request)
	key        func(ctx context.Context, paneID core.ID) (string, error)
	anthropic  func(paneID core.ID, path string, w http.ResponseWriter, req *http.Request)
	responses  func(paneID core.ID, path string, w http.ResponseWriter, req *http.Request)
	typed      func(ctx context.Context, paneID core.ID, req TypedRequest) (TypedLaunch, error)
	connect    func(paneID core.ID, w http.ResponseWriter, req *http.Request)
	ships      func(paneID core.ID) bool
	turnNotes  func(paneID core.ID) string
	gitHold    func(ev Event) string
	promptNote func(paneID core.ID) string
	loginTyped func(paneID core.ID)
	ask        func(ctx context.Context, paneID core.ID, payload []byte) []byte
	proxy      func(paneID core.ID, server string, w http.ResponseWriter, req *http.Request)
	mcpConfig  func(core.ID, http.ResponseWriter, *http.Request)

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
	r.srv = &http.Server{Handler: http.HandlerFunc(r.serve), ReadHeaderTimeout: 5 * time.Second}
	crash.Go("receiving agent hooks", func() { _ = r.srv.Serve(ln) })
	return r, nil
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
	crash.Go("receiving agent hooks", func() { _ = r.srv.Serve(ln) })
	return nil
}

func (r *Receiver) AlsoServe(ln net.Listener) {
	if r.srv == nil {
		return
	}
	r.mu.Lock()
	if ln.Addr().Network() == "unix" {
		r.socket = ln.Addr().String()
	}
	r.mu.Unlock()
	crash.Go("receiving agent hooks", func() { _ = r.srv.Serve(ln) })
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
	r.mu.Lock()
	for _, control := range r.codexControls {
		_ = control.Close()
	}
	if r.close != nil {
		r.close()
	}
	r.mu.Unlock()
	if r.srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return r.srv.Shutdown(ctx)
}

func (r *Receiver) serve(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodPost {
		parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
		if len(parts) == 3 && parts[0] == "hook" && parts[2] == "mcp-config" {
			r.mu.Lock()
			pane, known := r.hooks[parts[1]]
			handler := r.mcpConfig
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
		if r.OnActivate != nil {
			r.OnActivate()
		}
		w.WriteHeader(http.StatusOK)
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
		if !ok || handler == nil {
			http.NotFound(w, req)
			return
		}
		key, err := handler(req.Context(), paneID)
		if err != nil {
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
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(l)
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
	if ev.Hook == HookUserPromptSubmit && ev.Agent != core.AgentCodex && IsLoginCommand(ev.Prompt) {
		r.mu.Lock()
		typed := r.loginTyped
		r.mu.Unlock()
		if typed != nil {
			typed(paneID)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"decision": "block", "reason": LoginBlocked})
		return
	}
	if deny := r.pushDenial(ev); deny != nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(deny)
		return
	}
	r.mu.Lock()
	r.queue = append(r.queue, ev)
	ask := r.ask
	r.mu.Unlock()
	if r.onEvent != nil {
		r.onEvent()
	}
	if ev.Hook == HookPreToolUse && ev.Agent != core.AgentCodex && ev.ToolName == "Bash" {
		if reason := r.gitHeld(ev); reason != "" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName":            HookPreToolUse,
				"permissionDecision":       "deny",
				"permissionDecisionReason": reason,
			}})
			return
		}
	}
	preToolDecision := ev.Agent == core.AgentCodex && ev.Hook == HookPreToolUse
	if _, _, mcpTool := SplitMCPTool(ev.ToolName); (ev.Hook == HookPermissionRequest || preToolDecision) && mcpTool && ask != nil {
		if answer := ask(req.Context(), paneID, body); answer != nil {
			if preToolDecision {
				answer = codexPreToolDecision(answer)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(answer)
			return
		}
	}
	if ev.Hook == HookPostToolUse && ev.Agent != core.AgentCodex {
		r.mu.Lock()
		notes := r.turnNotes
		r.mu.Unlock()
		var said []string
		if text := r.gitHeld(ev); text != "" {
			said = append(said, text)
		}
		if notes != nil {
			if text := notes(paneID); text != "" {
				said = append(said, text)
			}
		}
		if len(said) > 0 {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName":     HookPostToolUse,
				"additionalContext": strings.Join(said, "\n\n"),
			}})
			return
		}
	}
	if ev.Hook == HookUserPromptSubmit {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"hookSpecificOutput": map[string]any{
			"hookEventName":     HookUserPromptSubmit,
			"additionalContext": r.PromptContext(paneID),
		}})
		return
	}
	w.WriteHeader(http.StatusOK)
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

func (r *Receiver) DecidePermission(ctx context.Context, ev Event, input json.RawMessage) (PermissionAnswer, bool) {
	ev.Hook = HookPermissionRequest
	if r.pushDenial(ev) != nil {
		return PermissionAnswer{Message: PushToShip}, true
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
	if answer == nil {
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

func (r *Receiver) SetGitHold(f func(ev Event) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gitHold = f
}

func (r *Receiver) gitHeld(ev Event) string {
	r.mu.Lock()
	f := r.gitHold
	r.mu.Unlock()
	if f == nil {
		return ""
	}
	return f(ev)
}

func (r *Receiver) SetLoginTyped(f func(paneID core.ID)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loginTyped = f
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

const PushToShip = "bento: don't push with git here. Stage the push with bento's push tool (below your commit steps, with open_pr and the replies after it if they belong to it), then call request_approval: the user approves the list on one card, and bento pushes what they approved."

func (r *Receiver) pushDenial(ev Event) []byte {
	if ev.Hook != HookPreToolUse && ev.Hook != HookPermissionRequest || ev.ToolName != "Bash" || !IsGitPush(ev.ToolCommand) {
		return nil
	}
	r.mu.Lock()
	ships, hasTools := r.ships, r.panes[ev.PaneID].Tools != ""
	r.mu.Unlock()
	if !hasTools || ships == nil || !ships(ev.PaneID) {
		return nil
	}
	out := map[string]any{"hookEventName": HookPermissionRequest, "decision": map[string]any{"behavior": "deny", "message": PushToShip}}
	if ev.Hook == HookPreToolUse {
		out = map[string]any{"hookEventName": HookPreToolUse, "permissionDecision": "deny", "permissionDecisionReason": PushToShip}
	}
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": out})
	return b
}

const (
	HookClipboard = "clipboard"
	HookBlocked   = "blocked"
)

func parse(event string, body []byte) (Event, error) {
	ev := Event{Hook: event, ContextUsed: -1}
	if event == HookClipboard || event == HookBlocked {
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
			Cost struct {
				TotalUSD *float64 `json:"total_cost_usd"`
				APIms    float64  `json:"total_api_duration_ms"`
			} `json:"cost"`
			RateLimits map[string]rateLimit `json:"rate_limits"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, fmt.Errorf("status line payload: %w", err)
		}
		ev.SessionID, ev.SessionName, ev.Model = p.SessionID, p.SessionName, p.Model.DisplayName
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
		NotificationType string `json:"notification_type"`
		Prompt           string `json:"prompt"`
		Reason           string `json:"reason"`
		Message          string `json:"message"`
		Reply            string `json:"last_assistant_message"`
		BackgroundTasks  []struct {
			Status      string `json:"status"`
			Description string `json:"description"`
			Command     string `json:"command"`
		} `json:"background_tasks"`
		ToolName     string          `json:"tool_name"`
		ToolResponse json.RawMessage `json:"tool_response"`
		Model        json.RawMessage `json:"model"`
		ToolInput    struct {
			FilePath     string `json:"file_path"`
			Command      string `json:"command"`
			Cmd          string `json:"cmd"`
			Input        string `json:"input"`
			Description  string `json:"description"`
			NotebookPath string `json:"notebook_path"`
			Path         string `json:"path"`
			Plan         string `json:"plan"`
			Questions    []struct {
				Question string `json:"question"`
			} `json:"questions"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return ev, fmt.Errorf("hook payload: %w", err)
	}
	if p.HookEventName != "" {
		ev.Hook = p.HookEventName
	}
	ev.SessionID, ev.AgentID, ev.Notification, ev.Prompt, ev.Cwd = p.SessionID, p.AgentID, p.NotificationType, p.Prompt, p.Cwd
	if p.HookEventName == HookSessionEnd {
		ev.Reason = p.Reason
	}
	ev.ToolName, ev.ToolCommand, ev.ToolDescription = p.ToolName, p.ToolInput.Command, p.ToolInput.Description
	if ev.ToolCommand == "" {
		ev.ToolCommand = p.ToolInput.Cmd
	}
	if ev.ToolCommand == "" && p.ToolName == "apply_patch" {
		ev.ToolCommand = p.ToolInput.Input
	}
	ev.Message, ev.Reply, ev.Plan = p.Message, p.Reply, p.ToolInput.Plan
	ev.ToolOutput = toolOutput(p.ToolResponse)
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
	if json.Unmarshal(p.Model, &model) == nil && model != "" {
		ev.Model, ev.Agent = model, core.AgentCodex
	}
	return NormalizeCodexEvent(ev), nil
}

const ToolOutputMax = 16 << 10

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
