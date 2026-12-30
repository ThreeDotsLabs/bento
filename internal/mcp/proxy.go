package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Target struct {
	Caller   string
	Worktree string
	Space    string
	Server   Server
	Hold     bool
	GitHub   bool
}

func (t Target) Key() string { return t.Caller + "\x00" + t.Server.Name }

type Call struct {
	Target    Target
	Tool      Tool
	Args      json.RawMessage
	Reach     string
	Qualified bool
}

type Outcome struct {
	Result   json.RawMessage
	Text     string
	Decision string
	Card     string
}

type Holder interface {
	Hold(ctx context.Context, c Call, wait Waiting) Outcome
	SignIn(ctx context.Context, t Target, tool string, wait Waiting) error
	Read(ctx context.Context, c Call, wait Waiting) error
	Decide(t Target, tool Tool) Decision
}

const SignInTool = "bento_sign_in"

const ProtocolVersion = "2025-06-18"

type Proxy struct {
	Creds       *Credentials
	Holder      Holder
	Tools       *Tools
	Forbidden   func(t Target, r Refusal)
	Log         func(t Target, e Entry)
	HTTP        *http.Client
	ClientFor   func(Target) *http.Client
	Now         func() time.Time
	Every       time.Duration
	Within      time.Duration
	Unreachable func(url string, err error)
	Visible     Visibility
	Found       func(t Target, tool string, args json.RawMessage, f Found)

	mu       sync.Mutex
	sessions map[string]*session
	own      map[string]string
	readying map[string]*readyRun
	streams  map[string][]*agentStream
	pending  map[string]bool
}

type agentStream struct {
	mu     sync.Mutex
	w      http.ResponseWriter
	closed bool
}

func (a *agentStream) write(data []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	fmt.Fprintf(a.w, "event: message\ndata: %s\n\n", data)
	flush(a.w)
}

var listChangedEvent = []byte(`{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`)

func (p *Proxy) ListChanged(keys ...string) {
	p.mu.Lock()
	var told []*agentStream
	for _, k := range keys {
		if len(p.streams[k]) == 0 {
			if p.pending == nil {
				p.pending = map[string]bool{}
			}
			p.pending[k] = true
			continue
		}
		told = append(told, p.streams[k]...)
	}
	p.mu.Unlock()
	for _, st := range told {
		st.write(listChangedEvent)
	}
}

func (p *Proxy) openStream(key string, w http.ResponseWriter) (st *agentStream, missed bool) {
	st = &agentStream{w: w}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.streams == nil {
		p.streams = map[string][]*agentStream{}
	}
	p.streams[key] = append(p.streams[key], st)
	missed = p.pending[key]
	delete(p.pending, key)
	return st, missed
}

func (p *Proxy) closeStream(key string, st *agentStream) {
	st.mu.Lock()
	st.closed = true
	st.mu.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.streams[key] = slices.DeleteFunc(p.streams[key], func(x *agentStream) bool { return x == st })
	if len(p.streams[key]) == 0 {
		delete(p.streams, key)
	}
}

type session struct {
	target   Target
	init     json.RawMessage
	upstream string
	attached bool
	signed   chan struct{}
}

func (p *Proxy) client(t Target) *http.Client {
	if p.ClientFor != nil {
		if c := p.ClientFor(t); c != nil {
			return c
		}
	}
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Transport: httppool.PassThrough()}
}

type OutOfReach struct{ Words string }

func (e *OutOfReach) Error() string { return e.Words }

func (p *Proxy) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Proxy) every() time.Duration {
	if p.Every > 0 {
		return p.Every
	}
	return ProgressEvery
}

func (p *Proxy) within() time.Duration {
	if p.Within > 0 {
		return p.Within
	}
	return ForwardLimit
}

func (p *Proxy) replyTo(w http.ResponseWriter, req *http.Request, m message) *reply {
	return newReply(w, req, m, p.every())
}

func (p *Proxy) unreachable(t Target, err error) {
	var op *net.OpError
	var out *OutOfReach
	if errors.As(err, &out) {
		return
	}
	if p.Unreachable != nil && errors.As(err, &op) && op.Op == "dial" {
		p.Unreachable(t.Server.URL, err)
	}
}

func (p *Proxy) failed(t Target, err error) string {
	var refused *KeyRefused
	if errors.As(err, &refused) {
		return refused.Told()
	}
	var out *OutOfReach
	if errors.As(err, &out) {
		return out.Words
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return t.Server.Name + " at " + t.Server.Host() + " didn't answer in " + durationWords(p.within()) + ": bento stopped waiting for it."
	}
	return Unreachable(t.Server, err)
}

func durationWords(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		if n := int(d / time.Minute); n != 1 {
			return strconv.Itoa(n) + " minutes"
		}
		return "a minute"
	}
	return d.String()
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const sessionHeader = "Mcp-Session-Id"

func (p *Proxy) Serve(w http.ResponseWriter, req *http.Request, t Target) {
	ctx := req.Context()
	sid := req.Header.Get(sessionHeader)
	s := p.session(sid)
	switch req.Method {
	case http.MethodGet:
		if !strings.Contains(req.Header.Get("Accept"), "text/event-stream") {
			w.Header().Set("Allow", "POST, DELETE")
			http.Error(w, "an MCP stream asks for text/event-stream", http.StatusMethodNotAllowed)
			return
		}
		if s != nil && !p.attach(ctx, s) {
			p.waitForSignIn(w, req, s)
			return
		}
		p.stream(w, req, t, s)
		return
	case http.MethodDelete:
		if s != nil {
			p.mu.Lock()
			delete(p.sessions, sid)
			p.mu.Unlock()
			if !s.attached {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		p.forward(w, req, t, nil, s, nil)
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, 4<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	body = bytes.TrimSpace(body)
	if len(body) > 0 && body[0] == '[' {
		writeMessage(w, message{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "bento's proxy takes one message per request"}})
		return
	}
	var m message
	if err := json.Unmarshal(body, &m); err != nil {
		writeMessage(w, message{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: err.Error()}})
		return
	}
	if k := repeatedKey(body); k != "" {
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32600, Message: "bento's proxy takes no message that gives a key twice: " + strconv.Quote(k) + " comes again, in some letter case"}})
		return
	}
	if s != nil && !p.attach(ctx, s) {
		p.answerSignedOut(w, req, s, m, body)
		return
	}
	switch m.Method {
	case "initialize":
		p.initialize(w, req, t, m, body)
	case "tools/list":
		p.listTools(w, req, t, body, s, m)
	case "tools/call":
		p.call(w, req, t, s, m, body)
	default:
		p.forward(w, req, t, body, s, nil)
	}
}

func (p *Proxy) session(id string) *session {
	if id == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sessions[id]
}

func (p *Proxy) initialize(w http.ResponseWriter, req *http.Request, t Target, m message, body []byte) {
	ctx, cancel := context.WithTimeout(req.Context(), p.within())
	defer cancel()
	resp, err := p.post(ctx, t, body, req.Header, "")
	if errors.Is(err, ErrSignIn) {
		id := "bento-" + randomText(12)
		s := &session{target: t, init: m.Params, signed: make(chan struct{})}
		p.mu.Lock()
		if p.sessions == nil {
			p.sessions = map[string]*session{}
		}
		p.sessions[id] = s
		p.mu.Unlock()
		w.Header().Set(sessionHeader, id)
		version := ProtocolVersion
		var params struct {
			Version string `json:"protocolVersion"`
		}
		if json.Unmarshal(m.Params, &params) == nil && params.Version != "" {
			version = params.Version
		}
		result, _ := json.Marshal(map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": true}},
			"serverInfo":      map[string]any{"name": t.Server.Name, "version": "bento"},
			"instructions":    t.Server.Name + " " + ErrSignIn.Error() + ". Its tools appear once the user signed in.",
		})
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Result: result})
		return
	}
	if err != nil {
		p.unreachable(t, err)
		upstreamFailed(w, m, p.failed(t, err))
		return
	}
	p.rewrite(w, resp, nil, m.ID, withListChanged, func(err error) string { return p.cutWords(t, err) })
}

func withListChanged(result json.RawMessage) json.RawMessage {
	var r map[string]json.RawMessage
	if json.Unmarshal(result, &r) != nil {
		return result
	}
	var caps map[string]json.RawMessage
	_ = json.Unmarshal(r["capabilities"], &caps)
	if caps == nil {
		caps = map[string]json.RawMessage{}
	}
	var tools map[string]json.RawMessage
	_ = json.Unmarshal(caps["tools"], &tools)
	if tools == nil {
		tools = map[string]json.RawMessage{}
	}
	tools["listChanged"] = json.RawMessage("true")
	caps["tools"], _ = json.Marshal(tools)
	r["capabilities"], _ = json.Marshal(caps)
	out, err := json.Marshal(r)
	if err != nil {
		return result
	}
	return out
}

func (p *Proxy) listTools(w http.ResponseWriter, req *http.Request, t Target, body []byte, s *session, m message) {
	ctx, cancel := context.WithTimeout(req.Context(), p.within())
	defer cancel()
	resp, err := p.send(ctx, t, req.Method, body, req.Header, p.upstreamOf(req, s))
	if errors.Is(err, ErrSignIn) {
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32001, Message: t.Server.Name + " " + ErrSignIn.Error()}})
		return
	}
	if err != nil {
		p.unreachable(t, err)
		upstreamFailed(w, m, p.failed(t, err))
		return
	}
	if r, ok := p.refusal(t, resp); ok {
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32003, Message: r.Told}})
		return
	}
	var keep func(http.Header)
	if s != nil {
		keep = func(h http.Header) { h.Del(sessionHeader) }
	}
	p.rewrite(w, resp, keep, m.ID, func(result json.RawMessage) json.RawMessage {
		if p.Tools != nil {
			p.Tools.Learn(t.Server.URL, ToolsOf(result))
		}
		if t.GitHub {
			return WithReach(p.withoutOff(t, result))
		}
		return p.withoutOff(t, result)
	}, func(err error) string { return p.cutWords(t, err) })
}

func (p *Proxy) withoutOff(t Target, result json.RawMessage) json.RawMessage {
	var r map[string]json.RawMessage
	if json.Unmarshal(result, &r) != nil {
		return result
	}
	var tools []json.RawMessage
	if json.Unmarshal(r["tools"], &tools) != nil {
		return result
	}
	kept := tools[:0:0]
	for _, raw := range tools {
		var named struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(raw, &named)
		tool := Tool{Name: named.Name}
		if p.Tools != nil {
			if known, ok := p.Tools.Tool(t.Server.URL, named.Name); ok {
				tool = known
			}
		}
		if p.Holder != nil && p.Holder.Decide(t, tool).Off {
			continue
		}
		kept = append(kept, raw)
	}
	if len(kept) == len(tools) {
		return result
	}
	r["tools"], _ = json.Marshal(kept)
	out, err := json.Marshal(r)
	if err != nil {
		return result
	}
	return out
}

func (p *Proxy) stream(w http.ResponseWriter, req *http.Request, t Target, s *session) {
	ctx := req.Context()
	resp, err := p.send(ctx, t, http.MethodGet, nil, req.Header, p.upstreamOf(req, s))
	upstream := err == nil && resp.StatusCode == http.StatusOK && strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream")
	if err == nil && !upstream {
		resp.Body.Close()
	}
	h := w.Header()
	if upstream {
		for _, k := range []string{sessionHeader, "Cache-Control"} {
			if v := resp.Header.Get(k); v != "" {
				h.Set(k, v)
			}
		}
		if s != nil {
			h.Del(sessionHeader)
		}
	}
	h.Set("Content-Type", "text/event-stream")
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "no-store")
	}
	st, missed := p.openStream(t.Key(), w)
	defer p.closeStream(t.Key(), st)
	st.mu.Lock()
	w.WriteHeader(http.StatusOK)
	flush(w)
	st.mu.Unlock()
	if missed {
		st.write(listChangedEvent)
	}
	if !upstream {
		<-ctx.Done()
		return
	}
	defer resp.Body.Close()
	_ = scanEvents(resp.Body, nil, func(b []byte) bool {
		var out bytes.Buffer
		if json.Compact(&out, b) == nil {
			st.write(out.Bytes())
		}
		return ctx.Err() == nil
	})
}

func (p *Proxy) rewrite(w http.ResponseWriter, resp *http.Response, keep func(http.Header), id json.RawMessage, fix func(json.RawMessage) json.RawMessage, cut func(error) string) {
	defer resp.Body.Close()
	for _, k := range []string{"Content-Type", sessionHeader, "Cache-Control"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	if keep != nil {
		keep(w.Header())
	}
	fixed := func(b []byte) ([]byte, bool) {
		var m message
		if json.Unmarshal(b, &m) != nil || m.Method != "" || !bytes.Equal(m.ID, id) || m.Result == nil {
			return b, false
		}
		m.Result = fix(m.Result)
		out, err := json.Marshal(m)
		if err != nil {
			return b, true
		}
		return out, true
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		out, _ := fixed(bytes.TrimSpace(b))
		w.Header().Del("Content-Length")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(out)
		return
	}
	w.WriteHeader(resp.StatusCode)
	got := false
	err := scanEvents(resp.Body, nil, func(b []byte) bool {
		out, ok := fixed(b)
		got = got || ok
		var c bytes.Buffer
		if json.Compact(&c, out) == nil {
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", c.Bytes())
			flush(w)
		}
		return true
	})
	if !got && id != nil && resp.StatusCode/100 == 2 {
		writeEvent(w, message{ID: id, Error: &rpcError{Code: -32000, Message: cut(err)}})
		flush(w)
	}
}

func upstreamFailed(w http.ResponseWriter, m message, text string) {
	if m.ID == nil {
		http.Error(w, text, http.StatusBadGateway)
		return
	}
	writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32000, Message: text}})
}

func Unreachable(s Server, err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return s.Name + " at " + s.Host() + " isn't answering: nothing listens there. Start it, or check its address in your MCP config."
	}
	return s.Name + " at " + s.Host() + " didn't answer: " + shortReason(err) + "."
}

type serverFailed struct {
	words string
	err   error
}

func (e *serverFailed) Error() string { return e.words }

func (e *serverFailed) Unwrap() error { return e.err }

func (p *Proxy) unanswered(t Target, err error) error {
	var ue *url.Error
	var op *net.OpError
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ue) || errors.As(err, &op) {
		return &serverFailed{words: p.failed(t, err), err: err}
	}
	return err
}

func (p *Proxy) attach(ctx context.Context, s *session) bool {
	p.mu.Lock()
	attached := s.attached
	p.mu.Unlock()
	if attached {
		return true
	}
	init, _ := json.Marshal(message{JSONRPC: "2.0", ID: json.RawMessage("0"), Method: "initialize", Params: s.init})
	resp, err := p.post(ctx, s.target, init, nil, "")
	if err != nil {
		return false
	}
	upstream := resp.Header.Get(sessionHeader)
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return false
	}
	note, _ := json.Marshal(message{JSONRPC: "2.0", Method: "notifications/initialized"})
	if r, err := p.post(ctx, s.target, note, nil, upstream); err == nil {
		r.Body.Close()
	}
	p.mu.Lock()
	s.upstream, s.attached = upstream, true
	p.mu.Unlock()
	return true
}

func (p *Proxy) SignedIn(url string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.sessions {
		if s.target.Server.URL == url {
			select {
			case <-s.signed:
			default:
				close(s.signed)
			}
		}
	}
	for k := range p.own {
		delete(p.own, k)
	}
}

func (p *Proxy) waitForSignIn(w http.ResponseWriter, req *http.Request, s *session) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flush(w)
	select {
	case <-s.signed:
		fmt.Fprint(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/tools/list_changed\"}\n\n")
		flush(w)
		<-req.Context().Done()
	case <-req.Context().Done():
	}
}

func (p *Proxy) answerSignedOut(w http.ResponseWriter, req *http.Request, s *session, m message, body []byte) {
	if m.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	reply := func(result any) {
		b, _ := json.Marshal(result)
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Result: b})
	}
	switch m.Method {
	case "ping":
		reply(map[string]any{})
	case "tools/list":
		reply(map[string]any{"tools": []map[string]any{{
			"name":        SignInTool,
			"description": s.target.Server.Name + " " + ErrSignIn.Error() + ". Call this to ask the user to sign in; it waits for them, then " + s.target.Server.Name + "'s tools are listed.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"annotations": map[string]any{"readOnlyHint": true},
		}}})
	case "tools/call":
		var c struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(m.Params, &c)
		r := p.replyTo(w, req, m)
		defer r.end()
		tool := c.Name
		if tool == SignInTool {
			tool = ""
		}
		if err := p.Holder.SignIn(req.Context(), s.target, tool, r.wait); err != nil {
			p.logCall(s.target, c.Name, m.Params, Entry{Error: "not signed in"})
			r.result(textResult(err.Error(), true))
			return
		}
		r.answered()
		if !p.attach(req.Context(), s) {
			r.result(textResult(s.target.Server.Name+" still refuses bento after the sign-in.", true))
			return
		}
		if c.Name == SignInTool {
			r.result(textResult("Signed in. "+s.target.Server.Name+"'s tools are listed now: list them again if they are not.", false))
			return
		}
		p.callOn(r, req, s.target, s, m, body)
	case "resources/list":
		reply(map[string]any{"resources": []any{}})
	case "prompts/list":
		reply(map[string]any{"prompts": []any{}})
	default:
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32601, Message: s.target.Server.Name + " " + ErrSignIn.Error()}})
	}
}

func (p *Proxy) call(w http.ResponseWriter, req *http.Request, t Target, s *session, m message, body []byte) {
	r := p.replyTo(w, req, m)
	defer r.end()
	p.callOn(r, req, t, s, m, body)
}

func (p *Proxy) callOn(r *reply, req *http.Request, t Target, s *session, m message, body []byte) {
	ctx := req.Context()
	var c struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(m.Params, &c); err != nil {
		r.fail(-32602, err.Error())
		return
	}
	tool, err := p.tool(ctx, t, c.Name)
	if errors.Is(err, ErrSignIn) {
		if err := p.Holder.SignIn(ctx, t, c.Name, r.wait); err != nil {
			p.logCall(t, c.Name, c.Arguments, Entry{Error: "not signed in"})
			r.result(textResult(err.Error(), true))
			return
		}
		r.answered()
		tool, _ = p.tool(ctx, t, c.Name)
	}
	call := Call{Target: t, Tool: tool, Args: c.Arguments}
	search := t.GitHub && SearchTool(c.Name)
	if search {
		s := TakeReach(c.Arguments)
		call.Args, call.Reach, call.Qualified = s.Args, s.Reach, s.Qualified
	}
	d := p.Holder.Decide(t, tool)
	entry := Entry{Write: !t.GitHub && (tool.Tier != ReadOnly || !d.Runs)}
	if d.Off {
		entry.Error, entry.Decision = "turned off", DecisionOff
		p.logCall(t, c.Name, c.Arguments, entry)
		r.result(textResult(d.Refusal, true))
		return
	}
	if t.GitHub {
		err := p.Holder.Read(ctx, call, r.wait)
		r.answered()
		if err != nil {
			entry.Error = "not granted"
			p.logCall(t, c.Name, c.Arguments, entry)
			r.result(textResult(err.Error(), true))
			return
		}
	}
	if search {
		p.runSearch(ctx, r, t, m, c.Name, call, entry)
		return
	}
	if !t.GitHub && !d.Runs {
		out := p.Holder.Hold(ctx, call, r.wait)
		r.answered()
		entry.Decision, entry.Card = out.Decision, out.Card
		result := out.Result
		if result == nil {
			result, _ = json.Marshal(textResult(out.Text, true))
		} else {
			entry.OK, entry.Error = resultOK(result)
		}
		p.logCall(t, c.Name, c.Arguments, entry)
		r.send(message{ID: m.ID, Result: result})
		return
	}
	if entry.Write {
		entry.Decision = WentThrough(d.Why)
	}
	seen := func(reply message) {
		switch {
		case reply.Error != nil:
			entry.Error = "the server refused the call (" + strconv.Itoa(reply.Error.Code) + ")"
		case reply.Result != nil:
			entry.OK, entry.Error = resultOK(reply.Result)
		}
		p.logCall(t, c.Name, c.Arguments, entry)
	}
	resp, cancel, err := p.passOn(req, t, body, s)
	if errors.Is(err, ErrSignIn) {
		if err := p.Holder.SignIn(ctx, t, c.Name, r.wait); err != nil {
			p.logCall(t, c.Name, c.Arguments, Entry{Error: "not signed in"})
			r.result(textResult(err.Error(), true))
			return
		}
		r.answered()
		resp, cancel, err = p.passOn(req, t, body, s)
	}
	defer cancel()
	var refused *KeyRefused
	switch {
	case errors.As(err, &refused):
		p.logCall(t, c.Name, c.Arguments, Entry{Write: entry.Write, Error: refused.Error()})
		r.result(textResult(refused.Told(), true))
	case errors.Is(err, ErrSignIn):
		r.fail(-32001, t.Server.Name+" "+ErrSignIn.Error())
	case err != nil:
		p.unreachable(t, err)
		r.fail(-32000, p.failed(t, err))
	case p.refused(t, resp, func(why Refusal) {
		p.logCall(t, c.Name, c.Arguments, Entry{Write: entry.Write, Error: why.Words})
		r.result(textResult(why.Told, true))
	}):
	case r.streaming():
		r.relayInto(resp, t.Server.Name, seen, func(err error) string { return p.failed(t, err) })
	default:
		r.end()
		var keep func(http.Header)
		if s != nil {
			keep = func(h http.Header) { h.Del(sessionHeader) }
		}
		p.relay(r.w, resp, keep, seen, m.ID, func(err error) string { return p.cutWords(t, err) })
	}
}

func (p *Proxy) runSearch(ctx context.Context, r *reply, t Target, m message, name string, call Call, entry Entry) {
	result, err := p.Call(ctx, t, name, call.Args)
	if errors.Is(err, ErrSignIn) {
		if err := p.Holder.SignIn(ctx, t, name, r.wait); err != nil {
			p.logCall(t, name, call.Args, Entry{Error: "not signed in"})
			r.result(textResult(err.Error(), true))
			return
		}
		r.answered()
		result, err = p.Call(ctx, t, name, call.Args)
	}
	if err != nil {
		entry.Error = err.Error()
		p.logCall(t, name, call.Args, entry)
		r.result(textResult(p.failed(t, err), true))
		return
	}
	switch {
	case call.Reach == ReachPublic && !call.Qualified:
		kept, _, err := KeepPublic(ctx, result, p.Visible)
		if err != nil {
			entry.Error = err.Error()
			p.logCall(t, name, call.Args, entry)
			r.result(textResult("bento: "+err.Error()+", so none of them was handed on under reach public. Search with reach all to see them: the user is asked first.", true))
			return
		}
		result = kept
	case p.Found != nil && !call.Qualified:
		if f, ok := FoundIn(ctx, result, p.Visible); ok {
			p.Found(t, name, call.Args, f)
		}
	}
	entry.OK, entry.Error = resultOK(result)
	p.logCall(t, name, call.Args, entry)
	r.send(message{ID: m.ID, Result: result})
}

func (p *Proxy) passOn(req *http.Request, t Target, body []byte, s *session) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(req.Context(), p.within())
	resp, err := p.send(ctx, t, req.Method, body, req.Header, p.upstreamOf(req, s))
	if err != nil {
		cancel()
		return nil, func() {}, err
	}
	return resp, cancel, nil
}

func (p *Proxy) refusal(t Target, resp *http.Response) (Refusal, bool) {
	if resp.StatusCode != http.StatusForbidden {
		return Refusal{}, false
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	r, ok := ForbiddenWhy(t.Server.Name, resp.Header.Get("WWW-Authenticate"), raw)
	if !ok {
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		return Refusal{}, false
	}
	if p.Forbidden != nil {
		p.Forbidden(t, r)
	}
	return r, true
}

func (p *Proxy) refused(t Target, resp *http.Response, then func(Refusal)) bool {
	r, ok := p.refusal(t, resp)
	if ok {
		then(r)
	}
	return ok
}

func (p *Proxy) upstreamOf(req *http.Request, s *session) string {
	if s == nil {
		return req.Header.Get(sessionHeader)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return s.upstream
}

func (p *Proxy) tool(ctx context.Context, t Target, name string) (Tool, error) {
	if p.Tools == nil {
		return Tool{Name: name}, nil
	}
	if tool, ok := p.Tools.Tool(t.Server.URL, name); ok {
		return tool, nil
	}
	result, err := p.request(ctx, t, "tools/list", map[string]any{})
	if errors.Is(err, ErrSignIn) {
		return Tool{Name: name}, err
	}
	if err == nil {
		p.Tools.Learn(t.Server.URL, ToolsOf(result))
	}
	if tool, ok := p.Tools.Tool(t.Server.URL, name); ok {
		return tool, nil
	}
	return Tool{Name: name}, nil
}

func (p *Proxy) logCall(t Target, tool string, args json.RawMessage, e Entry) {
	if p.Log == nil {
		return
	}
	e.At, e.Agent, e.Server, e.Tool, e.Via = p.now(), t.Caller, t.Server.Name, tool, ViaProxy
	e.Args = Redact(args)
	p.Log(t, e)
}

func resultOK(result json.RawMessage) (bool, string) {
	var r struct {
		IsError bool `json:"isError"`
	}
	_ = json.Unmarshal(result, &r)
	if r.IsError {
		return false, "the tool said it failed"
	}
	return true, ""
}

func textResult(text string, isError bool) map[string]any {
	r := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
	if isError {
		r["isError"] = true
	}
	return r
}

func (p *Proxy) Call(ctx context.Context, t Target, tool string, args json.RawMessage) (json.RawMessage, error) {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	return p.request(ctx, t, "tools/call", map[string]any{"name": tool, "arguments": args})
}

func (p *Proxy) ListTools(ctx context.Context, t Target) ([]Tool, error) {
	result, err := p.request(ctx, t, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	tools := ToolsOf(result)
	if p.Tools != nil {
		p.Tools.Learn(t.Server.URL, tools)
		return p.Tools.Of(t.Server.URL), nil
	}
	return tools, nil
}

func (p *Proxy) request(ctx context.Context, t Target, method string, params any) (json.RawMessage, error) {
	for try := 0; try < 2; try++ {
		sid, err := p.ownSession(ctx, t)
		if err != nil {
			return nil, p.unanswered(t, err)
		}
		pb, _ := json.Marshal(params)
		body, _ := json.Marshal(message{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: method, Params: pb})
		resp, err := p.post(ctx, t, body, nil, sid)
		if err != nil {
			return nil, p.unanswered(t, err)
		}
		if resp.StatusCode == http.StatusNotFound && sid != "" {
			resp.Body.Close()
			p.mu.Lock()
			delete(p.own, t.Key())
			p.mu.Unlock()
			continue
		}
		reply, err := readReply(resp, json.RawMessage("1"), t.Server.Name)
		if err != nil {
			return nil, err
		}
		if reply.Error != nil {
			if msg := strings.TrimSpace(reply.Error.Message); msg != "" {
				return nil, fmt.Errorf("%s said: %s", t.Server.Name, msg)
			}
			return nil, fmt.Errorf("%s answered with error %d and said nothing", t.Server.Name, reply.Error.Code)
		}
		return reply.Result, nil
	}
	return nil, fmt.Errorf("%s keeps forgetting bento's session", t.Server.Name)
}

func (p *Proxy) ownSession(ctx context.Context, t Target) (string, error) {
	p.mu.Lock()
	sid, ok := p.own[t.Key()]
	p.mu.Unlock()
	if ok {
		return sid, nil
	}
	params, _ := json.Marshal(map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "bento", "version": "1"},
	})
	body, _ := json.Marshal(message{JSONRPC: "2.0", ID: json.RawMessage("0"), Method: "initialize", Params: params})
	resp, err := p.post(ctx, t, body, nil, "")
	if err != nil {
		return "", err
	}
	sid = resp.Header.Get(sessionHeader)
	if _, err := readReply(resp, json.RawMessage("0"), t.Server.Name); err != nil {
		return "", err
	}
	note, _ := json.Marshal(message{JSONRPC: "2.0", Method: "notifications/initialized"})
	if r, err := p.post(ctx, t, note, nil, sid); err == nil {
		r.Body.Close()
	}
	p.mu.Lock()
	if p.own == nil {
		p.own = map[string]string{}
	}
	p.own[t.Key()] = sid
	p.mu.Unlock()
	return sid, nil
}

func readReply(resp *http.Response, id json.RawMessage, name string) (message, error) {
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return message{}, errors.New(statusWords(name, resp.StatusCode, bodyLine(body)))
	}
	var found *message
	each := func(b []byte) {
		var m message
		if json.Unmarshal(b, &m) == nil && found == nil && bytes.Equal(m.ID, id) && m.Method == "" {
			found = &m
		}
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		_ = scanEvents(resp.Body, nil, func(b []byte) bool { each(b); return found == nil })
	} else {
		b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			return message{}, fmt.Errorf("%s's answer broke off: %s", name, said.Of(err))
		}
		each(b)
	}
	if found == nil {
		return message{}, errors.New(name + " sent no answer to bento's request")
	}
	return *found, nil
}

func (p *Proxy) post(ctx context.Context, t Target, body []byte, in http.Header, sid string) (*http.Response, error) {
	return p.send(ctx, t, http.MethodPost, body, in, sid)
}

func (p *Proxy) send(ctx context.Context, t Target, method string, body []byte, in http.Header, sid string) (*http.Response, error) {
	if p.Creds == nil {
		return nil, errors.New("bento's proxy has no credentials")
	}
	for try := 0; try < 2; try++ {
		addr, err := p.Creds.URL(ctx, t)
		if err != nil {
			return nil, err
		}
		h, err := p.Creds.Headers(ctx, t)
		if err != nil {
			return nil, err
		}
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		out, err := http.NewRequestWithContext(ctx, method, addr, rd)
		if err != nil {
			return nil, err
		}
		for _, k := range []string{"Accept", "Content-Type", "MCP-Protocol-Version", "Last-Event-ID"} {
			if v := in.Get(k); v != "" {
				out.Header.Set(k, v)
			}
		}
		if out.Header.Get("Accept") == "" {
			out.Header.Set("Accept", "application/json, text/event-stream")
		}
		if body != nil && out.Header.Get("Content-Type") == "" {
			out.Header.Set("Content-Type", "application/json")
		}
		if sid != "" {
			out.Header.Set(sessionHeader, sid)
		}
		for k, v := range h {
			out.Header[k] = v
		}
		resp, err := p.client(t).Do(out)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusUnauthorized {
			return resp, nil
		}
		resp.Body.Close()
		retry, err := p.Creds.Refused(ctx, t)
		if err != nil {
			return nil, err
		}
		if !retry {
			break
		}
	}
	p.Creds.Unusable(t.Server.URL)
	return nil, ErrSignIn
}

func (p *Proxy) forward(w http.ResponseWriter, req *http.Request, t Target, body []byte, s *session, seen func(message)) {
	ctx := req.Context()
	if req.Method != http.MethodGet {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.within())
		defer cancel()
	}
	var m message
	_ = json.Unmarshal(body, &m)
	resp, err := p.send(ctx, t, req.Method, body, req.Header, p.upstreamOf(req, s))
	if errors.Is(err, ErrSignIn) {
		if m.ID == nil {
			http.Error(w, t.Server.Name+" "+ErrSignIn.Error(), http.StatusServiceUnavailable)
			return
		}
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32001, Message: t.Server.Name + " " + ErrSignIn.Error()}})
		return
	}
	if err != nil {
		upstreamFailed(w, m, p.failed(t, err))
		return
	}
	if r, ok := p.refusal(t, resp); ok && m.ID != nil {
		writeMessage(w, message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{Code: -32003, Message: r.Told}})
		return
	}
	var keep func(http.Header)
	if s != nil {
		keep = func(h http.Header) { h.Del(sessionHeader) }
	}
	p.relay(w, resp, keep, seen, m.ID, func(err error) string { return p.cutWords(t, err) })
}

func (p *Proxy) cutWords(t Target, err error) string {
	if err == nil {
		return t.Server.Name + " ended its answer without a result."
	}
	return p.failed(t, err)
}

func (p *Proxy) relay(w http.ResponseWriter, resp *http.Response, fix func(http.Header), seen func(message), id json.RawMessage, cut func(error) string) {
	defer resp.Body.Close()
	for _, k := range []string{"Content-Type", sessionHeader, "Cache-Control"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	if fix != nil {
		fix(w.Header())
	}
	w.WriteHeader(resp.StatusCode)
	got := false
	read := func(b []byte) {
		var m message
		if json.Unmarshal(b, &m) != nil || m.Method != "" {
			return
		}
		got = got || bytes.Equal(m.ID, id)
		if seen != nil {
			seen(m)
		}
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		err := scanEvents(resp.Body, w, func(b []byte) bool { read(b); return true })
		if !got && id != nil && resp.StatusCode/100 == 2 {
			writeEvent(w, message{ID: id, Error: &rpcError{Code: -32000, Message: cut(err)}})
			flush(w)
		}
		return
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	_, _ = w.Write(b)
	read(bytes.TrimSpace(b))
}

func scanEvents(r io.Reader, w io.Writer, each func([]byte) bool) error {
	br := bufio.NewReader(r)
	var data bytes.Buffer
	for {
		line, err := br.ReadBytes('\n')
		if w != nil && len(line) > 0 {
			_, _ = w.Write(line)
		}
		trimmed := bytes.TrimRight(line, "\r\n")
		switch {
		case len(trimmed) == 0 && len(line) > 0:
			if w != nil {
				flush(w)
			}
			if data.Len() > 0 {
				more := each(bytes.Clone(data.Bytes()))
				data.Reset()
				if !more {
					return nil
				}
			}
		case bytes.HasPrefix(trimmed, []byte("data:")):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.Write(bytes.TrimPrefix(bytes.TrimPrefix(trimmed, []byte("data:")), []byte(" ")))
		}
		if err != nil {
			if data.Len() > 0 {
				each(data.Bytes())
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func flush(w io.Writer) {
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func writeMessage(w http.ResponseWriter, m message) {
	if m.JSONRPC == "" {
		m.JSONRPC = "2.0"
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m)
}
