package app

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

type remEnvRun struct {
	a      *App
	pane   core.ID
	remEnv core.RemEnv
	board  *waitBoard
	trace  *perf.Tracer
	shell  bool
	resume bool
	gen    int

	mu     sync.Mutex
	endTop func(error)
	done   bool
	at     string
	waits  []stepWaits
	posted bool
}

type stepWaits struct {
	step  string
	waits []core.StepWait
}

func (a *App) newRemEnvRun(paneID core.ID, h core.RemEnv, space, branch, kind string, resume bool) *remEnvRun {
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = st.Starts()
	}
	r := &remEnvRun{a: a, pane: paneID, remEnv: h, shell: kind == sandbox.KindShell, resume: resume, gen: a.stopGen[paneID], endTop: func(error) {}}
	r.trace = a.perfStore().StartTrace(perf.StartTrace{
		Pane: string(paneID), Space: space, Worktree: branch, Kind: kind, Place: string(h.ID), Engine: h.Name,
	}, nil)
	r.board = newPlaceBoard(a.now, string(h.ID), starts, a.usual(), r.queueWaits)
	r.board.setRemEnvEngine(h.Name, startsIn(starts, string(h.ID)))
	return r
}

func (r *remEnvRun) queueWaits(step string, waits []core.StepWait) {
	r.mu.Lock()
	if i := slices.IndexFunc(r.waits, func(w stepWaits) bool { return w.step == step }); i >= 0 {
		r.waits[i].waits = waits
	} else {
		r.waits = append(r.waits, stepWaits{step, waits})
	}
	posted := r.posted
	r.posted = true
	r.mu.Unlock()
	if !posted {
		r.a.post(r.putWaits)
	}
}

func (r *remEnvRun) putWaits() {
	r.mu.Lock()
	waits := r.waits
	r.waits, r.posted = nil, false
	r.mu.Unlock()
	if left := r.a.putRemEnvWaits(r.pane, r.shell, waits); len(left) > 0 {
		r.mu.Lock()
		r.waits = append(left, r.waits...)
		r.mu.Unlock()
	}
}

func (r *remEnvRun) putLeftWaits() {
	r.mu.Lock()
	left := len(r.waits) > 0 && !r.posted
	r.mu.Unlock()
	if left {
		r.putWaits()
	}
}

func (a *App) putRemEnvWaits(paneID core.ID, shell bool, waits []stepWaits) []stepWaits {
	put := func(steps []core.StartStep) (left []stepWaits) {
		for _, w := range waits {
			if !slices.ContainsFunc(steps, func(s core.StartStep) bool { return s.Name == w.step }) {
				left = append(left, w)
				continue
			}
			putWaits(steps, w.step, w.waits)
		}
		return left
	}
	if shell {
		_, _, p, ok := a.State.Pane(paneID)
		if !ok || p.Sandbox.Phase != core.PhasePreparing {
			return nil
		}
		ps := p.Sandbox
		ps.Steps = slices.Clone(ps.Steps)
		left := put(ps.Steps)
		if len(left) < len(waits) {
			a.apply(a.now(), core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
		}
		return left
	}
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return nil
	}
	st.Steps = slices.Clone(st.Steps)
	left := put(st.Steps)
	if len(left) < len(waits) {
		a.setStart(a.now(), paneID, st)
	}
	return left
}

func (r *remEnvRun) enter(name, detail string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	end, prev := r.endTop, r.at
	r.endTop, r.at = func(error) {}, name
	r.mu.Unlock()
	end(nil)
	a, pane := r.a, r.pane
	if r.shell {
		a.post(func() { a.shellStep(pane, name, detail); r.putLeftWaits() })
	} else {
		a.post(func() { a.remEnvEnter(a.now(), pane, prev, name, detail); r.putLeftWaits() })
	}
	r.board.enterPane(name)
	endWait := r.board.begin(name, true)
	endStep := r.trace.Step(name)
	r.mu.Lock()
	r.endTop = func(err error) { endWait(); endStep(err) }
	r.mu.Unlock()
}

func (r *remEnvRun) call(name, what string) func(error) {
	if r == nil {
		return func(error) {}
	}
	return timedRemEnvAPI{r: r}.call(name, what)
}

func (r *remEnvRun) line(key, who, what string) *waitLine {
	if r == nil {
		return nil
	}
	return r.board.line(key, who, what)
}

func (r *remEnvRun) says(step, detail string) {
	if r == nil || r.a == nil {
		return
	}
	a, pane, shell := r.a, r.pane, r.shell
	a.post(func() { a.remEnvStepSays(pane, shell, step, detail) })
}

func (a *App) remEnvStepSays(paneID core.ID, shell bool, step, detail string) {
	if shell {
		_, _, p, ok := a.State.Pane(paneID)
		if !ok || p.Sandbox.Phase != core.PhasePreparing {
			return
		}
		ps := p.Sandbox
		ps.Steps = slices.Clone(ps.Steps)
		stepDetail(&ps, step, detail)
		a.apply(a.now(), core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
		return
	}
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].Name == step {
			st.Steps[i].Detail = detail
		}
	}
	a.setStart(a.now(), paneID, st)
}

func runOf(api remenv.API) *remEnvRun {
	if t, ok := api.(timedRemEnvAPI); ok {
		return t.r
	}
	return nil
}

func (r *remEnvRun) boardOf() *waitBoard {
	if r == nil {
		return nil
	}
	return r.board
}

func (r *remEnvRun) download(program, version string) *downloadLine {
	var b *waitBoard
	if r != nil {
		b = r.board
	}
	return &downloadLine{board: b, what: "This Mac is downloading " + program + " " + version + " for Linux"}
}

func (r *remEnvRun) sending(program, version string) *waitLine {
	if r == nil {
		return nil
	}
	return r.line("send "+program, "ssh", "This Mac is sending "+program+" "+version+" to "+r.remEnv.Name+" over ssh")
}

func sent(l *waitLine) func(remenv.Sent) {
	return func(s remenv.Sent) { l.count(s.Sent, s.Total, core.WaitBytes) }
}

func (r *remEnvRun) started() {
	if r == nil {
		return
	}
	r.mu.Lock()
	end := r.endTop
	r.endTop, r.done = func(error) {}, true
	r.mu.Unlock()
	end(nil)
	if !r.shell && r.a != nil {
		a, pane, gen := r.a, r.pane, r.gen
		a.post(func() {
			if a.stopGen[pane] != gen {
				return
			}
			if _, _, p, ok := a.State.Pane(pane); ok && p.StartError != "" {
				a.apply(a.now(), core.SetPaneStart{PaneID: pane, At: a.now(), Attach: p.StartErrorAttach})
			}
		})
	}
	if r.trace == nil {
		return
	}
	if r.shell {
		r.trace.Finish(nil)
		return
	}
	w := &startWait{trace: r.trace, agent: true, running: r.trace.Step(core.StepClaudeStarting), opening: openingName(r.resume)}
	a := r.a
	a.perf.waits.mu.Lock()
	if a.perf.waits.byPane == nil {
		a.perf.waits.byPane = map[core.ID]*startWait{}
	}
	a.perf.waits.byPane[r.pane] = w
	a.perf.waits.mu.Unlock()
}

func (r *remEnvRun) failed(err error) {
	if r == nil || err == nil {
		return
	}
	r.mu.Lock()
	end, done := r.endTop, r.done
	r.endTop, r.done = func(error) {}, true
	r.mu.Unlock()
	if done {
		return
	}
	end(err)
	r.trace.Finish(errorString(err.Error()))
}

func (r *remEnvRun) api(api remenv.API) remenv.API {
	if r == nil || api == nil {
		return api
	}
	if t, ok := api.(timedRemEnvAPI); ok {
		api = t.API
	}
	return timedRemEnvAPI{API: api, r: r}
}

func rawAPI(api remenv.API) remenv.API {
	if t, ok := api.(timedRemEnvAPI); ok {
		return t.API
	}
	return api
}

type timedRemEnvAPI struct {
	remenv.API
	r *remEnvRun
}

func (t timedRemEnvAPI) call(name, what string) func(error) {
	l := t.r.board.line(name, t.r.remEnv.Name, t.r.remEnv.Name+" is "+what)
	end := t.r.trace.StepIn(t.r.trace.Open(), name)
	return func(err error) {
		l.close()
		end(err)
	}
}

func timedCall[T any](t timedRemEnvAPI, name, what string, f func() (T, error)) (T, error) {
	end := t.call(name, what)
	v, err := f()
	end(err)
	return v, err
}

func (t timedRemEnvAPI) Hello(ctx context.Context) (remenv.Hello, error) {
	return timedCall(t, "hello", "answering bento's hello", func() (remenv.Hello, error) { return t.API.Hello(ctx) })
}

func (t timedRemEnvAPI) AgentConfig(ctx context.Context, name string) (string, error) {
	return timedCall(t, "config folder", "preparing the agent's config folder", func() (string, error) { return t.API.AgentConfig(ctx, name) })
}

func (t timedRemEnvAPI) AgentConfigs(ctx context.Context) ([]string, error) {
	return timedCall(t, "config folder", "listing its agents' folders", func() ([]string, error) { return t.API.AgentConfigs(ctx) })
}

func (t timedRemEnvAPI) ResizeTerminal(ctx context.Context, id string, cols, rows int) (bool, error) {
	return timedCall(t, "kept agent", "looking for the agent it kept", func() (bool, error) { return t.API.ResizeTerminal(ctx, id, cols, rows) })
}

func (t timedRemEnvAPI) HasClaude(ctx context.Context, version, sum string) (bool, error) {
	return timedCall(t, "has claude", "checking it has Claude Code "+version, func() (bool, error) { return t.API.HasClaude(ctx, version, sum) })
}

func (t timedRemEnvAPI) HasOpencode(ctx context.Context, version, sum string) (bool, error) {
	return timedCall(t, "has opencode", "checking it has OpenCode "+version, func() (bool, error) { return t.API.HasOpencode(ctx, version, sum) })
}

func (t timedRemEnvAPI) ReadFile(ctx context.Context, p string) ([]byte, error) {
	return timedCall(t, "read", "reading "+path.Base(p), func() ([]byte, error) { return t.API.ReadFile(ctx, p) })
}

func (t timedRemEnvAPI) StatFile(ctx context.Context, p string, lstat bool) (remenv.FileInfo, error) {
	return timedCall(t, "stat", "looking at "+path.Base(p), func() (remenv.FileInfo, error) { return t.API.StatFile(ctx, p, lstat) })
}

func (t timedRemEnvAPI) ListDir(ctx context.Context, p string) ([]remenv.FileInfo, error) {
	return timedCall(t, "list", "listing "+path.Base(p), func() ([]remenv.FileInfo, error) { return t.API.ListDir(ctx, p) })
}

func (t timedRemEnvAPI) WriteFile(ctx context.Context, p string, data []byte, mode fs.FileMode) error {
	_, err := timedCall(t, "write", "writing "+path.Base(p), func() (struct{}, error) { return struct{}{}, t.API.WriteFile(ctx, p, data, mode) })
	return err
}

func (t timedRemEnvAPI) MakeDir(ctx context.Context, p string) error {
	_, err := timedCall(t, "mkdir", "making the folder "+path.Base(p), func() (struct{}, error) { return struct{}{}, t.API.MakeDir(ctx, p) })
	return err
}

func (t timedRemEnvAPI) RemoveFile(ctx context.Context, p string, all bool) error {
	_, err := timedCall(t, "remove", "removing "+path.Base(p), func() (struct{}, error) { return struct{}{}, t.API.RemoveFile(ctx, p, all) })
	return err
}

func (t timedRemEnvAPI) PutKey(ctx context.Context, k remenv.RemEnvKey) error {
	_, err := timedCall(t, "key", "taking the account's key", func() (struct{}, error) { return struct{}{}, t.API.PutKey(ctx, k) })
	return err
}

func (t timedRemEnvAPI) PrepareImage(ctx context.Context, tag, dockerfile string, docker remenv.DockerAnswer, progress func(remenv.Progress)) error {
	what := "building the space's packages"
	if tag == image.Tag() {
		what = "building bento's image"
		if building := t.r.a.setupBuildsImage(t.r.remEnv.ID); building != nil {
			progress(remenv.Progress{Step: "image", Text: setupBuildingImage})
			select {
			case <-building:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	counted := func(p remenv.Progress) {
		if done, total, ok := buildCount(p.Text); ok {
			t.r.board.buildAt(done, total)
		}
		progress(p)
	}
	_, err := timedCall(t, "image "+what, what, func() (struct{}, error) {
		return struct{}{}, t.API.PrepareImage(ctx, tag, dockerfile, docker, counted)
	})
	return err
}

const toolsFirstUse = "tools: first use"

func (t timedRemEnvAPI) InstallTools(ctx context.Context, req remenv.ToolsInstall, progress func(remenv.Progress)) error {
	name := t.r.remEnv.Name
	top := t.r.trace.Open()
	l := t.r.board.line("tools", name, name+" is checking it has the space's tools")
	end := t.r.trace.StepIn(top, "tools")
	installs := false
	err := t.API.InstallTools(ctx, req, func(p remenv.Progress) {
		if w, ok := strings.CutPrefix(p.Text, "installing "); ok && w != "" && !installs {
			installs = true
			l.close()
			end(nil)
			l = t.r.board.line(toolsFirstUse, "", name+" is installing the space's tools")
			end = t.r.trace.StepIn(top, toolsFirstUse)
		}
		progress(p)
	})
	l.close()
	end(err)
	return err
}

func (t timedRemEnvAPI) PutToolFile(ctx context.Context, tool, version, sum string, file io.Reader, size int64) error {
	l := t.r.line("send "+tool, "ssh", "This Mac is sending "+tool+" "+version+" to "+t.r.remEnv.Name+" over ssh")
	end := t.r.trace.StepIn(t.r.trace.Open(), "send tool")
	err := t.API.PutToolFile(ctx, tool, version, sum, &sentReader{r: file, each: func(n int64) { l.count(n, size, core.WaitBytes) }}, size)
	l.close()
	end(err)
	return err
}

type sentReader struct {
	r    io.Reader
	n    int64
	each func(n int64)
}

func (c *sentReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	c.each(c.n)
	return n, err
}

func (r *remEnvRun) sendRetrying(ctx context.Context, l *waitLine, send func() error) error {
	for {
		err := send()
		if err == nil || ctx.Err() != nil || r == nil || r.answers(ctx) {
			return err
		}
		down, wait := r.a.now(), startWaitFirst
		for {
			l.down(r.remEnv.Name, down, r.a.now().Add(wait))
			select {
			case <-ctx.Done():
				return err
			case <-time.After(wait):
			}
			if r.answers(ctx) {
				break
			}
			wait = min(wait*2, startWaitMost)
		}
		l.down("", time.Time{}, time.Time{})
	}
}

func (r *remEnvRun) answers(ctx context.Context) bool {
	api, _, release, err := r.a.remEnvAPIFresh(ctx, r.remEnv)
	if err != nil {
		return false
	}
	release()
	return api != nil
}

func (a *App) shellStep(paneID core.ID, name, detail string) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.Sandbox.Phase != core.PhasePreparing {
		return
	}
	ps := p.Sandbox
	ps.Steps = slices.Clone(ps.Steps)
	enterStep(&ps, name, a.now())
	if detail != "" {
		stepDetail(&ps, name, detail)
	}
	a.apply(a.now(), core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
}

func (a *App) remEnvEnter(now time.Time, paneID core.ID, prev, name, detail string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	planned := false
	for i := range st.Steps {
		s := &st.Steps[i]
		switch {
		case s.Name == prev && s.State == core.StepNow:
			s.State, s.Took = core.StepDone, now.Sub(s.Began)
		case s.Name == name && s.State == core.StepTodo && !planned:
			s.State, s.Began, s.Detail = core.StepNow, now, detail
			planned = true
		}
	}
	if !planned {
		st.Steps = append(st.Steps, core.StartStep{Name: name, State: core.StepNow, Began: now, Detail: detail})
	}
	st.Running = nil
	a.setStart(now, paneID, st)
	if t := a.starts[paneID]; t != nil {
		t.next = now
	}
}

func spaceNameOf(sp *core.Space) string {
	if sp == nil {
		return ""
	}
	return sp.Name
}

func (a *App) sendRemEnvClaude(ctx context.Context, run *remEnvRun, link remenv.Link, h core.RemEnv, version, program, sum string, screen io.Writer) (int64, error) {
	data, err := a.Files.ReadFile(program)
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(screen, "Sending Claude Code %s to %s (%s), checked there…\r\n", version, h.Name, remenv.MB(int64(len(data))))
	l := run.sending("Claude Code", version)
	defer l.close()
	return int64(len(data)), run.sendRetrying(ctx, l, func() error {
		return link.PutClaude(ctx, h.Name, h.Target, version, data, sum, sent(l))
	})
}
