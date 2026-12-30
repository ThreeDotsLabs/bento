package live

import (
	"errors"
	"image"
	"log"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/demo/storyboard"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

func FirstLaunch(stateExisted bool, st *core.State) bool {
	return (!stateExisted || st.DemoUnfinished || st.FirstWindowUnanswered) && len(st.Spaces) == 0
}

type UserApp struct {
	State    *core.State
	Dispatch func(now time.Time, cmd core.Command) error
}

type PlayOpener func(size image.Point, scale float32, user *ui.UI, muted bool) (*storyboard.Player, error)

var ErrNotReady = errors.New("the demo is still loading")

const notReadyAgain = 30 * time.Millisecond

type Window struct {
	User         *ui.UI
	UserApp      UserApp
	Icon         paint.ImageOp
	First, alone bool
	leaving      time.Time
	since        time.Time
	out          time.Duration
	Play         PlayOpener
	Prepare      func()
	player       *storyboard.Player
	wantPlay     bool
	muted        bool

	Analytics   *analytics.Recorder
	Again       bool
	watched     bool
	furthest    int
	exited      bool
	broke       bool
	quitCounted bool
	now         time.Time
}

func New(user *ui.UI, userApp UserApp, play PlayOpener) *Window {
	return &Window{User: user, UserApp: userApp, Play: play}
}

func (w *Window) Playing() bool {
	return !w.leaving.IsZero() || w.player != nil || w.wantPlay
}

func (w *Window) Watch(now time.Time) {
	if w.Playing() || w.Play == nil || w.First {
		return
	}
	w.First, w.alone, w.leaving = true, false, time.Time{}
	w.watched = true
}

func (w *Window) Next() {
	if w.player != nil {
		w.player.Next()
	}
}

func (w *Window) ToggleSound(now time.Time) {
	if w.player == nil {
		return
	}
	w.player.SetMuted(!w.player.Muted())
}

func (w *Window) Back() {
	if w.player != nil {
		w.player.Back()
	}
}

func (w *Window) Recover() {
	if w.player != nil {
		log.Printf("demo: dropped after a panic while drawing, at %s", w.keyframe())
		w.player.Close()
		w.player = nil
		w.backToStart(w.now)
	}
	w.wantPlay, w.broke, w.exited = false, false, false
	w.User.Recover()
}

func (w *Window) keyframe() string {
	if w.player == nil {
		return "no keyframe"
	}
	_, k := w.player.Keyframe()
	return k.Name
}

func (w *Window) backToStart(now time.Time) {
	_ = w.UserApp.Dispatch(now, core.SetDemoUnfinished{On: false})
	_ = w.UserApp.Dispatch(now, core.SetDemoPlaying{On: false, At: now})
	w.User.StartScreenArrives(now)
}

func (w *Window) LayoutBroken(gtx layout.Context, rep crash.Report) layout.Dimensions {
	return w.User.LayoutBroken(gtx, rep)
}

func (w *Window) LayoutBrokenPlain(gtx layout.Context, path string) layout.Dimensions {
	return w.User.LayoutBrokenPlain(gtx, path)
}

func (w *Window) Layout(gtx layout.Context) layout.Dimensions {
	now := gtx.Now
	w.now = now
	if (w.First || w.player != nil || w.wantPlay) && w.User.FilesDropped() {
		w.GiveWay(now)
	}
	size := gtx.Constraints.Max
	if w.wantPlay {
		w.wantPlay = false
		w.startPlay(gtx)
	}
	switch {
	case w.player != nil:
		act := w.player.Layout(gtx, w.User)
		w.countScene()
		w.handlePlay(now, act)
		if w.player == nil {
			gtx.Execute(op.InvalidateCmd{})
		}
	case w.First:
		if w.since.IsZero() {
			w.since = now
			w.firstShown(now)
		}
		out := time.Duration(-1)
		if !w.leaving.IsZero() {
			out = now.Sub(w.leaving)
			total := ui.FirstWindowOut
			if w.User.ReduceMotion() {
				total = 120 * time.Millisecond
			}
			if out >= total {
				w.First, w.alone, w.leaving = false, false, time.Time{}
				w.wantPlay = w.Play != nil
				return w.Layout(gtx)
			}
			if out < 0 {
				out = -1
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		w.out = out
		switch act := w.User.LayoutFirstWindow(gtx, w.Icon, out, w.User.ReduceMotion(), w.alone); act {
		case ui.DemoGoOn, ui.DemoGoOnMuted:
			if !w.leaving.IsZero() {
				break
			}
			w.muted = act == ui.DemoGoOnMuted
			w.countStart()
			w.GoOn(now)
			gtx.Execute(op.InvalidateCmd{})
		case ui.DemoSkip:
			if w.leaving.IsZero() {
				w.count(func(u *reportpb.Usage) { u.Demo.FirstWindowSkipped++ })
			} else {
				w.count(func(u *reportpb.Usage) { u.Demo.Ended.Exited++ })
			}
			w.ended(now)
			w.skipFirst(now)
		case ui.DemoExit:
			w.First, w.alone, w.leaving = false, false, time.Time{}
			gtx.Execute(op.InvalidateCmd{})
		}
	default:
		w.User.Layout(gtx)
	}
	return layout.Dimensions{Size: size}
}

func (w *Window) skipFirst(now time.Time) {
	w.First, w.leaving = false, time.Time{}
	_ = w.UserApp.Dispatch(now, core.SetDemoUnfinished{On: false})
	_ = w.UserApp.Dispatch(now, core.SetFirstWindowUnanswered{On: false})
	w.User.StartScreenArrives(now)
}

func (w *Window) GiveWay(now time.Time) {
	switch {
	case w.player != nil || w.wantPlay:
		w.count(func(u *reportpb.Usage) { u.Demo.Ended.Exited++ })
		w.countFurthest()
		if w.player != nil {
			w.player.Close()
			w.player = nil
		}
		w.ended(now)
		w.backToStart(now)
	case w.First:
		if w.leaving.IsZero() {
			w.count(func(u *reportpb.Usage) { u.Demo.FirstWindowSkipped++ })
		} else {
			w.count(func(u *reportpb.Usage) { u.Demo.Ended.Exited++ })
		}
		w.ended(now)
		w.skipFirst(now)
	}
	w.alone, w.wantPlay, w.exited, w.broke = false, false, false, false
}

func (w *Window) Close() {
	if w.First && !w.watched && w.leaving.IsZero() && !w.since.IsZero() && !w.quitCounted {
		w.quitCounted = true
		w.count(func(u *reportpb.Usage) { u.Demo.QuitOnFirstWindow++ })
	}
	if w.player != nil {
		w.count(func(u *reportpb.Usage) { u.Demo.Ended.Quit++ })
		w.countFurthest()
		w.player.Close()
		w.player = nil
	}
}

type Trace struct {
	First, Playing    bool
	Step, Steps       int
	Kind              string
	Err               error
	Done              bool
	Scene             time.Duration
	CamZ, CamX, CamY  float64
	Pull              float64
	Exiting           bool
	Mode              ui.DemoMode
	PausedBy          string
	Title             bool
	SceneN            int
	Waiting, Hint     bool
	Logo              ui.FirstWindowDrawn
	Out               time.Duration
	DemoScale         float32
	Shot              int
	Hand              image.Point
	HandShown         bool
	Area              image.Rectangle
	Unfocused         bool
	Press, Key, Began string
	Sound             []string
	SoundOff          bool
	EndOut            bool
}

func (w *Window) Trace() Trace {
	t := Trace{First: w.First}
	if w.First {
		t.Logo, t.Out = w.User.FirstWindowDrawn(), w.out
	}
	if p := w.player; p != nil {
		i, k := p.Keyframe()
		c, z := p.Camera()
		t.Playing, t.Step, t.Steps, t.Kind, t.Err, t.Done = true, i, p.Steps(), k.Name, p.Err(), p.Done()
		t.Scene = p.Time()
		t.CamZ, t.CamX, t.CamY = float64(z), float64(c.X), float64(c.Y)
		t.Pull, t.Exiting, t.Mode = p.Pull(), p.Leaving(), p.Mode()
		t.PausedBy = w.User.DemoPausedBy()
		t.Title = k.Title != ""
		_, t.SceneN = p.Scene()
		t.Waiting, t.Hint = p.Waiting(), p.Hint()
		t.DemoScale = p.DemoScale()
		t.Shot, t.Area = p.Shot(), p.Area()
		if h, ok := p.Hand(); ok {
			t.Hand, t.HandShown = h.Round(), true
		}
		t.Press, t.Key = p.Pressed()
		t.Unfocused = w.User.WindowOut()
		t.Began = p.Began()
		t.Sound, t.SoundOff = p.SoundCalls(), p.Muted()
		t.EndOut = p.EndOut()
	}
	return t
}

func (w *Window) GoOn(now time.Time) {
	if w.First && w.leaving.IsZero() {
		w.leaving = now
		_ = w.UserApp.Dispatch(now, core.SetFirstWindowUnanswered{On: false})
		if w.Prepare != nil {
			w.Prepare()
		}
	}
}

func (w *Window) startPlay(gtx layout.Context) {
	scale := gtx.Metric.PxPerDp
	size := image.Pt(int(float32(gtx.Constraints.Max.X)/scale), int(float32(gtx.Constraints.Max.Y)/scale))
	p, err := w.Play(size, scale, w.User, w.muted)
	if errors.Is(err, ErrNotReady) {
		w.wantPlay = true
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(notReadyAgain)})
		return
	}
	if err != nil {
		log.Printf("demo: couldn't start: %v", err)
		w.backToStart(gtx.Now)
		return
	}
	w.player = p
	_ = w.UserApp.Dispatch(gtx.Now, core.SetDemoUnfinished{On: true})
	_ = w.UserApp.Dispatch(gtx.Now, core.SetDemoPlaying{On: true, At: gtx.Now})
}

func (w *Window) handlePlay(now time.Time, act ui.DemoAction) {
	p := w.player
	switch act {
	case ui.DemoExit:
		p.Leave()
		w.exited = true
	case ui.DemoPause:
		p.Pause()
		w.count(func(u *reportpb.Usage) { u.Demo.Paused++ })
	case ui.DemoGoOn:
		p.GoOn()
	case ui.DemoTakeOver:
		p.TakeOver()
		w.count(func(u *reportpb.Usage) { u.Demo.TakenOver++ })
	case ui.DemoNext:
		p.Next()
		w.count(func(u *reportpb.Usage) { u.Demo.NextScene++ })
	case ui.DemoBack:
		p.Back()
		w.count(func(u *reportpb.Usage) { u.Demo.PreviousScene++ })
	case ui.DemoSound:
		w.ToggleSound(now)
		if p.Muted() {
			w.count(func(u *reportpb.Usage) { u.Demo.Sound.TurnedOff++ })
		} else {
			w.count(func(u *reportpb.Usage) { u.Demo.Sound.TurnedOn++ })
		}
	}
	if err := p.Err(); err != nil && !w.broke {
		log.Printf("demo: the run stopped: %v", err)
		p.Leave()
		w.broke = true
	}
	if !p.Gone() {
		return
	}
	switch {
	case w.broke:
	case w.exited:
		w.count(func(u *reportpb.Usage) { u.Demo.Ended.Exited++ })
	default:
		w.count(func(u *reportpb.Usage) { u.Demo.Ended.Finished++ })
	}
	w.countFurthest()
	w.exited, w.broke = false, false
	w.ended(now)
	p.Close()
	w.player = nil
	w.backToStart(now)
}

func (w *Window) ended(now time.Time) {
	if w.Analytics != nil && !w.since.IsZero() {
		w.Analytics.DemoEnded(now.Sub(w.since))
	}
	w.since = time.Time{}
}

func (w *Window) firstShown(now time.Time) {
	if w.watched || w.alone {
		return
	}
	w.count(func(u *reportpb.Usage) { u.Demo.FirstWindowShown++ })
	_ = w.UserApp.Dispatch(now, core.SetFirstWindowUnanswered{On: true})
}

func (w *Window) count(f func(*reportpb.Usage)) {
	w.Analytics.CountBy(analytics.You, f)
}

func (w *Window) countStart() {
	if w.muted {
		w.count(func(u *reportpb.Usage) { u.Demo.StartedMuted++ })
	}
	switch {
	case w.watched:
		w.count(func(u *reportpb.Usage) { u.Demo.Started.HelpMenu++ })
	case w.Again:
		w.count(func(u *reportpb.Usage) { u.Demo.Started.AgainAfterQuit++ })
	default:
		w.count(func(u *reportpb.Usage) { u.Demo.Started.FirstWindow++ })
	}
	w.watched, w.Again, w.furthest = false, false, 0
}

func (w *Window) countScene() {
	if w.player == nil {
		return
	}
	i, _ := w.player.Keyframe()
	w.furthest = max(w.furthest, i+1)
}

func (w *Window) countFurthest() {
	if w.furthest == 0 {
		return
	}
	n := uint32(w.furthest)
	w.count(func(u *reportpb.Usage) { u.Demo.FurthestScene = append(u.Demo.FurthestScene, n) })
	w.furthest = 0
}
