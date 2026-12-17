package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type mcpServerOut struct {
	Name  string       `json:"name"`
	From  string       `json:"from"`
	Host  string       `json:"host,omitempty"`
	Goes  string       `json:"goes"`
	State string       `json:"state"`
	Why   string       `json:"why,omitempty"`
	Runs  int          `json:"tools_that_run,omitempty"`
	Asks  int          `json:"tools_that_ask,omitempty"`
	Off   []mcpToolOff `json:"tools_turned_off,omitempty"`
}

type mcpToolOff struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

const (
	mcpAvailable     = "available"
	mcpWaiting       = "waiting for the user"
	mcpAsked         = "asked: waiting for the user"
	mcpAfterRestart  = "approved, available after a restart"
	mcpNever         = "the user said never in this space"
	mcpNeedsSignIn   = "needs the user to sign in to it in bento"
	mcpNotInSandbox  = "not in this sandbox"
	mcpTurnedOff     = "turned off by the user"
	mcpConciergeNone = "The Concierge has no MCP servers of its own: it reads GitHub through bento's built-in server."
)

func (a *App) listMCPServers(caller core.ID) (any, error) {
	sp, wt, p, ok := a.State.Pane(caller)
	if !ok {
		return mcpConciergeNone, nil
	}
	out := []mcpServerOut{}
	for _, u := range p.MCP {
		o := mcpServerOut{Name: u.Name, From: mcpFrom(u.Source), Host: u.Host, Goes: mcpGoes(u), State: mcpAvailable, Why: u.Why}
		switch mcp.Route(u.Route) {
		case mcp.Off:
			o.State, o.Why = a.mcpOffState(caller, sp, wt, u), ""
		case mcp.NotHere:
			o.State = mcpNotInSandbox
		case mcp.TurnedOff:
			o.State, o.Why = mcpTurnedOff, core.ServerOffWords(u.Name, sp.Name)
		case mcp.ThroughBento:
			for _, w := range a.State.MCP.SignIns {
				if w.Caller == caller && w.Server == u.Name {
					o.State = mcpNeedsSignIn
				}
			}
		}
		if mcp.Route(u.Route) != mcp.TurnedOff && mcp.Route(u.Route) != mcp.NotHere {
			a.mcpToolsOut(&o, caller, sp, u)
		}
		out = append(out, o)
	}
	return map[string]any{"servers": out}, nil
}

func (a *App) mcpToolsOut(o *mcpServerOut, caller core.ID, sp core.Space, u core.MCPServerUse) {
	yours := mcp.Server{Source: mcp.Source(u.Source)}.Yours()
	server := u.Name
	if mcp.Route(u.Route) != mcp.ThroughBento {
		server = mcp.ClaudeName(u.Name)
	}
	held := mcp.Route(u.Route) == mcp.ThroughBento || u.Hold == string(mcp.HeldByAsk)
	seen := map[string]bool{}
	decide := func(name string, mark core.MCPMark, tightened bool) {
		if seen[name] {
			return
		}
		seen[name] = true
		p := a.State.Permission(core.PermissionCall{Caller: caller, SpaceID: sp.ID, Server: server, Tool: name, Mark: mark, Yours: yours, Tightened: tightened})
		switch {
		case p.Off():
			o.Off = append(o.Off, mcpToolOff{Name: name, Why: p.Why})
		case !held:
		case p.Runs():
			o.Runs++
		default:
			o.Asks++
		}
	}
	if u.URL != "" {
		for _, t := range a.mcpRT().tools.Of(u.URL) {
			decide(t.Name, mcpMark(t, true), t.Tightened)
		}
	}
	for _, name := range a.State.OffTools(sp.ID, server, yours) {
		decide(name, core.MarkUnknown, false)
	}
}

func (a *App) mcpOffState(caller core.ID, sp core.Space, wt core.Worktree, u core.MCPServerUse) string {
	for _, c := range a.State.MCP.Consents {
		if c.SpaceID != sp.ID || c.Name != u.Name || c.WorktreeID != "" && c.WorktreeID != wt.ID {
			continue
		}
		if c.Use {
			return mcpAfterRestart
		}
		return mcpNever
	}
	for _, r := range a.State.MCP.Requests {
		if r.Caller == caller && r.Name == u.Name {
			return mcpAsked
		}
	}
	return mcpWaiting
}

func mcpFrom(src string) string {
	switch mcp.Source(src) {
	case mcp.FromProject:
		return "the repository's .mcp.json"
	case mcp.FromLocal:
		return "the user's config for this folder"
	case mcp.FromBento:
		return "bento (GitHub, read-only)"
	}
	return "the user's config"
}

func mcpGoes(u core.MCPServerUse) string {
	switch mcp.Route(u.Route) {
	case mcp.ThroughBento:
		if u.Hold == string(mcp.HeldByProxy) {
			return "through bento: a write waits on the user's card"
		}
		return "through bento"
	case mcp.Beside:
		return "beside you"
	case mcp.NotHere:
		return "not in this sandbox"
	case mcp.Off:
		return "off"
	}
	if u.Hold == string(mcp.HeldByAsk) {
		return "as you have it: Claude asks the user before each call"
	}
	return "as you have it"
}

func (a *App) requestMCPServer(now time.Time, caller core.ID, raw json.RawMessage) (any, error) {
	var args struct {
		Name string `json:"name"`
		Why  string `json:"why"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	sp, wt, p, ok := a.State.Pane(caller)
	if !ok {
		return nil, errors.New(mcpConciergeNone)
	}
	name := strings.TrimSpace(args.Name)
	for _, u := range p.MCP {
		if u.Name != name {
			continue
		}
		if mcp.Route(u.Route) != mcp.Off {
			return name + " is " + mcpGoes(u) + " already.", nil
		}
		if mcp.Refused(u.Why) {
			return nil, errors.New(name + " is off for good: " + u.Why + ".")
		}
		switch state := a.mcpOffState(caller, sp, wt, u); state {
		case mcpAfterRestart:
			return "The user approved " + name + ": it is available after a restart, which they start.", nil
		case mcpNever:
			return nil, errors.New("The user said never to use " + name + " in this space.")
		}
		if err := a.Dispatch(now, core.RequestMCPServer{Caller: caller, SpaceID: sp.ID, WorktreeID: wt.ID, Name: name, Hash: u.Hash, Why: strings.TrimSpace(args.Why), At: now}); err != nil {
			return nil, err
		}
		return "Asked the user about " + name + ". Keep working without it; once they approve, it is available after a restart.", nil
	}
	return nil, errors.New("no server " + name + " in your start: list_mcp_servers names them")
}

func (a *App) permissionRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	server, tool, group := strings.TrimSpace(p["server"]), strings.TrimSpace(p["tool"]), core.MCPGroup(strings.TrimSpace(p["group"]))
	if server == "" {
		return row, errors.New("server is required: the server as list_mcp_servers names it")
	}
	if (tool == "") == (group == "") {
		return row, errors.New("name one tool, or one group of the server's tools (read-only, not-marked, destructive)")
	}
	if group != "" && !slices.Contains(core.MCPGroups, group) {
		return row, fmt.Errorf("unknown group %q: read-only, not-marked or destructive", group)
	}
	rule, ok := core.ParseMCPRule(p["rule"])
	if !ok {
		return row, fmt.Errorf("rule is off, asks or runs, not %q", p["rule"])
	}
	where := cmp.Or(strings.TrimSpace(p["where"]), "space")
	if where != "space" && where != "everywhere" {
		return row, fmt.Errorf("where is space or everywhere, not %q", where)
	}
	why := strings.TrimSpace(p["why"])
	if why == "" {
		return row, errors.New("why is required: one sentence the user reads on the card")
	}
	sp, err := a.findSpace(sc, p["space"])
	if sc.pane != "" {
		if own, _, _, ok := a.State.Pane(sc.pane); ok {
			sp, err = own, nil
		}
	}
	if err != nil {
		return row, err
	}
	mark := a.markOf(sc.pane, server, tool)
	if group != "" {
		mark = map[core.MCPGroup]core.MCPMark{core.GroupReadOnly: core.MarkReadOnly, core.GroupNotMarked: core.MarkNone, core.GroupDestructive: core.MarkDestructive}[group]
	}
	if rule == core.MCPRuleRuns && mark == core.MarkDestructive {
		return row, errors.New("refused: a destructive tool runs without asking only by the user's own rule on their page; propose asks, or ask them")
	}
	if sc.pane == "" && where == "everywhere" && mark != core.MarkReadOnly {
		return row, errEverywhereBeyondReads
	}
	if sc.pane != "" && where == "everywhere" {
		return row, errEverywhereAgents
	}
	if rule == core.MCPRuleRuns && where == "everywhere" && mark != core.MarkReadOnly {
		return row, errors.New("refused: everywhere lets only a tool its server marks read-only run; propose it for your space")
	}
	p["space"], p["rule"], p["where"], p["why"] = string(sp.ID), string(rule), where, why
	kept := core.KeptMine
	if where == "everywhere" {
		kept = core.KeptSettings
	}
	w := core.PermissionWords(core.PermSubject{Rule: rule, Space: sp.Name, Server: server, Tool: tool, Group: group, Kept: kept})
	object := core.MCPServerWords(server) + " · " + tool
	if tool == "" {
		object = core.MCPToolRule{Server: server, Group: group}.Place()
	}
	who := "The Concierge"
	if ag, ok := a.State.AgentForPane(sc.pane); ok {
		who = ag.Name
		if _, wt, _, ok := a.State.Pane(sc.pane); ok {
			who += " in " + wt.DisplayName()
		}
	}
	verb := map[core.MCPRule]string{core.MCPRuleOff: "turn " + object + " off", core.MCPRuleAsks: "let " + object + " ask each time", core.MCPRuleRuns: "let " + object + " run without asking"}[rule]
	row.Title = capitalFirst(verb) + " " + w.Where
	row.Detail = who + " asks: " + verb + " for " + w.Who + ", " + w.Until + ". " + capitalFirst(w.Not) + ". Its why: " + why
	return row, nil
}

var errEverywhereBeyondReads = errors.New("a rule for every space on changes or deletes is out of your reach: Settings › Permissions' Everywhere rules beyond reads are the user's own. Propose it for this space (where: space), or say so and that they set it in Settings › Permissions")

var errEverywhereAgents = errors.New("a rule for every space is out of your reach: only the user sets it, in Settings › Permissions. Propose it for your space (where: space), or say so and that they set it there")

func (a *App) markOf(pane core.ID, server, tool string) core.MCPMark {
	if tool == "" {
		return core.MarkUnknown
	}
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return core.MarkUnknown
	}
	for _, u := range p.MCP {
		if (u.Name == server || mcp.ClaudeName(u.Name) == server) && u.URL != "" {
			if t, ok := a.mcpRT().tools.Tool(u.URL, tool); ok {
				return mcpMark(t, true)
			}
		}
	}
	return core.MarkUnknown
}

func (a *App) executePermission(sc toolScope, now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	if p[ParamServerUse] != "" {
		a.executeServerReview(now, it, done)
		return
	}
	rule, _ := core.ParseMCPRule(p["rule"])
	r := core.MCPToolRule{Server: p["server"], Tool: p["tool"], Group: core.MCPGroup(p["group"]), Rule: rule}
	where := "on the Concierge's card"
	if ag, ok := a.State.AgentForPane(sc.pane); ok {
		where = "on " + ag.Name + "'s card"
		if _, wt, _, ok := a.State.Pane(sc.pane); ok {
			where += " in " + wt.DisplayName()
		}
	}
	var cmd core.Command = core.SaveSpaceRules{SpaceID: core.ID(p["space"]), Rules: []core.MCPToolRule{r}, Where: where, At: now}
	if p["where"] == "everywhere" {
		cmd = core.SetEverywhereRules{Rules: []core.MCPToolRule{r}, Where: where, At: now}
	}
	if err := a.Dispatch(now, cmd); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Note: "it holds from each agent's next call"})
}

func capitalFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
