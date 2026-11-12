package ui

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
	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/image/math/fixed"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type proseSpan struct {
	Font          font.Font
	Size          unit.Sp
	Color         color.NRGBA
	Text          string
	Link          string
	Whole         bool
	Under, Strike proseStroke
	Box           proseBox
	Gap           float32
}

type proseStroke struct {
	Color  color.NRGBA
	Width  unit.Dp
	Offset float32
}

const (
	proseUnderOffset  = 0.2
	proseStrikeOffset = -0.3
)

func proseUnderline(c color.NRGBA) proseStroke {
	return proseStroke{Color: c, Offset: proseUnderOffset}
}

func proseStrike(c color.NRGBA) proseStroke {
	return proseStroke{Color: c, Offset: proseStrikeOffset}
}

func (s proseStroke) drawn() bool { return s.Color.A != 0 }

type proseBox struct {
	Fill       color.NRGBA
	PadX, PadY float32
	Radius     unit.Dp
}

func (b proseBox) drawn() bool { return b.Fill.A != 0 }

type proseLeading struct {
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
	proseLeft proseAlign = iota
	proseCentre
	proseRight
)

type proseStop struct {
	x, end int32
	glyph  int32
	span   int32
	brk    uint8
	space  bool
}

const (
	breakNone uint8 = iota
	breakAny
	breakSoft
	breakWord
	breakHard
)

const (
	proseTokenWhole = 26
	proseSeparators = "/.-_:"
)

type proseRun struct {
	px, pad         int
	ascent, descent int
	emoji           int
}

type proseFrag struct {
	span            int
	runeAt, runes   int
	x, width        int
	stops           []proseStop
	origin          int
	glyphs          []text.Glyph
	ascent, descent int
	dx              fixed.Int26_6
}

func (f proseFrag) at(i int) int {
	x := f.x + f.width
	if i < f.runes {
		x = int(f.stops[i].x) - f.origin
	}
	return min(max(x, f.x), f.x+f.width)
}

type proseLine struct {
	y, height, ascent int
	frags             []proseFrag
	first             int
}

type proseBoxRect struct {
	rect   image.Rectangle
	fill   color.NRGBA
	radius int
}

type proseRule struct {
	rect   image.Rectangle
	colour color.NRGBA
}

type proseLayout struct {
	spans []proseSpan
	lines []proseLine
	size  image.Point
	runes int
	boxes []proseBoxRect
	rules []proseRule

	glyphs                    []text.Glyph
	stops                     []proseStop
	runs                      []proseRun
	frags                     []proseFrag
	width, height             int
	strutAscent, strutDescent int
	align                     proseAlign
	cell                      int
	stems                     *theme.StemTable
	browser                   bool
}

const proseLineHeightScale = 1.2

func layoutProse(gtx layout.Context, shaper *text.Shaper, spans []proseSpan, width int, lead proseLeading) *proseLayout {
	l := &proseLayout{spans: spans, cell: lead.Cell, stems: lead.Stems, browser: lead.Browser}
	l.shape(gtx, shaper)
	l.runes = len(l.stops)
	if l.runes == 0 {
		return l
	}
	px := 0
	for _, r := range l.runs {
		l.strutAscent, l.strutDescent, px = max(l.strutAscent, r.ascent), max(l.strutDescent, r.descent), max(px, r.px)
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
	for to := 1; to <= l.runes; to++ {
		if to < l.runes && l.stops[to].brk < breakWord {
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
		if to == l.runes || l.stops[to].brk == breakHard {
			l.line(from, to)
			from, last = to, -1
			continue
		}
		last = to
	}
	for i := range l.lines {
		ln := &l.lines[i]
		end := len(l.frags)
		if i+1 < len(l.lines) {
			end = l.lines[i+1].first
		}
		ln.frags = l.frags[ln.first:end:end]
		l.decorate(gtx, *ln)
	}
	return l
}

func measureProse(gtx layout.Context, shaper *text.Shaper, spans []proseSpan, browser bool) (narrowest, widest int) {
	l := &proseLayout{spans: spans, browser: browser}
	l.shape(gtx, shaper)
	word, line := 0, 0
	for to := 1; to <= len(l.stops); to++ {
		if to < len(l.stops) && l.stops[to].brk < breakWord {
			continue
		}
		narrowest = max(narrowest, l.span(word, to))
		word = to
		if to == len(l.stops) || l.stops[to].brk == breakHard {
			widest = max(widest, l.span(line, to))
			line = to
		}
	}
	return narrowest, widest
}

func (l *proseLayout) span(from, to int) int {
	end := l.shown(from, to)
	if end == from {
		return 0
	}
	return int(l.stops[end-1].end) + l.pad(end-1) - l.origin(from)
}

func (l *proseLayout) shape(gtx layout.Context, shaper *text.Shaper) {
	runes := 0
	for _, sp := range l.spans {
		runes += utf8.RuneCountInString(sp.Text)
	}
	if runes == 0 {
		return
	}
	l.glyphs = make([]text.Glyph, 0, runes)
	l.stops = make([]proseStop, 0, runes)
	l.runs = make([]proseRun, len(l.spans))

	var w proseWords
	x, boxed := 0, proseBox{}
	for si, sp := range l.spans {
		if sp.Text == "" {
			continue
		}
		run := &l.runs[si]
		run.px = gtx.Sp(sp.Size)
		run.emoji = gtx.Sp(theme.EmojiSize(sp.Size))
		if sp.Box.drawn() {
			run.pad = int(float32(run.px)*sp.Box.PadX + 0.5)
		}
		if sp.Box != boxed {
			if boxed.drawn() {
				x += l.runs[l.stops[len(l.stops)-1].span].pad
			}
			x += run.pad
			boxed = sp.Box
		}
		params := text.Parameters{Font: sp.Font, PxPerEm: fixed.I(run.px), MaxWidth: 1 << 24, Locale: gtx.Locale}
		first := len(l.stops)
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
				l.stops = append(l.stops, proseStop{x: int32(x), end: int32(x), glyph: int32(len(l.glyphs)), span: int32(si)})
				rest = rest[1:]
			}
		}
		if sp.Gap > 0 && len(l.stops) > first && strings.HasSuffix(sp.Text, " ") {
			blank := &l.stops[len(l.stops)-1]
			x = int(blank.x) + int(float32(run.px)*sp.Gap+0.5)
			blank.end = int32(x)
		}
		w.mark(l.stops[first:], sp.Text, sp.Whole && utf8.RuneCountInString(sp.Text) <= proseTokenWhole)
	}
	if l.browser {
		l.breakAsBrowser()
	}
}

func (l *proseLayout) breakAsBrowser() {
	runes := make([]rune, 0, len(l.stops))
	for _, sp := range l.spans {
		runes = append(runes, []rune(sp.Text)...)
	}
	may := make([]bool, len(runes)+1)
	var seg segmenter.Segmenter
	seg.Init(runes)
	for it := seg.LineIterator(); it.Next(); {
		may[it.Line().Offset] = true
	}
	for i := 1; i < len(l.stops); i++ {
		st, prev := &l.stops[i], runes[i-1]
		switch {
		case st.glyph < 0:
			st.brk = breakNone
		case prev == '\n':
			st.brk = breakHard
		case prev == '/':
			st.brk = breakAny
		case prev == '-' && i > 1 && isWordRune(runes[i-2]) && isWordRune(runes[i]), may[i]:
			st.brk = breakWord
		default:
			st.brk = breakAny
		}
	}
}

func (l *proseLayout) shapeSegment(shaper *text.Shaper, params text.Parameters, si int, seg string, x int) int {
	if l.cell > 0 && asciiOnly(seg) {
		return l.shapeCells(shaper, params, si, seg, x)
	}
	if !hasPicture(seg) {
		return l.shapeRun(shaper, params, si, seg, x, false)
	}
	for seg != "" {
		n, picture := pictureRun(seg)
		p := params
		if picture {
			p.PxPerEm = fixed.I(l.runs[si].emoji)
		}
		x = l.shapeRun(shaper, p, si, seg[:n], x, picture)
		seg = seg[n:]
	}
	return x
}

func (l *proseLayout) shapeRun(shaper *text.Shaper, params text.Parameters, si int, seg string, x int, picture bool) int {
	shaper.LayoutString(params, seg)
	run := &l.runs[si]
	drop := fixed.Int26_6(0)
	if picture {
		drop = fixed.I(int(0.15*float32(run.emoji) + 0.075*float32(run.px) + 0.5))
	}
	first := len(l.stops)
	var start, clusterStart, end, shift fixed.Int26_6
	clusterGlyph, begun := len(l.glyphs), false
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
		l.glyphs = append(l.glyphs, g)
		run.ascent, run.descent = max(run.ascent, ascent), max(run.descent, descent)
		end = g.X + g.Advance
		if g.Flags&text.FlagClusterBreak == 0 {
			continue
		}
		for k := 0; k < int(g.Runes); k++ {
			at := clusterStart + (end-clusterStart)*fixed.Int26_6(k)/fixed.Int26_6(g.Runes)
			stop := proseStop{x: int32(x + (at - start).Round()), glyph: -1, span: int32(si)}
			if k == 0 {
				stop.glyph = int32(clusterGlyph)
			}
			l.stops = append(l.stops, stop)
		}
		clusterStart, clusterGlyph = end, len(l.glyphs)
	}
	if n := len(l.glyphs); begun && l.glyphs[n-1].Advance == 0 && strings.HasSuffix(seg, " ") && len(l.stops)-first > 1 {
		shaper.LayoutString(params, " ")
		if g, ok := shaper.NextGlyph(); ok {
			end += g.Advance
		}
	}
	x += (end - start).Ceil()
	for i := first; i < len(l.stops); i++ {
		l.stops[i].end = int32(x)
		if i+1 < len(l.stops) {
			l.stops[i].end = l.stops[i+1].x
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

func (l *proseLayout) shapeCells(shaper *text.Shaper, params text.Parameters, si int, seg string, x int) int {
	shaper.LayoutString(params, seg)
	run := &l.runs[si]
	r, clusterStart := 0, true
	var shift fixed.Int26_6
	for g, ok := shaper.NextGlyph(); ok; g, ok = shaper.NextGlyph() {
		if clusterStart {
			shift = fixed.I(x+r*l.cell) - g.X
			if r < len(seg) {
				shift += l.stems.Shift(rune(seg[r]))
			}
			for k := 0; k < int(g.Runes); k++ {
				stop := proseStop{x: int32(x + (r+k)*l.cell), end: int32(x + (r+k+1)*l.cell), glyph: -1, span: int32(si)}
				if k == 0 {
					stop.glyph = int32(len(l.glyphs))
				}
				l.stops = append(l.stops, stop)
			}
		}
		g.X += shift
		run.ascent, run.descent = max(run.ascent, g.Ascent.Ceil()), max(run.descent, g.Descent.Ceil())
		l.glyphs = append(l.glyphs, g)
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
			st.brk = breakNone
		case w.prev == '\n':
			st.brk = breakHard
		case st.space:
			st.brk = breakAny
		case isBreakSpace(w.prev):
			st.brk = breakWord
			if w.glued || whole && at > 0 {
				st.brk = breakSoft
			}
		case inToken && named && strings.ContainsRune(proseSeparators, w.prev) && !strings.ContainsRune(proseSeparators, r):
			st.brk = breakSoft
			if long {
				st.brk = breakWord
			}
		default:
			st.brk = breakAny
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

func (l *proseLayout) pad(i int) int { return l.runs[l.stops[i].span].pad }

func (l *proseLayout) origin(from int) int { return int(l.stops[from].x) - l.pad(from) }

func (l *proseLayout) shown(from, to int) int {
	for to > from && l.stops[to-1].space {
		to--
	}
	return to
}

func (l *proseLayout) fits(from, to, width int) bool {
	return l.span(from, to) <= width
}

func (l *proseLayout) cut(from, to, width int) int {
	soft, anywhere, first := -1, -1, -1
	for i := from + 1; i < to; i++ {
		brk := l.stops[i].brk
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

func (l *proseLayout) line(from, to int) {
	origin := l.origin(from)
	end := l.shown(from, to)
	right := 0
	if end > from {
		right = int(l.stops[end-1].end) - origin
		l.size.X = max(l.size.X, right+l.pad(end-1))
	}
	if l.align != proseLeft && end > from {
		if left := l.width - right - l.pad(end-1); left > 0 {
			if l.align == proseCentre {
				left /= 2
			}
			origin -= left
			right += left
		}
		l.size.X = max(l.size.X, l.width)
	}
	ln := proseLine{y: l.size.Y, first: len(l.frags)}
	ascent, descent := 0, 0
	for a := from; a < to; {
		span := l.stops[a].span
		b := a + 1
		for b < to && l.stops[b].span == span {
			b++
		}
		glyphEnd := len(l.glyphs)
		if b < len(l.stops) {
			glyphEnd = int(l.stops[b].glyph)
		}
		run := l.runs[span]
		f := proseFrag{
			span: int(span), runeAt: a, runes: b - a,
			stops: l.stops[a:b], origin: origin,
			glyphs: l.glyphs[l.stops[a].glyph:glyphEnd],
			ascent: run.ascent, descent: run.descent,
		}
		if l.cell > 0 && len(f.glyphs) > 0 && asciiOnly(l.spans[span].Text) {
			f.dx = f.glyphs[0].X - fixed.I(int(l.stops[a].x))
		}
		f.x = min(int(l.stops[a].x)-origin, right)
		f.width = max(min(int(l.stops[b-1].end)-origin, right)-f.x, 0)
		ascent, descent = max(ascent, f.ascent), max(descent, f.descent)
		l.frags = append(l.frags, f)
		a = b
	}
	if l.height > 0 {
		ln.height = l.height
		ln.ascent = (l.height-l.strutAscent-l.strutDescent)/2 + l.strutAscent
	} else {
		ln.height = int(float32(ascent+descent) * proseLineHeightScale)
		ln.ascent = ascent
	}
	l.size.Y += ln.height
	l.lines = append(l.lines, ln)
}

func (l *proseLayout) decorate(gtx layout.Context, ln proseLine) {
	base := ln.y + ln.ascent
	for i := 0; i < len(ln.frags); i++ {
		f := ln.frags[i]
		sp, run := l.spans[f.span], l.runs[f.span]
		if f.width > 0 {
			for _, s := range [2]proseStroke{sp.Under, sp.Strike} {
				if !s.drawn() {
					continue
				}
				y := base + int(math.Round(float64(s.Offset)*float64(run.px)))
				thick := max(gtx.Dp(max(s.Width, 1)), 1)
				l.rules = append(l.rules, proseRule{rect: image.Rect(f.x, y, f.x+f.width, y+thick), colour: s.Color})
			}
		}
		if !sp.Box.drawn() || i > 0 && l.spans[ln.frags[i-1].span].Box == sp.Box {
			continue
		}
		x1 := f.x + f.width
		for j := i + 1; j < len(ln.frags) && l.spans[ln.frags[j].span].Box == sp.Box; j++ {
			x1 = ln.frags[j].x + ln.frags[j].width
		}
		if x1 == f.x {
			continue
		}
		padY := int(float32(run.px)*sp.Box.PadY + 0.5)
		l.boxes = append(l.boxes, proseBoxRect{
			rect:   image.Rect(f.x-run.pad, base-run.ascent-padY, x1+run.pad, base+run.descent+padY),
			fill:   sp.Box.Fill,
			radius: gtx.Dp(sp.Box.Radius),
		})
	}
}

func (l *proseLayout) paintBoxes(gtx layout.Context) {
	for _, b := range l.boxes {
		fillRoundRectAt(gtx, b.rect, b.fill, b.radius)
	}
}

func (l *proseLayout) paint(gtx layout.Context, shaper *text.Shaper) {
	for _, ln := range l.lines {
		for _, f := range ln.frags {
			var t op.TransformStack
			if f.dx != 0 {
				t = op.Affine(f32.AffineId().Offset(f32.Pt(float32(f.x)+float32(f.dx)/64, float32(ln.y+ln.ascent)))).Push(gtx.Ops)
			} else {
				t = op.Offset(image.Pt(f.x, ln.y+ln.ascent)).Push(gtx.Ops)
			}
			outline := clip.Outline{Path: shaper.Shape(f.glyphs)}.Op().Push(gtx.Ops)
			paint.ColorOp{Color: l.spans[f.span].Color}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			outline.Pop()
			if call := shaper.Bitmaps(f.glyphs); call != (op.CallOp{}) {
				call.Add(gtx.Ops)
			}
			t.Pop()
		}
	}
	for _, r := range l.rules {
		fillRectAt(gtx, r.rect, r.colour)
	}
}

func (l *proseLayout) dims() layout.Dimensions {
	d := layout.Dimensions{Size: l.size}
	if len(l.lines) > 0 {
		d.Baseline = l.size.Y - l.lines[0].ascent
	}
	return d
}

func (l *proseLayout) lineAt(y int) (proseLine, bool) {
	if len(l.lines) == 0 {
		return proseLine{}, false
	}
	for _, ln := range l.lines {
		if y < ln.y+ln.height {
			return ln, true
		}
	}
	return l.lines[len(l.lines)-1], true
}

func (l *proseLayout) posAt(p image.Point) int {
	ln, ok := l.lineAt(p.Y)
	if !ok || len(ln.frags) == 0 {
		return 0
	}
	first, last := ln.frags[0], ln.frags[len(ln.frags)-1]
	if p.X < first.x {
		return first.runeAt
	}
	for _, f := range ln.frags {
		if p.X >= f.x+f.width {
			continue
		}
		for i := 0; i < f.runes; i++ {
			if p.X < f.at(i+1) {
				if p.X-f.at(i) < f.at(i+1)-p.X {
					return f.runeAt + i
				}
				return f.runeAt + i + 1
			}
		}
		return f.runeAt + f.runes
	}
	return last.runeAt + last.runes
}

func (l *proseLayout) each(a, b int, fn func(ln proseLine, x0, x1 int)) {
	for _, ln := range l.lines {
		x0, x1, on := 0, 0, false
		for _, f := range ln.frags {
			lo, hi := max(a, f.runeAt), min(b, f.runeAt+f.runes)
			if lo >= hi {
				continue
			}
			if !on {
				x0, on = f.at(lo-f.runeAt), true
			}
			x1 = f.at(hi - f.runeAt)
		}
		if on {
			fn(ln, x0, x1)
		}
	}
}

func (l *proseLayout) rects(a, b int) []image.Rectangle {
	var out []image.Rectangle
	l.each(a, b, func(ln proseLine, x0, x1 int) {
		out = append(out, image.Rect(x0, ln.y, x1, ln.y+ln.height))
	})
	return out
}

func (l *proseLayout) linkAt(i int) string {
	for _, ln := range l.lines {
		for _, f := range ln.frags {
			if i >= f.runeAt && i < f.runeAt+f.runes {
				return l.spans[f.span].Link
			}
		}
	}
	return ""
}

func (l *proseLayout) linkRects() []image.Rectangle {
	var out []image.Rectangle
	for _, ln := range l.lines {
		for _, f := range ln.frags {
			if l.spans[f.span].Link != "" {
				out = append(out, image.Rect(f.x, ln.y, f.x+f.width, ln.y+ln.height))
			}
		}
	}
	return out
}

func (l *proseLayout) text() string {
	var b strings.Builder
	for _, sp := range l.spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func wordAround(text string, i int) (from, to int) {
	r := []rune(text)
	i = min(max(i, 0), len(r))
	from, to = i, i
	for from > 0 && isWordRune(r[from-1]) {
		from--
	}
	for to < len(r) && isWordRune(r[to]) {
		to++
	}
	return from, to
}
