package codeview

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type MdViews struct {
	docs                       map[string][]markdown.Block
	texts                      map[string]*ProseState
	open                       map[string]*uiview.MdFold
	frame                      int
	followed                   int
	seen                       map[string]int
	Highlight                  *findview.Finder
	currentIn                  func(from, to int) int
	current                    bool
	want, met                  int
	sink                       *proseSink
	sels                       map[string]*mdDocSel
	hovered                    *mdDocSel
	style, file, talk, popup   *MdStyle
	live                       *mdLive
	fileKey, talkKey, popupKey MdStyleKey
	struts                     map[mdStrutKey]mdStrut
	quoted, depth              int
	tick                       func(line int)
	postFiles                  map[string]PostFiles
	files                      *PostFiles
	fileTaps                   map[string]*postFileTap
	fileOps                    map[image.Image]paint.ImageOp
	videos                     map[string]*mdVideoState
	openVideo                  VideoOpener
	code                       map[mdCodeKey][][]highlight.Span
}

func (m *MdViews) doc(src string) []markdown.Block {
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

func (m *MdViews) text(id string) *ProseState {
	if m.texts == nil {
		m.texts, m.seen = map[string]*ProseState{}, map[string]int{}
	}
	t, ok := m.texts[id]
	if !ok {
		t = &ProseState{}
		m.texts[id] = t
	}
	m.seen[id] = m.frame
	return t
}

func (m *MdViews) Fold(id string) *uiview.MdFold {
	if m.open == nil {
		m.open = map[string]*uiview.MdFold{}
	}
	f, ok := m.open[id]
	if !ok {
		f = &uiview.MdFold{}
		m.open[id] = f
	}
	return f
}

func (m *MdViews) Sweep() {
	m.frame++
	m.Highlight, m.currentIn, m.current = nil, nil, false
	m.sweepVideos()
	if m.frame%600 != 0 {
		return
	}
	for id, at := range m.seen {
		if at < m.frame-600 {
			delete(m.seen, id)
			delete(m.texts, id)
		}
	}
	for id, s := range m.sels {
		if s.seen < m.frame-600 {
			if m.hovered == s {
				m.hovered = nil
			}
			delete(m.sels, id)
		}
	}
}

func (u *CodeView) Markdown(gtx layout.Context, id, src string, open func(link string)) layout.Dimensions {
	if files, ok := u.MdRef().postFiles[id]; ok {
		src = placeFiles(src, files)
		u.MdRef().files = &files
		defer func() { u.MdRef().files = nil }()
	}
	doc := u.MdRef().doc(src)
	return kit.LabelledBox("md:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.selectable(gtx, id, func(gtx layout.Context) layout.Dimensions {
			return u.mdBlocks(gtx, id, doc, open, theme.Text)
		})
	})(gtx)
}

func ColourMaterial(gtx layout.Context, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	return m.Stop()
}

func (u *CodeView) mdBlocks(gtx layout.Context, id string, blocks []markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	return u.mdStack(gtx, id, blocks, open, colour, false)
}

func (u *CodeView) mdStack(gtx layout.Context, id string, blocks []markdown.Block, open func(string), colour color.NRGBA, tight bool) layout.Dimensions {
	st := u.mdStyle()
	children := make([]layout.FlexChild, 0, 2*len(blocks))
	base, y := u.proseOrigin(), 0
	for i, b := range blocks {
		bid := fmt.Sprintf("%s/%d", id, i)
		if i > 0 {
			gap := st.Em(gtx, st.BlockGap(blocks[i-1], b, tight))
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				y += gap
				if !tight {
					u.proseApart()
				}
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

func (u *CodeView) mdBlock(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	origin := u.proseOrigin()
	if !mdTextBlock(b) {
		u.proseOff(+1)
		defer u.proseOff(-1)
	}
	if l := u.liveRow(); l != nil {
		if t, ok := liveTextOf(l.st.Buf, b); ok && t.kind == liveOpen {
			return u.liveOpen(gtx, id, l, t, gtx.Constraints.Max.X, true, true)
		} else if ok {
			return u.liveText(gtx, id, l, t, colour)
		}
		if !holdsBlocks(b) {
			row := u.MdRef().sink.row
			d := u.mdBlockDrawn(gtx, id, b, open, colour)
			l.noteBox(row, b, origin, d.Size)
			return d
		}
	}
	return u.mdBlockDrawn(gtx, id, b, open, colour)
}

func (u *CodeView) mdBlockDrawn(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	st, origin := u.mdStyle(), u.proseOrigin()
	switch b.Kind {
	case markdown.Heading:
		return u.mdHeading(gtx, id, b, unmarked(b.Inlines), open, colour)
	case markdown.Paragraph:
		if f := u.MdRef().files; f != nil {
			if text, files := splitFiles(b.Inlines); len(files) > 0 {
				var draw layout.Widget
				if len(text) > 0 {
					draw = func(gtx layout.Context) layout.Dimensions {
						return u.mdText(gtx, id, text, u.BodyRun(gtx, st, colour), open)
					}
				}
				return u.mdPostFiles(gtx, draw, *f, files)
			}
		}
		if w := u.mdCommentMedia(gtx, id, b, st, colour, open); w != nil {
			return w(gtx)
		}
		return u.mdText(gtx, id, b.Inlines, u.BodyRun(gtx, st, colour), open)
	case markdown.Code:
		if isDiagram(b.Lang) && u.Diagrams() != nil {
			return u.MdDiagram(gtx, id, b.Text)
		}
		return u.MdCode(gtx, id, b.Lang, b.Text)
	case markdown.Suggestion:
		return u.mdSuggestion(gtx, id, b.Text)
	case markdown.Quote:
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				bar := gtx.Dp(st.QuoteBar)
				left := bar + st.Em(gtx, st.QuotePad)
				quoted := colour
				if st.QuoteDim {
					quoted = theme.TextDim
				}
				off := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-left-st.Em(gtx, st.QuoteRight), 0)
				u.setProseOrigin(origin.Add(image.Pt(left, 0)))
				u.MdRef().quoted++
				dims := u.mdBlocks(gtx, id, b.Children, open, quoted)
				u.MdRef().quoted--
				off.Pop()
				dims.Size.X += left
				edge := theme.BorderLight
				if st.QuoteBarColour.A != 0 {
					edge = st.QuoteBarColour
				}
				kit.FillRectAt(gtx, image.Rect(0, 0, bar, dims.Size.Y), edge)
				return dims
			}),
		)
	case markdown.Rule:
		if st.RuleBar == 0 {
			return kit.Hline(theme.Border)(gtx)
		}
		size := image.Pt(gtx.Constraints.Max.X, st.Em(gtx, st.RuleBar))
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.BorderLight)
		return layout.Dimensions{Size: size}
	case markdown.List:
		return u.mdList(gtx, id, b, open, colour)
	case markdown.Table:
		return u.mdTable(gtx, id, b, open, colour)
	case markdown.Details:
		f := u.MdRef().Fold(id)
		if l := u.liveRow(); l != nil {
			f = l.fold(u, id, b.From)
		}
		if f.Click.Clicked(gtx) {
			f.Open = !f.Open
		}
		base, summary := u.proseOrigin(), 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := f.Click.Layout(gtx, kit.Labelled("md-details:"+id, func(gtx layout.Context) layout.Dimensions {
					return u.mdSummary(gtx, id, b.Summary, f.Open, colour)
				}))
				summary = d.Size.Y
				u.setProseOrigin(base)
				u.liveControl(image.Rectangle{Max: d.Size})
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !f.Open || len(b.Children) == 0 {
					return layout.Dimensions{}
				}
				top := st.Em(gtx, st.blockAbove(b.Children[0]))
				u.setProseOrigin(base.Add(image.Pt(0, summary+top)))
				return layout.Inset{Top: unit.Dp(float32(top) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.mdBlocks(gtx, id, b.Children, open, colour)
				})
			}),
		)
	}
	return layout.Dimensions{}
}

func (u *CodeView) mdSummary(gtx layout.Context, id, summary string, open bool, colour color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	run := u.BodyRun(gtx, u.mdStyle(), colour)
	em := float32(gtx.Sp(run.Size))
	in := int(1.06*em + 0.5)
	m := op.Record(gtx.Ops)
	t := op.Offset(image.Pt(in, 0)).Push(gtx.Ops)
	sub := gtx
	sub.Constraints.Max.X = max(gtx.Constraints.Max.X-in, 0)
	dims := u.mdText(sub, id+"/summary", []markdown.Inline{{Text: summary}}, run, nil)
	t.Pop()
	text := m.Stop()
	size, dir := image.Pt(int(0.55*em+0.5), int(0.65*em+0.5)), kit.FillTriRight
	if open {
		size, dir = image.Pt(size.Y, size.X), kit.FillTriDown
	}
	top := dims.Size.Y - dims.Baseline - int(0.65*em+0.5)
	at := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	fillTriangle(gtx, size, dir, colour)
	at.Pop()
	text.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(dims.Size.X+in, dims.Size.Y), Baseline: dims.Baseline}
}

func (u *CodeView) mdHeading(gtx layout.Context, id string, b markdown.Block, parts []MarkedInline, open func(string), colour color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	st := u.mdStyle()
	dims := u.mdMarkedText(gtx, id, parts, u.HeadRun(gtx, st, b.Level, colour), open)
	h := st.HeadStyle(b.Level)
	if !h.Rule {
		return dims
	}
	y := dims.Size.Y + EmPx(gtx, st.Size(h.Size), h.RulePad)
	kit.FillRectAt(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+1), theme.Border)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y+1), Baseline: dims.Baseline + y + 1 - dims.Size.Y}
}

func (u *CodeView) mdText(gtx layout.Context, id string, in []markdown.Inline, run MdSetting, open func(string)) layout.Dimensions {
	return u.mdProse(gtx, id, unmarked(in), run, open)
}

func plainOf(in []markdown.Inline) string {
	var b strings.Builder
	for _, x := range in {
		b.WriteString(x.Text)
	}
	return b.String()
}

func (u *CodeView) MdCode(gtx layout.Context, id, lang, text string) layout.Dimensions {
	st := u.mdStyle()
	size := st.PreSize()
	pad := image.Pt(EmPx(gtx, size, st.Pre.PadX), EmPx(gtx, size, st.Pre.PadY))
	call, inner := u.codeLines(gtx, id, lang, text, pad, nil, st.Mono, codeSpans)
	dims := layout.Dimensions{Size: inner}
	fill := st.Pre.Fill
	if fill.A == 0 {
		fill = theme.Surface
	}
	edge := theme.Border
	if st.Pre.NoEdge {
		edge = fill
	}
	return kit.LabelledBox("md-code:"+lang, func(gtx layout.Context) layout.Dimensions {
		boxSlice(gtx, dims.Size, true, true, fill, edge, gtx.Dp(st.Pre.Radius))
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func (u *CodeView) codeLines(gtx layout.Context, id, lang, text string, pad image.Point, notes map[int]uiview.LineNote, mono font.Font, colouring codeColouring) (op.CallOp, image.Point) {
	st := u.mdStyle()
	size := st.PreSize()
	lead := u.mdLead(gtx, mono, size, st.Pre.Line)
	width := gtx.Constraints.Max.X
	base := u.proseOrigin()
	m := op.Record(gtx.Ops)
	y := pad.Y
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(max(width-2*pad.X, 0), gtx.Constraints.Max.Y)}
	ten := 0
	if len(notes) > 0 {
		_, ten = MeasureProse(gtx, u.Th.Shaper, []ProseSpan{{Font: mono, Size: size, Text: "0000000000"}}, false)
	}
	var block [][]highlight.Span
	for i, line := range strings.Split(text, "\n") {
		drawn := mdExpandTabs(line)
		if drawn == "" {
			drawn = " "
		}
		lid := fmt.Sprintf("%s/%d", id, i)
		off := op.Offset(image.Pt(pad.X, y)).Push(gtx.Ops)
		u.setProseOrigin(base.Add(image.Pt(pad.X, y)))
		ps := u.MdRef().text(lid)
		var spans []ProseSpan
		if colouring == reportColours {
			spans = reportSpans(ps.codeTokens(lang, drawn), mono, size)
		} else {
			if i == 0 {
				block = u.MdRef().codeBlock(ps, lang, text)
			}
			spans = CodeProseSpans(drawn, lineOf(block, i), mono, size, st.CodeComment)
		}
		d := u.drawProse(tgtx, lid, fmt.Sprintf("md-code-line:%d", i+1), spans, nil, tgtx.Constraints.Max.X, lead, nil)
		if n, ok := notes[i]; ok {
			at := image.Pt(n.Column*ten/10, 0)
			if tgtx.Constraints.Max.X-at.X < gtx.Dp(160) {
				at = image.Pt(0, d.Size.Y)
			}
			ngtx := tgtx
			ngtx.Constraints = layout.Constraints{Max: image.Pt(tgtx.Constraints.Max.X-at.X, tgtx.Constraints.Max.Y)}
			noff := op.Offset(at).Push(gtx.Ops)
			beside := d.Size.Y
			if at.Y > 0 {
				beside = 0
			}
			nd := kit.LabelledBox(fmt.Sprintf("code-note:%s", lid), func(gtx layout.Context) layout.Dimensions {
				return u.lineNote(gtx, n.Text, beside)
			})(ngtx)
			noff.Pop()
			d.Size.Y = max(d.Size.Y, at.Y+nd.Size.Y)
		}
		off.Pop()
		y += d.Size.Y
	}
	return m.Stop(), image.Pt(width, y+pad.Y)
}

func (u *CodeView) CodeText(gtx layout.Context, id, lang, text string, notes map[int]uiview.LineNote) layout.Dimensions {
	st := u.mdStyle()
	return u.textLines(gtx, id, lang, text, notes, st.Mono, codeSpans)
}

func (u *CodeView) ReportText(gtx layout.Context, id, text string, notes map[int]uiview.LineNote) layout.Dimensions {
	return u.textLines(gtx, id, "textproto", text, notes, theme.FontMono, reportColours)
}

func (u *CodeView) textLines(gtx layout.Context, id, lang, text string, notes map[int]uiview.LineNote, mono font.Font, colouring codeColouring) layout.Dimensions {
	st := u.mdStyle()
	size := st.PreSize()
	pad := image.Pt(EmPx(gtx, size, st.Pre.PadX), EmPx(gtx, size, st.Pre.PadY))
	return kit.LabelledBox("md:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.selectable(gtx, id, func(gtx layout.Context) layout.Dimensions {
			call, size := u.codeLines(gtx, id, lang, text, pad, notes, mono, colouring)
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: size}
		})
	})(gtx)
}

func (u *CodeView) mdSuggestion(gtx layout.Context, id, text string) layout.Dimensions {
	return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		lines := strings.Split(text, "\n")
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 24, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Suggested change").Layout)
				})
			}),
		}
		for _, line := range lines {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						kit.FillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Min}, theme.DiffAddBg)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, "+ "+strings.ReplaceAll(line, "\t", "    ")).Layout)
					},
				)
			}))
		}
		return kit.LabelledBox("md-suggestion:"+id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})(gtx)
	})
}

func (u *CodeView) mdList(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	st := u.mdStyle()
	gap := st.ItemGap
	if b.Loose && st.Collapse {
		gap = max(gap, st.Gap)
	}
	between := float64(gap) * float64(gtx.Sp(st.Body))
	depth := u.MdRef().depth
	u.MdRef().depth++
	defer func() { u.MdRef().depth = depth }()
	base := u.proseOrigin()
	at, size := 0.0, image.Point{}
	for i := range b.Items {
		y := int(math.Round(at))
		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		u.setProseOrigin(base.Add(image.Pt(0, y)))
		if i > 0 && b.Loose {
			u.proseApart()
		}
		d := u.mdItem(gtx, fmt.Sprintf("%s/%d", id, i), st, MdRow{Block: b, index: i, Depth: depth}, open, colour)
		off.Pop()
		size = image.Pt(max(size.X, d.Size.X), y+d.Size.Y)
		at += float64(d.Size.Y) + between
	}
	return layout.Dimensions{Size: size}
}

func (u *CodeView) mdItem(gtx layout.Context, id string, st *MdStyle, r MdRow, open func(string), colour color.NRGBA) layout.Dimensions {
	run := u.BodyRun(gtx, st, colour)
	base := u.proseOrigin()
	column := u.liveMarker(gtx, id, st, r, run)
	off := op.Offset(image.Pt(column, 0)).Push(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-column, 0), gtx.Constraints.Max.Y)}
	u.setProseOrigin(base.Add(image.Pt(column, 0)))
	d := u.mdStack(gtx, id, r.Block.Items[r.index].Blocks, open, colour, !r.Block.Loose)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(column+d.Size.X, max(d.Size.Y, run.Lead.Px))}
}

func (u *CodeView) mdTable(gtx layout.Context, id string, b markdown.Block, open func(string), colour color.NRGBA) layout.Dimensions {
	cols := 0
	for _, r := range b.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return layout.Dimensions{}
	}
	return kit.LabelledBox("md-table:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.mdTableBlock(gtx, id, u.mdStyle(), b, open)
	})(gtx)
}

func (u *CodeView) OpenLink(w core.Worktree, link string) {
	if u.Pulls() == nil {
		return
	}
	list, _ := u.Pulls().PullRequests(w.ID)
	switch {
	case strings.HasPrefix(link, "#"):
		var n int
		fmt.Sscanf(link[1:], "%d", &n)
		for _, pr := range list.PRs {
			if pr.Number == n {
				u.OpenPR(w, pr)
				return
			}
		}
		if list.Repo.Name != "" {
			u.Pulls().OpenURL(fmt.Sprintf("%s/pull/%d", list.Repo.URL(), n))
		}
	case strings.HasPrefix(link, "@"):
		u.Pulls().OpenURL("https://github.com/" + link[1:])
	default:
		u.Pulls().OpenURL(link)
	}
}

func markdownHint(wp *uiview.WritePreview) string {
	if wp.Pastes {
		return keymap.Spell("Markdown works here, and ⌘V pastes pictures or videos.")
	}
	return "Markdown works here."
}

func (u *CodeView) WriteOrPreview(gtx layout.Context, id string, wp *uiview.WritePreview, text string, field layout.Widget, open func(link string)) layout.Dimensions {
	return u.WriteOrPreviewAt(gtx, id, uiview.NotePlace{}, wp, text, field, open)
}

func (u *CodeView) WriteOrPreviewAt(gtx layout.Context, id string, place uiview.NotePlace, wp *uiview.WritePreview, text string, field layout.Widget, open func(link string)) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.writePreviewBar(gtx, id, place, wp) }),
		kit.Vspace(theme.PadSmall+2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !wp.Preview {
				return u.fieldWithProblem(gtx, id, wp, field)
			}
			defer u.pastedFiles(id, wp, text)()
			return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.previewText(gtx, id, place, text, open)
				})
			})
		}),
	)
}

func (u *CodeView) writePreviewBar(gtx layout.Context, id string, place uiview.NotePlace, wp *uiview.WritePreview) layout.Dimensions {
	if wp.Tabs[0].Clicked(gtx) {
		wp.Preview = false
	}
	if wp.Tabs[1].Clicked(gtx) {
		wp.Preview = true
	}
	on := 0
	if wp.Preview {
		on = 1
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SegmentedBar(gtx, id, []*widget.Clickable{&wp.Tabs[0], &wp.Tabs[1]}, []string{"Write", "Preview"}, []string{"write", "preview"}, on)
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !wp.Preview {
				return layout.Dimensions{}
			}
			return u.NoteOnSelectionLink(gtx, place, id+":preview")
		}),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, markdownHint(wp)).Layout),
	)
}

func (u *CodeView) fieldWithProblem(gtx layout.Context, id string, wp *uiview.WritePreview, field layout.Widget) layout.Dimensions {
	if wp.Problem == "" {
		return field(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(field),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area(id+":paste-problem", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, wp.Problem).Layout))
		}),
	)
}

func (u *CodeView) previewText(gtx layout.Context, id string, place uiview.NotePlace, text string, open func(link string)) layout.Dimensions {
	if strings.TrimSpace(text) == "" {
		return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Nothing to preview").Layout(gtx)
	}
	return u.GithubPreview(gtx, place, id+":preview", text, open)
}

type proseFound struct {
	from, to int
	current  bool
}

func (m *MdViews) ExpectCurrent(n int) {
	m.current, m.want, m.met = n >= 0, n, 0
}

func (m *MdViews) found(spans []ProseSpan) ([]ProseSpan, []proseFound) {
	if m.Highlight == nil {
		return spans, nil
	}
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	var out []proseFound
	for _, sp := range m.Highlight.Line(b.String()) {
		f := proseFound{from: sp.Start, to: sp.End, current: m.current && m.met == m.want}
		m.met++
		out = append(out, f)
		if f.current {
			spans = Recolour(spans, f.from, f.to, theme.FindCurrentText)
		}
	}
	return spans, out
}

func Recolour(spans []ProseSpan, from, to int, colour color.NRGBA) []ProseSpan {
	out := make([]ProseSpan, 0, len(spans)+2)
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
