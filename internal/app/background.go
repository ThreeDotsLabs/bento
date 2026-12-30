package app

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const (
	SubagentQuiet      = 10 * time.Minute
	BackgroundSettle   = 1500 * time.Millisecond
	BackgroundQuiet    = 1500 * time.Millisecond
	ShellScan          = 3 * time.Second
	ShellRetry         = 10 * time.Second
	BackgroundActivity = core.BackgroundActivity
)

func (a *App) followBackground(now time.Time, ev agent.Event, st core.Status) bool {
	s := a.sessions.get(ev.PaneID)
	if s == nil || !s.live() {
		return true
	}
	if st == core.Working || st == core.Blocked {
		s.turning = true
	}
	switch {
	case ev.StopRefused:
	case ev.Hook == agent.HookStop:
		s.shellsDue = now
		if s.run != nil && s.run.Busy() || len(s.subagents) > 0 {
			s.stopHeld, s.quietSince = now, time.Time{}
			return false
		}
	case ev.Hook == agent.HookNotification && st == core.Idle && !s.stopHeld.IsZero():
		return false
	}
	s.stopHeld, s.quietSince = time.Time{}, time.Time{}
	return true
}

func (a *App) tickBackground(now time.Time) {
	for id, s := range a.sessions.each() {
		if s.exited || !s.live() {
			continue
		}
		ag, ok := a.State.AgentForPane(id)
		if !ok {
			continue
		}
		for id, sub := range s.subagents {
			if !now.Before(sub.seen.Add(SubagentQuiet)) {
				delete(s.subagents, id)
			}
		}
		if n := len(s.subagents); n != ag.Subagents {
			a.apply(now, core.AgentSetSubagents{AgentID: ag.ID, Subagents: n, List: s.subagentList()})
		}
		if !s.stopHeld.IsZero() {
			quiet := (s.run == nil || !s.run.Busy()) && len(s.subagents) == 0
			if !quiet {
				s.quietSince = time.Time{}
			} else if s.quietSince.IsZero() {
				s.quietSince = now
			}
			switch {
			case ag.Status == core.Idle || ag.Status == core.Done:
				s.stopHeld, s.quietSince = time.Time{}, time.Time{}
			case ag.Status == core.Blocked:
			case quiet && (ag.Activity != BackgroundActivity || !now.Before(s.quietSince.Add(BackgroundQuiet))):
				s.stopHeld, s.quietSince = time.Time{}, time.Time{}
				a.apply(now, core.AgentSetStatus{AgentID: ag.ID, Status: core.Done})
			case quiet:
			case !now.Before(s.stopHeld.Add(BackgroundSettle)) && ag.Activity != BackgroundActivity:
				a.apply(now, core.AgentSetActivity{AgentID: ag.ID, Activity: BackgroundActivity})
			}
		}
		a.countAsItRests(now, s, &ag)
		if !s.shellsDue.IsZero() && !now.Before(s.shellsDue) && !s.shellsBusy {
			a.countShells(id, s)
		}
	}
}

func (a *App) countAsItRests(now time.Time, s *session, ag *core.Agent) {
	was := s.turning
	s.turning = a.State.Settings.ComputerAwake.On && !a.State.AgentRests(ag)
	if was && !s.turning && a.State.Settings.ComputerAwake.On && s.shellsDue.IsZero() && !s.shellsBusy {
		s.shellsDue = now
	}
}

func (a *App) countShells(id core.ID, s *session) {
	s.shellsDue, s.shellsBusy = time.Time{}, true
	inContainer := a.containerProcs(id)
	if s.codex != nil {
		controller := s.codex
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmds, err := controller.BackgroundCommands(ctx)
			if err == nil && inContainer != nil {
				var procs []sandbox.RunningProc
				procs, err = inContainer(ctx)
				cmds = append(cmds, leftRunning(procs)...)
			}
			a.post(func() {
				if a.sessions.get(id) == s {
					if err != nil && !s.codexShellProblem {
						s.codexShellProblem = true
						a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Couldn't check background processes", Body: errThen(err, "Keeping the last known count.")}})
					} else if err == nil {
						s.codexShellProblem = false
					}
					a.shellsCounted(a.now(), id, cmds, err)
				}
			})
		})
		return
	}
	left := leftRunning
	if inContainer == nil {
		inContainer, left = a.remEnvProcs(id), func([]sandbox.RunningProc) []string { return nil }
	}
	if inContainer != nil {
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			procs, err := inContainer(ctx)
			under := make([]agent.ShellProc, 0, len(procs))
			for _, p := range procs {
				under = append(under, agent.ShellProc{Pid: p.Pid, Parent: p.Parent, Argv: containerArgv(p.Args)})
			}
			cmds := append(agent.BackgroundShellCommands(under), left(procs)...)
			a.post(func() { a.shellsCounted(a.now(), id, cmds, err) })
		})
		return
	}
	list := a.shellProcs(s)
	a.background(func() {
		procs, err := list()
		cmds := agent.BackgroundShellCommands(procs)
		a.post(func() { a.shellsCounted(a.now(), id, cmds, err) })
	})
}

func (a *App) containerProcs(id core.ID) func(context.Context) ([]sandbox.RunningProc, error) {
	c, ok := a.sbx.containers[id]
	if !ok {
		return nil
	}
	lister, ok := sandbox.ListerOf(c.engine)
	if !ok {
		return nil
	}
	cid := c.id
	return func(ctx context.Context) ([]sandbox.RunningProc, error) { return lister.Running(ctx, cid) }
}

func (a *App) remEnvProcs(id core.ID) func(context.Context) ([]sandbox.RunningProc, error) {
	_, wt, p, ok := a.State.Pane(id)
	if !ok || !inRemEnvContainer(p) {
		return nil
	}
	h, known := a.State.RemEnv(wt.RemEnv)
	if !known {
		return nil
	}
	term := p.RemEnvTerm
	return func(ctx context.Context) ([]sandbox.RunningProc, error) {
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			return nil, err
		}
		defer release()
		procs, err := api.AgentProcesses(ctx, term)
		out := make([]sandbox.RunningProc, 0, len(procs))
		for _, p := range procs {
			out = append(out, sandbox.RunningProc{Pid: p.Pid, Parent: p.Parent, Started: p.Started, Args: p.Args})
		}
		return out, err
	}
}

func leftRunning(procs []sandbox.RunningProc) []string {
	var out []string
	for _, p := range sandbox.LeftRunning(procs) {
		out = append(out, p.Args)
	}
	return out
}

func (a *App) shellProcs(s *session) func() ([]agent.ShellProc, error) {
	if s.run != nil {
		run := s.run
		return func() ([]agent.ShellProc, error) {
			procs, err := run.Processes(context.Background())
			var out []agent.ShellProc
			for _, p := range procs[min(1, len(procs)):] {
				out = append(out, agent.ShellProc{Pid: p.Pid, Parent: p.Parent, Argv: p.Argv})
			}
			return out, err
		}
	}
	term := s.term
	return func() ([]agent.ShellProc, error) {
		procs := term.Running()
		var out []agent.ShellProc
		for _, p := range procs[min(1, len(procs)):] {
			out = append(out, agent.ShellProc{Pid: p.Pid, Parent: p.Parent, Argv: p.Argv})
		}
		return out, nil
	}
}

func containerArgv(args string) []string {
	shell, rest, _ := strings.Cut(args, " ")
	if script, ok := strings.CutPrefix(rest, "-c "); ok {
		return []string{shell, "-c", script}
	}
	return strings.Fields(args)
}

func (a *App) shellsCounted(now time.Time, id core.ID, cmds []string, err error) {
	s := a.sessions.get(id)
	if s == nil {
		return
	}
	s.shellsBusy = false
	ag, found := a.State.AgentForPane(id)
	if s.exited || !found {
		return
	}
	n := len(cmds)
	if err != nil {
		n = ag.Shells
	} else if n != ag.Shells || !slices.Equal(cmds, ag.ShellCommands) {
		a.apply(now, core.AgentSetShells{AgentID: ag.ID, Shells: n, Commands: cmds})
	}
	if !s.shellsDue.IsZero() {
		return
	}
	switch {
	case n > 0:
		s.shellsDue = now.Add(ShellScan)
	case err != nil && !errors.Is(err, remenv.ErrNoProcesses):
		slog.Info("counting an agent's background shells failed: asked again", "pane", id, "err", err)
		s.shellsDue = now.Add(ShellRetry)
	}
}

func (a *App) nextBackgroundWake() (t time.Time, ok bool) {
	for id, s := range a.sessions.each() {
		if s.exited {
			continue
		}
		if !s.stopHeld.IsZero() {
			if ag, found := a.State.AgentForPane(id); found && ag.Activity != BackgroundActivity {
				if w := s.stopHeld.Add(BackgroundSettle); !ok || w.Before(t) {
					t, ok = w, true
				}
			}
			if !s.quietSince.IsZero() {
				if w := s.quietSince.Add(BackgroundQuiet); !ok || w.Before(t) {
					t, ok = w, true
				}
			}
		}
		if !s.shellsDue.IsZero() && !s.shellsBusy && (!ok || s.shellsDue.Before(t)) {
			t, ok = s.shellsDue, true
		}
		for _, sub := range s.subagents {
			if w := sub.seen.Add(SubagentQuiet); !ok || w.Before(t) {
				t, ok = w, true
			}
		}
	}
	return t, ok
}

func (a *App) followSubagent(ev agent.Event, ag core.Agent) (cmds []core.Command, own bool) {
	if ev.AgentID == "" && ev.SubagentEnded == "" {
		return nil, false
	}
	s := a.sessions.get(ev.PaneID)
	if s == nil {
		return nil, ev.AgentID != ""
	}
	if ev.SubagentEnded != "" {
		s.endSubagent(ev.SubagentEnded)
	}
	switch {
	case ev.AgentID == "":
	case ev.Hook == agent.HookSubagentStop:
		s.endSubagent(ev.AgentID)
		cmds = a.subagentStatus(ev, ag, s)
	case ev.Hook != agent.HookSubagentStart && s.ended[ev.AgentID]:
	default:
		s.seeSubagent(ev)
		cmds = a.subagentStatus(ev, ag, s)
	}
	if list := s.subagentList(); len(list) != ag.Subagents || !slices.Equal(list, ag.SubagentList) {
		cmds = append(cmds, core.AgentSetSubagents{AgentID: ag.ID, Subagents: len(list), List: list})
	}
	return cmds, ev.AgentID != ""
}

func (s *session) endSubagent(id string) {
	delete(s.subagents, id)
	if s.ended == nil {
		s.ended = map[string]bool{}
	}
	s.ended[id] = true
}

type runningSubagent struct {
	seen time.Time
	core.Subagent
}

func (s *session) seeSubagent(ev agent.Event) {
	if s.subagents == nil {
		s.subagents = map[string]runningSubagent{}
	}
	delete(s.ended, ev.AgentID)
	sub, ok := s.subagents[ev.AgentID]
	if !ok {
		sub.Since, sub.StartMissed = ev.At, ev.Hook != agent.HookSubagentStart
	}
	if sub.Type == "" {
		sub.Type = ev.AgentType
	}
	sub.seen = ev.At
	s.subagents[ev.AgentID] = sub
}

func (s *session) subagentList() []core.Subagent {
	if len(s.subagents) == 0 {
		return nil
	}
	ids := slices.Sorted(maps.Keys(s.subagents))
	slices.SortStableFunc(ids, func(a, b string) int { return s.subagents[a].Since.Compare(s.subagents[b].Since) })
	list := make([]core.Subagent, 0, len(ids))
	for _, id := range ids {
		list = append(list, s.subagents[id].Subagent)
	}
	return list
}

func (a *App) subagentStatus(ev agent.Event, ag core.Agent, s *session) []core.Command {
	answered := s.asked == ev.AgentID && ev.Hook != agent.HookPermissionRequest
	switch {
	case ev.Hook == agent.HookPermissionRequest && ag.Waiting.Kind == core.WaitNone:
		s.asked = ev.AgentID
		a.logHook(ev.At, ev, ag, core.Blocked, "applied")
		w, _ := agent.Waiting(ev)
		w.Subagent = true
		text, _, _ := agent.Activity(ev)
		return []core.Command{
			core.AgentSetWaiting{AgentID: ag.ID, Waiting: w},
			core.AgentSetStatus{AgentID: ag.ID, Status: core.Blocked},
			core.AgentSetActivity{AgentID: ag.ID, Activity: text},
		}
	case answered && ag.Status == core.Blocked:
		s.asked = ""
		a.logHook(ev.At, ev, ag, core.Working, "applied")
		activity := ""
		if !s.stopHeld.IsZero() {
			activity = BackgroundActivity
		}
		return []core.Command{
			core.AgentSetStatus{AgentID: ag.ID, Status: core.Working},
			core.AgentSetWaiting{AgentID: ag.ID},
			core.AgentSetActivity{AgentID: ag.ID, Activity: activity},
		}
	case (ag.Status == core.Idle || ag.Status == core.Done) && ev.Hook != agent.HookSubagentStop:
		s.stopHeld, s.quietSince = ev.At, time.Time{}
		a.logHook(ev.At, ev, ag, core.Working, "applied")
		return []core.Command{
			core.AgentSetStatus{AgentID: ag.ID, Status: core.Working},
			core.AgentSetActivity{AgentID: ag.ID, Activity: BackgroundActivity},
		}
	}
	if answered {
		s.asked = ""
	}
	if st, ok := agent.StatusOf(ev); ok && st != ag.Status {
		a.logHook(ev.At, ev, ag, st, "subagent")
	}
	return nil
}
