package ui

import (
	"cmp"
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type dialogState struct {
	okWidth       int
	kind          uiview.DialogKind
	endHelper     bool
	restartEngine string
	target        core.ID
	words         forge.Words
	confirm       uiview.ConfirmSpec
	moving        *moveSheet

	name      widget.Editor
	path      widget.Editor
	agent     settingsview.AgentForm
	agentList widget.List
	draft     *settingsview.NewSpaceDraft
	off       bool
	base      kit.Combo
	repoDir   string
	rw        *runWorkflowForm
	ni        *newIssueForm
	pick      *pickerForm

	ok            widget.Clickable
	cancel        widget.Clickable
	apply         widget.Clickable
	other         widget.Clickable
	tag           int
	footH         int
	bodyList      widget.List
	focused       bool
	deleteBranch  widget.Bool
	sheet         asksheet.Sheet
	ticks         []widget.Bool
	okMore        widget.Clickable
	okMenu        menus.Menu
	pickOther     bool
	choice        int
	choices       []widget.Clickable
	segs          map[string][]widget.Clickable
	rowLinks      map[string]*widget.Clickable
	readBars      map[string]*readBar
	time          int
	times         []widget.Clickable
	link          widget.Clickable
	checkedPath   string
	repo          worktree.Repo
	repoErr       string
	pr            shipview.PrDialog
	spaceTab      uiview.SpaceTab
	review        settingsview.SpaceReviewForm
	sandbox       settingsview.SandboxForm
	sandboxList   widget.List
	mcp           settingsview.SpaceMCPForm
	github        settingsview.SpaceGitHubForm
	agentTools    widget.Bool
	agentToolsWas bool
	worktrees     settingsview.WorktreesForm
	saveFor       uiview.SaveForChoice
	spaceMenu     menus.Menu
	spaceTitle    widget.Clickable
	unsaved       bool
	planText      string
	copyPlan      widget.Clickable
	mark          markForm
	move          settingsview.MoveSpec
	push          shipview.PushDialog
	mc            moveForm
	heading       string
}

const confirmWideWidth unit.Dp = 600

func (d *dialogState) destructive() bool {
	return d.kind == uiview.DialogConfirm && !d.confirm.Safe || d.kind == uiview.DialogSandboxMove && d.move.Stop
}

func (u *UI) SandboxRuns(t core.SandboxType) bool {
	if t == core.SandboxNone {
		return true
	}
	if u.sandbox == nil {
		return false
	}
	det, ok := u.sandbox.SandboxDetection()
	return ok && det.Runs(t, u.state.Sandboxing.Engine)
}

func (u *UI) openNewWorktree(spaceID core.ID) { u.openNewWorktreeFrom(spaceID, "") }

func (u *UI) newWorktreeKey(sp core.Space, hasSpace bool) {
	switch {
	case !hasSpace:
		u.OpenNewSpaceSheet()
	case sp.NoGit:
		u.sayNoGit(sp)
	default:
		u.openNewWorktree(sp.ID)
	}
}

func (u *UI) openNewWorktreeFrom(spaceID core.ID, base string) {
	u.openSheetOf(spaceID, base)
	f := u.popup.task
	if f == nil {
		return
	}
	if base != "" {
		f.base.SetText(base)
		return
	}
	if sp, ok := u.state.Space(spaceID); ok {
		u.fillStartBack(f, sp)
	}
}

func (u *UI) openSheetOf(spaceID core.ID, base string) {
	sp, ok := u.state.Space(spaceID)
	if !ok || sp.NoGit || len(sp.Worktrees) == 0 {
		return
	}
	wt := sp.Worktrees[0]
	if active, ok := u.state.ActiveWorktree(); ok && u.state.ActiveSpaceID == sp.ID {
		wt = active
	}
	u.openTaskField(windowview.NewTabPlace{Sp: sp, Wt: wt}, nil)
	if f := u.popup.task; f != nil && base != "" {
		f.base.SetText(base)
	}
}

func (u *UI) OpenConfirm(spec uiview.ConfirmSpec) {
	u.dialog = &dialogState{kind: uiview.DialogConfirm, confirm: spec, choice: spec.Choice, time: spec.Time}
	u.dialog.confirmTicks(spec)
	if spec.Branch {
		u.dialog.deleteBranch.Value = false
	}
}

func (u *UI) CloseDialog() {
	if u.dialog.kind == uiview.DialogGitHubLogin && u.pulls != nil && !u.pulls.GitHubAuth().LoggedIn {
		u.pulls.CancelLogin()
	}
	if u.dialog.isDraft() {
		u.NewSpaceCancelled(u.dialog)
	}
	if settingsview.SettingsWindow(u.dialog.kind) && !u.dialog.isDraft() {
		w := &u.Settings.Win
		if why := u.SettingsWrong(); why != "" {
			if !w.CloseAnyway && !w.Leaving {
				w.CloseAnyway, w.Held = true, why
				return
			}
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Settings closed without a value that was wrong", Body: u.SettingsLeftOut(), Info: true}})
		}
		w.CloseAnyway, w.Held, w.Leaving = false, "", false
		u.cancelLeftServerAsk()
		u.forgetPrompts()
		u.CloseSettings()
	}
	if d := u.dialog; d.kind == uiview.DialogCreatePR {
		u.keepPRText(d)
	}
	if u.dialog.kind == uiview.DialogPush {
		u.sink.Push(core.ClosePushDialog{})
	}
	if u.dialog.kind == uiview.DialogConfirm && u.dialog.confirm.Closes != nil {
		u.sink.Push(u.dialog.confirm.Closes)
	}
	u.dialog = &dialogState{}
	u.askRefocus()
	if n := len(u.stacked); n > 0 {
		under := u.stacked[n-1]
		u.stacked = u.stacked[:n-1]
		u.dialog = under.d
		u.dialog.focused = false
		if under.d.kind == uiview.DialogSettings {
			u.Settings = under.settings
			u.Settings.Focused = false
		}
	}
}

type stackedDialog struct {
	d        *dialogState
	settings settingsview.SettingsState
}

func (u *UI) StackDialog(open func()) {
	under := stackedDialog{d: u.dialog}
	if under.d.kind == uiview.DialogSettings {
		under.settings = u.Settings
	}
	n := len(u.stacked)
	u.stacked = append(u.stacked, under)
	open()
	if len(u.stacked) > n && u.stacked[n].d == under.d && u.dialog == under.d {
		u.stacked = u.stacked[:n]
	}
	if len(u.stacked) > n && settingsview.SettingsWindow(under.d.kind) && settingsview.SettingsWindow(u.dialog.kind) {
		u.stacked = u.stacked[:n]
	}
}

func (d *dialogState) closeCombos() bool {
	return d.base.CloseCombo() || d.agent.Dir.CloseCombo() || d.pr.Base.CloseCombo() || d.pr.Reviewers.CloseCombo()
}

const dialogFootGuess = 45

func (u *UI) LayoutDialog(gtx layout.Context) {
	d := u.dialog
	if d.kind == uiview.DialogNone {
		return
	}
	if d.moving != nil {
		id, at := u.tickFocused(gtx, d)
		u.refreshMoveSheet(d)
		u.refocusTick(gtx, d, id, at)
	}
	if d.kind == uiview.DialogSettings {
		u.layoutSettingsModal(gtx)
		return
	}
	if d.kind == uiview.DialogNewSpace {
		d.off = u.NewSpaceWhy(d) != ""
	}
	targets := u.greyedOKStop(d, u.confirmRowStops(d, d.focusTargets()))
	groups := u.radioStops(gtx, d)
	if len(groups) > 0 {
		stops := make([]event.Tag, 0, len(targets)+len(groups))
		stops = append(stops, targets[:2]...)
		for _, g := range groups {
			stops = append(stops, g.Rows[max(g.On, 0)])
		}
		targets = append(stops, targets[2:]...)
	}
	first := 0
	if d.kind == uiview.DialogNewSpace {
		targets = append([]event.Tag{u.SetUpNewSpaceStop()}, targets...)
		first = 1
	}
	var filters []event.Filter
	if d.kind != uiview.DialogSpaceSettings && !d.prWindowed() {
		filters = append(filters, key.Filter{Name: key.NameTab, Optional: key.ModShift})
	}
	for _, t := range targets {
		filters = append(filters, key.Filter{Focus: t, Name: key.NameEscape})
	}
	for _, g := range groups {
		for _, r := range g.Rows {
			filters = append(filters, key.Filter{Focus: r, Name: key.NameTab, Optional: key.ModShift})
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || len(targets) == 0 {
			continue
		}
		if e.Name == key.NameEscape {
			u.Escape()
			return
		}
		cur := -1
		for i, t := range targets {
			if gtx.Source.Focused(t) {
				cur = i
			}
		}
		for gi, g := range groups {
			for _, r := range g.Rows {
				if gtx.Source.Focused(r) {
					cur = first + 2 + gi
				}
			}
		}
		step := 1
		if e.Modifiers.Contain(key.ModShift) {
			step = -1
		}
		n := len(targets)
		gtx.Execute(key.FocusCmd{Tag: targets[((cur+step)%n+n)%n]})
	}
	for {
		if d.kind != uiview.DialogConfirm && d.kind != uiview.DialogPush && d.kind != uiview.DialogMark && !d.destructive() {
			break
		}
		filters := []event.Filter{key.FocusFilter{Target: &d.tag}, key.Filter{Focus: &d.tag, Name: key.NameReturn}}
		if d.destructive() {
			filters = filters[:1]
			for _, t := range append(d.focusTargets(), event.Tag(&d.tag)) {
				filters = append(filters, key.Filter{Focus: t, Name: key.NameReturn, Required: keymap.Shortcut()})
			}
		}
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.submitDialog()
			if u.dialog.kind == uiview.DialogNone {
				return
			}
		}
	}
	if !d.focused {
		d.focused = true
		switch {
		case d.destructive():
			gtx.Execute(key.FocusCmd{Tag: &d.cancel})
			break
		}
		switch d.kind {
		case uiview.DialogConfirm:
			if !d.destructive() {
				gtx.Execute(key.FocusCmd{Tag: &d.tag})
			}
		case uiview.DialogGitHubLogin, uiview.DialogPush:
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
		case uiview.DialogMark:
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
			if c := d.mark.choices[d.mark.choice]; c.custom {
				gtx.Execute(key.FocusCmd{Tag: &d.mark.custom})
			}
		case uiview.DialogSpaceSettings:
			gtx.Execute(key.FocusCmd{Tag: &d.agent.Cmd})
		case uiview.DialogSandboxMove:
		case uiview.DialogNewSpace:
			gtx.Execute(key.FocusCmd{Tag: &d.path})
		case uiview.DialogCreatePR:
			gtx.Execute(key.FocusCmd{Tag: &d.pr.Title})
		case uiview.DialogAddRemote:
			gtx.Execute(key.FocusCmd{Tag: &d.path})
		case uiview.DialogRunWorkflow:
			gtx.Execute(key.FocusCmd{Tag: &d.rw.workflow.Ed})
		case uiview.DialogNewIssue:
			gtx.Execute(key.FocusCmd{Tag: &d.ni.title})
		case uiview.DialogPicker:
			gtx.Execute(key.FocusCmd{Tag: &d.pick.p.search})
		default:
			gtx.Execute(key.FocusCmd{Tag: &d.name})
		}
	}
	if d.kind == uiview.DialogMark {
		submit := u.updateMark(gtx)
		if u.dialog != d {
			return
		}
		if submit {
			u.submitDialog()
			return
		}
	}
	if d.kind == uiview.DialogConfirm && (d.confirm.Native || d.confirm.OtherBeside) && (d.confirm.OtherDo != nil || d.confirm.OtherCmdOf != nil) && d.other.Clicked(gtx) {
		u.answerOther(d)
		return
	}
	if d.kind == uiview.DialogConfirm && u.updateConfirmChoice(gtx, d) {
		return
	}
	if d.cancel.Clicked(gtx) {
		if d.kind == uiview.DialogSandboxMove {
			u.CancelSandboxMove()
			return
		}
		if !u.PrStopCreate() {
			u.CloseDialog()
			return
		}
	}
	if d.ok.Clicked(gtx) {
		if d.kind == uiview.DialogGitHubLogin {
			u.submitLogin(gtx)
			return
		}
		u.submitDialog()
		return
	}
	if d.kind == uiview.DialogNewSpace && u.NewSpaceLinks(gtx, d) {
		return
	}
	if d.kind == uiview.DialogSpaceSettings && u.UpdateAgentForm(gtx, &d.agent) {
		if d.kind == uiview.DialogSpaceSettings {
			u.FlushSettings()
		} else {
			u.submitDialog()
			return
		}
	}
	for _, ed := range []*widget.Editor{&d.name, &d.path, &d.pr.Title} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				if d.prWindowed() {
					d.pr.TitleReturn(gtx)
					continue
				}
				u.submitDialog()
				if u.dialog != d {
					return
				}
			}
		}
	}
	if d.prWindowed() && d.pr.Base.Update(gtx) {
		gtx.Execute(key.FocusCmd{Tag: &d.pr.Title})
	}
	if d.kind == uiview.DialogRunWorkflow {
		u.updateRunWorkflow(gtx, d)
		if u.dialog != d {
			return
		}
	}
	if d.kind == uiview.DialogNewIssue {
		u.updateNewIssue(gtx, d)
		if u.dialog != d {
			return
		}
	}
	if !d.prWindowed() && d.base.Update(gtx) {
		u.submitDialog()
		if u.dialog != d {
			return
		}
	}
	if d.prWindowed() {
		u.UpdatePRReviewers(gtx, &d.pr.PrForm)
		if u.PrCreateChord(gtx) {
			u.submitDialog()
			if u.dialog != d {
				return
			}
		}
	}
	if d.kind == uiview.DialogNone {
		return
	}
	u.PollPRDefaults()
	u.PollShipPR()
	if d.kind == uiview.DialogSpaceSettings {
		u.layoutSettingsModal(gtx)
		return
	}

	macro := op.Record(gtx.Ops)
	size := gtx.Constraints.Max
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	u.scrim(gtx, size)
	if d.sheetConfirm() {
		u.TabScoped(gtx, "dialog", func(gtx layout.Context) layout.Dimensions {
			u.layoutConfirmSheet(gtx, d)
			return layout.Dimensions{}
		})
		stack.Pop()
		kit.Defer(gtx, macro.Stop())
		if d.pickOther {
			d.pickOther = false
			u.answerOther(d)
		}
		return
	}
	u.TabScoped(gtx, "dialog", func(gtx layout.Context) layout.Dimensions {
		return u.layoutDialogCentred(gtx, d)
	})
	stack.Pop()
	call := macro.Stop()
	kit.Defer(gtx, call)
}

func (u *UI) layoutDialogCentred(gtx layout.Context, d *dialogState) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if d.prWindowed() {
			return u.CreatePRWindow(gtx)
		}
		w := gtx.Dp(theme.DialogWidth)
		if d.kind == uiview.DialogSandboxMove {
			w = min(gtx.Dp(620), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == uiview.DialogMark {
			w = min(gtx.Dp(markDialogWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == uiview.DialogConfirm && d.confirm.Wide {
			w = min(gtx.Dp(confirmWideWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == uiview.DialogSandboxPlan || d.kind == uiview.DialogMCPCalls || d.kind == uiview.DialogSandboxCompare {
			w = min(gtx.Dp(840), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == uiview.DialogNewSpace {
			w = min(gtx.Dp(settingsview.NewSpaceWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == uiview.DialogPush {
			w = min(gtx.Dp(shipview.PushDialogWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == uiview.DialogMoveChanges {
			w = min(gtx.Dp(moveDialogWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		full := max(0, gtx.Constraints.Max.Y-gtx.Dp(40))
		gtx.Constraints.Max.Y = full
		return u.Surface(gtx, 6, func(gtx layout.Context) layout.Dimensions {
			return kit.Labelled("dialog:"+d.id(), func(gtx layout.Context) layout.Dimensions {
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				event.Op(gtx.Ops, &d.tag)
				return u.dialogAsAlert(gtx, d, full)
			})(gtx)
		})
	})
}

func (u *UI) answerOther(d *dialogState) {
	if d.kind == uiview.DialogSandboxMove {
		u.AnswerSandboxMove(false)
		return
	}
	if d.kind == uiview.DialogConfirm && d.confirm.OtherCmdOf != nil {
		cmd := d.confirm.OtherCmdOf(d.tickedOn(), d.pickID())
		if cmd != nil {
			u.sink.Push(cmd)
		}
		u.CloseDialog()
		return
	}
	if d.kind == uiview.DialogConfirm && d.confirm.OtherDo != nil {
		do := d.confirm.OtherDo
		u.CloseDialog()
		do()
	}
}

func (d *dialogState) tickedOn() []bool {
	on := make([]bool, len(d.ticks))
	for i := range d.ticks {
		on[i] = d.ticks[i].Value
	}
	i := 0
	for _, r := range d.confirm.Picked(d.choice).Rows {
		if !r.Tick {
			continue
		}
		if (r.Left || r.Greyed != "") && i < len(on) {
			on[i] = false
		}
		i++
	}
	return on
}

func (d *dialogState) pickID() string {
	if d.choice >= 0 && d.choice < len(d.confirm.Choices) {
		return d.confirm.Choices[d.choice].Id
	}
	return ""
}

func (d *dialogState) timeID() string {
	if d.time >= 0 && d.time < len(d.confirm.Times) {
		return d.confirm.Times[d.time].Id
	}
	return ""
}

func (u *UI) greyedOKStop(d *dialogState, targets []event.Tag) []event.Tag {
	grey := false
	switch d.kind {
	case uiview.DialogNewSpace:
		grey = u.NewSpaceWhy(d) != ""
	case uiview.DialogRunWorkflow:
		grey = u.runWorkflowWhy(d.rw) != "" && !d.rw.run.Active
	case uiview.DialogNewIssue:
		grey = newIssueWhy(d.ni) != "" && !d.ni.run.Active
	case uiview.DialogAddRemote:
		why, _ := u.addRemoteWhy(d)
		grey = why != ""
	case uiview.DialogMark:
		grey = !d.mark.ready()
	case uiview.DialogMoveChanges:
		grey = !u.moveReady(d)
	}
	if !grey {
		return targets
	}
	out := make([]event.Tag, len(targets))
	for i, t := range targets {
		out[i] = t
		if t == event.Tag(&d.ok) {
			out[i] = u.GreyedTag("btn:ok")
		}
	}
	return out
}

func (u *UI) radioStops(gtx layout.Context, d *dialogState) []settingsview.RadioGroup {
	if d.kind != uiview.DialogNewSpace || d.Draft() == nil {
		return nil
	}
	order := gtx.Source.FocusOrder(nil)
	drawn := func(t event.Tag) bool { return slices.Contains(order, t) }
	var out []settingsview.RadioGroup
	for _, g := range u.NewSpaceRadios(d) {
		if len(g.Rows) > 0 && drawn(g.Rows[0]) {
			out = append(out, g)
		}
	}
	return out
}

func (d *dialogState) focusTargets() []event.Tag {
	switch d.kind {
	case uiview.DialogNewSpace:
		return []event.Tag{&d.path, &d.name, &d.cancel, &d.ok}
	case uiview.DialogMoveChanges:
		mc := &d.mc
		targets := []event.Tag{&mc.filter, &mc.all, &mc.none, &mc.asCommit, &mc.treeKeys}
		if mc.into {
			if c := mc.picks[mc.target]; c != nil {
				targets = append(targets, c)
			}
		} else {
			targets = append(targets, &d.name, &d.base.Ed, &mc.agent)
		}
		return append(targets, &d.cancel, &d.ok)
	case uiview.DialogAddRemote:
		return []event.Tag{&d.name, &d.path, &d.cancel, &d.ok}
	case uiview.DialogRunWorkflow:
		return append(d.rw.targets(), &d.cancel, &d.ok)
	case uiview.DialogNewIssue:
		return append(d.ni.targets(), &d.cancel, &d.ok)
	case uiview.DialogPicker:
		return []event.Tag{&d.pick.p.search, &d.cancel, &d.ok}
	case uiview.DialogSpaceSettings:
		head := d.saveFor.Targets()
		switch {
		case d.spaceTab == uiview.SpaceTabReview:
			return append(head, &d.review.Filter, &d.review.AddGlob, &d.review.Test)
		case d.inSheet():
			return []event.Tag{&d.sandbox.Confirm.Back, &d.sandbox.Confirm.Ok}
		case d.spaceTab == uiview.SpaceTabSandbox, d.spaceTab == uiview.SpaceTabOverview:
			return head
		case d.spaceTab == uiview.SpaceTabWorktrees:
			return append(head, &d.worktrees.Path)
		case d.spaceTab == uiview.SpaceTabMCP && d.mcp.Perms.Chosen == settingsview.PermChosenGitHub:
			return append(d.mcp.PermsKeyTargets(), d.github.Targets()...)
		case d.spaceTab == uiview.SpaceTabMCP && d.mcp.Perms.Chosen == settingsview.PermChosenBento:
			return d.mcp.PermsKeyTargets()
		case d.spaceTab == uiview.SpaceTabMCP:
			return append(head, d.mcp.PermsKeyTargets()...)
		case d.spaceTab == uiview.SpaceTabGitHub:
			return nil
		}
		return append(head, &d.agent.Cmd, &d.agent.Dir.Ed, &d.agent.Run, &d.agent.RunName)
	case uiview.DialogConfirm:
		if d.confirm.Native {
			if d.confirm.Other != "" {
				return []event.Tag{&d.other, &d.cancel, &d.ok}
			}
			return []event.Tag{&d.cancel, &d.ok}
		}
		if d.confirm.OtherBeside {
			return []event.Tag{&d.cancel, &d.other, &d.ok}
		}
		targets := make([]event.Tag, 0, len(d.ticks)+6)
		if c := d.choice; c >= 0 && c < len(d.choices) && c < len(d.confirm.Choices) {
			targets = append(targets, &d.choices[c])
		}
		for i := range d.ticks {
			targets = append(targets, &d.ticks[i])
		}
		if d.confirm.Branch {
			targets = append(targets, &d.deleteBranch)
		}
		if t := d.time; t >= 0 && t < len(d.times) && t < len(d.confirm.Times) {
			targets = append(targets, &d.times[t])
		}
		targets = append(targets, &d.cancel, &d.ok)
		if d.confirm.Other != "" {
			targets = append(targets, &d.okMore)
		}
		return targets
	case uiview.DialogSandboxMove:
		if d.move.Stop {
			return []event.Tag{&d.cancel, &d.ok}
		}
		return []event.Tag{&d.cancel, &d.ok, &d.okMore}
	case uiview.DialogPush:
		return []event.Tag{&d.cancel, &d.push.Pull, &d.push.CreatePR, &d.ok}
	case uiview.DialogMark:
		var targets []event.Tag
		if c := d.mark.choices[d.mark.choice]; c.custom {
			targets = append(targets, &d.mark.custom)
		}
		if d.mark.takesCommand() {
			targets = append(targets, &d.mark.command)
		}
		return append(targets, &d.cancel, &d.ok)
	}
	return d.prFocusTargets()
}

func (d *dialogState) id() string {
	switch d.kind {
	case uiview.DialogNewSpace:
		return "new-space"
	case uiview.DialogSpaceSettings:
		return "space-settings"
	case uiview.DialogConfirm:
		return "confirm"
	case uiview.DialogCreatePR:
		return "create-pr"
	case uiview.DialogGitHubLogin:
		return "github-login"
	case uiview.DialogMark:
		return "mark-files"
	case uiview.DialogSandboxPlan:
		return "sandbox-plan"
	case uiview.DialogMCPCalls:
		return "mcp-calls"
	case uiview.DialogSandboxCompare:
		return "sandbox-compare"
	case uiview.DialogSandboxMove:
		if d.move.Stop {
			return "vm-stop"
		}
		return "sandbox-move"
	case uiview.DialogPush:
		return "push"
	case uiview.DialogMoveChanges:
		return "move-changes"
	case uiview.DialogAddRemote:
		return "add-remote"
	case uiview.DialogRunWorkflow:
		return "run-workflow"
	case uiview.DialogNewIssue:
		return "new-issue"
	case uiview.DialogPicker:
		return "picker"
	}
	return ""
}

func (d *dialogState) title() string {
	switch d.kind {
	case uiview.DialogNewSpace:
		return "New Space"
	case uiview.DialogSpaceSettings:
		return "Space Settings"
	case uiview.DialogConfirm:
		return d.confirm.Title
	case uiview.DialogCreatePR:
		if d.words.Site != "" {
			return "Create " + d.words.PRTitle
		}
		return "Create Pull Request"
	case uiview.DialogGitHubLogin:
		return "Sign In to GitHub"
	case uiview.DialogMark:
		return d.mark.title()
	case uiview.DialogSandboxPlan:
		return "Sandbox Commands"
	case uiview.DialogMCPCalls:
		return d.heading
	case uiview.DialogSandboxCompare:
		return "Compare Sandbox Types"
	case uiview.DialogSandboxMove:
		return d.move.Title()
	case uiview.DialogPush:
		return "Push Commits"
	case uiview.DialogMoveChanges:
		if d.mc.into {
			return "Move Changes to Another Worktree"
		}
		return "Move Changes to a New Worktree"
	case uiview.DialogAddRemote:
		return "Add Remote"
	case uiview.DialogRunWorkflow:
		return "Run Workflow"
	case uiview.DialogNewIssue:
		return "New Issue in " + d.ni.repo
	case uiview.DialogPicker:
		return pickerTitle(d.pick)
	}
	return ""
}

func (u *UI) dialogBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	switch d.kind {
	case uiview.DialogNewSpace:
		return u.NewSpaceSheet(gtx, d)
	case uiview.DialogConfirm:
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, d.confirm.Message)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
		}
		if d.confirm.Quoted != "" {
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quoteBox(gtx, "confirm:quote", d.confirm.Quote, d.confirm.Quoted, theme.TextDim)
			}))
		}
		if len(d.confirm.List) == 0 {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ConfirmList(gtx, d.confirm.List)
		}))
		return u.Scrolled(gtx, &d.bodyList, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	case uiview.DialogCreatePR:
		return u.createPRBody(gtx)
	case uiview.DialogGitHubLogin:
		return u.loginBody(gtx)
	case uiview.DialogMark:
		return u.markBody(gtx)
	case uiview.DialogSandboxPlan:
		return u.SandboxPlanBody(gtx)
	case uiview.DialogMCPCalls:
		return u.McpCallsBody(gtx)
	case uiview.DialogSandboxCompare:
		return u.SandboxCompareBody(gtx)
	case uiview.DialogPush:
		return u.PushBody(gtx)
	case uiview.DialogMoveChanges:
		return u.moveBody(gtx)
	case uiview.DialogAddRemote:
		return u.addRemoteBody(gtx)
	case uiview.DialogRunWorkflow:
		return u.runWorkflowBody(gtx)
	case uiview.DialogNewIssue:
		return u.newIssueBody(gtx)
	case uiview.DialogPicker:
		return u.issuePickerBody(gtx, d.pick.p)
	}
	return layout.Dimensions{}
}

func (u *UI) Checkbox(id string, b *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.checkboxArea(id, b, label)(gtx)
	}
}

func (u *UI) checkboxArea(id string, b *widget.Bool, label string) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		cb := u.MaterialCheckBox(u.Th.Theme, b, oswords.Say(label))
		cb.Color = theme.Text
		cb.IconColor = theme.TextDim
		if b.Value {
			cb.IconColor = theme.Accent
		}
		cb.TextSize = theme.TextSize
		cb.Font = theme.FontUI
		return cb.Layout(gtx)
	})
}

func CheckboxTextLeft(gtx layout.Context) unit.Dp {
	px := gtx.Dp(26)*4/3 + gtx.Dp(2)
	return unit.Dp(float32(px) / gtx.Metric.PxPerDp)
}

func (u *UI) CheckboxGreyed(id string, on bool, label string) layout.Widget {
	ic, state := u.Th.Theme.Icon.CheckBoxUnchecked, "off"
	if on {
		ic, state = u.Th.Theme.Icon.CheckBoxChecked, "on"
	}
	box := uiview.SbIcon(ic, theme.TextFaint, 16)
	return u.Area(id, kit.LabelledBox(id+":"+state, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.GreyedStop(gtx, id, box) }),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, label).Layout),
		)
	}))
}

func (u *UI) checkboxOver(id string, b *widget.Bool, some bool, label string) layout.Widget {
	state := map[bool]string{true: "on", false: "off"}[b.Value]
	if some && !b.Value {
		state = "some"
	}
	return u.Area(id, kit.LabelledBox(id+":"+state, func(gtx layout.Context) layout.Dimensions {
		cb := u.MaterialCheckBox(u.Th.Theme, b, label)
		cb.Some = state == "some"
		cb.Color = theme.Text
		cb.IconColor = theme.TextDim
		if state != "off" {
			cb.IconColor = theme.Accent
		}
		cb.TextSize = theme.TextSize
		cb.Font = theme.FontUI
		return cb.Layout(gtx)
	}))
}

func (u *UI) Radio(id string, g *kit.RadioGroup, key, label string) layout.Widget {
	area := u.Area(id, func(gtx layout.Context) layout.Dimensions {
		on := g.Value == key
		semantic.SelectedOp(on).Add(gtx.Ops)
		rb := u.MaterialRadio(u.Th.Theme, g.Click(key), on, label)
		rb.Color = theme.Text
		rb.IconColor = theme.TextDim
		if on {
			rb.IconColor = theme.Accent
		}
		rb.TextSize = theme.TextSize
		rb.Font = theme.FontUI
		return rb.Layout(gtx)
	})
	return func(gtx layout.Context) layout.Dimensions {
		if !g.Moved(gtx, key) {
			return area(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(area),
			kit.Hspace(8),
			layout.Rigid(u.Area("move-hint:"+id, u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, keymap.Spell("Space to choose it")).Layout)),
		)
	}
}

func (u *UI) dialogButtons(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	if d.kind == uiview.DialogPush {
		return u.PushDialogButtons(gtx)
	}
	okLabel, danger := "Create", false
	off, why, tip := false, "", ""
	switch d.kind {
	case uiview.DialogConfirm:
		okLabel, danger = d.confirm.Action, d.confirm.Warns()
	case uiview.DialogNewSpace:
		why = u.NewSpaceWhy(d)
		off = why != ""
		if name := u.NewSpaceName(d); name != "" {
			okLabel = "Create " + name
		}
	case uiview.DialogMark:
		okLabel = u.markOKLabel(&d.mark)
	case uiview.DialogMoveChanges:
		okLabel = u.moveOKLabel(d)
	case uiview.DialogRunWorkflow:
		okLabel = "Run Workflow"
		why = u.runWorkflowWhy(d.rw)
		off, why, tip = why != "", "", why
	case uiview.DialogNewIssue:
		okLabel = "Open Issue"
		why = newIssueWhy(d.ni)
		off, why, tip = why != "", "", why
	case uiview.DialogPicker:
		okLabel = "Apply"
	case uiview.DialogAddRemote:
		okLabel = "Add Remote"
		var field string
		why, field = u.addRemoteWhy(d)
		off = why != ""
		if field != "" {
			why, tip = "", why
		}
	case uiview.DialogSandboxPlan, uiview.DialogMCPCalls, uiview.DialogSandboxCompare:
		okLabel = "Close"
	case uiview.DialogCreatePR:
		okLabel = "Close"
	case uiview.DialogGitHubLogin:
		okLabel = "Copy Code and Open GitHub"
		if u.pulls != nil && u.pulls.GitHubAuth().Device == nil {
			okLabel = "Try Again"
		}
	}
	apart := d.kind == uiview.DialogConfirm && d.confirm.Other != "" && d.confirm.OtherApart
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind == uiview.DialogNewSpace {
				return u.NewSpaceFootLinks(gtx, d)
			}
			if !apart {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &d.other, "btn:other", d.confirm.Other, false)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill := func(dims layout.Dimensions) layout.Dimensions {
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}
			if why != "" {
				return fill(layout.Inset{Right: theme.Pad}.Layout(gtx, u.Area("dialog:why", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why).Layout)))
			}
			return u.FootRoom(d.footPlace())(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind != uiview.DialogConfirm || d.confirm.Other == "" || apart {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &d.other, "btn:other", d.confirm.Other, false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind == uiview.DialogMCPCalls || d.kind == uiview.DialogSandboxCompare {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &d.cancel, "btn:cancel", "Cancel", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if danger {
				return u.DangerButton(gtx, &d.ok, "btn:ok", okLabel)
			}
			if d.kind == uiview.DialogRunWorkflow && d.rw.run.Active || d.kind == uiview.DialogNewIssue && d.ni.run.Active {
				return u.BusyButton(gtx, &d.ok, "btn:ok", okLabel, true, true)
			}
			if off {
				return u.DisabledButton(gtx, "btn:ok", okLabel, cmp.Or(tip, uiview.UpperFirst(why)))
			}
			if d.kind == uiview.DialogMark && !d.mark.ready() {
				return u.DisabledButton(gtx, "btn:ok", okLabel, d.mark.notReadyWhy())
			}
			if d.kind == uiview.DialogMoveChanges && !u.moveReady(d) {
				return u.DisabledButton(gtx, "btn:ok", okLabel, u.moveNotReadyWhy(d))
			}
			return u.Button(gtx, &d.ok, "btn:ok", okLabel, true)
		}),
	)
}

func (u *UI) submitDialog() {
	d := u.dialog
	switch d.kind {
	case uiview.DialogPush:
		u.SubmitPush()
		return
	case uiview.DialogNewSpace:
		u.CreateDraft(d)
		return
	case uiview.DialogSpaceSettings:
		u.FlushSettings()
		return
	case uiview.DialogSandboxMove:
		u.AnswerSandboxMove(true)
		return
	case uiview.DialogCreatePR:
		if !u.submitCreatePR() {
			return
		}
	case uiview.DialogGitHubLogin:
		return
	case uiview.DialogMark:
		if !u.submitMark() {
			return
		}
	case uiview.DialogMoveChanges:
		if !u.submitMove() {
			return
		}
	case uiview.DialogAddRemote:
		if !u.submitAddRemote() {
			return
		}
	case uiview.DialogRunWorkflow:
		if !u.submitRunWorkflow() {
			return
		}
	case uiview.DialogNewIssue:
		if !u.submitNewIssue() {
			return
		}
	case uiview.DialogPicker:
		if !u.submitPicker() {
			return
		}
	case uiview.DialogConfirm:
		d.confirm = d.confirm.Picked(d.choice)
		if _, ready := d.confirmAction(d.confirm.Picked(d.choice)); !ready {
			return
		}
		if d.confirm.Do != nil {
			d.confirm.Do()
		}
		cmds := make([]core.Command, 0, len(d.confirm.Rows)+1+len(d.confirm.Also))
		i := 0
		for _, r := range d.confirm.Rows {
			if !r.Tick {
				continue
			}
			if i < len(d.ticks) && d.ticks[i].Value && r.Cmd != nil {
				cmds = append(cmds, r.Cmd)
			}
			i++
		}
		cmds = append(append(cmds, d.confirm.Cmd), d.confirm.Also...)
		if d.confirm.CmdOf != nil || d.confirm.CmdsOf != nil || d.confirm.CmdAt != nil {
			on, pick := d.tickedOn(), d.pickID()
			switch {
			case d.confirm.CmdAt != nil:
				cmds = append([]core.Command{d.confirm.CmdAt(on, pick, d.timeID())}, d.confirm.Also...)
			case d.confirm.CmdsOf != nil:
				cmds = append(d.confirm.CmdsOf(on, pick), d.confirm.Also...)
			default:
				cmds = append([]core.Command{d.confirm.CmdOf(on, pick)}, d.confirm.Also...)
			}
		}
		for _, cmd := range cmds {
			if cmd == nil {
				continue
			}
			if rm, ok := cmd.(core.RemoveWorktree); ok && d.confirm.Branch {
				rm.DeleteBranch = d.deleteBranch.Value
				cmd = rm
			}
			u.sink.Push(cmd)
		}
		if d.confirm.After != nil {
			u.sink.Push(d.confirm.After)
		}
	}
	u.CloseDialog()
	if d.kind == uiview.DialogConfirm && d.confirm.AfterClose != nil {
		d.confirm.AfterClose()
	}
}

func (u *UI) Field(id, label string, ed *widget.Editor, hint string, readOnly bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gap := unit.Dp(4)
		if label == "" {
			gap = 0
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if label == "" {
					return layout.Dimensions{}
				}
				return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout(gtx)
			}),
			kit.Vspace(gap),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				focused := gtx.Source.Focused(ed)
				border := theme.BorderLight
				if focused {
					border = theme.Accent
				}
				return u.InputBox(gtx, border, u.fieldEditor(id, ed, hint, theme.TextSize))
			}),
		)
	}
}

func (u *UI) RowField(id string, ed *widget.Editor, hint string, _ bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		if gtx.Source.Focused(ed) {
			border = theme.Accent
		}
		return u.rowFieldFrame(gtx, border, u.fieldEditor(id, ed, hint, theme.TextSizeMono))
	}
}

func (u *UI) fieldEditor(id string, ed *widget.Editor, hint string, size unit.Sp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, hint)
		es.Font = theme.FontMono
		es.TextSize = size
		es.Color = theme.Text
		es.HintColor = theme.TextFaint
		es.SelectionColor = theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	}
}

func (u *UI) scrim(gtx layout.Context, size image.Point) {
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	u.Area("dialog:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	})(gtx)
}

func (u *UI) DangerButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	u.dangerIDs = append(u.dangerIDs, id)
	return u.ButtonWith(gtx, c, id, kit.ButtonDanger, kit.ButtonRegular, u.ButtonLabel(kit.ButtonRegular, label))
}

func (u *UI) SmallDangerButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	u.dangerIDs = append(u.dangerIDs, id)
	return u.ButtonWith(gtx, c, id, kit.ButtonDanger, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
}

func (u *UI) WarningTriangle(gtx layout.Context, size int) layout.Dimensions {
	return kit.WarningTriangle(gtx, size)
}

func (u *UI) layoutSettingsModal(gtx layout.Context) {
	u.WithProposal(func() { u.layoutSettingsModalIn(gtx) })
}

func (u *UI) layoutSettingsModalIn(gtx layout.Context) {
	w := &u.Settings.Win
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &w.Hands, Kinds: pointer.Press}); !ok {
			break
		}
		w.HandsAt = gtx.Now
	}
	macro := op.Record(gtx.Ops)
	size := gtx.Constraints.Max
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	free := image.Rectangle{Max: size}
	if col, ok := u.besideColumn(gtx); ok {
		free = image.Rect(0, 0, col.Min.X, size.Y)
		if col.Min.X == 0 {
			free = image.Rect(col.Max.X, 0, size.X, size.Y)
		}
		over := op.Offset(free.Min).Push(gtx.Ops)
		u.scrim(gtx, free.Size())
		over.Pop()
		top := op.Offset(image.Pt(col.Min.X, 0)).Push(gtx.Ops)
		u.scrim(gtx, image.Pt(col.Dx(), col.Min.Y))
		top.Pop()
	} else {
		u.scrim(gtx, size)
	}
	win := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: free.Size()}
	d := u.TabScoped(g, "settings", func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, 6, u.Area("dialog:settings", u.LayoutSettingsDialog))
	})
	drawn := win.Stop()
	at := u.PlaceSettings(gtx, free, d.Size)
	st := op.Offset(at).Push(gtx.Ops)
	hands := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &w.Hands)
	drawn.Add(gtx.Ops)
	hands.Pop()
	st.Pop()
	u.Settings.Win.ShownAt = image.Rectangle{Min: at, Max: at.Add(d.Size)}
	stack.Pop()
	call := macro.Stop()
	if !u.SettingsOpen() && u.dialog.kind == uiview.DialogNone {
		return
	}
	kit.Defer(gtx, call)
	if u.dialog.kind == uiview.DialogSettings {
		u.LayoutCapture(gtx)
	}
	u.LayoutIconPicker(gtx)
}

func (u *UI) dialogAsAlert(gtx layout.Context, d *dialogState, full int) layout.Dimensions {
	title := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIBold, asksheet.AlertTitleSize(), theme.Text, d.title())
		l.MaxLines = 0
		return l.Layout(gtx)
	}
	mark := func(side unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(side)
			if asksheet.HeadIcon == nil || !asksheet.HeadIcon(gtx, &asksheet.Ask{Title: d.title()}, px) {
				return layout.Dimensions{}
			}
			return layout.Dimensions{Size: image.Pt(px, px)}
		}
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 20, Left: 20, Right: 20, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dims := mark(32)(gtx)
					if dims.Size.X == 0 {
						return dims
					}
					dims.Size.X += gtx.Dp(12)
					return dims
				}),
				layout.Flexed(1, title),
			)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			foot := d.footH
			if foot == 0 {
				foot = gtx.Dp(dialogFootGuess)
			}
			gtx.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-foot)
			return layout.Inset{Left: 20, Right: 20, Bottom: 16}.Layout(gtx, u.dialogBody)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = full
			dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(theme.Mix(theme.Popup, theme.Text, 0.12))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 16}.Layout(gtx, u.dialogButtons)
				}),
			)
			if dims.Size.Y != d.footH {
				d.footH = dims.Size.Y
				u.WakeAt(gtx.Now)
			}
			return dims
		}),
	)
}
