package ui

import (
	"image"
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var replySections = []rowSection{{name: "thread"}, {name: "text"}, {name: "as"}}

var commentSections = []rowSection{{name: "on"}, {name: "conversation"}, {name: "text"}, {name: "as"}}

var reviewSections = []rowSection{
	{name: "on"}, {name: "as"}, {name: "summary"}, {name: "comments"}, {name: "verdict"},
	{name: "own", shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return u.reviewOfOwn(it) }},
}

func (u *UI) reviewOfOwn(it core.ApprovalItem) bool {
	return u.pulls != nil && core.ReviewOfOwn(it, u.pulls.GitHubAuth().Login)
}

func (u *UI) reviewOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, large)
	u.rowInput(gtx, card, it, r)
	id := rowLabel(card, it)
	n, _ := strconv.Atoi(it.Param("number"))
	ctx := core.PostContextOf(it.Param)
	var wt core.ID
	if _, w, _, ok := u.state.Pane(card.Caller); ok {
		wt = w.ID
	}
	ink := theme.Text
	if it.Off {
		ink = theme.TextFaint
	}
	field := func(key, label string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			ed, editable := u.fieldOf(card, it, r, key, true)
			return u.githubRowField(gtx, card, it, r, id+":"+key, paramField{key, label, true}, ed, editable && !it.Off)
		}
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.reviewHead(gtx, card, it, r, id, ink)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, u.area(id+":sec:summary", field("body", "Summary")))
		}),
	}
	count, _ := strconv.Atoi(it.Param(core.ReviewParamComments))
	comments := make([]layout.FlexChild, 0, 3*count)
	for i := range count {
		i := i
		key := core.ReviewCommentKey(i, "body")
		comments = append(comments,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Left: 58}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, reviewWhere(it, i)).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				code := core.ReviewCommentCode(it, i)
				if len(code) == 0 {
					return layout.Inset{Top: 2, Left: 58}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "its code wasn't read when this was staged: Open in PR Tab shows it").Layout)
				}
				line, _ := strconv.Atoi(it.Param(core.ReviewCommentKey(i, "line")))
				return layout.Inset{Top: 4, Left: 58}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.postCode(gtx, id+":comment:"+strconv.Itoa(i), core.PostContext{Code: code, Line: line})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, field(key, "Comment"))
			}),
		)
		if newer, ok := it.Newer[key]; ok && card.Open() {
			comments = append(comments, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.compareRow(gtx, card, r, id+":"+key, key, newer)
			}))
		}
	}
	if count > 0 {
		rows = append(rows, layout.Rigid(u.area(id+":sec:comments", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, comments...)
		})))
	} else {
		rows = append(rows, layout.Rigid(u.area(id+":sec:comments", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Left: 58}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "no inline comments: the verdict and the summary go alone").Layout)
		})))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10}.Layout(gtx, u.area(id+":sec:verdict", func(gtx layout.Context) layout.Dimensions {
			return u.reviewVerdict(gtx, card, it, r, id)
		}))
	}))
	if u.reviewOfOwn(it) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			opened := "You opened " + postNumber(n)
			if n <= 0 {
				opened = "You open this pull request"
			}
			text := opened + ": GitHub doesn't let you approve your own pull request. It refuses the review."
			ink := theme.Danger
			if it.Param(core.ReviewParamEvent) != "APPROVE" {
				text = opened + ": GitHub doesn't let you approve your own pull request, so Approve would be refused."
				ink = theme.TextDim
			}
			l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 2
			return layout.Inset{Top: 4, Left: 58}.Layout(gtx, u.area(id+":sec:own", l.Layout))
		}))
	}
	if newer, ok := it.Newer["body"]; ok && card.Open() {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.compareRow(gtx, card, r, id+":body", "body", newer)
		}))
	}
	if sug := u.rowSuggestion(card, it, r, id, large, 58); sug != nil {
		rows = append(rows, layout.Rigid(sug))
	}
	return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.postsHead(gtx, id+":on:"+strconv.Itoa(n), n, ctx, wt, false, []string{id})
					})
				}),
				layout.Rigid(hline(theme.BorderLight)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					})
				}),
			)
		})
	})
}

func (u *UI) reviewHead(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string, ink colour) layout.Dimensions {
	size := unit.Dp(16)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !card.Open() {
				return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
			}
			ic, tint := u.icons.checked, theme.Accent
			if it.Off {
				ic, tint = u.icons.unchecked, theme.TextDim
			}
			return r.tick.Layout(gtx, labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, ic, size, tint)
			}))
		}),
		hspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIMedium, theme.TextSizeNote, ink, it.Title)
			l.MaxLines = 1
			return u.area(id+":title", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !card.Open() || it.Suggestion != "" || u.noteHere(card, it.RefOf()) {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &r.suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
			})
		}),
	)
}

func (u *UI) reviewVerdict(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string) layout.Dimensions {
	on := slices.IndexFunc(core.ReviewEvents, func(e struct{ Event, Words string }) bool { return e.Event == it.Param(core.ReviewParamEvent) })
	clicks := make([]*widget.Clickable, len(core.ReviewEvents))
	words, values := make([]string, len(core.ReviewEvents)), make([]string, len(core.ReviewEvents))
	for i, e := range core.ReviewEvents {
		clicks[i], words[i], values[i] = &r.event[i], e.Words, e.Event
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Review").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.segmentedSmall(gtx, id+":event", clicks, words, values, on)
		}),
		hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "posted with the comments above, in one review")
			l.MaxLines = 2
			return l.Layout(gtx)
		}),
	)
}
