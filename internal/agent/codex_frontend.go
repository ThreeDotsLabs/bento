package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"golang.org/x/net/websocket"
)

func (b *CodexBackend) startFrontend() error {
	ln, err := net.Listen("unix", strings.TrimPrefix(b.endpoint, "unix://"))
	if err != nil {
		return fmt.Errorf("opening Codex's terminal connection: %w", err)
	}
	b.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: websocket.Server{
		Handshake: func(*websocket.Config, *http.Request) error { return nil },
		Handler:   websocket.Handler(b.terminal),
	}}
	crash.Go("serving Codex's terminal connection", func() { _ = b.server.Serve(ln) })
	return nil
}

func (b *CodexBackend) terminal(ws *websocket.Conn) {
	b.mu.Lock()
	primary := b.frontend == nil
	if primary {
		b.frontend, b.frontendReady = ws, false
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		if b.frontend == ws {
			b.frontend = nil
			b.frontendReady = false
		}
		for id, request := range b.forwarded {
			if request.Owner == ws {
				delete(b.forwarded, id)
			}
		}
		b.mu.Unlock()
		_ = ws.Close()
	}()
	for {
		var wire string
		if websocket.Message.Receive(ws, &wire) != nil {
			return
		}
		var req map[string]json.RawMessage
		if json.Unmarshal([]byte(wire), &req) != nil {
			return
		}
		var method string
		_ = json.Unmarshal(req["method"], &method)
		switch method {
		case "initialize":
			b.mu.Lock()
			result := b.initializeResult
			b.mu.Unlock()
			data, _ := json.Marshal(map[string]any{"id": req["id"], "result": result})
			if b.writeFrontend(ws, data) != nil {
				return
			}
			continue
		case "initialized":
			if !primary {
				continue
			}
			b.mu.Lock()
			b.frontendReady = true
			queued := b.queued
			b.queued = nil
			b.mu.Unlock()
			for _, data := range queued {
				if b.writeFrontend(ws, data) != nil {
					return
				}
			}
			continue
		case "thread/resume", "thread/read", "thread/turns/list", "thread/items/list":
			if result, ok := b.freshThreadResult(method, req["params"]); ok {
				data, _ := json.Marshal(map[string]any{"id": req["id"], "result": result})
				if b.writeFrontend(ws, data) != nil {
					return
				}
				continue
			}
		}
		if note, own := b.ownSignIn(method); own {
			data, _ := json.Marshal(map[string]any{"id": req["id"], "error": map[string]any{"code": -32600, "message": note}})
			if b.writeFrontend(ws, data) != nil {
				return
			}
			continue
		}
		if method == "thread/start" || method == "thread/resume" || method == "thread/fork" {
			if err := b.protectNativeThread(req); err != nil {
				data, _ := json.Marshal(map[string]any{"id": req["id"], "error": map[string]any{"code": -32602, "message": err.Error()}})
				if b.writeFrontend(ws, data) != nil {
					return
				}
				continue
			}
		}
		if method != "" && len(req["id"]) > 0 {
			trust := b.hookTrustRequest(method, req["params"])
			b.mu.Lock()
			b.next++
			id := b.next
			b.forwarded[id] = codexForward{ID: append(json.RawMessage(nil), req["id"]...), Owner: ws, Method: method, HookTrust: trust}
			b.mu.Unlock()
			req["id"], _ = json.Marshal(id)
		}
		if b.send(req) != nil {
			return
		}
	}
}

func (b *CodexBackend) protectNativeThread(req map[string]json.RawMessage) error {
	var params map[string]any
	if len(req["params"]) > 0 {
		if err := json.Unmarshal(req["params"], &params); err != nil {
			return err
		}
	}
	if params == nil {
		params = map[string]any{}
	}
	b.mu.Lock()
	dir := b.pane.Dir
	provider := b.modelProvider
	config := make(map[string]any, len(b.threadConfig))
	for key, value := range b.threadConfig {
		config[key] = value
	}
	names := b.mcpNames
	b.mu.Unlock()
	if provider != "" {
		params["modelProvider"] = provider
	}
	if cwd, _ := params["cwd"].(string); cwd != "" && cwd != dir {
		return fmt.Errorf("start a new bento agent to change its working directory and review MCP permissions")
	}
	if names != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var effective codexConfigRead
		if err := b.Call(ctx, "config/read", map[string]any{"cwd": dir}, &effective); err != nil {
			return err
		}
		for name := range effective.Config.Servers {
			if !names[name] {
				return fmt.Errorf("MCP configuration changed; restart this bento agent to review permissions")
			}
		}
	}
	native, _ := params["config"].(map[string]any)
	if native == nil {
		native = map[string]any{}
	}
	for key := range native {
		if key == "mcp_servers" || strings.HasPrefix(key, "mcp_servers.") {
			delete(native, key)
		}
	}
	for key, value := range config {
		native[key] = value
	}
	if len(native) > 0 {
		params["config"] = native
	}
	var err error
	req["params"], err = json.Marshal(params)
	return err
}

func (b *CodexBackend) freshThreadResult(method string, params json.RawMessage) (json.RawMessage, bool) {
	var p struct {
		ThreadID string `json:"threadId"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.fresh || b.hadTurn || p.ThreadID != b.snapshot.ThreadID {
		return nil, false
	}
	if method == "thread/turns/list" || method == "thread/items/list" {
		data, _ := json.Marshal(map[string]any{"data": []any{}, "nextCursor": nil, "backwardsCursor": nil})
		return data, true
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(b.threadResult, &result) != nil {
		return nil, false
	}
	if method == "thread/read" {
		data, _ := json.Marshal(map[string]json.RawMessage{"thread": result["thread"]})
		return data, true
	}
	mode := "default"
	if b.plan {
		mode = "plan"
	}
	result["collaborationMode"], _ = json.Marshal(map[string]any{"mode": mode, "settings": map[string]any{"model": b.snapshot.Model, "reasoning_effort": nil, "developer_instructions": nil}})
	for _, key := range []string{"initialTurnsPage", "turnsBackwardsCursor", "itemsBackwardsCursor"} {
		result[key] = json.RawMessage("null")
	}
	data, _ := json.Marshal(result)
	return data, true
}

func (b *CodexBackend) forward(data json.RawMessage) {
	b.mu.Lock()
	ws := b.frontend
	if ws == nil || !b.frontendReady {
		if len(b.queued) < 256 {
			b.queued = append(b.queued, append(json.RawMessage(nil), data...))
		} else {
			b.err = fmt.Errorf("Codex's terminal disconnected before it could receive its pending events")
			b.snapshot.Connected = false
			b.mu.Unlock()
			_ = b.conn.Close()
			return
		}
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	if b.writeFrontend(ws, data) != nil {
		_ = ws.Close()
	}
}

func (b *CodexBackend) writeFrontend(ws *websocket.Conn, data []byte) error {
	b.frontendWrite.Lock()
	defer b.frontendWrite.Unlock()
	_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return websocket.Message.Send(ws, string(data))
}

const CodexSignInEnv = "BENTO_CODEX_SIGN_IN"

func (b *CodexBackend) ownSignIn(method string) (string, bool) {
	switch method {
	case "account/logout", "account/login/start", "account/login/cancel":
	default:
		return "", false
	}
	b.mu.Lock()
	note := envValue(b.pane.Key.Env, CodexSignInEnv)
	b.mu.Unlock()
	return note, note != ""
}
