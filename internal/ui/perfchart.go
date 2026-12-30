package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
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

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type perfSeries struct {
	name   string
	colour color.NRGBA
	at     func(perf.Sample) float64
	dashed bool
}

type perfChart struct {
	id       string
	title    string
	value    string
	height   unit.Dp
	stacked  bool
	series   []perfSeries
	format   func(float64) string
	minTop   float64
	ref      float64
	refLabel string
	legend   bool
}

type perfMarks struct {
	events  []perf.Event
	freezes []perf.Freeze
	pegged  []perf.Pegged
}

func (u *UI) layoutChart(gtx layout.Context, v *settingsview.PerfView, n int, c perfChart, samples []perf.Sample, marks perfMarks, span time.Duration, end time.Time) layout.Dimensions {
	height := c.height
	if height == 0 {
		height = perfChartHeight
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, c.title).Layout),
				kit.Hspace(8),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.value).Layout),
			)
		}),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.chartBody(gtx, v, n, c, samples, marks, height, span, end)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !c.legend {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: perfAxisWidth, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.chartLegend(gtx, v, c, marks)
			})
		}),
	)
}

func (u *UI) chartBody(gtx layout.Context, v *settingsview.PerfView, n int, c perfChart, samples []perf.Sample, marks perfMarks, height unit.Dp, span time.Duration, end time.Time) layout.Dimensions {
	c = c.shown(v)
	h := gtx.Dp(height)
	axisW := gtx.Dp(perfAxisWidth)
	width := gtx.Constraints.Max.X
	plotW := width - axisW
	if plotW <= 0 {
		return layout.Dimensions{Size: image.Pt(width, h)}
	}
	size := image.Pt(width, h)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	x := func(t time.Time) float32 {
		frac := 1 - float64(end.Sub(t))/float64(span)
		return float32(axisW) + float32(math.Max(0, math.Min(1, frac))*float64(plotW))
	}
	top := c.top(samples)
	y := func(val float64) float32 {
		return float32(h) - float32(math.Max(0, math.Min(val/top, 1))*float64(h))
	}

	at := func(p f32.Point) time.Time {
		frac := float64(p.X-float32(axisW)) / float64(plotW)
		return end.Add(-time.Duration((1 - math.Max(0, math.Min(frac, 1))) * float64(span)))
	}
	hand := v.Hand(n)
	over := func(p f32.Point) { v.Hover, v.Hovering, v.HoverIn = at(p), true, n }
	u.StartPointed(hand)
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: v.Tag(n),
			Kinds:  pointer.Move | pointer.Leave | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if u.PointedBy(gtx, v.Tag(n), hand, pe) {
			over(pe.Position)
		}
		switch pe.Kind {
		case pointer.Drag:
			hand.On, hand.At, hand.Moved = true, pe.Position, gtx.Now
			over(pe.Position)
			if v.Dragging {
				v.DragTo = v.Hover
			}
		case pointer.Press:
			v.Dragging, v.DragFrom, v.DragTo = true, at(pe.Position), at(pe.Position)
		case pointer.Release:
			if v.Dragging {
				v.Dragging = false
				from, to := v.DragFrom, at(pe.Position)
				if to.Before(from) {
					from, to = to, from
				}
				if to.Sub(from) >= time.Second {
					v.ZoomFrom, v.ZoomTo = from, to
				}
			}
		case pointer.Cancel:
			v.Dragging = false
		}
	}
	if v.HoverIn == n && !hand.On {
		v.Hovering = false
	}
	event.Op(gtx.Ops, v.Tag(n))
	if v.Dragging && !v.DragTo.Equal(v.DragFrom) {
		x0, x1 := x(v.DragFrom), x(v.DragTo)
		if x1 < x0 {
			x0, x1 = x1, x0
		}
		kit.FillRectAt(gtx, image.Rect(int(x0), 0, int(x1), h), theme.MultiSelected)
	}

	cache := v.Chart(n)
	if key := c.plotKey(gtx, samples, marks, span, end); cache.Key != key {
		cache.Key = key
		cache.Ops.Reset()
		pgtx := gtx
		pgtx.Ops = &cache.Ops
		rec := op.Record(pgtx.Ops)
		u.chartGrid(pgtx, c, top, axisW, width, h, y)
		u.chartMarks(pgtx, marks, span, end, x, h)
		if drawn := c.perColumn(samples, x); len(drawn) > 1 {
			if c.stacked {
				u.chartBands(pgtx, c, drawn, x, y)
			}
			u.chartLines(pgtx, c, drawn, x, y)
		}
		u.chartRefLabel(pgtx, c, top, width, y)
		cache.Plot = rec.Stop()
	}
	cache.Plot.Add(gtx.Ops)
	if v.Hovering {
		hx := x(v.Hover)
		kit.FillRectAt(gtx, image.Rect(int(hx), 0, int(hx)+1, h), theme.Text)
		if v.HoverIn == n {
			u.chartCard(gtx, v, c, samples, marks, size)
			u.DrewBox("perf:card", hand.Moved)
		}
	}
	return layout.Dimensions{Size: size}
}

func (c perfChart) plotKey(gtx layout.Context, samples []perf.Sample, marks perfMarks, span time.Duration, end time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%v %v %v %v %v %d %d %d %d", theme.Current(), theme.CurrentUI(), gtx.Constraints.Max, gtx.Metric, span, end.UnixNano(), len(samples), len(marks.events), len(marks.pegged))
	fmt.Fprintf(&b, " %d", len(marks.freezes))
	if len(samples) > 0 {
		fmt.Fprintf(&b, " %d %d", samples[0].At.UnixNano(), samples[len(samples)-1].At.UnixNano())
	}
	if len(marks.events) > 0 {
		fmt.Fprintf(&b, " %d", marks.events[0].At.UnixNano())
	}
	for _, ser := range c.series {
		b.WriteString("|" + ser.name)
	}
	return b.String()
}

func (c perfChart) peak(s perf.Sample) float64 {
	peak, total := 0.0, 0.0
	for _, ser := range c.series {
		v := ser.at(s)
		if c.stacked && !ser.dashed {
			total += v
		} else {
			peak = math.Max(peak, v)
		}
	}
	return math.Max(peak, total)
}

func (c perfChart) top(samples []perf.Sample) float64 {
	peak := c.minTop
	for _, s := range samples {
		peak = math.Max(peak, c.peak(s))
	}
	if c.ref > 0 {
		peak = math.Max(peak, c.ref*1.1)
	}
	if peak <= 0 {
		return 1
	}
	mag := math.Pow(10, math.Floor(math.Log10(peak)))
	for _, step := range []float64{1, 1.5, 2, 3, 5, 7.5, 10} {
		if peak <= step*mag {
			return step * mag
		}
	}
	return 10 * mag
}

func (u *UI) chartGrid(gtx layout.Context, c perfChart, top float64, axisW, width, h int, y func(float64) float32) {
	for _, frac := range []float64{0, 0.5, 1} {
		val := top * frac
		yy := int(y(val))
		if yy >= h {
			yy = h - 1
		}
		kit.FillRectAt(gtx, image.Rect(axisW, yy, width, yy+1), theme.Border)
		u.drawLabel(gtx, theme.Digits(theme.FontUI), theme.TextDim, c.format(val), func(dims image.Point) image.Point {
			return image.Pt(axisW-6-dims.X, min(max(yy-dims.Y/2, 0), h-dims.Y))
		})
	}
	if c.ref > 0 && c.ref <= top {
		yy := int(y(c.ref))
		for xx := axisW; xx < width; xx += 7 {
			kit.FillRectAt(gtx, image.Rect(xx, yy, min(xx+4, width), yy+1), theme.Batch)
		}
	}
}

func (u *UI) chartRefLabel(gtx layout.Context, c perfChart, top float64, width int, y func(float64) float32) {
	if c.refLabel == "" || c.ref <= 0 || c.ref > top {
		return
	}
	yy := int(y(c.ref))
	u.drawLabel(gtx, theme.FontUI, theme.Batch, c.refLabel, func(dims image.Point) image.Point {
		at := image.Pt(width-dims.X-4, max(yy-dims.Y-2, 0))
		kit.FillRectAt(gtx, image.Rectangle{Min: at.Sub(image.Pt(3, 0)), Max: at.Add(dims).Add(image.Pt(3, 0))}, chartGround(gtx))
		return at
	})
}

func chartGround(gtx layout.Context) color.NRGBA {
	if kit.IsOnPane(gtx) {
		return theme.Bg
	}
	return theme.Surface
}

func (u *UI) chartCard(gtx layout.Context, v *settingsview.PerfView, c perfChart, samples []perf.Sample, marks perfMarks, size image.Point) {
	s, ok := v.HoverSample(samples)
	if !ok {
		return
	}
	type line struct {
		swatch color.NRGBA
		name   string
		value  string
		colour color.NRGBA
	}
	lines := []line{{name: s.At.Format("15:04:05"), colour: theme.TextDim}}
	total := 0.0
	for _, ser := range c.series {
		val := ser.at(s)
		if !ser.dashed {
			total += val
		}
		lines = append(lines, line{swatch: ser.colour, name: ser.name, value: c.format(val), colour: theme.Text})
	}
	if c.stacked && len(c.series) > 1 {
		lines = append(lines, line{name: "total", value: c.format(total), colour: theme.Text})
	}
	for _, e := range marks.events {
		if settingsview.Abs(e.At.Sub(s.At)) <= 2*time.Second {
			name := e.Name
			if e.Detail != "" {
				name += " · " + e.Detail
			}
			lines = append(lines, line{name: name, colour: theme.Accent})
		}
	}
	for _, f := range marks.freezes {
		if !s.At.Before(f.Start.Add(-time.Second)) && !s.At.After(f.Start.Add(f.Length+time.Second)) {
			lines = append(lines, line{name: "froze " + perfSeconds(f.Length) + " · " + f.Verdict, colour: theme.Danger})
		}
	}
	for _, p := range marks.pegged {
		if !s.At.Before(p.Start) && !s.At.After(p.End) {
			lines = append(lines, line{name: "one core pegged · " + p.Band, colour: theme.Batch})
		}
	}

	row := func(gtx layout.Context, l line, width int) layout.Dimensions {
		value := layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, l.colour, l.value).Layout)
		if width > 0 {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
			value = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, l.colour, l.value).Layout)
			})
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				sz := gtx.Dp(8)
				if l.swatch != (color.NRGBA{}) {
					kit.FillRoundRect(gtx, image.Pt(sz, sz), l.swatch, gtx.Dp(2))
				}
				return layout.Dimensions{Size: image.Pt(sz, sz)}
			}),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, l.colour, l.name).Layout),
			kit.Hspace(12),
			value,
		)
	}
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	width := 0
	measure := op.Record(gtx.Ops)
	for _, l := range lines {
		width = max(width, row(cgtx, l, 0).Size.X)
	}
	measure.Stop()

	macro := op.Record(gtx.Ops)
	dims := kit.LabelledBox("perf:card", func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(lines))
			for _, l := range lines {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return row(gtx, l, width)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})(cgtx)
	call := macro.Stop()
	pos := image.Pt(int(v.Hand(v.HoverIn).At.X)+14, 4)
	if pos.X+dims.Size.X > size.X {
		pos.X = max(0, int(v.Hand(v.HoverIn).At.X)-dims.Size.X-8)
	}
	over := op.Record(gtx.Ops)
	off := op.Offset(pos).Push(gtx.Ops)
	kit.GroupFace(gtx, dims.Size)
	call.Add(gtx.Ops)
	off.Pop()
	op.Defer(gtx.Ops, over.Stop())
}

func (u *UI) drawLabel(gtx layout.Context, font font.Font, colour color.NRGBA, text string, at func(size image.Point) image.Point) {
	mgtx := gtx
	mgtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	dims := u.Label(font, theme.TextSizeSmall, colour, text).Layout(mgtx)
	call := rec.Stop()
	off := op.Offset(at(dims.Size)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}

func (u *UI) chartMarks(gtx layout.Context, marks perfMarks, span time.Duration, end time.Time, x func(time.Time) float32, h int) {
	if cols := markColumns(marks.events, x); len(cols) > 0 {
		left, right := cols[0], cols[len(cols)-1]+1
		stripes := make([]image.Rectangle, 0, h/6+1)
		for yy := 0; yy < h; yy += 6 {
			stripes = append(stripes, image.Rect(left, yy, right, min(yy+3, h)))
		}
		lines := make([]image.Rectangle, len(cols))
		for i, xx := range cols {
			lines[i] = image.Rect(xx, 0, xx+1, h)
		}
		cut := clip.Outline{Path: rectsPath(gtx.Ops, stripes)}.Op().Push(gtx.Ops)
		paint.FillShape(gtx.Ops, theme.TextFaint, clip.Outline{Path: rectsPath(gtx.Ops, lines)}.Op())
		cut.Pop()
	}
	pegged := make([]image.Rectangle, len(marks.pegged))
	for i, p := range marks.pegged {
		x0, x1 := int(x(p.Start)), int(x(p.End))
		if x1 <= x0 {
			x1 = x0 + 2
		}
		pegged[i] = image.Rect(x0, h-3, x1, h)
	}
	fillRects(gtx, pegged, theme.Batch)
	freezes := make([]image.Rectangle, len(marks.freezes))
	for i, f := range marks.freezes {
		x0, x1 := int(x(f.Start)), int(x(f.Start.Add(f.Length)))
		if x1 <= x0+1 {
			x1 = x0 + 2
		}
		freezes[i] = image.Rect(x0, 0, x1, h)
	}
	fillRects(gtx, freezes, theme.Danger)
}

func markColumns(events []perf.Event, x func(time.Time) float32) []int {
	cols := make([]int, 0, len(events))
	for _, e := range events {
		cols = append(cols, int(x(e.At)))
	}
	slices.Sort(cols)
	return slices.Compact(cols)
}

func fillRects(gtx layout.Context, rects []image.Rectangle, c color.NRGBA) {
	if len(rects) == 0 {
		return
	}
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: rectsPath(gtx.Ops, rects)}.Op())
}

func rectsPath(ops *op.Ops, rects []image.Rectangle) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)
	for _, r := range rects {
		p.MoveTo(f32.Pt(float32(r.Min.X), float32(r.Min.Y)))
		p.LineTo(f32.Pt(float32(r.Max.X), float32(r.Min.Y)))
		p.LineTo(f32.Pt(float32(r.Max.X), float32(r.Max.Y)))
		p.LineTo(f32.Pt(float32(r.Min.X), float32(r.Max.Y)))
		p.Close()
	}
	return p.End()
}

func (c perfChart) perColumn(samples []perf.Sample, x func(time.Time) float32) []perf.Sample {
	out := make([]perf.Sample, 0, len(samples))
	col, best := math.MinInt, 0.0
	for _, s := range samples {
		xx, v := int(x(s.At)), c.peak(s)
		switch {
		case xx != col:
			out = append(out, s)
			col, best = xx, v
		case v > best:
			out[len(out)-1] = s
			best = v
		}
	}
	return out
}

func (u *UI) chartBands(gtx layout.Context, c perfChart, samples []perf.Sample, x func(time.Time) float32, y func(float64) float32) {
	acc := make([]float64, len(samples))
	for _, ser := range c.series {
		if ser.dashed {
			continue
		}
		var p clip.Path
		p.Begin(gtx.Ops)
		for i, s := range samples {
			pt := f32.Pt(x(s.At), y(acc[i]+ser.at(s)))
			if i == 0 {
				p.MoveTo(pt)
			} else {
				p.LineTo(pt)
			}
		}
		for i := len(samples) - 1; i >= 0; i-- {
			p.LineTo(f32.Pt(x(samples[i].At), y(acc[i])))
		}
		p.Close()
		paint.FillShape(gtx.Ops, ser.colour, clip.Outline{Path: p.End()}.Op())
		for i, s := range samples {
			acc[i] += ser.at(s)
		}
		u.strokeSeries(gtx, samples, func(s perf.Sample) float64 { return 0 }, x, y, theme.Surface, 1, acc)
	}
}

func (u *UI) strokeSeries(gtx layout.Context, samples []perf.Sample, at func(perf.Sample) float64, x func(time.Time) float32, y func(float64) float32, colour color.NRGBA, width float32, running []float64) {
	var p clip.Path
	p.Begin(gtx.Ops)
	for i, s := range samples {
		val := at(s)
		if running != nil {
			val = running[i]
		}
		pt := f32.Pt(x(s.At), y(val))
		if i == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	paint.FillShape(gtx.Ops, colour, clip.Stroke{Path: p.End(), Width: width}.Op())
}

func (u *UI) chartLines(gtx layout.Context, c perfChart, samples []perf.Sample, x func(time.Time) float32, y func(float64) float32) {
	for _, ser := range c.series {
		if c.stacked && !ser.dashed {
			continue
		}
		if ser.dashed {
			u.dashedSeries(gtx, samples, ser, x, y)
			continue
		}
		u.strokeSeries(gtx, samples, ser.at, x, y, ser.colour, 1.5, nil)
	}
}

func (u *UI) dashedSeries(gtx layout.Context, samples []perf.Sample, ser perfSeries, x func(time.Time) float32, y func(float64) float32) {
	for i := 0; i+1 < len(samples); i += 2 {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(x(samples[i].At), y(ser.at(samples[i]))))
		p.LineTo(f32.Pt(x(samples[i+1].At), y(ser.at(samples[i+1]))))
		paint.FillShape(gtx.Ops, ser.colour, clip.Stroke{Path: p.End(), Width: 1.5}.Op())
	}
}

func (u *UI) chartLegend(gtx layout.Context, v *settingsview.PerfView, c perfChart, marks perfMarks) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(c.series)*2)
	for i, ser := range c.series {
		if i > 0 {
			children = append(children, kit.Hspace(14))
		}
		key := c.id + ":" + ser.name
		click := v.Row("legend:" + key)
		if click.Clicked(gtx) {
			v.Hidden[key] = !v.Hidden[key]
		}
		off := v.Hidden[key]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return click.Layout(gtx, kit.Labelled("perf:legend:"+key, func(gtx layout.Context) layout.Dimensions {
				swatch, text := ser.colour, theme.TextDim
				if off {
					swatch, text = theme.Border, theme.TextFaint
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(8)
						kit.FillRoundRect(gtx, image.Pt(sz, sz), swatch, gtx.Dp(2))
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					kit.Hspace(5),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, text, ser.name).Layout),
				)
			}))
		}))
	}
	mark := func(id, name string, colour color.NRGBA, size image.Point) {
		children = append(children, kit.Hspace(14), layout.Rigid(kit.LabelledBox("perf:legend:"+c.id+":"+id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := image.Pt(gtx.Dp(unit.Dp(size.X)), gtx.Dp(unit.Dp(size.Y)))
					kit.FillRect(gtx, sz, colour)
					return layout.Dimensions{Size: sz}
				}),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout),
			)
		})))
	}
	if len(marks.freezes) > 0 {
		mark("froze", "bento froze", theme.Danger, image.Pt(3, 10))
	}
	if len(marks.pegged) > 0 {
		mark("pegged", "One core pegged", theme.Batch, image.Pt(10, 3))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (c perfChart) shown(v *settingsview.PerfView) perfChart {
	out := c
	out.series = make([]perfSeries, 0, len(c.series))
	for _, ser := range c.series {
		if !v.Hidden[c.id+":"+ser.name] {
			out.series = append(out.series, ser)
		}
	}
	return out
}

func perfPercent(v float64) string {
	if v >= 10 || v == 0 {
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.1f%%", v)
}

func perfBytes(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
	case b == 0:
		return "0"
	default:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	}
}

func perfBytesShort(b uint64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1fG", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%.0fM", float64(b)/(1<<20))
}

func perfMillis(d time.Duration) string {
	if d == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
}

func perfSeconds(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

func perfRate(v float64) string {
	switch {
	case v >= 1<<20:
		return fmt.Sprintf("%.1f MB/s", v/(1<<20))
	case v >= 1<<10:
		return fmt.Sprintf("%.0f KB/s", v/(1<<10))
	case v <= 0:
		return "0 B/s"
	default:
		return fmt.Sprintf("%.0f B/s", v)
	}
}
