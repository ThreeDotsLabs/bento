package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/op"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Actions interface {
	Busy(key string) bool
	Failed(key string) bool
	Reason(key string) string
}

func (u *UI) SetActions(a Actions) { u.actions = a }

func (u *UI) busy(key string) bool {
	return u.actions != nil && u.actions.Busy(key)
}

func (u *UI) commandBusy(c core.Command) bool {
	for _, k := range core.BusyKeys(c) {
		if u.busy(k) {
			return true
		}
	}
	return false
}

type actionRun struct {
	key     string
	active  bool
	at      time.Time
	seen    bool
	refused bool
	reason  string
	body    string
}

func (r *actionRun) start(u *UI, gtx layout.Context, cmd core.Command) {
	r.startAt(u, gtx.Now, cmd)
}

func (r *actionRun) startAt(u *UI, now time.Time, cmd core.Command) {
	u.sink.Push(cmd)
	keys := core.BusyKeys(cmd)
	*r = actionRun{active: len(keys) > 0, at: now, seen: false}
	if r.active {
		r.key = keys[0]
	}
	if act, ok := cmd.(core.PRAction); ok {
		r.body = act.Body
	}
}

func (r *actionRun) poll(u *UI, gtx layout.Context) (running, done, ok bool) {
	if !r.active {
		if !r.refused || u.actions == nil || !u.actions.Busy(r.key) {
			return false, false, false
		}
		r.active, r.seen, r.at = true, true, gtx.Now
		r.refused, r.reason = false, ""
		return true, false, false
	}
	if u.actions == nil {
		r.active = false
		return false, true, true
	}
	if !gtx.Now.After(r.at) {
		return true, false, false
	}
	if u.actions.Busy(r.key) {
		r.seen = true
		return true, false, false
	}
	r.active = false
	ok = r.seen && !u.actions.Failed(r.key)
	if !ok {
		r.refused, r.reason = true, u.actions.Reason(r.key)
	}
	return false, true, ok
}

func (r *actionRun) holds(text string) bool {
	return strings.TrimSpace(text) == strings.TrimSpace(r.body)
}

func (u *UI) refusal(gtx layout.Context, id string, r *actionRun) layout.Dimensions {
	if !r.refused || r.active {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}
	text := "GitHub did not take it."
	if r.reason != "" {
		text = "GitHub did not take it: " + strings.TrimRight(r.reason, ".") + "."
	}
	return u.area(id+":refused", func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, text)
		l.MaxLines = 3
		return l.Layout(gtx)
	})(gtx)
}

func (r *actionRun) running() bool { return r.active }

func (u *UI) busyButton(gtx layout.Context, c *widget.Clickable, id, label string, primary, busy bool) layout.Dimensions {
	if !busy {
		return u.button(gtx, c, id, label, primary)
	}
	return u.busyFace(gtx, c, id, label, primary, buttonRegular)
}

func (u *UI) smallBusyButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.busyFace(gtx, c, id, label, false, buttonSmall)
}

func (u *UI) busyFace(gtx layout.Context, c *widget.Clickable, id, label string, primary bool, size buttonSize) layout.Dimensions {
	return c.Layout(gtx, labelled(id+":busy", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := buttonRadius(gtx)
				if primary {
					fill := theme.Accent
					fill.A = 0x99
					fillRoundRect(gtx, gtx.Constraints.Min, fill, r)
				} else {
					u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, r, 1, theme.BorderLight)
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				colour := theme.TextDim
				if primary {
					colour = theme.TextOnAccent
				}
				in := buttonInset(size)
				spin := u.spinner(colour)
				if size == buttonSmall {
					spin = u.spinnerSmall(colour)
				} else {
					in.Left -= theme.PadSmall
				}
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(spin),
						hspace(6),
						layout.Rigid(u.label(theme.FontUIMedium, buttonText(size), colour, label).Layout),
					)
				})
			},
		)
	}))
}

func (u *UI) spinner(c colour) layout.Widget {
	return labelledBox("spinner", u.loader(c, loaderRegular))
}

func (u *UI) spinnerSmall(c colour) layout.Widget {
	return labelledBox("spinner", u.loader(c, loaderSmall))
}

func (u *UI) checksIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	if ic == u.icons.checkPending {
		return u.checksRunning(gtx, size, c)
	}
	return smallIconColour(gtx, ic, size, c)
}

func (u *UI) checksRunning(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	const (
		turn  = 900 * time.Millisecond
		steps = int(turn * 60 / time.Second)
	)
	step := tick(gtx, turn/time.Duration(steps), steps)
	px := gtx.Dp(size)
	width := max(float32(px)*2/24, 1.5)
	r := float32(px)*10/24 - width/2
	track := c
	track.A /= 4
	u.strokes.arc(gtx, px, r, 0, 2*math.Pi, width, track)
	centre := f32.Pt(float32(px)/2, float32(px)/2)
	turned := op.Affine(f32.Affine2D{}.Rotate(centre, float32(step)*2*math.Pi/float32(steps))).Push(gtx.Ops)
	u.strokes.arc(gtx, px, r, 0, math.Pi/2, width, c)
	turned.Pop()
	return labelledBox("checks-running", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(px, px)}
	})(gtx)
}

func (u *UI) refreshButton(gtx layout.Context, c *widget.Clickable, id string, spinning bool) layout.Dimensions {
	if !spinning {
		return u.iconButton(gtx, c, id, u.icons.refresh, false, 22)
	}
	return labelledBox(id+":spinning", func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(22)
		const turn = 900 * time.Millisecond
		phase := float32(gtx.Now.UnixNano()%int64(turn)) / float32(turn)
		gtx.Execute(op.InvalidateCmd{})
		centre := f32.Pt(float32(px)/2, float32(px)/2)
		defer op.Affine(f32.Affine2D{}.Rotate(centre, phase*2*math.Pi)).Push(gtx.Ops).Pop()
		return u.iconButton(gtx, c, id, u.icons.refresh, false, 22)
	})(gtx)
}

func (u *UI) busyLink(gtx layout.Context, c *widget.Clickable, id, label string, busy bool) layout.Dimensions {
	if !busy {
		return u.link(gtx, c, id, label)
	}
	return labelled(id+":busy", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.spinnerSmall(theme.Accent)),
			hspace(4),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout),
		)
	})(gtx)
}
