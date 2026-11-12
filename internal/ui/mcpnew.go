package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) mcpWaiting(pane core.Pane) []core.MCPServerUse {
	sp, wt, _, ok := u.state.Pane(pane.ID)
	if !ok || !u.beta(core.BetaMCP) {
		return nil
	}
	var out []core.MCPServerUse
	for _, x := range pane.MCP {
		if mcp.Route(x.Route) != mcp.Off {
			continue
		}
		if decided, _ := u.state.MCPConsented(sp.ID, wt.ID, x.Name, x.Hash); decided {
			continue
		}
		if u.state.MCPPutAside(sp.ID, x.Name, x.Hash) && !u.mcpAsked(pane.ID, x.Name) {
			continue
		}
		out = append(out, x)
	}
	return out
}

func (u *UI) mcpAsked(pane core.ID, name string) bool {
	return slices.ContainsFunc(u.state.MCP.Requests, func(r core.MCPRequest) bool { return r.Caller == pane && r.Name == name })
}

func (u *UI) mcpWrittenBy(wt core.ID) (string, time.Time) {
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if ag.WorktreeID == wt && slices.Contains(ag.Edited, ".mcp.json") {
			return ag.Name, ag.EditedAt
		}
	}
	return "", time.Time{}
}

func (u *UI) mcpNewBar(pane core.Pane, ag core.Agent) slotView {
	waiting := u.mcpWaiting(pane)
	id := "mcp-new-bar:" + string(pane.ID)
	v := slotView{strip: id, accent: theme.Batch, icon: u.icons.info, iconInk: theme.Batch, textID: id, ink: theme.Text}
	if len(waiting) == 0 {
		return v
	}
	x := waiting[0]
	who := cmpOr(ag.Name, "the agent")
	kind := "HTTP · " + x.Host
	if x.Host == "" {
		kind = "stdio"
	}
	v.text = "This repo adds " + x.Name + " (" + kind + "): not used yet. " + who + " started without it."
	if by, _ := u.mcpWrittenBy(ag.WorktreeID); by != "" {
		v.text = by + " wrote " + x.Name + " into .mcp.json (" + kind + "): not used until you say so."
		v.accent, v.iconInk = sbAmber(), sbAmber()
	}
	for _, r := range u.state.MCP.Requests {
		if r.Caller == pane.ID && r.Name == x.Name && r.Why != "" {
			v.note = who + " asks: “" + r.Why + "”"
		}
	}
	if len(waiting) > 1 {
		names := []string{waiting[0].Name, waiting[1].Name}
		if len(waiting) > 2 {
			names = append(names, "+"+itoa(len(waiting)-2))
		}
		v.text = "This repo adds " + itoa(len(waiting)) + " MCP servers: " + strings.Join(names, ", ")
		if v.note == "" {
			v.note = who + " started without them"
		}
	}
	sp, _, _, _ := u.state.Pane(pane.ID)
	aside := make([]core.MCPServerRef, len(waiting))
	for i, w := range waiting {
		aside[i] = core.MCPServerRef{Name: w.Name, Hash: w.Hash}
	}
	v.actions = []stripAction{
		{id: "btn:mcp-new-not-now:" + x.Name, label: "Not Now", tip: "No bar of " + sp.Name + " asks again about these definitions, until an agent asks for one. They wait in " + sp.Name + " › Tools and permissions in Settings.", do: func() {
			u.sink.Push(core.PutMCPServersAside{SpaceID: sp.ID, Servers: aside, At: time.Now()})
		}},
		{id: "btn:mcp-new-review:" + x.Name, label: "Review…", primary: true, do: func() { u.reviewServer(pane.ID, "") }},
	}
	return v
}

func mcpNotNowKey(pane core.ID, x core.MCPServerUse) string {
	return string(pane) + "\x00" + x.Name + "\x00" + x.Hash
}

func (u *UI) mcpReady(pane core.Pane) []core.MCPServerUse {
	if pane.Kind != core.PaneAgent || !u.beta(core.BetaMCP) {
		return nil
	}
	sp, wt, _, ok := u.state.Pane(pane.ID)
	if !ok {
		return nil
	}
	var out []core.MCPServerUse
	for _, x := range pane.MCP {
		if mcp.Route(x.Route) != mcp.Off {
			continue
		}
		if decided, use := u.state.MCPConsented(sp.ID, wt.ID, x.Name, x.Hash); !decided || !use {
			continue
		}
		if u.mcpv.notNowRestart[mcpNotNowKey(pane.ID, x)] {
			continue
		}
		out = append(out, x)
	}
	return out
}

func (u *UI) mcpRestartBar(gtx layout.Context, pane core.Pane) layout.Dimensions {
	ready := u.mcpReady(pane)
	if len(ready) == 0 {
		return layout.Dimensions{}
	}
	st := u.mcpRestartOf(pane.ID)
	if st.notNow.Clicked(gtx) {
		if u.mcpv.notNowRestart == nil {
			u.mcpv.notNowRestart = map[string]bool{}
		}
		for _, x := range ready {
			u.mcpv.notNowRestart[mcpNotNowKey(pane.ID, x)] = true
		}
		u.wakeAt(gtx.Now)
	}
	if st.restart.Clicked(gtx) {
		u.restart([]core.ID{pane.ID}, core.PendingRestart{})
	}
	var names []string
	for _, x := range ready {
		names = append(names, x.Name)
	}
	what := strings.Join(names, " and ") + " is ready"
	if len(names) > 1 {
		what = strings.Join(names, " and ") + " are ready"
	}
	agentName := cmpOr(u.paneAgentName(pane), "the agent")
	id := string(pane.ID)
	return u.area("mcp-restart:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRect(gtx, gtx.Constraints.Min, theme.Surface)
				fillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Min.X, 1), theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.restart, theme.IconInline, theme.Accent)
						}),
						hspace(6),
						layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, what).Layout),
						hspace(6),
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "· Restart "+agentName+" with it (keeps the conversation)").Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &st.notNow, "btn:mcp-restart-not-now:"+id, "Not Now", false)
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &st.restart, "btn:mcp-restart:"+id, "Restart", true)
						}),
					)
				})
			},
		)
	})(gtx)
}

type mcpRestart struct{ notNow, restart widget.Clickable }

func (u *UI) mcpRestartOf(pane core.ID) *mcpRestart {
	if u.mcpv.restarts == nil {
		u.mcpv.restarts = map[core.ID]*mcpRestart{}
	}
	r, ok := u.mcpv.restarts[pane]
	if !ok {
		r = &mcpRestart{}
		u.mcpv.restarts[pane] = r
	}
	return r
}
