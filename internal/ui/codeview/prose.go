package codeview

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/image/math/fixed"
)

type ProseSpan struct {
	Font          font.Font
	Size          unit.Sp
	Color         color.NRGBA
	Text          string
	Link          string
	Whole         bool
	AsTyped       bool
	Under, Strike ProseStroke
	Box           ProseBox
	Gap           float32
}

type ProseStroke struct {
	Color  color.NRGBA
	Width  unit.Dp
	Offset float32
	Dotted bool
}

const (
	proseUnderOffset  = 0.2
	proseStrikeOffset = -0.3
)

func ProseUnderline(c color.NRGBA) ProseStroke {
	return ProseStroke{Color: c, Offset: proseUnderOffset}
}

func proseDotted(c color.NRGBA) ProseStroke {
	return ProseStroke{Color: c, Offset: proseUnderOffset, Dotted: true}
}

func ProseStrike(c color.NRGBA) ProseStroke {
	return ProseStroke{Color: c, Offset: proseStrikeOffset}
}

func (s ProseStroke) drawn() bool { return s.Color.A != 0 }

type ProseBox struct {
	Fill       color.NRGBA
	PadX, PadY float32
	Radius     unit.Dp
}

func (b ProseBox) Drawn() bool { return b.Fill.A != 0 }

type ProseLeading struct {
	Px              int
	Scale           float32
	Ascent, Descent int
	Align           proseAlign
	Cell            int
	Stems           *theme.StemTable
	Browser         bool
}

type proseAlign uint8

const (
	ProseLeft proseAlign = iota
	ProseCentre
	ProseRight
)

type proseStop struct {
	X, End int32
	glyph  int32
	span   int32
	Brk    uint8
	space  bool
}

const (
	breakNone uint8 = iota
	breakAny
	breakSoft
	BreakWord
	breakHard
)

const (
	proseTokenWhole = 26
	proseSeparators = "/.-_:"
)

type proseRun struct {
	px, pad         int
	Ascent, Descent int
	emoji           int
}

type proseFrag struct {
	Span            int
	RuneAt, Runes   int
	X, Width        int
	stops           []proseStop
	origin          int
	Glyphs          []text.Glyph
	Ascent, Descent int
	Dx              fixed.Int26_6
}

func (f proseFrag) At(i int) int {
	x := f.X + f.Width
	if i < f.Runes {
		x = int(f.stops[i].X) - f.origin
	}
	return min(max(x, f.X), f.X+f.Width)
}

type proseLine struct {
	Y, Height, Ascent int
	Frags             []proseFrag
	first             int
}

type proseBoxRect struct {
	Rect   image.Rectangle
	Fill   color.NRGBA
	Radius int
}

type proseRule struct {
	Rect   image.Rectangle
	Colour color.NRGBA
	Dotted bool
}

type ProseLayout struct {
	spans []ProseSpan
	Lines []proseLine
	Size  image.Point
	Runes int
	Boxes []proseBoxRect
	Rules []proseRule

	Glyphs                    []text.Glyph
	Stops                     []proseStop
	Runs                      []proseRun
	frags                     []proseFrag
	width, height             int
	strutAscent, strutDescent int
	align                     proseAlign
	cell                      int
	stems                     *theme.StemTable
	browser                   bool
}

const proseLineHeightScale = 1.2

func LayoutProse(gtx layout.Context, shaper *text.Shaper, spans []ProseSpan, width int, lead ProseLeading) *ProseLayout {
	l := &ProseLayout{spans: spans, cell: lead.Cell, stems: lead.Stems, browser: lead.Browser}
	l.shape(gtx, shaper)
	l.Runes = len(l.Stops)
	if l.Runes == 0 {
		return l
	}
	px := 0
	for _, r := range l.Runs {
		l.strutAscent, l.strutDescent, px = max(l.strutAscent, r.Ascent), max(l.strutDescent, r.Descent), max(px, r.px)
	}
	if lead.Ascent+lead.Descent > 0 {
		l.strutAscent, l.strutDescent = lead.Ascent, lead.Descent
	}
	l.height = lead.Px
	if l.height == 0 && lead.Scale > 0 {
		l.height = int(float32(px)*lead.Scale + 0.5)
	}
	l.width, l.align = width, lead.Align

	from, last := 0, -1
	for to := 1; to <= l.Runes; to++ {
		if to < l.Runes && l.Stops[to].Brk < BreakWord {
			continue
		}
		for !l.fits(from, to, width) {
			at := last
			if at <= from {
				if at = l.cut(from, to, width); at >= to {
					break
				}
			}
			l.line(from, at)
			from, last = at, -1
		}
		if to == l.Runes || l.Stops[to].Brk == breakHard {
			l.line(from, to)
			from, last = to, -1
			continue
		}
		last = to
	}
	for i := range l.Lines {
		ln := &l.Lines[i]
		end := len(l.frags)
		if i+1 < len(l.Lines) {
			end = l.Lines[i+1].first
		}
		ln.Frags = l.frags[ln.first:end:end]
		l.decorate(gtx, *ln)
	}
	return l
}

func MeasureProse(gtx layout.Context, shaper *text.Shaper, spans []ProseSpan, browser bool) (narrowest, widest int) {
	l := &ProseLayout{spans: spans, browser: browser}
	l.shape(gtx, shaper)
	word, line := 0, 0
	for to := 1; to <= len(l.Stops); to++ {
		if to < len(l.Stops) && l.Stops[to].Brk < BreakWord {
			continue
		}
		narrowest = max(narrowest, l.span(word, to))
		word = to
		if to == len(l.Stops) || l.Stops[to].Brk == breakHard {
			widest = max(widest, l.span(line, to))
			line = to
		}
	}
	return narrowest, widest
}

func (l *ProseLayout) span(from, to int) int {
	end := l.shown(from, to)
	if end == from {
		return 0
	}
	return int(l.Stops[end-1].End) + l.pad(end-1) - l.origin(from)
}

func (l *ProseLayout) shape(gtx layout.Context, shaper *text.Shaper) {
	runes := 0
	for _, sp := range l.spans {
		runes += utf8.RuneCountInString(sp.Text)
	}
	if runes == 0 {
		return
	}
	l.Glyphs = make([]text.Glyph, 0, runes)
	l.Stops = make([]proseStop, 0, runes)
	l.Runs = make([]proseRun, len(l.spans))

	var w proseWords
	x, boxed := 0, ProseBox{}
	for si, sp := range l.spans {
		if sp.Text == "" {
			continue
		}
		run := &l.Runs[si]
		run.px = gtx.Sp(sp.Size)
		run.emoji = gtx.Sp(theme.EmojiSize(sp.Size))
		if sp.Box.Drawn() {
			run.pad = int(float32(run.px)*sp.Box.PadX + 0.5)
		}
		if sp.Box != boxed {
			if boxed.Drawn() {
				x += l.Runs[l.Stops[len(l.Stops)-1].span].pad
			}
			x += run.pad
			boxed = sp.Box
		}
		params := text.Parameters{Font: sp.Font, PxPerEm: fixed.I(run.px), MaxWidth: 1 << 24, Locale: gtx.Locale, NoLigatures: sp.AsTyped || theme.IsMono(sp.Font)}
		first := len(l.Stops)
		for rest := sp.Text; rest != ""; {
			seg, fed := rest, false
			if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
				seg, fed = rest[:nl], true
			}
			rest = rest[len(seg):]
			if seg != "" {
				x = l.shapeSegment(shaper, params, si, seg, x)
			}
			if fed {
				l.Stops = append(l.Stops, proseStop{X: int32(x), End: int32(x), glyph: int32(len(l.Glyphs)), span: int32(si)})
				rest = rest[1:]
			}
		}
		if sp.Gap > 0 && len(l.Stops) > first && strings.HasSuffix(sp.Text, " ") {
			blank := &l.Stops[len(l.Stops)-1]
			x = int(blank.X) + int(float32(run.px)*sp.Gap+0.5)
			blank.End = int32(x)
		}
		w.mark(l.Stops[first:], sp.Text, sp.Whole && utf8.RuneCountInString(sp.Text) <= proseTokenWhole)
	}
	if l.browser {
		l.breakAsBrowser()
	}
}

func (l *ProseLayout) breakAsBrowser() {
	runes := make([]rune, 0, len(l.Stops))
	for _, sp := range l.spans {
		runes = append(runes, []rune(sp.Text)...)
	}
	may := make([]bool, len(runes)+1)
	var seg segmenter.Segmenter
	seg.Init(runes)
	for it := seg.LineIterator(); it.Next(); {
		may[it.Line().Offset] = true
	}
	for i := 1; i < len(l.Stops); i++ {
		st, prev := &l.Stops[i], runes[i-1]
		switch {
		case st.glyph < 0:
			st.Brk = breakNone
		case prev == '\n':
			st.Brk = breakHard
		case prev == '/':
			st.Brk = breakAny
		case prev == '-' && i > 1 && IsWordRune(runes[i-2]) && IsWordRune(runes[i]), may[i]:
			st.Brk = BreakWord
		default:
			st.Brk = breakAny
		}
	}
}

func (l *ProseLayout) shapeSegment(shaper *text.Shaper, params text.Parameters, si int, seg string, x int) int {
	if l.cell > 0 && uiview.AsciiOnly(seg) {
		return l.shapeCells(shaper, params, si, seg, x)
	}
	if !hasPicture(seg) {
		return l.shapeRun(shaper, params, si, seg, x, false)
	}
	for seg != "" {
		n, picture := pictureRun(seg)
		p := params
		if picture {
			p.PxPerEm = fixed.I(l.Runs[si].emoji)
		}
		x = l.shapeRun(shaper, p, si, seg[:n], x, picture)
		seg = seg[n:]
	}
	return x
}

func (l *ProseLayout) shapeRun(shaper *text.Shaper, params text.Parameters, si int, seg string, x int, picture bool) int {
	shaper.LayoutString(params, seg)
	run := &l.Runs[si]
	drop := fixed.Int26_6(0)
	if picture {
		drop = fixed.I(int(0.15*float32(run.emoji) + 0.075*float32(run.px) + 0.5))
	}
	first := len(l.Stops)
	var start, clusterStart, end, shift fixed.Int26_6
	clusterGlyph, begun := len(l.Glyphs), false
	for g, ok := shaper.NextGlyph(); ok; g, ok = shaper.NextGlyph() {
		if !begun {
			shift = fixed.I(x) - g.X
			start, clusterStart, begun = fixed.I(x), fixed.I(x), true
		}
		g.X += shift
		ascent, descent := g.Ascent.Ceil(), g.Descent.Ceil()
		if picture {
			g.Offset.Y += drop
			ascent, descent = ascent*run.px/run.emoji, descent*run.px/run.emoji
		}
		l.Glyphs = append(l.Glyphs, g)
		run.Ascent, run.Descent = max(run.Ascent, ascent), max(run.Descent, descent)
		end = g.X + g.Advance
		if g.Flags&text.FlagClusterBreak == 0 {
			continue
		}
		for k := 0; k < int(g.Runes); k++ {
			at := clusterStart + (end-clusterStart)*fixed.Int26_6(k)/fixed.Int26_6(g.Runes)
			stop := proseStop{X: int32(x + (at - start).Round()), glyph: -1, span: int32(si)}
			if k == 0 {
				stop.glyph = int32(clusterGlyph)
			}
			l.Stops = append(l.Stops, stop)
		}
		clusterStart, clusterGlyph = end, len(l.Glyphs)
	}
	if n := len(l.Glyphs); begun && l.Glyphs[n-1].Advance == 0 && strings.HasSuffix(seg, " ") && len(l.Stops)-first > 1 {
		shaper.LayoutString(params, " ")
		if g, ok := shaper.NextGlyph(); ok {
			end += g.Advance
		}
	}
	x += (end - start).Ceil()
	for i := first; i < len(l.Stops); i++ {
		l.Stops[i].End = int32(x)
		if i+1 < len(l.Stops) {
			l.Stops[i].End = l.Stops[i+1].X
		}
	}
	return x
}

func hasPicture(s string) bool {
	for _, r := range s {
		if r >= 0x200d && theme.IsEmoji(r) {
			return true
		}
	}
	return false
}

func pictureRun(s string) (n int, picture bool) {
	for i, r := range s {
		p := theme.IsEmoji(r)
		switch {
		case i == 0:
			picture = p
		case p != picture && !emojiJoiner(r):
			return i, picture
		}
	}
	return len(s), picture
}

func emojiJoiner(r rune) bool {
	return r == 0x200d || r == 0xfe0f || r >= 0xe0020 && r <= 0xe007f
}

func (l *ProseLayout) shapeCells(shaper *text.Shaper, params text.Parameters, si int, seg string, x int) int {
	shaper.LayoutString(params, seg)
	run := &l.Runs[si]
	r, clusterStart := 0, true
	var shift fixed.Int26_6
	for g, ok := shaper.NextGlyph(); ok; g, ok = shaper.NextGlyph() {
		if clusterStart {
			shift = fixed.I(x+r*l.cell) - g.X
			if r < len(seg) {
				shift += l.stems.Shift(rune(seg[r]))
			}
			for k := 0; k < int(g.Runes); k++ {
				stop := proseStop{X: int32(x + (r+k)*l.cell), End: int32(x + (r+k+1)*l.cell), glyph: -1, span: int32(si)}
				if k == 0 {
					stop.glyph = int32(len(l.Glyphs))
				}
				l.Stops = append(l.Stops, stop)
			}
		}
		g.X += shift
		run.Ascent, run.Descent = max(run.Ascent, g.Ascent.Ceil()), max(run.Descent, g.Descent.Ceil())
		l.Glyphs = append(l.Glyphs, g)
		clusterStart = g.Flags&text.FlagClusterBreak != 0
		if clusterStart {
			r += int(g.Runes)
		}
	}
	return x + r*l.cell
}

type proseWords struct {
	prev  rune
	word  int
	first rune
	glued bool
}

func (w *proseWords) mark(stops []proseStop, txt string, whole bool) {
	inToken, long, named := false, false, false
	i := 0
	for at, r := range txt {
		st := &stops[i]
		i++
		st.space = isBreakSpace(r)
		switch {
		case st.glyph < 0:
			st.Brk = breakNone
		case w.prev == '\n':
			st.Brk = breakHard
		case st.space:
			st.Brk = breakAny
		case isBreakSpace(w.prev):
			st.Brk = BreakWord
			if w.glued || whole && at > 0 {
				st.Brk = breakSoft
			}
		case inToken && named && strings.ContainsRune(proseSeparators, w.prev) && !strings.ContainsRune(proseSeparators, r):
			st.Brk = breakSoft
			if long {
				st.Brk = BreakWord
			}
		default:
			st.Brk = breakAny
		}
		if st.space {
			if w.word > 0 {
				w.glued = w.word == 1 && oneLetterWord(w.first)
			}
			w.word, inToken = 0, false
		} else {
			if w.word == 0 {
				w.first = r
			}
			w.word++
			w.glued = false
			if !inToken {
				inToken, named = true, false
				long = tokenRunes(txt[at:]) > proseTokenWhole
			}
			named = named || unicode.IsLetter(r) || unicode.IsDigit(r)
		}
		w.prev = r
	}
}

func isBreakSpace(r rune) bool {
	return r != ' ' && r != ' ' && unicode.IsSpace(r)
}

func oneLetterWord(r rune) bool {
	return strings.ContainsRune("aiouwzAIOUWZ", r)
}

func tokenRunes(s string) int {
	n := 0
	for _, r := range s {
		if isBreakSpace(r) {
			break
		}
		n++
	}
	return n
}

func (l *ProseLayout) pad(i int) int { return l.Runs[l.Stops[i].span].pad }

func (l *ProseLayout) origin(from int) int { return int(l.Stops[from].X) - l.pad(from) }

func (l *ProseLayout) shown(from, to int) int {
	for to > from && l.Stops[to-1].space {
		to--
	}
	return to
}

func (l *ProseLayout) fits(from, to, width int) bool {
	return l.span(from, to) <= width
}

func (l *ProseLayout) cut(from, to, width int) int {
	soft, anywhere, first := -1, -1, -1
	for i := from + 1; i < to; i++ {
		brk := l.Stops[i].Brk
		if brk == breakNone {
			continue
		}
		if first < 0 {
			first = i
		}
		if !l.fits(from, i, width) {
			break
		}
		anywhere = i
		if brk >= breakSoft {
			soft = i
		}
	}
	switch {
	case soft >= 0:
		return soft
	case anywhere >= 0:
		return anywhere
	case first >= 0:
		return first
	}
	return to
}

func (l *ProseLayout) line(from, to int) {
	origin := l.origin(from)
	end := l.shown(from, to)
	right := 0
	if end > from {
		right = int(l.Stops[end-1].End) - origin
		l.Size.X = max(l.Size.X, right+l.pad(end-1))
	}
	if l.align != ProseLeft && end > from {
		if left := l.width - right - l.pad(end-1); left > 0 {
			if l.align == ProseCentre {
				left /= 2
			}
			origin -= left
			right += left
		}
		l.Size.X = max(l.Size.X, l.width)
	}
	ln := proseLine{Y: l.Size.Y, first: len(l.frags)}
	ascent, descent := 0, 0
	for a := from; a < to; {
		span := l.Stops[a].span
		b := a + 1
		for b < to && l.Stops[b].span == span {
			b++
		}
		glyphEnd := len(l.Glyphs)
		if b < len(l.Stops) {
			glyphEnd = int(l.Stops[b].glyph)
		}
		run := l.Runs[span]
		f := proseFrag{
			Span: int(span), RuneAt: a, Runes: b - a,
			stops: l.Stops[a:b], origin: origin,
			Glyphs: l.Glyphs[l.Stops[a].glyph:glyphEnd],
			Ascent: run.Ascent, Descent: run.Descent,
		}
		if l.cell > 0 && len(f.Glyphs) > 0 && uiview.AsciiOnly(l.spans[span].Text) {
			f.Dx = f.Glyphs[0].X - fixed.I(int(l.Stops[a].X))
		}
		f.X = min(int(l.Stops[a].X)-origin, right)
		f.Width = max(min(int(l.Stops[b-1].End)-origin, right)-f.X, 0)
		ascent, descent = max(ascent, f.Ascent), max(descent, f.Descent)
		l.frags = append(l.frags, f)
		a = b
	}
	if l.height > 0 {
		ln.Height = l.height
		ln.Ascent = (l.height-l.strutAscent-l.strutDescent)/2 + l.strutAscent
	} else {
		ln.Height = int(float32(ascent+descent) * proseLineHeightScale)
		ln.Ascent = ascent
	}
	l.Size.Y += ln.Height
	l.Lines = append(l.Lines, ln)
}

func (l *ProseLayout) decorate(gtx layout.Context, ln proseLine) {
	base := ln.Y + ln.Ascent
	for i := 0; i < len(ln.Frags); i++ {
		f := ln.Frags[i]
		sp, run := l.spans[f.Span], l.Runs[f.Span]
		if f.Width > 0 {
			for _, s := range [2]ProseStroke{sp.Under, sp.Strike} {
				if !s.drawn() {
					continue
				}
				y := base + int(math.Round(float64(s.Offset)*float64(run.px)))
				thick := max(gtx.Dp(max(s.Width, 1)), 1)
				l.Rules = append(l.Rules, proseRule{Rect: image.Rect(f.X, y, f.X+f.Width, y+thick), Colour: s.Color, Dotted: s.Dotted})
			}
		}
		if !sp.Box.Drawn() || i > 0 && l.spans[ln.Frags[i-1].Span].Box == sp.Box {
			continue
		}
		x1 := f.X + f.Width
		for j := i + 1; j < len(ln.Frags) && l.spans[ln.Frags[j].Span].Box == sp.Box; j++ {
			x1 = ln.Frags[j].X + ln.Frags[j].Width
		}
		if x1 == f.X {
			continue
		}
		padY := int(float32(run.px)*sp.Box.PadY + 0.5)
		l.Boxes = append(l.Boxes, proseBoxRect{
			Rect:   image.Rect(f.X-run.pad, base-run.Ascent-padY, x1+run.pad, base+run.Descent+padY),
			Fill:   sp.Box.Fill,
			Radius: gtx.Dp(sp.Box.Radius),
		})
	}
}

func (l *ProseLayout) paintBoxes(gtx layout.Context) {
	for _, b := range l.Boxes {
		kit.FillRoundRectAt(gtx, b.Rect, b.Fill, b.Radius)
	}
}

func (l *ProseLayout) paint(gtx layout.Context, shaper *text.Shaper) {
	for _, ln := range l.Lines {
		for _, f := range ln.Frags {
			var t op.TransformStack
			if f.Dx != 0 {
				t = op.Affine(f32.AffineId().Offset(f32.Pt(float32(f.X)+float32(f.Dx)/64, float32(ln.Y+ln.Ascent)))).Push(gtx.Ops)
			} else {
				t = op.Offset(image.Pt(f.X, ln.Y+ln.Ascent)).Push(gtx.Ops)
			}
			outline := clip.Outline{Path: shaper.Shape(f.Glyphs)}.Op().Push(gtx.Ops)
			paint.ColorOp{Color: l.spans[f.Span].Color}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			outline.Pop()
			if call := shaper.Bitmaps(f.Glyphs); call != (op.CallOp{}) {
				call.Add(gtx.Ops)
			}
			t.Pop()
		}
	}
	for _, r := range l.Rules {
		if r.Dotted {
			fillDotsAt(gtx, r.Rect, r.Colour)
			continue
		}
		kit.FillRectAt(gtx, r.Rect, r.Colour)
	}
}

func fillDotsAt(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	d := r.Dy()
	if d <= 0 || r.Dx() <= 0 {
		return
	}
	var p clip.Path
	p.Begin(gtx.Ops)
	for x := r.Min.X; x+d <= r.Max.X; x += 4 * d {
		p.MoveTo(f32.Pt(float32(x), float32(r.Min.Y)))
		p.LineTo(f32.Pt(float32(x+d), float32(r.Min.Y)))
		p.LineTo(f32.Pt(float32(x+d), float32(r.Max.Y)))
		p.LineTo(f32.Pt(float32(x), float32(r.Max.Y)))
		p.Close()
	}
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

func (l *ProseLayout) linkUnder(p image.Point) (string, image.Rectangle) {
	for _, ln := range l.Lines {
		if p.Y < ln.Y || p.Y >= ln.Y+ln.Height {
			continue
		}
		for _, f := range ln.Frags {
			if link := l.spans[f.Span].Link; link != "" && p.X >= f.X && p.X < f.X+f.Width {
				return link, image.Rect(f.X, ln.Y, f.X+f.Width, ln.Y+ln.Height)
			}
		}
	}
	return "", image.Rectangle{}
}

func PaintProse(gtx layout.Context, shaper *text.Shaper, l *ProseLayout) layout.Dimensions {
	l.paintBoxes(gtx)
	l.paint(gtx, shaper)
	return l.dims()
}

func (l *ProseLayout) dims() layout.Dimensions {
	d := layout.Dimensions{Size: l.Size}
	if len(l.Lines) > 0 {
		d.Baseline = l.Size.Y - l.Lines[0].Ascent
	}
	return d
}

func (l *ProseLayout) lineAt(y int) (proseLine, bool) {
	if len(l.Lines) == 0 {
		return proseLine{}, false
	}
	for _, ln := range l.Lines {
		if y < ln.Y+ln.Height {
			return ln, true
		}
	}
	return l.Lines[len(l.Lines)-1], true
}

func (l *ProseLayout) PosAt(p image.Point) int {
	ln, ok := l.lineAt(p.Y)
	if !ok || len(ln.Frags) == 0 {
		return 0
	}
	first, last := ln.Frags[0], ln.Frags[len(ln.Frags)-1]
	if p.X < first.X {
		return first.RuneAt
	}
	for _, f := range ln.Frags {
		if p.X >= f.X+f.Width {
			continue
		}
		for i := 0; i < f.Runes; i++ {
			if p.X < f.At(i+1) {
				if p.X-f.At(i) < f.At(i+1)-p.X {
					return f.RuneAt + i
				}
				return f.RuneAt + i + 1
			}
		}
		return f.RuneAt + f.Runes
	}
	return last.RuneAt + last.Runes
}

func (l *ProseLayout) each(a, b int, fn func(ln proseLine, x0, x1 int)) {
	for _, ln := range l.Lines {
		x0, x1, on := 0, 0, false
		for _, f := range ln.Frags {
			lo, hi := max(a, f.RuneAt), min(b, f.RuneAt+f.Runes)
			if lo >= hi {
				continue
			}
			if !on {
				x0, on = f.At(lo-f.RuneAt), true
			}
			x1 = f.At(hi - f.RuneAt)
		}
		if on {
			fn(ln, x0, x1)
		}
	}
}

func (l *ProseLayout) Rects(a, b int) []image.Rectangle {
	var out []image.Rectangle
	l.each(a, b, func(ln proseLine, x0, x1 int) {
		out = append(out, image.Rect(x0, ln.Y, x1, ln.Y+ln.Height))
	})
	return out
}

func (l *ProseLayout) LinkAt(i int) string {
	for _, ln := range l.Lines {
		for _, f := range ln.Frags {
			if i >= f.RuneAt && i < f.RuneAt+f.Runes {
				return l.spans[f.Span].Link
			}
		}
	}
	return ""
}

func (l *ProseLayout) LinkRects() []image.Rectangle {
	var out []image.Rectangle
	for _, ln := range l.Lines {
		for _, f := range ln.Frags {
			if l.spans[f.Span].Link != "" {
				out = append(out, image.Rect(f.X, ln.Y, f.X+f.Width, ln.Y+ln.Height))
			}
		}
	}
	return out
}

func (l *ProseLayout) Text() string {
	var b strings.Builder
	for _, sp := range l.spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}

func IsWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func WordAround(text string, i int) (from, to int) {
	r := []rune(text)
	i = min(max(i, 0), len(r))
	from, to = i, i
	for from > 0 && IsWordRune(r[from-1]) {
		from--
	}
	for to < len(r) && IsWordRune(r[to]) {
		to++
	}
	return from, to
}
