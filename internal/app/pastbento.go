package app

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/junegunn/go-shellwords"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
)

const pastBentoAfter = time.Second

type typedWatch struct {
	program string
	argv0   string
	line    string
	at      time.Time
	dir     string
	fired   bool
	pid     int
}

func (a *App) watchTyped(now time.Time, id core.ID, s *session, line string) {
	s.typed = nil
	program, argv0, ok := typedProgram(line)
	if !ok || a.hooks == nil || a.State.Settings.TypedAgentsPlain {
		return
	}
	_, _, p, found := a.State.Pane(id)
	if !found || p.Kind != core.PaneShell || p.InSandbox || p.AgentID != "" {
		return
	}
	dir := cmp.Or(s.cwd, p.Cwd)
	if dir == "" {
		_, wt, _, _ := a.State.Pane(id)
		dir = wt.Path
	}
	s.typed = &typedWatch{program: program, argv0: argv0, line: line, at: now, dir: dir}
}

func (a *App) watchForeground(now time.Time, id core.ID, s *session, argv []string, pid int) {
	program, ok := "", false
	if len(argv) > 0 {
		program = filepath.Base(argv[0])
		ok = slices.Contains(agent.TypedAgents, program) && agent.TypedSession(program, argv[1:])
	}
	if ok && s.fg != nil && s.fg.pid == pid {
		return
	}
	if old := s.fg; old != nil && old.fired {
		if _, _, p, found := a.State.Pane(id); found && p.PastBento != nil && p.PastBento.PID == old.pid && p.Cmd == nil {
			a.apply(now, core.DismissPastBento{PaneID: id})
		}
	}
	s.fg = nil
	if !ok || a.hooks == nil || a.State.Settings.TypedAgentsPlain {
		return
	}
	_, wt, p, found := a.State.Pane(id)
	if !found || p.Kind != core.PaneShell || p.InSandbox || p.AgentID != "" || wt.RemEnv != "" {
		return
	}
	dir := cmp.Or(s.cwd, p.Cwd, wt.Path)
	s.fg = &typedWatch{program: program, argv0: argv[0], line: strings.Join(argv, " "), at: now, dir: dir, pid: pid}
}

func (a *App) foregroundOf(id core.ID, s *session) ([]string, int, bool) {
	if a.foreground != nil {
		return a.foreground(id)
	}
	if s.front != nil {
		return s.front()
	}
	return s.term.ForegroundProgram()
}

func typedProgram(line string) (program, argv0 string, ok bool) {
	words, err := shellwords.Parse(line)
	if err != nil {
		return "", "", false
	}
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.Contains(words[0], "/") {
		words = words[1:]
	}
	if len(words) == 0 {
		return "", "", false
	}
	program = filepath.Base(words[0])
	if !slices.Contains(agent.TypedAgents, program) {
		return "", "", false
	}
	if !agent.TypedSession(program, words[1:]) {
		return "", "", false
	}
	return program, words[0], true
}

func (a *App) typedCalledIn(pane core.ID) {
	if s := a.sessions.get(pane); s != nil {
		s.typedAt = a.now()
	}
	if _, _, p, ok := a.State.Pane(pane); ok && p.PastBento != nil {
		a.apply(a.now(), core.DismissPastBento{PaneID: pane})
	}
}

func (w *typedWatch) calledIn(s *session) bool {
	return !s.typedAt.IsZero() && !s.typedAt.Before(w.at.Add(-2*time.Second))
}

func (a *App) tickPastBento(now time.Time) {
	for id, s := range a.sessions.each() {
		if s.exited {
			continue
		}
		if w := s.typed; w != nil && !w.fired && now.Sub(w.at) >= pastBentoAfter {
			w.fired = true
			if !w.calledIn(s) {
				bar := *w
				if f := s.fg; f != nil && f.program == w.program {
					bar.pid = f.pid
				}
				a.firePastBento(id, bar)
			}
		}
		if f := s.fg; f != nil && !f.fired && now.Sub(f.at) >= pastBentoAfter {
			f.fired = true
			if s.typed != nil || f.calledIn(s) {
				continue
			}
			a.firePastBento(id, *f)
		}
	}
}

func (a *App) pastBentoWake() (t time.Time, ok bool) {
	for _, s := range a.sessions.each() {
		for _, w := range []*typedWatch{s.typed, s.fg} {
			if w != nil && !w.fired && !s.exited {
				due := w.at.Add(pastBentoAfter)
				if !ok || due.Before(t) {
					t, ok = due, true
				}
			}
		}
	}
	return t, ok
}

func (a *App) userShell() shellinteg.UserShell {
	home := a.childGetenv("HOME")
	if home == "" {
		home, _ = a.Files.UserHomeDir()
	}
	return shellinteg.UserShell{Name: shellinteg.Name(a.shellPath()), Home: home, ZDotDir: a.childGetenv("ZDOTDIR"), ConfigHome: a.childGetenv("XDG_CONFIG_HOME")}
}

func (a *App) firePastBento(id core.ID, w typedWatch) {
	sp, _, _, ok := a.State.Pane(id)
	if !ok {
		return
	}
	u := a.userShell()
	finder, found := pastBentoFinders[w.program]
	canRestart := found && (!finder.needsPID || w.pid != 0) && !sp.Sandbox.On()
	if canRestart {
		if cfg, err := a.agentConfig(sp); err != nil || a.State.AgentTypeOf(cfg.Command).Name() != w.program {
			canRestart = false
		}
	}
	fsys := a.Files
	a.background(func() {
		c := shellinteg.FindCause(fsys, u, w.program, w.argv0)
		bar := core.PastBento{Program: w.program, Line: w.line, At: w.at, Dir: w.dir, PID: w.pid, Shell: u.Name, CanRestart: canRestart, Cause: a.pastBentoCause(c)}
		a.post(func() { a.apply(a.now(), core.ShowPastBento{PaneID: id, Bar: bar}) })
	})
}

func (a *App) pastBentoCause(c shellinteg.Cause) core.PastBentoCause {
	t := func(p string) string {
		if p == "" {
			return ""
		}
		return tildePath(a.Files, p)
	}
	out := core.PastBentoCause{File: t(c.File), Line: c.Line, Text: c.Text, Dir: t(c.Dir), Program: t(c.Program)}
	switch c.Kind {
	case shellinteg.CausePath:
		out.Kind = core.PastBentoPath
	case shellinteg.CauseAlias:
		out.Kind = core.PastBentoAlias
	case shellinteg.CauseFullPath:
		out.Kind = core.PastBentoFullPath
	}
	for _, f := range c.Looked {
		out.Looked = append(out.Looked, t(f))
	}
	if c.Fix != nil {
		out.FixFile, out.FixLine, out.FixText, out.FixPresent = t(c.Fix.File), c.Fix.Line, c.Fix.Text, c.Fix.Present
	}
	return out
}

func (a *App) addPastBentoLine(id core.ID) {
	u, fsys := a.userShell(), a.Files
	a.background(func() {
		n, err := shellinteg.AddFix(fsys, u)
		done := core.PastBentoLineAdded{PaneID: id, Line: n}
		if err != nil {
			done.Err = fmt.Sprintf("bento couldn't write %s: %v", tildePath(fsys, u.FixFile()), err)
		}
		a.post(func() { a.apply(a.now(), done) })
	})
}

type pastBentoFinder struct {
	find     func(fsys files.FS, dirs pastBentoDirs, bar core.PastBento) (claudeSession, error)
	needsPID bool
}

type pastBentoDirs struct{ claude, codex string }

var pastBentoFinders = map[string]pastBentoFinder{
	"claude": {find: findClaudeRunning},
	"codex":  {find: findCodexRunning, needsPID: true},
}

func findClaudeRunning(fsys files.FS, dirs pastBentoDirs, bar core.PastBento) (claudeSession, error) {
	notes := filepath.Join(dirs.claude, "sessions")
	if bar.PID != 0 {
		return claudeSessionOf(fsys, notes, bar.PID)
	}
	return findClaudeSession(fsys, notes, bar.Dir, bar.At)
}

type claudeSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	StartedAt int64  `json:"startedAt"`
}

const (
	sessionEarly = 5 * time.Second
	sessionLate  = 2 * time.Minute
)

func (a *App) restartPastBento(ev core.PastBentoRestartRequested) {
	_, wt, _, ok := a.State.Pane(ev.PaneID)
	if !ok {
		return
	}
	fsys, bar, root := a.Files, ev.Bar, wt.Path
	home := a.userShell().Home
	dirs := pastBentoDirs{
		claude: cmp.Or(a.childGetenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")),
		codex:  cmp.Or(a.childGetenv("CODEX_HOME"), filepath.Join(home, ".codex")),
	}
	stop := a.StopProgram
	if stop == nil {
		stop = stopProgram
	}
	finder, found := pastBentoFinders[bar.Program]
	a.background(func() {
		done := core.PastBentoRestarted{PaneID: ev.PaneID, Kind: core.AgentKindOfName(bar.Program)}
		var s claudeSession
		err := fmt.Errorf("bento finds no conversation of %s", bar.Program)
		if found {
			s, err = finder.find(fsys, dirs, bar)
		}
		switch {
		case err != nil:
			done.Err = "bento couldn't find this " + bar.Program + "'s conversation: " + err.Error()
		default:
			rel, relErr := filepath.Rel(evalPath(fsys, root), evalPath(fsys, s.Cwd))
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, "../") {
				done.Err = "this " + bar.Program + " runs in " + tildePath(fsys, s.Cwd) + ", outside this worktree, where bento's agent tab starts; it keeps running as it is"
				break
			}
			if err := stop(s.PID); err != nil {
				done.Err = "bento couldn't stop this " + bar.Program + ": " + err.Error()
				break
			}
			done.SessionID = s.SessionID
			if rel != "." {
				done.AgentDir = rel
			}
		}
		a.post(func() { a.apply(a.now(), done) })
	})
}

func evalPath(fsys files.FS, p string) string {
	if r, err := fsys.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

func findClaudeSession(fsys files.FS, dir, folder string, at time.Time) (claudeSession, error) {
	list, err := fsys.ReadDir(dir)
	if err != nil {
		return claudeSession{}, fmt.Errorf("%s doesn't read", tildePath(fsys, dir))
	}
	want := ""
	if folder != "" {
		want = evalPath(fsys, folder)
	}
	var best claudeSession
	var bestGap time.Duration
	for _, e := range list {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := fsys.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var s claudeSession
		if json.Unmarshal(data, &s) != nil || s.PID <= 0 || s.SessionID == "" {
			continue
		}
		if want != "" && evalPath(fsys, s.Cwd) != want {
			continue
		}
		started := time.UnixMilli(s.StartedAt)
		if started.Before(at.Add(-sessionEarly)) || started.After(at.Add(sessionLate)) {
			continue
		}
		gap := started.Sub(at)
		if gap < 0 {
			gap = -gap
		}
		if best.PID == 0 || gap < bestGap {
			best, bestGap = s, gap
		}
	}
	if best.PID == 0 {
		return best, fmt.Errorf("no note in %s is of a claude started in %s at %s", tildePath(fsys, dir), tildePath(fsys, folder), at.Local().Format("15:04"))
	}
	return best, nil
}

func claudeSessionOf(fsys files.FS, dir string, pid int) (claudeSession, error) {
	file := filepath.Join(dir, fmt.Sprintf("%d.json", pid))
	data, err := fsys.ReadFile(file)
	if err != nil {
		return claudeSession{}, fmt.Errorf("claude keeps no note %s", tildePath(fsys, file))
	}
	var s claudeSession
	if json.Unmarshal(data, &s) != nil || s.PID != pid || s.SessionID == "" {
		return claudeSession{}, fmt.Errorf("%s doesn't name its session", tildePath(fsys, file))
	}
	return s, nil
}

type codexRollout struct {
	Type    string `json:"type"`
	Payload struct {
		ID        string    `json:"id"`
		Timestamp time.Time `json:"timestamp"`
		Cwd       string    `json:"cwd"`
	} `json:"payload"`
}

func findCodexRunning(fsys files.FS, dirs pastBentoDirs, bar core.PastBento) (claudeSession, error) {
	if bar.PID == 0 {
		return claudeSession{}, errors.New("bento didn't see its process")
	}
	resumes := codexResumed(bar.Line)
	var files []string
	if resumes != "" {
		files, _ = fsys.Glob(filepath.Join(dirs.codex, "sessions", "*", "*", "*", "rollout-*-"+resumes+".jsonl"))
	} else {
		for _, day := range []time.Time{bar.At, bar.At.Add(sessionLate)} {
			l := day.Local()
			m, _ := fsys.Glob(filepath.Join(dirs.codex, "sessions", l.Format("2006"), l.Format("01"), l.Format("02"), "rollout-*.jsonl"))
			files = append(files, m...)
		}
	}
	want := ""
	if bar.Dir != "" {
		want = evalPath(fsys, bar.Dir)
	}
	var best claudeSession
	var bestGap time.Duration
	for _, f := range slices.Compact(slices.Sorted(slices.Values(files))) {
		r, ok := readCodexRollout(fsys, f)
		if !ok || (want != "" && evalPath(fsys, r.Payload.Cwd) != want) {
			continue
		}
		gap := r.Payload.Timestamp.Sub(bar.At)
		if resumes == "" && (gap < -sessionEarly || gap > sessionLate) {
			continue
		}
		gap = max(gap, -gap)
		if best.SessionID == "" || gap < bestGap {
			best, bestGap = claudeSession{PID: bar.PID, SessionID: r.Payload.ID, Cwd: r.Payload.Cwd}, gap
		}
	}
	if best.SessionID == "" {
		return best, fmt.Errorf("no transcript in %s is of a codex started in %s at %s; codex writes one at the first message", tildePath(fsys, filepath.Join(dirs.codex, "sessions")), tildePath(fsys, bar.Dir), bar.At.Local().Format("15:04"))
	}
	return best, nil
}

var codexSessionWord = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func codexResumed(line string) string {
	words := strings.Fields(line)
	for i, w := range words {
		if w == "resume" && i+1 < len(words) && codexSessionWord.MatchString(words[i+1]) {
			return words[i+1]
		}
	}
	return ""
}

func readCodexRollout(fsys files.FS, path string) (codexRollout, bool) {
	f, err := fsys.Open(path)
	if err != nil {
		return codexRollout{}, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	var r codexRollout
	if !sc.Scan() || json.Unmarshal(sc.Bytes(), &r) != nil || r.Type != "session_meta" || r.Payload.ID == "" {
		return codexRollout{}, false
	}
	return r, true
}

func stopProgram(pid int) error {
	if err := syscall.Kill(pid, 0); err != nil {
		return errors.New("it isn't running any more")
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return err
	}
	deadline := time.Now().Add(stopGrace)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	return nil
}

const stopGrace = 3 * time.Second
