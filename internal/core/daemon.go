package core

import (
	"fmt"
	"strings"
	"time"
)

type Daemon struct {
	PID             int
	Build, Own      string
	Since, Attached time.Time
	NoTray          bool
}

type SetDaemon struct{ Daemon *Daemon }

func (SetDaemon) isCommand() {}

type FirstQuitSaid struct{}

func (FirstQuitSaid) isCommand() {}

type DaemonChanged struct{}

func (DaemonChanged) isEvent() {}

type SetPaneInBento struct {
	PaneID ID
	Why    string
}

func (SetPaneInBento) isCommand() {}

func (a *applier) applyDaemon(cmd Command) error {
	switch c := cmd.(type) {
	case SetPaneInBento:
		p := a.pane(c.PaneID)
		if p == nil || p.InBento == c.Why {
			return nil
		}
		p.InBento = c.Why
		a.emit(PaneChanged{PaneID: c.PaneID})
		return nil
	case SetDaemon:
		a.s.Daemon = c.Daemon
		a.emit(DaemonChanged{})
		return nil
	case FirstQuitSaid:
		if !a.s.FirstQuitSaid {
			a.s.FirstQuitSaid = true
			a.emit(DaemonChanged{})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) AsksFirstQuit(now time.Time) bool {
	if s.FirstQuitSaid || s.Settings.ToastOff || s.Settings.MuteNoEnd || now.Before(s.Settings.MutedUntil) {
		return false
	}
	agents, shells := s.HelperKeeps()
	return agents+shells > 0
}

type DaemonRow struct {
	Runs                bool
	Value, Detail, Meta string
	Amber               bool
}

func (s *State) DaemonRow(now time.Time) DaemonRow {
	d := s.Daemon
	agents, shells := s.HelperKeeps()
	if d == nil {
		if s.HelperSilent != nil {
			return DaemonRow{Runs: true, Amber: true, Value: "Doesn't answer since " + SinceWords(s.HelperSilent.Since, now),
				Detail: daemonSilentDetail(agents, shells)}
		}
		return DaemonRow{Value: "Not running", Detail: "It starts with the first agent or shell tab and keeps them running when Bento quits."}
	}
	r := DaemonRow{Runs: true, Meta: daemonMeta(d)}
	keeps := "keeps nothing"
	if agents+shells > 0 {
		keeps = "keeps " + keptCount(agents, shells)
	}
	r.Value = "Running · " + keeps
	if !d.Since.IsZero() {
		r.Value = "Running since " + SinceWords(d.Since, now) + " · " + keeps
	}
	switch {
	case s.HelperSilent != nil:
		r.Amber = true
		r.Value = "Doesn't answer since " + SinceWords(s.HelperSilent.Since, now)
		r.Detail = daemonSilentDetail(agents, shells)
	case d.Own != "" && d.Build != "" && d.Build != d.Own:
		r.Detail = "Started by " + BuildWords(d.Build) + "."
		if s.HelperWaits != "" {
			r.Detail += " Each agent restarts when it is idle; then this one ends and " + BuildWords(s.HelperWaits) + "'s takes over."
		}
	case agents+shells == 0:
		r.Detail = "Stops automatically 10 s after Bento closes."
	case d.NoTray:
		r.Detail = "Its tabs keep running in the background when Bento quits. This desktop has no system tray, so status is shown here."
	default:
		r.Detail = "Its tabs keep running in the background when Bento quits. Stops automatically 10 s after Bento closes with no tabs left."
	}
	return r
}

func daemonSilentDetail(agents, shells int) string {
	if agents+shells == 0 {
		return "It keeps nothing."
	}
	return "Keeping " + keptCount(agents, shells) + ". Open their tabs for recovery options."
}

func daemonMeta(d *Daemon) string {
	var parts []string
	if d.PID > 0 {
		parts = append(parts, fmt.Sprintf("process %d", d.PID))
	}
	if d.Build != "" {
		parts = append(parts, BuildWords(d.Build))
	}
	return strings.Join(parts, " · ")
}

func SinceWords(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Mon 15:04")
	}
	return t.Format("2 Jan 15:04")
}

func (s *State) WhenBentoQuits(p Pane, wt Worktree) string {
	if s.WorktreePlace(wt).ServerKeepsItsPrograms() || p.RemEnvTerm != "" {
		name := "its remote environment"
		if r, ok := s.RemEnv(wt.RemEnv); ok && r.Name != "" {
			name = r.Name
		}
		return "Keeps running on " + name
	}
	if p.HelperTerm != "" {
		return "Keeps running in the background"
	}
	return "Ends with Bento: " + cmpOr(p.InBento, "it runs inside Bento")
}

func (s *State) AgentRowName(ag Agent) string {
	sp, _ := s.Space(ag.SpaceID)
	name := cmpOr(ag.Name, "agent") + " · " + sp.Name
	for i := range sp.Worktrees {
		if sp.Worktrees[i].ID == ag.WorktreeID {
			name += " / " + sp.Worktrees[i].DisplayName()
		}
	}
	return name
}
