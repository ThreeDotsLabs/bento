package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) confirmRowReading(d *dialogState, row *asksheet.Row, rid string, r uiview.ConfirmRow) {
	if r.Link != "" && r.LinkDo != nil {
		row.Aside, row.AsideClick = r.Link, d.rowLink(r.Id)
	}
	if r.Reading {
		said := row.Sub
		if said == "" {
			said, row.Value = row.Value, ""
		}
		row.Read, row.Sub = u.confirmReadLines(d, rid, said, r.Wait), ""
	}
	if len(r.Names) > 0 {
		u.confirmNames(d, row, rid, r)
		return
	}
	if len(r.Under) == 0 {
		return
	}
	under := r.Under
	row.Below = func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(under))
		for i, line := range under {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(sheetValueFont, theme.TextSizeMono, theme.Text, line)
				l.MaxLines = 1
				return u.Area(rid+":under:"+itoa(i), l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

type readShown struct {
	sentence, clock, step, slow string
	ink                         color.NRGBA
	shown                       bool
	frac                        float64
	bar                         bool
}

func readShownAt(w core.StepWait, said string, now time.Time) readShown {
	s := readShown{sentence: said, ink: theme.TextDim}
	if w.Since.IsZero() || w.What == "" {
		return s
	}
	what, clock := core.WaitWords(w, now)
	own := w
	own.Who = ""
	s.step, _ = core.WaitWords(own, now)
	s.clock, s.slow = clock, w.Slow
	s.shown = len(core.ShownWaits([]core.StepWait{w}, now)) > 0
	held := core.WaitHeld(w, now)
	if held && w.Who != "" {
		s.sentence, s.ink = what, theme.StatusColor(core.Working)
	}
	switch {
	case held:
	case w.Total > 0 && w.Unit != "":
		s.frac, s.bar = float64(w.Done)/float64(w.Total), true
	default:
		if left, ok := core.WaitLeft(w, now); ok {
			gone := now.Sub(w.Since).Seconds()
			if all := gone + max(left.Seconds(), 0); all > 0 {
				s.frac, s.bar = gone/all, true
			}
		}
	}
	s.frac = min(max(s.frac, 0), 1)
	return s
}

type readBar struct {
	shown float64
	at    time.Time
}

func (u *UI) confirmReadLines(d *dialogState, rid, said string, wait func() core.StepWait) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var w core.StepWait
		if wait != nil {
			w = wait()
		}
		now := gtx.Now
		s := readShownAt(w, said, now)
		if !w.Since.IsZero() && w.What != "" && w.Ended.IsZero() {
			if s.shown {
				u.WakeAt(now.Add(time.Second - now.Sub(w.Since)%time.Second))
			} else {
				u.WakeAt(w.Since.Add(core.WaitShownAfter))
			}
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.readSentenceLine(gtx, rid, s) }),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.readBarLine(gtx, d, rid, s) }),
			kit.Vspace(5),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.readStepLine(gtx, rid, s.step) }),
		}
		if s.slow != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), s.slow)
				l.MaxLines = 0
				return u.Area(rid+":slow", l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) readSentenceLine(gtx layout.Context, rid string, s readShown) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Right: 6}.Layout(gtx, kit.LabelledBox(rid+":loader", u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			l := u.Label(theme.FontUI, theme.TextSizeNote, s.ink, s.sentence)
			l.MaxLines = 0
			return u.Area(rid+":read", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.clock == "" {
				return layout.Dimensions{}
			}
			clock := layout.Inset{Left: 12, Top: 1}.Layout
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.clock)
			l.MaxLines = 1
			if !s.shown {
				m := op.Record(gtx.Ops)
				dims := clock(gtx, l.Layout)
				m.Stop()
				return dims
			}
			return clock(gtx, u.Area(rid+":clock", l.Layout))
		}),
	)
}

func (u *UI) readBarLine(gtx layout.Context, d *dialogState, rid string, s readShown) layout.Dimensions {
	width, h := gtx.Constraints.Max.X, gtx.Dp(2)
	size := image.Pt(width, h)
	if !s.shown || !s.bar {
		delete(d.readBars, rid)
		return layout.Dimensions{Size: size}
	}
	target := s.frac * float64(width)
	if d.readBars == nil {
		d.readBars = map[string]*readBar{}
	}
	b := d.readBars[rid]
	switch {
	case b == nil:
		b = &readBar{shown: target}
		d.readBars[rid] = b
	case u.reduceMotion || uiview.StillFrames:
		b.shown = target
	default:
		b.shown = uiview.Chase(b.shown, target, gtx.Now.Sub(b.at), uiview.TauCalm)
	}
	b.at = gtx.Now
	if b.shown != target {
		gtx.Execute(op.InvalidateCmd{})
	}
	return kit.LabelBox(gtx, rid+":bar", func(gtx layout.Context) layout.Dimensions {
		share := float32(0)
		if width > 0 {
			share = float32(b.shown) / float32(width)
		}
		kit.MeterFace(gtx, size, share, theme.Accent)
		return layout.Dimensions{Size: size}
	})
}

func (u *UI) readStepLine(gtx layout.Context, rid, step string) layout.Dimensions {
	if step == "" {
		m := op.Record(gtx.Ops)
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "step")
		dims := l.Layout(gtx)
		m.Stop()
		return layout.Dimensions{Size: image.Pt(0, dims.Size.Y)}
	}
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, step)
	l.MaxLines = 1
	return u.Area(rid+":step:"+step, l.Layout)(gtx)
}

func (d *dialogState) rowLink(id string) *widget.Clickable {
	if d.rowLinks == nil {
		d.rowLinks = map[string]*widget.Clickable{}
	}
	c := d.rowLinks[id]
	if c == nil {
		c = new(widget.Clickable)
		d.rowLinks[id] = c
	}
	return c
}

func (u *UI) updateConfirmRowLinks(gtx layout.Context, d *dialogState) bool {
	for _, r := range append(listRows(d.confirm.List), d.confirm.Rows...) {
		if r.Block != nil && r.Block.Do != nil {
			r.Link, r.LinkDo = r.Block.Action, r.Block.Do
		}
		if len(r.Names) > 0 {
			r.Link, r.LinkDo = "Show Names ›", func() { d.unfoldNames(r.Id) }
		}
		if r.Link == "" || r.LinkDo == nil {
			continue
		}
		if c := d.rowLinks[r.Id]; c != nil && c.Clicked(gtx) {
			r.LinkDo()
			return true
		}
	}
	return false
}
