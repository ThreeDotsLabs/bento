package ui

import (
	"image"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func taskFact(facts []core.RowFact) (core.RowFact, bool) {
	for _, f := range facts {
		if f.Kind == core.FactTask {
			return f, true
		}
	}
	return core.RowFact{}, false
}

func (u *UI) factMark(gtx layout.Context, f core.RowFact) layout.Dimensions {
	return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		var d layout.Dimensions
		switch {
		case f.Warn:
			d = kit.SmallIconColour(gtx, u.icons.CheckFail, 13, theme.Batch)
		case f.No:
			gtx.Constraints.Min.X = gtx.Dp(14)
			d = u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "–").Layout(gtx)
		default:
			d = kit.SmallIconColour(gtx, u.icons.CheckOK, 13, theme.PROpen)
		}
		d.Size = image.Pt(max(d.Size.X, gtx.Dp(14)), d.Size.Y)
		return d
	})
}

func factMarkWord(f core.RowFact) string {
	switch {
	case f.Warn:
		return "amber"
	case f.No:
		return "none"
	}
	return "ok"
}

func (u *UI) whereClaudeCouldPush(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *uiview.ApprovalRow, fold *uiview.FactsFold, id string, task core.RowFact, sheet bool) layout.Dimensions {
	agent := uiview.StartAgentName(card, row)
	var places []core.RowFact
	for _, f := range row.Facts {
		if f.Kind == core.FactPlace {
			places = append(places, f)
		}
	}
	sentence := func(gtx layout.Context) layout.Dimensions {
		ink := theme.TextDim
		if task.Warn {
			ink = theme.Text
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(u.Area(id+":work-mark:"+factMarkWord(task), func(gtx layout.Context) layout.Dimensions { return u.factMark(gtx, task) })),
			kit.Hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, task.Text)
				l.MaxLines = 3
				return u.Area(id+":work-sentence", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(places) == 0 {
					return layout.Dimensions{}
				}
				label := "Details"
				if fold.Open {
					label = "Less"
				}
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &fold.Details, id+":details", label, theme.TextSizeSmall)
				})
			}),
		)
	}
	lines := []layout.FlexChild{layout.Rigid(sentence)}
	if task.Offer == core.OfferSignIn && !sheet {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Top: 4, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &r.SignIn, id+":sign-in", core.GitHubSignInLabel, false)
					}),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &r.HowGitHub, id+":github-settings", "How bento uses GitHub", theme.TextSizeSmall)
					}),
				)
			})
		}))
	}
	if fold.Open && len(places) > 0 {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.pushPlaces(gtx, card, row, fold, id, agent, places)
			})
		}))
	}
	if reads := kit.CmpOr(row.Param(core.ParamReads), shipview.ReadLine(row)); reads != "" {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reads)
				l.MaxLines = 0
				return u.Area(uiview.RowLabel(card, row)+":sec:reads", u.Area(id+":reads", l.Layout))(gtx)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) pushPlaces(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, fold *uiview.FactsFold, id, agent string, places []core.RowFact) layout.Dimensions {
	head := func(gtx layout.Context) layout.Dimensions {
		when := ""
		if t, err := time.Parse(time.RFC3339, row.Param(core.ParamChecked)); err == nil {
			when = " · read " + uiview.Ago(gtx.Now, t) + ", again when it starts"
		}
		children := []layout.FlexChild{
			layout.Rigid(u.Area(id+":places-head", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Where "+agent+" could push").Layout)),
		}
		if when != "" {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when)
				l.MaxLines = 2
				return u.Area(id+":checked", l.Layout)(gtx)
			}))
		}
		if card.Open() {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &fold.CheckAgain, id+":check-again", "Check Again", theme.TextSizeSmall)
				})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
	rows := []layout.FlexChild{layout.Rigid(head), kit.Vspace(4)}
	for i, f := range places {
		i, f := i, f
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if f.Warn {
					ink = theme.Text
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(u.Area(id+":place-mark:"+uiview.Itoa(i)+":"+factMarkWord(f), func(gtx layout.Context) layout.Dimensions { return u.factMark(gtx, f) })),
					kit.Hspace(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, f.Place)
								l.MaxLines = 1
								return u.Area(id+":place:"+uiview.Itoa(i), l.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, f.Text)
								l.MaxLines = 2
								return u.Area(id+":place-what:"+uiview.Itoa(i), l.Layout)(gtx)
							}),
						)
					}),
				)
			})
		}))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, agent+" picks where to push when it ships; you approve that push on its Ship tab.")
			l.MaxLines = 0
			return u.Area(id+":who-picks", l.Layout)(gtx)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
