package settingsview

import (
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) McpWaiting(pane core.Pane) []core.MCPServerUse {
	sp, wt, _, ok := u.State().Pane(pane.ID)
	if !ok {
		return nil
	}
	var out []core.MCPServerUse
	for _, x := range pane.MCP {
		if mcp.Route(x.Route) != mcp.Off || mcp.Refused(x.Why) {
			continue
		}
		if decided, _ := u.State().MCPConsented(sp.ID, wt.ID, x.Name, x.Hash); decided {
			continue
		}
		if u.State().MCPPutAside(sp.ID, x.Name, x.Hash) && !u.McpAsked(pane.ID, x.Name) {
			continue
		}
		out = append(out, x)
	}
	return out
}

func (u *SettingsView) McpAsked(pane core.ID, name string) bool {
	return slices.ContainsFunc(u.State().MCP.Requests, func(r core.MCPRequest) bool { return r.Caller == pane && r.Name == name })
}

func (u *SettingsView) mcpWrittenBy(wt core.ID) (string, time.Time) {
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		if ag.WorktreeID == wt && slices.Contains(ag.Edited, ".mcp.json") {
			return ag.Name, ag.EditedAt
		}
	}
	return "", time.Time{}
}

func (u *SettingsView) McpNewBar(pane core.Pane, ag core.Agent) uiview.SlotView {
	waiting := u.McpWaiting(pane)
	id := "mcp-new-bar:" + string(pane.ID)
	v := uiview.SlotView{Strip: id, Accent: theme.Batch, Icon: u.Icons().Info, IconInk: theme.Batch, TextID: id, Ink: theme.Text}
	if len(waiting) == 0 {
		return v
	}
	x := waiting[0]
	who := kit.CmpOr(ag.Name, "the agent")
	kind := "HTTP · " + x.Host
	if x.Host == "" {
		kind = "stdio"
	}
	v.Text = "This repo adds " + x.Name + " (" + kind + "): not used yet. " + who + " started without it."
	if by, _ := u.mcpWrittenBy(ag.WorktreeID); by != "" {
		v.Text = by + " wrote " + x.Name + " into .mcp.json (" + kind + "): not used until you say so."
		v.Accent, v.IconInk = uiview.SbAmber(), uiview.SbAmber()
	}
	for _, r := range u.State().MCP.Requests {
		if r.Caller == pane.ID && r.Name == x.Name && r.Why != "" {
			v.Note = who + " asks: “" + r.Why + "”"
		}
	}
	if len(waiting) > 1 {
		names := make([]string, 0, len(waiting))
		for _, x := range waiting {
			names = append(names, x.Name)
		}
		v.Text = "This repo adds " + uiview.Itoa(len(waiting)) + " MCP servers: " + strings.Join(names, ", ")
		if v.Note == "" {
			v.Note = who + " started without them"
		}
	}
	sp, _, _, _ := u.State().Pane(pane.ID)
	aside := make([]core.MCPDefinition, len(waiting))
	for i, w := range waiting {
		aside[i] = core.MCPDefinition{Name: w.Name, Hash: w.Hash}
	}
	v.Actions = []uiview.StripAction{
		{Id: "btn:mcp-new-not-now:" + x.Name, Label: "Not Now", Tip: "Nothing in " + sp.Name + " asks again about these definitions until an agent asks for one; agents don't get them meanwhile. They wait in " + sp.Name + " › MCP and permissions in Settings.", Do: func() {
			u.Sink().Push(core.PutMCPServersAside{SpaceID: sp.ID, Servers: aside, At: time.Now()})
		}},
		{Id: "btn:mcp-new-review:" + x.Name, Label: "Review…", Primary: true, Do: func() { u.ReviewServer(pane.ID, "") }},
	}
	return v
}

func mcpNotNowKey(pane core.ID, x core.MCPServerUse) string {
	return string(pane) + "\x00" + x.Name + "\x00" + x.Hash
}

func (u *SettingsView) mcpReady(pane core.Pane) []core.MCPServerUse {
	if pane.Kind != core.PaneAgent {
		return nil
	}
	sp, wt, _, ok := u.State().Pane(pane.ID)
	if !ok {
		return nil
	}
	var out []core.MCPServerUse
	for _, x := range pane.MCP {
		if mcp.Route(x.Route) != mcp.Off || mcp.Refused(x.Why) {
			continue
		}
		if decided, use := u.State().MCPConsented(sp.ID, wt.ID, x.Name, x.Hash); !decided || !use {
			continue
		}
		if u.Mcpv.notNowRestart[mcpNotNowKey(pane.ID, x)] {
			continue
		}
		out = append(out, x)
	}
	return out
}

func (u *SettingsView) McpReady(pane core.Pane) []core.MCPServerUse { return u.mcpReady(pane) }

func (u *SettingsView) McpRestartNotNow(pane core.Pane) {
	if u.Mcpv.notNowRestart == nil {
		u.Mcpv.notNowRestart = map[string]bool{}
	}
	for _, x := range u.mcpReady(pane) {
		u.Mcpv.notNowRestart[mcpNotNowKey(pane.ID, x)] = true
	}
}
