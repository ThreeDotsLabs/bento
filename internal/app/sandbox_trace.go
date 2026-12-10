package app

import (
	"context"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
)

func (a *App) perfStore() *perf.Store {
	if a.Perf == nil {
		return nil
	}
	return a.Perf.Store()
}

func (a *App) traceStart(s *sandboxStart) {
	s.trace = a.perfStore().StartTrace(perf.StartTrace{
		Pane: string(s.paneID), Space: s.sp.Name, Worktree: s.wt.Branch, Kind: s.kind,
	}, nil)
}

func (a *App) usual() *perf.Usual { return a.perfStore().Usual() }

func (a *App) usualOf(place string, op func(kind string) string, now time.Time) core.UsualOf {
	return usualOfIn(a.usual(), place, op, now)
}

func usualOfIn(u *perf.Usual, place string, op func(kind string) string, now time.Time) core.UsualOf {
	return func(kind string) (time.Duration, time.Duration) {
		return u.Typical(place, op(kind)), u.Forecast(place, op(kind), now)
	}
}

type boardKey struct{}

func withBoard(ctx context.Context, b *waitBoard) context.Context {
	if b == nil {
		return ctx
	}
	return context.WithValue(ctx, boardKey{}, b)
}

func boardIn(ctx context.Context) *waitBoard {
	b, _ := ctx.Value(boardKey{}).(*waitBoard)
	return b
}

type downloadLine struct {
	board *waitBoard
	what  string
	mu    sync.Mutex
	l     *waitLine
}

func (d *downloadLine) count(done, total int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.l == nil {
		d.l = d.board.line("download", "", d.what)
	}
	d.l.count(done, total, core.WaitBytes)
}

func (d *downloadLine) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.l.close()
}

func stepsOf(ctx context.Context, tr *perf.Tracer, board *waitBoard) context.Context {
	if tr == nil && board == nil {
		return ctx
	}
	return sandbox.WithSteps(ctx, func(name string) func(error) {
		endWait := board.begin(name, false)
		var end func(error)
		if tr != nil {
			end = tr.StepIn(tr.Open(), name)
		}
		return func(err error) {
			endWait()
			if end != nil {
				end(err)
			}
		}
	})
}

func (s *sandboxStart) step(name string) func(error) {
	s.at = name
	endWait := s.board.begin(name, true)
	end := s.trace.Step(name)
	return func(err error) {
		endWait()
		end(err)
	}
}

type tracedEngine struct {
	sandbox.Engine
}

func (e tracedEngine) Unwrap() sandbox.Engine { return e.Engine }

func timed[T any](ctx context.Context, name string, f func() (T, error)) (T, error) {
	end := sandbox.Step(ctx, name)
	v, err := f()
	end(err)
	return v, err
}

func (e tracedEngine) ImageExists(ctx context.Context, ref string) (bool, error) {
	return timed(ctx, "image exists?", func() (bool, error) { return e.Engine.ImageExists(ctx, ref) })
}

func (e tracedEngine) ImageConfig(ctx context.Context, ref string) (sandbox.ImageConfig, error) {
	return timed(ctx, "image config", func() (sandbox.ImageConfig, error) { return e.Engine.ImageConfig(ctx, ref) })
}

func (e tracedEngine) Build(ctx context.Context, b sandbox.BuildRequest, progress func(string)) error {
	_, err := timed(ctx, "build", func() (struct{}, error) { return struct{}{}, e.Engine.Build(ctx, b, progress) })
	return err
}

func (e tracedEngine) Pull(ctx context.Context, ref, platform string, progress func(string)) error {
	_, err := timed(ctx, "pull", func() (struct{}, error) { return struct{}{}, e.Engine.Pull(ctx, ref, platform, progress) })
	return err
}

func (e tracedEngine) Tag(ctx context.Context, source, target string) error {
	_, err := timed(ctx, "tag", func() (struct{}, error) { return struct{}{}, e.Engine.Tag(ctx, source, target) })
	return err
}

func (e tracedEngine) EnsureVolume(ctx context.Context, name string, labels map[string]string) (bool, error) {
	return timed(ctx, "volume", func() (bool, error) { return e.Engine.EnsureVolume(ctx, name, labels) })
}

func (e tracedEngine) RunOnce(ctx context.Context, r sandbox.OneShot) (int, string, error) {
	end := sandbox.Step(ctx, "one-shot container")
	code, out, err := e.Engine.RunOnce(ctx, r)
	end(err)
	return code, out, err
}

func (e tracedEngine) Create(ctx context.Context, name string, p sandbox.Plan, size sandbox.TermSize) (string, error) {
	return timed(ctx, "create", func() (string, error) { return e.Engine.Create(ctx, name, p, size) })
}

type startWaits struct {
	mu     sync.Mutex
	byPane map[core.ID]*startWait
}

type startWait struct {
	trace   *perf.Tracer
	running func(error)
	agent   bool
	opening string
	hooked  bool
}

func openingStep(kind string, resume bool) string {
	if kind != sandbox.KindAgent {
		return ""
	}
	return openingName(resume)
}

func (a *App) awaitBoot(s *sandboxStart) {
	if s.trace == nil {
		return
	}
	w := &startWait{trace: s.trace, agent: s.kind == sandbox.KindAgent, running: s.trace.Step("Container starting"), opening: openingStep(s.kind, s.resume)}
	a.perf.waits.mu.Lock()
	if a.perf.waits.byPane == nil {
		a.perf.waits.byPane = map[core.ID]*startWait{}
	}
	a.perf.waits.byPane[s.paneID] = w
	a.perf.waits.mu.Unlock()
}

func (a *App) bootRequested(pane core.ID) func(error) {
	a.perf.waits.mu.Lock()
	w := a.perf.waits.byPane[pane]
	var running func(error)
	if w != nil {
		running, w.running = w.running, func(error) {}
	}
	a.perf.waits.mu.Unlock()
	if w == nil {
		return func(error) {}
	}
	running(nil)
	a.post(func() { now := a.now(); a.setTailWait(now, pane, core.StepWait{Ended: now}) })
	return w.trace.Step("Boot and firewall")
}

func (a *App) bootServed(pane core.ID, err error) {
	a.perf.waits.mu.Lock()
	w := a.perf.waits.byPane[pane]
	finish := w != nil && (!w.agent || err != nil)
	if finish {
		delete(a.perf.waits.byPane, pane)
	} else if w != nil {
		w.running = w.trace.Step("Setup and Claude Code starting")
	}
	a.perf.waits.mu.Unlock()
	if finish {
		w.trace.Finish(err)
	}
}

func (a *App) firstHook(pane core.ID) {
	a.perf.waits.mu.Lock()
	w := a.perf.waits.byPane[pane]
	if w != nil && w.opening != "" {
		if !w.hooked {
			w.hooked = true
			end := w.running
			w.running = w.trace.Step(w.opening)
			a.perf.waits.mu.Unlock()
			end(nil)
			return
		}
		a.perf.waits.mu.Unlock()
		return
	}
	delete(a.perf.waits.byPane, pane)
	a.perf.waits.mu.Unlock()
	if w == nil {
		return
	}
	w.trace.Finish(nil)
}

func (a *App) startDrawn(pane core.ID) {
	a.perf.waits.mu.Lock()
	w := a.perf.waits.byPane[pane]
	if w == nil || w.opening == "" {
		a.perf.waits.mu.Unlock()
		return
	}
	delete(a.perf.waits.byPane, pane)
	a.perf.waits.mu.Unlock()
	w.trace.Finish(nil)
}

func (a *App) awaitFirstHook(s *sandboxStart) {
	if s.trace == nil {
		return
	}
	name := "Claude Code starting"
	if s.kind != sandbox.KindAgent {
		name = "Starting"
	}
	w := &startWait{trace: s.trace, agent: true, running: s.trace.Step(name), opening: openingStep(s.kind, s.resume)}
	a.perf.waits.mu.Lock()
	if a.perf.waits.byPane == nil {
		a.perf.waits.byPane = map[core.ID]*startWait{}
	}
	a.perf.waits.byPane[s.paneID] = w
	a.perf.waits.mu.Unlock()
}

func (a *App) abandonStart(pane core.ID, why string) {
	a.perf.waits.mu.Lock()
	w := a.perf.waits.byPane[pane]
	delete(a.perf.waits.byPane, pane)
	a.perf.waits.mu.Unlock()
	if w == nil {
		return
	}
	if why == "" {
		w.trace.Finish(nil)
		return
	}
	w.trace.Finish(errorString(why))
}

type errorString string

func (e errorString) Error() string { return string(e) }

func engineName(e detect.Engine) string {
	if e.Version == "" {
		return e.Name
	}
	return e.Name + " " + e.Version
}
