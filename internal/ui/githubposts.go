package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const postsPromise = "Nothing here posts before you approve"

const postResolveWidth unit.Dp = 64

type post struct {
	id              string
	kind            core.ApprovalKind
	number          int
	thread          string
	replyTo         string
	ctx             core.PostContext
	wt              core.ID
	first           bool
	tick            *widget.Clickable
	off             bool
	resolve         *widget.Bool
	resolveEditable bool
	ed              *widget.Editor
	editable        bool
	place           notePlace
	suggest         layout.Widget
	under           []layout.Widget
	status          layout.Widget
}

type postState struct {
	disclose, openThread widget.Clickable
	open, set            bool
	text                 writePreview
}

func (u *UI) postStateOf(id string, first bool) *postState {
	if u.postStates == nil {
		u.postStates = map[string]*postState{}
	}
	st, ok := u.postStates[id]
	if !ok {
		st = &postState{open: first}
		st.text.preview = true
		u.postStates[id] = st
	}
	return st
}

func (u *UI) postClick(id string) *widget.Clickable {
	if u.postClicks == nil {
		u.postClicks = map[string]*widget.Clickable{}
	}
	c, ok := u.postClicks[id]
	if !ok {
		c = &widget.Clickable{}
		u.postClicks[id] = c
	}
	return c
}

func postWords(p post) (kind, place string, mono bool) {
	switch {
	case p.kind == core.KindReply:
		return "Reply in thread", cmpOr(p.ctx.Where(), "#"+strconv.Itoa(p.number)), p.ctx.Where() != ""
	case p.replyTo != "":
		return "Reply to comment", p.ctx.AnswersAuthor, false
	case p.ctx.OnIssue:
		return "Comment on issue", "#" + strconv.Itoa(p.number), false
	}
	return "Comment on PR", postNumber(p.number), false
}

func postNumber(n int) string {
	if n <= 0 {
		return ""
	}
	return "#" + strconv.Itoa(n)
}

func (u *UI) postRow(gtx layout.Context, p post) layout.Dimensions {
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
		ic, tint := u.icons.checked, theme.Accent
		if p.off {
			ic, tint = u.icons.unchecked, theme.TextDim
		}
		return p.tick.Layout(gtx, labelled(p.id+":tick", func(gtx layout.Context) layout.Dimensions {
			if held := u.held(p.tick, p.id+":tick"); held || p.tick.Hovered() {
				fillRoundRect(gtx, image.Pt(gtx.Dp(size), gtx.Dp(size)), stateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), gtx.Dp(theme.Radius))
			}
			return smallIconColour(gtx, ic, size, tint)
		}))
	}
	chevron := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(theme.IconChevron)
		if !hasContext {
			return layout.Dimensions{Size: image.Pt(size, size)}
		}
		ic := u.icons.collapsed
		if st.open {
			ic = u.icons.expanded
		}
		return st.disclose.Layout(gtx, labelled(p.id+":disclose", func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, ic, theme.IconChevron, theme.TextDim)
		}))
	}
	head := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(lead),
			hspace(theme.PadSmall),
			layout.Rigid(chevron),
			hspace(4),
			layout.Rigid(u.area(p.id+":kind", u.label(theme.FontUIMedium, theme.TextSizeNote, ink, kind).Layout)),
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			var line []layout.FlexChild
			if place != "" {
				font, size := theme.FontUI, theme.TextSizeNote
				if mono {
					font, size = theme.FontMono, theme.TextSizeSmall
				}
				line = append(line,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(font, size, theme.TextDim, place)
						l.MaxLines = 1
						return u.area(p.id+":place", l.Layout)(gtx)
					}))
			}
			line = append(line, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				preview := postPreview(p)
				if st.open && hasContext || preview == "" {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, preview)
					l.MaxLines = 1
					return u.area(p.id+":sec:"+postAnswersSection(p.kind), u.area(p.id+":preview", l.Layout))(gtx)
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
		body = append(body, in(u.area(p.id+":sec:"+postAnswersSection(p.kind), func(gtx layout.Context) layout.Dimensions { return u.postAnswers(gtx, p, st) })))
	}
	if p.ed != nil {
		body = append(body, in(u.area(p.id+":sec:text", func(gtx layout.Context) layout.Dimensions {
			p.ed.ReadOnly = !p.editable
			return u.githubTextField(gtx, p.id+":body", p.place, &st.text, p.ed, p.editable, 120)
		})))
	}
	for _, w := range p.under {
		body = append(body, in(w))
	}
	return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
	})
}

func (u *UI) postResolve(gtx layout.Context, p post) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(postResolveWidth), gtx.Dp(postResolveWidth)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		switch {
		case p.kind != core.KindReply || p.resolve == nil:
			return u.area(p.id+":resolve:none", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "—").Layout)(gtx)
		case p.resolveEditable:
			cb := material.CheckBox(u.th.Theme, p.resolve, "")
			cb.IconColor, cb.Color, cb.Size = theme.Accent, theme.TextDim, 16
			return u.area(p.id+":resolve", cb.Layout)(gtx)
		}
		ic, tint := u.icons.unchecked, theme.TextFaint
		if p.resolve.Value {
			ic = u.icons.checked
		}
		state := "off"
		if p.resolve.Value {
			state = "on"
		}
		return u.area(p.id+":resolve:"+state, func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, ic, 16, tint) })(gtx)
	})
}

func (u *UI) postAnswers(gtx layout.Context, p post, st *postState) layout.Dimensions {
	c := p.ctx
	return u.boxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		var rows []layout.FlexChild
		if c.Answers != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				who := c.AnswersAuthor
				if s := ago(gtx.Now, c.AnswersAt); s != "" && !c.AnswersAt.IsZero() {
					who += " · " + s
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area(p.id+":answers-who", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, who).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if p.thread == "" {
							return layout.Dimensions{}
						}
						return u.linkSized(gtx, &st.openThread, p.id+":open-thread", "Open Thread", theme.TextSizeSmall)
					}),
				)
			}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, strings.TrimSpace(c.Answers))
					l.MaxLines = 6
					return u.area(p.id+":answers", l.Layout)(gtx)
				})
			}))
		}
		if len(c.Code) > 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.postCode(gtx, p.id, c)
				})
			}))
		}
		if c.Answers == "" && len(c.Last) > 0 {
			rows = append(rows, layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, lastWords(len(c.Last))+" on #"+strconv.Itoa(p.number)).Layout))
			for i, cm := range c.Last {
				i, cm := i, cm
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								who := cm.Author
								if s := ago(gtx.Now, cm.At); s != "" && !cm.At.IsZero() {
									who += " · " + s
								}
								return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, who).Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, strings.TrimSpace(cm.Body))
								l.MaxLines = 4
								return u.area(p.id+":last:"+strconv.Itoa(i), l.Layout)(gtx)
							}),
						)
					})
				}))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *UI) postCode(gtx layout.Context, id string, c core.PostContext) layout.Dimensions {
	return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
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
							return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, strconv.Itoa(l.No)).Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							lb := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, strings.ReplaceAll(l.Text, "\t", "    "))
							lb.MaxLines = 1
							return lb.Layout(gtx)
						}),
					)
				})
				call := m.Stop()
				if l.No == c.Line {
					fillRect(gtx, dims.Size, theme.Selected)
				}
				call.Add(gtx.Ops)
				return dims
			}))
		}
		return u.area(id+":code", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	})
}

func postPreview(p post) string {
	c := p.ctx
	switch {
	case c.Answers != "":
		preview := strconv.Quote(firstLineOf(c.Answers))
		if p.kind == core.KindReply && c.AnswersAuthor != "" {
			preview = c.AnswersAuthor + ": " + preview
		}
		return preview
	case len(c.Last) > 0:
		last := c.Last[len(c.Last)-1]
		return "last: " + last.Author + ": " + strconv.Quote(firstLineOf(last.Body))
	case p.kind == core.KindReply:
		return "the thread wasn't read when this was staged: Open in PR Tab shows it"
	case p.number <= 0:
		return "it posts once the step above opens it"
	case c.OnTitle != "":
		return "no comments yet"
	}
	return "#" + strconv.Itoa(p.number) + " wasn't read when this was staged"
}

func postAnswersSection(k core.ApprovalKind) string {
	if k == core.KindReply {
		return "thread"
	}
	return "conversation"
}

func (u *UI) postsAs() string {
	if u.pulls == nil {
		return "as you on GitHub"
	}
	if login := u.pulls.GitHubAuth().Login; login != "" {
		return "as " + login + " on GitHub"
	}
	return "as you on GitHub, once you sign in"
}

func (u *UI) postsHead(gtx layout.Context, id string, number int, c core.PostContext, wt core.ID, resolves bool, rows []string) layout.Dimensions {
	open := u.postClick(id + ":open")
	if open.Clicked(gtx) {
		switch {
		case c.OnIssue && c.OnURL != "" && u.pulls != nil:
			u.pulls.OpenURL(c.OnURL)
		case !c.OnIssue && wt != "":
			u.openThread(wt, number, "")
		}
	}
	icon, tint := u.icons.pr, theme.PROpen
	if c.OnIssue {
		icon = u.icons.todo
	}
	title := joinNonEmpty(" ", postNumber(number), c.OnTitle)
	note := c.OnRefs
	if c.OnIssue {
		note = "issue"
	}
	if number <= 0 && !c.OnIssue {
		note, wt = joinNonEmpty(" · ", "not open yet", note), ""
	}
	if c.OnState != "" {
		note = joinNonEmpty(" · ", c.OnState, note)
	}
	return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, icon, theme.IconInline, tint) }),
			hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				titleW := func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, title)
					l.MaxLines = 1
					w := u.area(id, l.Layout)
					for _, r := range rows {
						w = u.area(r+":sec:on", w)
					}
					return w(gtx)
				}
				noteW := func(gtx layout.Context) layout.Dimensions { return u.postsHeadNote(gtx, id, note, rows) }
				if drawnWidth(gtx, titleW)+gtx.Dp(theme.PadSmall)+drawnWidth(gtx, noteW) <= gtx.Constraints.Max.X {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(titleW), hspace(theme.PadSmall), layout.Rigid(noteW))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(titleW), layout.Rigid(noteW))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case c.OnIssue && c.OnURL != "":
					return u.linkSized(gtx, open, id+":open", "Open Issue ↗", theme.TextSizeSmall)
				case !c.OnIssue && wt != "":
					return u.linkSized(gtx, open, id+":open", "Open in PR Tab", theme.TextSizeSmall)
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(postResolveWidth), gtx.Dp(postResolveWidth)
				if !resolves {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return layout.Center.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Resolve").Layout)
			}),
		)
	})
}

func lastWords(n int) string {
	if n == 1 {
		return "The last comment"
	}
	return "The last " + plural(n, "comment", "comments")
}

func (u *UI) postsHeadNote(gtx layout.Context, id, note string, rows []string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.postsAs())
			l.MaxLines = 1
			w := u.area(id+":as", l.Layout)
			for _, r := range rows {
				w = u.area(r+":sec:as", w)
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

func (u *UI) postsBody(gtx layout.Context, id string, posts []post) layout.Dimensions {
	numbers := make([]int, len(posts))
	for i, p := range posts {
		numbers[i] = p.number
	}
	var children []layout.FlexChild
	for gi, g := range postGroups(numbers) {
		g := g
		if gi > 0 {
			children = append(children, vspace(theme.Pad))
		}
		resolves := false
		for _, i := range g {
			resolves = resolves || posts[i].kind == core.KindReply
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				first := posts[g[0]]
				ids := make([]string, len(g))
				for k, i := range g {
					ids[k] = posts[i].id
				}
				rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.postsHead(gtx, id+":on:"+strconv.Itoa(first.number), first.number, first.ctx, first.wt, resolves, ids)
				})}
				for _, i := range g {
					i := i
					rows = append(rows, layout.Rigid(hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.postRow(gtx, posts[i])
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
