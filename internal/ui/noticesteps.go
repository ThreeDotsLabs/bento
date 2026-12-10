package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const noticeStepsWidth unit.Dp = 420

func showsSteps(n core.Notice) bool {
	p := n.Progress
	return p != nil && len(p.Steps) > 0 && (p.Running || p.Failed())
}

func (u *UI) noticeTotal(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	p := n.Progress
	if p == nil || p.Started.IsZero() {
		return layout.Dimensions{}
	}
	id := string(n.ID)
	total := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 8, Right: 6}.Layout(gtx, kit.LabelledBox("notice-total:"+id, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, uiview.StepTime(p.Total(gtx.Now))).Layout))
	}
	if p.Running || len(p.Steps) == 0 {
		return total(gtx)
	}
	dims := u.HoverArea(gtx, &b.Total, total)
	if b.Total.Showing(gtx.Now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:notice-steps:"+id, dims.Size, kit.TipAbove, 300, func(gtx layout.Context) layout.Dimensions {
			rows := make([]layout.FlexChild, 0, len(p.Steps))
			for _, s := range p.Steps {
				if s.Start.IsZero() {
					continue
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, s.Name).Layout),
						kit.Hspace(12),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, uiview.StepTime(s.Took(gtx.Now))).Layout),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
	return dims
}

func (u *UI) noticeSteps(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	rows := make([]layout.FlexChild, 0, len(n.Progress.Steps))
	for _, s := range n.Progress.Steps {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.NoticeStep(gtx, n, s, b)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) NoticeStep(gtx layout.Context, n core.Notice, s core.ProgressStep, b *shipview.NoticeButtons) layout.Dimensions {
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
			return u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)(gtx)
		case core.StepDone:
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Done), "✓").Layout(gtx)
		case core.StepFailed:
			return u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Danger, "✕").Layout(gtx)
		}
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "○").Layout(gtx)
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(mark),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(font, theme.TextSizeNote, name, s.Name)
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
				return layout.Inset{Left: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, sub, s.Sub).Layout)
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
				return kit.LabelledBox("notice-step-time:"+id+":"+s.Kind, u.Label(theme.FontMono, theme.TextSizeSmall, colour, uiview.ProgressStepTime(s, gtx.Now)).Layout)(gtx)
			}),
		)
	}
	rows := []layout.FlexChild{layout.Rigid(u.Area("notice-step:"+id+":"+s.Kind+":"+shipview.StepStateName(s.State), head))}
	if s.State == core.StepNow {
		under := layout.Inset{Left: markW, Top: 1}
		if s.Line != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return under.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					line := s.Line
					if !s.LineSince.IsZero() {
						line += " · " + settingsview.ClockText(gtx.Now.Sub(s.LineSince))
					}
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, line)
					l.MaxLines = 1
					return kit.LabelledBox("notice-step-line:"+id, l.Layout)(gtx)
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
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, s.QuietText)
							l.MaxLines = 0
							return kit.LabelledBox("notice-quiet:"+id, l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if s.QuietAction == nil {
								return layout.Dimensions{}
							}
							if off := s.QuietAction.Off; off != "" {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, s.QuietAction.Label+" · "+off)
								l.MaxLines = 0
								return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, kit.LabelledBox("notice-quiet-off:"+id, l.Layout))
							}
							return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.Quiet, "notice-quiet-action:"+id, s.QuietAction.Label)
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
		if s.QuietAction != nil && s.QuietAction.Off == "" && s.Quiet(now) {
			return *s.QuietAction, true
		}
	}
	return core.NoticeAction{}, false
}
