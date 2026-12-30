package shipview

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) LookPost(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	cw := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	prefix := "card:" + string(card.Caller)
	id := prefix + ":row:" + string(it.ID)
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large}
	x := &r.View
	ctx := core.PostContextOf(it.Param)
	if ctx.Answers == "" && it.Param(core.CommentParamQuote) != "" {
		ctx.Answers, ctx.AnswersAuthor = it.Param(core.CommentParamQuote), it.Param(core.CommentParamQuoteAuthor)
	}
	on := u.postOn(card, it)
	reply := it.Kind == core.KindReply || it.Param(core.CommentParamReplyTo) != "" || ctx.AnswersAuthor != ""
	r.Look = asksheet.Row{ID: string(it.ID), Kind: "Comment", Prefix: "on ", Value: kit.CmpOr(on, it.Title), Faint: it.Off, Facts: r.Look.Facts[:0]}
	row := &r.Look
	switch {
	case reply && ctx.AnswersAuthor != "" && on != "":
		row.Kind, row.Prefix, row.Value = "Reply", "to ", ctx.AnswersAuthor+" on "+on
	case reply && ctx.AnswersAuthor != "":
		row.Kind, row.Prefix, row.Value = "Reply", "to ", ctx.AnswersAuthor
	case reply:
		row.Kind = "Reply"
	case ctx.OnTitle != "" && on != "":
		row.Value = on + ", " + ctx.OnTitle
	}
	row.Sub = postSub(ctx)
	if cw.LookTicks {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	below := u.postBelow(card, it, r, id, x, ctx)
	row.Below = func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unitOf(gtx, cw.LookKindW) + asksheet.KindGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, below...)
		})
	}
	sec := "on"
	if it.Kind == core.KindReply {
		sec = "thread"
	}
	return u.Area(x.SecID(sec, ""), func(gtx layout.Context) layout.Dimensions {
		return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
	})(gtx)
}

func (u *ShipView) postBelow(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, x *uiview.RowView, ctx core.PostContext) []layout.FlexChild {
	var below []layout.FlexChild
	if ctx.Answers != "" {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.lookAnswers(gtx, id+":answers", ctx.Answers)
		}))
	}
	below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, u.Area(x.SecID("text", ""), func(gtx layout.Context) layout.Dimensions {
			return u.lookText(gtx, card, it, r, "body", id+":body", "Nothing written")
		}))
	}))
	if newer, ok := it.Newer["body"]; ok && card.Open() {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CompareRow(gtx, card, r, id+":body", "body", newer)
		}))
	}
	if it.Kind == core.KindReply && it.Param("thread") != "" {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return asksheet.TickLine(u.MenusOf(), gtx, &r.Resolve, id+":resolve", "Resolve the thread", it.Off)
			})
		}))
	}
	return below
}

func (u *ShipView) postOn(card core.ApprovalCard, it core.ApprovalItem) string {
	n := it.Param("number")
	if n == "" {
		return ""
	}
	mark := u.hostOfItem(it).Words.RefMark
	if core.PostContextOf(it.Param).OnIssue {
		mark = "#"
	}
	if repo := it.Param(core.CommentParamRepo); repo != "" && !u.callerSpace(card, it) {
		return core.RepoRefName(repo) + mark + n
	}
	return mark + n
}

func (u *ShipView) callerSpace(card core.ApprovalCard, it core.ApprovalItem) bool {
	sp, _, _, ok := u.State().Pane(card.Caller)
	return ok && (it.Param("space") == "" || core.ID(it.Param("space")) == sp.ID)
}

func postSub(ctx core.PostContext) string {
	var parts []string
	if ctx.Path != "" {
		where := ctx.Path
		if ctx.Line > 0 {
			where += ":" + strconv.Itoa(ctx.Line)
		}
		parts = append(parts, where)
	}
	if ctx.OnState != "" && ctx.OnState != "open" {
		state := ctx.OnState
		if ctx.OnRefs != "" {
			state += " · " + ctx.OnRefs
		}
		parts = append(parts, state)
	}
	return strings.Join(parts, " · ")
}

func (u *ShipView) lookAnswers(gtx layout.Context, id, answers string) layout.Dimensions {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "“"+uiview.FirstLineOf(answers)+"”")
		l.MaxLines = 2
		return l.Layout(gtx)
	})(gtx)
}

func (u *ShipView) lookText(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, param, id, empty string) layout.Dimensions {
	text := it.Param(param)
	rf, has := postRowFilesOf(card, it, param, card.Open() && !it.Off && slices.Contains(it.Editable, core.ParamAttachments))
	if has && !it.Off {
		defer u.withRowFiles(id, rf, has)()
		if u.filesTookClick(gtx, rf) && r.Texts[param] != nil {
			r.Texts[param].Clicked(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.lookTextOnly(gtx, card, it, r, param, id, empty, text)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.filesLine(gtx, id, rf, u.filesRepo(it))
			}),
		)
	}
	return u.lookTextOnly(gtx, card, it, r, param, id, empty, text)
}

func (u *ShipView) lookTextOnly(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, param, id, empty, text string) layout.Dimensions {
	return u.ClickToEdit(gtx, card, it, r, param, id, kit.FieldWords, func(gtx layout.Context) layout.Dimensions {
		switch {
		case strings.TrimSpace(text) == "":
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, empty).Layout(gtx)
		case it.Off:
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		}
		return u.Markdown(gtx, id+":preview", text, u.cardLinks(card))
	})
}

func (u *ShipView) LookPlainText(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, param, id string, mono bool) layout.Dimensions {
	text := it.Param(param)
	holds := kit.FieldWords
	if mono {
		holds = kit.FieldCode
	}
	return u.ClickToEdit(gtx, card, it, r, param, id, holds, func(gtx layout.Context) layout.Dimensions {
		face, size, ink := theme.FontUI, theme.TextSize, theme.Text
		if mono {
			face, size = theme.FontMono, theme.TextSizeMono
		}
		if it.Off {
			ink = theme.TextFaint
		}
		l := u.Label(face, size, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	})
}

func (u *ShipView) ClickToEdit(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, param, id string, holds kit.FieldText, words layout.Widget) layout.Dimensions {
	ed, editable := u.FieldOf(card, it, r, param, true)
	editable = editable && !it.Off
	if r.Texts == nil {
		r.Texts = map[string]*widget.Clickable{}
	}
	c, ok := r.Texts[param]
	if !ok {
		c = &widget.Clickable{}
		r.Texts[param] = c
	}
	if r.EditKey == param {
		focused := gtx.Focused(ed)
		switch {
		case r.EditFocused && !focused:
			r.EditKey, r.EditFocused = "", false
		case focused:
			r.EditFocused = true
		default:
			gtx.Execute(key.FocusCmd{Tag: ed})
		}
	}
	if r.EditKey == param && editable {
		return u.shipFieldIn(gtx, id, ed, editable, holds, 160, uiview.AreaConcierge)
	}
	if !editable {
		return u.Area(id, words)(gtx)
	}
	clicked := c.Clicked(gtx)
	dims := c.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorText.Add(gtx.Ops)
		return words(gtx)
	}))
	if clicked && u.MdSelection(id+":preview") == "" && !u.MdFollowedLink() {
		r.EditKey, r.EditFocused = param, false
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (u *ShipView) LookReview(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	cw := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	prefix := "card:" + string(card.Caller)
	id := prefix + ":row:" + string(it.ID)
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large}
	x := &r.View
	ctx := core.PostContextOf(it.Param)
	on := u.postOn(card, it)
	if on != "" && ctx.OnTitle != "" {
		on += ", " + ctx.OnTitle
	}
	event := it.Param(core.ReviewParamEvent)
	verdict := kit.CmpOr(core.ReviewEventWords(event), "Comment")
	r.Look = asksheet.Row{ID: string(it.ID), Kind: "Review", Value: verdict + " on " + kit.CmpOr(on, "the "+u.hostOfItem(it).Words.PR), Faint: it.Off, Facts: r.Look.Facts[:0]}
	row := &r.Look
	if cw.LookTicks {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	if card.Open() && !it.Off && slices.Contains(it.Editable, core.ReviewParamEvent) {
		row.Field = func(gtx layout.Context) layout.Dimensions {
			return u.reviewVerdictValue(gtx, card, it, r, id, row.Value)
		}
	}
	below := u.reviewBelow(card, it, r, id, x)
	row.Below = func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unitOf(gtx, cw.LookKindW) + asksheet.KindGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, below...)
		})
	}
	return u.Area(x.SecID("on", ""), func(gtx layout.Context) layout.Dimensions {
		return u.Area(x.SecID("verdict", ""), func(gtx layout.Context) layout.Dimensions {
			return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
		})(gtx)
	})(gtx)
}

func (u *ShipView) reviewBelow(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, x *uiview.RowView) []layout.FlexChild {
	var below []layout.FlexChild
	if u.ReviewOfOwnPR(it) {
		below = append(below, layout.Rigid(u.Area(x.SecID("own", ""), func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.reviewOwnWords(it))
			l.MaxLines = 2
			return layout.Inset{Bottom: 4}.Layout(gtx, l.Layout)
		})))
	}
	below = append(below, layout.Rigid(u.Area(x.SecID("summary", ""), func(gtx layout.Context) layout.Dimensions {
		return u.lookText(gtx, card, it, r, "body", id+":body", "No summary: only the verdict and comments will be posted")
	})))
	if newer, ok := it.Newer["body"]; ok && card.Open() {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CompareRow(gtx, card, r, id+":body", "body", newer)
		}))
	}
	count, _ := strconv.Atoi(it.Param(core.ReviewParamComments))
	comments := make([]layout.FlexChild, 0, count)
	for i := range count {
		comments = append(comments, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.lookReviewComment(gtx, card, it, r, id, i)
		}))
	}
	below = append(below, layout.Rigid(u.Area(x.SecID("comments", ""), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, comments...)
	})))
	return below
}

func (u *ShipView) ReviewOfOwnPR(it core.ApprovalItem) bool {
	return u.Pulls() != nil && core.ReviewOfOwn(it, u.itemAuth(it).Login)
}

func (u *ShipView) reviewOwnWords(it core.ApprovalItem) string {
	w := u.hostOfItem(it).Words
	n := atoiOf(it.Param("number"))
	opened := "You opened " + w.Ref(n)
	if n == 0 {
		opened = "You opened this " + w.PR
	}
	if it.Param(core.ReviewParamEvent) != "COMMENT" {
		return opened + ": " + w.Site + " refuses your approval or request for changes on it"
	}
	return opened + ": " + w.Site + " doesn't let you approve it or request changes, only comment"
}

func atoiOf(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func (u *ShipView) reviewVerdictValue(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id, value string) layout.Dimensions {
	r.Verdict.Area.Activation = pointer.ButtonPrimary
	now := it.Param(core.ReviewParamEvent)
	width := gtx.Constraints.Max.X
	trigger := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return u.Area(id+":event", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, value)
			l.MaxLines = 0
			return kit.ValueFace(gtx, &r.Verdict.Over, r.Verdict.IsOpen(), l.Layout)
		})(gtx)
	}
	return u.Area(id+":value", func(gtx layout.Context) layout.Dimensions {
		return r.Verdict.LayoutLazy(u.MenusOf(), gtx, trigger, func() []menus.MenuItem {
			items := make([]menus.MenuItem, 0, len(core.ReviewEvents))
			own := u.ReviewOfOwnPR(it)
			w := u.hostOfItem(it).Words
			for _, e := range core.ReviewEvents {
				item := menus.MenuItem{Id: id + ":event:" + e.Event, Label: e.Words, Radio: true, Ticked: e.Event == now, Action: func() {
					if e.Event != now {
						u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ReviewParamEvent, Value: e.Event})
					}
				}}
				if own && e.Event != "COMMENT" {
					item.Disabled, item.Action = true, nil
					item.Line = w.Site + " doesn't let you approve or request changes on your own " + w.PR
				}
				items = append(items, item)
			}
			return items
		})
	})(gtx)
}

func (u *ShipView) lookReviewComment(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, i int) layout.Dimensions {
	param := core.ReviewCommentKey(i, "body")
	cid := id + ":comment:" + strconv.Itoa(i)
	code := core.ReviewCommentCode(it, i)
	line, _ := strconv.Atoi(it.Param(core.ReviewCommentKey(i, "line")))
	if len(code) > 2 {
		code = code[len(code)-2:]
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area(cid+":where", uiview.ReviewWhere(u.Kit, it, i))(gtx)
		}),
	}
	if len(code) > 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.PostCode(gtx, cid, core.PostContext{Code: code, Line: line})
			})
		}))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.lookText(gtx, card, it, r, param, id+":"+param, "Nothing written")
		})
	}))
	if newer, ok := it.Newer[param]; ok && card.Open() {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CompareRow(gtx, card, r, id+":"+param, param, newer)
		}))
	}
	return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func unitOf(gtx layout.Context, px int) unit.Dp { return unit.Dp(float32(px) / gtx.Metric.PxPerDp) }
