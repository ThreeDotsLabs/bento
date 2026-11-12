package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func blockUrgency(pane core.Pane, k core.BlockKind) int8 {
	if _, ok := pane.BlockOf(k); !ok {
		return 0
	}
	return slotBlocks
}

func timesWords(n int) string {
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(" · %d times", n)
}

func toldWords(pane core.Pane, b core.PaneBlock, ag core.Agent, hasAgent bool) string {
	if !b.Told || !hasAgent {
		return ""
	}
	who := ag.Name
	if who == "" {
		who = "the agent"
	}
	return who + " was told"
}

func (u *UI) blockShut(pane core.ID, k core.BlockKind) (*widget.Clickable, string) {
	id := "block-dismiss:" + string(k) + ":" + string(pane)
	if u.blockShuts == nil {
		u.blockShuts = map[string]*widget.Clickable{}
	}
	c := u.blockShuts[id]
	if c == nil {
		c = &widget.Clickable{}
		u.blockShuts[id] = c
	}
	return c, id
}

func (u *UI) withShut(gtx layout.Context, v slotView, pane core.ID, k core.BlockKind) slotView {
	c, id := u.blockShut(pane, k)
	if c.Clicked(gtx) {
		u.sink.Push(core.DismissBlock{PaneID: pane, Kind: k})
	}
	v.shut, v.shutID = c, id
	return v
}

func (u *UI) addressBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *paneRun) slotView {
	b, _ := pane.BlockOf(core.BlockAddress)
	sp := r.sp
	_, port, _ := strings.Cut(b.Detail, ":")
	inside := "host.docker.internal:" + port
	v := slotView{strip: "block-address:" + string(pane.ID), accent: sbAmber(), icon: u.icons.info, iconInk: sbAmber(),
		textID: "block-address:" + string(pane.ID), text: "Blocked: " + b.Detail + timesWords(b.Count), ink: theme.Text, bold: true}
	why := sandbox.PresetOf(r.sb.Type).Name + " lets through only the ports you list"
	if b.Local {
		why = "in " + sandbox.PresetOf(r.sb.Type).Name + ", localhost is this container, not your Mac"
	}
	n, _ := strconv.Atoi(port)
	switch {
	case b.Local && sp.Sandbox.Network == core.NetNoLocal && !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == inside }):
		v.actions = append(v.actions, stripAction{id: "btn:block-allow-port", label: "Allow Port " + port + " for " + sp.Name, primary: true,
			tip: "Agents of " + sp.Name + " reach port " + port + " on your Mac as " + inside + ", nothing else there; from each tab's next start, until you take it back in " + sp.Name + " Settings › Sandbox.",
			do:  func() { u.sink.Push(core.LoosenSpaceNetwork{SpaceID: sp.ID, Allow: inside}) }})
	case b.Local && sp.Sandbox.Network == core.NetNoLocal:
		why += " · allowed for " + sp.Name + ": code must say " + inside
	case !b.Local && n > 0 && !slices.ContainsFunc(sp.Sandbox.Ports, func(p core.SandboxPort) bool { return p.Port == n }):
		next := sp.Sandbox
		next.Ports = append(slices.Clone(next.Ports), core.SandboxPort{Port: n})
		v.actions = append(v.actions, stripAction{id: "btn:block-allow-port", label: "Allow Port " + port + " for " + sp.Name, primary: true,
			tip: "Agents of " + sp.Name + " reach localhost:" + port + " on your Mac, nothing else there; from each tab's next start, until you take it back in " + sp.Name + " Settings › Sandbox.",
			do: func() {
				u.changeSandboxWithUndo(sp, next, sp.Name+" lets localhost:"+port+" through now, for only you")
			}})
	case b.Local:
		v.actions = append(v.actions, stripAction{id: "btn:block-open-network", label: "Network Settings…",
			tip: "On the Host network, localhost is your Mac's: " + sp.Name + " Settings › Sandbox › Network.",
			do:  func() { u.openSpaceSettingsAt(sp, spaceTabSandbox, "sandbox.network") }})
	}
	v.note = joinNonEmpty(" · ", why, toldWords(pane, b, ag, hasAgent))
	if len(v.actions) == 0 && hasAgent {
		if act, ok := u.restartLacksAction(pane, ag); ok {
			v.actions = append(v.actions, act)
		}
	}
	return u.withShut(gtx, v, pane.ID, core.BlockAddress)
}

func (u *UI) memoryBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *paneRun) slotView {
	b, _ := pane.BlockOf(core.BlockMemory)
	sp := r.sp
	v := slotView{strip: "block-memory:" + string(pane.ID), accent: sbRed(), icon: u.icons.info, iconInk: sbRed(),
		textID: "block-memory:" + string(pane.ID), text: "Killed: out of memory at " + b.Detail + timesWords(b.Count), ink: theme.Text, bold: true}
	v.note = joinNonEmpty(" · ", "the container may use "+b.Detail, toldWords(pane, b, ag, hasAgent))
	if act, ok := u.restartLacksAction(pane, ag); ok && hasAgent && restart.Holds(u.paneLacks(pane), "sandbox.limits.memory-mb") {
		v.actions = append(v.actions, act)
	} else if next, more, ok := moreMemory(sp.Sandbox); ok {
		v.actions = append(v.actions, stripAction{id: "btn:block-more-memory", label: "Give " + more + " for " + sp.Name, primary: true,
			tip: "Each agent of " + sp.Name + " may use " + more + ", from its next start; in space.local.yml, only you.",
			do: func() {
				u.changeSandboxWithUndo(sp, next, sp.Name+"'s agents may use "+more+" now, for only you")
			}})
	}
	return u.withShut(gtx, v, pane.ID, core.BlockMemory)
}

func moreMemory(sb core.Sandbox) (core.Sandbox, string, bool) {
	if !sb.Type.Containers() {
		return sb, "", false
	}
	l := &sb.Limits
	switch {
	case l.MemoryPct >= 100:
		return sb, "", false
	case l.MemoryPct > 0:
		l.MemoryPct = min(l.MemoryPct*2, 100)
		return sb, fmt.Sprintf("%d%% of the engine's", l.MemoryPct), true
	case l.MemoryMB > 0:
		l.MemoryMB *= 2
	default:
		l.MemoryMB = 16384
	}
	return sb, sandbox.GBWords(l.MemoryMB), true
}

func (u *UI) commandBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *paneRun) slotView {
	b, _ := pane.BlockOf(core.BlockCommand)
	sp := r.sp
	v := slotView{strip: "block-command:" + string(pane.ID), accent: sbAmber(), icon: u.icons.info, iconInk: sbAmber(),
		textID: "block-command:" + string(pane.ID), text: "Not found: " + b.Detail + timesWords(b.Count), ink: theme.Text, bold: true}
	where := "bento's image has no " + b.Detail
	if r.sb.Image.Dockerfile != "" {
		where = r.sb.Image.Dockerfile + " has no " + b.Detail
	}
	v.note = joinNonEmpty(" · ", where, toldWords(pane, b, ag, hasAgent))
	v.actions = append(v.actions, stripAction{id: "btn:block-open-image", label: "Image Settings…",
		tip: "Add " + b.Detail + " with your own image, FROM bento's: " + sp.Name + " Settings › Sandbox › Image.",
		do:  func() { u.openSpaceSettingsAt(sp, spaceTabSandbox, "sandbox.image.dockerfile") }})
	return u.withShut(gtx, v, pane.ID, core.BlockCommand)
}

func (u *UI) changeSandboxWithUndo(sp core.Space, next core.Sandbox, title string) {
	u.sink.Push(core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: next})
	u.sink.Push(core.AddNotice{Notice: core.Notice{Kind: core.NetworkNoticeKind, SpaceID: sp.ID, Info: true, Title: title,
		Body: "New agents get it; a running tab gets it when it restarts.", Until: u.now.Add(core.NetworkUndoFor),
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: sp.Sandbox}}}}})
}

func (u *UI) openSpaceSettingsAt(sp core.Space, tab spaceTab, key string) {
	u.openSpaceSettingsOn(sp, tab)
	u.showPaneOf(sp, key)
	u.settings.win.jump = spaceJump{pending: true, space: sp.ID, tab: tab, key: key}
}
