package ui

import (
	"image"
	"strings"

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

	"github.com/ThreeDotsLabs/bento/internal/analytics"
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
	project       projectPick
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
	bodyList      widget.List
	focused       bool
	deleteBranch  widget.Bool
	sheet         asksheet.Sheet
	ticks         []widget.Bool
	ticksSet      []bool
	okMore        widget.Clickable
	okMenu        menus.Menu
	pickOther     bool
	choice        int
	choices       []widget.Clickable
	segs          map[string][]widget.Clickable
	rowLinks      map[string]*widget.Clickable
	unfolded      map[string]bool
	readBars      map[string]*readBar
	time          int
	times         []widget.Clickable
	link          widget.Clickable
	more          widget.Clickable
	details       bool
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
	mark          markForm
	move          settingsview.MoveSpec
	push          shipview.PushDialog
	mc            moveForm
	heading       string
}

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
		u.newSpaceSheet()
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
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	wt := sp.Worktrees[0]
	if active, ok := u.state.ActiveWorktree(); ok && u.state.ActiveSpaceID == sp.ID {
		wt = active
	}
	u.openTaskField(windowview.NewTabPlace{Sp: sp, Wt: wt}, nil)
	if f := u.popup.task; f != nil {
		u.firstWindow(f, sp)
		if base != "" {
			f.base.SetText(base)
		}
	}
}

func (u *UI) OpenNewWorktree(spaceID core.ID) {
	if sp, ok := u.state.Space(spaceID); ok && !sp.NoGit {
		u.CountAction(keymap.NewWorktree, analytics.Click)
	}
	u.openNewWorktree(spaceID)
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
	if u.backToNewSpace() {
		return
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

func (u *UI) backToNewSpace() bool {
	n := len(u.stacked)
	if n == 0 || !u.dialog.isDraft() || u.dialog.kind != uiview.DialogSpaceSettings || u.stacked[n-1].d != u.dialog {
		return false
	}
	u.FlushSettings()
	u.stacked = u.stacked[:n-1]
	u.dialog.kind, u.dialog.target, u.dialog.focused = uiview.DialogNewSpace, "", false
	u.askRefocus()
	return true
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
	return d.base.CloseCombo() || d.agent.Dir.CloseCombo() || d.pr.Base.CloseCombo() || d.pr.Reviewers.CloseCombo() || d.ni.closeChoosing()
}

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
		d.off = u.projectAddWhy(d) != ""
	}
	targets := u.greyedOKStop(d, u.confirmRowStops(d, d.focusTargets()))
	var filters []event.Filter
	if d.kind != uiview.DialogSpaceSettings && !d.prWindowed() && d.kind != uiview.DialogNewSpace {
		filters = append(filters, key.Filter{Name: key.NameTab, Optional: key.ModShift})
	}
	for _, t := range targets {
		filters = append(filters, key.Filter{Focus: t, Name: key.NameEscape})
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
			d.pick.p.wants = true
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
	if d.kind == uiview.DialogNewSpace {
		u.projectListKeys(gtx, d)
		if u.dialog != d {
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

func (d *dialogState) dialogBox() asksheet.Box {
	b := asksheet.Box{ID: "dialog:" + d.id(), Width: theme.DialogWidth, Place: asksheet.Centred, Tag: &d.tag}
	switch d.kind {
	case uiview.DialogMark:
		b.Width = markDialogWidth
	case uiview.DialogSandboxPlan, uiview.DialogMCPCalls, uiview.DialogSandboxCompare:
		b.Width = shownOnlyWidth
	case uiview.DialogNewSpace:
		b.Width, b.Place = settingsview.NewSpaceWidth, asksheet.HeldByTop
	case uiview.DialogPush:
		b.Width = shipview.PushDialogWidth
	case uiview.DialogMoveChanges:
		b.Width = moveDialogWidth
	case uiview.DialogNewIssue:
		b.Width = newIssueWidth
	}
	return b
}

const shownOnlyWidth unit.Dp = 860

func (u *UI) layoutDialogCentred(gtx layout.Context, d *dialogState) layout.Dimensions {
	if d.prWindowed() {
		return layout.Center.Layout(gtx, u.CreatePRWindow)
	}
	a := asksheet.Ask{ID: "dialog:" + d.id(), Title: u.dialogTitle(d), Body: u.dialogBody, Answers: u.dialogButtons}
	if !d.hasBody() {
		a.Body = nil
	}
	a.Fact, a.Words = u.dialogSays(d)
	if d.kind == uiview.DialogPush {
		a.Band = u.PushVerdict()
	}
	return u.layoutBox(gtx, d.dialogBox(), &d.sheet, &a)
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
		grey = u.projectAddWhy(d) != ""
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

const newSpaceKeepsChanges = "Keeps what you changed in More Options"

func (d *dialogState) focusTargets() []event.Tag {
	switch d.kind {
	case uiview.DialogNewSpace:
		return []event.Tag{&d.path, &d.name, &d.cancel, &d.ok}
	case uiview.DialogMoveChanges:
		mc := &d.mc
		var targets []event.Tag
		if mc.into {
			if c := mc.picks[mc.target]; c != nil {
				targets = append(targets, c)
			}
		} else {
			targets = append(targets, &d.name, &d.base.Ed, &mc.agent)
		}
		return append(targets, &mc.filter, &mc.all, &mc.none, &mc.asCommit, &mc.treeKeys, &d.cancel, &d.ok)
	case uiview.DialogAddRemote:
		return []event.Tag{&d.name, &d.path, &d.cancel, &d.ok}
	case uiview.DialogRunWorkflow:
		return append(d.rw.targets(), &d.cancel, &d.ok)
	case uiview.DialogNewIssue:
		return append(d.ni.targets(), &d.cancel, &d.ok)
	case uiview.DialogPicker:
		return []event.Tag{d.pick.p.tag(), &d.cancel, &d.ok}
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
		if len(d.confirm.Details) > 0 && d.confirm.Link == "" {
			targets = append(targets, &d.more)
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

func (u *UI) dialogTitle(d *dialogState) string {
	switch d.kind {
	case uiview.DialogNewSpace:
		return "New Space"
	case uiview.DialogSpaceSettings:
		return "Space Settings"
	case uiview.DialogConfirm:
		return d.confirm.Title
	case uiview.DialogCreatePR:
		if d.words.Site != "" {
			return "Create " + strings.ToLower(d.words.PRTitle)
		}
		return "Create pull request"
	case uiview.DialogGitHubLogin:
		return "Sign in to GitHub"
	case uiview.DialogMark:
		return d.mark.title()
	case uiview.DialogSandboxPlan:
		return u.SandboxPlanTitle(d.target)
	case uiview.DialogMCPCalls:
		return d.heading
	case uiview.DialogSandboxCompare:
		return "Compare sandboxes"
	case uiview.DialogSandboxMove:
		return d.move.Title()
	case uiview.DialogPush:
		return u.PushTitle()
	case uiview.DialogMoveChanges:
		return u.moveTitle(d)
	case uiview.DialogAddRemote:
		return "Add remote"
	case uiview.DialogRunWorkflow:
		return "Run workflow"
	case uiview.DialogNewIssue:
		return "New issue in " + d.ni.repo
	case uiview.DialogPicker:
		return pickerTitle(d.pick)
	}
	return ""
}

func (u *UI) dialogBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	switch d.kind {
	case uiview.DialogNewSpace:
		return u.newSpaceBody(gtx, d)
	case uiview.DialogConfirm:
		var children []layout.FlexChild
		if d.confirm.Quoted != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quoteBox(gtx, "confirm:quote", d.confirm.Quote, d.confirm.Quoted, theme.TextDim)
			}), kit.Vspace(10))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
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
		return u.issuePickerBody(gtx, d.pick.p, true)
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
	cancel := asksheet.Button{Click: &d.cancel, ID: "btn:cancel", Label: "Cancel", Chord: keymap.Spell("Esc")}
	ok := asksheet.Button{Click: &d.ok, ID: "btn:ok", Label: "Create", Kind: kit.ButtonPrimary, Chord: keymap.Spell("↩")}
	beside := ""
	var left layout.Widget
	switch d.kind {
	case uiview.DialogPush:
		return u.PushDialogButtons(gtx)
	case uiview.DialogConfirm:
		ok.Label = d.confirm.Action
		if d.confirm.Warns() {
			ok.Kind = kit.ButtonDanger
		}
	case uiview.DialogNewSpace:
		beside, ok.Off = u.projectAddBeside(d), uiview.UpperFirst(u.projectAddWhy(d))
		if beside == "" && !settingsview.DraftMore(d) && settingsview.DraftChanged(d) {
			beside = newSpaceKeepsChanges
		}
		ok.Label = u.projectAddLabel(d)
		if beside == ok.Label {
			beside = ""
		}
		left = func(gtx layout.Context) layout.Dimensions { return u.NewSpaceFootLinks(gtx, d) }
	case uiview.DialogMark:
		ok.Label = u.markOKLabel(&d.mark)
		left = u.boxAnswer(asksheet.Button{Click: &d.mark.patterns, ID: "mark:patterns", Label: "Review Patterns…"})
		if !d.mark.ready() {
			ok.Off = d.mark.notReadyWhy()
		}
	case uiview.DialogMoveChanges:
		ok.Label = u.moveOKLabel(d)
		if d.mc.into {
			ok.Chord = ""
		}
		if !u.moveReady(d) {
			ok.Off = u.moveNotReadyWhy(d)
		}
	case uiview.DialogRunWorkflow:
		ok.Label, ok.Busy = "Run Workflow", d.rw.run.Active
		ok.Off = u.runWorkflowWhy(d.rw)
	case uiview.DialogNewIssue:
		ok.Label, ok.Busy, ok.Chord = "Open Issue", d.ni.run.Active, keymap.Spell("⌘↩")
		ok.Off = uiview.UpperFirst(newIssueWhy(d.ni))
	case uiview.DialogPicker:
		ok.Label, ok.Chord = "Apply", ""
	case uiview.DialogAddRemote:
		ok.Label = "Add Remote"
		why, field := u.addRemoteWhy(d)
		ok.Off = why
		if field == "" {
			beside = sentenceOf(why)
			ok.Off = beside
		}
	case uiview.DialogSandboxPlan, uiview.DialogMCPCalls, uiview.DialogSandboxCompare, uiview.DialogCreatePR:
		switch d.kind {
		case uiview.DialogSandboxPlan:
			left = u.SandboxPlanCopy
		case uiview.DialogMCPCalls:
			left = u.McpCallsCopy
		}
		return asksheet.FootRow(gtx, left, u.FootRoom(d.footPlace()),
			u.boxAnswer(asksheet.Button{Click: &d.ok, ID: "btn:ok", Label: "Close", Chord: cancel.Chord}))
	case uiview.DialogGitHubLogin:
		ok.Label, ok.Chord = "Copy Code and Open GitHub", ""
		if u.pulls != nil && u.pulls.GitHubAuth().Device == nil {
			ok.Label = "Try Again"
		}
	}
	var other layout.Widget
	if d.kind == uiview.DialogConfirm && d.confirm.Other != "" {
		other = u.boxAnswer(asksheet.Button{Click: &d.other, ID: "btn:other", Label: d.confirm.Other})
		if d.confirm.OtherApart {
			left, other = other, nil
		}
	}
	words := u.FootRoom(d.footPlace())
	if beside != "" {
		words = u.Area("dialog:why", u.NoteColour(beside, theme.TextDim))
	}
	return asksheet.FootRow(gtx, left, words, u.boxAnswer(cancel), other, u.boxAnswer(ok))
}

func (u *UI) dialogSays(d *dialogState) (string, layout.Widget) {
	switch d.kind {
	case uiview.DialogConfirm:
		return d.confirm.Message, nil
	case uiview.DialogPush:
		return "push", u.PushTarget
	case uiview.DialogMoveChanges:
		return u.moveSays(d), nil
	case uiview.DialogMark:
		return u.markSays(&d.mark), nil
	case uiview.DialogMCPCalls:
		return u.McpCallsSays(), nil
	case uiview.DialogSandboxPlan:
		return u.SandboxPlanSays(d.target), nil
	case uiview.DialogNewIssue:
		return "It opens on " + u.WordsOf(d.ni.wt).Site + " as you.", nil
	}
	return "", nil
}

func (d *dialogState) hasBody() bool {
	return d.kind != uiview.DialogConfirm || len(d.confirm.List) > 0 || d.confirm.Quoted != ""
}

func (u *UI) submitDialog() {
	d := u.dialog
	switch d.kind {
	case uiview.DialogPush:
		u.SubmitPush()
		return
	case uiview.DialogNewSpace:
		u.projectAdd(d)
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
	return u.FieldFor(id, label, ed, hint, kit.FieldCode)
}

func (u *UI) FieldFor(id, label string, ed *widget.Editor, hint string, holds kit.FieldText) layout.Widget {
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
				return u.InputBox(gtx, border, u.fieldEditor(id, ed, hint, theme.TextSize, holds))
			}),
		)
	}
}

func (u *UI) RowField(id string, ed *widget.Editor, hint string, holds kit.FieldText) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		if gtx.Source.Focused(ed) {
			border = theme.Accent
		}
		return u.rowFieldFrame(gtx, border, u.fieldEditor(id, ed, hint, theme.TextSizeMono, holds))
	}
}

func (u *UI) fieldEditor(id string, ed *widget.Editor, hint string, size unit.Sp, holds kit.FieldText) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, hint)
		es.TextSize = size
		es.Color = theme.Text
		es.HintColor = theme.TextFaint
		es.SelectionColor = theme.TextSelection
		return u.Area(id, u.FieldEditor(es, holds))(gtx)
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

func (u *UI) FailMark(gtx layout.Context, size int) layout.Dimensions {
	return kit.FailMark(gtx, size)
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
