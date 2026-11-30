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
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func timesWords(n int) string {
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(" · %d times", n)
}

func (u *UI) BlockShut(pane core.ID, k core.BlockKind) (*widget.Clickable, string) {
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

func (u *UI) withShut(gtx layout.Context, v uiview.SlotView, pane core.ID, k core.BlockKind) uiview.SlotView {
	c, id := u.BlockShut(pane, k)
	if c.Clicked(gtx) && !u.AskDeafFor(pane, gtx.Now) {
		u.sink.Push(core.DismissBlock{PaneID: pane, Kind: k})
	}
	v.Shut, v.ShutID = c, id
	return v
}

func (u *UI) AddressBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView {
	b, _ := pane.BlockOf(core.BlockAddress)
	sp := r.Sp
	_, port, _ := strings.Cut(b.Detail, ":")
	inside := "host.docker.internal:" + port
	v := uiview.SlotView{Strip: "block-address:" + string(pane.ID), Accent: uiview.SbAmber(), Icon: u.icons.Info, IconInk: uiview.SbAmber(),
		TextID: "block-address:" + string(pane.ID), Text: "Blocked: " + b.Detail + timesWords(b.Count), Ink: theme.Text, Bold: true}
	why := sandbox.PresetOf(r.Sb.Type).Name() + " lets through only the ports you list"
	if b.Local {
		why = "in " + sandbox.PresetOf(r.Sb.Type).Name() + ", localhost is this container, not your Mac"
	}
	n, _ := strconv.Atoi(port)
	switch {
	case b.Local && sp.Sandbox.Network == core.NetNoLocal && !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == inside }):
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-allow-port", Label: "Allow Port " + port + " for " + sp.Name, Primary: true,
			Tip: "Agents of " + sp.Name + " reach port " + port + " on your Mac as " + inside + ", nothing else there; from each tab's next start, until you take it back in " + sp.Name + " Settings › Sandbox.",
			Do:  func() { u.sink.Push(core.LoosenSpaceNetwork{SpaceID: sp.ID, Allow: inside}) }})
	case b.Local && sp.Sandbox.Network == core.NetNoLocal:
		why += " · allowed for " + sp.Name + ": code must say " + inside
	case !b.Local && n > 0 && !slices.ContainsFunc(sp.Sandbox.Ports, func(p core.SandboxPort) bool { return p.Port == n }):
		next := sp.Sandbox
		next.Ports = append(slices.Clone(next.Ports), core.SandboxPort{Port: n})
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-allow-port", Label: "Allow Port " + port + " for " + sp.Name, Primary: true,
			Tip: "Agents of " + sp.Name + " reach localhost:" + port + " on your Mac, nothing else there; from each tab's next start, until you take it back in " + sp.Name + " Settings › Sandbox.",
			Do: func() {
				u.changeSandboxWithUndo(sp, next, sp.Name+" lets localhost:"+port+" through now, for only you")
			}})
	case b.Local:
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-open-network", Label: "Network Settings…",
			Tip: "On the Host network, localhost is your Mac's: " + sp.Name + " Settings › Sandbox › Network.",
			Do:  func() { u.openSpaceSettingsAt(sp, uiview.SpaceTabSandbox, "sandbox.network") }})
	}
	v.Note = uiview.JoinNonEmpty(" · ", why, settingsview.ToldWords(pane, b, ag, hasAgent))
	v.Rows = []asksheet.Row{{ID: "blocked", Kind: "Blocked", Value: b.Detail + timesWords(b.Count), Mono: true}}
	for _, a := range v.Actions {
		if a.Id == "btn:block-allow-port" {
			v.Title, v.Caution = "Let agents in "+sp.Name+" reach port "+port+" on your Mac?", true
			v.Rows = append(v.Rows, asksheet.Row{ID: "reaches", Kind: "Reaches", Value: a.Tip})
		}
	}
	if len(v.Actions) == 0 && hasAgent {
		if act, ok := u.RestartLacksAction(pane, ag); ok {
			v.Actions = append(v.Actions, act)
		}
	}
	return u.withShut(gtx, v, pane.ID, core.BlockAddress)
}

func (u *UI) MemoryBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView {
	b, _ := pane.BlockOf(core.BlockMemory)
	sp := r.Sp
	v := uiview.SlotView{Strip: "block-memory:" + string(pane.ID), Accent: settingsview.SbRed(), Icon: u.icons.Info, IconInk: settingsview.SbRed(),
		TextID: "block-memory:" + string(pane.ID), Text: "Killed: out of memory at " + b.Detail + timesWords(b.Count), Ink: theme.Text, Bold: true}
	v.Note = uiview.JoinNonEmpty(" · ", "the container may use "+b.Detail, settingsview.ToldWords(pane, b, ag, hasAgent))
	if act, ok := u.RestartLacksAction(pane, ag); ok && hasAgent && restart.Holds(u.PaneLacks(pane), "sandbox.limits.memory-mb") {
		v.Actions = append(v.Actions, act)
	} else if next, more, ok := moreMemory(sp.Sandbox); ok {
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-more-memory", Label: "Give " + more + " for " + sp.Name, Primary: true,
			Tip: "Each agent of " + sp.Name + " may use " + more + ", from its next start; in space.local.yml, only you.",
			Do: func() {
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

func (u *UI) CommandBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView {
	b, _ := pane.BlockOf(core.BlockCommand)
	sp := r.Sp
	v := uiview.SlotView{Strip: "block-command:" + string(pane.ID), Accent: uiview.SbAmber(), Icon: u.icons.Info, IconInk: uiview.SbAmber(),
		TextID: "block-command:" + string(pane.ID), Text: "Not found: " + b.Detail + timesWords(b.Count), Ink: theme.Text, Bold: true}
	where := "bento's image has no " + b.Detail
	if r.Sb.Image.Dockerfile != "" {
		where = r.Sb.Image.Dockerfile + " has no " + b.Detail
	}
	v.Note = uiview.JoinNonEmpty(" · ", where, settingsview.ToldWords(pane, b, ag, hasAgent))
	v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-open-image", Label: "Image Settings…",
		Tip: "Add " + b.Detail + " with your own image, FROM bento's: " + sp.Name + " Settings › Sandbox › Image.",
		Do:  func() { u.openSpaceSettingsAt(sp, uiview.SpaceTabSandbox, "sandbox.image.dockerfile") }})
	return u.withShut(gtx, v, pane.ID, core.BlockCommand)
}

func (u *UI) changeSandboxWithUndo(sp core.Space, next core.Sandbox, title string) {
	u.sink.Push(core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: next})
	u.sink.Push(core.AddNotice{Notice: core.Notice{Kind: core.NetworkNoticeKind, SpaceID: sp.ID, Info: true, Title: title,
		Body: "New agents get it; a running tab gets it when it restarts.", Until: u.now.Add(core.NetworkUndoFor),
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: sp.Sandbox}}}}})
}

func (u *UI) openSpaceSettingsAt(sp core.Space, tab uiview.SpaceTab, key string) {
	u.OpenSpaceSettingsOn(sp, tab)
	u.ShowPaneOf(sp, key)
	u.Settings.Win.Jump = uiview.SpaceJump{Pending: true, Space: sp.ID, Tab: tab, Key: key}
}
