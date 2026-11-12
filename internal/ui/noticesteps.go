package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const noticeStepsWidth unit.Dp = 420

func stepTime(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	return fmt.Sprintf("%d min %02d s", int(d.Minutes()), int(d.Seconds())%60)
}

func showsSteps(n core.Notice) bool {
	p := n.Progress
	return p != nil && len(p.Steps) > 0 && (p.Running || p.Failed())
}

func pushLine(n core.Notice, now time.Time) string {
	text := n.Title
	cur, ok := n.Progress.Current()
	switch {
	case ok && cur.Percent > 0:
		text += fmt.Sprintf(" · %s %d%%", cur.Name, cur.Percent)
	case ok:
		text += " · " + cur.Name
	case n.Progress.Line != "":
		text += " · " + n.Progress.Line
	}
	if !n.Progress.Started.IsZero() {
		text += " · " + stepTime(n.Progress.Total(now))
	}
	return text
}

func (u *UI) noticeTotal(gtx layout.Context, n core.Notice, b *noticeButtons) layout.Dimensions {
	p := n.Progress
	if p == nil || p.Started.IsZero() {
		return layout.Dimensions{}
	}
	id := string(n.ID)
	total := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 8, Right: 6}.Layout(gtx, labelledBox("notice-total:"+id, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, stepTime(p.Total(gtx.Now))).Layout))
	}
	if p.Running || len(p.Steps) == 0 {
		return total(gtx)
	}
	dims := u.hoverArea(gtx, &b.total, total)
	if b.total.showing(gtx.Now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:notice-steps:"+id, dims.Size, tipAbove, 300, func(gtx layout.Context) layout.Dimensions {
			rows := make([]layout.FlexChild, 0, len(p.Steps))
			for _, s := range p.Steps {
				if s.Start.IsZero() {
					continue
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, s.Name).Layout),
						hspace(12),
						layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, stepTime(s.Took(gtx.Now))).Layout),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
	return dims
}

func (u *UI) noticeSteps(gtx layout.Context, n core.Notice, b *noticeButtons) layout.Dimensions {
	rows := make([]layout.FlexChild, 0, len(n.Progress.Steps))
	for _, s := range n.Progress.Steps {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.noticeStep(gtx, n, s, b)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func stepStateName(s core.StepState) string {
	switch s {
	case core.StepNow:
		return "now"
	case core.StepDone:
		return "done"
	case core.StepFailed:
		return "failed"
	}
	return "todo"
}

func (u *UI) noticeStep(gtx layout.Context, n core.Notice, s core.ProgressStep, b *noticeButtons) layout.Dimensions {
	id := string(n.ID)
	const markW unit.Dp = 20
	name, font := theme.Text, theme.FontUI
	switch s.State {
	case core.StepTodo:
		name = theme.TextFaint
	case core.StepNow:
		font = theme.FontUIBold
	case core.StepFailed:
		name, font = theme.Danger, theme.FontUIBold
	}
	mark := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(markW)
		switch s.State {
		case core.StepNow:
			return u.loader(theme.StatusColor(core.Working), loaderSmall)(gtx)
		case core.StepDone:
			return u.label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Done), "✓").Layout(gtx)
		case core.StepFailed:
			return u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Danger, "✕").Layout(gtx)
		}
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "○").Layout(gtx)
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(mark),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(font, theme.TextSizeNote, name, s.Name)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.Sub == "" {
					return layout.Dimensions{}
				}
				sub := theme.TextDim
				if s.State == core.StepTodo {
					sub = theme.TextFaint
				}
				return layout.Inset{Left: 8}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, sub, s.Sub).Layout)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.Start.IsZero() {
					return layout.Dimensions{}
				}
				colour := theme.TextDim
				if s.State == core.StepNow {
					colour = theme.StatusColor(core.Working)
				}
				return labelledBox("notice-step-time:"+id+":"+s.Kind, u.label(theme.FontMono, theme.TextSizeSmall, colour, stepTime(s.Took(gtx.Now))).Layout)(gtx)
			}),
		)
	}
	rows := []layout.FlexChild{layout.Rigid(u.area("notice-step:"+id+":"+s.Kind+":"+stepStateName(s.State), head))}
	if s.State == core.StepNow {
		under := layout.Inset{Left: markW, Top: 1}
		if s.Line != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return under.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, s.Line)
					l.MaxLines = 1
					return labelledBox("notice-step-line:"+id, l.Layout)(gtx)
				})
			}))
		}
		if s.Percent > 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: markW, Top: 4, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.noticeBar(gtx, s.Percent)
				})
			}))
		}
		if s.Quiet(gtx.Now) {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return under.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, s.QuietText)
							l.MaxLines = 0
							return labelledBox("notice-quiet:"+id, l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if s.QuietAction == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &b.quiet, "notice-quiet-action:"+id, s.QuietAction.Label)
							})
						}),
					)
				})
			}))
		}
	}
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func quietAction(n core.Notice, now time.Time) (core.NoticeAction, bool) {
	if n.Progress == nil {
		return core.NoticeAction{}, false
	}
	for _, s := range n.Progress.Steps {
		if s.QuietAction != nil && s.Quiet(now) {
			return *s.QuietAction, true
		}
	}
	return core.NoticeAction{}, false
}
