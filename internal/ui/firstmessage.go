package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type firstMessageState struct {
	fold, showAll     widget.Clickable
	folded, issueOpen bool
}

func startsAgent(it core.ApprovalItem) bool { return it.Kind == core.KindCreateWorktree }

func firstMessageAgent(card core.ApprovalCard, it core.ApprovalItem) string {
	return startAgentName(card, it)
}

func (u *UI) firstMessageParts(card core.ApprovalCard, it core.ApprovalItem) core.FirstMessageParts {
	if core.Continues(it) {
		return core.FirstMessageParts{Instruction: strings.TrimRight(it.Param("prompt"), "\n"), About: u.continueMessageWords(card, it)}
	}
	return core.FirstMessageOf(it.Params)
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
	return "first message: " + firstLineOf(text), " · " + plural(firstMessageLines(text), "line", "lines")
}

func (u *UI) firstMessage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id, editorID, hint string) layout.Dimensions {
	st := &r.message
	if st.fold.Clicked(gtx) {
		st.folded = !st.folded
	}
	if st.showAll.Clicked(gtx) {
		st.issueOpen = !st.issueOpen
	}
	agent := firstMessageAgent(card, it)
	if core.Continues(it) {
		agent, _, _, _ = u.continueCaller(card)
	}
	m := u.firstMessageParts(card, it)
	head := func(gtx layout.Context) layout.Dimensions {
		ic := u.icons.expanded
		if st.folded {
			ic = u.icons.collapsed
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &st.fold, id+":message-fold", ic, false, 20)
			}),
			hspace(4),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if st.folded {
					words, count := firstMessageFolded(firstMessageText(m))
					return u.area(id+":message-folded", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout),
						)
					})(gtx)
				}
				return u.area(id+":message-head", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, agent+"'s first message").Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.area(id+":message-tag", func(gtx layout.Context) layout.Dimensions {
					return u.cardTag(gtx, "goes to "+agent, theme.Accent)
				})(gtx)
			}),
		)
	}
	if st.folded {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, head)
	}
	rows := []layout.FlexChild{layout.Rigid(head), vspace(4)}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		ed, editable := u.fieldOf(card, it, r, "prompt", true)
		u.textField(ed, areaConcierge)
		border := theme.BorderLight
		if gtx.Source.Focused(ed) {
			border = theme.Accent
		}
		fill := theme.Bg
		if !editable {
			fill = theme.Surface
		}
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(160))
		return u.box(gtx, border, fill, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = gtx.Dp(36)
			es := material.Editor(u.th.Theme, ed, hint)
			es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
			return u.area(editorID, es.Layout)(gtx)
		})
	}))
	if card.Open() && it.Problem == core.FirstMessageMissing(agent) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, u.area(id+":message-problem", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, it.Problem).Layout))
		}))
	}
	rows = append(rows, u.firstMessageAdded(it, m, st, id)...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) firstMessageAdded(it core.ApprovalItem, m core.FirstMessageParts, st *firstMessageState, id string) []layout.FlexChild {
	if m.About == "" && m.Issue == "" && m.Facts == "" || u.look.BentoNote {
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
	rows = append(rows, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, after)
		l.MaxLines = 2
		return u.area(id+":message-after", l.Layout)(gtx)
	}), vspace(4))
	var added []layout.FlexChild
	text := func(cid, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, s)
			l.MaxLines = 0
			return u.area(cid, l.Layout)(gtx)
		})
	}
	if m.About != "" {
		added = append(added, text(id+":message-about", m.About))
	}
	if m.Issue != "" {
		if len(added) > 0 {
			added = append(added, vspace(theme.PadSmall))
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
			added = append(added, vspace(theme.PadSmall))
		}
		added = append(added, text(id+":message-facts", m.Facts))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, added...)
		})
		call := m.Stop()
		fillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
		call.Add(gtx.Ops)
		return dims
	}))
	return rows
}

func (u *UI) memberIssue(gtx layout.Context, it core.ApprovalItem, st *firstMessageState, id string) layout.Dimensions {
	quote := strings.TrimSpace(it.Param(core.ParamIssueQuote))
	author := it.Param(core.ParamIssueAuthor)
	lines := strings.Split(quote, "\n")
	many := len(lines) > 3
	if many && !st.issueOpen {
		lines = lines[:3]
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, strings.Join(lines, "\n"))
			l.MaxLines = 0
			if !st.issueOpen {
				l.MaxLines = 3
			}
			return u.area(id+":issue", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(u.area(id+":issue-note", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "attached after the instruction, as "+author+" wrote it").Layout))}
				if many {
					label := "Show All"
					if st.issueOpen {
						label = "Show Less"
					}
					children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &st.showAll, id+":show-all", label, theme.TextSizeSmall)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
			})
		}),
	)
}
