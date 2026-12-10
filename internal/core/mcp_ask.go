package core

import (
	"slices"
	"strings"
	"time"
)

type MCPAsk struct {
	ID                 ID
	Caller             ID
	SpaceID            ID
	Server, Tool, Args string
	Fields             []MCPArg
	Object             string
	Description        string
	Asks               string
	Why                string
	Mark               MCPMark
	Yours              bool
	At                 time.Time
	Answered           string
	Until              time.Time
	AgentsOwn          bool
	Port, MacPort      int
	Program, Was       string
	Taken              int
	Last               bool
}

type MCPArg struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

const (
	BentoServer            = "bento"
	ReadTerminalTool       = "read_terminal"
	ReadTerminalWindowTool = "read_terminal_window"
)

func readsTerminal(server, tool string) bool {
	return server == BentoServer && (tool == ReadTerminalTool || tool == ReadTerminalWindowTool)
}

func readsWindow(server, tool string) bool {
	return server == BentoServer && tool == ReadTerminalWindowTool
}

const TerminalWindowWhy = "the Terminal window belongs to no space: its reads are allowed once, or until you close the asking tab"

const MCPAskAnsweredFor = 3 * time.Second

type MCPAskedTool struct {
	SpaceID ID        `json:"spaceId"`
	Server  string    `json:"server"`
	Tool    string    `json:"tool"`
	Asked   int       `json:"asked"`
	Allowed int       `json:"allowed"`
	Last    time.Time `json:"last"`
}

type AskMCPCall struct{ Ask MCPAsk }

type AnswerMCPAsk struct {
	ID      ID
	Allow   bool
	Scope   GrantScope
	MacPort int
	At      time.Time
}

type EndMCPAsks struct {
	Caller     ID
	ID         ID
	InTerminal bool
	Ran        string
	At         time.Time
}

type MCPAskAnswered struct {
	ID      ID
	Allow   bool
	Ended   bool
	Scope   GrantScope
	MacPort int
}

func (AskMCPCall) isCommand()   {}
func (AnswerMCPAsk) isCommand() {}
func (EndMCPAsks) isCommand()   {}
func (MCPAskAnswered) isEvent() {}

func (s *State) MCPAsksOf(caller ID) []MCPAsk {
	var out []MCPAsk
	for _, x := range s.MCP.Asks {
		if x.Caller == caller && x.Answered == "" {
			out = append(out, x)
		}
	}
	return out
}

func (s *State) MCPAskAnsweredOf(caller ID, now time.Time) (MCPAsk, bool) {
	for _, x := range s.MCP.Asks {
		if x.Caller == caller && x.Answered != "" && now.Before(x.Until) {
			return x, true
		}
	}
	return MCPAsk{}, false
}

func (s *State) MCPAskedTools(space ID, server string) []MCPAskedTool {
	var out []MCPAskedTool
	for _, t := range s.MCP.Asked {
		if t.SpaceID == space && t.Server == server {
			out = append(out, t)
		}
	}
	return out
}

func (s *State) MCPAskedServers(space ID) []string {
	var out []string
	for _, t := range s.MCP.Asked {
		if t.SpaceID == space && !slices.Contains(out, t.Server) {
			out = append(out, t.Server)
		}
	}
	slices.Sort(out)
	return out
}

func ClaudeAIServer(server string) bool { return strings.HasPrefix(server, ClaudeAIPrefix) }

const ClaudeAIPrefix = "claude_ai_"

func MCPServerWords(server string) string {
	if name, ok := strings.CutPrefix(server, ClaudeAIPrefix); ok {
		return "claude.ai " + strings.ReplaceAll(name, "_", " ")
	}
	return server
}

func (a *applier) applyMCPAsk(cmd Command) error {
	switch c := cmd.(type) {
	case AskMCPCall:
		a.pruneAnswered(c.Ask.At)
		x := c.Ask
		if x.ID == "" {
			x.ID = a.newRuntimeID("mcpask")
		}
		if x.SpaceID == "" {
			if sp, _, _, ok := a.s.Pane(x.Caller); ok {
				x.SpaceID = sp.ID
			}
		}
		a.s.MCP.Asks = append(a.s.MCP.Asks, x)
		a.countAsked(x, 1, 0)
		a.emit(MCPChanged{})
		return nil
	case AnswerMCPAsk:
		i := slices.IndexFunc(a.s.MCP.Asks, func(x MCPAsk) bool { return x.ID == c.ID })
		if i < 0 {
			return NotFoundError{"MCP ask", c.ID}
		}
		x := a.s.MCP.Asks[i]
		if x.Answered != "" {
			return ValidationError{x.Answered}
		}
		if from := a.s.WaitsFor(AskRef{Kind: AskClaude, ID: x.ID}); from != "" {
			return ValidationError{WaitsWhy(from)}
		}
		if _, _, p, ok := a.s.Pane(x.Caller); ok && p.JoinedFrom != "" && c.Allow {
			return ValidationError{JoinedWhy(p.JoinedFrom)}
		}
		a.s.MCP.Asks = slices.Delete(a.s.MCP.Asks, i, i+1)
		if c.Allow {
			a.countAsked(x, 0, 1)
			a.countAllow(x.Caller, allowKey(x.Server, x.Tool))
		}
		a.emit(MCPChanged{})
		a.emit(MCPAskAnswered{ID: x.ID, Allow: c.Allow, Scope: c.Scope, MacPort: c.MacPort})
		return nil
	case EndMCPAsks:
		if !c.InTerminal {
			a.endMCPAsks(c.Caller, c.ID)
			return nil
		}
		a.pruneAnswered(c.At)
		var ended []ID
		for i := range a.s.MCP.Asks {
			x := &a.s.MCP.Asks[i]
			if x.Caller != c.Caller || c.ID != "" && x.ID != c.ID || x.Answered != "" {
				continue
			}
			x.Answered, x.Until = "Answered in the terminal: not allowed", c.At.Add(MCPAskAnsweredFor)
			if c.Ran == "mcp__"+x.Server+"__"+x.Tool {
				x.Answered = "Answered in the terminal: allowed once"
			}
			ended = append(ended, x.ID)
		}
		if len(ended) > 0 {
			a.emit(MCPChanged{})
		}
		for _, id := range ended {
			a.emit(MCPAskAnswered{ID: id, Ended: true})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) endMCPAsks(caller, id ID) {
	var ended []ID
	a.s.MCP.Asks = slices.DeleteFunc(a.s.MCP.Asks, func(x MCPAsk) bool {
		if x.Caller != caller || id != "" && x.ID != id {
			return false
		}
		ended = append(ended, x.ID)
		return true
	})
	if len(ended) == 0 {
		return
	}
	a.emit(MCPChanged{})
	for _, id := range ended {
		a.emit(MCPAskAnswered{ID: id, Ended: true})
	}
}

func (a *applier) pruneAnswered(now time.Time) {
	a.s.MCP.Asks = slices.DeleteFunc(a.s.MCP.Asks, func(x MCPAsk) bool { return x.Answered != "" && !now.Before(x.Until) })
}

func (a *applier) countAsked(x MCPAsk, asked, allowed int) {
	if x.SpaceID == "" {
		return
	}
	for i := range a.s.MCP.Asked {
		t := &a.s.MCP.Asked[i]
		if t.SpaceID == x.SpaceID && t.Server == x.Server && t.Tool == x.Tool {
			t.Asked += asked
			t.Allowed += allowed
			t.Last = x.At
			return
		}
	}
	a.s.MCP.Asked = append(a.s.MCP.Asked, MCPAskedTool{SpaceID: x.SpaceID, Server: x.Server, Tool: x.Tool, Asked: asked, Allowed: allowed, Last: x.At})
}
