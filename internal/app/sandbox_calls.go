package app

import (
	"context"
	"io"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
)

type loggedEngine struct {
	eng   sandbox.Engine
	name  string
	store *perf.Store
	now   func() time.Time
}

func (a *App) dialEngine(endpoint, name string) (sandbox.Engine, error) {
	c, err := docker.Dial(endpoint)
	if err != nil {
		return nil, err
	}
	return a.logEngine(c, name), nil
}

func (a *App) logEngine(eng sandbox.Engine, name string) sandbox.Engine {
	return loggedEngine{eng: eng, name: name, store: a.perfStore(), now: a.now}
}

func (e loggedEngine) Unwrap() sandbox.Engine { return e.eng }

func (e loggedEngine) begin(ctx context.Context, call string) func(error) {
	return e.store.BeginEngineCallFor(call, e.name, perf.CallByOf(ctx), e.now)
}

const shortCallTimeout = 2 * time.Minute

func shortCall(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, shortCallTimeout)
}

func logged[T any](ctx context.Context, e loggedEngine, call string, f func() (T, error)) (T, error) {
	end := e.begin(ctx, call)
	v, err := f()
	end(err)
	return v, err
}

func (e loggedEngine) loggedErr(ctx context.Context, call string, f func() error) error {
	end := e.begin(ctx, call)
	err := f()
	end(err)
	return err
}

func (e loggedEngine) Endpoint() string { return e.eng.Endpoint() }

func (e loggedEngine) ImageExists(ctx context.Context, ref string) (bool, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "ImageExists", func() (bool, error) { return e.eng.ImageExists(ctx, ref) })
}

func (e loggedEngine) ImageConfig(ctx context.Context, ref string) (sandbox.ImageConfig, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "ImageConfig", func() (sandbox.ImageConfig, error) { return e.eng.ImageConfig(ctx, ref) })
}

func (e loggedEngine) Build(ctx context.Context, b sandbox.BuildRequest, progress func(string)) error {
	return e.loggedErr(ctx, "Build", func() error { return e.eng.Build(ctx, b, progress) })
}

func (e loggedEngine) Pull(ctx context.Context, ref, platform string, progress func(string)) error {
	return e.loggedErr(ctx, "Pull", func() error { return e.eng.Pull(ctx, ref, platform, progress) })
}

func (e loggedEngine) Tag(ctx context.Context, source, target string) error {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return e.loggedErr(ctx, "Tag", func() error { return e.eng.Tag(ctx, source, target) })
}

func (e loggedEngine) EnsureVolume(ctx context.Context, name string, labels map[string]string) (bool, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "EnsureVolume", func() (bool, error) { return e.eng.EnsureVolume(ctx, name, labels) })
}

func (e loggedEngine) HasVolume(ctx context.Context, name string) (bool, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "HasVolume", func() (bool, error) { return e.eng.HasVolume(ctx, name) })
}

func (e loggedEngine) ReadVolume(ctx context.Context, volume, image string) (io.ReadCloser, error) {
	return logged(ctx, e, "ReadVolume", func() (io.ReadCloser, error) { return e.eng.ReadVolume(ctx, volume, image) })
}

func (e loggedEngine) WriteVolume(ctx context.Context, volume, image string, archive io.Reader) error {
	return e.loggedErr(ctx, "WriteVolume", func() error { return e.eng.WriteVolume(ctx, volume, image, archive) })
}

func (e loggedEngine) RunOnce(ctx context.Context, r sandbox.OneShot) (int, string, error) {
	end := e.begin(ctx, "RunOnce")
	code, out, err := e.eng.RunOnce(ctx, r)
	end(err)
	return code, out, err
}

func (e loggedEngine) RunDetached(ctx context.Context, r sandbox.OneShot) (string, error) {
	return logged(ctx, e, "RunDetached", func() (string, error) { return e.eng.RunDetached(ctx, r) })
}

func (e loggedEngine) Create(ctx context.Context, name string, p sandbox.Plan, size sandbox.TermSize) (string, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "ContainerCreate", func() (string, error) { return e.eng.Create(ctx, name, p, size) })
}

func (e loggedEngine) Start(ctx context.Context, id string) error {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return e.loggedErr(ctx, "ContainerStart", func() error { return e.eng.Start(ctx, id) })
}

func (e loggedEngine) Inspect(ctx context.Context, id string) (sandbox.ContainerState, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "Inspect", func() (sandbox.ContainerState, error) { return e.eng.Inspect(ctx, id) })
}

func (e loggedEngine) Stop(ctx context.Context, id string, timeout time.Duration) error {
	return e.loggedErr(ctx, "Stop", func() error { return e.eng.Stop(ctx, id, timeout) })
}

func (e loggedEngine) Remove(ctx context.Context, id string) error {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return e.loggedErr(ctx, "Remove", func() error { return e.eng.Remove(ctx, id) })
}

func (e loggedEngine) List(ctx context.Context, labels map[string]string) ([]sandbox.Container, error) {
	ctx, cancel := shortCall(ctx)
	defer cancel()
	return logged(ctx, e, "List", func() ([]sandbox.Container, error) { return e.eng.List(ctx, labels) })
}

func (e loggedEngine) Exec(ctx context.Context, id, user string, cmd []string) (int, string, error) {
	end := e.begin(ctx, "Exec")
	code, out, err := e.eng.Exec(ctx, id, user, cmd)
	end(err)
	return code, out, err
}

func (e loggedEngine) ExecPipe(ctx context.Context, id, user string, cmd []string) (io.ReadWriteCloser, error) {
	return logged(ctx, e, "ExecPipe", func() (io.ReadWriteCloser, error) { return e.eng.ExecPipe(ctx, id, user, cmd) })
}

func (e loggedEngine) DiskUsage(ctx context.Context) (sandbox.Disk, error) {
	return logged(ctx, e, "DiskUsage", func() (sandbox.Disk, error) { return e.eng.DiskUsage(ctx) })
}

func (e loggedEngine) RemoveImage(ctx context.Context, ref string) error {
	return e.loggedErr(ctx, "RemoveImage", func() error { return e.eng.RemoveImage(ctx, ref) })
}

func (e loggedEngine) RemoveVolume(ctx context.Context, name string) error {
	return e.loggedErr(ctx, "RemoveVolume", func() error { return e.eng.RemoveVolume(ctx, name) })
}

func (e loggedEngine) DiskSummary(ctx context.Context) (sandbox.DiskSummary, error) {
	return logged(ctx, e, "DiskSummary", func() (sandbox.DiskSummary, error) { return e.eng.DiskSummary(ctx) })
}

func (e loggedEngine) Prune(ctx context.Context) (int64, error) {
	return logged(ctx, e, "Prune", func() (int64, error) { return e.eng.Prune(ctx) })
}

func (e loggedEngine) Memory(ctx context.Context, id string) (int64, error) {
	return logged(ctx, e, "Memory", func() (int64, error) { return e.eng.Memory(ctx, id) })
}

func (e loggedEngine) Wait(ctx context.Context, id string) (int, error) {
	return e.eng.Wait(ctx, id)
}

func (e loggedEngine) Logs(ctx context.Context, id string) (string, error) {
	return logged(ctx, e, "Logs", func() (string, error) { return e.eng.Logs(ctx, id) })
}

func (e loggedEngine) Monitor() (sandbox.Monitor, bool) {
	m, ok := sandbox.MonitorOf(e.eng)
	if !ok {
		return nil, false
	}
	return loggedMonitor{Monitor: m, e: e}, true
}

func (e loggedEngine) Lister() (sandbox.ProcessLister, bool) {
	l, ok := sandbox.ListerOf(e.eng)
	if !ok {
		return nil, false
	}
	return loggedLister{l: l, e: e}, true
}

type loggedMonitor struct {
	sandbox.Monitor
	e loggedEngine
}

func (m loggedMonitor) Top(ctx context.Context, id string) ([]sandbox.Proc, error) {
	return logged(ctx, m.e, "Top", func() ([]sandbox.Proc, error) { return m.Monitor.Top(ctx, id) })
}

func (m loggedMonitor) Ping(ctx context.Context) (time.Duration, error) {
	return logged(ctx, m.e, "Ping", func() (time.Duration, error) { return m.Monitor.Ping(ctx) })
}

type loggedLister struct {
	l sandbox.ProcessLister
	e loggedEngine
}

func (l loggedLister) Running(ctx context.Context, id string) ([]sandbox.RunningProc, error) {
	return logged(ctx, l.e, "Running", func() ([]sandbox.RunningProc, error) { return l.l.Running(ctx, id) })
}
