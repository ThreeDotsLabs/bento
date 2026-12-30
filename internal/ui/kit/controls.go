package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ControlSize int

const (
	ControlSmall ControlSize = iota
	ControlRegular
	ControlBar
)

func (s ControlSize) Height() unit.Dp {
	switch s {
	case ControlRegular:
		return theme.ControlSheetH
	case ControlBar:
		return theme.ControlBarH
	}
	return theme.ControlRowH
}

func (s ControlSize) Words() unit.Sp {
	if s.Height() >= 28 {
		return theme.TextSize
	}
	return theme.TextSizeNote
}

const ControlInset unit.Dp = 2

func ControlCorner(gtx layout.Context, h int) int {
	return min(gtx.Dp(ControlCornerDp(unit.Dp(float32(h)/gtx.Metric.PxPerDp))), h/2)
}

func FieldCorner(gtx layout.Context, h int) int {
	return ControlCorner(gtx, h)
}

func ButtonCorner(gtx layout.Context, h int) int {
	if r, ok := gtx.Values[nestedCornerKey].(int); ok {
		return min(r, h/2)
	}
	return ControlCorner(gtx, h)
}

func ControlPartCorner(gtx layout.Context, h int) int {
	return max(ControlCorner(gtx, h)-gtx.Dp(ControlInset), gtx.Dp(2))
}

func ControlCornerDp(h unit.Dp) unit.Dp {
	r := theme.ControlCorner
	if h < theme.ControlRowH {
		share := unit.Dp(math.Round(float64(r * h / theme.ControlRowH)))
		r = max(min(6, r), share)
	}
	return min(r, h/2)
}

func ControlPartCornerDp(h unit.Dp) unit.Dp {
	return max(ControlCornerDp(h)-ControlInset, 2)
}

const groundKey = "bento.ground"

func OnPane(gtx layout.Context) layout.Context { return withGround(gtx, true) }

func OnSurface(gtx layout.Context) layout.Context { return withGround(gtx, false) }

func withGround(gtx layout.Context, pane bool) layout.Context {
	if on, _ := gtx.Values[groundKey].(bool); on == pane && !IsOnBar(gtx) {
		return gtx
	}
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[groundKey] = pane
	delete(v, barKey)
	gtx.Values = v
	return gtx
}

func IsOnPane(gtx layout.Context) bool {
	on, _ := gtx.Values[groundKey].(bool)
	return on
}

const barKey = "bento.bar"

func OnBar(gtx layout.Context) layout.Context {
	if IsOnBar(gtx) {
		return gtx
	}
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[groundKey] = false
	v[barKey] = true
	gtx.Values = v
	return gtx
}

func IsOnBar(gtx layout.Context) bool {
	on, _ := gtx.Values[barKey].(bool)
	return on
}

func WellFill(gtx layout.Context) color.NRGBA {
	if theme.Current() == theme.Light {
		return theme.Mix(theme.SurfaceRaised, theme.Text, lightWellStep)
	}
	if IsOnPane(gtx) {
		return PaneWell()
	}
	return theme.Bg
}

func PaneWell() color.NRGBA { return theme.Mix(theme.Bg, theme.Text, paneWellStep) }

const (
	paneWellStep  = 0.05
	lightWellStep = 0.045
)

func LiftedFill() color.NRGBA {
	if theme.Current() == theme.Light {
		return theme.Popup
	}
	return theme.Mix(theme.SurfaceRaised, theme.Text, 0.14)
}

func PartOver(gtx layout.Context, held bool) color.NRGBA {
	t := float32(0.06)
	if held {
		t = 0.10
	}
	return theme.Mix(WellFill(gtx), theme.Text, t)
}

func WellFace(gtx layout.Context, size image.Point) {
	FillRoundRect(gtx, size, WellFill(gtx), ControlCorner(gtx, size.Y))
}

func (u *Kit) FieldFace(gtx layout.Context, size image.Point, edge color.NRGBA) {
	r := FieldCorner(gtx, size.Y)
	FillRoundRect(gtx, size, WellFill(gtx), r)
	u.ControlEdge(gtx, size, r, edge)
}

func (u *Kit) ControlEdge(gtx layout.Context, size image.Point, r int, edge color.NRGBA) {
	if edge == theme.BorderLight || edge == theme.Border || edge.A == 0 {
		return
	}
	if edge == theme.Accent {
		edge = RingInk()
	}
	u.Strokes.Band(gtx, image.Rectangle{Max: size}, r, max(1, gtx.Dp(RingWidth)), edge)
}

func PopFace(gtx layout.Context, size image.Point, over, held bool) {
	FillRoundRect(gtx, size, popFill(gtx, over, held), ControlCorner(gtx, size.Y))
}

func popFill(gtx layout.Context, over, held bool) color.NRGBA {
	well := WellFill(gtx)
	if !over && !held {
		return well
	}
	if theme.Current() == theme.Light {
		if held {
			return theme.Mix(well, theme.Text, 0.10)
		}
		return theme.Mix(well, theme.Text, 0.06)
	}
	switch {
	case IsOnBar(gtx):
		if held {
			return theme.Mix(theme.Surface, theme.Text, 0.10)
		}
		return theme.Mix(theme.Surface, theme.Text, 0.05)
	case !IsOnPane(gtx):
		if held {
			return theme.Mix(well, theme.SurfaceRaised, 0.67)
		}
		return theme.Mix(well, theme.SurfaceRaised, 0.38)
	}
	if held {
		return theme.Mix(well, theme.Text, 0.11)
	}
	return theme.Mix(well, theme.Text, 0.06)
}

func (u *Kit) RadioFace(gtx layout.Context, on, disabled bool) layout.Dimensions {
	return u.RadioFaceOver(gtx, on, false, disabled)
}

func (u *Kit) RadioFaceOver(gtx layout.Context, on, over, disabled bool) layout.Dimensions {
	d := gtx.Dp(MarkSize)
	ink := theme.TextFaint
	if over && !disabled {
		ink = EdgeOver()
	}
	if on {
		ink = theme.Accent
	}
	if disabled {
		ink.A /= 2
	}
	u.Strokes.FilledRing(gtx, d, MarkLine(gtx), ink)
	if on {
		in := radioDot(d)
		o := (d - in) / 2
		FillEllipse(gtx, image.Rect(o, o, o+in, o+in), ink)
	}
	return layout.Dimensions{Size: image.Pt(d, d)}
}

func MarkLine(gtx layout.Context) int { return max(1, gtx.Dp(1.5)) }

func radioDot(d int) int {
	want := float64(d) * 3 / 7
	in := d % 2
	for in+2 <= d && math.Abs(float64(in+2)-want) < math.Abs(float64(in)-want) {
		in += 2
	}
	return in
}

func EdgeOver() color.NRGBA { return theme.Mix(theme.TextFaint, theme.Text, 0.5) }

const MarkSize unit.Dp = 16

func (u *Kit) CheckFace(gtx layout.Context, tick *widget.Icon, on, over, disabled bool) layout.Dimensions {
	return u.checkFace(gtx, tick, on, false, over, disabled)
}

func (u *Kit) checkFace(gtx layout.Context, tick *widget.Icon, on, some, over, disabled bool) layout.Dimensions {
	d := gtx.Dp(MarkSize)
	r := (d*4 + 7) / 14
	size := image.Pt(d, d)
	switch {
	case on || some:
		fill := theme.Accent
		if disabled {
			fill = theme.Mix(theme.Accent, theme.Popup, 0.5)
		}
		FillRoundRect(gtx, size, fill, r)
		if some && !on {
			k := float32(d) / 14
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(f32.Pt(3.8*k, 7*k))
			p.LineTo(f32.Pt(10.2*k, 7*k))
			paint.FillShape(gtx.Ops, theme.TextOnAccent, clip.Stroke{Path: p.End(), Width: 1.6 * k}.Op())
			break
		}
		if tick == nil {
			k := float32(d) / 14
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(f32.Pt(3.6*k, 7.4*k))
			p.LineTo(f32.Pt(6.1*k, 9.9*k))
			p.LineTo(f32.Pt(10.5*k, 4.7*k))
			paint.FillShape(gtx.Ops, theme.TextOnAccent, clip.Stroke{Path: p.End(), Width: 1.6 * k}.Op())
			break
		}
		in := gtx.Dp(1)
		st := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(d-2*in, d-2*in))
		DrawIcon(g, tick, theme.TextOnAccent)
		st.Pop()
	default:
		ink := theme.TextFaint
		if over && !disabled {
			ink = EdgeOver()
		}
		if disabled {
			ink.A /= 2
		}
		u.Strokes.Band(gtx, image.Rectangle{Max: size}, r, MarkLine(gtx), ink)
	}
	return layout.Dimensions{Size: size}
}

func ChipFace(gtx layout.Context, size image.Point, on, over, held bool) {
	r := ControlCorner(gtx, size.Y)
	switch {
	case on:
		FillRoundRect(gtx, size, ChipOnFill(), r)
	case held || over:
		veil := theme.Text
		veil.A = 0x18
		if held {
			veil.A = 0x22
		}
		FillRoundRect(gtx, size, veil, r)
	}
}

func ThingChipFace(gtx layout.Context, size image.Point, bad bool) {
	fill := ChipOnFill()
	if bad {
		fill = theme.Danger
		fill.A = 0x48
	}
	FillRoundRect(gtx, size, fill, ControlCorner(gtx, size.Y))
}

func ChoiceFace(gtx layout.Context, size image.Point, on, over bool) {
	r := ControlCorner(gtx, size.Y)
	switch {
	case on:
		FillRoundRect(gtx, size, theme.Selected, r)
	case over:
		FillRoundRect(gtx, size, theme.Hover, r)
	}
}

func ChipOnFill() color.NRGBA {
	if theme.Current() == theme.Light {
		return theme.SelectedInactive
	}
	return LiftedFill()
}

func TagFace(gtx layout.Context, size image.Point, tone color.NRGBA) {
	fill := tone
	fill.A = 0x2a
	FillRoundRect(gtx, size, fill, min(gtx.Dp(4), size.Y/2))
}

func DashedRect(gtx layout.Context, r image.Rectangle, c color.NRGBA, w int) {
	if w <= 0 || r.Dx() < 2*w || r.Dy() < 2*w {
		return
	}
	dash, gap := 3*w, 2*w
	for x := r.Min.X; x < r.Max.X; x += dash + gap {
		e := min(x+dash, r.Max.X)
		FillRectAt(gtx, image.Rect(x, r.Min.Y, e, r.Min.Y+w), c)
		FillRectAt(gtx, image.Rect(x, r.Max.Y-w, e, r.Max.Y), c)
	}
	for y := r.Min.Y + w; y < r.Max.Y-w; y += dash + gap {
		e := min(y+dash, r.Max.Y-w)
		FillRectAt(gtx, image.Rect(r.Min.X, y, r.Min.X+w, e), c)
		FillRectAt(gtx, image.Rect(r.Max.X-w, y, r.Max.X, e), c)
	}
}

func (u *Kit) BoxFace(gtx layout.Context, size image.Point, border, fill color.NRGBA) {
	r := gtx.Dp(theme.RadiusGroup)
	if size.Y < gtx.Dp(40) {
		r = gtx.Dp(theme.RadiusTip)
	}
	r = min(r, size.Y/2)
	resting := border == theme.BorderLight || border == theme.Border || border.A == 0
	ring := border == theme.Accent || border == theme.Danger
	switch {
	case fill.A != 0:
		FillRoundRect(gtx, size, fill, r)
	case resting || ring:
		veil := theme.Text
		veil.A = 0x0e
		FillRoundRect(gtx, size, veil, r)
	default:
		tint := border
		tint.A = 0x26
		FillRoundRect(gtx, size, tint, r)
	}
	if ring {
		ink := border
		if ink == theme.Accent {
			ink = RingInk()
		}
		u.Strokes.Band(gtx, image.Rectangle{Max: size}, r, max(1, gtx.Dp(RingWidth)), ink)
	}
}

func SegThumbFace(gtx layout.Context, size image.Point, h int, on, over, held bool) {
	r := ControlPartCorner(gtx, h)
	switch {
	case on:
		FillRoundRect(gtx, size, LiftedFill(), r)
	case held || over:
		FillRoundRect(gtx, size, PartOver(gtx, held), r)
	}
}

func (u *Kit) AreaFace(gtx layout.Context, size image.Point, edge color.NRGBA) {
	r := min(gtx.Dp(theme.AreaCorner), size.Y/2)
	FillRoundRect(gtx, size, WellFill(gtx), r)
	u.ControlEdge(gtx, size, r, edge)
}

func (u *Kit) AreaWell(gtx layout.Context, edge color.NRGBA, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.AreaFace(gtx, gtx.Constraints.Min, edge)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return content(gtx)
			})
		},
	)
}

func KeyFace(gtx layout.Context, size image.Point) {
	veil := theme.Text
	veil.A = 0x16
	FillRoundRect(gtx, size, veil, min(gtx.Dp(4), size.Y/2))
}

func NoticeFace(gtx layout.Context, size image.Point, tone color.NRGBA) {
	r := gtx.Dp(theme.RadiusGroup)
	if size.Y < gtx.Dp(40) {
		r = gtx.Dp(theme.RadiusTip)
	}
	tint := tone
	tint.A = 0x26
	if !LookDark() {
		tint.A = lightNoticeAlpha(tone)
	}
	FillRoundRect(gtx, size, tint, min(r, size.Y/2))
}

const noticeDrop = 15

func lightNoticeAlpha(tone color.NRGBA) uint8 {
	l := float64(100 - noticeDrop)
	want := math.Pow((l+16)/116, 3)
	a := (1 - want) / (1 - luminance(tone))
	return uint8(min(max(a, 0x26/255.0), 1)*255 + 0.5)
}

func luminance(c color.NRGBA) float64 {
	ch := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

func GroupFace(gtx layout.Context, size image.Point) {
	FillRoundRect(gtx, size, GroupFillOn(gtx), min(gtx.Dp(theme.RadiusGroup), size.Y/2))
}

func RowFace(gtx layout.Context, size image.Point, c color.NRGBA) {
	in := gtx.Dp(theme.PadSmall)
	FillRoundRectAt(gtx, image.Rect(in, 0, size.X-in, size.Y), c, gtx.Dp(6))
}

func GroupChosenFill(keyed bool) color.NRGBA {
	if keyed || !LookDark() {
		return ChosenFill(GroupFill(), keyed)
	}
	return theme.Mix(GroupFill(), theme.Bg, 0.5)
}

func GroupRowOver(held bool) color.NRGBA {
	t := float32(0.06)
	if held {
		t = 0.10
	}
	if !LookDark() {
		t = 0.04
		if held {
			t = 0.07
		}
	}
	return theme.Mix(GroupFill(), theme.Text, t)
}

func GroupRowRect(gtx layout.Context, size image.Point) image.Rectangle {
	in := gtx.Dp(theme.PadSmall)
	return image.Rect(in, in, size.X-in, size.Y-in)
}

func GroupRowFace(gtx layout.Context, size image.Point, c color.NRGBA) {
	FillRoundRectAt(gtx, GroupRowRect(gtx, size), c, gtx.Dp(theme.Radius))
}

func MeterFace(gtx layout.Context, size image.Point, share float32, ink color.NRGBA) {
	track := theme.Text
	track.A = 0x1c
	FillRoundRect(gtx, size, track, size.Y/2)
	if w := meterFillWidth(size.X, size.Y, share); w > 0 {
		FillRoundRect(gtx, image.Pt(w, size.Y), ink, size.Y/2)
	}
}

func meterFillWidth(track, height int, share float32) int {
	if share <= 0 {
		return 0
	}
	w := int(float32(track) * min(share, 1))
	return min(max(w, height), track)
}
