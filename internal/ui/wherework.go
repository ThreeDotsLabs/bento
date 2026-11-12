package ui

import (
	"image"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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
			d = smallIconColour(gtx, u.icons.checkFail, 13, theme.Batch)
		case f.No:
			gtx.Constraints.Min.X = gtx.Dp(14)
			d = u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "–").Layout(gtx)
		default:
			d = smallIconColour(gtx, u.icons.checkOK, 13, theme.PROpen)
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

func (u *UI) whereClaudeCouldPush(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *approvalRow, fold *factsFold, id string, task core.RowFact, sheet bool) layout.Dimensions {
	agent := startAgentName(card, row)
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
			layout.Rigid(u.area(id+":work-mark:"+factMarkWord(task), func(gtx layout.Context) layout.Dimensions { return u.factMark(gtx, task) })),
			hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, ink, task.Text)
				l.MaxLines = 3
				return u.area(id+":work-sentence", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(places) == 0 {
					return layout.Dimensions{}
				}
				label := "Details"
				if fold.open {
					label = "Less"
				}
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &fold.details, id+":details", label, theme.TextSizeSmall)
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
						return u.button(gtx, &r.signIn, id+":sign-in", core.GitHubSignInLabel, false)
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &r.howGitHub, id+":github-settings", "How bento uses GitHub", theme.TextSizeSmall)
					}),
				)
			})
		}))
	}
	if fold.open && len(places) > 0 {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.pushPlaces(gtx, card, row, fold, id, agent, places)
			})
		}))
	}
	if reads := cmpOr(row.Param(core.ParamReads), readLine(row)); reads != "" {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reads)
				l.MaxLines = 0
				return u.area(rowLabel(card, row)+":sec:reads", u.area(id+":reads", l.Layout))(gtx)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) pushPlaces(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, fold *factsFold, id, agent string, places []core.RowFact) layout.Dimensions {
	head := func(gtx layout.Context) layout.Dimensions {
		when := ""
		if t, err := time.Parse(time.RFC3339, row.Param(core.ParamChecked)); err == nil {
			when = " · read " + ago(gtx.Now, t) + ", again when it starts"
		}
		children := []layout.FlexChild{
			layout.Rigid(u.area(id+":places-head", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Where "+agent+" could push").Layout)),
		}
		if when != "" {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when)
				l.MaxLines = 2
				return u.area(id+":checked", l.Layout)(gtx)
			}))
		}
		if card.Open() {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &fold.checkAgain, id+":check-again", "Check Again", theme.TextSizeSmall)
				})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
	rows := []layout.FlexChild{layout.Rigid(head), vspace(4)}
	for i, f := range places {
		i, f := i, f
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if f.Warn {
					ink = theme.Text
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(u.area(id+":place-mark:"+itoa(i)+":"+factMarkWord(f), func(gtx layout.Context) layout.Dimensions { return u.factMark(gtx, f) })),
					hspace(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, f.Place)
								l.MaxLines = 1
								return u.area(id+":place:"+itoa(i), l.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, ink, f.Text)
								l.MaxLines = 2
								return u.area(id+":place-what:"+itoa(i), l.Layout)(gtx)
							}),
						)
					}),
				)
			})
		}))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, agent+" picks where to push when it ships; you approve that push on its Ship tab.")
			l.MaxLines = 0
			return u.area(id+":who-picks", l.Layout)(gtx)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
