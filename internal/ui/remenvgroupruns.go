package ui

import (
	"cmp"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) remEnvRunRow(ask string, n core.Notice) asksheet.Row {
	r := u.remEnvGroups.row(n.ID)
	id := ask + ":row:server:" + n.RemEnvName
	row := asksheet.Row{ID: "server:" + n.RemEnvName, Value: n.RemEnvName}
	p := n.Progress
	switch {
	case p == nil:
		row.Faint, row.Mark, row.Aside, row.Sub = true, asksheet.MarkSkipped, "not now", n.Body
		row.Below = u.remEnvRowButtons(id, func(gtx layout.Context) layout.Dimensions {
			return r.remindMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
				r.remindMenu.Area.Activation = pointer.ButtonPrimary
				return u.Button(gtx, &r.remind, id+":remind", core.RemindMeLabel, false)
			}, func() []menus.MenuItem { return u.remEnvRemindItems(n) })
		}, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &r.update, id+":update", "Update Now", false)
		})
	case p.Running && p.Cancel != nil:
		row.Mark, row.Sub = asksheet.MarkWaits, n.Body
		if s, ok := p.Current(); ok {
			row.Aside, row.AsideRuns = s.Name+" · "+uiview.StepTime(u.now.Sub(s.Start)), true
		}
		var btns []layout.Widget
		if p.Output != "" {
			label := "Show Output"
			if r.outputOpen {
				label = "Hide Output"
			}
			btns = append(btns, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &r.output, id+":output", label, false)
			})
		}
		btns = append(btns, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &r.stopWait, id+":stop-wait", cmp.Or(p.CancelLabel, "Cancel"), false)
		})
		row.Below = u.remEnvOutputUnder(n, r, u.remEnvRowButtons(id, btns...))
	case p.Running:
		row.Mark = asksheet.MarkRuns
		if s, ok := p.Current(); ok {
			row.Aside = strings.TrimSuffix(s.Name, " to "+n.RemEnvName) + "…"
			if s.Sub != "" {
				row.Aside += " " + s.Sub
			}
		}
	case p.Failed():
		row.Mark, row.Sub = asksheet.MarkFailed, n.Body
		row.Aside = uiview.StepTime(p.Total(u.now))
		var btns []layout.Widget
		if p.Output != "" {
			label := "Show Output"
			if r.outputOpen {
				label = "Hide Output"
			}
			btns = append(btns, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &r.output, id+":output", label, false)
			})
		}
		if n.Retry != nil {
			btns = append(btns, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &r.retry, id+":retry", "Retry", false)
			})
		}
		row.Below = u.remEnvOutputUnder(n, r, u.remEnvRowButtons(id, btns...))
	default:
		row.Mark, row.Sub = asksheet.MarkRan, u.state.NoticeAsShown(n).Body
		row.Aside = uiview.StepTime(p.Total(u.now))
	}
	return row
}

func (u *UI) remEnvOutputUnder(n core.Notice, r *remEnvGroupRow, buttons layout.Widget) layout.Widget {
	if !r.outputOpen || n.Progress.Output == "" {
		return buttons
	}
	b := u.noticeButtons(n.ID)
	out := noticeOutputOf(n)
	return vertical(buttons, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.OutputBox(gtx, "notice-output-text:"+string(n.ID), out, &b.Out)
		})
	})
}

func (u *UI) remEnvRowButtons(id string, btns ...layout.Widget) layout.Widget {
	if len(btns) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(btns))
		for i, w := range btns {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				in := layout.Inset{Top: 6}
				if i > 0 {
					in.Left = 8
				}
				return in.Layout(gtx, w)
			}))
		}
		return u.Area(id+":buttons", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})(gtx)
	}
}

func vertical(a, b layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(a), layout.Rigid(b))
	}
}

func (u *UI) remEnvRemindItems(n core.Notice) []menus.MenuItem {
	_, items := remindButton()
	out := make([]menus.MenuItem, 0, len(items))
	for _, it := range items {
		w := remindWhenOf(it.ID)
		out = append(out, menus.MenuItem{Id: it.ID, Label: it.Label, Action: func() {
			if n.Remind != nil {
				u.sink.Push(core.RemindLater{Of: *n.Remind, When: w, NoticeID: n.ID})
			}
		}})
	}
	return out
}

func (u *UI) remEnvRunRowPresses(gtx layout.Context, g core.RemEnvUpdateGroup) {
	for _, n := range g.Notices {
		r := u.remEnvGroups.row(n.ID)
		if r.output.Clicked(gtx) {
			r.outputOpen = !r.outputOpen
		}
		if r.retry.Clicked(gtx) && n.Retry != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(n.Retry)
		}
		if r.stopWait.Clicked(gtx) && n.Progress != nil && n.Progress.Cancel != nil {
			u.sink.Push(n.Progress.Cancel)
		}
		if r.update.Clicked(gtx) {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(core.UpdateRemEnv{ID: n.RemEnvID})
		}
	}
}

func (u *UI) remEnvRunsPress(g core.RemEnvUpdateGroup, press asksheet.Press) {
	if press.Kind != asksheet.PressClose {
		return
	}
	for _, n := range g.Notices {
		if n.Progress != nil && n.Progress.Running {
			u.sink.Push(core.SetNoticeHidden{ID: n.ID, Hidden: true})
			continue
		}
		u.sink.Push(core.DismissNotice{ID: n.ID})
	}
}
