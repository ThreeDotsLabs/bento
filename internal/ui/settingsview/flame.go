package settingsview

import (
	"fmt"
	"image"
	"io"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	flameRowHeight   unit.Dp = 22
	flameRulerHeight unit.Dp = 18
	FlameZoomAnim            = 200 * time.Millisecond
)

type flameChart struct {
	tl    telemetry.Timeline
	rows  []int
	nrows int
	lane  []int

	zoom      int
	from, to  time.Duration
	animFrom  [2]time.Duration
	animAt    time.Time
	animating bool

	hover  int
	hand   kit.Pointed
	tag    int
	tags   []int
	crumbs []widget.Clickable
	copy   widget.Clickable
	width  int
}

func NewFlameChart(tl telemetry.Timeline) *flameChart {
	c := &flameChart{tl: tl, zoom: -1, hover: -1, tags: make([]int, len(tl.Spans))}
	c.rows, c.nrows = FlameRows(tl)
	c.lane = FlameLanes(tl)
	c.from, c.to = c.Window(-1)
	return c
}

func FlameRows(tl telemetry.Timeline) ([]int, int) {
	lanes := make([]int, len(tl.Spans))
	perDepth := map[int]int{}
	for i, s := range tl.Spans {
		lane := 0
		for {
			clash := false
			for j := 0; j < i; j++ {
				o := tl.Spans[j]
				if o.Depth == s.Depth && lanes[j] == lane && o.Start < s.End && s.Start < o.End {
					clash = true
					break
				}
			}
			if !clash {
				break
			}
			lane++
		}
		lanes[i] = lane
		perDepth[s.Depth] = max(perDepth[s.Depth], lane+1)
	}
	base := map[int]int{}
	n := 0
	for d := 0; d < len(perDepth); d++ {
		base[d] = n
		n += perDepth[d]
	}
	rows := make([]int, len(tl.Spans))
	for i, s := range tl.Spans {
		rows[i] = base[s.Depth] + lanes[i]
	}
	return rows, n
}

func FlameLanes(tl telemetry.Timeline) []int {
	lanes := make([]int, len(tl.Spans))
	phase := 0
	for i, s := range tl.Spans {
		switch {
		case s.Depth == 0:
			lanes[i] = -1
		case s.Depth == 1:
			lanes[i] = phase % len(theme.FlamePalette)
			phase++
		default:
			lanes[i] = lanes[s.Parent]
		}
	}
	return lanes
}

func (c *flameChart) Window(zoom int) (from, to time.Duration) {
	if zoom < 0 {
		return 0, max(c.tl.Duration(), time.Millisecond)
	}
	s := c.tl.Spans[zoom]
	return s.Start, max(s.End, s.Start+time.Millisecond)
}

func (c *flameChart) ZoomTo(zoom int, now time.Time) {
	if zoom == c.zoom {
		return
	}
	c.animFrom = [2]time.Duration{c.from, c.to}
	c.animAt, c.animating = now, true
	c.zoom = zoom
}

func (c *flameChart) Visible(now time.Time) (from, to time.Duration, moving bool) {
	from, to = c.Window(c.zoom)
	if !c.animating {
		return from, to, false
	}
	t := float64(now.Sub(c.animAt)) / float64(FlameZoomAnim)
	if t >= 1 {
		c.animating = false
		return from, to, false
	}
	e := 1 - math.Pow(1-t, 3)
	lerp := func(a, b time.Duration) time.Duration { return a + time.Duration(float64(b-a)*e) }
	return lerp(c.animFrom[0], from), lerp(c.animFrom[1], to), true
}

func xOf(d, from, to time.Duration, width int) float32 {
	if to <= from {
		return 0
	}
	return float32(width) * float32(d-from) / float32(to-from)
}

func NiceTicks(from, to time.Duration, width, minPx int) []time.Duration {
	if to <= from || width <= 0 {
		return nil
	}
	perPx := float64(to-from) / float64(width)
	minStep := perPx * float64(minPx)
	step := time.Duration(1)
	mag := math.Pow(10, math.Floor(math.Log10(minStep)))
	for _, m := range []float64{1, 2, 5, 10} {
		if mag*m >= minStep {
			step = time.Duration(mag * m)
			break
		}
	}
	if step <= 0 {
		step = 1
	}
	var ticks []time.Duration
	for t := (from / step) * step; t <= to; t += step {
		if t >= from {
			ticks = append(ticks, t)
		}
	}
	return ticks
}

func columns(s telemetry.Span, from, to time.Duration, width int) (x0, x1 int) {
	x0 = int(xOf(s.Start, from, to, width))
	x1 = int(xOf(s.End, from, to, width))
	return x0, max(x1, x0+1)
}

func (c *flameChart) Hit(p f32.Point, from, to time.Duration, width, rowH int) int {
	if p.X < 0 || p.X >= float32(width) || p.Y < 0 {
		return -1
	}
	row := int(p.Y) / rowH
	for i := len(c.tl.Spans) - 1; i >= 0; i-- {
		if c.rows[i] != row {
			continue
		}
		x0, x1 := columns(c.tl.Spans[i], from, to, width)
		if int(p.X) >= x0 && int(p.X) < x1 {
			return i
		}
	}
	return -1
}

func (c *flameChart) CrumbPath() []int {
	var path []int
	if c.zoom < 0 {
		for i, s := range c.tl.Spans {
			if s.Depth == 0 {
				path = append(path, i)
			}
		}
		return path
	}
	for i := c.zoom; i >= 0; i = c.tl.Spans[i].Parent {
		path = append([]int{i}, path...)
	}
	return path
}

func (c *flameChart) Layout(u *SettingsView, gtx layout.Context) layout.Dimensions {
	now := gtx.Now
	path := c.CrumbPath()
	for len(c.crumbs) < len(path) {
		c.crumbs = append(c.crumbs, widget.Clickable{})
	}
	for i, idx := range path {
		if c.crumbs[i].Clicked(gtx) {
			if c.tl.Spans[idx].Parent < 0 {
				idx = -1
			}
			c.ZoomTo(idx, now)
		}
	}
	if c.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(c.tl.Text()))})
	}
	from, to, moving := c.Visible(now)
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.header(u, gtx, path) }),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.body(u, gtx, from, to) }),
		kit.Vspace(6),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click a bar to zoom in, the breadcrumb to zoom out. Hover for details.").Layout),
	)
}

func (c *flameChart) header(u *SettingsView, gtx layout.Context, path []int) layout.Dimensions {
	crumb := func(i int, name string, last bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if last {
				return c.crumbs[i].Layout(gtx, kit.Labelled("flame:crumb:"+name, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout))
			}
			return u.LinkSized(gtx, &c.crumbs[i], "flame:crumb:"+name, name, theme.TextSize)
		})
	}
	sep := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 6, Right: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "›").Layout)
	})
	var children []layout.FlexChild
	for i, idx := range path {
		if i > 0 {
			children = append(children, sep)
		}
		children = append(children, crumb(i, c.tl.Spans[idx].Name, i == len(path)-1))
	}
	children = append(children,
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &c.copy, "btn:copy-trace", "Copy as Text", false)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (c *flameChart) body(u *SettingsView, gtx layout.Context, from, to time.Duration) layout.Dimensions {
	width := gtx.Constraints.Max.X
	rowH := gtx.Dp(flameRowHeight)
	rulerH := gtx.Dp(flameRulerHeight)
	height := rulerH + c.nrows*rowH
	c.width = width
	size := image.Pt(width, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	kit.FillRect(gtx, size, theme.Bg)

	if u.StartPointed(&c.hand); !c.hand.On {
		c.hover = -1
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.tag, Kinds: pointer.Move | pointer.Press | pointer.Leave})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if u.PointedBy(gtx, &c.tag, &c.hand, e) {
			c.hover = c.Hit(e.Position.Sub(f32.Pt(0, float32(rulerH))), from, to, width, rowH)
		}
		switch e.Kind {
		case pointer.Press:
			if i := c.Hit(e.Position.Sub(f32.Pt(0, float32(rulerH))), from, to, width, rowH); i >= 0 {
				c.ZoomTo(i, gtx.Now)
			}
		case pointer.Leave:
			c.hover = -1
		}
	}
	event.Op(gtx.Ops, &c.tag)

	for _, t := range NiceTicks(from, to, width, gtx.Dp(80)) {
		x := int(xOf(t, from, to, width))
		kit.FillRectAt(gtx, image.Rect(x, rulerH-4, x+1, height), theme.Border)
		text := telemetry.FormatDuration(t)
		if t == 0 {
			text = "0"
		}
		off := op.Offset(image.Pt(x+4, 0)).Push(gtx.Ops)
		u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, text).Layout(gtx)
		off.Pop()
	}
	kit.FillRectAt(gtx, image.Rect(0, rulerH-1, width, rulerH), theme.Border)

	minLabel := gtx.Dp(40)
	for i, s := range c.tl.Spans {
		x0, x1 := columns(s, from, to, width)
		if x1 < 0 || x0 > width {
			continue
		}
		x0, x1 = max(x0, -2), min(x1, width+2)
		y0 := rulerH + c.rows[i]*rowH
		r := image.Rect(x0, y0+1, max(x1-1, x0+1), y0+rowH-1)
		colour := theme.FlameNeutral
		if c.lane[i] >= 0 {
			colour = theme.FlamePalette[c.lane[i]]
		}
		if s.Err != "" {
			colour = theme.Danger
		}
		if i == c.hover {
			colour = theme.Mix(colour, theme.Text, 0.3)
		}
		text := s.Name
		if s.Detail != "" {
			text += " · " + s.Detail
		}
		label := "span:" + s.Name
		off := op.Offset(r.Min).Push(gtx.Ops)
		kit.AreaWith(gtx, &c.tags[i], label, func(gtx layout.Context) layout.Dimensions {
			sz := r.Size()
			kit.FillRoundRect(gtx, sz, colour, gtx.Dp(2))
			if sz.X >= minLabel {
				cl := clip.Rect{Max: image.Pt(sz.X-4, sz.Y)}.Push(gtx.Ops)
				layout.Inset{Left: 5, Top: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout)
				cl.Pop()
			}
			return layout.Dimensions{Size: sz}
		})
		off.Pop()
	}
	if c.hover >= 0 && c.hover < len(c.tl.Spans) {
		c.hoverBox(u, gtx, size)
		u.DrewBox("perf:span-box", c.hand.Moved)
	}
	return layout.Dimensions{Size: size}
}

func (c *flameChart) hoverBox(u *SettingsView, gtx layout.Context, size image.Point) {
	s := c.tl.Spans[c.hover]
	title := s.Name
	if s.Detail != "" {
		title += " · " + s.Detail
	}
	lines := []struct {
		text   string
		colour kit.Colour
	}{{title, theme.Text}}
	took := telemetry.FormatDuration(s.Duration())
	if s.Parent >= 0 {
		if pd := c.tl.Spans[s.Parent].Duration(); pd > 0 {
			took += fmt.Sprintf(" · %.0f%% of %s", 100*float64(s.Duration())/float64(pd), c.tl.Spans[s.Parent].Name)
		}
	}
	lines = append(lines, struct {
		text   string
		colour kit.Colour
	}{took + " · at " + telemetry.FormatDuration(s.Start), theme.TextDim})
	for _, a := range s.Attrs {
		lines = append(lines, struct {
			text   string
			colour kit.Colour
		}{a, theme.TextDim})
	}
	if s.Err != "" {
		lines = append(lines, struct {
			text   string
			colour kit.Colour
		}{"error: " + s.Err, theme.Danger})
	}
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(lines)*2)
		for i, l := range lines {
			if i > 0 {
				children = append(children, kit.Vspace(2))
			}
			f := theme.FontUI
			if i == 0 {
				f = theme.FontUIMedium
			}
			children = append(children, layout.Rigid(u.Label(f, theme.TextSizeSmall, l.colour, l.text).Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := macro.Stop()
	pos := image.Pt(int(c.hand.At.X)+14, int(c.hand.At.Y)+16)
	if pos.X+dims.Size.X > size.X {
		pos.X = max(0, int(c.hand.At.X)-dims.Size.X-8)
	}
	if pos.Y+dims.Size.Y > size.Y {
		pos.Y = max(0, int(c.hand.At.Y)-dims.Size.Y-8)
	}
	off := op.Offset(pos).Push(gtx.Ops)
	rr := clip.RRect{Rect: image.Rectangle{Max: dims.Size}, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
	kit.FillRoundRect(gtx, dims.Size, theme.Popup, gtx.Dp(theme.Radius))
	u.Strokes.Rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, theme.BorderLight)
	call.Add(gtx.Ops)
	off.Pop()
}
