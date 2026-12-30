package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	sheetBackWithin = 30 * time.Second
	sheetStill      = proposalStill
	sheetGuard      = uiview.GuardPress
)

type taskBack struct {
	on   bool
	came time.Time
	way  widget.Clickable
}

func (u *UI) fillStartBack(f *taskField, sp core.Space) {
	b := sp.StartBack
	if b == nil || f.cont != nil || f.proposal != nil {
		return
	}
	r := b.Start
	text, images := f.text.Text(), f.images.images
	if r.Parent != "" {
		if wt, ok := u.state.Worktree(r.Parent); ok {
			f.from = wt
		}
	}
	u.fillFromStart(f, sp, r)
	f.text.SetText(text)
	f.images.reset(images)
	f.text.SetCaret(f.text.Len(), f.text.Len())
	f.again, f.draft = false, sp.TaskDraft
	if r.Existing || r.FromDefault {
		f.base.SetText(f.baseDefault)
	}
	if r.Unnamed {
		f.edited, f.named = false, ""
		f.branch.SetText("")
		u.followName(nil, f)
	}
	f.given.on = true
}

func (u *UI) startBackFailure(f *taskField) *core.StartFailure {
	if !f.given.on || f.cont != nil || f.proposal != nil {
		return nil
	}
	sp, ok := u.state.Space(f.space)
	if !ok || sp.StartBack == nil {
		return nil
	}
	return sp.StartBack.Failed
}

func (u *UI) keepStartBack(f *taskField) {
	if !f.given.on {
		return
	}
	req := u.taskRequest(f)
	u.sink.Push(core.SetStartBack{SpaceID: f.space, Start: &req})
}

func (u *UI) forgetStartBack(f *taskField) {
	f.given.on = false
	if sp, ok := u.state.Space(f.space); ok && sp.StartBack != nil {
		u.sink.Push(core.SetStartBack{SpaceID: f.space})
	}
}

func (u *UI) sheetGuarded(f *taskField) bool {
	held, until := uiview.JustCameForPress(f.given.came, u.now)
	if held {
		u.WakeAt(until)
	}
	return held
}

func (u *UI) taskFailedBox(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		fail := u.startBackFailure(f)
		if fail == nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.BoxPadded(gtx, theme.Danger, theme.BlockedTint, theme.PadSmall+2, u.Area("task-failed", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.StepMarkOn(theme.TextSize, kit.StepFailed)),
					kit.Hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, fail.Words())
								l.MaxLines = 2
								return kit.LabelledBox("task-failed-why", l.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if fail.Said == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 6}.Layout(gtx, u.SaidTerm("task-failed-said", fail.Said, 2))
							}),
						)
					}),
				)
			}))
		})
	}
}

func (u *UI) taskKnownStop(f *taskField) (core.KnownStop, bool) {
	if f.cont != nil {
		return core.KnownStop{}, false
	}
	sp, ok := u.state.Space(f.space)
	if !ok {
		return core.KnownStop{}, false
	}
	return u.state.StartKnownStop(f.space, u.taskPlace(f), u.taskSandboxPick(f, sp), u.now)
}

func (u *UI) taskKnownStopLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		stop, ok := u.taskKnownStop(f)
		if !ok {
			return layout.Dimensions{}
		}
		if f.given.way.Clicked(gtx) {
			u.taskKnownStopWay(gtx, f, stop)
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.BoxPadded(gtx, theme.Batch, theme.WarnTint, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
				room := gtx.Constraints.Max.X
				gtx.Constraints.Min.X = 0
				dims := kit.WordsThen(gtx, theme.Pad, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.OnLine(theme.TextSizeSmall, theme.Dot, kit.WaitsDot)),
						kit.Hspace(theme.PadSmall+2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, stop.Words)
							l.MaxLines = 3
							return kit.LabelledBox("task-known-stop", l.Layout)(gtx)
						}),
					)
				}, func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &f.given.way, "task-known-stop-way", stop.Way)
				})
				dims.Size.X = room
				return dims
			})
		})
	}
}

func (u *UI) taskKnownStopWay(gtx layout.Context, f *taskField, stop core.KnownStop) {
	sp, ok := u.state.Space(f.space)
	if !ok {
		return
	}
	switch {
	case stop.Way == core.WayReview:
		u.dismissPopup()
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
	default:
		f.focus, f.focusNow = taskFocusPlace, true
		f.placeChip.menu.OpenByKey(gtx, &u.Menus, &f.placeChip.tag)
	}
}

func (u *UI) startLabel(f *taskField, word string) string {
	switch {
	case u.startBackFailure(f) != nil:
		return "Try Again"
	case u.taskOpensInFront(f):
		return "Start " + word
	}
	return "Start in Background"
}

func (u *UI) taskOpensInFront(f *taskField) bool {
	return f.cont == nil && f.proposal == nil && u.state.OpensInFront(f.space, f.agent)
}

func (u *UI) sheetBackDue() {
	s := &u.sheetAgain
	for key, k := range s.kept {
		if k.failed.IsZero() {
			sp, ok := u.state.Space(k.f.space)
			if !ok || sp.StartBack == nil || sp.StartBack.Failed == nil || sheetAgainKey(sp.ID, sp.StartBack.Start.Branch) != key {
				continue
			}
			k.failed, k.notice = u.now, sp.StartBack.Failed.Notice
			k.comes = !u.HandsAt().After(k.startedAt) && u.now.Sub(k.startedAt) <= sheetBackWithin
			s.kept[key] = k
		}
		if !k.comes {
			continue
		}
		if u.HandsAt().After(k.startedAt) || u.now.Sub(k.failed) > sheetBackWithin {
			k.comes = false
			s.kept[key] = k
			continue
		}
		if land := u.HandsAt().Add(sheetStill); u.now.Before(land) || u.Modal() != "" {
			u.WakeAt(land)
			continue
		}
		delete(s.kept, key)
		if k.notice != "" {
			u.sink.Push(core.DismissNotice{ID: k.notice})
		}
		u.reopenSheet(k, true)
		if f := u.popup.task; f == k.f {
			f.given.came = u.now
		}
		return
	}
}

func (u *UI) sheetBackHolds(id core.ID) bool {
	for _, k := range u.sheetAgain.kept {
		if k.comes && k.notice == id {
			return true
		}
	}
	return false
}
