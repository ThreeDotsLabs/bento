package ui

import (
	"image"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type proseState struct {
	layout             *proseLayout
	shaped             proseShaped
	code               []chroma.Token
	codeLang, codeLine string
	table              *mdTableLaid
	pressed            bool
	pressAt            f32.Point
}

type mdPartKey struct {
	side      core.ThreadSide
	row, part int
}

type mdPartGeom struct {
	origin image.Point
	layout *proseLayout
}

type proseSink struct {
	side      core.ThreadSide
	row       int
	origin    image.Point
	next, off int
	register  func(key mdPartKey, g mdPartGeom)
	selected  func(key mdPartKey) (from, to int, ok bool)
}

func (u *UI) proseOrigin() image.Point {
	if u.md.sink != nil {
		return u.md.sink.origin
	}
	return image.Point{}
}

func (u *UI) setProseOrigin(p image.Point) {
	if u.md.sink != nil {
		u.md.sink.origin = p
	}
}

func (u *UI) proseOff(delta int) {
	if u.md.sink != nil {
		u.md.sink.off += delta
	}
}

type proseMark struct {
	from, to int
	kind     inlineMark
	text     string
}

func (u *UI) mdProse(gtx layout.Context, id string, parts []markedInline, run mdSetting, open func(string)) layout.Dimensions {
	st := u.mdStyle()
	var spans []proseSpan
	var marks []proseMark
	at := 0
	for _, p := range parts {
		n := utf8.RuneCountInString(p.Text)
		if p.mark != markNone {
			marks = append(marks, proseMark{from: at, to: at + n, kind: p.mark, text: p.Text})
		}
		spans = append(spans, st.span(p.Inline, run))
		at += n
	}
	if run.Heading && st.HeadNumbers && len(spans) > 0 {
		spans = headNumbered(spans)
	}
	return u.drawProse(gtx, id, "md-text:"+plainOf(inlinesOf(parts)), spans, marks, gtx.Constraints.Max.X, run.Lead, open)
}

const headNumberGap = 0.5

func headNumbered(spans []proseSpan) []proseSpan {
	n := headNumber(spans[0].Text)
	if n == 0 {
		return spans
	}
	first := spans[0]
	if len(first.Text) <= n || first.Text[n] != ' ' {
		return recolour(spans, 0, n, theme.TextFaint)
	}
	out := make([]proseSpan, 0, len(spans)+1)
	number := first
	number.Text, number.Color, number.Gap = first.Text[:n+1], theme.TextFaint, headNumberGap
	out = append(out, number)
	if rest := first.Text[n+1:]; rest != "" {
		first.Text = rest
		out = append(out, first)
	}
	return append(out, spans[1:]...)
}

func (u *UI) mdPlain(gtx layout.Context, id string, sp proseSpan, lead proseLeading) layout.Dimensions {
	state := u.md.text(id)
	spans := []proseSpan(nil)
	if l := state.layout; l != nil && len(l.spans) == 1 && l.spans[0] == sp {
		spans = l.spans
	} else {
		spans = []proseSpan{sp}
	}
	l := state.laidOut(gtx, u.th.Shaper, spans, 1<<20, lead)
	l.paint(gtx, u.th.Shaper)
	return l.dims()
}

type proseShaped struct {
	shaper       *text.Shaper
	width        int
	lead         proseLeading
	perSp, perDp float32
	locale       system.Locale
}

func (s *proseState) laidOut(gtx layout.Context, shaper *text.Shaper, spans []proseSpan, width int, lead proseLeading) *proseLayout {
	shaped := proseShaped{shaper: shaper, width: width, lead: lead, perSp: gtx.Metric.PxPerSp, perDp: gtx.Metric.PxPerDp, locale: gtx.Locale}
	if s.layout == nil || s.shaped != shaped || !slices.Equal(s.layout.spans, spans) {
		s.layout, s.shaped = layoutProse(gtx, shaper, spans, width, lead), shaped
	}
	return s.layout
}

var codeLexers sync.Map

func codeLexer(lang string) chroma.Lexer {
	if l, ok := codeLexers.Load(lang); ok {
		lexer, _ := l.(chroma.Lexer)
		return lexer
	}
	lexer := lexers.Get(lang)
	codeLexers.Store(lang, lexer)
	return lexer
}

func (s *proseState) codeTokens(lang, line string) []chroma.Token {
	if s.code != nil && s.codeLang == lang && s.codeLine == line {
		return s.code
	}
	var toks []chroma.Token
	if lexer := codeLexer(lang); lexer != nil {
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

func codeSpans(toks []chroma.Token, f font.Font, size unit.Sp) []proseSpan {
	spans := make([]proseSpan, 0, len(toks))
	for _, t := range toks {
		value := strings.TrimRight(t.Value, "\n")
		if value == "" {
			continue
		}
		spans = append(spans, proseSpan{Font: f, Size: size, Color: syntaxColour(t.Type), Text: value})
	}
	return spans
}

func (u *UI) drawProse(gtx layout.Context, id, label string, spans []proseSpan, marks []proseMark, width int, lead proseLeading, open func(string)) layout.Dimensions {
	state := u.md.text(id)
	spans, found := u.md.found(spans)
	l := state.laidOut(gtx, u.th.Shaper, spans, width, lead)
	dims := l.dims()
	dims.Size = gtx.Constraints.Constrain(dims.Size)

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: state, Kinds: pointer.Press | pointer.Release | pointer.Drag})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			state.pressed = e.Buttons == pointer.ButtonPrimary && e.Modifiers == 0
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
			if link := l.linkAt(l.posAt(pt(e.Position))); link != "" && open != nil {
				open(link)
			}
		}
	}

	var sel []image.Rectangle
	selectable := false
	if s := u.md.sink; s != nil && s.off == 0 {
		key := mdPartKey{s.side, s.row, s.next}
		s.next++
		selectable = true
		s.register(key, mdPartGeom{origin: s.origin, layout: l})
		if from, to, ok := s.selected(key); ok {
			sel = l.rects(from, to)
		}
	}

	return labelledBox(label, func(gtx layout.Context) layout.Dimensions {
		l.paintBoxes(gtx)
		for _, m := range marks {
			if m.kind != markAdd && m.kind != markDel {
				continue
			}
			fill, kind := theme.DiffAddWord, "add"
			if m.kind == markDel {
				fill, kind = theme.DiffDelWord, "del"
			}
			for _, rc := range l.rects(m.from, m.to) {
				fillRectAt(gtx, rc, fill)
				c := clip.Rect(rc).Push(gtx.Ops)
				semanticArea(gtx, "md-word-"+kind+":"+m.text)
				c.Pop()
			}
		}
		for _, rc := range sel {
			fillRectAt(gtx, rc, theme.TextSelection)
		}
		for _, f := range found {
			for _, rc := range l.rects(f.from, f.to) {
				u.findFill(gtx, rc, f.current)
			}
		}
		l.paint(gtx, u.th.Shaper)
		for _, m := range marks {
			if m.kind != markStrike {
				continue
			}
			l.each(m.from, m.to, func(ln proseLine, x0, x1 int) {
				y := ln.y + ln.ascent*62/100
				fillRectAt(gtx, image.Rect(x0, y, x1, y+max(gtx.Dp(1), 1)), theme.Danger)
			})
		}
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		if selectable {
			pointer.CursorDefault.Add(gtx.Ops)
		}
		for _, rc := range l.linkRects() {
			c := clip.Rect(rc).Push(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			c.Pop()
		}
		if open != nil || selectable {
			defer pointer.PassOp{}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, state)
		}
		return dims
	})(gtx)
}

func pt(p f32.Point) image.Point { return image.Pt(int(p.X), int(p.Y)) }
