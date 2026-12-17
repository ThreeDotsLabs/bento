package storyboard

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func outlineWords(k Keyframe) []string {
	var words []string
	for _, o := range k.Outlines {
		words = append(words, o.Words)
	}
	return append(words, subjectWords(k)...)
}

func (s *show) outlines(k Keyframe) []wordsAt {
	var out []wordsAt
	for _, o := range k.Outlines {
		n := utf8.RuneCountInString(o.Words)
		if o.Part != "" {
			n = utf8.RuneCountInString(o.Part)
		}
		for _, r := range s.wordsOf(o) {
			if !slices.ContainsFunc(out, func(w wordsAt) bool { return w.r == r }) {
				out = append(out, wordsAt{r: r, n: n})
			}
		}
	}
	return out
}

type wordsAt struct {
	r image.Rectangle
	n int
}

func wordsLoop(w image.Rectangle, n int) (image.Rectangle, float32) {
	cell := float32(w.Dx()) / float32(max(n, 1))
	half := int(cell/2 + 0.5)
	return image.Rect(w.Min.X-half, w.Min.Y, w.Max.X+half, w.Max.Y+int(float32(w.Dy())*0.04+0.5)), float32(w.Dy()) / markWordsUnit
}

const markWordsUnit = 30

func (s *show) wordsOf(o Outline) []image.Rectangle {
	var out, under []image.Rectangle
	for n := 0; ; n++ {
		r, ok := s.anchor(scene.Target{Label: "term-word:" + o.Words, Nth: n})
		if !ok {
			break
		}
		if !s.within(r, o.In, true) {
			continue
		}
		if o.Part != "" {
			at := strings.Index(o.Words, o.Part)
			n := utf8.RuneCountInString(o.Words)
			if at >= 0 && n > 0 {
				from := utf8.RuneCountInString(o.Words[:at])
				w := float32(r.Dx()) / float32(n)
				r.Min.X, r.Max.X = r.Min.X+int(w*float32(from)), r.Min.X+int(w*float32(from+utf8.RuneCountInString(o.Part)))
			}
		}
		if s.within(r, o.Not, false) {
			under = append(under, r)
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 && len(under) > 0 {
		return under[len(under)-1:]
	}
	return out
}

type subjectPart struct {
	r, in, words image.Rectangle
	ts           []scene.Target
}

func (s *show) subject(k Keyframe) []subjectPart {
	sc, n, rest := SceneOf(k.Name)
	if n == 0 || !rest {
		return nil
	}
	var parts []subjectPart
	for _, o := range sc.Subject {
		if o.Words == "" {
			if a, ok := s.anchor(o.In); ok {
				if t, ok := s.anchor(o.Top); ok && o.Top != (scene.Target{}) {
					a.Min.Y = min(a.Min.Y, t.Min.Y)
				}
				if c, ok := s.anchor(o.Across); ok && o.Across != (scene.Target{}) {
					a.Min.X, a.Max.X = c.Min.X, c.Max.X
				}
				parts = append(parts, subjectPart{r: a, ts: []scene.Target{o.In}})
			}
			continue
		}
		rs := s.wordsOf(o)
		if len(rs) == 0 {
			continue
		}
		r := rs[len(rs)-1]
		words := r
		in, _ := s.anchor(o.In)
		if !in.Empty() {
			r.Min.X, r.Max.X = in.Min.X, in.Max.X
		}
		parts = append(parts, subjectPart{r: r, in: in, words: words, ts: []scene.Target{o.In}})
	}
	if sc.Apart || len(parts) == 0 {
		return parts
	}
	u := parts[0]
	u.ts = append([]scene.Target{}, u.ts...)
	for _, p := range parts[1:] {
		u.r, u.in, u.words = u.r.Union(p.r), u.in.Union(p.in), u.words.Union(p.words)
		u.ts = append(u.ts, p.ts...)
	}
	return []subjectPart{u}
}

func (s *show) underlines(k Keyframe) []image.Rectangle {
	var out []image.Rectangle
	margin := int(2 * s.o.Scale)
	for _, u := range k.Underlines {
		in, ok := s.anchor(u.In)
		if !ok {
			continue
		}
		var place, words image.Rectangle
		for n := 0; ; n++ {
			a, ok := s.anchor(scene.Target{Prefix: "agent-place:", Nth: n})
			if !ok {
				break
			}
			if a.In(in) {
				place = a
				break
			}
		}
		for n := 0; ; n++ {
			a, ok := s.anchor(scene.Target{Label: u.Words, Nth: n})
			if !ok {
				break
			}
			if a.Min.In(place) {
				words = a
				break
			}
		}
		if place.Empty() || words.Empty() {
			continue
		}
		y := place.Max.Y - margin
		out = append(out, image.Rect(words.Min.X, y-int(1*s.o.Scale), place.Max.X-margin, y+int(1*s.o.Scale)))
	}
	return out
}

func (s *show) within(r image.Rectangle, t scene.Target, none bool) bool {
	if t == (scene.Target{}) {
		return none
	}
	a, ok := s.anchor(t)
	return ok && r.In(a)
}

const (
	markDrawOn = 450 * time.Millisecond
	markHand   = 1.25
)

type markTime struct {
	seed         uint32
	words, rings float64
}

func drawnBy(t, from time.Duration) float64 {
	return smooth(clamp01(float64(t-from) / float64(markDrawOn)))
}

func handRing(gtx layout.Context, buf *loopBuf, r image.Rectangle, free [4]bool, ink, halo color.NRGBA, unit float32, seed uint32, drawn float64) {
	if drawn <= 0 || r.Empty() {
		return
	}
	w := max(unit, 0.5)
	in := func(f bool, drift float64) float32 {
		if f {
			return w * float32(drift) / 2
		}
		return 0
	}
	b := loopBox{
		min:  f32.Pt(float32(r.Min.X)+in(free[0], loopDriftX), float32(r.Min.Y)+in(free[1], loopDriftY)),
		max:  f32.Pt(float32(r.Max.X)-in(free[2], loopDriftX), float32(r.Max.Y)-in(free[3], loopDriftY)),
		free: free,
	}
	path := loop(gtx.Ops, b, w, seed, drawn, buf)
	if halo.A > 0 {
		paint.FillShape(gtx.Ops, halo, clip.Stroke{Path: path, Width: 2*w + 2*markHalo*w}.Op())
	}
	paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: path, Width: 2 * w}.Op())
}

const markHalo = 0.8

func markInk() color.NRGBA     { return theme.Accent }
func markHaloInk() color.NRGBA { return theme.Bg }

func freeOf(h, natural image.Rectangle) [4]bool {
	return [4]bool{h.Min.X == natural.Min.X, h.Min.Y == natural.Min.Y, h.Max.X == natural.Max.X, h.Max.Y == natural.Max.Y}
}

const (
	ringGap              = 4
	wordsGapX, wordsGapY = 8, 3
)

const ringRoom = 8

func (s *show) roomOf(k Keyframe) (image.Rectangle, bool) {
	parts := s.subject(k)
	if len(parts) == 0 {
		return image.Rectangle{}, false
	}
	dp := func(v float32) int { return int(math.Ceil(float64(v * s.o.Scale))) }
	content := image.Rectangle{Max: s.area.Size()}
	var u image.Rectangle
	for _, p := range parts {
		var bars []image.Rectangle
		for _, t := range barsOver {
			if b, ok := s.anchor(t); ok && !s.pad.holds(p.ts, t) {
				bars = append(bars, b)
			}
		}
		r, _ := underBar(p.r.Intersect(content), bars)
		r = r.Inset(-dp(ringGap))
		if !p.in.Empty() {
			r = grow(p.r, dp(wordsGapX), dp(wordsGapY)).Intersect(p.in.Inset(dp(1)))
		}
		u = u.Union(r)
	}
	return u.Inset(-dp(1 + ringRoom)).Intersect(content), true
}

var barsOver = []scene.Target{scene.Label("ship:foot")}

func underBar(r image.Rectangle, bars []image.Rectangle) (image.Rectangle, image.Rectangle) {
	for _, b := range bars {
		over := b.Min.X <= r.Min.X && b.Max.X >= r.Max.X
		if over && b.Min.Y > r.Min.Y && r.Max.Y-b.Min.Y > b.Dy()/3 {
			r.Max.Y = b.Min.Y
			return r, b
		}
	}
	return r, image.Rectangle{}
}

type marksDrawn struct {
	holes, rings, marks []image.Rectangle
	outlined            int
	played              []image.Rectangle
	of, in              []image.Rectangle
	subject             image.Rectangle
}

func (s *show) drawMarks(gtx layout.Context, k Keyframe, p placing, dim float32, mt markTime) marksDrawn {
	m := op.Record(gtx.Ops)
	defer func() { op.Defer(gtx.Ops, m.Stop()) }()
	var d marksDrawn
	units := s.units[:0]
	for _, w := range s.outlines(k) {
		r, u := wordsLoop(p.toWindow(w.r), w.n)
		d.marks = append(d.marks, r)
		units = append(units, u)
	}
	s.units = units
	outlined := len(d.marks)
	d.outlined = outlined
	for _, r := range s.underlines(k) {
		d.marks = append(d.marks, p.toWindow(r))
	}
	if parts := s.subject(k); len(parts) > 0 && dim > 0 {
		d.holes, d.of, d.in = s.holesOf(gtx, parts, p)
		for _, h := range d.holes {
			d.subject = d.subject.Union(h)
		}
		dimAround(gtx, s.area, d.holes, markUnit(gtx), uint8(dimAlpha*dim))
		for i, h := range d.holes {
			if slices.ContainsFunc(d.marks, func(m image.Rectangle) bool { return m.Overlaps(h) }) {
				continue
			}
			natural := d.of[i].Inset(-gtx.Dp(ringGap))
			if !d.in[i].Empty() {
				natural = grow(d.of[i], gtx.Dp(wordsGapX), gtx.Dp(wordsGapY))
			}
			a := uint8(255 * dim)
			handRing(gtx, &s.loops, h, freeOf(h, natural), withAlpha(markInk(), a), withAlpha(markHaloInk(), a), markUnit(gtx), mt.seed+uint32(i)*7, mt.rings)
			d.rings = append(d.rings, h)
		}
	}
	for i, r := range d.marks {
		if s.marksOff {
			break
		}
		if i < outlined {
			handRing(gtx, &s.loops, r, [4]bool{}, markInk(), color.NRGBA{}, units[i], mt.seed+uint32(i)*11, mt.words)
		} else {
			fillRect(gtx, r, markInk())
		}
	}
	return d
}

func (s *show) drawRings(gtx layout.Context, p placing, ts []scene.Target, drawn []float64, seed uint32) []image.Rectangle {
	if len(ts) == 0 {
		return nil
	}
	m := op.Record(gtx.Ops)
	defer func() { op.Defer(gtx.Ops, m.Stop()) }()
	out, on := s.ringsOut[:0], s.ringsOn[:0]
	defer func() { s.ringsOut, s.ringsOn = out, on }()
	touch := gtx.Dp(2)
	for i, t := range ts {
		a, ok := s.anchor(t)
		if !ok {
			continue
		}
		r := p.toWindow(a)
		d := 1.0
		if i < len(drawn) {
			d = drawn[i]
		}
		if j := slices.IndexFunc(out, func(o image.Rectangle) bool { return o.Inset(-touch).Overlaps(r) }); j >= 0 {
			out[j], on[j] = out[j].Union(r), min(on[j], d)
			continue
		}
		out, on = append(out, r), append(on, d)
	}
	for i, e := range out {
		natural := e.Inset(-gtx.Dp(markAir))
		h := natural
		for _, n := range s.controls() {
			h = clearOf(h, e, n)
		}
		for _, n := range s.wordsBeside(e) {
			h = clearOf(h, e, n)
		}
		out[i] = h
		if s.marksOff {
			continue
		}
		handRing(gtx, &s.loops, h, freeOf(h, natural), markInk(), markHaloInk(), markUnit(gtx), seed+uint32(i)*13, on[i])
	}
	return out
}

const markAir = 5

func markUnit(gtx layout.Context) float32 { return gtx.Metric.PxPerDp * markHand }

func (s *show) holesOf(gtx layout.Context, parts []subjectPart, p placing) (holes, of, in []image.Rectangle) {
	beside := s.controls()
	content := image.Rectangle{Max: s.area.Size()}
	for _, part := range parts {
		var bars []image.Rectangle
		for _, t := range barsOver {
			if b, ok := s.pad.Anchor(t); ok && !s.pad.holds(part.ts, t) {
				bars = append(bars, b)
			}
		}
		w, bar := underBar(p.toWindow(part.r.Intersect(content)), bars)
		h := w.Inset(-gtx.Dp(ringGap))
		if !bar.Empty() {
			h.Max.Y = min(h.Max.Y, bar.Min.Y-gtx.Dp(ringRoom)-gtx.Dp(2)/2)
		} else {
			for _, b := range bars {
				h = clearOf(h, w, b.Inset(gtx.Dp(2)))
			}
		}
		if part.in.Empty() {
			for _, n := range beside {
				h = clearOf(h, w, n)
			}
			for _, n := range s.wordsBeside(w) {
				h = clearOf(h, w, n)
			}
		} else {
			h = grow(w, gtx.Dp(wordsGapX), gtx.Dp(wordsGapY)).Intersect(p.toWindow(part.in).Inset(gtx.Dp(1)))
			w = p.toWindow(part.words)
		}
		var across image.Rectangle
		if !part.in.Empty() {
			across = p.toWindow(part.in)
		}
		holes, of, in = append(holes, h), append(of, w), append(in, across)
	}
	for i := range holes {
		for j := range holes {
			if i != j {
				holes[i] = apart(holes[i], of[i], of[j])
			}
		}
	}
	view := s.area.Inset(gtx.Dp(ringRoom) + gtx.Dp(2)/2)
	var keptHoles, keptOf, keptIn []image.Rectangle
	for i, h := range holes {
		if h = h.Intersect(view); !h.Empty() {
			keptHoles, keptOf, keptIn = append(keptHoles, h), append(keptOf, of[i]), append(keptIn, in[i])
		}
	}
	return keptHoles, keptOf, keptIn
}

func (s *show) wordsBeside(e image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	tall := int(48 * s.o.Scale)
	for _, a := range anchors(s.pad.Semantics(), nil) {
		r := a.Bounds
		if anchorName(a.Label) || r.Dy() > tall || r.Dx() > s.area.Dx() || r.Inset(-1).Overlaps(e) || e.In(r) || slices.Contains(out, r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (s *show) controls() []image.Rectangle {
	var out []image.Rectangle
	for _, l := range s.pad.Labels() {
		if !controlLabel(l) {
			continue
		}
		for n := 0; ; n++ {
			a, ok := s.pad.Anchor(scene.Target{Label: l, Nth: n})
			if !ok {
				break
			}
			out = append(out, a)
		}
	}
	return out
}

func controlLabel(l string) bool {
	for _, p := range []string{"btn:", "ship:compare", "tab:", "segmented:", "ship-view:", "link:", "task-clear"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

func clearOf(h, w, n image.Rectangle) image.Rectangle {
	if n.Overlaps(w) || !n.Overlaps(h) {
		return h
	}
	across := n.Min.Y < w.Max.Y && n.Max.Y > w.Min.Y
	down := n.Min.X < w.Max.X && n.Max.X > w.Min.X
	switch {
	case across && n.Min.X >= w.Max.X:
		h.Max.X = min(h.Max.X, (w.Max.X+n.Min.X)/2)
	case across && n.Max.X <= w.Min.X:
		h.Min.X = max(h.Min.X, (n.Max.X+w.Min.X)/2)
	case down && n.Min.Y >= w.Max.Y:
		h.Max.Y = min(h.Max.Y, (w.Max.Y+n.Min.Y)/2)
	case down && n.Max.Y <= w.Min.Y:
		h.Min.Y = max(h.Min.Y, (n.Max.Y+w.Min.Y)/2)
	}
	return h
}

func apart(h, w, o image.Rectangle) image.Rectangle {
	switch {
	case o.Min.X >= w.Max.X:
		h.Max.X = min(h.Max.X, (w.Max.X+o.Min.X)/2)
	case o.Max.X <= w.Min.X:
		h.Min.X = max(h.Min.X, (o.Max.X+w.Min.X)/2)
	}
	switch {
	case o.Min.Y >= w.Max.Y:
		h.Max.Y = min(h.Max.Y, (w.Max.Y+o.Min.Y)/2)
	case o.Max.Y <= w.Min.Y:
		h.Min.Y = max(h.Min.Y, (o.Max.Y+w.Min.Y)/2)
	}
	return h
}

const dimAlpha = 200

func dimAround(gtx layout.Context, area image.Rectangle, holes []image.Rectangle, unit float32, alpha uint8) {
	var path clip.Path
	path.Begin(gtx.Ops)
	pt := func(x, y float64) f32.Point { return f32.Pt(float32(x), float32(y)) }
	box := func(r image.Rectangle, rad float64, back bool) {
		l, t, rt, b := float64(r.Min.X), float64(r.Min.Y), float64(r.Max.X), float64(r.Max.Y)
		k := rad * (1 - 0.5523)
		if !back {
			path.MoveTo(pt(l+rad, t))
			path.LineTo(pt(rt-rad, t))
			path.CubeTo(pt(rt-k, t), pt(rt, t+k), pt(rt, t+rad))
			path.LineTo(pt(rt, b-rad))
			path.CubeTo(pt(rt, b-k), pt(rt-k, b), pt(rt-rad, b))
			path.LineTo(pt(l+rad, b))
			path.CubeTo(pt(l+k, b), pt(l, b-k), pt(l, b-rad))
			path.LineTo(pt(l, t+rad))
			path.CubeTo(pt(l, t+k), pt(l+k, t), pt(l+rad, t))
		} else {
			path.MoveTo(pt(l+rad, t))
			path.CubeTo(pt(l+k, t), pt(l, t+k), pt(l, t+rad))
			path.LineTo(pt(l, b-rad))
			path.CubeTo(pt(l, b-k), pt(l+k, b), pt(l+rad, b))
			path.LineTo(pt(rt-rad, b))
			path.CubeTo(pt(rt-k, b), pt(rt, b-k), pt(rt, b-rad))
			path.LineTo(pt(rt, t+rad))
			path.CubeTo(pt(rt, t+k), pt(rt-k, t), pt(rt-rad, t))
		}
		path.Close()
	}
	box(area, 0, false)
	for _, h := range holes {
		h = h.Intersect(area)
		if h.Empty() {
			continue
		}
		box(h, loopRadius(float64(h.Dx()), float64(h.Dy()), unit), true)
	}
	paint.FillShape(gtx.Ops, color.NRGBA{A: alpha}, clip.Outline{Path: path.End()}.Op())
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = uint8(int(c.A) * int(a) / 255)
	return c
}
