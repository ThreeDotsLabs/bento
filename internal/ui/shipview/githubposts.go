package shipview

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const postsPromise = "Nothing here posts before you approve"

const postResolveWidth unit.Dp = 64

type Post struct {
	id              string
	kind            core.ApprovalKind
	number          int
	thread          string
	replyTo         string
	ctx             core.PostContext
	wt              core.ID
	item            core.ApprovalItem
	words           forge.Words
	first           bool
	tick            *widget.Clickable
	off             bool
	resolve         *widget.Bool
	resolveEditable bool
	ed              *widget.Editor
	editable        bool
	place           uiview.NotePlace
	suggest         layout.Widget
	under           []layout.Widget
	status          layout.Widget
	files           postRowFiles
	hasFiles        bool
	repo            string
}

type PostState struct {
	disclose, openThread widget.Clickable
	open, set            bool
	text                 uiview.WritePreview
}

func (u *ShipView) postStateOf(id string, first bool) *PostState {
	if u.PostStates == nil {
		u.PostStates = map[string]*PostState{}
	}
	st, ok := u.PostStates[id]
	if !ok {
		st = &PostState{open: first}
		st.text.Preview = true
		u.PostStates[id] = st
	}
	return st
}

func (u *ShipView) postClick(id string) *widget.Clickable {
	if u.PostClicks == nil {
		u.PostClicks = map[string]*widget.Clickable{}
	}
	c, ok := u.PostClicks[id]
	if !ok {
		c = &widget.Clickable{}
		u.PostClicks[id] = c
	}
	return c
}

func (p Post) ref() string {
	if p.ctx.OnIssue {
		return "#" + strconv.Itoa(p.number)
	}
	return p.words.Ref(p.number)
}

func postWords(p Post) (kind, place string, mono bool) {
	switch {
	case p.kind == core.KindReply:
		return "Reply in thread", kit.CmpOr(p.ctx.Where(), p.ref()), p.ctx.Where() != ""
	case p.replyTo != "":
		return "Reply to comment", p.ctx.AnswersAuthor, false
	case p.ctx.OnIssue:
		return "Comment on issue", p.ref(), false
	}
	if p.number <= 0 {
		return "Comment on " + p.words.Short, "", false
	}
	return "Comment on " + p.words.Short, p.ref(), false
}

func (u *ShipView) postRow(gtx layout.Context, p Post) layout.Dimensions {
	st := u.postStateOf(p.id, p.first)
	hasContext := p.ctx.Answers != "" || len(p.ctx.Code) > 0 || len(p.ctx.Last) > 0
	if st.disclose.Clicked(gtx) && hasContext {
		st.open = !st.open
	}
	if st.openThread.Clicked(gtx) && p.thread != "" {
		u.openThread(p.wt, p.number, p.thread)
	}
	ink := theme.Text
	if p.off {
		ink = theme.TextFaint
	}
	kind, place, mono := postWords(p)
	lead := func(gtx layout.Context) layout.Dimensions {
		size := unit.Dp(16)
		switch {
		case p.status != nil:
			return p.status(gtx)
		case p.tick == nil:
			return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
		}
		ic, tint := u.Icons().Checked, theme.Accent
		if p.off {
			ic, tint = u.Icons().Unchecked, theme.TextDim
		}
		return p.tick.Layout(gtx, kit.Labelled(p.id+":tick", func(gtx layout.Context) layout.Dimensions {
			if held := u.Held(p.tick, p.id+":tick"); held || p.tick.Hovered() {
				kit.FillRoundRect(gtx, image.Pt(gtx.Dp(size), gtx.Dp(size)), kit.StateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), gtx.Dp(theme.Radius))
			}
			return kit.SmallIconColour(gtx, ic, size, tint)
		}))
	}
	chevron := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(theme.IconChevron)
		if !hasContext {
			return layout.Dimensions{Size: image.Pt(size, size)}
		}
		ic := u.Icons().Collapsed
		if st.open {
			ic = u.Icons().Expanded
		}
		return st.disclose.Layout(gtx, kit.Labelled(p.id+":disclose", func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextDim)
		}))
	}
	head := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(lead),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(chevron),
			kit.Hspace(4),
			layout.Rigid(u.Area(p.id+":kind", u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, kind).Layout)),
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			var line []layout.FlexChild
			if place != "" {
				font, size := theme.FontUI, theme.TextSizeNote
				if mono {
					font, size = theme.FontMono, theme.TextSizeSmall
				}
				line = append(line,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(font, size, theme.TextDim, place)
						l.MaxLines = 1
						return u.Area(p.id+":place", l.Layout)(gtx)
					}))
			}
			line = append(line, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				preview := postPreview(p)
				if st.open && hasContext || preview == "" {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, preview)
					l.MaxLines = 1
					return u.Area(p.id+":sec:"+postAnswersSection(p.kind), u.Area(p.id+":preview", l.Layout))(gtx)
				})
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, line...)
		}))
		if p.suggest != nil {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad}.Layout(gtx, p.suggest)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.postResolve(gtx, p) }))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	indent := unit.Dp(16) + theme.PadSmall + theme.IconChevron + 4
	body := []layout.FlexChild{layout.Rigid(head)}
	in := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: indent, Right: postResolveWidth, Top: 6}.Layout(gtx, w)
		})
	}
	if st.open && hasContext {
		body = append(body, in(u.Area(p.id+":sec:"+postAnswersSection(p.kind), func(gtx layout.Context) layout.Dimensions { return u.postAnswers(gtx, p, st) })))
	}
	if p.ed != nil {
		body = append(body, in(u.Area(p.id+":sec:text", func(gtx layout.Context) layout.Dimensions {
			p.ed.ReadOnly = !p.editable
			defer u.withRowFiles(p.id+":body", p.files, p.hasFiles)()
			return u.githubTextField(gtx, p.id+":body", p.place, &st.text, p.ed, p.editable, 120, u.linksOf(p.wt))
		})))
		if p.hasFiles {
			body = append(body, in(func(gtx layout.Context) layout.Dimensions {
				return u.filesLine(gtx, p.id+":body", p.files, p.repo)
			}))
		}
	}
	for _, w := range p.under {
		body = append(body, in(w))
	}
	return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
	})
}

func (u *ShipView) postResolve(gtx layout.Context, p Post) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(postResolveWidth), gtx.Dp(postResolveWidth)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		switch {
		case p.kind != core.KindReply || p.resolve == nil:
			return u.Area(p.id+":resolve:none", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "—").Layout)(gtx)
		case p.resolveEditable:
			cb := material.CheckBox(u.Th.Theme, p.resolve, "")
			cb.IconColor, cb.Color, cb.Size = theme.Accent, theme.TextDim, 16
			return u.Area(p.id+":resolve", cb.Layout)(gtx)
		}
		ic, tint := u.Icons().Unchecked, theme.TextFaint
		if p.resolve.Value {
			ic = u.Icons().Checked
		}
		state := "off"
		if p.resolve.Value {
			state = "on"
		}
		return u.Area(p.id+":resolve:"+state, func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, ic, 16, tint) })(gtx)
	})
}

func (u *ShipView) postAnswers(gtx layout.Context, p Post, st *PostState) layout.Dimensions {
	c := p.ctx
	return u.BoxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		var rows []layout.FlexChild
		if c.Answers != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				who := c.AnswersAuthor
				if s := uiview.Ago(gtx.Now, c.AnswersAt); s != "" && !c.AnswersAt.IsZero() {
					who += " · " + s
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Area(p.id+":answers-who", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, who).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if p.thread == "" {
							return layout.Dimensions{}
						}
						return u.LinkSized(gtx, &st.openThread, p.id+":open-thread", "Open Thread", theme.TextSizeSmall)
					}),
				)
			}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, strings.TrimSpace(c.Answers))
					l.MaxLines = 6
					return u.Area(p.id+":answers", l.Layout)(gtx)
				})
			}))
		}
		if len(c.Code) > 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.PostCode(gtx, p.id, c)
				})
			}))
		}
		if c.Answers == "" && len(c.Last) > 0 {
			rows = append(rows, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, LastWords(len(c.Last))+" on "+p.ref()).Layout))
			for i, cm := range c.Last {
				i, cm := i, cm
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								who := cm.Author
								if s := uiview.Ago(gtx.Now, cm.At); s != "" && !cm.At.IsZero() {
									who += " · " + s
								}
								return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, who).Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, strings.TrimSpace(cm.Body))
								l.MaxLines = 4
								return u.Area(p.id+":last:"+strconv.Itoa(i), l.Layout)(gtx)
							}),
						)
					})
				}))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *ShipView) PostCode(gtx layout.Context, id string, c core.PostContext) layout.Dimensions {
	return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		rows := make([]layout.FlexChild, 0, len(c.Code))
		for _, l := range c.Code {
			l := l
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 6, Right: 6, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(28)
							return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, strconv.Itoa(l.No)).Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							lb := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, strings.ReplaceAll(l.Text, "\t", "    "))
							lb.MaxLines = 1
							return lb.Layout(gtx)
						}),
					)
				})
				call := m.Stop()
				if l.No == c.Line {
					kit.FillRect(gtx, dims.Size, theme.Selected)
				}
				call.Add(gtx.Ops)
				return dims
			}))
		}
		return u.Area(id+":code", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	})
}

func postPreview(p Post) string {
	c := p.ctx
	switch {
	case c.Answers != "":
		preview := strconv.Quote(uiview.FirstLineOf(c.Answers))
		if p.kind == core.KindReply && c.AnswersAuthor != "" {
			preview = c.AnswersAuthor + ": " + preview
		}
		return preview
	case len(c.Last) > 0:
		last := c.Last[len(c.Last)-1]
		return "last: " + last.Author + ": " + strconv.Quote(uiview.FirstLineOf(last.Body))
	case p.kind == core.KindReply:
		return "the thread wasn't read when this was staged: Open in PR Tab shows it"
	case p.number <= 0:
		return "it posts once the step above opens it"
	case c.OnTitle != "":
		return "no comments yet"
	}
	return p.ref() + " wasn't read when this was staged"
}

func postAnswersSection(k core.ApprovalKind) string {
	if k == core.KindReply {
		return "thread"
	}
	return "conversation"
}

func (u *ShipView) PostsHead(gtx layout.Context, id string, number int, c core.PostContext, wt core.ID, on core.ApprovalItem, resolves bool, rows []string) layout.Dimensions {
	open := u.postClick(id + ":open")
	if open.Clicked(gtx) {
		switch {
		case c.OnIssue && c.OnURL != "" && u.Pulls() != nil:
			u.Pulls().OpenURL(c.OnURL)
		case !c.OnIssue && wt != "":
			u.openThread(wt, number, "")
		}
	}
	icon, tint := u.Icons().Pr, theme.PROpen
	if c.OnIssue {
		icon = u.Icons().Todo
	}
	num := ""
	switch {
	case number > 0 && c.OnIssue:
		num = "#" + strconv.Itoa(number)
	case number > 0:
		num = u.hostOfItem(on).Words.Ref(number)
	}
	title := uiview.JoinNonEmpty(" ", num, c.OnTitle)
	as := u.postsAsOn(on)
	note := c.OnRefs
	if c.OnIssue {
		note = "issue"
	}
	if number <= 0 && !c.OnIssue {
		note, wt = uiview.JoinNonEmpty(" · ", "not open yet", note), ""
	}
	if c.OnState != "" {
		note = uiview.JoinNonEmpty(" · ", c.OnState, note)
	}
	return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, icon, theme.IconInline, tint)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				titleW := func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, title)
					l.MaxLines = 1
					w := u.Area(id, l.Layout)
					for _, r := range rows {
						w = u.Area(r+":sec:on", w)
					}
					return w(gtx)
				}
				noteW := func(gtx layout.Context) layout.Dimensions { return u.postsHeadNote(gtx, id, note, as, rows) }
				if drawnWidth(gtx, titleW)+gtx.Dp(theme.PadSmall)+drawnWidth(gtx, noteW) <= gtx.Constraints.Max.X {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(titleW), kit.Hspace(theme.PadSmall), layout.Rigid(noteW))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(titleW), layout.Rigid(noteW))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case c.OnIssue && c.OnURL != "":
					return u.LinkSized(gtx, open, id+":open", "Open Issue ↗", theme.TextSizeSmall)
				case !c.OnIssue && wt != "":
					return u.LinkSized(gtx, open, id+":open", "Open in PR Tab", theme.TextSizeSmall)
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(postResolveWidth), gtx.Dp(postResolveWidth)
				if !resolves {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Resolve").Layout)
			}),
		)
	})
}

func LastWords(n int) string {
	if n == 1 {
		return "The last comment"
	}
	return "The last " + kit.Plural(n, "comment", "comments")
}

func (u *ShipView) postsHeadNote(gtx layout.Context, id, note, as string, rows []string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, as)
			l.MaxLines = 1
			w := u.Area(id+":as", l.Layout)
			for _, r := range rows {
				w = u.Area(r+":sec:as", w)
			}
			return w(gtx)
		}),
	)
}

func postGroups(numbers []int) [][]int {
	var groups [][]int
	at := map[int]int{}
	for i, n := range numbers {
		g, ok := at[n]
		if !ok {
			g = len(groups)
			at[n] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
	}
	return groups
}

func (u *ShipView) PostsBody(gtx layout.Context, id string, posts []Post) layout.Dimensions {
	numbers := make([]int, len(posts))
	for i, p := range posts {
		numbers[i] = p.number
	}
	var children []layout.FlexChild
	for gi, g := range postGroups(numbers) {
		g := g
		if gi > 0 {
			children = append(children, kit.Vspace(theme.Pad))
		}
		resolves := false
		for _, i := range g {
			resolves = resolves || posts[i].kind == core.KindReply
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				first := posts[g[0]]
				ids := make([]string, len(g))
				for k, i := range g {
					ids[k] = posts[i].id
				}
				rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.PostsHead(gtx, id+":on:"+strconv.Itoa(first.number), first.number, first.ctx, first.wt, first.item, resolves, ids)
				})}
				for _, i := range g {
					i := i
					rows = append(rows, layout.Rigid(kit.Hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.postRow(gtx, posts[i])
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
