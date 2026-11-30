package usage

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	chartHeight unit.Dp = 200
	chartAxis   unit.Dp = 44
	chartTop    unit.Dp = 22
	chartBottom unit.Dp = 22
)

type chartState struct {
	tag      struct{}
	hovering bool
	hoverX   float32

	key  chartKey
	ops  op.Ops
	plot op.CallOp
}

type chartKey struct {
	model modelKey
	size  image.Point
	mode  theme.Mode
	scale float32
}

type chartGeom struct {
	left, top, width, height int
	start, end               time.Time
}

func (g chartGeom) x(at time.Time) float32 {
	frac := float64(at.Sub(g.start)) / float64(g.end.Sub(g.start))
	return float32(g.left) + float32(math.Max(0, math.Min(1, frac))*float64(g.width))
}

func (g chartGeom) y(v float64) float32 {
	return float32(g.top) + float32(g.height)*float32(1-math.Max(0, math.Min(v, 100))/100)
}

func (g chartGeom) at(x float32) time.Time {
	frac := math.Max(0, math.Min(1, float64(x-float32(g.left))/float64(g.width)))
	return g.start.Add(time.Duration(frac * float64(g.end.Sub(g.start))))
}

func (t *Tab) chart(gtx layout.Context, m *tabModel) layout.Dimensions {
	return kit.LabelledBox("usage:chart", func(gtx layout.Context) layout.Dimensions { return t.chartBody(gtx, m) })(gtx)
}

func (t *Tab) chartBody(gtx layout.Context, m *tabModel) layout.Dimensions {
	v := &t.view
	c := &m.Chart
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(chartHeight))
	g := chartGeom{left: gtx.Dp(chartAxis), top: gtx.Dp(chartTop), start: c.Start, end: c.End}
	g.width, g.height = size.X-g.left-gtx.Dp(8), size.Y-g.top-gtx.Dp(chartBottom)
	if g.width <= 0 || g.height <= 0 || !c.End.After(c.Start) {
		return layout.Dimensions{Size: size}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.chart.tag, Kinds: pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			v.chart.hovering = pe.Kind == pointer.Move
			v.chart.hoverX = pe.Position.X
		}
	}
	event.Op(gtx.Ops, &v.chart.tag)
	key := chartKey{model: m.key, size: size, mode: theme.Current(), scale: gtx.Metric.PxPerDp}
	if v.chart.key != key {
		v.chart.key = key
		v.chart.ops.Reset()
		pgtx := gtx
		pgtx.Ops = &v.chart.ops
		rec := op.Record(pgtx.Ops)
		t.plot(pgtx, c, g)
		v.chart.plot = rec.Stop()
	}
	v.chart.plot.Add(gtx.Ops)
	if v.chart.hovering && v.chart.hoverX >= float32(g.left) && v.chart.hoverX <= float32(g.left+g.width) {
		x := int(v.chart.hoverX)
		kit.FillRectAt(gtx, image.Rect(x, g.top, x+1, g.top+g.height), theme.TextDim)
		t.chartBox(gtx, c, g, g.at(v.chart.hoverX), size)
	}
	return layout.Dimensions{Size: size}
}

func (t *Tab) plot(gtx layout.Context, c *chartModel, g chartGeom) {
	right := g.left + g.width
	amber := theme.StatusColor(core.Working)
	for _, val := range []float64{0, 50, 100} {
		yy := int(g.y(val))
		if val < 100 {
			kit.FillRectAt(gtx, image.Rect(g.left, yy, right, yy+1), theme.Border)
		}
		t.chartLabel(gtx, theme.FontMono, theme.TextDim, fmt.Sprintf("%.0f%%", val), func(d image.Point) image.Point {
			return image.Pt(g.left-gtx.Dp(6)-d.X, yy-d.Y/2)
		})
	}
	below := g.top + g.height + gtx.Dp(5)
	var reset chartText
	if !c.ResetsAt.IsZero() {
		reset = t.measure(gtx, theme.FontUI, theme.TextDim, "resets "+core.UsageClock(c.ResetsAt, c.Now))
	}
	ticks := make([]chartText, len(c.Ticks))
	sizes := make([]image.Point, len(c.Ticks))
	for i, tk := range c.Ticks {
		xx := int(g.x(tk.At))
		if tk.Line {
			kit.FillRectAt(gtx, image.Rect(xx, g.top, xx+1, g.top+g.height), withAlpha(theme.Border, 0x99))
		}
		if tk.Label != "" {
			ticks[i] = t.measure(gtx, theme.FontUI, theme.TextDim, tk.Label)
			sizes[i] = ticks[i].size
		}
	}
	resetAt, at, shown := axisPlaces(g, c.Ticks, sizes, reset.size, below, gtx.Dp(4), gtx.Dp(8))
	reset.draw(gtx, resetAt)
	for i := range ticks {
		if shown[i] {
			ticks[i].draw(gtx, at[i])
		}
	}
	for _, w := range c.Weeks {
		t.bands(gtx, c, w, g)
	}
	for _, w := range c.Weeks {
		t.dashed(gtx, []f32.Point{{X: g.x(w.Start), Y: g.y(0)}, {X: g.x(w.End), Y: g.y(100)}}, gtx.Dp(2), gtx.Dp(4), 1, theme.TextFaint)
	}
	t.dashed(gtx, []f32.Point{{X: float32(g.left), Y: g.y(100)}, {X: float32(right), Y: g.y(100)}}, gtx.Dp(4), gtx.Dp(3), 1, amber)
	taken := []image.Rectangle{t.chartLabel(gtx, theme.FontUI, amber, "the plan's limit", func(d image.Point) image.Point {
		return image.Pt(g.left+gtx.Dp(6), int(g.y(100))-d.Y-gtx.Dp(3))
	})}
	if !c.RecordFrom.IsZero() {
		xx := g.x(c.RecordFrom)
		t.dashed(gtx, []f32.Point{{X: xx, Y: float32(g.top)}, {X: xx, Y: float32(g.top + g.height)}}, gtx.Dp(3), gtx.Dp(3), float32(gtx.Dp(1.5)), theme.Accent)
		taken = append(taken, image.Rect(int(xx)-1, g.top, int(xx)+2, g.top+g.height), t.chartLabel(gtx, theme.FontUIMedium, theme.Accent, c.RecordWord, func(d image.Point) image.Point {
			return image.Pt(int(xx)-d.X-gtx.Dp(8), g.top+gtx.Dp(4))
		}))
	}
	limit := right
	if !c.Now.IsZero() {
		nx, ny := g.x(c.Now), g.y(c.Used)
		limit = int(nx) - gtx.Dp(6)
		if c.HasForecast {
			taken = append(taken, t.forecast(gtx, c, g, nx, ny)...)
		}
		kit.FillRectAt(gtx, image.Rect(int(nx), g.top, int(nx)+1, g.top+g.height), theme.Text)
		r := gtx.Dp(4)
		kit.FillEllipse(gtx, image.Rect(int(nx)-r-2, int(ny)-r-2, int(nx)+r+2, int(ny)+r+2), theme.Bg)
		kit.FillEllipse(gtx, image.Rect(int(nx)-r, int(ny)-r, int(nx)+r, int(ny)+r), theme.Text)
		early := c.Now.Sub(c.Start) < c.End.Sub(c.Start)/5
		nowAt := t.chartLabel(gtx, theme.FontUIBold, theme.Text, "now "+core.UsedPercent(c.Used), func(d image.Point) image.Point {
			switch {
			case early:
				return image.Pt(int(nx)+gtx.Dp(8), int(ny)-d.Y-gtx.Dp(4))
			case !c.RecordFrom.IsZero():
				return image.Pt(int(nx)+gtx.Dp(8), int(ny)+gtx.Dp(6))
			}
			return image.Pt(int(nx)-d.X-gtx.Dp(8), int(ny)-d.Y-gtx.Dp(4))
		})
		taken = append(taken, nowAt)
		if c.Note != "" {
			taken = append(taken, t.chartLabel(gtx, theme.FontUIMedium, inkOf(c.NoteInk), c.Note, func(d image.Point) image.Point {
				return noteAt(d, image.Pt(int(nx)+gtx.Dp(10), int(ny)-d.Y-gtx.Dp(10)), nowAt, right, gtx.Dp(10))
			}))
		}
	}
	t.chartLabelWhere(gtx, theme.FontUI, theme.TextFaint, "an even week", func(d image.Point) (image.Point, bool) {
		return evenWeekAt(c, g, d, limit, taken, gtx.Dp(4))
	})
}

func noteAt(size, want image.Point, now image.Rectangle, right, gap int) image.Point {
	at := image.Pt(min(want.X, right-size.X), want.Y)
	if (image.Rectangle{Min: at, Max: at.Add(size)}).Overlaps(now.Inset(-gap / 2)) {
		at = image.Pt(min(now.Max.X+gap, right-size.X), now.Min.Y)
	}
	return at
}

func evenWeekAt(c *chartModel, g chartGeom, d image.Point, limit int, taken []image.Rectangle, gap int) (image.Point, bool) {
	for _, w := range c.Weeks {
		for _, f := range []float64{0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8} {
			at := w.Start.Add(time.Duration(f * float64(w.End.Sub(w.Start))))
			x, y := int(g.x(at)), int(g.y(100*f))
			for _, pt := range []image.Point{{X: x - d.X - gap, Y: y - d.Y - gap/2}, {X: x + gap, Y: y + gap/2}} {
				r := image.Rectangle{Min: pt, Max: pt.Add(d)}
				switch {
				case r.Min.X < g.left || r.Max.X > limit || r.Min.Y < g.top || r.Max.Y > g.top+g.height:
				case float32(r.Max.Y+gap/2) > g.y(c.peak(g.at(float32(r.Min.X)), g.at(float32(r.Max.X)))):
				case !runsIntoNone(r, taken, gap):
				default:
					return pt, true
				}
			}
		}
	}
	return image.Point{}, false
}

func (c *chartModel) peak(from, to time.Time) float64 {
	top := 0.0
	for _, w := range c.Weeks {
		prev := 0.0
		for _, p := range w.Points {
			total := 0.0
			for _, v := range p.Parts {
				total += v
			}
			if !p.At.Before(from) {
				top = max(top, prev, total)
			}
			if p.At.After(to) {
				break
			}
			prev = total
		}
	}
	return top
}

func axisPlaces(g chartGeom, ticks []chartTick, sizes []image.Point, reset image.Point, below, pad, gap int) (image.Point, []image.Point, []bool) {
	right := g.left + g.width
	resetAt := image.Pt(right-reset.X, below)
	var taken []image.Rectangle
	if reset != (image.Point{}) {
		taken = append(taken, image.Rectangle{Min: resetAt, Max: resetAt.Add(reset)})
	}
	at := make([]image.Point, len(ticks))
	shown := make([]bool, len(ticks))
	for i, tk := range ticks {
		if sizes[i] == (image.Point{}) {
			continue
		}
		at[i] = image.Pt(int(g.x(tk.At))+pad, below)
		r := image.Rectangle{Min: at[i], Max: at[i].Add(sizes[i])}
		if r.Max.X <= right && runsIntoNone(r, taken, gap) {
			shown[i] = true
			taken = append(taken, r)
		}
	}
	return resetAt, at, shown
}

type chartText struct {
	call op.CallOp
	size image.Point
}

func (t *Tab) measure(gtx layout.Context, f font.Font, c color.NRGBA, text string) chartText {
	gtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	dims := t.Label(f, theme.TextSizeSmall, c, text).Layout(gtx)
	return chartText{call: rec.Stop(), size: dims.Size}
}

func (l chartText) draw(gtx layout.Context, pt image.Point) {
	if l.size == (image.Point{}) {
		return
	}
	defer op.Offset(pt).Push(gtx.Ops).Pop()
	l.call.Add(gtx.Ops)
}

func runsIntoNone(r image.Rectangle, taken []image.Rectangle, gap int) bool {
	r = r.Inset(-gap)
	for _, o := range taken {
		if r.Overlaps(o) {
			return false
		}
	}
	return true
}

func (t *Tab) bands(gtx layout.Context, c *chartModel, w chartWeek, g chartGeom) {
	if len(w.Points) == 0 || len(c.Series) == 0 {
		return
	}
	n := len(w.Points) + 1
	xs := make([]float32, n)
	base := make([]float64, n)
	xs[0] = g.x(w.Start)
	for i, p := range w.Points {
		xs[i+1] = g.x(p.At)
	}
	top := make([]float64, n)
	edges := make([][]f32.Point, 0, len(c.Series))
	for s := range c.Series {
		for i := 1; i < n; i++ {
			top[i] = base[i] + w.Points[i-1].Parts[s]
		}
		top[0] = base[0]
		edge := make([]f32.Point, n)
		for i := range n {
			edge[i] = f32.Pt(xs[i], g.y(top[i]))
		}
		band := func() clip.PathSpec {
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(edge[0])
			for _, pt := range edge[1:] {
				p.LineTo(pt)
			}
			for i := n - 1; i >= 0; i-- {
				p.LineTo(f32.Pt(xs[i], g.y(base[i])))
			}
			p.Close()
			return p.End()
		}
		paint.FillShape(gtx.Ops, seriesColour(c.Series[s].Colour), clip.Outline{Path: band()}.Op())
		if c.Series[s].Colour == colourBefore {
			st := clip.Outline{Path: band()}.Op().Push(gtx.Ops)
			hatch(gtx, image.Rect(int(xs[0]), g.top, int(xs[n-1])+1, g.top+g.height), theme.TextFaint)
			st.Pop()
		}
		edges = append(edges, edge)
		copy(base, top)
	}
	for i := 0; i+1 < len(edges); i++ {
		var p clip.Path
		p.Begin(gtx.Ops)
		for j, pt := range edges[i] {
			if j == 0 {
				p.MoveTo(pt)
			} else {
				p.LineTo(pt)
			}
		}
		paint.FillShape(gtx.Ops, theme.Bg, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(1)) * 2}.Op())
	}
}

func (t *Tab) forecast(gtx layout.Context, c *chartModel, g chartGeom, nx, ny float32) []image.Rectangle {
	f := c.Forecast
	reset := g.x(c.ResetsAt)
	var mid f32.Point
	var band []f32.Point
	amber := theme.StatusColor(core.Working)
	switch f.Kind {
	case core.ForecastLikely:
		mid = f32.Pt(g.x(f.FullAt), g.y(100))
		slow := f32.Pt(reset, g.y(100))
		if !f.Latest.IsZero() {
			slow = f32.Pt(g.x(f.Latest), g.y(100))
		}
		band = []f32.Point{{X: nx, Y: ny}, {X: g.x(f.Earliest), Y: g.y(100)}, slow}
	case core.ForecastEnough:
		mid = f32.Pt(reset, g.y(f.AtReset))
		band = []f32.Point{{X: nx, Y: ny}, {X: reset, Y: g.y(f.High)}, {X: reset, Y: g.y(f.Low)}}
	default:
		return nil
	}
	var p clip.Path
	p.Begin(gtx.Ops)
	for i, pt := range band {
		if i == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	p.Close()
	paint.FillShape(gtx.Ops, withAlpha(theme.TextDim, 0x40), clip.Outline{Path: p.End()}.Op())
	t.dashed(gtx, []f32.Point{{X: nx, Y: ny}, mid}, gtx.Dp(5), gtx.Dp(4), float32(gtx.Dp(2)), theme.Text)
	switch f.Kind {
	case core.ForecastLikely:
		x0, x1 := g.x(f.Earliest), reset
		if !f.Latest.IsZero() {
			x1 = g.x(f.Latest)
		}
		yy := g.y(100)
		h := float32(gtx.Dp(2))
		kit.FillRoundRectAt(gtx, image.Rect(int(x0), int(yy-h), int(max(x1, x0+h*2)), int(yy+h)), amber, int(h))
		words := "likely full " + dayPartWords(f.FullAt, c.Now)
		return []image.Rectangle{t.chartLabel(gtx, theme.FontUIBold, amber, words, func(d image.Point) image.Point {
			cx := int((x0 + x1) / 2)
			return image.Pt(min(max(cx-d.X/2, g.left), g.left+g.width-d.X), int(yy)-d.Y-gtx.Dp(6))
		})}
	}
	return []image.Rectangle{t.chartLabel(gtx, theme.FontUIBold, theme.Text, fmt.Sprintf("about %.0f%% at the reset", math.Min(math.Round(f.AtReset), 99)), func(d image.Point) image.Point {
		return image.Pt(int(reset)-d.X-gtx.Dp(6), int(mid.Y)-d.Y-gtx.Dp(6))
	})}
}

func dayPartWords(at, now time.Time) string {
	words := core.ForecastWords(core.Forecast{Kind: core.ForecastLikely, FullAt: at, Earliest: at, Latest: at}, at.Add(24*time.Hour), now.Location())
	words = words[len("likely full "):]
	return words
}

func (t *Tab) dashed(gtx layout.Context, pts []f32.Point, dash, gap int, width float32, c color.NRGBA) {
	var p clip.Path
	p.Begin(gtx.Ops)
	on, left := true, float32(dash)
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		d := b.Sub(a)
		length := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if length == 0 {
			continue
		}
		pos := float32(0)
		for pos < length {
			step := min(left, length-pos)
			from := a.Add(d.Mul(pos / length))
			to := a.Add(d.Mul((pos + step) / length))
			if on {
				p.MoveTo(from)
				p.LineTo(to)
			}
			pos += step
			left -= step
			if left <= 0 {
				on = !on
				left = float32(gap)
				if on {
					left = float32(dash)
				}
			}
		}
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
}

func (t *Tab) chartLabel(gtx layout.Context, f font.Font, c color.NRGBA, text string, at func(size image.Point) image.Point) image.Rectangle {
	r, _ := t.chartLabelWhere(gtx, f, c, text, func(d image.Point) (image.Point, bool) { return at(d), true })
	return r
}

func (t *Tab) chartLabelWhere(gtx layout.Context, f font.Font, c color.NRGBA, text string, at func(size image.Point) (image.Point, bool)) (image.Rectangle, bool) {
	mgtx := gtx
	mgtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	dims := t.Label(f, theme.TextSizeSmall, c, text).Layout(mgtx)
	call := rec.Stop()
	pt, ok := at(dims.Size)
	if !ok {
		return image.Rectangle{}, false
	}
	off := op.Offset(pt).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return image.Rectangle{Min: pt, Max: pt.Add(dims.Size)}, true
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

func (t *Tab) chartBox(gtx layout.Context, c *chartModel, g chartGeom, at time.Time, size image.Point) {
	var lines []kit.TipLine
	var swatches []int
	if !c.Now.IsZero() && at.After(c.Now) {
		lines, swatches = forecastLines(c, at)
	} else {
		lines, swatches = hourLines(c, at)
	}
	if len(lines) == 0 {
		return
	}
	macro := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	cgtx.Constraints.Max.X = gtx.Dp(300)
	dims := layout.UniformInset(8).Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(lines))
		for i, l := range lines {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(8)
						if swatches[i] == math.MinInt32 {
							return layout.Dimensions{}
						}
						t.swatch(gtx, image.Pt(sz, sz), gtx.Dp(2), swatches[i])
						return layout.Dimensions{Size: image.Pt(sz+gtx.Dp(6), sz)}
					}),
					layout.Rigid(t.Label(theme.FontUI, theme.TextSizeSmall, l.C, l.Text).Layout),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := macro.Stop()
	x := int(g.x(at)) + gtx.Dp(12)
	if x+dims.Size.X > size.X {
		x = int(g.x(at)) - dims.Size.X - gtx.Dp(12)
	}
	defer op.Offset(image.Pt(max(x, 0), g.top)).Push(gtx.Ops).Pop()
	r := gtx.Dp(theme.Radius)
	kit.FillRoundRect(gtx, dims.Size, theme.Popup, r)
	t.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}, r, 1, theme.BorderLight)
	call.Add(gtx.Ops)
	kit.LabelledBox("usage:chart-box", func(gtx layout.Context) layout.Dimensions { return dims })(gtx)
}

func hourLines(c *chartModel, at time.Time) ([]kit.TipLine, []int) {
	for _, w := range c.Weeks {
		if at.Before(w.Start) || !at.Before(w.End) {
			continue
		}
		var p *chartPoint
		for i := range w.Points {
			if w.Points[i].At.After(at) {
				break
			}
			p = &w.Points[i]
		}
		if p == nil {
			return []kit.TipLine{{Text: at.Local().Format("Mon 15:04") + " · nothing read yet", C: theme.TextDim}}, []int{math.MinInt32}
		}
		total := 0.0
		for _, v := range p.Parts {
			total += v
		}
		lines := []kit.TipLine{{Text: p.At.Local().Format("Mon 15:04") + " · " + core.UsedPercent(total) + " used", C: theme.Text}}
		sw := []int{math.MinInt32}
		for i, s := range c.Series {
			if p.Parts[i] < 0.05 {
				continue
			}
			lines = append(lines, kit.TipLine{Text: s.Name + "  " + core.UsedPercent(p.Parts[i]), C: theme.TextDim})
			sw = append(sw, s.Colour)
		}
		return lines, sw
	}
	return nil, nil
}

func forecastLines(c *chartModel, at time.Time) ([]kit.TipLine, []int) {
	if !c.HasForecast || !at.Before(c.ResetsAt) {
		return nil, nil
	}
	f := c.Forecast
	along := func(end time.Time, to float64) float64 {
		if !end.After(c.Now) {
			return to
		}
		frac := math.Min(1, float64(at.Sub(c.Now))/float64(end.Sub(c.Now)))
		return c.Used + (to-c.Used)*frac
	}
	var likely, low, high float64
	switch f.Kind {
	case core.ForecastLikely:
		likely = along(f.FullAt, 100)
		high = along(f.Earliest, 100)
		latest := f.Latest
		if latest.IsZero() {
			latest = c.ResetsAt
		}
		low = along(latest, 100)
	case core.ForecastEnough:
		likely, low, high = along(c.ResetsAt, f.AtReset), along(c.ResetsAt, f.Low), along(c.ResetsAt, f.High)
	default:
		return nil, nil
	}
	when := at.Local().Truncate(time.Hour).Format("Mon 15:04")
	return []kit.TipLine{
		{Text: when + " · likely about " + core.UsedPercent(math.Min(likely, 100)), C: theme.Text},
		{Text: fmt.Sprintf("between %s and %s, at this week's pace", core.UsedPercent(math.Min(low, 100)), core.UsedPercent(math.Min(high, 100))), C: theme.TextDim},
	}, []int{math.MinInt32, math.MinInt32}
}

func (t *Tab) legend(gtx layout.Context, m *tabModel) layout.Dimensions {
	c := &m.Chart
	items := make([]layout.Widget, 0, len(c.Series)+2)
	if len(c.Series) >= 2 || len(c.Series) == 1 && (c.Series[0].Key == "before" || c.Series[0].Key == "other" || c.Series[0].Key == "itself") {
		for _, s := range c.Series {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(9)
						t.swatch(gtx, image.Pt(sz, sz), gtx.Dp(2), s.Colour)
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					kit.Hspace(6),
					layout.Rigid(t.Area("usage-legend:"+s.Key, t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.Name).Layout)),
				)
			})
		}
	}
	items = append(items, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Dp(22), gtx.Dp(9)
				t.dashed(gtx, []f32.Point{{X: 0, Y: float32(h)}, {X: float32(w), Y: 0}}, gtx.Dp(2), gtx.Dp(4), 1, theme.TextFaint)
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			kit.Hspace(6),
			layout.Rigid(t.Area("usage-legend:even", t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "an even week").Layout)),
		)
	})
	if c.HasForecast {
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w, h := gtx.Dp(22), gtx.Dp(9)
					t.dashed(gtx, []f32.Point{{X: 0, Y: float32(h) / 2}, {X: float32(w), Y: float32(h) / 2}}, gtx.Dp(5), gtx.Dp(4), float32(gtx.Dp(2)), theme.Text)
					return layout.Dimensions{Size: image.Pt(w, h)}
				}),
				kit.Hspace(6),
				layout.Rigid(t.Area("usage-legend:forecast", t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "at this week's pace, with its range").Layout)),
			)
		})
	}
	return flow(gtx, gtx.Dp(16), gtx.Dp(4), items)
}

func flow(gtx layout.Context, gapX, gapY int, items []layout.Widget) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	x, y, rowH, width := 0, 0, 0, 0
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	for _, w := range items {
		rec := op.Record(gtx.Ops)
		d := w(cgtx)
		call := rec.Stop()
		if x > 0 && x+d.Size.X > maxW {
			x, y, rowH = 0, y+rowH+gapY, 0
		}
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		x += d.Size.X + gapX
		rowH = max(rowH, d.Size.Y)
		width = max(width, x-gapX)
	}
	return layout.Dimensions{Size: image.Pt(width, y+rowH)}
}
