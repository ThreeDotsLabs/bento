package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) firstMessageParts(card core.ApprovalCard, it core.ApprovalItem) core.FirstMessageParts {
	if core.Continues(it) {
		return core.FirstMessageParts{Instruction: strings.TrimRight(it.Param("prompt"), "\n"), About: u.continueMessageWords(card, it)}
	}
	return core.FirstMessageOf(u.startNeedsParams(card, it))
}

func firstMessageText(m core.FirstMessageParts) string {
	instruction, after := m.Instruction, m.After()
	switch {
	case strings.TrimSpace(instruction) == "":
		return after
	case after == "":
		return instruction
	}
	return instruction + "\n\n" + after
}

func firstMessageLines(text string) int {
	return strings.Count(text, "\n") + 1
}

func firstMessageFolded(text string) (words, count string) {
	return "first message: " + uiview.FirstLineOf(text), " · " + kit.Plural(firstMessageLines(text), "line", "lines")
}

func (u *UI) FirstMessage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id, editorID, hint string) layout.Dimensions {
	st := &r.Message
	if st.Fold.Clicked(gtx) {
		st.Folded = !st.Folded
	}
	if st.ShowAll.Clicked(gtx) {
		st.IssueOpen = !st.IssueOpen
	}
	agent := uiview.FirstMessageAgent(card, it)
	if core.Continues(it) {
		agent, _, _, _ = u.continueCaller(card)
	}
	m := u.firstMessageParts(card, it)
	head := func(gtx layout.Context) layout.Dimensions {
		ic := u.icons.Expanded
		if st.Folded {
			ic = u.icons.Collapsed
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &st.Fold, id+":message-fold", ic, false, 20)
			}),
			kit.Hspace(4),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if st.Folded {
					words, count := firstMessageFolded(firstMessageText(m))
					return u.Area(id+":message-folded", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout),
						)
					})(gtx)
				}
				return u.Area(id+":message-head", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, agent+"'s first message").Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Area(id+":message-tag", func(gtx layout.Context) layout.Dimensions {
					return u.CardTag(gtx, "goes to "+agent, theme.Accent)
				})(gtx)
			}),
		)
	}
	if st.Folded {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, head)
	}
	rows := []layout.FlexChild{layout.Rigid(head), kit.Vspace(4)}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		ed, editable := u.FieldOf(card, it, r, "prompt", true)
		u.TextField(ed, uiview.AreaConcierge)
		border := theme.BorderLight
		if gtx.Source.Focused(ed) {
			border = theme.Accent
		}
		fill := theme.Bg
		if !editable {
			fill = theme.Surface
		}
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(160))
		return u.Box(gtx, border, fill, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = gtx.Dp(36)
			es := material.Editor(u.Th.Theme, ed, hint)
			es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
			return u.Area(editorID, es.Layout)(gtx)
		})
	}))
	if card.Open() && it.Problem == core.FirstMessageMissing(agent) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, u.Area(id+":message-problem", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, it.Problem).Layout))
		}))
	}
	rows = append(rows, u.FirstMessageAdded(it, m, st, id, u.startNeedsTicks(card, it))...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) FirstMessageAdded(it core.ApprovalItem, m core.FirstMessageParts, st *uiview.FirstMessageState, id string, ticks layout.Widget) []layout.FlexChild {
	block, ok := u.firstMessageBlock(it, m, st, id, ticks)
	if !ok {
		return nil
	}
	var rows []layout.FlexChild
	after := "bento adds after it"
	switch {
	case core.Continues(it) && it.Param(core.ParamFacts) != "":
		after += " · what came along and what stayed, and where the work can go, as they are when it starts"
	case core.Continues(it):
		after += " · what came along and what stayed, as they are when it starts"
	case m.Facts != "":
		after += " · where the work can go, read again when it starts"
	}
	rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, after)
		l.MaxLines = 2
		return u.Area(id+":message-after", l.Layout)(gtx)
	}), kit.Vspace(4))
	return append(rows, block)
}

func (u *UI) firstMessageBlock(it core.ApprovalItem, m core.FirstMessageParts, st *uiview.FirstMessageState, id string, ticks layout.Widget) (layout.FlexChild, bool) {
	if m.About == "" && m.Needs == "" && m.Issue == "" && m.Facts == "" && ticks == nil || u.look.BentoNote {
		return layout.FlexChild{}, false
	}
	var added []layout.FlexChild
	text := func(cid, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, s)
			l.MaxLines = 0
			return u.Area(cid, l.Layout)(gtx)
		})
	}
	if m.About != "" {
		added = append(added, text(id+":message-about", m.About))
	}
	if ticks != nil {
		if len(added) > 0 {
			added = append(added, kit.Vspace(theme.PadSmall))
		}
		added = append(added, layout.Rigid(ticks))
	}
	if m.Needs != "" {
		if len(added) > 0 {
			added = append(added, kit.Vspace(theme.PadSmall))
		}
		added = append(added, text(id+":message-needs", m.Needs))
	}
	if m.Issue != "" {
		if len(added) > 0 {
			added = append(added, kit.Vspace(theme.PadSmall))
		}
		added = append(added, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if it.Param(core.ParamIssueTheirs) == "true" {
				return u.issueQuoteIn(gtx, it, id, true)
			}
			return u.memberIssue(gtx, it, st, id)
		}))
	}
	if m.Facts != "" {
		if len(added) > 0 {
			added = append(added, kit.Vspace(theme.PadSmall))
		}
		added = append(added, text(id+":message-facts", m.Facts))
	}
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, added...)
		})
		call := m.Stop()
		kit.FillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
		call.Add(gtx.Ops)
		return dims
	}), true
}

func (u *UI) memberIssue(gtx layout.Context, it core.ApprovalItem, st *uiview.FirstMessageState, id string) layout.Dimensions {
	quote := strings.TrimSpace(it.Param(core.ParamIssueQuote))
	author := it.Param(core.ParamIssueAuthor)
	lines := strings.Split(quote, "\n")
	many := len(lines) > 3
	if many && !st.IssueOpen {
		lines = lines[:3]
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, strings.Join(lines, "\n"))
			l.MaxLines = 0
			if !st.IssueOpen {
				l.MaxLines = 3
			}
			return u.Area(id+":issue", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(u.Area(id+":issue-note", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "attached after the instruction, as "+author+" wrote it").Layout))}
				if many {
					label := "Show All"
					if st.IssueOpen {
						label = "Show Less"
					}
					children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &st.ShowAll, id+":show-all", label, theme.TextSizeSmall)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
			})
		}),
	)
}
