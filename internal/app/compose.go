package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

const (
	ComposePoll        = 2 * time.Second
	ComposeBusyPoll    = 700 * time.Millisecond
	ComposeFind        = 5 * time.Second
	ComposeLooked      = 3 * time.Second
	composeNoticeLines = 6
)

type composeOp struct {
	op       compose.Op
	mu       sync.Mutex
	progress string
	woke     time.Time
}

func (o *composeOp) line() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.progress
}

type composeWT struct {
	asked                time.Time
	reading, again, find bool
	readAt, foundAt      time.Time
	version              uint64
	candidates           []string
	searched             bool

	loaded, listed bool
	err            string
	files          []compose.File
	profiles       map[string][]string
	hidden         map[string]string
	containers     map[string][]compose.Container
	ops            map[string]*composeOp
}

type composeCache struct {
	now  time.Time
	byWT map[core.ID]*composeWT
}

func (c *composeCache) wt(id core.ID) *composeWT {
	if c.byWT == nil {
		c.byWT = map[core.ID]*composeWT{}
	}
	e, ok := c.byWT[id]
	if !ok {
		e = &composeWT{ops: map[string]*composeOp{}}
		c.byWT[id] = e
	}
	return e
}

func (c *composeCache) clock() time.Time {
	if c.now.IsZero() {
		return time.Now()
	}
	return c.now
}

func opKey(file, service string) string { return file + "\x00" + service }

func (a *App) Compose(wtID core.ID) compose.View {
	e := a.compose.wt(wtID)
	e.asked = a.compose.clock()
	if !e.loaded && !e.reading {
		a.readCompose(wtID)
	}
	v := compose.View{Loaded: e.loaded, Listed: e.listed, Err: e.err}
	for _, f := range e.files {
		if _, ok := e.hidden[f.Path]; ok {
			v.Hidden++
			continue
		}
		st := compose.Stack{File: f, Profiles: e.profiles[f.Path], Containers: e.containers[f.Path]}
		for key, op := range e.ops {
			file, service, _ := strings.Cut(key, "\x00")
			switch {
			case file != f.Path:
			case service == "":
				st.Op, st.Progress = op.op, op.line()
			default:
				if st.ServiceOps == nil {
					st.ServiceOps = map[string]compose.Op{}
				}
				st.ServiceOps[service] = op.op
			}
		}
		v.Stacks = append(v.Stacks, st)
	}
	return v
}

func (a *App) readCompose(wtID core.ID) {
	e := a.compose.wt(wtID)
	if e.reading {
		e.again = true
		return
	}
	sp, _, ok := a.worktreeOf(wtID)
	root, found := a.worktreeDir(wtID)
	if !ok || !found {
		delete(a.compose.byWT, wtID)
		return
	}
	paths, version, listed := a.FileList(wtID)
	if !listed {
		return
	}
	now := a.compose.clock()
	search := !e.searched || version != e.version
	find := search || e.find || now.Sub(e.foundAt) >= ComposeFind
	candidates, files := e.candidates, e.files
	config := expandPath(a.Files, sp.Path)
	docker := a.Docker
	if env, ok := a.shellEnv.known(); ok {
		docker.Environ = env
	} else {
		a.warmShellEnv(a.refreshLookedCompose)
	}
	e.reading, e.find = true, false
	a.background(func() {
		if search {
			candidates = compose.Candidates(paths)
		}
		if find {
			files = compose.Find(a.Files, root, candidates)
		}
		var profiles map[string][]string
		hidden := map[string]string{}
		if cfg, err := spaceconfig.Load(a.Files, config); err == nil {
			profiles = cfg.Compose.Profiles
			for _, f := range files {
				if by, ok := cfg.Compose.HiddenBy(f.Path); ok {
					hidden[f.Path] = by
				}
			}
		}
		var cs []compose.Container
		var listErr error
		if len(files) > 0 {
			cs, listErr = docker.List(context.Background())
		}
		byFile := map[string][]compose.Container{}
		for _, f := range files {
			byFile[f.Path] = compose.Of(a.Files, cs, root, f)
		}
		a.post(func() {
			e := a.compose.wt(wtID)
			now := a.compose.clock()
			e.reading, e.loaded, e.readAt = false, true, now
			if search {
				e.searched, e.version, e.candidates = true, version, candidates
			}
			if find {
				e.files, e.foundAt = files, now
			}
			e.profiles, e.hidden = profiles, hidden
			switch msg, down := compose.NotRunning(listErr); {
			case listErr == nil:
				e.err, e.listed, e.containers = "", true, byFile
			case down:
				e.err, e.listed, e.containers = msg, true, nil
			default:
				e.err = firstLine(listErr.Error())
			}
			if e.again {
				e.again = false
				a.readCompose(wtID)
			}
		})
	})
}

func (e *composeWT) looked(now time.Time) bool {
	return !e.asked.IsZero() && now.Sub(e.asked) < ComposeLooked
}

func (e *composeWT) due() time.Time {
	if len(e.ops) > 0 {
		return e.readAt.Add(ComposeBusyPoll)
	}
	return e.readAt.Add(ComposePoll)
}

func (a *App) tickCompose(now time.Time) {
	a.compose.now = now
	if !a.windowFocused {
		return
	}
	for id, e := range a.compose.byWT {
		if !e.looked(now) || e.reading {
			continue
		}
		if !e.loaded || !now.Before(e.due()) {
			a.readCompose(id)
		}
	}
}

func (a *App) nextComposeWake() (t time.Time, ok bool) {
	if !a.windowFocused {
		return time.Time{}, false
	}
	now := a.compose.clock()
	for _, e := range a.compose.byWT {
		if !e.looked(now) || e.reading {
			continue
		}
		w := e.due()
		if !e.loaded {
			w = now.Add(ComposeBusyPoll)
		}
		if !ok || w.Before(t) {
			t, ok = w, true
		}
	}
	return t, ok
}

func (a *App) refreshLookedCompose() {
	now := a.compose.clock()
	for id, e := range a.compose.byWT {
		if e.looked(now) {
			a.readCompose(id)
		}
	}
}

func (a *App) composeAction(now time.Time, ev core.ComposeRequested) {
	root, ok := a.worktreeDir(ev.WorktreeID)
	sp, _, found := a.worktreeOf(ev.WorktreeID)
	if !ok || !found {
		return
	}
	e := a.compose.wt(ev.WorktreeID)
	op := compose.Op(ev.Op)
	i := slices.IndexFunc(e.files, func(f compose.File) bool { return f.Path == ev.File })
	if i < 0 || !slices.Contains(compose.Ops, op) {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not a compose file of this worktree", Body: ev.File}})
		return
	}
	file := e.files[i]
	key := opKey(ev.File, ev.Service)
	if running, ok := e.ops[key]; ok && (op != compose.OpKill || running.op == compose.OpKill) {
		return
	}
	run := &composeOp{op: op}
	e.ops[key] = run
	config := expandPath(a.Files, sp.Path)
	docker := a.Docker
	a.background(func() {
		docker.Environ = a.userShellEnv()
		var profiles []string
		if op == compose.OpUp {
			if cfg, err := spaceconfig.Load(a.Files, config); err == nil {
				profiles = cfg.Compose.Profiles[file.Path]
			}
		}
		err := docker.Run(context.Background(), root, compose.Args(root, file, op, ev.Service, profiles), func(line string) {
			run.mu.Lock()
			run.progress = line
			wake := a.now().Sub(run.woke) > 100*time.Millisecond
			if wake {
				run.woke = a.now()
			}
			run.mu.Unlock()
			if wake && a.OnOutput != nil {
				a.OnOutput()
			}
		})
		a.post(func() {
			e := a.compose.wt(ev.WorktreeID)
			current := e.ops[key] == run
			if current {
				delete(e.ops, key)
			}
			now := a.compose.clock()
			switch {
			case err != nil && current:
				a.apply(now, core.AddNotice{Notice: composeFailure(ev, file, err)})
			case err == nil && (op == compose.OpUp || op == compose.OpStart || op == compose.OpRestart):
				a.followLogsAgain(ev.WorktreeID, file.Path, ev.Service)
			}
			a.readCompose(ev.WorktreeID)
		})
	})
	a.readCompose(ev.WorktreeID)
}

func composeFailure(ev core.ComposeRequested, file compose.File, err error) core.Notice {
	what := file.Path
	if ev.Service != "" {
		what = ev.Service + " · " + file.Path
	}
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	if len(lines) > composeNoticeLines {
		lines = lines[len(lines)-composeNoticeLines:]
	}
	for i, l := range lines {
		if len(l) > 200 {
			lines[i] = l[:197] + "…"
		}
	}
	return core.Notice{
		Title:      fmt.Sprintf("docker compose %s failed", ev.Op),
		Body:       what + "\n" + strings.Join(lines, "\n"),
		WorktreeID: ev.WorktreeID,
		Retry:      core.ComposeAction{WorktreeID: ev.WorktreeID, File: ev.File, Service: ev.Service, Op: ev.Op},
	}
}

func (a *App) restartLogs(paneID core.ID) {
	if s, ok := a.sessions[paneID]; ok {
		_ = s.term.Close()
		delete(a.sessions, paneID)
		if a.OnOutput != nil {
			a.OnOutput()
		}
	}
}

func (a *App) followLogsAgain(wtID core.ID, file, service string) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			if p.Kind != core.PaneLogs || p.Compose != file || service != "" && p.Service != "" && p.Service != service {
				continue
			}
			if s, ok := a.sessions[p.ID]; ok && s.exited {
				_ = s.term.Close()
				delete(a.sessions, p.ID)
				if a.OnOutput != nil {
					a.OnOutput()
				}
			}
		}
	}
}

func (a *App) setComposeProfiles(now time.Time, ev core.ComposeProfilesRequested) {
	e := a.compose.wt(ev.WorktreeID)
	if e.profiles == nil {
		e.profiles = map[string][]string{}
	} else {
		e.profiles = cloneProfiles(e.profiles)
	}
	if len(ev.Profiles) == 0 {
		delete(e.profiles, ev.File)
	} else {
		e.profiles[ev.File] = ev.Profiles
	}
	config := expandPath(a.Files, ev.Path)
	a.background(func() {
		err := spaceconfig.SetComposeProfiles(a.Files, config, ev.File, ev.Profiles)
		a.post(func() {
			if err != nil {
				a.apply(a.compose.clock(), core.AddNotice{Notice: core.Notice{Title: "Could not save the compose profiles", Body: err.Error(), SpacePath: ev.Path}})
			}
			a.readCompose(ev.WorktreeID)
		})
	})
}

func (a *App) setComposeHidden(now time.Time, ev core.ComposeHiddenRequested) {
	e := a.compose.wt(ev.WorktreeID)
	e.hidden = maps.Clone(e.hidden)
	if e.hidden == nil {
		e.hidden = map[string]string{}
	}
	if ev.Hidden {
		e.hidden[ev.File] = ev.File
	} else {
		delete(e.hidden, ev.File)
	}
	config := expandPath(a.Files, ev.Path)
	a.background(func() {
		err := spaceconfig.SetComposeHidden(a.Files, config, ev.File, ev.Hidden)
		a.post(func() {
			if err != nil {
				a.apply(a.compose.clock(), core.AddNotice{Notice: core.Notice{Title: "Could not save the hidden compose files", Body: err.Error(), SpacePath: ev.Path}})
			}
			a.readCompose(ev.WorktreeID)
		})
	})
}

func cloneProfiles(m map[string][]string) map[string][]string {
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (a *App) logsCommand(root string, p core.Pane) string {
	return a.Docker.ShellLine(compose.LogsArgs(root, compose.File{Path: p.Compose, Override: a.composeOverride(p)}, p.Service))
}

func (a *App) composeOverride(p core.Pane) string {
	if _, wt, _, ok := a.State.Pane(p.ID); ok {
		for _, f := range a.compose.wt(wt.ID).files {
			if f.Path == p.Compose {
				return f.Override
			}
		}
	}
	return ""
}
