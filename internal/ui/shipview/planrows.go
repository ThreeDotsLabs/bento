package shipview

import (
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func planStarts(card core.ApprovalCard) int {
	n := 0
	for _, it := range card.Items {
		if StartsFromLink(it) {
			n++
		}
	}
	return n
}

func IsPlan(card core.ApprovalCard) bool { return planStarts(card) >= 2 }

func planSharesWhere(card core.ApprovalCard) bool {
	var first []core.RowFact
	seen := false
	for _, it := range card.Items {
		if !StartsFromLink(it) {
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

func PlanSharesWhere(card core.ApprovalCard, it core.ApprovalItem) (shared, first bool, n int) {
	if !IsPlan(card) || !planSharesWhere(card) {
		return false, false, 0
	}
	return true, firstPlanRow(card, it), planStarts(card)
}

func sameFact(a, b core.RowFact) bool {
	return a.Kind == b.Kind && a.Text == b.Text && a.Warn == b.Warn && a.No == b.No && a.Place == b.Place
}

func firstPlanRow(card core.ApprovalCard, it core.ApprovalItem) bool {
	i := slices.IndexFunc(card.Items, StartsFromLink)
	return i >= 0 && card.Items[i].ID == it.ID
}

func (u *ShipView) PlanRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, true)
	u.RowInput(gtx, card, it, r)
	if r.Line.Clicked(gtx) {
		r.PlanOpen = !r.PlanOpen
	}
	id := uiview.RowLabel(card, it)
	use, hasUse := card.UseRow()
	s := u.StartState(it.ID)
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
	agent := uiview.StartAgentName(card, it)
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 9, Bottom: 9, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.Area(id+":plan-branch", u.Label(theme.FontUIMedium, theme.TextSize, ink, it.Param("branch")).Layout)),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, dim, " · ").Layout),
			}
			who := u.Label(theme.FontUI, theme.TextSize, ink, agent).Layout
			if !r.PlanOpen {
				who = u.Area(id+":sec:agent", who)
			}
			children = append(children, layout.Rigid(who), kit.Hspace(12))
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				words := StartRef(it)
				if t := it.Param(core.ParamIssueTitle); t != "" {
					words += " " + t
				}
				l := u.Label(theme.FontUI, theme.TextSize, dim, words)
				l.MaxLines = 1
				return u.Area(id+":plan-link", l.Layout)(gtx)
			}))
			ic := u.Icons().Collapsed
			if r.PlanOpen {
				ic = u.Icons().Expanded
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, ic, 14, theme.TextDim)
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
					return u.Ringed(gtx, &r.Tick, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
						return r.Tick.Layout(gtx, kit.Labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.CheckFace(gtx, u.Icons().Tick, !it.Off, r.Tick.Hovered(), false)
							})
						}))
					})
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: side - 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Ringed(gtx, &r.Line, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
						return r.Line.Layout(gtx, kit.Labelled(id+":line", func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								switch {
								case u.Held(&r.Line, id+":line"):
									kit.RowFace(gtx, gtx.Constraints.Min, theme.Pressed)
								case r.Line.Hovered():
									kit.RowFace(gtx, gtx.Constraints.Min, theme.Hover)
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
		}), layout.Rigid(kit.Hline(theme.Border)))
	}
	children = append(children, layout.Rigid(head))
	if r.PlanOpen {
		fields := u.StartForm(card, it, use, hasUse, r, s, id, docked, true)
		if shared {
			fields = fields[:len(fields)-1]
		}
		for _, f := range fields {
			children = append(children, layout.Rigid(f))
		}
	} else {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: under, Right: side, Bottom: 10}.Layout(gtx, u.Area(id+":sec:message", func(gtx layout.Context) layout.Dimensions {
				return u.planMessage(gtx, it, r, id, ink)
			}))
		}))
		if !shared {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.StartFacts2(gtx, card, it, s, id, side)
			}))
		}
	}
	if reads := ReadLine(it); shared && reads != "" && !r.PlanOpen {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: under, Right: side, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reads)
				l.MaxLines = 0
				return u.Area(id+":sec:reads", u.Area(id+":reads", l.Layout))(gtx)
			})
		}))
	}
	if sug := u.RowSuggestion(card, it, r, id, large, side); sug != nil {
		children = append(children, layout.Rigid(sug))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) planMessage(gtx layout.Context, it core.ApprovalItem, r *uiview.ApprovalRow, id string, ink color.NRGBA) layout.Dimensions {
	m := core.FirstMessageOf(it.Params)
	var rows []layout.FlexChild
	if m.Instruction != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, m.Instruction)
			l.MaxLines = 0
			return u.Area(id+":prompt-text", l.Layout)(gtx)
		}))
	}
	rows = append(rows, u.FirstMessageAdded(it, m, &r.Message, id, nil)...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) planWhere(gtx layout.Context, card core.ApprovalCard, first core.ApprovalItem, s *StartSheetState, side unit.Dp) layout.Dimensions {
	row := first
	row.Params = map[string]string{}
	for k, v := range first.Params {
		if k != core.ParamRead && k != core.ParamReads {
			row.Params[k] = v
		}
	}
	r := u.RowOf(card, first, true)
	id := "card:" + string(card.Caller) + ":plan"
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: side, Right: side, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.WhereWorkCanGo(gtx, card, row, r, &s.Facts, id, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3}.Layout(gtx, u.Area(id+":all", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "the same for all "+uiview.Itoa(planStarts(card))+" worktrees").Layout))
					}),
				)
			})
		})
}
