package codeview

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/alecthomas/chroma/v2"
)

type ProseState struct {
	layout               *ProseLayout
	shaped               proseShaped
	code                 []chroma.Token
	codeLang, codeLine   string
	block                [][]highlight.Span
	blockLang, blockText string
	table                *MdTableLaid
	pressed              bool
	pressAt              f32.Point
	hover                string
	hoverSince           time.Time
	hoverRect            image.Rectangle
	links                []*linkStop
}

type mdPartKey struct {
	side      core.ThreadSide
	row, part int
}

type mdPartGeom struct {
	origin image.Point
	layout *ProseLayout
	apart  bool
}

type proseSink struct {
	side       core.ThreadSide
	row        int
	origin     image.Point
	next, off  int
	all, apart bool
	register   func(key mdPartKey, g mdPartGeom)
	selected   func(key mdPartKey) (from, to int, ok bool)
}

func (u *CodeView) proseOrigin() image.Point {
	if u.MdRef().sink != nil {
		return u.MdRef().sink.origin
	}
	return image.Point{}
}

func (u *CodeView) setProseOrigin(p image.Point) {
	if u.MdRef().sink != nil {
		u.MdRef().sink.origin = p
	}
}

func (u *CodeView) proseApart() {
	if u.MdRef().sink != nil {
		u.MdRef().sink.apart = true
	}
}

func (u *CodeView) proseOff(delta int) {
	if u.MdRef().sink != nil {
		u.MdRef().sink.off += delta
	}
}

type proseMark struct {
	from, to int
	kind     inlineMark
	text     string
}

func (u *CodeView) mdProse(gtx layout.Context, id string, parts []MarkedInline, run MdSetting, open func(string)) layout.Dimensions {
	st := u.mdStyle()
	var spans []ProseSpan
	var marks []proseMark
	at := 0
	for _, p := range parts {
		n := utf8.RuneCountInString(p.Text)
		if p.Mark != markNone {
			marks = append(marks, proseMark{from: at, to: at + n, kind: p.Mark, text: p.Text})
		}
		sp := st.Span(p.Inline, run)
		if p.Path != "" && open != nil && u.DocPathFound(p.Path) {
			sp.Link, sp.Under = mdPathLink+p.Path, proseDotted(theme.TextDim)
		}
		spans = append(spans, sp)
		at += n
	}
	if run.Heading && st.HeadNumbers && len(spans) > 0 {
		spans = HeadNumbered(spans)
	}
	return u.drawProse(gtx, id, "md-text:"+plainOf(inlinesOf(parts)), spans, marks, gtx.Constraints.Max.X, run.Lead, open)
}

const headNumberGap = 0.5

func HeadNumbered(spans []ProseSpan) []ProseSpan {
	n := HeadNumber(spans[0].Text)
	if n == 0 {
		return spans
	}
	first := spans[0]
	if len(first.Text) <= n || first.Text[n] != ' ' {
		return Recolour(spans, 0, n, theme.TextFaint)
	}
	out := make([]ProseSpan, 0, len(spans)+1)
	number := first
	number.Text, number.Color, number.Gap = first.Text[:n+1], theme.TextFaint, headNumberGap
	out = append(out, number)
	if rest := first.Text[n+1:]; rest != "" {
		first.Text = rest
		out = append(out, first)
	}
	return append(out, spans[1:]...)
}

func (u *CodeView) mdPlain(gtx layout.Context, id string, sp ProseSpan, lead ProseLeading) layout.Dimensions {
	state := u.MdRef().text(id)
	spans := []ProseSpan(nil)
	if l := state.layout; l != nil && len(l.spans) == 1 && l.spans[0] == sp {
		spans = l.spans
	} else {
		spans = []ProseSpan{sp}
	}
	l := state.LaidOut(gtx, u.Th.Shaper, spans, 1<<20, lead)
	l.paint(gtx, u.Th.Shaper)
	return l.dims()
}

type proseShaped struct {
	shaper       *text.Shaper
	width        int
	lead         ProseLeading
	perSp, perDp float32
	locale       system.Locale
}

func (s *ProseState) LaidOut(gtx layout.Context, shaper *text.Shaper, spans []ProseSpan, width int, lead ProseLeading) *ProseLayout {
	shaped := proseShaped{shaper: shaper, width: width, lead: lead, perSp: gtx.Metric.PxPerSp, perDp: gtx.Metric.PxPerDp, locale: gtx.Locale}
	if s.layout == nil || s.shaped != shaped || !slices.Equal(s.layout.spans, spans) {
		s.layout, s.shaped = LayoutProse(gtx, shaper, spans, width, lead), shaped
	}
	return s.layout
}

func CodeLexer(lang string) chroma.Lexer { return highlight.ForLanguage(lang) }

func (m *MdViews) codeBlock(s *ProseState, lang, text string) [][]highlight.Span {
	if s.block != nil && s.blockLang == lang && s.blockText == text {
		return s.block
	}
	key := mdCodeKey{lang: lang, text: text}
	spans, ok := m.code[key]
	if !ok {
		if m.code == nil || len(m.code) > 256 {
			m.code = map[mdCodeKey][][]highlight.Span{}
		}
		spans = highlight.Snippet(lang, mdExpandTabs(text))
		if spans == nil {
			spans = [][]highlight.Span{}
		}
		m.code[key] = spans
	}
	s.block, s.blockLang, s.blockText = spans, lang, text
	return spans
}

type mdCodeKey struct{ lang, text string }

type codeColouring bool

const (
	codeSpans     codeColouring = false
	reportColours codeColouring = true
)

func CodeProseSpans(line string, spans []highlight.Span, f font.Font, size unit.Sp, comment color.NRGBA) []ProseSpan {
	out := make([]ProseSpan, 0, 2*len(spans)+1)
	col, at := 0, 0
	byteAt := func(c int) int {
		for col < c && at < len(line) {
			_, n := utf8.DecodeRuneInString(line[at:])
			at += n
			col++
		}
		return at
	}
	run := func(text string, k highlight.Kind) {
		if text == "" {
			return
		}
		c := SyntaxKindColour(k)
		if k == highlight.Comment && comment.A != 0 {
			c = comment
		}
		out = append(out, ProseSpan{Font: f, Size: size, Color: c, Text: text})
	}
	pos := 0
	for _, sp := range spans {
		from := byteAt(sp.Start)
		run(line[pos:from], highlight.Plain)
		to := byteAt(sp.End)
		run(line[from:to], sp.Kind)
		pos = to
	}
	run(line[pos:], highlight.Plain)
	return out
}

func lineOf(block [][]highlight.Span, i int) []highlight.Span {
	if i < len(block) {
		return block[i]
	}
	return nil
}

func (s *ProseState) codeTokens(lang, line string) []chroma.Token {
	if s.code != nil && s.codeLang == lang && s.codeLine == line {
		return s.code
	}
	var toks []chroma.Token
	if lexer := CodeLexer(lang); lexer != nil {
		if it, err := lexer.Tokenise(nil, line); err == nil {
			for t := it(); t != chroma.EOF; t = it() {
				toks = append(toks, t)
			}
		}
	}
	if len(toks) == 0 {
		toks = []chroma.Token{{Type: chroma.Text, Value: line}}
	}
	s.code, s.codeLang, s.codeLine = toks, lang, line
	return toks
}

func reportSpans(toks []chroma.Token, f font.Font, size unit.Sp) []ProseSpan {
	strong := f
	strong.Weight = font.SemiBold
	spans := make([]ProseSpan, 0, len(toks))
	for i, t := range toks {
		value := strings.TrimRight(t.Value, "\n")
		if value == "" {
			continue
		}
		face, colour := f, theme.SyntaxText
		switch {
		case t.Type.InCategory(chroma.LiteralNumber):
			face, colour = strong, theme.SyntaxNumber
		case t.Type == chroma.KeywordConstant:
			face, colour = strong, theme.SyntaxKeyword
		case t.Type.InCategory(chroma.LiteralString):
			colour = theme.SyntaxString
		case t.Type.InCategory(chroma.Comment):
			colour = theme.SyntaxComment
		case t.Type == chroma.Punctuation:
			colour = theme.TextFaint
		case t.Type == chroma.NameTag:
			switch nextOf(toks, i) {
			case "{":
				face, colour = strong, theme.Text
			case ":":
				colour = theme.TextDim
			default:
				face, colour = strong, theme.SyntaxKeyword
			}
		}
		spans = append(spans, ProseSpan{Font: face, Size: size, Color: colour, Text: value})
	}
	return spans
}

func nextOf(toks []chroma.Token, i int) string {
	for _, t := range toks[i+1:] {
		if t.Type != chroma.TextWhitespace {
			return t.Value
		}
	}
	return ""
}

func (u *CodeView) drawProse(gtx layout.Context, id, label string, spans []ProseSpan, marks []proseMark, width int, lead ProseLeading, open func(string)) layout.Dimensions {
	state, live := u.MdRef().text(id), u.liveRow()
	spans = state.hovered(spans)
	spans, found := u.MdRef().found(spans)
	l := state.LaidOut(gtx, u.Th.Shaper, spans, width, lead)
	dims := l.dims()
	dims.Size = gtx.Constraints.Constrain(dims.Size)

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: state, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Move:
			link, rect := l.linkUnder(pt(e.Position))
			if !strings.HasPrefix(link, mdPathLink) {
				link = ""
			}
			if link != state.hover {
				state.hover, state.hoverSince = link, gtx.Now
				gtx.Execute(op.InvalidateCmd{})
			}
			state.hoverRect = rect
		case pointer.Leave, pointer.Cancel:
			if state.hover != "" {
				state.hover = ""
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Press:
			state.hoverSince = time.Time{}
			state.pressed = live == nil && e.Buttons == pointer.ButtonPrimary && e.Modifiers == 0
			state.pressAt = e.Position
		case pointer.Drag:
			if d := e.Position.Sub(state.pressAt); d.X*d.X+d.Y*d.Y > 16 {
				state.pressed = false
			}
		case pointer.Release:
			if !state.pressed {
				continue
			}
			state.pressed = false
			u.followLink(l.LinkAt(l.PosAt(pt(e.Position))), open)
		}
	}
	stops := state.linkKeys(gtx, l, func(link string) { u.followLink(link, open) })

	var sel []image.Rectangle
	selectable := false
	if s := u.MdRef().sink; s != nil && (s.off == 0 || s.all) {
		key := mdPartKey{s.side, s.row, s.next}
		s.next++
		selectable = true
		s.register(key, mdPartGeom{origin: s.origin, layout: l, apart: s.apart})
		s.apart = false
		if from, to, ok := s.selected(key); ok {
			sel = l.Rects(from, to)
		}
	}

	return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		l.paintBoxes(gtx)
		for _, m := range marks {
			if m.kind != MarkAdd && m.kind != MarkDel {
				continue
			}
			fill, kind := theme.DiffAddWord, "add"
			if m.kind == MarkDel {
				fill, kind = theme.DiffDelWord, "del"
			}
			for _, rc := range l.Rects(m.from, m.to) {
				kit.FillRectAt(gtx, rc, fill)
				c := clip.Rect(rc).Push(gtx.Ops)
				kit.SemanticArea(gtx, "md-word-"+kind+":"+m.text)
				c.Pop()
			}
		}
		for _, rc := range sel {
			kit.FillRectAt(gtx, rc, theme.TextSelection)
		}
		for _, f := range found {
			for _, rc := range l.Rects(f.from, f.to) {
				u.FindFill(gtx, rc, f.current)
			}
		}
		l.paint(gtx, u.Th.Shaper)
		for _, m := range marks {
			if m.kind != MarkStrike {
				continue
			}
			l.each(m.from, m.to, func(ln proseLine, x0, x1 int) {
				y := ln.Y + ln.Ascent*62/100
				kit.FillRectAt(gtx, image.Rect(x0, y, x1, y+max(gtx.Dp(1), 1)), theme.Danger)
			})
		}
		u.docPathTip(gtx, state)
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		if selectable {
			cursor := pointer.CursorDefault
			if live != nil {
				cursor = pointer.CursorText
			}
			cursor.Add(gtx.Ops)
		}
		for _, rc := range l.LinkRects() {
			if live != nil {
				break
			}
			c := clip.Rect(rc).Push(gtx.Ops)
			kit.LinkCursor(gtx.Ops)
			if link, _ := l.linkUnder(rc.Min); strings.HasPrefix(link, mdPathLink) {
				kit.SemanticArea(gtx, "md-path:"+strings.TrimPrefix(link, mdPathLink))
			}
			c.Pop()
		}
		if open != nil {
			u.drawLinkStops(gtx, l, stops)
		}
		if open != nil || selectable {
			defer pointer.PassOp{}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, state)
		}
		return dims
	})(gtx)
}

func pt(p f32.Point) image.Point { return image.Pt(int(p.X), int(p.Y)) }
