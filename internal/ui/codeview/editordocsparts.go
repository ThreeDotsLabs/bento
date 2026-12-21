package codeview

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	docsMembersShown = 12
	docsMethodsShown = 8
	docsSigCut       = 12
	docsSigHead      = 6
	docsSigTail      = 2
	docsFixedLines   = 4
)

type docsFold int

const (
	foldLines docsFold = iota
	foldFields
	foldComments
	foldOverloads
	foldMethods
	foldCount
)

var docsFoldIDs = [foldCount]string{"editor:docs-fold-lines", "editor:docs-fold-fields", "editor:docs-fold-comments", "editor:docs-fold-overloads", "editor:docs-fold-methods"}

type docsParts struct {
	d                                      docs.Docs
	text                                   []markdown.Block
	rows                                   [][]markdown.Block
	labels                                 []string
	textID, declID, tailID, overID, methID string
	rowIDs                                 []string

	shaped                              bool
	cols                                int
	open                                [foldCount]bool
	decl                                string
	declLines                           int
	tail                                string
	overloads                           string
	methods                             string
	methodLines                         []string
	methodSpans                         [][]highlight.Span
	methodIDs, methodLabels             []string
	moreLines, moreMembers, moreMethods int
	folds                               []docsFold
}

func readHover(h lang.Hover) docs.Docs {
	switch {
	case h.Docs.Read:
		return h.Docs
	case h.Plain:
		return docs.Docs{Read: true, Text: h.Text}
	}
	return docs.Fallback(h.Text)
}

func newDocsParts(h lang.Hover, pane string) *docsParts {
	d := readHover(h)
	base := "editor-docs:" + pane
	p := &docsParts{d: d, textID: base + ":text", declID: base + ":decl", tailID: base + ":tail", overID: base + ":over", methID: base + ":methods"}
	if !h.Plain {
		p.text = popupBlocks(d.Text)
	}
	last := ""
	for i, r := range d.Rows {
		src := r.Text
		if r.Name != "" {
			src = codeSpan(r.Name) + " " + src
		}
		p.rows = append(p.rows, popupBlocks(src))
		p.rowIDs = append(p.rowIDs, fmt.Sprintf("%s:row%d", base, i))
		label := r.Label
		if label == last {
			label = ""
		} else {
			last = label
		}
		p.labels = append(p.labels, label)
	}
	return p
}

func (p *docsParts) empty() bool { return p.d.Empty() }

func codeSpan(s string) string {
	fence := "`"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

func popupBlocks(src string) []markdown.Block {
	if strings.TrimSpace(src) == "" {
		return nil
	}
	b := markdown.ParseFile(src)
	noReferences(b)
	return b
}

func noReferences(blocks []markdown.Block) {
	for i := range blocks {
		b := &blocks[i]
		unlink(b.Inlines)
		for _, row := range b.Rows {
			for _, c := range row {
				unlink(c)
			}
		}
		for j := range b.Items {
			noReferences(b.Items[j].Blocks)
		}
		noReferences(b.Children)
	}
}

func unlink(in []markdown.Inline) {
	for i := range in {
		x := &in[i]
		if x.Link != "" && x.Link == x.Text && (strings.HasPrefix(x.Text, "@") || strings.HasPrefix(x.Text, "#")) {
			x.Link = ""
		}
		if !x.Code && strings.IndexByte(x.Text, '\\') >= 0 {
			x.Text = unescapeWords(x.Text)
		}
	}
}

func unescapeWords(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *docsParts) shape(cols int, open [foldCount]bool) {
	if p.shaped && p.cols == cols && p.open == open {
		return
	}
	p.shaped, p.cols, p.open = true, cols, open
	d := p.d
	p.folds = p.folds[:0]
	p.moreLines, p.moreMembers, p.moreMethods = 0, 0, 0
	p.tail, p.overloads, p.methods = "", "", ""
	var lines []string
	switch {
	case d.Commented != "" && open[foldComments]:
		lines = strings.Split(d.Commented, "\n")
	case len(d.Members) > 0:
		lines = append(lines, d.Signature)
		shown := len(d.Members)
		if shown > docsMembersShown && !open[foldFields] {
			shown = docsMembersShown
			p.moreMembers = len(d.Members) - shown
		}
		for _, m := range d.Members[:shown] {
			lines = append(lines, "    "+m)
		}
		if p.moreMembers == 0 && d.Close != "" {
			lines = append(lines, d.Close)
		}
	case d.Signature != "":
		lines = strings.Split(d.Signature, "\n")
		if len(lines) > docsSigCut && !open[foldLines] {
			p.moreLines = len(lines) - docsSigHead - docsSigTail
			p.tail = strings.Join(WrapSignature(strings.Join(lines[len(lines)-docsSigTail:], "\n"), cols), "\n")
			lines = lines[:docsSigHead]
		}
	}
	wrapped := WrapSignature(strings.Join(lines, "\n"), cols)
	if len(lines) == 0 {
		wrapped = nil
	}
	p.decl, p.declLines = strings.Join(wrapped, "\n"), len(wrapped)
	if p.moreLines > 0 {
		p.folds = append(p.folds, foldLines)
	}
	if p.moreMembers > 0 {
		p.folds = append(p.folds, foldFields)
	}
	if d.Commented != "" {
		p.folds = append(p.folds, foldComments)
	}
	if len(d.Overloads) > 0 {
		if open[foldOverloads] {
			p.overloads = strings.Join(WrapSignature(strings.Join(d.Overloads, "\n"), cols), "\n")
		} else {
			p.folds = append(p.folds, foldOverloads)
		}
	}
	methods := d.Methods
	if len(methods) > docsMethodsShown && !open[foldMethods] {
		p.moreMethods = len(methods) - docsMethodsShown
		methods = methods[:docsMethodsShown]
	}
	cut := make([]string, len(methods))
	for i, m := range methods {
		if r := []rune(m); len(r) > cols && cols > 1 {
			m = string(r[:cols-1]) + "…"
		}
		cut[i] = m
	}
	p.methods = strings.Join(cut, "\n")
	p.methodLines, p.methodSpans = cut, nil
	if d.Lang == "go" {
		p.methodSpans = make([][]highlight.Span, len(cut))
		for i, m := range cut {
			p.methodSpans[i] = highlight.GoMethod(m)
		}
		for len(p.methodIDs) < len(cut) {
			n := len(p.methodIDs)
			p.methodIDs = append(p.methodIDs, fmt.Sprintf("%s/%d", p.methID, n))
			p.methodLabels = append(p.methodLabels, fmt.Sprintf("md-code-line:%d", n+1))
		}
	}
	if p.moreMethods > 0 {
		p.folds = append(p.folds, foldMethods)
	}
}

func (p *docsParts) fixed() bool {
	return p.declLines <= docsFixedLines && p.moreLines == 0
}

func (p *docsParts) foldLabel(f docsFold) string {
	switch f {
	case foldLines:
		return plural(p.moreLines, "more line", "more lines")
	case foldFields:
		if p.d.MembersNoun() == "methods" {
			return plural(p.moreMembers, "more method", "more methods")
		}
		return plural(p.moreMembers, "more field", "more fields")
	case foldComments:
		if p.open[foldComments] {
			return "Hide Comments"
		}
		return "Show Comments"
	case foldOverloads:
		return plural(len(p.d.Overloads), "more overload", "more overloads")
	case foldMethods:
		return plural(p.moreMethods, "more method", "more methods")
	}
	return ""
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (d *docsPopup) toggle(f docsFold) {
	d.open[f] = !d.open[f]
	d.pinTop = true
}

func (d *docsPopup) partsFor(st *EditorState) *docsParts {
	if d.parts == nil {
		d.parts = newDocsParts(d.hover, string(st.paneID))
	}
	return d.parts
}

func (d *docsPopup) hasDocs(st *EditorState) bool {
	return d != nil && d.done && d.hover.Text != "" && (d.hover.Plain || !d.partsFor(st).empty())
}

func (u *CodeView) docsCols(gtx layout.Context, width int) int {
	f, size := u.EditorFont(gtx, false), u.EditorFontSize()
	ten := measureLabel(u, gtx, f, size, "0000000000")
	if ten <= 0 {
		return 80
	}
	return max(width*10/ten, 8)
}

func measureLabel(u *CodeView, gtx layout.Context, f font.Font, size unit.Sp, s string) int {
	rec := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	w := u.Label(f, size, theme.Text, s).Layout(mgtx).Size.X
	rec.Stop()
	return w
}

func (u *CodeView) docsCode(gtx layout.Context, label, id, lang, code string) layout.Dimensions {
	if code == "" {
		return layout.Dimensions{}
	}
	return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		return u.selectable(gtx, id, func(gtx layout.Context) layout.Dimensions {
			call, size := u.codeLines(gtx, id, lang, code, image.Point{}, nil, u.mdStyle().Mono, false)
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: size}
		})
	})(gtx)
}

func (u *CodeView) docsText(gtx layout.Context, label, id string, blocks []markdown.Block, open func(string)) layout.Dimensions {
	return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		return u.selectable(gtx, id, func(gtx layout.Context) layout.Dimensions {
			return u.mdBlocks(gtx, id, blocks, open, theme.Text)
		})
	})(gtx)
}

func (v *EditorPane) docsHeader(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, d *docsPopup, p *docsParts, pad layout.Inset) layout.Dimensions {
	where := p.d.HasLine() && (p.d.Head() != "" || p.d.Place != "" || p.d.Since != "" || !v.originHere(st, d, p))
	decl := p.fixed() && p.decl != ""
	if !where && !decl {
		return layout.Dimensions{}
	}
	in := pad
	in.Bottom = 0
	if decl {
		in.Bottom = pad.Bottom
	}
	return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		var parts []layout.FlexChild
		if where {
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.docsWhere(u, gtx, st, wt, d, p)
			}))
		}
		if decl {
			if where {
				parts = append(parts, layout.Rigid(layout.Spacer{Height: 3}.Layout))
			}
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.docsDeclaration(u, gtx, d, p)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})
}

func (v *EditorPane) originHere(st *EditorState, d *docsPopup, p *docsParts) bool {
	return p.d.OriginLink != "" && docsLinkHere(p.d.OriginLink, st.Path, d.word.Start.Line)
}

func (v *EditorPane) docsWhere(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, d *docsPopup, p *docsParts) layout.Dimensions {
	if d.originClick.Clicked(gtx) && p.d.OriginLink != "" {
		v.openDocLink(u, st, wt, p.d.OriginLink)
	}
	size := theme.TextSizeNote
	origin := p.d.Origin
	if v.originHere(st, d, p) {
		origin = ""
	}
	since := ""
	if p.d.Since != "" {
		since = "since " + p.d.Since
	}
	right := func(gtx layout.Context) layout.Dimensions {
		var items []layout.FlexChild
		if origin != "" {
			items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if p.d.OriginLink != "" {
					ink = theme.Accent
				}
				l := u.Label(theme.FontUI, size, ink, origin)
				if p.d.OriginLink == "" {
					return l.Layout(gtx)
				}
				return d.originClick.Layout(gtx, u.Area("editor:docs-origin", func(gtx layout.Context) layout.Dimensions {
					dims := l.Layout(gtx)
					pointer.CursorPointer.Add(gtx.Ops)
					return dims
				}))
			}))
		}
		if since != "" {
			if origin != "" {
				items = append(items, layout.Rigid(layout.Spacer{Width: 8}.Layout))
			}
			items = append(items, layout.Rigid(u.Label(theme.FontUI, size, theme.TextDim, since).Layout))
		}
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, items...)
	}
	rw := 0
	if origin != "" || since != "" {
		rec := op.Record(gtx.Ops)
		mgtx := gtx
		mgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, 1<<20)}
		rw = right(mgtx).Size.X
		rec.Stop()
	}
	head, sep, place := p.d.Head(), p.d.Sep(), p.d.Place
	full := head + sep + place
	room := gtx.Constraints.Max.X - rw
	if rw > 0 {
		room -= gtx.Dp(12)
	}
	one := full == "" || measureLabel(u, gtx, theme.FontUI, size, full) <= room
	return kit.LabelledBox("editor:docs-where", func(gtx layout.Context) layout.Dimensions {
		first := full
		if !one {
			first = strings.TrimRight(head+sep, " ")
		}
		row := layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				dims := u.MiddleCutLabel(gtx, theme.FontUI, size, theme.TextDim, first)
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
			layout.Rigid(right))
		if one {
			return row
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(layout.Context) layout.Dimensions { return row }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.MiddleCutLabel(gtx, theme.FontUI, size, theme.TextDim, place)
			}))
	})(gtx)
}

func (v *EditorPane) docsDeclaration(u *CodeView, gtx layout.Context, d *docsPopup, p *docsParts) layout.Dimensions {
	var parts []layout.FlexChild
	parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.docsCode(gtx, "editor:docs-signature", p.declID, p.d.Lang, p.decl)
	}))
	if p.moreLines > 0 {
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.docsFolds(u, gtx, d, p, foldLines)
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.docsCode(gtx, "editor:docs-signature-end", p.tailID, p.d.Lang, p.tail)
		}))
	}
	if p.moreMembers > 0 || p.d.Commented != "" {
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.docsFolds(u, gtx, d, p, foldFields, foldComments)
		}))
	}
	if p.overloads != "" {
		parts = append(parts, layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.docsCode(gtx, "editor:docs-overloads", p.overID, p.d.Lang, p.overloads)
		}))
	} else if len(p.d.Overloads) > 0 {
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.docsFolds(u, gtx, d, p, foldOverloads)
		}))
	}
	if p.d.Unsent > 0 {
		parts = append(parts, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, plural(p.d.Unsent, "more overload", "more overloads")).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
}

func (v *EditorPane) docsFolds(u *CodeView, gtx layout.Context, d *docsPopup, p *docsParts, fs ...docsFold) layout.Dimensions {
	var items []layout.FlexChild
	for _, f := range fs {
		if !p.hasFold(f) {
			continue
		}
		if len(items) > 0 {
			items = append(items, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "·").Layout))
		}
		items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.docsFoldRow(u, gtx, d, p, f)
		}))
	}
	return layout.Inset{Left: -6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
	})
}

func (p *docsParts) hasFold(f docsFold) bool {
	for _, x := range p.folds {
		if x == f {
			return true
		}
	}
	return false
}

func (v *EditorPane) docsFoldRow(u *CodeView, gtx layout.Context, d *docsPopup, p *docsParts, f docsFold) layout.Dimensions {
	c := &d.folds[f]
	if c.Clicked(gtx) {
		d.toggle(f)
	}
	label := p.foldLabel(f)
	return c.Layout(gtx, u.Area(docsFoldIDs[f], func(gtx layout.Context) layout.Dimensions {
		rec := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 4, Bottom: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, label).Layout)
		call := rec.Stop()
		contentH := dims.Size.Y
		dims.Size.Y = max(dims.Size.Y, gtx.Dp(24))
		switch {
		case c.Pressed():
			kit.FillRoundRect(gtx, dims.Size, theme.Pressed, kit.ButtonRadius(gtx))
		case c.Hovered():
			kit.FillRoundRect(gtx, dims.Size, theme.Hover, kit.ButtonRadius(gtx))
		}
		off := op.Offset(image.Pt(0, (dims.Size.Y-contentH)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		if d.focused && d.focusRow >= 0 && d.focusRow < len(p.folds) && p.folds[d.focusRow] == f {
			u.Ring(gtx, c, image.Rectangle{Max: dims.Size}, kit.ButtonRadius(gtx))
		}
		pointer.CursorPointer.Add(gtx.Ops)
		return dims
	}))
}

func (v *EditorPane) docsScrolled(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, d *docsPopup, p *docsParts, pad layout.Inset, header bool) layout.Dimensions {
	if d.hover.Plain {
		return pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, popupBody, theme.Text, d.hover.Text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	open := func(link string) { v.openDocLink(u, st, wt, link) }
	gap := unit.Dp(popupGap)
	declHere := !p.fixed() && p.decl != ""
	declDrawn := p.decl != "" || p.d.Unsent > 0
	body := len(p.text) > 0 || len(p.rows) > 0 || p.methods != ""
	var parts []layout.FlexChild
	if declHere {
		in := pad
		if header {
			in.Top = 3
		}
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.docsDeclaration(u, gtx, d, p) })
		}))
	}
	if p.decl == "" && p.fixed() && (len(p.d.Overloads) > 0 || p.d.Unsent > 0) {
		declDrawn = false
	}
	if declDrawn && body {
		parts = append(parts, layout.Rigid(hairline))
	}
	if !body {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	}
	in := pad
	if declDrawn || header {
		in.Top = gap
	}
	parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			add := func(w layout.Widget) {
				if len(rows) > 0 {
					rows = append(rows, layout.Rigid(layout.Spacer{Height: gap}.Layout))
				}
				rows = append(rows, layout.Rigid(w))
			}
			if len(p.text) > 0 {
				add(func(gtx layout.Context) layout.Dimensions {
					return u.docsText(gtx, "editor:docs-text", p.textID, p.text, open)
				})
			}
			if len(p.rows) > 0 {
				add(func(gtx layout.Context) layout.Dimensions { return v.docsRows(u, gtx, p, open) })
			}
			if p.methods != "" {
				add(func(gtx layout.Context) layout.Dimensions { return v.docsMethods(u, gtx, d, p) })
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
}

func (v *EditorPane) docsRows(u *CodeView, gtx layout.Context, p *docsParts, open func(string)) layout.Dimensions {
	labelW := 0
	for _, l := range p.labels {
		if l != "" {
			labelW = max(labelW, measureLabel(u, gtx, theme.FontUI, popupBody, l))
		}
	}
	labelW = min(labelW+gtx.Dp(12), gtx.Constraints.Max.X*2/5)
	var rows []layout.FlexChild
	for i := range p.rows {
		if i > 0 {
			space := unit.Dp(2)
			if p.labels[i] != "" {
				space = 6
			}
			rows = append(rows, layout.Rigid(layout.Spacer{Height: space}.Layout))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(labelW, 0))
					gtx.Constraints.Max.Y = 1 << 20
					dims := layout.Inset{Top: 1}.Layout(gtx, u.Label(theme.FontUI, popupBody, theme.TextDim, p.labels[i]).Layout)
					return layout.Dimensions{Size: image.Pt(labelW, dims.Size.Y), Baseline: dims.Baseline}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.docsText(gtx, "editor:docs-row", p.rowIDs[i], p.rows[i], open)
				}))
		}))
	}
	return kit.LabelledBox("editor:docs-rows", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func (v *EditorPane) docsMethods(u *CodeView, gtx layout.Context, d *docsPopup, p *docsParts) layout.Dimensions {
	return kit.LabelledBox("editor:docs-methods", func(gtx layout.Context) layout.Dimensions {
		parts := []layout.FlexChild{
			layout.Rigid(u.Label(theme.FontUI, popupBody, theme.TextDim, "Methods").Layout),
			layout.Rigid(layout.Spacer{Height: 2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.methodSpans != nil {
					return u.docsMethodList(gtx, p)
				}
				return u.docsCode(gtx, "editor:docs-method-list", p.methID, p.d.Lang, p.methods)
			}),
		}
		if p.moreMethods > 0 {
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.docsFolds(u, gtx, d, p, foldMethods)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})(gtx)
}

func (v *EditorPane) docsBody(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, d *docsPopup, pad layout.Inset, maxH int) layout.Dimensions {
	p := d.partsFor(st)
	was := u.MdRef().style
	u.MdRef().style = u.mdPopupStyle(gtx)
	defer func() { u.MdRef().style = was }()
	width := gtx.Constraints.Max.X
	inner := width - gtx.Dp(pad.Left) - gtx.Dp(pad.Right)
	p.shape(u.docsCols(gtx, inner), d.open)

	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	cgtx.Constraints.Max.Y = 1 << 20
	hrec := op.Record(gtx.Ops)
	hd := image.Point{}
	if !d.hover.Plain {
		hd = v.docsHeader(u, cgtx, st, wt, d, p, pad).Size
	}
	hcall := hrec.Stop()
	rec := op.Record(gtx.Ops)
	body := v.docsScrolled(u, cgtx, st, wt, d, p, pad, hd.Y > 0)
	call := rec.Stop()
	d.content = hd.Y + body.Size.Y
	room := max(maxH-hd.Y, gtx.Dp(40))
	h := min(body.Size.Y, room)
	d.scroll = max(0, min(d.scroll, body.Size.Y-h))
	hcall.Add(gtx.Ops)
	top := op.Offset(image.Pt(0, hd.Y)).Push(gtx.Ops)
	area := clip.Rect{Max: image.Pt(width, h)}.Push(gtx.Ops)
	off := op.Offset(image.Pt(0, -d.scroll)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	area.Pop()
	if body.Size.Y > h {
		bar := max(h*h/body.Size.Y, gtx.Dp(12))
		at := (h - bar) * d.scroll / max(body.Size.Y-h, 1)
		kit.FillRectAt(gtx, image.Rect(width-gtx.Dp(4), at+gtx.Dp(2), width-gtx.Dp(1), at+bar-gtx.Dp(2)), theme.BorderLight)
	}
	top.Pop()
	return layout.Dimensions{Size: image.Pt(width, hd.Y+h)}
}

func (st *EditorState) DocsPartsForTest() (decl string, folds []string) {
	d := st.docs
	if d == nil || d.parts == nil {
		return "", nil
	}
	for _, f := range d.parts.folds {
		folds = append(folds, d.parts.foldLabel(f))
	}
	return d.parts.decl, folds
}

func DocsLinksDrawnForTest(md string) []string {
	var out []string
	var walk func([]markdown.Block)
	walk = func(bs []markdown.Block) {
		for _, b := range bs {
			for _, x := range b.Inlines {
				if x.Link != "" {
					out = append(out, x.Link)
				}
			}
			for _, it := range b.Items {
				walk(it.Blocks)
			}
			walk(b.Children)
		}
	}
	walk(popupBlocks(md))
	return out
}

func (u *CodeView) docsMethodList(gtx layout.Context, p *docsParts) layout.Dimensions {
	st := u.mdStyle()
	size, mono := st.PreSize(), st.Mono
	lead := u.mdLead(gtx, mono, size, st.Pre.Line)
	return kit.LabelledBox("editor:docs-method-list", func(gtx layout.Context) layout.Dimensions {
		return u.selectable(gtx, p.methID, func(gtx layout.Context) layout.Dimensions {
			base, width, y := u.proseOrigin(), gtx.Constraints.Max.X, 0
			for i, line := range p.methodLines {
				off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
				u.setProseOrigin(base.Add(image.Pt(0, y)))
				spans := CodeProseSpans(line, p.methodSpans[i], mono, size, st.CodeComment)
				d := u.drawProse(gtx, p.methodIDs[i], p.methodLabels[i], spans, nil, width, lead, nil)
				off.Pop()
				y += d.Size.Y
			}
			return layout.Dimensions{Size: image.Pt(width, y)}
		})
	})(gtx)
}
