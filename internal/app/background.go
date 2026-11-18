package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const (
	SubagentQuiet      = 10 * time.Minute
	BackgroundSettle   = 1500 * time.Millisecond
	BackgroundQuiet    = 1500 * time.Millisecond
	ShellScan          = 3 * time.Second
	BackgroundActivity = "Waiting for background agents"
)

func (a *App) followBackground(now time.Time, ev agent.Event, st core.Status) bool {
	s := a.sessions[ev.PaneID]
	if s == nil || !s.live() {
		return true
	}
	switch {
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
	for id, s := range a.sessions {
		if s.exited || !s.live() {
			continue
		}
		ag, ok := a.State.AgentForPane(id)
		if !ok {
			continue
		}
		for id, seen := range s.subagents {
			if !now.Before(seen.Add(SubagentQuiet)) {
				delete(s.subagents, id)
			}
		}
		if n := len(s.subagents); n != ag.Subagents {
			a.apply(now, core.AgentSetSubagents{AgentID: ag.ID, Subagents: n})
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
		if !s.shellsDue.IsZero() && !now.Before(s.shellsDue) && !s.shellsBusy {
			a.countShells(id, s)
		}
	}
}

func (a *App) countShells(id core.ID, s *session) {
	s.shellsDue, s.shellsBusy = time.Time{}, true
	if s.codex != nil {
		controller := s.codex
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmds, err := controller.BackgroundCommands(ctx)
			a.post(func() {
				if a.sessions[id] == s {
					if err != nil && !s.codexShellProblem {
						s.codexShellProblem = true
						a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Background process information is unavailable", Body: err.Error() + ". The last known count is retained."}})
					} else if err == nil {
						s.codexShellProblem = false
					}
					a.shellsCounted(a.now(), id, cmds, err == nil)
				}
			})
		})
		return
	}
	list := a.shellProcs(id, s)
	a.background(func() {
		procs, err := list()
		cmds := agent.BackgroundShellCommands(procs)
		a.post(func() { a.shellsCounted(a.now(), id, cmds, err == nil) })
	})
}

func (a *App) shellProcs(id core.ID, s *session) func() ([][]string, error) {
	if c, ok := a.sbx.containers[id]; ok {
		if lister, ok := sandbox.ListerOf(c.engine); ok {
			cid := c.id
			return func() ([][]string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				procs, err := lister.Running(ctx, cid)
				out := make([][]string, 0, len(procs))
				for _, p := range procs {
					out = append(out, containerArgv(p.Args))
				}
				return out, err
			}
		}
	}
	if s.run != nil {
		run := s.run
		return func() ([][]string, error) {
			procs, err := run.Processes(context.Background())
			var out [][]string
			for i, p := range procs {
				if i > 0 && len(p.Argv) > 0 {
					out = append(out, p.Argv)
				}
			}
			return out, err
		}
	}
	term := s.term
	return func() ([][]string, error) { return term.Descendants(), nil }
}

func containerArgv(args string) []string {
	shell, rest, _ := strings.Cut(args, " ")
	if script, ok := strings.CutPrefix(rest, "-c "); ok {
		return []string{shell, "-c", script}
	}
	return strings.Fields(args)
}

func (a *App) shellsCounted(now time.Time, id core.ID, cmds []string, ok bool) {
	s := a.sessions[id]
	if s == nil {
		return
	}
	s.shellsBusy = false
	ag, found := a.State.AgentForPane(id)
	if s.exited || !found {
		return
	}
	n := len(cmds)
	if !ok {
		n = ag.Shells
	} else if n != ag.Shells || !slices.Equal(cmds, ag.ShellCommands) {
		a.apply(now, core.AgentSetShells{AgentID: ag.ID, Shells: n, Commands: cmds})
	}
	if n > 0 && s.shellsDue.IsZero() {
		s.shellsDue = now.Add(ShellScan)
	}
}

func (a *App) nextBackgroundWake() (t time.Time, ok bool) {
	for id, s := range a.sessions {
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
		for _, seen := range s.subagents {
			if w := seen.Add(SubagentQuiet); !ok || w.Before(t) {
				t, ok = w, true
			}
		}
	}
	return t, ok
}

func (a *App) followSubagent(ev agent.Event, ag core.Agent) (cmds []core.Command, own bool) {
	if ev.AgentID == "" {
		return nil, false
	}
	s := a.sessions[ev.PaneID]
	if s == nil {
		return nil, true
	}
	if ev.Hook == agent.HookSubagentStop {
		delete(s.subagents, ev.AgentID)
	} else {
		if s.subagents == nil {
			s.subagents = map[string]time.Time{}
		}
		s.subagents[ev.AgentID] = ev.At
	}
	cmds = a.subagentStatus(ev, ag, s)
	if n := len(s.subagents); n != ag.Subagents {
		cmds = append(cmds, core.AgentSetSubagents{AgentID: ag.ID, Subagents: n})
	}
	return cmds, true
}

func (a *App) subagentStatus(ev agent.Event, ag core.Agent, s *session) []core.Command {
	answered := s.asked == ev.AgentID && ev.Hook != agent.HookPermissionRequest
	switch {
	case ev.Hook == agent.HookPermissionRequest && ag.Waiting.Kind == core.WaitNone:
		s.asked = ev.AgentID
		a.logHook(ev.At, ev, ag, core.Blocked, "applied")
		w, _ := agent.Waiting(ev)
		text, _, _ := agent.Activity(ev)
		return []core.Command{
			core.AgentSetStatus{AgentID: ag.ID, Status: core.Blocked},
			core.AgentSetWaiting{AgentID: ag.ID, Waiting: w},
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
