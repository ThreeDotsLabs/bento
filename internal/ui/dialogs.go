package ui

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type dialogKind int

const (
	dialogNone dialogKind = iota
	dialogNewSpace
	dialogSpaceSettings
	dialogConfirm
	dialogSettings
	dialogCreatePR
	dialogGitHubLogin
	dialogMark
	dialogSandboxPlan
	dialogSandboxMove
	dialogPush
	dialogMoveChanges
	dialogMCPCalls
)

type dialogState struct {
	kind    dialogKind
	target  core.ID
	confirm confirmSpec

	name      widget.Editor
	path      widget.Editor
	agent     agentForm
	agentList widget.List
	draft     *newSpaceDraft
	off       bool
	base      combo

	ok            widget.Clickable
	cancel        widget.Clickable
	apply         widget.Clickable
	other         widget.Clickable
	tag           int
	footH         int
	bodyList      widget.List
	focused       bool
	force         widget.Bool
	deleteBranch  widget.Bool
	remember      widget.Bool
	dontAsk       widget.Bool
	checkedPath   string
	repo          worktree.Repo
	repoErr       string
	pr            prDialog
	spaceTab      spaceTab
	review        spaceReviewForm
	sandbox       sandboxForm
	sandboxList   widget.List
	mcp           spaceMCPForm
	github        spaceGitHubForm
	agentTools    widget.Bool
	agentToolsWas bool
	worktrees     worktreesForm
	saveFor       saveForChoice
	spaceMenu     menu
	spaceTitle    widget.Clickable
	unsaved       bool
	planText      string
	copyPlan      widget.Clickable
	mark          markForm
	move          moveSpec
	push          pushDialog
	mc            moveForm
	heading       string
}

type confirmSpec struct {
	title         string
	message       string
	action        string
	cmd           core.Command
	after         core.Command
	worktree      bool
	branch        bool
	note          func(force bool) string
	aside         string
	also          []core.Command
	do            func()
	dontAsk       func()
	list          []confirmRow
	safe          bool
	plain         bool
	other         string
	otherDo       func()
	otherApart    bool
	wide          bool
	quote, quoted string
	afterClose    func()
}

const confirmWideWidth unit.Dp = 600

func (c confirmSpec) warns() bool { return !c.safe && !c.plain }

func (d *dialogState) destructive() bool {
	return d.kind == dialogConfirm && !d.confirm.safe || d.kind == dialogSandboxMove && d.move.stop
}

func (u *UI) sandboxRuns(t core.SandboxType) bool {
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

func (u *UI) openNewWorktreeFrom(spaceID core.ID, base string) {
	sp, ok := u.state.Space(spaceID)
	if !ok || sp.NoGit || len(sp.Worktrees) == 0 {
		return
	}
	wt := sp.Worktrees[0]
	if active, ok := u.state.ActiveWorktree(); ok && u.state.ActiveSpaceID == sp.ID {
		wt = active
	}
	u.openTaskField(newTabPlace{sp: sp, wt: wt}, nil)
	if f := u.popup.task; f != nil && base != "" {
		f.base.setText(base)
	}
}

func (u *UI) openConfirm(spec confirmSpec) {
	u.dialog = &dialogState{kind: dialogConfirm, confirm: spec}
	if spec.worktree {
		opts := u.state.Settings.RemoveWorktree
		u.dialog.deleteBranch.Value, u.dialog.remember.Value = opts.DeleteBranch, opts.Remember
	}
}

func (u *UI) closeDialog() {
	if settingsWindow(u.dialog.kind) && !u.dialog.isDraft() {
		w := &u.settings.win
		if why := u.settingsWrong(); why != "" {
			if !w.closeAnyway && !w.leaving {
				w.closeAnyway, w.held = true, why
				return
			}
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Settings closed without a value that was wrong", Body: why + ". Nothing of it was applied.", Info: true}})
		}
		w.closeAnyway, w.held, w.leaving = false, "", false
		u.closeSettings()
	}
	if d := u.dialog; d.kind == dialogCreatePR {
		u.keepPRText(d)
	}
	if u.dialog.kind == dialogPush {
		u.sink.Push(core.ClosePushDialog{})
	}
	u.dialog = &dialogState{}
	u.refocus = true
	if n := len(u.stacked); n > 0 {
		under := u.stacked[n-1]
		u.stacked = u.stacked[:n-1]
		u.dialog = under.d
		u.dialog.focused = false
		if under.d.kind == dialogSettings {
			u.settings = under.settings
			u.settings.focused = false
		}
	}
}

type stackedDialog struct {
	d        *dialogState
	settings settingsState
}

func (u *UI) stackDialog(open func()) {
	under := stackedDialog{d: u.dialog}
	if under.d.kind == dialogSettings {
		under.settings = u.settings
	}
	n := len(u.stacked)
	u.stacked = append(u.stacked, under)
	open()
	if len(u.stacked) > n && u.stacked[n].d == under.d && u.dialog == under.d {
		u.stacked = u.stacked[:n]
	}
	if len(u.stacked) > n && settingsWindow(under.d.kind) && settingsWindow(u.dialog.kind) {
		u.stacked = u.stacked[:n]
	}
}

func (d *dialogState) closeCombos() bool {
	return d.base.closeCombo() || d.agent.dir.closeCombo() || d.pr.base.closeCombo() || d.pr.reviewers.closeCombo()
}

const dialogFootGuess = 45

func (u *UI) layoutDialog(gtx layout.Context) {
	d := u.dialog
	if d.kind == dialogNone {
		return
	}
	if d.kind == dialogSettings {
		u.layoutSettingsModal(gtx)
		return
	}
	if d.kind == dialogNewSpace {
		d.off = u.newSpaceWhy(d) != ""
	}
	targets := d.focusTargets()
	filters := []event.Filter{key.Filter{Name: key.NameTab, Optional: key.ModShift}}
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
			u.escape()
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
		if d.kind != dialogConfirm && d.kind != dialogPush && d.kind != dialogMark && !d.destructive() {
			break
		}
		filters := []event.Filter{key.FocusFilter{Target: &d.tag}, key.Filter{Focus: &d.tag, Name: key.NameReturn}}
		if d.destructive() {
			filters = filters[:1]
			for _, t := range append(d.focusTargets(), event.Tag(&d.tag)) {
				filters = append(filters, key.Filter{Focus: t, Name: key.NameReturn, Required: key.ModShortcut})
			}
		}
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.submitDialog()
			if u.dialog.kind == dialogNone {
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
		case dialogConfirm:
			if !d.destructive() {
				gtx.Execute(key.FocusCmd{Tag: &d.tag})
			}
		case dialogGitHubLogin, dialogPush:
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
		case dialogMark:
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
			if c := d.mark.choices[d.mark.choice]; c.custom {
				gtx.Execute(key.FocusCmd{Tag: &d.mark.custom})
			}
		case dialogSpaceSettings:
			gtx.Execute(key.FocusCmd{Tag: &d.agent.cmd})
		case dialogSandboxMove:
		case dialogNewSpace:
			gtx.Execute(key.FocusCmd{Tag: &d.path})
		case dialogCreatePR:
			gtx.Execute(key.FocusCmd{Tag: &d.pr.title})
		default:
			gtx.Execute(key.FocusCmd{Tag: &d.name})
		}
	}
	if d.kind == dialogMark {
		submit := u.updateMark(gtx)
		if u.dialog != d {
			return
		}
		if submit {
			u.submitDialog()
			return
		}
	}
	if d.move.keep.Clicked(gtx) && d.kind == dialogSandboxMove {
		u.answerSandboxMove(false)
		return
	}
	if d.kind == dialogConfirm && d.confirm.otherDo != nil && d.other.Clicked(gtx) {
		do := d.confirm.otherDo
		u.closeDialog()
		do()
		return
	}
	if d.cancel.Clicked(gtx) {
		if d.kind == dialogGitHubLogin && u.pulls != nil {
			u.pulls.CancelLogin()
		}
		if d.kind == dialogSandboxMove {
			u.cancelSandboxMove()
			return
		}
		if !u.prStopCreate() {
			u.closeDialog()
			return
		}
	}
	if d.ok.Clicked(gtx) {
		if d.kind == dialogGitHubLogin {
			u.submitLogin(gtx)
			return
		}
		u.submitDialog()
		return
	}
	if d.kind == dialogNewSpace && u.newSpaceLinks(gtx, d) {
		return
	}
	if d.kind == dialogSpaceSettings && u.updateAgentForm(gtx, &d.agent) {
		if d.kind == dialogSpaceSettings {
			u.flushSettings()
		} else {
			u.submitDialog()
			return
		}
	}
	for _, ed := range []*widget.Editor{&d.name, &d.path, &d.pr.title} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				if d.prWindowed() {
					d.pr.titleReturn(gtx)
					continue
				}
				u.submitDialog()
				if u.dialog != d {
					return
				}
			}
		}
	}
	if d.prWindowed() && d.pr.base.update(gtx) {
		gtx.Execute(key.FocusCmd{Tag: &d.pr.title})
	}
	if !d.prWindowed() && d.base.update(gtx) {
		u.submitDialog()
		if u.dialog != d {
			return
		}
	}
	if d.prWindowed() {
		u.updatePRReviewers(gtx, &d.pr.prForm)
		if u.prCreateChord(gtx) {
			u.submitDialog()
			if u.dialog != d {
				return
			}
		}
	}
	if d.kind == dialogNone {
		return
	}
	u.pollPRDefaults()
	u.pollShipPR()
	if d.kind == dialogSpaceSettings {
		u.layoutSettingsModal(gtx)
		return
	}

	macro := op.Record(gtx.Ops)
	size := gtx.Constraints.Max
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	u.scrim(gtx, size)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if d.prWindowed() {
			return u.createPRWindow(gtx)
		}
		w := gtx.Dp(theme.DialogWidth)
		if d.kind == dialogSandboxMove {
			w = min(gtx.Dp(620), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == dialogMark {
			w = min(gtx.Dp(markDialogWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == dialogConfirm && d.confirm.wide {
			w = min(gtx.Dp(confirmWideWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == dialogSandboxPlan || d.kind == dialogMCPCalls {
			w = min(gtx.Dp(840), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == dialogNewSpace {
			w = min(gtx.Dp(newSpaceWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == dialogPush {
			w = min(gtx.Dp(pushDialogWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		if d.kind == dialogMoveChanges {
			w = min(gtx.Dp(moveDialogWidth), gtx.Constraints.Max.X-gtx.Dp(40))
		}
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		full := max(0, gtx.Constraints.Max.Y-gtx.Dp(40))
		gtx.Constraints.Max.Y = full
		return u.surface(gtx, 6, func(gtx layout.Context) layout.Dimensions {
			return labelled("dialog:"+d.id(), func(gtx layout.Context) layout.Dimensions {
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				event.Op(gtx.Ops, &d.tag)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 16, Left: 20, Right: 20, Bottom: 14}.Layout(gtx,
							u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, d.title()).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						foot := d.footH
						if foot == 0 {
							foot = gtx.Dp(dialogFootGuess)
						}
						gtx.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-foot)
						return layout.Inset{Left: 20, Right: 20, Bottom: 20}.Layout(gtx, u.dialogBody)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.Y = full
						dims := layout.Inset{Left: 20, Right: 20, Bottom: 16}.Layout(gtx, u.dialogButtons)
						if dims.Size.Y != d.footH {
							d.footH = dims.Size.Y
							u.wakeAt(gtx.Now)
						}
						return dims
					}),
				)
			})(gtx)
		})
	})
	stack.Pop()
	call := macro.Stop()
	op.Defer(gtx.Ops, call)
}

func (d *dialogState) focusTargets() []event.Tag {
	switch d.kind {
	case dialogNewSpace:
		targets := []event.Tag{&d.path, &d.name, &d.cancel}
		if !d.off {
			targets = append(targets, &d.ok)
		}
		return targets
	case dialogMoveChanges:
		return []event.Tag{&d.mc.filter, &d.name, &d.base.ed, &d.cancel, &d.ok}
	case dialogSpaceSettings:
		head := d.saveFor.targets()
		switch {
		case d.spaceTab == spaceTabReview:
			return append(head, &d.review.filter, &d.review.addGlob, &d.review.test)
		case d.inSheet():
			return []event.Tag{&d.sandbox.confirm.back, &d.sandbox.confirm.ok}
		case d.spaceTab == spaceTabSandbox, d.spaceTab == spaceTabOverview:
			return head
		case d.spaceTab == spaceTabWorktrees:
			return append(head, &d.worktrees.path)
		case d.spaceTab == spaceTabMCP && d.mcp.perms.chosen == permChosenGitHub:
			return append(d.mcp.permsKeyTargets(), d.github.targets()...)
		case d.spaceTab == spaceTabMCP:
			return append(head, d.mcp.permsKeyTargets()...)
		case d.spaceTab == spaceTabGitHub:
			return nil
		}
		return append(head, &d.agent.cmd, &d.agent.dir.ed, &d.agent.run)
	case dialogConfirm:
		if d.confirm.worktree {
			return []event.Tag{&d.force, &d.deleteBranch, &d.remember, &d.cancel, &d.ok}
		}
		if d.confirm.branch {
			return []event.Tag{&d.deleteBranch, &d.cancel, &d.ok}
		}
		if d.confirm.dontAsk != nil {
			return []event.Tag{&d.dontAsk, &d.cancel, &d.ok}
		}
		if d.confirm.other != "" {
			return []event.Tag{&d.other, &d.cancel, &d.ok}
		}
		return []event.Tag{&d.cancel, &d.ok}
	case dialogSandboxMove:
		if d.move.stop {
			return []event.Tag{&d.cancel, &d.ok}
		}
		return []event.Tag{&d.cancel, &d.move.keep, &d.ok}
	case dialogPush:
		return []event.Tag{&d.cancel, &d.push.createPR, &d.ok}
	case dialogMark:
		if c := d.mark.choices[d.mark.choice]; c.custom {
			return []event.Tag{&d.mark.custom, &d.cancel, &d.ok}
		}
		return []event.Tag{&d.cancel, &d.ok}
	}
	return d.prFocusTargets()
}

func (d *dialogState) id() string {
	switch d.kind {
	case dialogNewSpace:
		return "new-space"
	case dialogSpaceSettings:
		return "space-settings"
	case dialogConfirm:
		return "confirm"
	case dialogCreatePR:
		return "create-pr"
	case dialogGitHubLogin:
		return "github-login"
	case dialogMark:
		return "mark-files"
	case dialogSandboxPlan:
		return "sandbox-plan"
	case dialogMCPCalls:
		return "mcp-calls"
	case dialogSandboxMove:
		if d.move.stop {
			return "vm-stop"
		}
		return "sandbox-move"
	case dialogPush:
		return "push"
	case dialogMoveChanges:
		return "move-changes"
	}
	return ""
}

func (d *dialogState) title() string {
	switch d.kind {
	case dialogNewSpace:
		return "New Space"
	case dialogSpaceSettings:
		return "Space Settings"
	case dialogConfirm:
		return d.confirm.title
	case dialogCreatePR:
		return "Create Pull Request"
	case dialogGitHubLogin:
		return "Sign In to GitHub"
	case dialogMark:
		return d.mark.title()
	case dialogSandboxPlan:
		return "Sandbox Commands"
	case dialogMCPCalls:
		return d.heading
	case dialogSandboxMove:
		return d.move.title()
	case dialogPush:
		return "Push Commits"
	case dialogMoveChanges:
		if d.mc.into {
			return "Move Changes to Another Worktree"
		}
		return "Move Changes to a New Worktree"
	}
	return ""
}

func (u *UI) dialogBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	switch d.kind {
	case dialogNewSpace:
		return u.newSpaceSheet(gtx, d)
	case dialogConfirm:
		var indent unit.Dp
		if d.confirm.warns() {
			indent = 48
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				message := layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSize, theme.Text, d.confirm.message)
					l.MaxLines = 0
					return l.Layout(gtx)
				})
				if !d.confirm.warns() {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, message)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(u.area("confirm:warning", func(gtx layout.Context) layout.Dimensions {
						return u.warningTriangle(gtx, gtx.Dp(32))
					})),
					hspace(16),
					message,
				)
			}),
		}
		if d.confirm.aside != "" {
			children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, d.confirm.aside)
					l.MaxLines = 0
					return labelledBox("confirm:aside", l.Layout)(gtx)
				})
			}))
		}
		if d.confirm.quoted != "" {
			children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quoteBox(gtx, "confirm:quote", d.confirm.quote, d.confirm.quoted, theme.TextDim)
			}))
		}
		if len(d.confirm.list) > 0 {
			children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.confirmList(gtx, d.confirm.list)
				})
			}))
		}
		if d.confirm.note != nil {
			if note := d.confirm.note(d.force.Value); note != "" {
				colour := theme.CheckPending
				if d.force.Value {
					colour = theme.Danger
				}
				children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSize, colour, note)
						l.MaxLines = 0
						return labelledBox("confirm:dirty-note", l.Layout)(gtx)
					})
				}))
			}
		}
		if d.confirm.worktree {
			children = append(children,
				vspace(12),
				layout.Rigid(u.checkbox("checkbox:force", &d.force, "Force: discard uncommitted changes")),
				vspace(4),
				layout.Rigid(u.checkbox("checkbox:delete-branch", &d.deleteBranch, "Delete the branch too")),
				vspace(12),
				layout.Rigid(u.checkbox("checkbox:remember", &d.remember, "Remember these options")),
			)
		}
		if d.confirm.branch {
			children = append(children, vspace(12), layout.Rigid(u.checkbox("checkbox:delete-branch", &d.deleteBranch, "Delete the branch too")))
		}
		if d.confirm.dontAsk != nil {
			children = append(children, vspace(12), layout.Rigid(u.checkbox("checkbox:dont-ask", &d.dontAsk, "Don't ask again")))
		}
		if len(d.confirm.list) == 0 {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		return u.scrolled(gtx, &d.bodyList, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	case dialogCreatePR:
		return u.createPRBody(gtx)
	case dialogGitHubLogin:
		return u.loginBody(gtx)
	case dialogMark:
		return u.markBody(gtx)
	case dialogSandboxPlan:
		return u.sandboxPlanBody(gtx)
	case dialogMCPCalls:
		return u.mcpCallsBody(gtx)
	case dialogSandboxMove:
		return u.sandboxMoveBody(gtx)
	case dialogPush:
		return u.pushBody(gtx)
	case dialogMoveChanges:
		return u.moveBody(gtx)
	}
	return layout.Dimensions{}
}

func (u *UI) checkbox(id string, b *widget.Bool, label string) layout.Widget {
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(u.th.Theme, b, label)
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

func (u *UI) checkboxGreyed(id string, on bool, label string) layout.Widget {
	ic, state := u.th.Theme.Icon.CheckBoxUnchecked, "off"
	if on {
		ic, state = u.th.Theme.Icon.CheckBoxChecked, "on"
	}
	return u.area(id, labelledBox(id+":"+state, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(sbIcon(ic, theme.TextFaint, 16)),
			hspace(6),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextFaint, label).Layout),
		)
	}))
}

func (u *UI) checkboxOver(id string, b *widget.Bool, some bool, label string) layout.Widget {
	state := map[bool]string{true: "on", false: "off"}[b.Value]
	if some && !b.Value {
		state = "some"
	}
	return u.area(id, labelledBox(id+":"+state, func(gtx layout.Context) layout.Dimensions {
		th := *u.th.Theme
		if state == "some" {
			th.Icon.CheckBoxUnchecked = u.icons.mixed
		}
		cb := material.CheckBox(&th, b, label)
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

func (u *UI) radio(id string, e *widget.Enum, key, label string) layout.Widget {
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(e.Value == key).Add(gtx.Ops)
		rb := material.RadioButton(u.th.Theme, e, key, label)
		rb.Color = theme.Text
		rb.IconColor = theme.TextDim
		if e.Value == key {
			rb.IconColor = theme.Accent
		}
		rb.TextSize = theme.TextSize
		rb.Font = theme.FontUI
		return rb.Layout(gtx)
	})
}

func expandHomeUI(home, p string) string {
	if home != "" && (p == "~" || strings.HasPrefix(p, "~/")) {
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

func (u *UI) dialogButtons(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	if d.kind == dialogPush {
		return u.pushDialogButtons(gtx)
	}
	okLabel, danger := "Create", false
	off, why := false, ""
	switch d.kind {
	case dialogConfirm:
		okLabel, danger = d.confirm.action, d.confirm.warns()
	case dialogNewSpace:
		why = u.newSpaceWhy(d)
		off = why != ""
		if name := u.newSpaceName(d); name != "" {
			okLabel = "Create " + name
		}
	case dialogMark:
		okLabel = u.markOKLabel(&d.mark)
	case dialogMoveChanges:
		okLabel = u.moveOKLabel(d)
	case dialogSandboxPlan, dialogMCPCalls:
		okLabel = "Close"
	case dialogSandboxMove:
		okLabel = "Restart Them in " + d.move.to.Name()
		if d.move.stop {
			okLabel, danger = "Stop the VM", true
		}
	case dialogCreatePR:
		okLabel = "Close"
	case dialogGitHubLogin:
		okLabel = "Copy Code and Open GitHub"
		if u.pulls != nil && u.pulls.GitHubAuth().Device == nil {
			okLabel = "Try Again"
		}
	}
	apart := d.kind == dialogConfirm && d.confirm.other != "" && d.confirm.otherApart
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind == dialogNewSpace {
				return u.newSpaceFootLinks(gtx, d)
			}
			if !apart {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &d.other, "btn:other", d.confirm.other, false)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill := func(dims layout.Dimensions) layout.Dimensions {
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}
			if why != "" {
				return fill(layout.Inset{Right: theme.Pad}.Layout(gtx, u.area("dialog:why", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why).Layout)))
			}
			if !d.destructive() {
				return fill(layout.Dimensions{})
			}
			hint := "↩ Cancel · " + keymap.Chord{Mods: key.ModShortcut, Name: key.NameReturn}.String() + " " + okLabel
			return fill(u.area("dialog:keys", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)(gtx))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind != dialogConfirm || d.confirm.other == "" || apart {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &d.other, "btn:other", d.confirm.other, false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind == dialogMCPCalls {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &d.cancel, "btn:cancel", "Cancel", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.kind == dialogSandboxMove && !d.move.stop {
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &d.move.keep, "btn:keep-running", "Keep Them Running", false)
				})
			}
			return layout.Dimensions{}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if danger {
				return u.dangerButton(gtx, &d.ok, "btn:ok", okLabel)
			}
			if off {
				return u.disabledButton(gtx, "btn:ok", okLabel, upperFirst(why))
			}
			if d.kind == dialogMark && !d.mark.ready() {
				return u.disabledButton(gtx, "btn:ok", okLabel, d.mark.notReadyWhy())
			}
			if d.kind == dialogMoveChanges && !u.moveReady(d) {
				return u.disabledButton(gtx, "btn:ok", okLabel, u.moveNotReadyWhy(d))
			}
			return u.button(gtx, &d.ok, "btn:ok", okLabel, true)
		}),
	)
}

func (u *UI) submitDialog() {
	d := u.dialog
	switch d.kind {
	case dialogPush:
		u.submitPush()
		return
	case dialogNewSpace:
		u.createDraft(d)
		return
	case dialogSpaceSettings:
		u.flushSettings()
		return
	case dialogSandboxMove:
		u.answerSandboxMove(true)
		return
	case dialogCreatePR:
		if !u.submitCreatePR() {
			return
		}
	case dialogGitHubLogin:
		return
	case dialogMark:
		if !u.submitMark() {
			return
		}
	case dialogMoveChanges:
		if !u.submitMove() {
			return
		}
	case dialogConfirm:
		if d.confirm.dontAsk != nil && d.dontAsk.Value {
			d.confirm.dontAsk()
		}
		if d.confirm.do != nil {
			d.confirm.do()
		}
		for _, cmd := range append([]core.Command{d.confirm.cmd}, d.confirm.also...) {
			if cmd == nil {
				continue
			}
			if rm, ok := cmd.(core.RemoveWorktree); ok && d.confirm.worktree {
				rm.Force, rm.DeleteBranch, rm.Remember = d.force.Value, d.deleteBranch.Value, d.remember.Value
				cmd = rm
			} else if ok && d.confirm.branch {
				rm.DeleteBranch = d.deleteBranch.Value
				cmd = rm
			}
			u.sink.Push(cmd)
		}
		if d.confirm.after != nil {
			u.sink.Push(d.confirm.after)
		}
	}
	u.closeDialog()
	if d.kind == dialogConfirm && d.confirm.afterClose != nil {
		d.confirm.afterClose()
	}
}

func (u *UI) spaceFormsChanged(d *dialogState) bool {
	sp, ok := u.state.Space(d.target)
	if !ok {
		return false
	}
	d.followSaveFor()
	return d.agent.changed() || d.agent.accountChanged() || len(d.review.commands(sp.ID)) > 0 ||
		len(d.sandbox.commands(sp.ID)) > 0 || len(d.worktrees.commands(sp.Path)) > 0 ||
		len(d.mcp.commands(u.state, sp, d.saveFor.project)) > 0 || len(d.github.commands(sp.ID)) > 0 ||
		d.agentTools.Value != d.agentToolsWas
}

func (u *UI) saveSpaceForms(d *dialogState, stay bool) bool {
	f := &d.agent
	d.followSaveFor()
	if !d.sandbox.ready() {
		return false
	}
	if !f.valid() {
		return false
	}
	sp, ok := u.state.Space(d.target)
	if !ok {
		return true
	}
	cmds := u.spaceFormCommands(d)
	if m, ask := u.strandedMove(sp, d.sandbox.sb, cmds); ask {
		u.askSandboxMove(m, d, stay)
		return false
	}
	for _, c := range cmds {
		u.sink.Push(c)
	}
	if !d.isDraft() {
		d.mcp.saved()
	}
	deepCopy(d.sandbox.sb, &d.sandbox.loaded)
	d.sandbox.grants = nil
	d.agent.settle()
	d.review.settle()
	d.worktrees.loaded = d.worktrees.value()
	d.github.loaded = cloneGrantRows(d.github.rows)
	d.agentToolsWas = d.agentTools.Value
	d.unsaved = false
	return true
}

func (u *UI) spaceFormCommands(d *dialogState) []core.Command {
	f := &d.agent
	d.followSaveFor()
	sp, ok := u.state.Space(d.target)
	if !ok {
		return nil
	}
	var cmds []core.Command
	if f.changed() {
		cmds = append(cmds, f.save(sp.Path))
	}
	if f.accountChanged() {
		cmds = append(cmds, f.accountCommand(u))
	}
	if f.spaceID != "" && f.runChanged() {
		cmds = append(cmds, f.runCommand())
	}
	cmds = append(cmds, d.review.commands(sp.ID)...)
	cmds = append(cmds, d.sandbox.commands(sp.ID)...)
	cmds = append(cmds, d.worktrees.commands(sp.Path)...)
	cmds = append(cmds, d.mcp.commands(u.state, sp, d.saveFor.project)...)
	cmds = append(cmds, d.github.commands(sp.ID)...)
	if d.agentTools.Value != d.agentToolsWas {
		cmds = append(cmds, core.SetSpaceAgentTools{SpaceID: sp.ID, Off: !d.agentTools.Value})
	}
	return cmds
}

func (u *UI) field(id, label string, ed *widget.Editor, hint string, readOnly bool) layout.Widget {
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
				return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout(gtx)
			}),
			vspace(gap),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				focused := gtx.Source.Focused(ed)
				border, fill := theme.BorderLight, theme.Bg
				if focused {
					border = theme.Accent
				}
				if readOnly {
					fill = theme.SurfaceRaised
				}
				return u.inputBox(gtx, border, fill, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.editor(ed, hint)
					es.Font = theme.FontMono
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.area(id, es.Layout)(gtx)
				})
			}),
		)
	}
}

func (u *UI) inputBox(gtx layout.Context, border, fill colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(28)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			fillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Dp(theme.Radius))
			u.strokes.rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: 8, Right: 8}.Layout(gtx, content)
			})
		},
	)
}

func (u *UI) surface(gtx layout.Context, radius int, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			for i := 1; i <= 4; i++ {
				sr := r.Add(image.Pt(0, 4*i)).Inset(-2 * i)
				fillRoundRectAt(gtx, sr, theme.Shadow, radius+i)
			}
			rr := clip.RRect{Rect: r, SE: radius, SW: radius, NE: radius, NW: radius}
			fillRoundRectAt(gtx, r, theme.Popup, radius)
			u.strokes.rrect(gtx, rr.Rect, radius, 1, theme.BorderLight)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		content,
	)
}

func (u *UI) scrim(gtx layout.Context, size image.Point) {
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	u.area("dialog:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	})(gtx)
}

func (u *UI) dangerButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	u.dangerIDs = append(u.dangerIDs, id)
	return u.buttonWith(gtx, c, id, buttonDanger, buttonRegular, u.buttonLabel(buttonRegular, label))
}

func (u *UI) warningTriangle(gtx layout.Context, size int) layout.Dimensions {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32Pt(size/2, 2))
	p.LineTo(f32Pt(size-2, size-3))
	p.LineTo(f32Pt(2, size-3))
	p.Close()
	paint.FillShape(gtx.Ops, theme.Danger, clip.Outline{Path: p.End()}.Op())
	bar := image.Rect(size/2-1, size/3, size/2+1, size*2/3)
	fillRectAt(gtx, bar, theme.TextOnAccent)
	fillRectAt(gtx, image.Rect(size/2-1, size*2/3+3, size/2+1, size*2/3+5), theme.TextOnAccent)
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (u *UI) layoutSettingsModal(gtx layout.Context) {
	u.withProposal(func() { u.layoutSettingsModalIn(gtx) })
}

func (u *UI) layoutSettingsModalIn(gtx layout.Context) {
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
	at := op.Offset(free.Min).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(free.Size())
	dims := layout.Center.Layout(g, func(gtx layout.Context) layout.Dimensions {
		d := u.surface(gtx, 6, u.area("dialog:settings", u.layoutSettingsDialog))
		u.settings.win.shownAt = image.Rectangle{Max: d.Size}
		return d
	})
	at.Pop()
	u.settings.win.shownAt = u.settings.win.shownAt.Add(free.Min).Add(image.Pt((dims.Size.X-u.settings.win.shownAt.Dx())/2, (dims.Size.Y-u.settings.win.shownAt.Dy())/2))
	stack.Pop()
	call := macro.Stop()
	if !u.settingsOpen() && u.dialog.kind == dialogNone {
		return
	}
	op.Defer(gtx.Ops, call)
	if u.dialog.kind == dialogSettings {
		u.layoutCapture(gtx)
	}
}
