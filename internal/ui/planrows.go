package ui

import (
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func planStarts(card core.ApprovalCard) int {
	n := 0
	for _, it := range card.Items {
		if startsFromLink(it) {
			n++
		}
	}
	return n
}

func isPlan(card core.ApprovalCard) bool { return planStarts(card) >= 2 }

func planSharesWhere(card core.ApprovalCard) bool {
	var first []core.RowFact
	seen := false
	for _, it := range card.Items {
		if !startsFromLink(it) {
			continue
		}
		if !seen {
			first, seen = it.Facts, true
			continue
		}
		if !slices.EqualFunc(first, it.Facts, sameFact) {
			return false
		}
	}
	return seen && len(first) > 0
}

func sameFact(a, b core.RowFact) bool {
	return a.Kind == b.Kind && a.Text == b.Text && a.Warn == b.Warn && a.No == b.No && a.Place == b.Place
}

func firstPlanRow(card core.ApprovalCard, it core.ApprovalItem) bool {
	i := slices.IndexFunc(card.Items, startsFromLink)
	return i >= 0 && card.Items[i].ID == it.ID
}

func (u *UI) planRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, true)
	u.rowInput(gtx, card, it, r)
	if r.line.Clicked(gtx) {
		r.planOpen = !r.planOpen
	}
	id := rowLabel(card, it)
	use, hasUse := card.UseRow()
	s := u.startState(it.ID)
	docked := !large
	side := unit.Dp(20)
	if docked {
		side = 12
	}
	shared := planSharesWhere(card)
	ink, dim := theme.Text, theme.TextDim
	if it.Off {
		ink, dim = theme.TextFaint, theme.TextFaint
	}
	agent := startAgentName(card, it)
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 9, Bottom: 9, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.area(id+":plan-branch", u.label(theme.FontUIMedium, theme.TextSize, ink, it.Param("branch")).Layout)),
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, dim, " · ").Layout),
			}
			who := u.label(theme.FontUI, theme.TextSize, ink, agent).Layout
			if !r.planOpen {
				who = u.area(id+":sec:agent", who)
			}
			children = append(children, layout.Rigid(who), hspace(12))
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				words := startRef(it)
				if t := it.Param(core.ParamIssueTitle); t != "" {
					words += " " + t
				}
				l := u.label(theme.FontUI, theme.TextSize, dim, words)
				l.MaxLines = 1
				return u.area(id+":plan-link", l.Layout)(gtx)
			}))
			ic := u.icons.collapsed
			if r.planOpen {
				ic = u.icons.expanded
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, ic, 14, theme.TextDim)
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: side, Top: 10, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if !card.Open() {
						return layout.Dimensions{}
					}
					ic, c := u.icons.checked, theme.Accent
					if it.Off {
						ic, c = u.icons.unchecked, theme.TextFaint
					}
					return r.tick.Layout(gtx, labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, ic, 16, c)
					}))
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: side - 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ringed(gtx, &r.line, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
						return r.line.Layout(gtx, labelled(id+":line", func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								switch {
								case u.held(&r.line, id+":line"):
									fillRoundRect(gtx, gtx.Constraints.Min, theme.Pressed, gtx.Dp(theme.Radius))
								case r.line.Hovered():
									fillRoundRect(gtx, gtx.Constraints.Min, theme.Hover, gtx.Dp(theme.Radius))
								}
								return layout.Dimensions{Size: gtx.Constraints.Min}
							}, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: 6}.Layout(gtx, line)
							})
						}))
					})
				})
			}),
		)
	}
	under := side + 16 + 8 + 6
	var children []layout.FlexChild
	if shared && firstPlanRow(card, it) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.planWhere(gtx, card, it, s, side)
		}), layout.Rigid(hline(theme.Border)))
	}
	children = append(children, layout.Rigid(head))
	if r.planOpen {
		fields := u.startForm(card, it, use, hasUse, r, s, id, docked, true)
		if shared {
			fields = fields[:len(fields)-1]
		}
		for _, f := range fields {
			children = append(children, layout.Rigid(f))
		}
	} else {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: under, Right: side, Bottom: 10}.Layout(gtx, u.area(id+":sec:message", func(gtx layout.Context) layout.Dimensions {
				return u.planMessage(gtx, it, r, id, ink)
			}))
		}))
		if !shared {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.startFacts2(gtx, card, it, s, id, side)
			}))
		}
	}
	if reads := readLine(it); shared && reads != "" && !r.planOpen {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: under, Right: side, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reads)
				l.MaxLines = 0
				return u.area(id+":sec:reads", u.area(id+":reads", l.Layout))(gtx)
			})
		}))
	}
	if sug := u.rowSuggestion(card, it, r, id, large, side); sug != nil {
		children = append(children, layout.Rigid(sug))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) planMessage(gtx layout.Context, it core.ApprovalItem, r *approvalRow, id string, ink color.NRGBA) layout.Dimensions {
	m := core.FirstMessageOf(it.Params)
	var rows []layout.FlexChild
	if m.Instruction != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, ink, m.Instruction)
			l.MaxLines = 0
			return u.area(id+":prompt-text", l.Layout)(gtx)
		}))
	}
	rows = append(rows, u.firstMessageAdded(it, m, &r.message, id)...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) planWhere(gtx layout.Context, card core.ApprovalCard, first core.ApprovalItem, s *startSheetState, side unit.Dp) layout.Dimensions {
	row := first
	row.Params = map[string]string{}
	for k, v := range first.Params {
		if k != core.ParamRead && k != core.ParamReads {
			row.Params[k] = v
		}
	}
	r := u.rowOf(card, first, true)
	id := "card:" + string(card.Caller) + ":plan"
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: side, Right: side, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.whereWorkCanGo(gtx, card, row, r, &s.facts, id, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3}.Layout(gtx, u.area(id+":all", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "the same for all "+itoa(planStarts(card))+" worktrees").Layout))
					}),
				)
			})
		})
}
