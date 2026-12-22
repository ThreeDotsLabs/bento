package settingsview

import (
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) McpNewAsk(pane core.Pane, ag core.Agent) (asksheet.Ask, bool) {
	waiting := u.McpWaiting(pane)
	if len(waiting) == 0 {
		return asksheet.Ask{}, false
	}
	sp, wt, _, _ := u.State().Pane(pane.ID)
	x := waiting[0]
	facts, known := u.ServerFactsOf(sp.ID, wt.ID, x)
	by, _, written := u.ServerWritten(wt.ID, x, facts, known)
	who := "The repository"
	if file, above := mcpFileShown(u.Home(), x.File, wt.Path); above {
		who, _, _ = strings.Cut(file, ",")
	}
	a := asksheet.Ask{ID: "mcp-new:" + x.Name, Caution: true,
		Title: who + " wants agents in " + sp.Name + " to use " + x.Name,
		No:    asksheet.Button{Label: "Don't Allow"},
		Yes:   asksheet.Button{Label: "Allow in " + sp.Name, Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary},
		More: []asksheet.Item{
			{ID: "task", Label: "Allow in " + wt.DisplayName() + " Only",
				Line: "Agents in " + wt.DisplayName() + ", from their next start, until the worktree is removed. Other worktrees of " + sp.Name + " don't get it."},
			{ID: mcpNewAll, Label: "Always Allow All of " + x.Name + "'s Tools in " + sp.Name, Caution: true,
				Line: "Every agent in " + sp.Name + ", now and later, calls any " + x.Name + " tool without a prompt: " + allToolsWords(facts, known) + ", and tools " + x.Name + " adds later. Until you revoke it in " + core.PermissionsPage(sp.Name) + "."},
		},
		Dots: []asksheet.Item{
			{ID: "off", Label: "Turn " + x.Name + " Off in " + sp.Name, Line: "It stays off, and nothing asks about this definition again, until you change it in Settings › " + sp.Name + " › MCP and permissions."},
		},
		Link: asksheet.Button{Label: "Review in Settings…"},
	}
	switch {
	case written:
		a.Title = by + " wrote " + x.Name + " into .mcp.json: it wants agents in " + wt.DisplayName() + " to use it"
		a.Yes = asksheet.Button{Label: "Allow in " + wt.DisplayName() + " Only", Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary}
		a.More = nil
	case known && facts.Commit != "":
		a.Reason, a.By = "added "+x.Name+" to .mcp.json", facts.Author+", "+facts.Commit
	}
	if r := mcpAskedWhy(u, pane.ID, x.Name); r != "" {
		a.Reason, a.By = r, kit.CmpOr(ag.Name, "the agent")
	}
	a.Rows = append(a.Rows, asksheet.Row{ID: "server", Kind: "Server", Value: x.Name, Mono: true})
	from, above := mcpFileShown(u.Home(), x.File, wt.Path)
	if known && !facts.Committed && !above {
		from += " in " + wt.DisplayName() + ", not committed"
	}
	a.Rows = append(a.Rows, asksheet.Row{ID: "from", Kind: "From", Value: from, Mono: true})
	talks := "runs beside the agent, as you: " + x.Command
	if x.URL != "" {
		talks = mcp.ShownAddress(mcp.Source(x.Source), x.URL)
		if mcpLocal(x.Source, x.URL) {
			talks += " · a service on your Mac"
		}
	}
	a.Rows = append(a.Rows, asksheet.Row{ID: "talks", Kind: "Talks to", Value: talks, Mono: x.URL == ""})
	sends := x.Sends
	switch {
	case x.URL == "":
		sends = uiview.JoinNonEmpty(" · ", x.Sends, "what its command reads: bento can't hold it")
	case sends != "":
	case mcpLocal(x.Source, x.URL):
		sends = "nothing bento keeps · the service signs you in itself"
	default:
		sends = "your sign-in to it, held by bento"
	}
	a.Rows = append(a.Rows, asksheet.Row{ID: "sends", Kind: "Sends", Value: sends})
	if known && facts.Listed {
		a.Rows = append(a.Rows, asksheet.Row{ID: "tools", Kind: "Tools", Value: toolsWords(facts)})
	}
	if len(waiting) > 1 {
		names := make([]string, 0, len(waiting)-1)
		for _, w := range waiting[1:] {
			names = append(names, w.Name)
		}
		a.Then = append(a.Then, asksheet.Then{ID: "more", Title: "Then: " + joinAnd(names) + ", from the same .mcp.json"})
	}
	return a, true
}

const mcpNewAll = "all"

func allToolsWords(f mcp.ServerFacts, known bool) string {
	if !known || !f.Listed || f.ToolsErr != "" || len(f.Tools) == 0 {
		return "the ones that read, change and delete"
	}
	var reads, changes, deletes int
	for _, t := range f.Tools {
		switch t.Tier {
		case mcp.ReadOnly:
			reads++
		case mcp.Destructive:
			deletes++
		default:
			changes++
		}
	}
	var parts []string
	for _, p := range []struct {
		n        int
		one, two string
	}{{reads, "read", "reads"}, {changes, "change", "changes"}, {deletes, "delete", "deletes"}} {
		if p.n > 0 {
			parts = append(parts, kit.Plural(p.n, p.one, p.two))
		}
	}
	return "its " + joinAnd(parts)
}

func toolsWords(f mcp.ServerFacts) string {
	if f.ToolsErr != "" {
		return "not listed yet: " + f.ToolsErr
	}
	reads := 0
	for _, t := range f.Tools {
		if t.Tier == mcp.ReadOnly {
			reads++
		}
	}
	n := len(f.Tools)
	if n == 0 {
		return "none listed"
	}
	return strconv.Itoa(n) + ": " + kit.Plural(reads, "read allowed", "reads allowed") + ", " + kit.Plural(n-reads, "change asks", "changes ask")
}

func mcpAskedWhy(u *SettingsView, pane core.ID, name string) string {
	for _, r := range u.State().MCP.Requests {
		if r.Caller == pane && r.Name == name && r.Why != "" {
			return r.Why
		}
	}
	return ""
}

func (u *SettingsView) McpNewAnswer(pane core.Pane, press asksheet.Press) {
	waiting := u.McpWaiting(pane)
	if len(waiting) == 0 || press.Kind == asksheet.PressNone {
		return
	}
	sp, wt, _, _ := u.State().Pane(pane.ID)
	x := waiting[0]
	facts, known := u.ServerFactsOf(sp.ID, wt.ID, x)
	_, _, written := u.ServerWritten(wt.ID, x, facts, known)
	decide := func(scope core.MCPScope) {
		cmd := core.DecideMCPServer{SpaceID: sp.ID, Name: x.Name, Hash: x.Hash, Scope: scope, At: time.Now()}
		if scope == core.MCPForTask {
			cmd.WorktreeID = wt.ID
		}
		u.Sink().Push(cmd)
	}
	switch press.Kind {
	case asksheet.PressNo:
		aside := make([]core.MCPDefinition, len(waiting))
		for i, w := range waiting {
			aside[i] = core.MCPDefinition{Name: w.Name, Hash: w.Hash}
		}
		u.Sink().Push(core.PutMCPServersAside{SpaceID: sp.ID, Servers: aside, At: time.Now()})
	case asksheet.PressYes:
		if written {
			decide(core.MCPForTask)
		} else {
			decide(core.MCPForSpace)
		}
	case asksheet.PressMore:
		switch {
		case press.ID == "task":
			decide(core.MCPForTask)
		case press.ID == mcpNewAll && !written:
			who := "the agent"
			if ag, ok := u.State().AgentForPane(pane.ID); ok && ag.Name != "" {
				who = ag.Name
			}
			u.Sink().Push(core.DecideMCPServer{SpaceID: sp.ID, Name: x.Name, Hash: x.Hash, Scope: core.MCPForSpace, AllTools: true,
				Where: "on " + who + "'s bar in " + wt.DisplayName(), At: time.Now()})
		}
	case asksheet.PressDots:
		if press.ID == "off" {
			decide(core.MCPNever)
		}
	case asksheet.PressLink:
		u.ReviewServer(pane.ID, x.Name)
	}
}
