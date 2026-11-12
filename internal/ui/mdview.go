package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type mdViews struct {
	docs              map[string][]markdown.Block
	texts             map[string]*proseState
	open              map[string]*mdFold
	frame             int
	seen              map[string]int
	highlight         *finder
	currentIn         func(from, to int) int
	current           bool
	want, met         int
	sink              *proseSink
	style, file, talk *mdStyle
	fileKey, talkKey  mdStyleKey
	struts            map[mdStrutKey]mdStrut
	quoted, depth     int
	tick              func(line int)
}

type mdFold struct {
	click     widget.Clickable
	open      bool
	selecting bool
	sel       widget.Selectable
	toggle    widget.Clickable
}

func (m *mdViews) doc(src string) []markdown.Block {
	if m.docs == nil {
		m.docs = map[string][]markdown.Block{}
	}
	d, ok := m.docs[src]
	if !ok {
		if len(m.docs) > 256 {
			clear(m.docs)
		}
		d = markdown.Parse(src)
		m.docs[src] = d
	}
	return d
}

func (m *mdViews) text(id string) *proseState {
	if m.texts == nil {
		m.texts, m.seen = map[string]*proseState{}, map[string]int{}
	}
	t, ok := m.texts[id]
	if !ok {
		t = &proseState{}
		m.texts[id] = t
	}
	m.seen[id] = m.frame
	return t
}

func (m *mdViews) fold(id string) *mdFold {
	if m.open == nil {
		m.open = map[string]*mdFold{}
	}
	f, ok := m.open[id]
	if !ok {
		f = &mdFold{}
		m.open[id] = f
	}
	return f
}

func (m *mdViews) sweep() {
	m.frame++
	m.highlight, m.currentIn, m.current = nil, nil, false
	if m.frame%600 != 0 {
		return
	}
	for id, at := range m.seen {
		if at < m.frame-600 {
			delete(m.seen, id)
			delete(m.texts, id)
		}
	}
}

func (u *UI) markdown(gtx layout.Context, id, src string, open func(link string)) layout.Dimensions {
	doc := u.md.doc(src)
	st := u.md.fold("select:" + id)
	if st.selecting {
		return labelledBox("md-select:"+id, func(gtx layout.Context) layout.Dimensions {
			text := markdown.Plain(doc)
			if st.sel.Text() != text {
				st.sel.SetText(text)
			}
			gtx.Constraints.Min.X = 0
			talk := u.mdTalkStyle()
			st.sel.LineHeight = unit.Sp(float32(talk.Body) * talk.Line)
			return st.sel.Layout(gtx, u.th.Shaper, theme.FontUI, talk.Body, colourMaterial(gtx, theme.Text), colourMaterial(gtx, theme.TextSelection))
		})(gtx)
	}
	return labelledBox("md:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.mdBlocks(gtx, id, doc, open, theme.Text)
	})(gtx)
}

func (u *UI) selectToggle(gtx layout.Context, id string) layout.Dimensions {
	st := u.md.fold("select:" + id)
	if st.toggle.Clicked(gtx) {
		st.selecting = !st.selecting
		if st.selecting {
			gtx.Execute(key.FocusCmd{Tag: &st.sel})
		}
	}
	label := "Select text"
	if st.selecting {
		label = "Done"
	}
	return u.quietControl(gtx, &st.toggle, "md-select-toggle:"+id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout)
}

func colourMaterial(gtx layout.Context, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	return m.Stop()
}

func (u *UI) mdBlocks(gtx layout.Context, id string, blocks []markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	return u.mdStack(gtx, id, blocks, open, colour, false)
}

func (u *UI) mdStack(gtx layout.Context, id string, blocks []markdown.Block, open func(string), colour color.NRGBA, tight bool) layout.Dimensions {
	st := u.mdStyle()
	children := make([]layout.FlexChild, 0, 2*len(blocks))
	base, y := u.proseOrigin(), 0
	for i, b := range blocks {
		bid := fmt.Sprintf("%s/%d", id, i)
		if i > 0 {
			gap := st.em(gtx, st.blockGap(blocks[i-1], b, tight))
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				y += gap
				return layout.Dimensions{Size: image.Pt(0, gap)}
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			u.setProseOrigin(base.Add(image.Pt(0, y)))
			d := u.mdBlock(gtx, bid, b, open, colour)
			y += d.Size.Y
			return d
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) mdBlock(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	origin := u.proseOrigin()
	switch b.Kind {
	case markdown.Heading, markdown.Paragraph, markdown.Quote:
	default:
		u.proseOff(+1)
		defer u.proseOff(-1)
	}
	st := u.mdStyle()
	switch b.Kind {
	case markdown.Heading:
		return u.mdHeading(gtx, id, b, unmarked(b.Inlines), open, colour)
	case markdown.Paragraph:
		return u.mdText(gtx, id, b.Inlines, u.bodyRun(gtx, st, colour), open)
	case markdown.Code:
		if isDiagram(b.Lang) && u.diagrams != nil {
			return u.mdDiagram(gtx, id, b.Text)
		}
		return u.mdCode(gtx, id, b.Lang, b.Text)
	case markdown.Suggestion:
		return u.mdSuggestion(gtx, id, b.Text)
	case markdown.Quote:
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				bar := gtx.Dp(st.QuoteBar)
				left := bar + st.em(gtx, st.QuotePad)
				quoted := colour
				if st.QuoteDim {
					quoted = theme.TextDim
				}
				off := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-left-st.em(gtx, st.QuoteRight), 0)
				u.setProseOrigin(origin.Add(image.Pt(left, 0)))
				u.md.quoted++
				dims := u.mdBlocks(gtx, id, b.Children, open, quoted)
				u.md.quoted--
				off.Pop()
				dims.Size.X += left
				edge := theme.BorderLight
				if st.QuoteBarColour.A != 0 {
					edge = st.QuoteBarColour
				}
				fillRectAt(gtx, image.Rect(0, 0, bar, dims.Size.Y), edge)
				return dims
			}),
		)
	case markdown.Rule:
		if st.RuleBar == 0 {
			return hline(theme.Border)(gtx)
		}
		size := image.Pt(gtx.Constraints.Max.X, st.em(gtx, st.RuleBar))
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.BorderLight)
		return layout.Dimensions{Size: size}
	case markdown.List:
		return u.mdList(gtx, id, b, open, colour)
	case markdown.Table:
		return u.mdTable(gtx, id, b, open, colour)
	case markdown.Details:
		f := u.md.fold(id)
		if f.click.Clicked(gtx) {
			f.open = !f.open
		}
		base, summary := u.proseOrigin(), 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := f.click.Layout(gtx, labelled("md-details:"+id, func(gtx layout.Context) layout.Dimensions {
					return u.mdSummary(gtx, id, b.Summary, f.open, colour)
				}))
				summary = d.Size.Y
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !f.open || len(b.Children) == 0 {
					return layout.Dimensions{}
				}
				top := st.em(gtx, st.blockAbove(b.Children[0]))
				u.setProseOrigin(base.Add(image.Pt(0, summary+top)))
				return layout.Inset{Top: unit.Dp(float32(top) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.mdBlocks(gtx, id, b.Children, open, colour)
				})
			}),
		)
	}
	return layout.Dimensions{}
}

func (u *UI) mdSummary(gtx layout.Context, id, summary string, open bool, colour color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	run := u.bodyRun(gtx, u.mdStyle(), colour)
	em := float32(gtx.Sp(run.Size))
	in := int(1.06*em + 0.5)
	m := op.Record(gtx.Ops)
	t := op.Offset(image.Pt(in, 0)).Push(gtx.Ops)
	sub := gtx
	sub.Constraints.Max.X = max(gtx.Constraints.Max.X-in, 0)
	dims := u.mdText(sub, id+"/summary", []markdown.Inline{{Text: summary}}, run, nil)
	t.Pop()
	text := m.Stop()
	size, dir := image.Pt(int(0.55*em+0.5), int(0.65*em+0.5)), fillTriRight
	if open {
		size, dir = image.Pt(size.Y, size.X), fillTriDown
	}
	top := dims.Size.Y - dims.Baseline - int(0.65*em+0.5)
	at := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	fillTriangle(gtx, size, dir, colour)
	at.Pop()
	text.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(dims.Size.X+in, dims.Size.Y), Baseline: dims.Baseline}
}

func (u *UI) mdHeading(gtx layout.Context, id string, b markdown.Block, parts []markedInline, open func(string), colour color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	st := u.mdStyle()
	dims := u.mdMarkedText(gtx, id, parts, u.headRun(gtx, st, b.Level, colour), open)
	h := st.head(b.Level)
	if !h.Rule {
		return dims
	}
	y := dims.Size.Y + emPx(gtx, st.size(h.Size), h.RulePad)
	fillRectAt(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+1), theme.Border)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y+1), Baseline: dims.Baseline + y + 1 - dims.Size.Y}
}

func (u *UI) mdText(gtx layout.Context, id string, in []markdown.Inline, run mdSetting, open func(string)) layout.Dimensions {
	return u.mdProse(gtx, id, unmarked(in), run, open)
}

func plainOf(in []markdown.Inline) string {
	var b strings.Builder
	for _, x := range in {
		b.WriteString(x.Text)
	}
	return b.String()
}

func (u *UI) mdCode(gtx layout.Context, id, lang, text string) layout.Dimensions {
	st := u.mdStyle()
	size := st.preSize()
	padX, padY := emPx(gtx, size, st.Pre.PadX), emPx(gtx, size, st.Pre.PadY)
	lead := u.mdLead(gtx, st.Mono, size, st.Pre.Line)
	width := gtx.Constraints.Max.X
	base := u.proseOrigin()
	m := op.Record(gtx.Ops)
	y := padY
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(max(width-2*padX, 0), gtx.Constraints.Max.Y)}
	for i, line := range strings.Split(text, "\n") {
		drawn := mdExpandTabs(line)
		if drawn == "" {
			drawn = " "
		}
		lid := fmt.Sprintf("%s/%d", id, i)
		off := op.Offset(image.Pt(padX, y)).Push(gtx.Ops)
		u.setProseOrigin(base.Add(image.Pt(padX, y)))
		spans := codeSpans(u.md.text(lid).codeTokens(lang, drawn), st.Mono, size)
		d := u.drawProse(tgtx, lid, fmt.Sprintf("md-code-line:%d", i+1), spans, nil, tgtx.Constraints.Max.X, lead, nil)
		off.Pop()
		y += d.Size.Y
	}
	call := m.Stop()
	dims := layout.Dimensions{Size: image.Pt(width, y+padY)}
	fill := st.Pre.Fill
	if fill.A == 0 {
		fill = theme.Surface
	}
	edge := theme.Border
	if st.Pre.NoEdge {
		edge = fill
	}
	return labelledBox("md-code:"+lang, func(gtx layout.Context) layout.Dimensions {
		boxSlice(gtx, dims.Size, true, true, fill, edge, gtx.Dp(st.Pre.Radius))
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func (u *UI) mdSuggestion(gtx layout.Context, id, text string) layout.Dimensions {
	return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		lines := strings.Split(text, "\n")
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 24, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Suggested change").Layout)
				})
			}),
		}
		for _, line := range lines {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						fillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Min}, theme.DiffAddBg)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad, Top: 1, Bottom: 1}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeNote, theme.Text, "+ "+strings.ReplaceAll(line, "\t", "    ")).Layout)
					},
				)
			}))
		}
		return labelledBox("md-suggestion:"+id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})(gtx)
	})
}

func (u *UI) mdList(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	st := u.mdStyle()
	gap := st.ItemGap
	if b.Loose && st.Collapse {
		gap = max(gap, st.Gap)
	}
	between := float64(gap) * float64(gtx.Sp(st.Body))
	depth := u.md.depth
	u.md.depth++
	defer func() { u.md.depth = depth }()
	base := u.proseOrigin()
	at, size := 0.0, image.Point{}
	for i := range b.Items {
		y := int(math.Round(at))
		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		u.setProseOrigin(base.Add(image.Pt(0, y)))
		d := u.mdItem(gtx, fmt.Sprintf("%s/%d", id, i), st, mdRow{block: b, index: i, depth: depth}, open, colour)
		off.Pop()
		size = image.Pt(max(size.X, d.Size.X), y+d.Size.Y)
		at += float64(d.Size.Y) + between
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) mdItem(gtx layout.Context, id string, st *mdStyle, r mdRow, open func(string), colour color.NRGBA) layout.Dimensions {
	run := u.bodyRun(gtx, st, colour)
	base := u.proseOrigin()
	column := max(u.mdMarker(gtx, id, st, r, run), st.em(gtx, st.MarkerWidth))
	off := op.Offset(image.Pt(column, 0)).Push(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-column, 0), gtx.Constraints.Max.Y)}
	u.setProseOrigin(base.Add(image.Pt(column, 0)))
	d := u.mdStack(gtx, id, r.block.Items[r.index].Blocks, open, colour, !r.block.Loose)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(column+d.Size.X, max(d.Size.Y, run.Lead.Px))}
}

func (u *UI) mdTable(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	cols := 0
	for _, r := range b.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return layout.Dimensions{}
	}
	return labelledBox("md-table:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.mdTableBlock(gtx, id, u.mdStyle(), b, open)
	})(gtx)
}

func (u *UI) openLink(w core.Worktree, link string) {
	if u.pulls == nil {
		return
	}
	list, _ := u.pulls.PullRequests(w.ID)
	switch {
	case strings.HasPrefix(link, "#"):
		var n int
		fmt.Sscanf(link[1:], "%d", &n)
		for _, pr := range list.PRs {
			if pr.Number == n {
				u.openPR(w, pr)
				return
			}
		}
		if list.Repo.Name != "" {
			u.pulls.OpenURL(fmt.Sprintf("%s/pull/%d", list.Repo.URL(), n))
		}
	case strings.HasPrefix(link, "@"):
		u.pulls.OpenURL("https://github.com/" + link[1:])
	default:
		u.pulls.OpenURL(link)
	}
}

type writePreview struct {
	tabs    [2]widget.Clickable
	preview bool
}

func (u *UI) writeOrPreview(gtx layout.Context, id string, wp *writePreview, text string, field layout.Widget) layout.Dimensions {
	return u.writeOrPreviewAt(gtx, id, notePlace{}, wp, text, field)
}

func (u *UI) writeOrPreviewAt(gtx layout.Context, id string, place notePlace, wp *writePreview, text string, field layout.Widget) layout.Dimensions {
	if wp.tabs[0].Clicked(gtx) {
		wp.preview = false
	}
	if wp.tabs[1].Clicked(gtx) {
		wp.preview = true
	}
	tab := func(i int, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return wp.tabs[i].Layout(gtx, labelled(fmt.Sprintf("%s:%s", id, strings.ToLower(label)), func(gtx layout.Context) layout.Dimensions {
				c, f := theme.TextDim, theme.FontUI
				if on {
					c, f = theme.Text, theme.FontUIMedium
				}
				dims := layout.Inset{Right: theme.Pad + theme.PadSmall, Bottom: 3}.Layout(gtx, u.label(f, theme.TextSizeSmall, c, label).Layout)
				if on {
					fillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X-gtx.Dp(theme.Pad+theme.PadSmall), dims.Size.Y), theme.Accent)
				}
				return dims
			}))
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				tab(0, "Write", !wp.preview),
				tab(1, "Preview", wp.preview),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Markdown").Layout),
			)
		}),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !wp.preview {
				return field(gtx)
			}
			return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if strings.TrimSpace(text) == "" {
						return u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Nothing to preview").Layout(gtx)
					}
					return u.githubPreview(gtx, place, id+":preview", text)
				})
			})
		}),
	)
}

type proseFound struct {
	from, to int
	current  bool
}

func (m *mdViews) expectCurrent(n int) {
	m.current, m.want, m.met = n >= 0, n, 0
}

func (m *mdViews) found(spans []proseSpan) ([]proseSpan, []proseFound) {
	if m.highlight == nil {
		return spans, nil
	}
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	var out []proseFound
	for _, sp := range m.highlight.line(b.String()) {
		f := proseFound{from: sp.start, to: sp.end, current: m.current && m.met == m.want}
		m.met++
		out = append(out, f)
		if f.current {
			spans = recolour(spans, f.from, f.to, theme.FindCurrentText)
		}
	}
	return spans, out
}

func recolour(spans []proseSpan, from, to int, colour color.NRGBA) []proseSpan {
	out := make([]proseSpan, 0, len(spans)+2)
	at := 0
	for _, sp := range spans {
		r := []rune(sp.Text)
		a, b := min(max(from-at, 0), len(r)), min(max(to-at, 0), len(r))
		at += len(r)
		if a >= b {
			out = append(out, sp)
			continue
		}
		for _, part := range [3]struct {
			text string
			in   bool
		}{{string(r[:a]), false}, {string(r[a:b]), true}, {string(r[b:]), false}} {
			if part.text == "" {
				continue
			}
			piece := sp
			piece.Text = part.text
			if part.in {
				piece.Color = colour
			}
			out = append(out, piece)
		}
	}
	return out
}

func (m *mdViews) selectedText(gtx layout.Context) string {
	for _, f := range m.open {
		if f.selecting && gtx.Source.Focused(&f.sel) {
			return f.sel.SelectedText()
		}
	}
	return ""
}
