package shipview

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type shipReplyLine struct {
	tick    widget.Clickable
	resolve widget.Bool
	set     bool
}

func (st *ShipState) reply(i int) *shipReplyLine {
	if st.replies == nil {
		st.replies = map[int]*shipReplyLine{}
	}
	l, ok := st.replies[i]
	if !ok {
		l = &shipReplyLine{}
		st.replies[i] = l
	}
	return l
}

func (u *ShipView) ShipReplyBody(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions {
	lines := it.ShipReplies()
	rows := c.St.replyRows[:0]
	for _, line := range lines {
		rows = append(rows, u.shipReplyRow(gtx, c, it, r, line))
	}
	c.St.replyRows = rows
	kindW := c.St.replyCol.Width(u.MenusOf(), gtx, rows)
	return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, u.Area(uiview.StepSecID(it.RefOf(), "replies"), func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(rows))
		for i := range rows {
			if i > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, true) }))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return asksheet.DrawRow(u.MenusOf(), gtx, "ship:reply", &rows[i], true, kindW)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}))
}

func (u *ShipView) shipReplyRow(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow, line core.ShipReply) asksheet.Row {
	w := c.St.reply(line.Index)
	id := "ship:reply:" + strconv.Itoa(line.Index)
	open := c.Card.Open() && !it.Off
	if !w.set || !open {
		w.resolve.Value, w.set = line.Resolve, true
	}
	if open && w.tick.Clicked(gtx) {
		off := "true"
		if line.Off {
			off = ""
		}
		u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Key: core.ShipReplyKey(line.Index, "off"), Value: off})
	}
	if open && w.resolve.Update(gtx) {
		u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Key: core.ShipReplyKey(line.Index, "resolve"), Value: strconv.FormatBool(w.resolve.Value)})
	}
	key := core.ShipReplyKey(line.Index, "body")
	ctx := line.Context
	if ctx.Answers == "" && line.Quote != "" {
		ctx.Answers, ctx.AnswersAuthor = line.Quote, line.QuoteAuthor
	}
	on := u.WordsOf(c.Wt.ID).Ref(line.Number)
	row := asksheet.Row{ID: strconv.Itoa(line.Index), Kind: "Comment", Prefix: "on ", Value: on, Sub: postSub(ctx), Faint: line.Off || it.Off}
	switch {
	case line.Kind == core.KindReply || ctx.AnswersAuthor != "":
		row.Kind, row.Prefix, row.Value = "Reply", "to ", kit.CmpOr(ctx.AnswersAuthor, "the thread")+" on "+on
	case ctx.OnTitle != "":
		row.Value = on + ", " + ctx.OnTitle
	}
	if c.Card.Open() {
		row.Check = asksheet.Check{Click: &w.tick, On: !line.Off}
	}
	lineIt := it
	lineIt.Off = it.Off || line.Off
	var below []layout.FlexChild
	if ctx.Answers != "" {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.lookAnswers(gtx, id+":answers", ctx.Answers)
		}))
	}
	below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.lookText(gtx, c.Card, lineIt, r, key, id+":body", "Nothing written")
		})
	}))
	if newer, ok := it.Newer[key]; ok && c.Card.Open() {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CompareRow(gtx, c.Card, r, id+":body", key, newer)
		}))
	}
	if line.Kind == core.KindReply && line.Thread != "" {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return asksheet.TickLine(u.MenusOf(), gtx, &w.resolve, id+":resolve", "Resolve the thread", !open || line.Off)
			})
		}))
	}
	if c.Card.Open() {
		ref := it.RefOf()
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.ShipFieldNote(gtx, c, ref, key) })
		}))
	}
	row.Below = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, below...)
	}
	return row
}

func (u *ShipView) proseField(gtx layout.Context, id string, ed *widget.Editor, editable bool, maxH unit.Dp) layout.Dimensions {
	u.TextField(ed, uiview.AreaPane)
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	fillC := theme.Bg
	if !editable {
		fillC = theme.Surface
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(maxH))
	return u.BoxPadded(gtx, border, fillC, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(36)
		es := material.Editor(u.Th.Theme, ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
}
