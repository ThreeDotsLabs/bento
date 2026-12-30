package kit

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) WaitsBox(id string, waits []core.StepWait, now time.Time, left unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		rows := make([]layout.FlexChild, 0, 2*len(waits))
		for _, w := range waits {
			what, clock := core.WaitWords(w, now)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: left}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							FillRoundRect(gtx, gtx.Constraints.Min, GroupFill(), gtx.Dp(theme.RadiusTip))
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, LabelledBox(id+":"+what, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, what)
										l.MaxLines = 0
										return l.Layout(gtx)
									}),
									Hspace(12),
									layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, clock).Layout),
								)
							}))
						},
					)
				})
			}))
			if w.Total > 0 && w.Unit != "" {
				frac := float32(w.Done) / float32(w.Total)
				rows = append(rows, Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: left + 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return ProgressBar(gtx, frac, 260)
					})
				}))
			}
			if w.Slow != "" {
				rows = append(rows, Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), w.Slow)
					l.MaxLines = 0
					return layout.Inset{Left: left}.Layout(gtx, LabelledBox(id+"-slow", l.Layout))
				}))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func ProgressBar(gtx layout.Context, frac float32, width unit.Dp) layout.Dimensions {
	w, h := gtx.Dp(width), gtx.Dp(4)
	MeterFace(gtx, image.Pt(w, h), frac, theme.Accent)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

type UsualTimes interface {
	Add(place, op string, took time.Duration, end time.Time)
	Typical(place, op string) time.Duration
	Forecast(place, op string, now time.Time) time.Duration
}

func (u *Kit) WaitLine(gtx layout.Context, id string, w core.StepWait) layout.Dimensions {
	if w.Since.IsZero() || w.What == "" {
		return layout.Dimensions{}
	}
	if w.Ended.IsZero() {
		if at := w.Since.Add(core.WaitShownAfter); gtx.Now.Before(at) {
			u.WakeAt(at)
			return layout.Dimensions{}
		}
		u.WakeAt(gtx.Now.Add(time.Second - gtx.Now.Sub(w.Since)%time.Second))
	}
	shown := core.ShownWaits([]core.StepWait{w}, gtx.Now)
	if len(shown) == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: 4}.Layout(gtx, u.WaitsBox(id, shown, gtx.Now, 0))
}

type Load struct {
	What, Op, Place string
	Since           time.Time
}

func (u *Kit) LoadWait(gtx layout.Context, id string, load Load) core.StepWait {
	if u.loads == nil {
		u.loads = map[string]*seenLoad{}
	}
	key := id + "\x00" + load.Op + "\x00" + load.Place
	s := u.loads[key]
	if s == nil {
		s = &seenLoad{id: id, what: load.What, since: gtx.Now, op: load.Op, place: loadPlace(load.Place)}
		u.loads[key] = s
	}
	if !load.Since.IsZero() && load.Since.Before(gtx.Now) {
		s.since = load.Since
	}
	s.what = load.What
	s.frame, s.last = u.loadFrame, gtx.Now
	w := core.StepWait{What: load.What, Since: s.since}
	if u.Usual != nil && load.Op != "" {
		w.Typical = u.Usual.Typical(s.place, load.Op)
		w.Forecast = u.Usual.Forecast(s.place, load.Op, gtx.Now)
	}
	return w
}

func (u *Kit) LoadLine(gtx layout.Context, id string, load Load) layout.Dimensions {
	return u.WaitLine(gtx, id, u.LoadWait(gtx, id, load))
}

func (u *Kit) UnderLoad(gtx layout.Context, id string, load Load, inset layout.Inset, row layout.Widget) layout.Dimensions {
	w, ok := u.loadOrEnded(gtx, id, load)
	if !ok {
		return row(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(row),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.WaitLine(gtx, id, w) })
		}),
	)
}

func (u *Kit) ShortLoad(gtx layout.Context, id string, load Load) string {
	w, ok := u.loadOrEnded(gtx, id, load)
	if !ok {
		return ""
	}
	if w.Ended.IsZero() {
		if at := w.Since.Add(core.WaitShownAfter); gtx.Now.Before(at) {
			u.WakeAt(at)
			return ""
		}
		u.WakeAt(gtx.Now.Add(time.Second - gtx.Now.Sub(w.Since)%time.Second))
	}
	return core.WaitSaid(w, gtx.Now)
}

func (u *Kit) loadOrEnded(gtx layout.Context, id string, load Load) (core.StepWait, bool) {
	ended, ok := u.endedLoads[id]
	for _, l := range u.loads {
		if l.id == id && l.frame != u.loadFrame {
			ended, ok = core.StepWait{What: l.what, Since: l.since, Ended: gtx.Now}, true
		}
	}
	switch {
	case load.What != "":
		return u.LoadWait(gtx, id, load), true
	case ok && len(core.ShownWaits([]core.StepWait{ended}, gtx.Now)) > 0:
		u.WakeAt(ended.Ended.Add(time.Second))
		return ended, true
	}
	delete(u.endedLoads, id)
	return core.StepWait{}, false
}

func (u *Kit) SweepLoads() {
	for key, s := range u.loads {
		if s.frame == u.loadFrame {
			continue
		}
		if u.Usual != nil && s.op != "" && s.last.After(s.since) {
			u.Usual.Add(s.place, s.op, s.last.Sub(s.since), s.last)
		}
		if u.endedLoads == nil {
			u.endedLoads = map[string]core.StepWait{}
		}
		u.endedLoads[s.id] = core.StepWait{What: s.what, Since: s.since, Ended: s.last}
		delete(u.loads, key)
	}

	u.loadFrame++
}

type seenLoad struct {
	since, last time.Time
	frame       int
	op, place   string
	id, what    string
}

func loadPlace(place string) string {
	if place == "" {
		return thisMac
	}
	return place
}

const thisMac = "this-mac"
