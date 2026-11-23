package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

type pushFacts struct {
	remote         string
	host           string
	ssh            bool
	what, upstream string
}

func (f pushFacts) remoteName() string {
	if f.remote == "" {
		return "origin"
	}
	return f.remote
}

func pushStepName(kind string, state core.StepState, f pushFacts) string {
	host := f.host
	if host == "" {
		host = f.remoteName()
	}
	switch kind {
	case core.PushStepConnect:
		switch state {
		case core.StepNow:
			return "Connecting to " + host
		case core.StepDone:
			return "Connected to " + host
		case core.StepFailed:
			return "Could not connect to " + host
		}
		return "Connect to " + host
	case core.PushStepHook:
		if state == core.StepFailed {
			return "pre-push failed"
		}
		return "pre-push"
	case core.PushStepSend:
		switch state {
		case core.StepNow:
			return "Sending " + f.what
		case core.StepDone:
			return "Sent " + f.what
		case core.StepFailed:
			return "Could not send " + f.what
		}
		return "Send " + f.what
	case core.PushStepRemote:
		switch state {
		case core.StepNow:
			return f.remoteName() + " checks what it got"
		case core.StepDone:
			return "Updated " + f.upstream
		case core.StepFailed:
			return f.remoteName() + " refused the branch"
		}
		return "Update " + f.upstream
	}
	return kind
}

func newPushStep(kind string, plan gitdiff.PushPlan, f pushFacts, wtID core.ID, force bool) core.ProgressStep {
	s := core.ProgressStep{Kind: kind, Name: pushStepName(kind, core.StepTodo, f)}
	switch kind {
	case core.PushStepConnect:
		host := f.host
		if host == "" {
			host = f.remoteName()
		}
		s.QuietAfter = core.PushConnectQuiet
		s.QuietText = host + " has not answered yet."
		if f.ssh {
			s.QuietText += fmt.Sprintf(" git gives up after %d s.", gitConnectTimeout)
		}
	case core.PushStepHook:
		if plan.LFS {
			s.Sub = "Git LFS"
		}
		s.QuietAfter = core.PushHookQuiet
		s.QuietText = "Nothing printed for 30 s. A hook that asks a question needs a terminal."
		s.QuietAction = &core.NoticeAction{Label: "Run in Terminal", Cmd: core.PushInTerminal{WorktreeID: wtID, Force: force}, Quiet: true}
	}
	return s
}

const gitConnectTimeout = 10

func plannedPushSteps(plan gitdiff.PushPlan, f pushFacts, wtID core.ID, force bool, now time.Time) []core.ProgressStep {
	kinds := []string{core.PushStepConnect, core.PushStepSend, core.PushStepRemote}
	if plan.Hook {
		kinds = slices.Insert(kinds, 1, core.PushStepHook)
	}
	steps := make([]core.ProgressStep, 0, len(kinds))
	for _, k := range kinds {
		steps = append(steps, newPushStep(k, plan, f, wtID, force))
	}
	steps[0].State, steps[0].Start = core.StepNow, now
	steps[0].Name = pushStepName(core.PushStepConnect, core.StepNow, f)
	return steps
}

func (e *pushEntry) replan() {
	if e.plan.Hook && e.stepIndex(core.PushStepHook) < 0 {
		e.insertHook()
	}
	for i, s := range e.steps {
		fresh := newPushStep(s.Kind, e.plan, e.facts, e.wt, e.force)
		e.steps[i].Name = pushStepName(s.Kind, s.State, e.facts)
		e.steps[i].Sub, e.steps[i].QuietAfter, e.steps[i].QuietText, e.steps[i].QuietAction = fresh.Sub, fresh.QuietAfter, fresh.QuietText, fresh.QuietAction
	}
}

func (e *pushEntry) stepIndex(kind string) int {
	return slices.IndexFunc(e.steps, func(s core.ProgressStep) bool { return s.Kind == kind })
}

func (e *pushEntry) insertHook() {
	at := slices.IndexFunc(e.steps, func(s core.ProgressStep) bool { return s.State == core.StepTodo })
	if at < 0 {
		at = len(e.steps)
	}
	e.steps = slices.Insert(e.steps, at, newPushStep(core.PushStepHook, e.plan, e.facts, e.wt, e.force))
}

func (e *pushEntry) stepBegan(kind string, at time.Time) {
	i := e.stepIndex(kind)
	if i >= 0 && e.steps[i].State != core.StepTodo {
		return
	}
	for j, s := range e.steps {
		if s.State == core.StepNow {
			e.steps[j].State, e.steps[j].End = core.StepDone, at
			e.steps[j].Name = pushStepName(s.Kind, core.StepDone, e.facts)
		}
	}
	if i < 0 {
		e.insertHook()
		i = e.stepIndex(kind)
	}
	e.steps[i].State, e.steps[i].Start = core.StepNow, at
	e.steps[i].Name = pushStepName(kind, core.StepNow, e.facts)
}

func pushLineStep(line string) string {
	switch {
	case strings.HasPrefix(line, "remote:"), strings.HasPrefix(line, "To "):
		return core.PushStepRemote
	}
	for _, p := range []string{"Enumerating objects", "Counting objects", "Delta compression", "Compressing objects", "Writing objects", "Total "} {
		if strings.HasPrefix(line, p) {
			return core.PushStepSend
		}
	}
	return ""
}

func (e *pushEntry) lineArrived(line string, at time.Time) {
	kind := pushLineStep(line)
	i := -1
	if kind != "" {
		i = e.stepIndex(kind)
	}
	if i < 0 {
		i = slices.IndexFunc(e.steps, func(s core.ProgressStep) bool { return s.State == core.StepNow })
	}
	if i < 0 {
		return
	}
	s := &e.steps[i]
	s.Line, s.Spoke = line, at
	p, ok := gitdiff.ParsePushProgress(line)
	if !ok {
		return
	}
	switch s.Kind {
	case core.PushStepSend:
		if p.Phase == "Writing objects" {
			s.Percent = p.Percent
		}
	case core.PushStepHook:
		s.Percent = p.Percent
	}
}

func endedPushSteps(steps []core.ProgressStep, res gitdiff.PushResult, f pushFacts) []core.ProgressStep {
	out := make([]core.ProgressStep, 0, len(steps))
	for _, s := range steps {
		i := slices.IndexFunc(res.Steps, func(t gitdiff.StepTime) bool { return string(t.Step) == s.Kind })
		if i < 0 {
			if res.Err == nil {
				out = append(out, s)
			}
			continue
		}
		s.Start, s.End = res.Steps[i].Start, res.Steps[i].End
		s.State, s.Percent, s.QuietAction = core.StepDone, 0, nil
		if s.Kind == core.PushStepSend && res.Sent != "" {
			s.Sub = res.Sent
		}
		s.Name = pushStepName(s.Kind, core.StepDone, f)
		if res.Err != nil && s.Kind == string(res.Stopped) {
			s.State = core.StepFailed
			s.Name = pushFailedName(s.Kind, res, f)
			if s.Kind == core.PushStepHook && !res.Cancelled {
				s.Sub = fmt.Sprintf("exit %d", res.HookCode)
			}
		}
		out = append(out, s)
	}
	return out
}

func pushFailedName(kind string, res gitdiff.PushResult, f pushFacts) string {
	switch {
	case res.Cancelled:
		switch kind {
		case core.PushStepConnect:
			return "Cancelled while connecting"
		case core.PushStepHook:
			return "Cancelled while pre-push ran"
		case core.PushStepSend:
			return "Cancelled while sending"
		}
		return "Cancelled while origin checked what it got"
	case res.Rejected:
		return "Rejected before anything was sent"
	}
	return pushStepName(kind, core.StepFailed, f)
}

const hookPromptLines = 60

func hookPrompt(branch, output string) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	if len(lines) > hookPromptLines {
		lines = lines[len(lines)-hookPromptLines:]
	}
	return fmt.Sprintf("The pre-push hook refused my push of %s. Fix what it reports:\n\n%s", branch, strings.Join(lines, "\n"))
}

func (a *App) worktreeAgentName(wtID core.ID) string {
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wtID {
			return cmp.Or(ag.Name, string(core.AgentClaude))
		}
	}
	return string(core.AgentClaude)
}

func (a *App) worktreeHasAgent(wtID core.ID) bool {
	return slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.WorktreeID == wtID })
}

func (a *App) pushWebLink(wtID core.ID) (label, url string) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return "", ""
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[sp.ID]
	if !ok || !s.loaded || s.list.Err != "" || s.list.Repo.Name == "" {
		return "", ""
	}
	w := a.repoWords(s.list.Repo)
	other := a.otherHost(s.list.Repo.Host)
	for _, pr := range s.list.PRs {
		if pr.HeadRef == wt.Branch {
			url := fmt.Sprintf("%s/pull/%d", s.list.Repo.URL(), pr.Number)
			if other && pr.URL != "" {
				url = pr.URL
			}
			return "Open " + w.Short + " " + w.Ref(pr.Number), url
		}
	}
	return "Open on " + w.Site, s.list.Repo.URL() + "/tree/" + wt.Branch
}

func (a *App) pushInTerminal(now time.Time, ev core.PushInTerminalRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	a.pushes.mu.Lock()
	e := a.pushes.get(ev.WorktreeID)
	cancel := e.cancel
	if cancel != nil {
		e.toTerminal = true
	}
	a.pushes.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	cmd := "git push -u origin " + shellQuoteApp(wt.Branch)
	if ev.Force {
		cmd = "git push -u --force-with-lease origin " + shellQuoteApp(wt.Branch)
	}
	wtID := ev.WorktreeID
	a.openTaskOr(now, wtID, cmd, cmd, func(time.Time) {
		a.readOutgoing(wtID)
		a.refreshChanges(wtID)
		a.readFreshness(wtID)
	}, nil)
}

func (a *App) applyConnectionReuse() {
	if a.ReuseDir == "" {
		return
	}
	dir := a.ReuseDir
	if a.State.Settings.PushNoReuse {
		dir = ""
	}
	gitcmd.ReuseConnections(dir)
}

func (a *App) pushLogName(wtID core.ID) string {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return string(wtID)
	}
	return sp.Name + "/" + wt.Branch
}

type PushLogEntry struct {
	At       time.Time          `json:"at"`
	Worktree string             `json:"worktree"`
	Commits  int                `json:"commits"`
	Sent     string             `json:"sent,omitempty"`
	Steps    map[string]float64 `json:"steps"`
	Total    float64            `json:"total"`
	Outcome  string             `json:"outcome"`
	Reuse    bool               `json:"connection_reuse"`
}

func pushLogEntry(worktree string, commits int, res gitdiff.PushResult) PushLogEntry {
	e := PushLogEntry{Worktree: worktree, Commits: commits, Sent: res.Sent, Steps: map[string]float64{}, Outcome: "pushed"}
	seconds := func(d time.Duration) float64 { return float64(d.Round(10*time.Millisecond)) / float64(time.Second) }
	for _, s := range res.Steps {
		e.Steps[string(s.Step)] = seconds(s.End.Sub(s.Start))
	}
	if n := len(res.Steps); n > 0 {
		e.At = res.Steps[0].Start
		e.Total = seconds(res.Steps[n-1].End.Sub(res.Steps[0].Start))
	}
	switch {
	case res.Err == nil:
	case res.Cancelled:
		e.Outcome = "cancelled"
	case res.Rejected:
		e.Outcome = "rejected"
	case res.Stopped == gitdiff.PushHook:
		e.Outcome = "hook"
	case res.Stopped == gitdiff.PushRemote:
		e.Outcome = "refused"
	default:
		e.Outcome = "failed"
	}
	return e
}

type LineLog struct {
	mu   sync.Mutex
	path string
	fsys files.FS
}

type PushLog = LineLog

const maxPushLogBytes = 1 << 20

func NewPushLog(fsys files.FS, path string) *PushLog { return NewLineLog(fsys, path) }

func NewLineLog(fsys files.FS, path string) *LineLog {
	if path == "" {
		return nil
	}
	return &LineLog{path: path, fsys: fsys}
}

func DefaultPushLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "pushes.jsonl")
}

func (l *LineLog) Record(e any) {
	if l == nil {
		return
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fsys.MkdirAll(filepath.Dir(l.path), 0o755) != nil {
		return
	}
	if st, err := l.fsys.Stat(l.path); err == nil && st.Size() > maxPushLogBytes {
		if old, err := l.fsys.ReadFile(l.path); err == nil {
			half := old[len(old)/2:]
			if i := slices.Index(half, '\n'); i >= 0 {
				_ = l.fsys.WriteFile(l.path, half[i+1:], 0o644)
			}
		}
	}
	f, err := l.fsys.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}
