package ui

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type startCancelled struct {
	foot        string
	draft       string
	draftImages []core.PromptImage
	draftAt     time.Time
	useDraft    widget.Clickable
}

func (u *UI) StartOutShown(pane core.ID) bool {
	_, _, p, ok := u.state.Pane(pane)
	return ok && p.StartedFrom != nil && u.state.CancelStartRefused(pane) == ""
}

func (u *UI) CancelStartSheet(pane core.ID) {
	if why := u.state.CancelStartRefused(pane); why != "" {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: uiview.UpperFirst(why)}})
		return
	}
	_, _, p, _ := u.state.Pane(pane)
	if p.StartedFrom == nil {
		u.sink.Push(core.CancelStart{PaneID: pane, By: ""})
		return
	}
	req := *p.StartedFrom
	foot := u.state.CancelledFootWords(pane)
	u.sink.Push(core.CancelStart{PaneID: pane, By: ""})
	u.sheetAgain.waiting = append(u.sheetAgain.waiting, waitingSheet{key: sheetAgainKey(req.SpaceID, req.Branch), branch: req.Branch, start: &req, foot: foot})
	u.pollSheetAgain()
}

func (u *UI) openCancelledSheet(w waitingSheet) {
	r := *w.start
	u.openSheetOf(r.SpaceID, "")
	f := u.popup.task
	if f == nil {
		return
	}
	sp, _ := u.state.Space(r.SpaceID)
	u.fillFromStart(f, sp, r)
	u.cancelledOn(f, sp, r, w.foot)
	f.given.on = true
}

func (u *UI) fillFromStart(f *taskField, sp core.Space, r core.NewWorktree) {
	if r.Agent != "" {
		u.taskPickAgent(f, sp, r.Agent)
	}
	f.text.SetText(r.Prompt)
	f.images.reset(r.Images)
	f.text.SetCaret(f.text.Len(), f.text.Len())
	f.branch.SetText(r.Branch)
	f.edited = true
	f.again, f.draft = true, ""
	if !r.FromDefault && r.Base != "" {
		f.base.SetText(r.Base)
	}
	if r.Model != "" {
		f.setModel(r.Model)
	}
	if r.Effort != "" {
		f.effort = r.Effort
	}
	f.remEnv, f.placePicked = r.RemEnv, true
	if r.Sandbox != nil {
		f.sandbox = *r.Sandbox
	} else if !u.state.PlaceIn(r.RemEnv).SandboxIsAContainer() {
		f.sandbox = sp.Sandbox.Type
	}
	if r.Account != "" {
		f.account = r.Account
	}
	switch {
	case r.Unlimited:
		f.budget = core.BudgetParamUnlimited
	case r.Budget > 0:
		f.budget = strconv.Itoa(r.Budget)
	}
}

func (u *UI) forgetCancelledStart(f *taskField) {
	if f.cancelled == nil {
		return
	}
	f.cancelled = nil
	u.sink.Push(core.ForgetCancelledStart{SpaceID: f.space})
}

func (u *UI) taskCancelledDraftLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := f.cancelled
		if c == nil || c.draft == "" {
			return layout.Dimensions{}
		}
		if c.useDraft.Clicked(gtx) {
			text, images := f.text.Text(), f.images.images
			f.text.SetText(c.draft)
			f.images.reset(c.draftImages)
			f.text.SetCaret(f.text.Len(), f.text.Len())
			c.draft, c.draftImages = "", nil
			f.again = false
			u.sink.Push(core.SetTaskDraft{SpaceID: f.space, Text: text, Images: images})
			f.draft = text
			return layout.Dimensions{}
		}
		words := "Space draft"
		if sp, ok := u.state.Space(f.space); ok {
			words = sp.Name + "'s draft"
		}
		if !c.draftAt.IsZero() {
			words += " from " + c.draftAt.Local().Format("15:04")
		}
		return layout.Inset{Bottom: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words+" · ")
					return kit.LabelledBox("task-cancelled-draft", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &c.useDraft, "task-cancelled-use-draft", "Use It")
				}),
			)
		})
	}
}

func (u *UI) taskCancelledFootLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if f.cancelled == nil || f.cancelled.foot == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.cancelled.foot)
			l.MaxLines = 2
			return kit.LabelledBox("task-cancelled-foot", l.Layout)(gtx)
		})
	}
}

func (u *UI) StartMoveItems(pane core.ID) []menus.MenuItem {
	sp, _, _, ok := u.state.Pane(pane)
	if !ok {
		return nil
	}
	row := func(id, label, line string, remEnv core.ID, sandbox *core.SandboxType) menus.MenuItem {
		it := menus.MenuItem{Id: id, Label: label, Line: line}
		if why := u.state.MoveStartRefused(pane, remEnv, sandbox, u.now); why != "" {
			if line != "" {
				why = line + " · " + why
			}
			it.Disabled, it.Line = true, uiview.UpperFirst(why)
			return it
		}
		if line != "" {
			it.Line = uiview.UpperFirst(line)
		}
		it.Action = func() { u.sink.Push(core.MoveStart{PaneID: pane, RemEnv: remEnv, Sandbox: sandbox, By: ""}) }
		return it
	}
	items := []menus.MenuItem{row("start-move:", "This Mac", sandboxWords(sp), "", nil)}
	for _, t := range core.SandboxTypes {
		if t == sp.Sandbox.Type || !u.SandboxTypeOffered(t, sp.Sandbox.Type) {
			continue
		}
		pick := t
		items = append(items, row("start-move-sandbox:"+t.Key(), "This Mac · "+t.Name(), "", "", &pick))
	}
	for _, h := range u.state.Settings.RemEnvs {
		items = append(items, row("start-move:"+string(h.ID), h.Name, "", h.ID, nil))
	}
	return items
}

func (u *UI) startMovedUndoNotice(now time.Time) (core.Notice, bool) {
	var best *core.Pane
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			for k := range wt.Tabs {
				tab := &wt.Tabs[k]
				for l := range tab.Panes {
					p := &tab.Panes[l]
					if p.StartMoved == nil || now.Sub(p.StartMoved.At) >= core.StartMovedFor {
						continue
					}
					if best == nil || p.StartMoved.At.After(best.StartMoved.At) {
						best = p
					}
				}
			}
		}
	}
	if best == nil {
		return core.Notice{}, false
	}
	m := best.StartMoved
	return core.Notice{ID: core.ID(cardUndoPrefix) + "start-moved:" + best.ID, Title: "Move",
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.MoveStart{PaneID: best.ID, RemEnv: m.From, Sandbox: m.FromSandbox, Undo: true, By: ""}}}}, true
}

func (u *UI) taskPlace(f *taskField) core.ID {
	if !u.taskPlaceShown(f) {
		return ""
	}
	return f.remEnv
}

func (u *UI) taskStillOn(f *taskField) (string, bool) {
	if f.cont != nil {
		return "", false
	}
	if state, _ := u.taskBranch(f); state != branchLeaving {
		return "", false
	}
	return u.state.FreeBranchAt(f.space, u.taskPlace(f), strings.TrimSpace(f.branch.Text())), true
}

func (u *UI) taskStillOnLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		next, ok := u.taskStillOn(f)
		if !ok {
			return layout.Dimensions{}
		}
		words := strings.TrimSpace(f.branch.Text()) + " is still on " + u.state.PlaceName(u.taskPlace(f)) + ": starting as " + next
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
			l.MaxLines = 2
			return kit.LabelledBox("task-still-on", l.Layout)(gtx)
		})
	}
}
