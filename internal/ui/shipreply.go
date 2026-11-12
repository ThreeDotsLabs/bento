package ui

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shipReplyLine struct {
	tick    widget.Clickable
	resolve widget.Bool
	set     bool
}

func (st *shipState) reply(i int) *shipReplyLine {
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

func (u *UI) shipReplyBody(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions {
	lines := it.ShipReplies()
	posts := make([]post, 0, len(lines))
	for i, line := range lines {
		posts = append(posts, u.shipReplyPost(gtx, c, it, r, line, i == 0))
	}
	return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, u.area(stepSecID(it.RefOf(), "replies"), func(gtx layout.Context) layout.Dimensions {
		return u.postsBody(gtx, "ship:reply", posts)
	}))
}

func (u *UI) shipReplyPost(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow, line core.ShipReply, first bool) post {
	w := c.st.reply(line.Index)
	id := "ship:reply:" + strconv.Itoa(line.Index)
	open := c.card.Open() && !it.Off
	if !w.set || !open {
		w.resolve.Value, w.set = line.Resolve, true
	}
	if open && w.tick.Clicked(gtx) {
		off := "true"
		if line.Off {
			off = ""
		}
		u.sink.Push(core.EditApprovalItem{CardID: c.card.ID, ItemID: it.ID, Key: core.ShipReplyKey(line.Index, "off"), Value: off})
	}
	if open && w.resolve.Update(gtx) {
		u.sink.Push(core.EditApprovalItem{CardID: c.card.ID, ItemID: it.ID, Key: core.ShipReplyKey(line.Index, "resolve"), Value: strconv.FormatBool(w.resolve.Value)})
	}
	key := core.ShipReplyKey(line.Index, "body")
	ed, editable := u.fieldOf(c.card, it, r, key, true)
	ctx := line.Context
	if ctx.Answers == "" && line.Quote != "" {
		ctx.Answers, ctx.AnswersAuthor = line.Quote, line.QuoteAuthor
	}
	p := post{id: id, kind: line.Kind, number: line.Number, thread: line.Thread, replyTo: line.ReplyTo, ctx: ctx, wt: c.wt.ID,
		first: first, off: line.Off || it.Off, ed: ed, editable: editable && !line.Off,
		place: notePlace{card: c.card.ID, agent: u.callerOf(c.card), ref: it.RefOf(), field: key}}
	if c.card.Open() {
		p.tick = &w.tick
	}
	if line.Kind == core.KindReply {
		p.resolve, p.resolveEditable = &w.resolve, open && !line.Off
	}
	if newer, ok := it.Newer[key]; ok && c.card.Open() {
		p.under = append(p.under, func(gtx layout.Context) layout.Dimensions {
			return u.compareRow(gtx, c.card, r, id+":body", key, newer)
		})
	}
	if c.card.Open() {
		ref := it.RefOf()
		p.under = append(p.under, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipFieldNote(gtx, c, ref, key) })
		})
	}
	return p
}

func (u *UI) proseField(gtx layout.Context, id string, ed *widget.Editor, editable bool, maxH unit.Dp) layout.Dimensions {
	u.textField(ed, areaPane)
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	fillC := theme.Bg
	if !editable {
		fillC = theme.Surface
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(maxH))
	return u.boxPadded(gtx, border, fillC, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(36)
		es := material.Editor(u.th.Theme, ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
		return u.area(id, es.Layout)(gtx)
	})
}
