package concierge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

const ServerName = "bento"

const ProtocolVersion = "2025-06-18"

var knownVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

type Caller struct {
	ProjectReader       bool
	ID                  core.ID
	Access              core.AgentAccess
	Terminals           core.AgentTerminals
	SpaceToolsOff       bool
	Kind                core.AgentKind
	Sandbox             core.SandboxType
	Home                core.HomeMode
	Skills              core.SkillsMode
	RemEnv              string
	RemEnvTools         bool
	RemEnvMachineDocker bool
	Place               core.Place
	ToolsOff            bool
	Places              bool
	Kept                bool
	Env                 core.AgentEnv
	ChangeWords         string
}

func (c Caller) Agent() bool { return c.ID != core.CallerConcierge }

type Handler func(ctx context.Context, caller Caller, tool string, args json.RawMessage) (any, error)

type Server struct {
	Handle          Handler
	Instructions    string
	InstructionsFor func(Caller) string
	Every           time.Duration
}

type waitKey struct{}

func WaitOf(ctx context.Context) (mcp.Waiting, bool) {
	w, ok := ctx.Value(waitKey{}).(mcp.Waiting)
	return w, ok
}

func Holding(ctx context.Context, say func(words string)) context.Context {
	return context.WithValue(ctx, waitKey{}, mcp.Waiting(say))
}

func (s *Server) Serve(w http.ResponseWriter, req *http.Request, caller Caller) {
	if caller.Agent() && caller.Access == core.AgentsNone {
		http.NotFound(w, req)
		return
	}
	switch req.Method {
	case http.MethodPost:
	case http.MethodDelete:
		w.WriteHeader(http.StatusOK)
		return
	default:
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, 4<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	body = []byte(strings.TrimSpace(string(body)))
	if len(body) > 0 && body[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(body, &batch); err != nil {
			writeJSON(w, errorResponse(nil, codeParse, err.Error()))
			return
		}
		var out []response
		for _, msg := range batch {
			if r, ok := s.one(req.Context(), caller, msg); ok {
				out = append(out, r)
			}
		}
		if len(out) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, out)
		return
	}
	var head request
	if json.Unmarshal(body, &head) == nil && head.Method == "tools/call" && head.ID != nil {
		s.callHeld(w, req, caller, head, body)
		return
	}
	r, ok := s.one(req.Context(), caller, body)
	if !ok {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, r)
}

func (s *Server) callHeld(w http.ResponseWriter, req *http.Request, caller Caller, head request, body []byte) {
	every := s.Every
	if every <= 0 {
		every = mcp.ProgressEvery
	}
	reply := mcp.NewReply(w, req, head.ID, head.Params, every)
	defer reply.End()
	ctx := req.Context()
	if reply.Holds() {
		ctx = context.WithValue(ctx, waitKey{}, mcp.Waiting(reply.Wait))
	}
	r, _ := s.one(ctx, caller, body)
	reply.Send(r)
}

const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func errorResponse(id json.RawMessage, code int, msg string) response {
	if id == nil {
		id = json.RawMessage("null")
	}
	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

func (s *Server) InstructionsSaid(caller Caller) string {
	instructions := s.Instructions
	if s.InstructionsFor != nil {
		instructions = s.InstructionsFor(caller)
	}
	return oswords.Say(instructions)
}

func (s *Server) one(ctx context.Context, caller Caller, msg json.RawMessage) (response, bool) {
	var r request
	if err := json.Unmarshal(msg, &r); err != nil {
		return errorResponse(nil, codeParse, err.Error()), true
	}
	if r.ID == nil {
		return response{}, false
	}
	if r.Method == "" {
		return errorResponse(r.ID, codeInvalidRequest, "no method"), true
	}
	ok := func(result any) (response, bool) {
		return response{JSONRPC: "2.0", ID: r.ID, Result: result}, true
	}
	switch r.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(r.Params, &p)
		version := ProtocolVersion
		for _, v := range knownVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		result := map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": ServerName, "title": "bento", "version": "1"},
		}
		if instructions := s.InstructionsSaid(caller); instructions != "" {
			result["instructions"] = instructions
		}
		return ok(result)
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		var tools []map[string]any
		for _, t := range ToolsFor(caller) {
			tools = append(tools, t.describe())
		}
		return ok(map[string]any{"tools": tools})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(r.Params, &p); err != nil {
			return errorResponse(r.ID, codeInvalidParams, err.Error()), true
		}
		if _, found := LookupFor(caller, p.Name); !found && p.Name != RetiredShip {
			return errorResponse(r.ID, codeInvalidParams, UnknownTool(caller, p.Name).Error()), true
		}
		return ok(s.Call(ctx, caller, p.Name, p.Arguments).content())
	case "resources/list":
		return ok(map[string]any{"resources": []any{}})
	case "prompts/list":
		return ok(map[string]any{"prompts": []any{}})
	}
	return errorResponse(r.ID, codeNoMethod, "method not found: "+r.Method), true
}

type Result struct {
	Text    string
	IsError bool
}

func (r Result) content() map[string]any {
	out := map[string]any{"content": []map[string]any{{"type": "text", "text": r.Text}}}
	if r.IsError {
		out["isError"] = true
	}
	return out
}

func (s *Server) Call(ctx context.Context, caller Caller, name string, args json.RawMessage) Result {
	if name == RetiredShip {
		return Result{Text: ShipSplit, IsError: true}
	}
	if _, found := LookupFor(caller, name); !found {
		return Result{Text: UnknownTool(caller, name).Error(), IsError: true}
	}
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	if s.Handle == nil {
		return toolError(errors.New("the app is not ready"))
	}
	out, err := s.Handle(ctx, caller, name, args)
	if err != nil {
		return toolError(err)
	}
	var text string
	switch v := out.(type) {
	case string:
		text = v
	case nil:
		text = "ok"
	default:
		b, err := json.MarshalIndent(v, "", " ")
		if err != nil {
			return toolError(fmt.Errorf("encoding the result: %w", err))
		}
		text = string(b)
	}
	return Result{Text: text}
}

func toolError(err error) Result {
	return Result{Text: err.Error(), IsError: true}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

const ToolTimeout = int(24 * time.Hour / time.Millisecond)

func Config(url string) string {
	b, _ := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			ServerName: map[string]any{"type": "http", "url": url, "timeout": ToolTimeout},
		},
	})
	return string(b)
}
