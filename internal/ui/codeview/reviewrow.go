package codeview

import (
	"image"
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *CodeView) ReviewOfOwn(it core.ApprovalItem) bool {
	return u.Pulls() != nil && core.ReviewOfOwn(it, uiview.ItemAuth(u.Pulls(), u.State(), it).Login)
}

func (u *CodeView) ReviewOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	id := uiview.RowLabel(card, it)
	n, _ := strconv.Atoi(it.Param("number"))
	ctx := core.PostContextOf(it.Param)
	var wt core.ID
	if _, w, _, ok := u.State().Pane(card.Caller); ok {
		wt = w.ID
	}
	w := uiview.HostOfItem(u.Pulls(), u.State(), it).Words
	ink := theme.Text
	if it.Off {
		ink = theme.TextFaint
	}
	field := func(key, label string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			ed, editable := u.FieldOf(card, it, r, key, true)
			return u.GithubRowField(gtx, card, it, r, id+":"+key, uiview.ParamField{Key: key, Label: label, Multi: true}, ed, editable && !it.Off)
		}
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.reviewHead(gtx, card, it, r, id, ink)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, u.Area(id+":sec:summary", field("body", "Summary")))
		}),
	}
	count, _ := strconv.Atoi(it.Param(core.ReviewParamComments))
	comments := make([]layout.FlexChild, 0, 3*count)
	for i := range count {
		i := i
		key := core.ReviewCommentKey(i, "body")
		comments = append(comments,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Left: 58}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, uiview.ReviewWhere(it, i)).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				code := core.ReviewCommentCode(it, i)
				if len(code) == 0 {
					return layout.Inset{Top: 2, Left: 58}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Code snippet wasn't loaded — open in the "+w.Short+" tab to view it").Layout)
				}
				line, _ := strconv.Atoi(it.Param(core.ReviewCommentKey(i, "line")))
				return layout.Inset{Top: 4, Left: 58}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.PostCode(gtx, id+":comment:"+strconv.Itoa(i), core.PostContext{Code: code, Line: line})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, field(key, "Comment"))
			}),
		)
		if newer, ok := it.Newer[key]; ok && card.Open() {
			comments = append(comments, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CompareRow(gtx, card, r, id+":"+key, key, newer)
			}))
		}
	}
	if count > 0 {
		rows = append(rows, layout.Rigid(u.Area(id+":sec:comments", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, comments...)
		})))
	} else {
		rows = append(rows, layout.Rigid(u.Area(id+":sec:comments", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Left: 58}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No inline comments — only the verdict and summary will be posted").Layout)
		})))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10}.Layout(gtx, u.Area(id+":sec:verdict", func(gtx layout.Context) layout.Dimensions {
			return u.reviewVerdict(gtx, card, it, r, id)
		}))
	}))
	if u.ReviewOfOwn(it) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			opened := "You opened " + w.Ref(n)
			if n <= 0 {
				opened = "You opened this " + w.PR
			}
			text := opened + ": " + w.Site + " doesn't allow approving or requesting changes on your own " + w.PR + "."
			ink := theme.Danger
			if it.Param(core.ReviewParamEvent) == "COMMENT" {
				text = opened + ": " + w.Site + " only allows Comment on your own " + w.PR + "."
				ink = theme.TextDim
			}
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 2
			return layout.Inset{Top: 4, Left: 58}.Layout(gtx, u.Area(id+":sec:own", l.Layout))
		}))
	}
	if newer, ok := it.Newer["body"]; ok && card.Open() {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CompareRow(gtx, card, r, id+":body", "body", newer)
		}))
	}
	if sug := u.RowSuggestion(card, it, r, id, large, 58); sug != nil {
		rows = append(rows, layout.Rigid(sug))
	}
	return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.PostsHead(gtx, id+":on:"+strconv.Itoa(n), n, ctx, wt, it, false, []string{id})
					})
				}),
				layout.Rigid(kit.Hline(theme.BorderLight)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					})
				}),
			)
		})
	})
}

func (u *CodeView) reviewHead(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, ink kit.Colour) layout.Dimensions {
	size := unit.Dp(16)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !card.Open() {
				return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
			}
			tick := u.TickBox(&r.Tick, id+":tick", !it.Off, kit.WordsElsewhere())
			tick.Room = size
			return tick.Layout(gtx)
		}),
		kit.Hspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, it.Title)
			l.MaxLines = 1
			words := u.Area(id+":title", l.Layout)
			if card.Open() {
				words = kit.TickPress(&r.Tick, words)
			}
			return words(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !card.Open() || it.Suggestion != "" || u.NoteHere(card, it.RefOf()) {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.Suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
			})
		}),
	)
}

func (u *CodeView) reviewVerdict(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Dimensions {
	on := slices.IndexFunc(core.ReviewEvents, func(e struct{ Event, Words string }) bool { return e.Event == it.Param(core.ReviewParamEvent) })
	clicks := make([]*widget.Clickable, len(core.ReviewEvents))
	words, values := make([]string, len(core.ReviewEvents)), make([]string, len(core.ReviewEvents))
	for i, e := range core.ReviewEvents {
		clicks[i], words[i], values[i] = &r.Event[i], e.Words, e.Event
	}
	var offs []string
	if u.ReviewOfOwn(it) {
		w := uiview.HostOfItem(u.Pulls(), u.State(), it).Words
		offs = make([]string, len(core.ReviewEvents))
		for i, e := range core.ReviewEvents {
			switch e.Event {
			case "APPROVE":
				offs[i] = w.Site + " doesn't let you approve your own " + w.PR
			case "REQUEST_CHANGES":
				offs[i] = w.Site + " doesn't let you request changes on your own " + w.PR
			}
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Review").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SegmentedOff(gtx, kit.ButtonSmall, id+":event", clicks, words, values, offs, on)
		}),
		kit.Hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "posted with the comments above, in one review")
			l.MaxLines = 2
			return l.Layout(gtx)
		}),
	)
}
