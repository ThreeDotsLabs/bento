package settingsview

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

var settingsDefaultSize = [2]int{1200, 760}

var settingsMinSize = [2]int{640, 420}

const frameDragSlop unit.Dp = 5

type settingsGrip struct {
	size       [2]int
	off        f32.Point
	tag, title int
	drag       frameDrag
	drawn      image.Point
	room       image.Rectangle
}

type frameDragKind int

const (
	dragNone frameDragKind = iota
	dragMove
	dragSize
)

type frameDrag struct {
	kind       frameDragKind
	from       f32.Point
	size, at   [2]int
	off        f32.Point
	drawnOff   f32.Point
	shown      image.Rectangle
	band       int
	live, deaf bool
}

func (u *SettingsView) ResizeSettings(w, h int) {
	u.Settings.Win.grip.size = [2]int{w, h}
	u.SettingsWas.size = [2]int{w, h}
}

func (g *settingsGrip) windowSize(gtx layout.Context) image.Point {
	if g.size == [2]int{} {
		g.size = settingsDefaultSize
	}
	maxW, maxH := gtx.Constraints.Max.X-gtx.Dp(40), gtx.Constraints.Max.Y-gtx.Dp(40)
	w := min(gtx.Dp(unit.Dp(g.size[0])), maxW)
	h := min(gtx.Dp(unit.Dp(g.size[1])), maxH)
	return image.Pt(max(w, min(gtx.Dp(unit.Dp(settingsMinSize[0])), maxW)), max(h, min(gtx.Dp(unit.Dp(settingsMinSize[1])), maxH)))
}

func (u *SettingsView) PlaceSettings(gtx layout.Context, room image.Rectangle, size image.Point) image.Point {
	g := &u.Settings.Win.grip
	g.room = room
	scale := pxPerDp(gtx)
	p := centred(room, size).Add(image.Pt(int(math.Round(float64(g.off.X*scale))), int(math.Round(float64(g.off.Y*scale)))))
	p.X = max(room.Min.X, min(p.X, room.Max.X-size.X))
	p.Y = max(room.Min.Y, min(p.Y, room.Max.Y-size.Y))
	return p
}

func pxPerDp(gtx layout.Context) float32 {
	if gtx.Metric.PxPerDp <= 0 {
		return 1
	}
	return gtx.Metric.PxPerDp
}

func centred(room image.Rectangle, size image.Point) image.Point {
	return room.Min.Add(room.Size().Sub(size).Div(2))
}

func (u *SettingsView) frameInput(gtx layout.Context) {
	g := &u.Settings.Win.grip
	u.frameEvents(gtx, &g.title, dragMove)
	u.frameEvents(gtx, &g.tag, dragSize)
}

func (u *SettingsView) frameEvents(gtx layout.Context, tag event.Tag, kind frameDragKind) {
	w := &u.Settings.Win
	g := &w.grip
	scale := pxPerDp(gtx)
	origin := f32.Pt(float32(w.ShownAt.Min.X), float32(w.ShownAt.Min.Y))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.Add(origin)
		d := &g.drag
		switch e.Kind {
		case pointer.Press:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			*d = frameDrag{kind: kind, from: at, size: g.size, off: g.off, shown: w.ShownAt}
			if kind == dragMove {
				d.drawnOff = g.pushedIn(scale, w.ShownAt.Size())
				continue
			}
			d.at = [2]int{int(float32(g.drawn.X) / scale), int(float32(g.drawn.Y) / scale)}
			d.band = w.ShownAt.Dy() - g.drawn.Y
		case pointer.Drag:
			if d.kind != kind || d.deaf {
				continue
			}
			delta := at.Sub(d.from)
			if !d.live && math.Hypot(float64(delta.X), float64(delta.Y)) < float64(gtx.Dp(frameDragSlop)) {
				continue
			}
			d.live = true
			if kind == dragMove {
				g.off = d.drawnOff.Add(delta.Mul(1 / scale))
				continue
			}
			g.resize(gtx, d, delta)
		default:
			if d.kind != kind {
				continue
			}
			switch {
			case kind != dragMove:
			case d.live && !d.deaf:
				g.off = g.pushedIn(scale, w.ShownAt.Size())
			case !d.live && e.Kind == pointer.Release && u.PressCount(gtx, "settings:titlebar") >= 2:
				g.off = f32.Point{}
			}
			*d = frameDrag{}
		}
	}
}

func (g *settingsGrip) resize(gtx layout.Context, d *frameDrag, delta f32.Point) {
	scale := pxPerDp(gtx)
	room := g.room
	if room.Empty() {
		return
	}
	pxW := min(room.Max.X-d.shown.Min.X, room.Dx()-gtx.Dp(40))
	pxH := min(room.Max.Y-d.shown.Min.Y, room.Dy()-gtx.Dp(40)) - d.band
	w := min(max(float32(d.at[0])+delta.X/scale, float32(settingsMinSize[0])), float32(pxW)/scale)
	h := min(max(float32(d.at[1])+delta.Y/scale, float32(settingsMinSize[1])), float32(pxH)/scale)
	g.size = [2]int{int(math.Round(float64(w))), int(math.Round(float64(h)))}
	full := image.Pt(gtx.Dp(unit.Dp(g.size[0])), gtx.Dp(unit.Dp(g.size[1]))+d.band)
	g.off = toDp(d.shown.Min.Sub(centred(room, full)), scale)
}

func toDp(p image.Point, scale float32) f32.Point {
	return f32.Pt(float32(p.X)/scale, float32(p.Y)/scale)
}

func (g *settingsGrip) pushedIn(scale float32, size image.Point) f32.Point {
	if g.room.Empty() {
		return g.off
	}
	c := centred(g.room, size)
	lo := toDp(g.room.Min.Sub(c), scale)
	hi := toDp(g.room.Max.Sub(size).Sub(c), scale)
	return f32.Pt(min(max(g.off.X, lo.X), hi.X), min(max(g.off.Y, lo.Y), hi.Y))
}

func (u *SettingsView) CancelSettingsDrag() bool {
	if !u.SettingsOpen() {
		return false
	}
	g := &u.Settings.Win.grip
	d := &g.drag
	if d.kind == dragNone || !d.live || d.deaf {
		return false
	}
	g.size, g.off = d.size, d.off
	d.deaf = true
	return true
}

func (u *SettingsView) titleBarArea(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.Settings.Win.grip.title)
	semantic.LabelOp("settings:titlebar").Add(gtx.Ops)
}

func (u *SettingsView) settingsGripArea(gtx layout.Context, g *settingsGrip, size image.Point) {
	n := gtx.Dp(14)
	r := image.Rect(size.X-n, size.Y-n, size.X, size.Y)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	pointer.CursorNorthWestResize.Add(gtx.Ops)
	event.Op(gtx.Ops, &g.tag)
	semantic.LabelOp("settings:resize").Add(gtx.Ops)
}
