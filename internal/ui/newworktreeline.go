package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	taskFieldPad    unit.Dp = 10
	taskSwitchLabel unit.Dp = 52
	taskQuietGap    unit.Dp = 20
	taskQuietInner  unit.Dp = 6
	taskQuietInk    unit.Dp = 12
	taskChevronInk  unit.Dp = 8
	taskPieStroke   unit.Dp = 1.2
	taskQuietHaloY  unit.Dp = 2
	taskGlyphStroke         = 1.3
	taskSegPadX     unit.Dp = 12
	taskSegPadY     unit.Dp = 4
	taskSegRadius   unit.Dp = 5
)

var taskSegInset = layout.Inset{Top: taskSegPadY, Bottom: taskSegPadY, Left: taskSegPadX, Right: taskSegPadX}

func (u *UI) taskFieldFrame(gtx layout.Context, border kit.Colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(kit.ControlRegular.Height())
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := kit.FieldCorner(gtx, h)
			kit.WellFace(gtx, gtx.Constraints.Min)
			taskFieldEdge(u, gtx, gtx.Constraints.Min, r, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: taskFieldPad, Right: taskFieldPad}.Layout(gtx, content)
			})
		},
	)
}

func (u *UI) taskPromptBox(gtx layout.Context, focused bool, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			border := theme.BorderLight
			if focused {
				border = theme.Accent
			}
			u.AreaFace(gtx, size, border)
			return layout.Dimensions{Size: size}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 12, Bottom: 9, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return content(gtx)
			})
		},
	)
}

type taskSeg struct {
	id, label string
	lit       bool
	usual     bool
	pick      func()
	field     layout.Widget
}

func (f *taskField) segClick(id string) *widget.Clickable {
	if f.segs == nil {
		f.segs = map[string]*widget.Clickable{}
	}
	c, ok := f.segs[id]
	if !ok {
		c = &widget.Clickable{}
		f.segs[id] = c
	}
	return c
}

func (u *UI) taskSwitch(gtx layout.Context, f *taskField, at taskFocus, tag event.Tag, label string, segs []taskSeg, marked bool, after layout.Widget) layout.Dimensions {
	for _, s := range segs {
		if s.pick == nil {
			continue
		}
		for f.segClick(s.id).Clicked(gtx) {
			s.pick()
			f.focus, f.focusNow = at, true
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(taskSwitchLabel)
			return kit.LabelledBox("task-switch-label:"+label, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout)(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			track := kit.LabelledBox("task-switch:"+label, func(gtx layout.Context) layout.Dimensions {
				return u.taskTrack(gtx, f, tag, segs, marked)
			})
			if after == nil {
				return track(gtx)
			}
			return uiview.FlowRowMiddle(gtx, 10, 4, track, after)
		}),
	)
}

func (u *UI) taskTrack(gtx layout.Context, f *taskField, tag event.Tag, segs []taskSeg, marked bool) layout.Dimensions {
	pad := gtx.Dp(2)
	type placed struct {
		call op.CallOp
		dims layout.Dimensions
	}
	laid := make([]placed, len(segs))
	ascent := 0
	for i, s := range segs {
		rec := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		d := u.taskSegView(cgtx, f, s, marked)
		laid[i] = placed{rec.Stop(), d}
		ascent = max(ascent, d.Size.Y-d.Baseline)
	}
	rec := op.Record(gtx.Ops)
	x, h := pad, 0
	for _, p := range laid {
		y := pad + ascent - (p.dims.Size.Y - p.dims.Baseline)
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		p.call.Add(gtx.Ops)
		off.Pop()
		x += p.dims.Size.X
		h = max(h, y+p.dims.Size.Y)
	}
	call := rec.Stop()
	size := image.Pt(x+pad, h+pad)
	r := kit.ControlCorner(gtx, size.Y)
	if tag != nil && gtx.Source.Focused(tag) {
		ring := gtx.Dp(2)
		kit.FillRoundRectAt(gtx, image.Rectangle{Min: image.Pt(-ring, -ring), Max: size.Add(image.Pt(ring, ring))}, taskRingInk(), r+ring)
	}
	kit.WellFace(gtx, size)
	if tag != nil {
		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		area.Pop()
	}
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func (u *UI) taskSegView(gtx layout.Context, f *taskField, s taskSeg, marked bool) layout.Dimensions {
	if s.field != nil {
		return s.field(gtx)
	}
	ink, face := theme.TextDim, theme.FontUI
	if s.lit {
		ink, face = theme.Text, theme.FontUIBold
		if marked {
			ink = theme.Accent
		}
	}
	draw := func(gtx layout.Context) layout.Dimensions {
		rec := op.Record(gtx.Ops)
		if !s.lit {
			face = theme.FontUIMedium
		}
		d := taskSegLaid(gtx, u.Label(face, kit.ControlRegular.Words(), ink, s.label).Layout)
		call := rec.Stop()
		over := !s.lit && s.pick != nil && f.segClick(s.id).Hovered()
		kit.SegThumbFace(gtx, d.Size, gtx.Dp(kit.ControlRegular.Height()), s.lit, over, false)
		call.Add(gtx.Ops)
		if s.usual && marked && !s.lit {
			dot := gtx.Dp(4)
			at := image.Pt(d.Size.X/2-dot/2, d.Size.Y-dot-1)
			kit.FillRoundRectAt(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(dot, dot))}, theme.Accent, dot/2)
		}
		return d
	}
	if s.pick == nil {
		return kit.LabelledBox(s.id, draw)(gtx)
	}
	return f.segClick(s.id).Layout(gtx, kit.Labelled(s.id, func(gtx layout.Context) layout.Dimensions {
		if s.lit {
			semantic.SelectedOp(true).Add(gtx.Ops)
		}
		return draw(gtx)
	}))
}

func (u *UI) taskUsually(c *widget.Clickable, pick, usual string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("task-usually:"+pick, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "usually "+usual+" ·").Layout)),
			kit.Hspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, c, "task-reset:"+pick, "Reset")
			}),
		)
	}
}

func (u *UI) taskAfterWords(id, words string) layout.Widget {
	return kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)
}

type quietLook struct {
	fixed, off, marked, wider bool
}

func (u *UI) taskQuietItem(gtx layout.Context, c *taskChip, id, desc string, icon func(layout.Context, color.NRGBA) layout.Dimensions, value string, look quietLook) layout.Dimensions {
	pick := !look.fixed && !look.off
	if pick {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &c.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Enter:
				c.hover = true
			case pointer.Leave:
				c.hover = false
			case pointer.Press:
				c.held = true
			case pointer.Release, pointer.Cancel:
				c.held = false
			}
		}
	}
	iconInk, valueInk, valueFace := theme.TextDim, theme.Text, theme.FontUIMedium
	switch {
	case look.off:
		iconInk, valueInk = theme.TextFaint, theme.TextFaint
	case look.fixed:
		valueInk, valueFace = theme.TextDim, theme.FontUI
	case look.wider:
		iconInk = theme.Caution
	case look.marked:
		iconInk, valueInk = theme.Accent, theme.Accent
	}
	rec := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return onCaps(gtx, kit.LabelledBox("task-icon:"+id, func(gtx layout.Context) layout.Dimensions { return icon(gtx, iconInk) }))
		}),
		kit.Hspace(taskQuietInner),
	}
	if look.wider {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return onCaps(gtx, func(gtx layout.Context) layout.Dimensions { return u.Caution(gtx, id, kit.CautionSizeSmall) })
			}),
			kit.Hspace(taskQuietInner))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(valueFace, theme.TextSizeNote, valueInk, value)
		l.MaxLines = 1
		return kit.LabelledBox("task-value:"+id, l.Layout)(gtx)
	}))
	if pick {
		children = append(children, kit.Hspace(taskQuietInner), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return onCaps(gtx, kit.LabelledBox("task-chevron:"+id, func(gtx layout.Context) layout.Dimensions {
				return u.taskInk().chevron.Layout(gtx, taskChevronInk, theme.TextFaint)
			}))
		}))
	}
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	call := rec.Stop()
	halo := image.Pt(gtx.Dp(theme.PadSmall), gtx.Dp(taskQuietHaloY))
	area := image.Rectangle{Min: halo.Mul(-1), Max: dims.Size.Add(halo)}
	if pick {
		r := gtx.Dp(5)
		switch {
		case gtx.Source.Focused(&c.tag):
			ring := gtx.Dp(2)
			u.Strokes.Band(gtx, area.Inset(-ring), r+ring, ring, taskRingInk())
		case c.held && c.hover:
			kit.FillRoundRectAt(gtx, area, theme.Pressed, r)
			u.PressedIDs = append(u.PressedIDs, id)
		case c.hover || c.menu.Area.Active():
			kit.FillRoundRectAt(gtx, area, theme.Hover, r)
		}
	}
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	if pick {
		event.Op(gtx.Ops, &c.tag)
	}
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(id).Add(gtx.Ops)
	semantic.DescriptionOp(desc).Add(gtx.Ops)
	if look.off {
		semantic.EnabledOp(false).Add(gtx.Ops)
	}
	call.Add(gtx.Ops)
	return dims
}

func onCaps(gtx layout.Context, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	dims.Baseline = dims.Size.Y/2 - kit.CapMiddle(gtx, theme.TextSizeNote)
	return dims
}

func (u *UI) onFirstLineCaps(gtx layout.Context, sp unit.Sp, w layout.Widget) layout.Dimensions {
	rec := op.Record(gtx.Ops)
	line := u.Label(theme.FontUI, sp, theme.Text, "X").Layout(gtx)
	rec.Stop()
	baseline := line.Size.Y - line.Baseline
	rec = op.Record(gtx.Ops)
	dims := w(gtx)
	call := rec.Stop()
	top := max(0, baseline-kit.CapMiddle(gtx, sp)-dims.Size.Y/2)
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(dims.Size.X, dims.Size.Y+top)}
}

type taskInkIcons struct {
	agent, shield, vm, mac, remote, branch, chevron kit.InkIcon
}

func (u *UI) taskInk() *taskInkIcons {
	if u.taskInkIcons == nil {
		u.taskInkIcons = &taskInkIcons{
			agent:   kit.NewInkIcon(icons.SocialPerson),
			shield:  kit.NewInkIcon(icons.ActionVerifiedUser),
			vm:      kit.NewInkIcon(icons.HardwareComputer),
			mac:     kit.NewInkIcon(icons.HardwareLaptopMac),
			remote:  kit.NewInkIcon(icons.ActionDNS),
			branch:  kit.NewInkIcon(icons.CommunicationCallSplit),
			chevron: kit.NewInkIcon(icons.NavigationExpandMore),
		}
	}
	return u.taskInkIcons
}

func inkOf(glyph kit.InkIcon) func(layout.Context, color.NRGBA) layout.Dimensions {
	return func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
		return glyph.Layout(gtx, taskQuietInk, c)
	}
}

func shieldGlyph(struck bool) func(layout.Context, color.NRGBA) layout.Dimensions {
	return func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
		const minX, minY, w, h = 2, 1.5, 10, 11.4
		k := float32(gtx.Dp(taskQuietInk)) / h
		pt := func(x, y float32) f32.Point { return f32.Pt((x-minX)*k, (y-minY)*k) }
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(7, 1.5))
		p.LineTo(pt(11.6, 3.1))
		p.LineTo(pt(11.6, 6.7))
		p.CubeTo(pt(11.6, 9.5), pt(9.7, 11.5), pt(7, 12.5))
		p.CubeTo(pt(4.3, 11.5), pt(2.4, 9.5), pt(2.4, 6.7))
		p.LineTo(pt(2.4, 3.1))
		p.Close()
		width := taskGlyphStroke * k
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
		if struck {
			var s clip.Path
			s.Begin(gtx.Ops)
			s.MoveTo(pt(2, 1.8))
			s.LineTo(pt(12, 12.2))
			paint.FillShape(gtx.Ops, c, clip.Stroke{Path: s.End(), Width: width}.Op())
		}
		return layout.Dimensions{Size: image.Pt(int(w*k+0.5), gtx.Dp(taskQuietInk))}
	}
}

func budgetPie(percent int) func(layout.Context, color.NRGBA) layout.Dimensions {
	return func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
		px := gtx.Dp(taskQuietInk)
		s := float32(px)
		width := float32(gtx.Dp(taskPieStroke))
		centre := f32.Pt(s/2, s/2)
		radius := s/2 - width/2
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: circlePath(gtx.Ops, centre, radius), Width: width}.Op())
		if percent > 0 {
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(centre)
			p.LineTo(f32.Pt(centre.X, centre.Y-radius))
			p.ArcTo(centre, centre, float32(min(percent, 100))/100*2*math.Pi)
			p.Close()
			paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
		}
		return layout.Dimensions{Size: image.Pt(px, px)}
	}
}

func circlePath(ops *op.Ops, centre f32.Point, radius float32) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(centre.X, centre.Y-radius))
	p.ArcTo(centre, centre, 2*math.Pi)
	p.Close()
	return p.End()
}

func monoMedium() font.Font {
	f := theme.FontMono
	f.Weight = font.Medium
	return f
}

func taskFieldEdge(u *UI, gtx layout.Context, size image.Point, r int, edge kit.Colour) {
	if edge == theme.BorderLight || edge == theme.Border {
		return
	}
	if edge == theme.Accent {
		edge = taskRingInk()
	}
	u.Strokes.Band(gtx, image.Rectangle{Max: size}, r, max(1, gtx.Dp(kit.RingWidth)), edge)
}

func taskRingInk() kit.Colour {
	return kit.RingInk()
}

func taskSegLaid(gtx layout.Context, w layout.Widget) layout.Dimensions {
	h := gtx.Dp(kit.ControlRegular.Height() - 2*kit.ControlInset)
	return layout.Inset{Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return w(gtx)
		})
	})
}
