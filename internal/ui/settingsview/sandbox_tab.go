package settingsview

import (
	"fmt"
	"image"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) SandboxTabOf(pane core.ID) *uiview.SandboxTab {
	if u.SbTabs == nil {
		u.SbTabs = map[core.ID]*uiview.SandboxTab{}
	}
	t, ok := u.SbTabs[pane]
	if !ok {
		t = &uiview.SandboxTab{}
		t.LogList.Axis = layout.Vertical
		u.SbTabs[pane] = t
	}
	return t
}

func (u *SettingsView) paneSandbox(sp core.Space, p core.Pane) core.Sandbox {
	return sandbox.ForPane(sp, p, u.State().Sandboxing.UsualNetwork)
}

func (u *SettingsView) PaneRuns(pane core.Pane) (r uiview.PaneRun) {
	ps := pane.Sandbox
	sp, wt, p, ok := u.State().Pane(pane.ID)
	if !ok {
		return r
	}
	r.Sp, r.Wt, r.Sb = sp, wt, u.paneSandbox(sp, p)
	if !r.Sb.On() && !ps.Unsandboxed {
		words, _ := u.repoBarWords(pane, sp)
		r.Shown = ps.SkipsPermissions || words != ""
		return r
	}
	if !ps.Unsandboxed && ps.Phase != core.PhaseRunning {
		return r
	}
	r.Picked, r.Shown = sandbox.PickedByPane(sp, p), true
	return r
}

func (u *SettingsView) SandboxBar(gtx layout.Context, pane core.Pane, r *uiview.PaneRun) uiview.SlotView {
	sp, sb := r.Sp, r.Sb
	st := u.SandboxTabOf(pane.ID)
	if st.Chip.Clicked(gtx) {
		u.OpenAgentInfo(pane.ID)
	}
	name, amber, facts := uiview.SandboxName(pane, r)
	if acc, ok := u.tabAccount(pane.ID); ok {
		name += " · " + acc.Name
	}
	v := uiview.SlotView{
		Strip: "sandbox:" + string(pane.ID), Accent: theme.BorderLight,
		Icon: u.SbIcons().Types[sb.Type], IconInk: theme.TextDim,
		TextID: "sandbox-chip:" + string(pane.ID), Text: name, Ink: theme.Text, Note: facts,
	}
	if amber {
		v.Accent, v.IconInk, v.Ink = uiview.SbAmber(), uiview.SbAmber(), uiview.SbAmber()
	}
	if len(pane.Sandbox.Amber) > 0 {
		v.NoteInk = uiview.SbAmber()
	}
	v.Press, v.Opened = &st.Chip, u.InfoShownFor(pane.ID)
	if state := u.PaneNotRunning(pane); state != "" {
		v.Note = uiview.JoinNonEmpty(" · ", state, v.Note)
	}
	if !sb.On() || pane.Sandbox.Unsandboxed {
		v.Icon, v.IconTip = u.SbIcons().Types[core.SandboxNone], uiview.NoSandboxTip
	}
	if !sb.On() && !pane.Sandbox.Unsandboxed && pane.Sandbox.SkipsPermissions {
		v.Actions = []uiview.StripAction{{Id: "btn:sandbox-settings", Label: "Space Settings…", Do: func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox) }}}
	}
	if words, show := u.repoBarWords(pane, sp); words != "" {
		v.Note = words
		if show {
			v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:sandbox-repo-show", Label: "Show…", Do: func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview) }})
		}
	}
	return v
}

func (u *SettingsView) repoBarWords(pane core.Pane, sp core.Space) (words string, show bool) {
	if pane.Kind != core.PaneAgent || u.PaneNotRunning(pane) != "" || sp.Path == "" {
		return "", false
	}
	rec := u.State().Sandboxing.Record(sp.Repo())
	allowed, with := "Bento's defaults", "Bento's defaults"
	if at := lastAllowed(rec); !at.IsZero() {
		allowed, with = "What you allowed "+onDay(u.Now(), at), "what you allowed "+onDay(u.Now(), at)
	}
	if len(sp.Team.Asking()) > 0 && !u.State().NeverAnswered(sp.ID) {
		return "running with " + with + " · space.yml waits for you", true
	}
	for _, c := range sp.Team.Waiting {
		if c.Kept {
			return allowed + " · " + sp.Name + "'s space.yml not allowed", true
		}
	}
	return "", false
}

func (u *SettingsView) NetworkBar(pane core.Pane, r *uiview.PaneRun) uiview.SlotView {
	sp, ps := r.Sp, pane.Sandbox
	who := ""
	if ag, ok := u.State().AgentForPane(pane.ID); ok {
		who = ag.Name
		if _, wt, _, ok := u.State().Pane(pane.ID); ok {
			who += " in " + sp.Name + " / " + wt.DisplayName()
			if h, ok := u.State().RemEnv(wt.RemEnv); ok {
				who += " on " + h.Name
			}
		}
	}
	title, line, allow, open := uiview.BlockedWords(who, sp, ps)
	v := uiview.SlotView{Strip: "network:" + string(pane.ID), Accent: uiview.SbAmber(), TextID: "sandbox-blocked:" + string(ps.Type), Text: title, Note: line, Ink: theme.Text}
	if b, ok := pane.BlockOf(core.BlockAddress); ok && b.Told {
		if ag, ok := u.State().AgentForPane(pane.ID); ok {
			v.Note = uiview.JoinNonEmpty(" · ", line, ToldWords(pane, b, ag, true))
		}
	}
	if allow != "" {
		tip := "Every agent of " + sp.Name + ", now and later, reaches " + allow + " from its sandbox, from each tab's next start, until you remove it in " + sp.Name + " Settings › Sandbox. Nothing else on your network or Mac."
		if pl, ok := u.State().PlaceOfPane(pane.ID); ok && pl.ReachedThroughItsServer() {
			tip = "Every agent of " + sp.Name + ", now and later, on this Mac and in its remote environments, reaches the address " + allow + " from its sandbox, from each tab's next start, until you remove it in " + sp.Name + " Settings › Sandbox. Never a name: the same name may stand for another address there."
		}
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:blocked-allow", Label: "Allow " + allow + " for This Space",
			Tip: tip,
			Do:  func() { u.Sink().Push(core.LoosenSpaceNetwork{SpaceID: sp.ID, Allow: allow}) }})
	}
	if open {
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:blocked-open", Label: "Switch This Space to Open",
			Tip: "Agents of " + sp.Name + " reach any host: services on your Mac and on your network; from each tab's next start, until you switch it back in " + sp.Name + " Settings › Sandbox › Network.",
			Do:  func() { u.Sink().Push(core.LoosenSpaceNetwork{SpaceID: sp.ID}) }})
	}
	if len(v.Actions) == 0 {
		if ag, ok := u.State().AgentForPane(pane.ID); ok {
			if act, ok := u.RestartLacksAction(pane, ag); ok {
				v.Actions = append(v.Actions, act)
			}
		}
	}
	return v
}

func (u *SettingsView) WithNetworkShut(gtx layout.Context, v uiview.SlotView, pane core.Pane) uiview.SlotView {
	c, id := u.BlockShut(pane.ID, "network")
	if c.Clicked(gtx) && !u.AskPressDeafFor(pane.ID, gtx.Now) {
		u.NoteNetworkShut(pane.ID, uiview.BlockedTotal(pane))
	}
	v.Shut, v.ShutID = c, id
	return v
}

func (u *SettingsView) SandboxState(gtx layout.Context, pane core.Pane) layout.Dimensions {
	return u.sandboxState(gtx, pane, false)
}

func (u *SettingsView) StartToast(gtx layout.Context, pane core.Pane) layout.Dimensions {
	return u.sandboxState(gtx, pane, true)
}

func (u *SettingsView) sandboxState(gtx layout.Context, pane core.Pane, panel bool) layout.Dimensions {
	ps := pane.Sandbox
	st := u.SandboxTabOf(pane.ID)
	sp, wt, _, _ := u.State().Pane(pane.ID)
	agentPane := pane.Kind == core.PaneAgent
	stoppedNow := ps.Phase == core.PhaseBlocked
	if st.Anyway.Clicked(gtx) && agentPane {
		if stoppedNow {
			u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.StartedWithoutSandbox++ })
		}
		u.Sink().Push(core.StartUnsandboxedOnce{PaneID: pane.ID})
	}
	if st.AnywayKeep.Clicked(gtx) && agentPane {
		u.AskRestartUnsandboxed(pane.ID)
	}
	if st.Retry.Clicked(gtx) {
		if stoppedNow {
			u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.TriedAgain++ })
		}
		u.Sink().Push(core.RestartPane{PaneID: pane.ID})
	}
	if st.Engine.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().OpenEngine(ps.EngineDown)
	}
	if st.Disk.Cont.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().ContinueVMFull(pane.ID)
	}
	if st.VMRestart.Clicked(gtx) && ps.VMRestart != nil {
		u.Sink().Push(core.RestartVMFor{PaneID: pane.ID})
	}
	if st.VMAsIs.Clicked(gtx) && ps.VMRestart != nil && ps.VMRestart.AsIs {
		u.Sink().Push(core.StartVMAsIs{PaneID: pane.ID})
	}
	atImage := failedAtImage(ps)
	stop := ps.Stop
	if ps.Phase != core.PhaseBlocked {
		stop = nil
	}
	if stop != nil {
		for len(st.Fixes) < len(stop.Fixes) {
			st.Fixes = append(st.Fixes, widget.Clickable{})
		}
		for i, f := range stop.Fixes {
			if !st.Fixes[i].Clicked(gtx) {
				continue
			}
			if f.Kind == core.FixOpen {
				u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.SettingsOpened++ })
				u.OpenSpaceSettingsOn(sp, uiview.SpaceTabImage)
			} else {
				u.Sink().Push(core.FixStop{PaneID: pane.ID, Fix: i})
			}
		}
		if st.Ask.Clicked(gtx) && u.ConciergeSrc != nil {
			u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.ConciergeAsked++ })
			u.AskConcierge(StopAsk(sp.Name, *stop))
		}
		if st.ShowErr.Clicked(gtx) {
			st.ErrOpen = !st.ErrOpen
		}
	}
	if st.Settings.Clicked(gtx) {
		if stoppedNow {
			u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.SettingsOpened++ })
		}
		switch {
		case pane.StartErrorWaits:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
		case atImage:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabImage)
		case ps.Phase == core.PhaseNeedsGrant:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabScripts)
		default:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
		}
	}
	if st.Info.Clicked(gtx) {
		u.OpenAgentInfo(pane.ID)
	}
	if st.ShowLog.Clicked(gtx) {
		st.LogOpen = !st.LogOpen
	}
	sheetLeft, _ := uiview.JustCameForPress(st.GrantLeft, gtx.Now)
	if st.Cancel.Clicked(gtx) && !sheetLeft {
		u.Sink().Push(core.CancelSandboxStart{PaneID: pane.ID})
	}
	if st.StartCancel.Clicked(gtx) && !sheetLeft {
		u.CancelStartSheet(pane.ID)
	}
	if st.MovedUndo.Clicked(gtx) && pane.StartMoved != nil {
		m := pane.StartMoved
		u.Sink().Push(core.MoveStart{PaneID: pane.ID, RemEnv: m.From, Sandbox: m.FromSandbox, Undo: true})
	}
	if st.RemEnvCancel.Clicked(gtx) && pane.Starting.Active() && !sheetLeft {
		u.Sink().Push(core.CancelRemEnvStart{PaneID: pane.ID})
	}
	if st.RemEnvUpdate.Clicked(gtx) && stoppedNow && ps.ServerOlder != "" {
		u.AskUpdateRemEnv(wt.RemEnv)
	}
	if st.RemEnvTryNow.Clicked(gtx) && pane.Starting.Waits != "" {
		u.Sink().Push(core.TryRemEnvStartNow{PaneID: pane.ID})
	}
	if st.HeldRetry.Clicked(gtx) && heldRetry(pane, gtx.Now) {
		u.Sink().Push(core.RestartPane{PaneID: pane.ID, Retry: true})
	}
	if st.StartNow.Clicked(gtx) && pane.Starting.Waiting() {
		u.Sink().Push(core.StartNow{PaneID: pane.ID})
	}
	if ps.Phase != core.PhaseNeedsGrant {
		if !st.GrantSince.IsZero() {
			st.GrantLeft = gtx.Now
		}
		st.GrantSince = time.Time{}
	} else if st.GrantSince.IsZero() {
		st.GrantSince = gtx.Now
	}
	refused := u.State().PaneScriptsRefused(pane.ID)
	var buttons, apart, after []layout.FlexChild
	add := func(c *widget.Clickable, id, label string, primary bool) {
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, c, id, label, primary)
			})
		}))
	}
	if ps.Log == "" {
		ps.Log = pane.Starting.Log
	}
	logButton := func() {
		if ps.Log != "" {
			add(&st.ShowLog, "btn:sandbox-log", map[bool]string{false: "Show the Whole Log", true: "Hide the Log"}[st.LogOpen], false)
		}
	}
	var children []layout.FlexChild
	switch {
	case ps.Phase == core.PhaseNeedsGrant:
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
			return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.sandboxAskChild(pane, sp, refused, st.GrantSince))
			})
		})
	case ps.Phase == core.PhaseBlocked:
		children = u.startHeader(pane, sp, wt, ps)
		if ps.VMDiskFull {
			children = append(children, u.vmDiskFix(gtx, &st.Disk, sp, pane)...)
		}
		var full fullDiskView
		if ps.DiskFull {
			full = u.fullDiskPanel(gtx, &st.Disk, pane)
			children = append(children, full.children...)
			u.fullDiskButtons(full, &st.Disk, add, &st.Retry)
			after = append(after, kit.Vspace(10), full.note)
		}
		if ps.EngineDown != "" && detect.App(ps.EngineDown) != "" {
			add(&st.Engine, "btn:sandbox-open-engine", "Start "+ps.EngineDown, true)
		}
		fixFirst, openFirst := stopPrimary(stop)
		if r := ps.VMRestart; r != nil {
			add(&st.VMRestart, "btn:vm-restart-for", vmRestartLabel(vmOthers(sp, pane.ID)), true)
			if r.AsIs {
				add(&st.VMAsIs, "btn:vm-start-as-is", vmAsIsLabel(*r), false)
			}
		} else if !ps.DiskFull {
			add(&st.Retry, "btn:sandbox-retry", "Try Again", ps.EngineDown == "" && !ps.VMDiskFull && !fixFirst && !openFirst)
		}
		if ps.ServerOlder != "" {
			name := string(wt.RemEnv)
			if h, ok := u.State().RemEnv(wt.RemEnv); ok {
				name = h.Name
			}
			add(&st.RemEnvUpdate, "btn:remenv-start-update:"+string(pane.ID), core.UpdateRemEnvLabel(name), false)
		}
		if agentPane {
			buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := u.MoveOutButton(gtx, pane.ID)
				if d.Size.X > 0 {
					d.Size.X += gtx.Dp(8)
				}
				return d
			}))
		}
		if agentPane && u.StartOutShown(pane.ID) {
			if st.EditRetry.Clicked(gtx) {
				u.CancelStartSheet(pane.ID)
			}
			add(&st.EditRetry, "btn:start-edit-retry:"+string(pane.ID), core.EditAndRetryLabel, false)
		}
		if ps.VMDiskEarly {
			add(&st.Disk.Cont, "btn:vm-continue-full", "Continue Anyway", false)
		}
		logButton()
		if pane.StartErrorWaits {
			add(&st.Settings, "btn:sandbox-show-waits", "Show…", false)
		} else if atImage {
			add(&st.Settings, "btn:sandbox-open-image", "Open Image and Tools", openFirst)
		} else {
			add(&st.Settings, "btn:sandbox-settings", "Space Settings…", false)
		}
		if agentPane {
			add(&st.Info, "btn:start-get-info:"+string(pane.ID), strings.TrimSpace("Get Info  "+u.Hint(keymap.AgentInfo)), false)
		}
		if agentPane && u.State().WorktreePlace(wt).SandboxFixedWhy() == "" {
			others := buttons
			buttons = nil
			add(&st.Anyway, "btn:sandbox-start-anyway", "Start Without a Sandbox, This Once", false)
			if _, ok := u.State().AgentForPane(pane.ID); ok {
				add(&st.AnywayKeep, "btn:sandbox-start-without", "Start Without a Sandbox…", false)
			}
			apart = append([]layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			})}, buttons...)
			buttons = others
		}
	default:
		children = u.startHeader(pane, sp, wt, ps)
		children = append(children, u.startMovedLine(gtx, pane, &st.MovedUndo)...)
		if heldRetry(pane, gtx.Now) {
			add(&st.HeldRetry, "btn:start-retry:"+string(pane.ID), "Try Again", true)
		}
		startOut := agentPane && u.StartOutShown(pane.ID)
		if startOut {
			add(&st.StartCancel, "btn:start-cancel:"+string(pane.ID), "Cancel", false)
			buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := u.MoveOutButton(gtx, pane.ID)
				if d.Size.X > 0 {
					d.Size.X += gtx.Dp(8)
				}
				return d
			}))
		}
		if pane.Starting.WaitsItsTurn() {
			add(&st.StartNow, "btn:start-now", "Start Now", true)
		}
		if host, _ := u.remEnvMove(pane, wt); host != "" && !startOut && pane.Starting.Active() && pane.Starting.Waits == "" && !pane.Starting.Attach {
			add(&st.RemEnvCancel, "btn:remenv-start-cancel:"+string(pane.ID), "Cancel", false)
		}
		if host := pane.Starting.Waits; host != "" {
			agentName := u.StartAgentName(pane)
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				words := "Nothing started there yet, and " + agentName + " here is as it was. It goes on by itself when " + host + " answers."
				if moved, _ := u.remEnvMove(pane, wt); moved == "" {
					words = "Nothing started there yet. It goes on by itself when " + host + " answers."
				}
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, words)
				l.MaxLines = 0
				return kit.LabelledBox("start-waits:"+string(pane.ID), l.Layout)(gtx)
			}))
			if !startOut {
				add(&st.RemEnvCancel, "btn:remenv-start-cancel:"+string(pane.ID), "Cancel", false)
			}
			add(&st.RemEnvTryNow, "btn:remenv-start-try-now:"+string(pane.ID), "Try Now", false)
		} else {
			logButton()
		}
		if (ps.Phase == core.PhasePreparing || ps.Phase == core.PhaseBuilding) && !startOut {
			add(&st.Cancel, "btn:sandbox-cancel", "Cancel", false)
		}
	}
	children = append(children, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}))
	if len(apart) > 0 {
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, apart...)
		}))
	}
	children = append(children, after...)
	if st.LogOpen && ps.Log != "" {
		children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(300)
			lines := strings.Split(ps.Log, "\n")
			return u.Lines(gtx, &st.LogList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, lines[i]).Layout(gtx)
			})
		}))
	}
	inset := layout.UniformInset(24)
	if panel {
		inset = layout.Inset{}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if panel {
		return body(gtx)
	}
	if pane.Creation != nil {
		return listAnchor(gtx, body)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return body(gtx)
	})
}

func heldRetry(pane core.Pane, now time.Time) bool {
	if pane.Kind != core.PaneAgent || pane.Sandbox.Phase == core.PhaseBlocked || pane.Sandbox.Phase == core.PhaseNeedsGrant || pane.Starting.Waits != "" {
		return false
	}
	return core.StartWhenOf(StartSteps(pane), startBegan(pane), now).Held
}

func (u *SettingsView) startHeader(pane core.Pane, sp core.Space, wt core.Worktree, ps core.PaneSandbox) []layout.FlexChild {
	blocked := ps.Phase == core.PhaseBlocked
	agentName := u.StartAgentName(pane)
	host, moved := u.remEnvMove(pane, wt)
	title := "Starting " + agentName
	switch {
	case pane.Starting.Active() && pane.Starting.Wake:
		title = "Waking " + agentName
	case pane.Starting.Active() && pane.Starting.Attach:
		title = "Attaching to " + agentName
	case pane.Starting.Active() && pane.Starting.Resume && pane.Saved && !moved:
		title = "Resuming " + agentName
	}
	if uiview.PaneSandboxed(pane) {
		title += " in " + ps.Type.Name()
	}
	if host != "" {
		title += " on " + host
	}
	if to, ok := u.movingTo(pane); ok && !blocked {
		title = "Moving " + agentName + " to " + to
	}
	steps := StartSteps(pane)
	if moved {
		steps = oneAgentStep(steps)
	}
	began := startBegan(pane)
	if c := pane.Creation; c != nil {
		steps = append(slices.Clone(c.Steps), steps...)
		if c.Task != "" {
			steps = append(steps, core.StartStep{Name: c.Task})
		}
		if !c.Began.IsZero() {
			began = c.Began
		}
	}
	if pc, ok := u.movedBy(pane); ok && !blocked {
		steps = append(moveStepsDone(pc), steps...)
		if since := pc.ClockSince(); !since.IsZero() {
			began = since
		}
	}
	colour := theme.Text
	raw := ""
	if blocked {
		title, colour = ps.Problem, SbRed()
		if head, ok := failedHeadline(ps.Steps, agentName); ok {
			title, raw = head, ps.Problem
			said := failedSaid(ps.Steps)
			split := said != "" && strings.HasSuffix(ps.Problem, ". "+said)
			if split {
				raw = said
			}
			if failedAtServer(ps.Steps) {
				title, raw = ps.Problem, ""
				if split {
					title, raw = strings.TrimSuffix(ps.Problem, " "+said), said
				}
			}
		}
	}
	tab := u.SandboxTabOf(pane.ID)
	stop := ps.Stop
	if !blocked {
		stop = nil
	}
	say, who := "", ""
	if stop != nil {
		title, say = stop.Title, stop.Say
		if !tab.ErrOpen {
			raw = ""
		}
		if stop.Setting != nil {
			who = u.State().SetWords(sp.ID, *stop.Setting, u.Now())
		}
	}
	if blocked && ps.DiskFull {
		raw = ""
	}
	if raw != "" {
		steps = withoutSaidAtHead(steps, raw)
	}
	try := ""
	if !blocked && pane.Starting.Active() && pane.Starting.Try == 2 {
		try, say = "second try", pane.Starting.Retry
	}
	sub := sp.Name + " · " + wt.DisplayName()
	if moved && pane.Fork.From != "" {
		sub += " · a copy of " + pane.Fork.From
	}
	if blocked {
		sub = "bento never falls back to no sandbox by itself."
		if !ps.Began.IsZero() {
			if last := lastEnd(ps); !last.IsZero() && last.Sub(ps.Began) >= time.Second {
				sub = "after " + ClockText(last.Sub(ps.Began)) + " · " + sub
			}
		}
	}
	if !blocked && pane.Starting.Active() && pane.Starting.Wake && !u.WakeBoxOpen(pane.ID, false) {
		name := "the agent"
		if ag, ok := u.State().AgentForPane(pane.ID); ok {
			name = core.AgentKindOfName(ag.Name).Name()
		}
		sub += " · type now, " + name + " gets it once it's up"
	}
	headRight := func(gtx layout.Context, size unit.Sp) layout.Dimensions {
		if blocked || began.IsZero() {
			return layout.Dimensions{}
		}
		face := theme.FontMono
		if size != theme.TextSize {
			face = theme.FontUI
		}
		if when := core.StartWhenOf(steps, began, gtx.Now); when.Right != "" {
			colour := theme.Text
			if when.Held {
				colour = uiview.SbAmber()
				if rest, ok := strings.CutPrefix(when.Right, core.LongerThanUsual); ok {
					if busy := u.RemEnvBusySince(wt.RemEnv); busy != "" {
						when.Right = busy + rest
					}
				}
			}
			return kit.LabelledBox("start-when:"+string(pane.ID), u.Label(face, size, colour, when.Right).Layout)(gtx)
		}
		return kit.LabelledBox("start-clock:"+string(pane.ID), u.Label(face, size, theme.Text, ClockText(gtx.Now.Sub(began))).Layout)(gtx)
	}
	narrow := false
	out := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			narrow = gtx.Constraints.Max.X < gtx.Dp(narrowHead)
			return u.startHeadRow("sandbox-state:"+string(pane.ID), blocked, title, colour, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if try == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 12}.Layout(gtx, kit.LabelledBox("start-try:"+string(pane.ID),
							u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, try).Layout))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if narrow {
							return layout.Dimensions{}
						}
						return headRight(gtx, theme.TextSize)
					}),
				)
			})(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if say == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, say)
				l.MaxLines = 0
				return u.Area("sandbox-stop-say:"+string(pane.ID), l.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if stop == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.stopWhoLine(gtx, pane, tab, who)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if raw == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, raw)
				l.MaxLines = 3
				id := "sandbox-problem:" + string(pane.ID)
				return u.Tipped(gtx, "tooltip:"+id, raw, u.Area(id, l.Layout))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !blocked || ps.ServerOlder == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, ps.ServerOlder)
				l.MaxLines = 0
				return u.Area("start-server-older:"+string(pane.ID), l.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !blocked {
				return layout.Dimensions{}
			}
			h, ok := u.State().RemEnv(wt.RemEnv)
			if !ok {
				return layout.Dimensions{}
			}
			w := u.LocalNetwork("start:"+string(pane.ID), h.Target, ps.Problem, nil)
			if w == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 8}.Layout(gtx, w)
		}),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if narrow && !blocked && !began.IsZero() {
					return headRight(gtx, theme.TextSizeSmall)
				}
				return u.startSubLine(gtx, pane.ID, sub, steps, began, blocked)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if stop == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.stopFixes(gtx, pane, tab, *stop)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if pane.NoEffort == "" || blocked {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, kit.LabelledBox("start-no-effort:"+string(pane.ID),
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, "this claude has no --effort; update it to use effort").Layout))
		}),
		kit.Vspace(10),
	}
	if line, ok := u.State().SignInWaitLine(pane.ID); ok {
		out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28, Bottom: 8}.Layout(gtx, u.signInWaitLine(pane.ID, line))
		}))
	}
	stopped := pane.Starting.Waits
	for _, step := range steps {
		var running []core.RunningLine
		if step.State == core.StepNow && runsUnder(step.Name) {
			running = pane.Starting.Running
		}
		after := ""
		if step.State == core.StepNow && step.Total > 0 && pane.Starting.Waits != "" {
			after = " when " + pane.Starting.Waits + " last answered"
		}
		if blocked && step.State == core.StepFailed && step.Output == title {
			step.Output = ""
		}
		out = append(out, layout.Rigid(u.startStepRow(step, agentName, running, after, startHold{pane: pane.ID, facts: pane.StartHold, steps: steps, began: began})))
		if step.State == core.StepNow && stopped != "" {
			words := stopped + " stopped answering. bento tries again, from where it stopped."
			if pane.Starting.WaitsFirst {
				words = stopped + " doesn't answer. bento tries again; nothing went there yet."
			}
			if !pane.Starting.Down.IsZero() {
				down := core.CantReachWords(stopped, pane.Starting.Down, pane.Starting.NextTry, u.Now())
				words += " " + strings.ToUpper(down[:1]) + down[1:] + "."
				u.WakeAt(u.Now().Add(time.Second))
			}
			out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 28, Bottom: 4}.Layout(gtx, kit.LabelledBox("start-step-stopped:"+step.Name, u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), words).Layout))
			}))
			stopped = ""
		}
	}
	switch {
	case pane.Started != nil && blocked:
		key := "start:" + string(pane.ID)
		out = append(out, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.CommandHeader(gtx, key, agentName+" started with exactly this", pane.Started)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.CommandLines(gtx, key, sp, pane.Started, 320)
					}),
				)
			})
		}))
	case pane.Started != nil && pane.Kind == core.PaneAgent:
		out = append(out, kit.Vspace(6), layout.Rigid(u.startCommandLine(pane)))
	}
	return out
}

func (u *SettingsView) startCommandLine(pane core.Pane) layout.Widget {
	st := u.SandboxTabOf(pane.ID)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("start-command:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, CommandSummary(pane)+" · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &st.Info, "btn:start-get-info:"+string(pane.ID), "Get Info")
				}),
			}
			if h := u.Hint(keymap.AgentInfo); h != "" {
				children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, h).Layout))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		}))
	}
}

func StartSteps(pane core.Pane) []core.StartStep {
	out := make([]core.StartStep, 0, len(pane.Starting.Steps)+len(pane.Sandbox.Steps))
	for _, s := range pane.Starting.Steps {
		if s.Name == core.StepWaiting && pane.Starting.Held {
			out = append(out, s)
		}
	}
	out = append(out, pane.Sandbox.Steps...)
	out = withMCPStep(pane, out)
	for _, s := range pane.Starting.Steps {
		if s.Name != core.StepWaiting {
			out = append(out, s)
		}
	}
	return out
}

func startBegan(pane core.Pane) time.Time {
	if pane.Starting.Active() {
		return pane.Starting.Began
	}
	return pane.Sandbox.Began
}

func runsUnder(name string) bool {
	switch name {
	case core.StepClaudeStarting, core.StepOpening, core.StepFirstScreen, stepAgent:
		return true
	}
	return false
}

func (u *SettingsView) StartAgentName(pane core.Pane) string {
	if pane.Kind == core.PaneAgent {
		if ag, ok := u.State().AgentForPane(pane.ID); ok && ag.Name != "" {
			return ag.Name
		}
	}
	return startWhat(pane)
}

func (u *SettingsView) StartStepRow(step core.StartStep, agentName string, running []core.RunningLine) layout.Widget {
	return u.startStepRow(step, agentName, running, "", startHold{})
}

func (u *SettingsView) InfoStepRow(step core.StartStep, agentName string) layout.Widget {
	return u.startStepRow(step, agentName, nil, "", startHold{full: true})
}

type startHold struct {
	pane  core.ID
	facts core.HoldFacts
	steps []core.StartStep
	began time.Time
	full  bool
}

func (u *SettingsView) startSubLine(gtx layout.Context, pane core.ID, sub string, steps []core.StartStep, began time.Time, blocked bool) layout.Dimensions {
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
	l.MaxLines = 0
	if blocked || began.IsZero() {
		return l.Layout(gtx)
	}
	when := core.StartWhenOf(steps, began, gtx.Now)
	if when.NoForecast && gtx.Now.Sub(began) >= core.WaitShownAfter {
		l.Text += " · first start here: no forecast yet"
	}
	if when.Right == "" {
		return u.cutSubLine(gtx, "start-sub:"+string(pane), l.Text)
	}
	l.MaxLines = 1
	soFar := " · " + ClockText(gtx.Now.Sub(began)) + " so far"
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return l.Layout(gtx)
		}),
		layout.Rigid(kit.LabelledBox("start-clock:"+string(pane), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, soFar).Layout)),
	)
}

func (u *SettingsView) startStepRow(step core.StartStep, agentName string, running []core.RunningLine, after string, hold startHold) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		state := string(step.State)
		if state == "" {
			state = "todo"
		}
		nameColour, font := theme.Text, theme.FontUI
		var mark layout.Widget
		var clock string
		switch step.State {
		case core.StepDone:
			mark = uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 14)
			if hold.full && step.Took >= 50*time.Millisecond || step.Took >= DoneTimeFrom {
				clock = core.DoneWords(step)
			}
			if !hold.full {
				nameColour, step.Detail, step.Total = theme.TextDim, "", 0
			}
		case core.StepNow:
			mark, font = u.Spinner(theme.Accent), theme.FontUIBold
			clock = ClockText(gtx.Now.Sub(step.Began))
		case core.StepFailed:
			mark, nameColour, font = uiview.SbIcon(u.SbIcons().Cross, SbRed(), 14), SbRed(), theme.FontUIBold
			if step.Took > 0 {
				clock = durationText(step.Took)
			}
		case core.StepWaitsForYou:
			mark = u.Label(theme.FontUIBold, theme.TextSize, uiview.SbAmber(), "•").Layout
			font = theme.FontUIBold
			if step.Detail == "" {
				step.Detail = "· waits for you"
			}
		case core.StepNotHere:
			mark = u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "–").Layout
			nameColour = theme.TextDim
		default:
			mark, nameColour = u.hollowMark, theme.TextDim
			if hold.full {
				clock = core.ToComeWords(step)
			} else {
				step.Detail, step.Total = "", 0
			}
		}
		detail := step.Detail
		if detail == "" && (step.State == core.StepNow || hold.full) && (step.Name == core.StepOpening || step.Name == core.StepFirstScreen) {
			detail = "until " + agentDisplay(agentName) + " draws"
		}
		if step.Total > 0 {
			detail = strings.TrimSpace(detail + fmt.Sprintf(" · step %d of %d", step.Done, step.Total))
			detail = strings.TrimPrefix(detail, "· ")
		}
		detail += after
		detailInk := theme.TextDim
		if step.State == core.StepWaitsForYou {
			detailInk = uiview.SbAmber()
		}
		under := false
		rowWidth := gtx.Constraints.Max.X
		return kit.LabelledBox("start-step:"+step.Name+":"+state, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Pt(gtx.Dp(18), gtx.Dp(18))
								return layout.Center.Layout(gtx, mark)
							})
						}),
						layout.Rigid(u.Label(font, theme.TextSize, nameColour, startStepName(step.Name, agentName)).Layout),
						kit.Hspace(8),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if step.State == core.StepNow && !hold.full && rowWidth < gtx.Dp(narrowHead) {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, detailInk, detail)
								l.MaxLines = 1
								return l.Layout(gtx)
							}
							if under = !fitsOneLine(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)); under {
								return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
							}
							return u.Label(theme.FontUI, theme.TextSizeSmall, detailInk, detail).Layout(gtx)
						}),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, clock).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if step.State != core.StepWaitsForYou || !step.SignIn || hold.pane == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 8}.Layout(gtx, u.signInForStartButton(hold.pane))
						}),
					)
				}),
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !under {
					return layout.Dimensions{}
				}
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
				l.MaxLines = 0
				return layout.Inset{Left: 28, Top: 2}.Layout(gtx, kit.LabelledBox("start-step-detail-under:"+step.Name, l.Layout))
			}))
			if step.State == core.StepNow && step.Size > 0 {
				rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.ProgressBar(gtx, float32(step.Sent)/float32(step.Size), 260)
					})
				}))
			}
			if step.State == core.StepNow && step.Total > 0 && after == "" {
				rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.ProgressBar(gtx, float32(step.Done)/float32(step.Total), 260)
					})
				}))
			}
			if step.Output != "" && step.Output != detail && (step.State == core.StepNow || step.State == core.StepFailed) {
				rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, step.Output)
					l.MaxLines = startStepOutputLines
					id := "start-step-output:" + step.Name
					return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Tipped(gtx, "tooltip:"+id, step.Output, kit.LabelledBox(id, l.Layout))
					})
				}))
			}
			if step.State == core.StepNow {
				waits := core.ShownWaits(step.Waits, gtx.Now)
				if len(waits) > 0 {
					rows = append(rows, kit.Vspace(4), layout.Rigid(u.WaitsBox("start-wait", waits, gtx.Now, 28)))
				}
				if w, held := core.HeldWait(step, gtx.Now); held && len(waits) > 0 {
					for _, line := range core.HoldFactLines(hold.facts, core.HeldFor(w, gtx.Now), gtx.Now) {
						rows = append(rows, kit.Vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line)
							l.MaxLines = 0
							return layout.Inset{Left: 38}.Layout(gtx, kit.LabelledBox("start-hold-fact:"+line, l.Layout))
						}))
					}
				}
				if rare := core.StartWhenOf(hold.steps, hold.began, gtx.Now).Rare; rare != "" {
					rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("start-step-rare:"+step.Name, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, rare).Layout))
					}))
				}
			}
			if step.State == core.StepNow && len(running) > 0 {
				rows = append(rows, kit.Vspace(6), layout.Rigid(u.runningBox(running)))
			}
			return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})(gtx)
	}
}

const DoneTimeFrom = core.WaitShownAfter

func (u *SettingsView) runningBox(lines []core.RunningLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.GroupFace(gtx, gtx.Constraints.Min)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						rows := make([]layout.FlexChild, 0, len(lines))
						for _, l := range lines {
							clock := ""
							if !l.Since.IsZero() {
								clock = ClockText(gtx.Now.Sub(l.Since))
							}
							rows = append(rows, layout.Rigid(kit.LabelledBox("start-running:"+l.Command, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lb := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, l.Command)
										lb.MaxLines = 1
										return lb.Layout(gtx)
									}),
									kit.Hspace(12),
									layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, clock).Layout),
								)
							})))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					})
				},
			)
		})
	}
}

func startWhat(p core.Pane) string {
	switch {
	case p.Kind == core.PaneAgent:
		return "claude"
	case p.Kind == core.PaneTask:
		return "the commit"
	}
	return "a shell"
}

func stepName(name string) string {
	switch name {
	case "Services":
		return "Services on your Mac"
	case "Profile":
		return "The Mac sandbox's rules"
	case "Git":
		return "Worktree"
	case "Tools":
		return "The space's tools"
	case core.StepWaiting:
		return "Waiting for its turn"
	}
	return name
}

func failedSaid(steps []core.StartStep) string {
	for _, st := range slices.Backward(steps) {
		if st.State != core.StepFailed {
			continue
		}
		if strings.Contains(st.Output, "\n") {
			return ""
		}
		return st.Output
	}
	return ""
}

func withoutSaidAtHead(steps []core.StartStep, raw string) []core.StartStep {
	for i, st := range steps {
		if st.State != core.StepFailed || !saidAtHead(st.Output, raw) {
			continue
		}
		steps = slices.Clone(steps)
		steps[i].Output = ""
	}
	return steps
}

func saidAtHead(output, raw string) bool {
	return output == raw || output == remenv.Line(raw, remenv.MaxDetail)
}

func failedAtServer(steps []core.StartStep) bool {
	for _, st := range slices.Backward(steps) {
		if st.State == core.StepFailed {
			return st.Name == core.StepServer
		}
	}
	return false
}

func failedHeadline(steps []core.StartStep, agentName string) (string, bool) {
	for _, st := range slices.Backward(steps) {
		if st.State != core.StepFailed {
			continue
		}
		var head string
		switch st.Name {
		case "Image":
			head = "The image isn't ready"
			if st.Total > 0 {
				head = "The image didn't build"
			}
		case "Services":
			head = "The services on your Mac didn't start"
		case "Tools":
			head = "The space's tools aren't ready"
		case core.StepContainerStarting:
			head = "The container didn't start"
		case core.StepClaudeStarting:
			head = agentDisplay(agentName) + " didn't start"
		default:
			head = startStepName(st.Name, agentName) + " failed"
		}
		if st.Total > 0 {
			head += fmt.Sprintf(": step %d of %d failed", st.Done, st.Total)
		}
		return head, true
	}
	return "", false
}

func startStepName(name, agentName string) string {
	if name == stepAgent {
		return agentName
	}
	if name == core.StepClaudeStarting {
		return agentDisplay(agentName) + " starting"
	}
	return stepName(name)
}

func agentDisplay(agentName string) string {
	return core.AgentKindOfName(agentName).Display()
}

func lastEnd(ps core.PaneSandbox) time.Time {
	var t time.Time
	for _, s := range ps.Steps {
		if s.State == core.StepDone || s.State == core.StepFailed {
			if e := s.Began.Add(s.Took); !s.Began.IsZero() && e.After(t) {
				t = e
			}
		}
	}
	return t
}

func ClockText(d time.Duration) string {
	d = max(d, 0).Truncate(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func durationText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return strconv.FormatFloat(max(d, 0).Seconds(), 'f', 1, 64) + " s"
	default:
		return ClockText(d)
	}
}

func countWord(n int) string {
	words := []string{"none", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func (u *SettingsView) hollowMark(gtx layout.Context) layout.Dimensions {
	d := gtx.Dp(12)
	u.Strokes.Ellipse(gtx, image.Pt(d, d), float32(gtx.Dp(1.5)), theme.TextFaint)
	return layout.Dimensions{Size: image.Pt(d, d)}
}

func (u *SettingsView) Lines(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	l.Axis = layout.Vertical
	return u.MaterialList(gtx, l, n, row)
}

func (u *SettingsView) OpenSandboxPlan(spaceID, worktreeID core.ID) {
	text := "Start an agent in this worktree to see the exact container bento asks for."
	if u.Sandbox() != nil {
		if t := u.Sandbox().SandboxPlanText(spaceID, worktreeID); t != "" {
			text = t
		}
	}
	u.SetDialog(u.NewDialog(uiview.DialogSandboxPlan, spaceID))
	u.ShownDialog().SetPlanText(text)
}

func (u *SettingsView) SandboxPlanBody(gtx layout.Context) layout.Dimensions {
	d := u.ShownDialog()
	if d.CopyPlan().Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(d.PlanText()))})
	}
	lines := strings.Split(strings.TrimRight(d.PlanText(), "\n"), "\n")
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y-gtx.Dp(140), gtx.Dp(520))
			return u.Lines(gtx, d.SandboxList(), len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				return u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, lines[i]).Layout(gtx)
			})
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, d.CopyPlan(), "btn:sandbox-plan-copy", "Copy", false)
		}),
	)
}

func MemoryText(mb int) string {
	if mb >= 1024 && mb%1024 == 0 {
		return strconv.Itoa(mb/1024) + " GB"
	}
	if mb >= 1024 {
		return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
	}
	return strconv.Itoa(mb) + " MB"
}

func (u *SettingsView) TabStartNote(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	pane := tab.Active()
	ps := pane.Sandbox
	var text string
	colour := theme.TextDim
	engine, engineWaits := u.State().EngineOfPane(pane.ID)
	reach, reachWaits := u.State().PaneNotReached(pane)
	switch {
	case engineWaits && engine.Down():
		text = core.EngineTabNote(engine)
	case reachWaits:
		text = core.ReachTabNote(reach)
		if reach.Phase == core.ReachRefused {
			colour = uiview.SbAmber()
		}
	case pane.Kind == core.PaneRemEnv:
		h, ok := u.State().RemEnv(pane.ShowsRemEnv)
		switch {
		case !ok:
			return layout.Dimensions{}
		case h.Setup.State == core.SetupRunning:
			kit.Tick(gtx, time.Second, 60)
			text = "Setting up · " + ClockText(gtx.Now.Sub(h.Setup.Began))
		case h.Setup.State == core.SetupWaits:
			text, colour = "Waits for you", uiview.SbAmber()
			if running := u.Host.RemEnvTabRunning(h.ID); running != "" {
				text = running
			}
		case h.Setup.State == core.SetupFailed:
			text, colour = "A step failed", SbRed()
		default:
			return layout.Dimensions{}
		}
	case uiview.StartActive(pane):
		st := pane.Starting
		if !st.Wake && !uiview.PaneSandboxed(pane) && gtx.Now.Before(st.Began.Add(uiview.StartQuietFor)) {
			u.WakeAt(st.Began.Add(uiview.StartQuietFor))
			return layout.Dimensions{}
		}
		text = "Starting"
		switch {
		case st.Wake:
			text = "Waking up"
		case st.WaitsItsTurn():
			text = "Waiting"
		case st.Attach:
			text = "Attaching"
		case st.Resume && pane.Saved && !u.paneMoved(pane):
			text = "Resuming"
		}
		kit.Tick(gtx, time.Second, 60)
		began := st.Began
		if pc, ok := u.movedBy(pane); ok && !pc.ClockSince().IsZero() {
			began = pc.ClockSince()
		}
		text += " · " + ClockText(gtx.Now.Sub(began))
	case ps.Phase == core.PhasePreparing || ps.Phase == core.PhaseBuilding:
		text = "Starting"
		if !ps.Began.IsZero() {
			kit.Tick(gtx, time.Second, 60)
			text += " · " + ClockText(gtx.Now.Sub(ps.Began))
		}
	case ps.Phase == core.PhaseNeedsGrant:
		text, colour = "Waits for your answer", uiview.SbAmber()
	case uiview.NotAttached(pane):
		text, colour = "Not attached", SbRed()
	case pane.StartErrorWaits:
		text, colour = "Waits for you", uiview.SbAmber()
	case uiview.StartStopped(pane):
		text, colour = "Didn't start", SbRed()
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 6}.Layout(gtx, kit.LabelledBox("tab-starting:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout))
}

func (u *SettingsView) tabAccount(paneID core.ID) (core.Account, bool) {
	ag, ok := u.State().AgentForPane(paneID)
	if !ok || !u.State().SeveralAccounts(ag.SpaceID, core.AgentKindOfName(ag.Name)) {
		return core.Account{}, false
	}
	return u.State().PaneAccount(paneID)
}

func failedAtImage(ps core.PaneSandbox) bool {
	if ps.Phase != core.PhaseBlocked {
		return false
	}
	for _, s := range ps.Steps {
		if s.State == core.StepFailed && (s.Name == "Image" || s.Name == "Tools") {
			return true
		}
	}
	return false
}

func (u *SettingsView) remEnvMove(pane core.Pane, wt core.Worktree) (host string, moved bool) {
	h, ok := u.State().RemEnv(wt.RemEnv)
	if !ok {
		return "", false
	}
	return h.Name, pane.Fork != nil && pane.Kind == core.PaneAgent
}

func (u *SettingsView) movingTo(pane core.Pane) (string, bool) {
	st := u.State()
	if c := pane.ContinueNext; c != nil && c.Moves {
		if wt, ok := st.Worktree(c.WorktreeID); ok {
			return st.PlaceName(wt.RemEnv), true
		}
	}
	for _, sp := range st.Spaces {
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if c := p.ContinueNext; c != nil && c.Moves && c.Pane == pane.ID {
						if target, ok := st.Worktree(c.WorktreeID); ok {
							return st.PlaceName(target.RemEnv), true
						}
					}
				}
			}
		}
	}
	return "", false
}

func (u *SettingsView) movedBy(pane core.Pane) (core.PendingContinue, bool) {
	for _, sp := range u.State().Spaces {
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if c := p.ContinueNext; c != nil && c.Moves && c.Pane == pane.ID && p.ID != pane.ID {
						return *c, true
					}
				}
			}
		}
	}
	return core.PendingContinue{}, false
}

func moveStepsDone(pc core.PendingContinue) []core.StartStep {
	var out []core.StartStep
	for _, st := range pc.Steps {
		if st.State == core.StepDone && !strings.HasPrefix(st.Name, "Start ") {
			out = append(out, st)
		}
	}
	return out
}

const stepAgent = "agent"

func oneAgentStep(steps []core.StartStep) []core.StartStep {
	out := make([]core.StartStep, 0, len(steps))
	at := -1
	for _, s := range steps {
		switch s.Name {
		case core.StepClaudeStarting, core.StepOpening, core.StepFirstScreen:
		default:
			out = append(out, s)
			continue
		}
		if at < 0 {
			at = len(out)
			s.Name = stepAgent
			out = append(out, s)
			continue
		}
		one := &out[at]
		one.Typical += s.Typical
		one.Forecast += s.Forecast
		switch {
		case s.State == core.StepDone && one.State == core.StepDone:
			one.Took += s.Took
		case s.State == core.StepNow || s.State == core.StepFailed:
			if one.Began.IsZero() {
				one.Began = s.Began
			}
			one.State, one.Detail = s.State, s.Detail
		case one.State == core.StepDone:
			one.State, one.Took = core.StepNow, 0
		}
	}
	return out
}

func (u *SettingsView) paneMoved(pane core.Pane) bool {
	_, wt, _, ok := u.State().Pane(pane.ID)
	if !ok {
		return false
	}
	_, moved := u.remEnvMove(pane, wt)
	return moved
}

func stopPrimary(st *core.StartStop) (fix, open bool) {
	if st == nil || len(st.Fixes) == 0 {
		return false, false
	}
	if st.Fixes[0].Kind == core.FixOpen {
		return false, true
	}
	return true, false
}

func StopAsk(space string, st core.StartStop) string {
	out := space + "'s agents can't start: " + st.Title + ". " + st.Say
	if s := st.Setting; s != nil {
		out += " The setting is " + s.Key + " in " + s.Side.FileOf() + "."
	}
	return out + " Fix it so they start."
}

func (u *SettingsView) stopWhoLine(gtx layout.Context, pane core.Pane, tab *uiview.SandboxTab, who string) layout.Dimensions {
	label := "Show the Error"
	if tab.ErrOpen {
		label = "Hide the Error"
	}
	var children []layout.FlexChild
	if who != "" {
		children = append(children, layout.Rigid(kit.LabelledBox("sandbox-stop-who:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, who+" · ").Layout)))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, &tab.ShowErr, "btn:sandbox-stop-error:"+string(pane.ID), label)
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (u *SettingsView) stopFixes(gtx layout.Context, pane core.Pane, tab *uiview.SandboxTab, st core.StartStop) layout.Dimensions {
	var rows []layout.FlexChild
	if st.FixFailed != "" {
		rows = append(rows, kit.Vspace(6), layout.Rigid(kit.LabelledBox("sandbox-stop-failed:"+string(pane.ID),
			u.Label(theme.FontUI, theme.TextSizeSmall, SbRed(), "That didn't mend it: "+st.FixFailed+".").Layout)))
	}
	var buttons []layout.FlexChild
	add := func(w layout.Widget) {
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, w)
		}))
	}
	if st.Fixing != "" {
		add(func(gtx layout.Context) layout.Dimensions {
			return u.UnderLoad(gtx, "sandbox-stop-fix-wait:"+string(pane.ID), stopFixLoad(st), layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Spinner(theme.Accent)), kit.Hspace(8),
					layout.Rigid(kit.LabelledBox("sandbox-stop-fixing:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSize, theme.Text, st.Fixing+"…").Layout)))
			})
		})
	} else {
		first := true
		for i, f := range st.Fixes {
			if f.Kind == core.FixOpen || i >= len(tab.Fixes) {
				continue
			}
			c, id, label, primary := &tab.Fixes[i], "btn:sandbox-stop-fix:"+strconv.Itoa(i), f.Label, first && i == 0
			first = false
			add(func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, c, id, label, primary) })
		}
		if st.Setting != nil {
			if u.ConciergeSrc == nil {
				add(func(gtx layout.Context) layout.Dimensions {
					return u.DisabledButton(gtx, "btn:sandbox-stop-ask", "Ask the Concierge…", "The Concierge isn't available in this window.")
				})
			} else {
				add(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &tab.Ask, "btn:sandbox-stop-ask", "Ask the Concierge…", false)
				})
			}
		}
	}
	if len(buttons) == 0 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	rows = append(rows, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func stopFixLoad(st core.StartStop) kit.Load {
	load := kit.Load{What: "bento is writing " + st.Fixing, Op: "stop-fix/set", Since: st.FixingSince}
	for _, f := range st.Fixes {
		if f.Label != st.Fixing {
			continue
		}
		name, _ := strings.CutPrefix(f.Key, "tools.")
		switch {
		case f.Key == "packages":
			load.What, load.Op = "bento is taking "+f.Tool+" out of the space's packages", "stop-fix/package"
		case f.Value == "":
			load.What, load.Op = "bento is taking "+name+" out of the space's tools", "stop-fix/remove"
		case f.Kind == core.FixFreeze:
			load.What, load.Op = "bento is freezing "+name+" "+f.Value+" from mise's registry: its version and each platform's file and hash", "stop-fix/freeze"
		default:
			load.What, load.Op = "bento is freezing "+name+" "+f.Value+": its version and each platform's file and hash", "stop-fix/freeze"
		}
	}
	return load
}

func fitsOneLine(gtx layout.Context, l material.LabelStyle) bool {
	room := gtx.Constraints.Max.X
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	macro := op.Record(gtx.Ops)
	dims := l.Layout(gtx)
	macro.Stop()
	return dims.Size.X <= room
}

const startStepOutputLines = 3

func vmOthers(sp core.Space, paneID core.ID) int {
	n := 0
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		for j := range wt.Tabs {
			t := &wt.Tabs[j]
			for k := range t.Panes {
				p := &t.Panes[k]
				if p.ID != paneID && !p.Sandbox.Unsandboxed && p.Sandbox.Type == core.SandboxVM && p.Sandbox.Phase == core.PhaseRunning {
					n++
				}
			}
		}
	}
	return n
}

func vmRestartLabel(others int) string {
	switch others {
	case 0:
		return "Restart the VM"
	case 1:
		return "Restart the VM and 1 Agent"
	}
	return fmt.Sprintf("Restart the VM and %d Agents", others)
}

func vmAsIsLabel(r core.VMRestart) string {
	switch len(r.Folders) {
	case 0:
		return "Start in the VM as It Is"
	case 1:
		return "Start Without " + r.Folders[0]
	}
	return "Start Without the New Folders"
}

func (u *SettingsView) startMovedLine(gtx layout.Context, pane core.Pane, undo *widget.Clickable) []layout.FlexChild {
	m := pane.StartMoved
	if m == nil || gtx.Now.Sub(m.At) >= core.StartMovedFor {
		return nil
	}
	gtx.Execute(op.InvalidateCmd{At: m.At.Add(core.StartMovedFor)})
	sp, wt, _, _ := u.State().Pane(pane.ID)
	from := u.State().PlaceName(m.From)
	if m.From == "" && u.State().WorktreePlace(wt).FoldersOnThisMac() {
		t := sp.Sandbox.Type
		if m.FromSandbox != nil {
			t = *m.FromSandbox
		}
		from = t.Name() + " on " + from
		if t == core.SandboxNone {
			from = "This Mac without a sandbox"
		}
	}
	words := "Moved from " + from
	if m.FromBranch != "" && wt.Branch != m.FromBranch {
		words += " · " + m.FromBranch + " is taken there: " + wt.Branch
	}
	link := "Undo"
	if h := u.Hint(keymap.UndoClose); h != "" {
		link += " " + h
	}
	return []layout.FlexChild{kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.LabelledBox("start-moved:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words+" · ").Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, undo, "start-moved-undo:"+string(pane.ID), link)
			}),
		)
	})}
}
