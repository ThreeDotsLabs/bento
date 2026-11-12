package live

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/demo/storyboard"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

func FirstLaunch(stateExisted bool, st *core.State) bool {
	return (!stateExisted || st.DemoUnfinished) && len(st.Spaces) == 0
}

type UserApp struct {
	State    *core.State
	Dispatch func(now time.Time, cmd core.Command) error
}

type PlayOpener func(size image.Point, scale float32, user *ui.UI) (*storyboard.Player, error)

type Window struct {
	User          *ui.UI
	UserApp       UserApp
	Icon          paint.ImageOp
	First         bool
	after         ui.DemoAction
	leaving       time.Time
	sentenceAfter int
	sentence      bool
	Sentence      func(space string) string
	Play          PlayOpener
	player        *storyboard.Player
	wantPlay      bool
}

func New(user *ui.UI, userApp UserApp, play PlayOpener) *Window {
	return &Window{User: user, UserApp: userApp, Play: play}
}

func (w *Window) Playing() bool {
	return !w.leaving.IsZero() || w.player != nil || w.wantPlay
}

func (w *Window) Watch(now time.Time) {
	if w.player != nil || w.Play == nil || !w.Offered() {
		return
	}
	w.wantPlay = true
}

func (w *Window) Offered() bool { return w.UserApp.State.Settings.Beta(core.BetaDemo) }

func (w *Window) Recover() { w.User.Recover() }

func (w *Window) LayoutBroken(gtx layout.Context, rep crash.Report) layout.Dimensions {
	return w.User.LayoutBroken(gtx, rep)
}

func (w *Window) LayoutBrokenPlain(gtx layout.Context, path string) layout.Dimensions {
	return w.User.LayoutBrokenPlain(gtx, path)
}

func (w *Window) Layout(gtx layout.Context) layout.Dimensions {
	now := gtx.Now
	size := gtx.Constraints.Max
	if w.wantPlay {
		w.wantPlay = false
		if w.Offered() {
			w.startPlay(gtx)
		}
	}
	if w.First && !w.Offered() {
		w.skipFirst(now)
	}
	switch {
	case w.player != nil:
		act := w.player.Layout(gtx, w.User)
		if !w.Offered() && !w.player.Leaving() {
			act = ui.DemoExit
		}
		w.handlePlay(now, act)
		if w.player == nil {
			gtx.Execute(op.InvalidateCmd{})
		}
	case w.First:
		out := time.Duration(-1)
		if !w.leaving.IsZero() {
			out = now.Sub(w.leaving)
			total := ui.FirstWindowOut
			if w.User.ReduceMotion() {
				total = 120 * time.Millisecond
			}
			if out >= total {
				w.First, w.leaving = false, time.Time{}
				w.Watch(now)
				return w.Layout(gtx)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		switch w.User.LayoutFirstWindow(gtx, w.Icon, out, w.User.ReduceMotion()) {
		case ui.DemoGoOn:
			if w.leaving.IsZero() {
				w.leaving = now
				gtx.Execute(op.InvalidateCmd{})
			}
		case ui.DemoNewSpace:
			w.skipFirst(now)
		}
	default:
		w.leaveSentence(now)
		w.User.Layout(gtx)
	}
	return layout.Dimensions{Size: size}
}

func (w *Window) skipFirst(now time.Time) {
	w.First, w.leaving = false, time.Time{}
	_ = w.UserApp.Dispatch(now, core.SetDemoUnfinished{On: false})
	w.User.OpenNewSpace()
}

func (w *Window) leaveSentence(now time.Time) {
	st := w.UserApp.State
	if !w.sentence || len(st.Spaces) <= w.sentenceAfter {
		return
	}
	w.sentence = false
	sp := st.Spaces[len(st.Spaces)-1]
	if a, ok := st.Space(st.ActiveSpaceID); ok {
		sp = a
	}
	_ = w.UserApp.Dispatch(now, core.ConciergeType{Text: w.Sentence(sp.Name), Submit: false})
	w.User.ShowConcierge()
}

func (w *Window) Close() {
	if w.player != nil {
		w.player.Close()
		w.player = nil
	}
}

type Trace struct {
	First, Playing   bool
	Step, Steps      int
	Kind             string
	Err              error
	Done             bool
	Scene            time.Duration
	CamZ, CamX, CamY float64
	Pull             float64
	Exiting          bool
	Setup            bool
	Speed            int
	Mode             ui.DemoMode
	PausedBy         string
	Stop, StopLine   string
	StopPanel        image.Rectangle
	Title            bool
	Shot             int
	Hand             image.Point
	HandShown        bool
	Area             image.Rectangle
}

func (w *Window) Trace() Trace {
	t := Trace{First: w.First}
	if p := w.player; p != nil {
		i, k := p.Keyframe()
		c, z := p.Camera()
		t.Playing, t.Step, t.Steps, t.Kind, t.Err, t.Done = true, i, len(storyboard.Keyframes), k.Name, p.Err(), p.Done()
		t.Scene = p.Time()
		t.CamZ, t.CamX, t.CamY = float64(z), float64(c.X), float64(c.Y)
		t.Pull, t.Exiting, t.Setup, t.Speed, t.Mode = p.Pull(), p.Leaving(), k.Setup && p.Done(), max(k.Bar.Speed, 1), p.Mode()
		t.PausedBy = w.User.DemoPausedBy()
		if head, line, ok := p.StopShown(); ok {
			t.Stop, t.StopLine, t.StopPanel = head, line, w.User.DemoStopPanel()
		}
		t.Title = k.Title != ""
		t.Shot, t.Area = p.Shot(), p.Area()
		if h, ok := p.Hand(); ok {
			t.Hand, t.HandShown = h.Round(), true
		}
	}
	return t
}

func (w *Window) GoOn(now time.Time) {
	if w.First && w.leaving.IsZero() {
		w.leaving = now
	}
}

func (w *Window) startPlay(gtx layout.Context) {
	scale := gtx.Metric.PxPerDp
	size := image.Pt(int(float32(gtx.Constraints.Max.X)/scale), int(float32(gtx.Constraints.Max.Y)/scale))
	p, err := w.Play(size, scale, w.User)
	if err != nil {
		_ = w.UserApp.Dispatch(gtx.Now, core.AddNotice{Notice: core.Notice{Title: "The demo couldn't start", Body: err.Error()}})
		return
	}
	w.player = p
	_ = w.UserApp.Dispatch(gtx.Now, core.SetDemoUnfinished{On: true})
}

func (w *Window) handlePlay(now time.Time, act ui.DemoAction) {
	p := w.player
	switch act {
	case ui.DemoExit:
		p.Leave()
	case ui.DemoPause:
		p.Pause()
	case ui.DemoGoOn:
		p.GoOn()
	case ui.DemoTakeOver:
		p.TakeOver()
	case ui.DemoDismiss:
		p.Dismiss()
	case ui.DemoNewSpace, ui.DemoStartWork:
		w.after = act
		p.Leave()
	case ui.DemoWatchAgain:
		p.Close()
		w.player, w.wantPlay = nil, true
		return
	}
	if !p.Gone() {
		return
	}
	p.Close()
	w.player = nil
	_ = w.UserApp.Dispatch(now, core.SetDemoUnfinished{On: false})
	switch w.after {
	case ui.DemoNewSpace:
		w.sentence, w.sentenceAfter = w.Sentence != nil, len(w.UserApp.State.Spaces)
		w.User.OpenNewSpace()
	case ui.DemoStartWork:
		w.User.OpenStartWork()
	}
	w.after = ui.DemoNone
}
