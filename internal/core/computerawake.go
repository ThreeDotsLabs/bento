package core

import (
	"slices"
	"time"
)

const (
	ComputerAwakeGrace          = 2 * time.Minute
	ComputerAwakeStill          = 10 * time.Minute
	ComputerAwakeScheduleWithin = time.Hour
	ComputerAwakeLimitWithin    = 8 * time.Hour
	ComputerAwakeBatteryFloor   = 20
)

type ComputerAwakeSettings struct {
	On      bool `json:"on,omitempty"`
	Battery bool `json:"battery,omitempty"`
	LidOff  bool `json:"lidOff,omitempty"`
	Waiting bool `json:"waiting,omitempty"`
	Display bool `json:"display,omitempty"`
}

type ComputerPower struct {
	Battery, Lid bool
	OnBattery    bool
	Percent      int
	PercentKnown bool
	LidClosed    bool
}

type ComputerAwakeWhy string

const (
	ComputerAwakeHolds      ComputerAwakeWhy = ""
	ComputerAwakeOff        ComputerAwakeWhy = "off"
	ComputerAwakeNobody     ComputerAwakeWhy = "nobody"
	ComputerAwakeOnBattery  ComputerAwakeWhy = "battery"
	ComputerAwakeBatteryLow ComputerAwakeWhy = "battery-low"
)

type ComputerAwakeDoing int

const (
	AwakeWorking ComputerAwakeDoing = iota
	AwakeCommand
	AwakeSchedule
	AwakeLimit
	AwakeWaits
)

type ComputerAwakeAgent struct {
	PaneID  ID
	Name    string
	Status  Status
	Doing   ComputerAwakeDoing
	Command string
	At      time.Time
}

func (g ComputerAwakeAgent) Words(now time.Time) string {
	switch g.Doing {
	case AwakeCommand:
		if g.Command == "" {
			return "a command it left running"
		}
		return g.Command
	case AwakeSchedule:
		return "next check " + resetWords(g.At, now)
	case AwakeLimit:
		return "plan limit resets " + resetWords(g.At, now)
	case AwakeWaits:
		return "waiting for you"
	}
	return "working"
}

type ComputerAwakeRule struct {
	Hold, Display, Lid bool
	Why                ComputerAwakeWhy
	Agents             []ComputerAwakeAgent
	Until              time.Time
}

type ComputerAwakeMemory struct {
	Counted time.Time
	Low     bool
}

func (s *State) ComputerAwakeRule(power ComputerPower, was ComputerAwakeMemory, now time.Time) (ComputerAwakeRule, ComputerAwakeMemory) {
	set := s.Settings.ComputerAwake
	next := was
	switch {
	case !power.OnBattery:
		next.Low = false
	case power.PercentKnown && power.Percent <= ComputerAwakeBatteryFloor:
		next.Low = true
	}
	if !set.On {
		next.Counted = time.Time{}
		return ComputerAwakeRule{Why: ComputerAwakeOff}, next
	}
	r := ComputerAwakeRule{Agents: s.computerAwakeAgents(now)}
	grace := !was.Counted.IsZero() && now.Sub(was.Counted) < ComputerAwakeGrace
	switch {
	case len(r.Agents) == 0 && !grace:
		r.Why = ComputerAwakeNobody
	case power.OnBattery && (!set.Battery || !power.PercentKnown && !next.Low):
		r.Why = ComputerAwakeOnBattery
	case next.Low:
		r.Why = ComputerAwakeBatteryLow
	}
	if r.Why != ComputerAwakeHolds {
		if len(r.Agents) == 0 {
			r.Why = ComputerAwakeNobody
		}
		next.Counted = time.Time{}
		return r, next
	}
	if len(r.Agents) > 0 {
		next.Counted = now
	} else {
		r.Until, _ = was.ComputerAwakeDue()
	}
	r.Hold, r.Display, r.Lid = true, set.Display, power.Lid && !set.LidOff
	return r, next
}

func (m ComputerAwakeMemory) ComputerAwakeDue() (time.Time, bool) {
	if m.Counted.IsZero() {
		return time.Time{}, false
	}
	return m.Counted.Add(ComputerAwakeGrace), true
}

func (s *State) computerAwakeAgents(now time.Time) []ComputerAwakeAgent {
	var out []ComputerAwakeAgent
	for i := range s.Agents {
		if g, ok := s.computerAwakeAgent(&s.Agents[i], now); ok {
			out = append(out, g)
		}
	}
	if s.Concierge.Working && (s.Settings.ComputerAwake.Waiting || !s.hasWaitingCard(CallerConcierge)) {
		out = append(out, ComputerAwakeAgent{PaneID: CallerConcierge, Name: "Concierge", Status: Working})
	}
	slices.SortStableFunc(out, func(a, b ComputerAwakeAgent) int { return int(a.Doing) - int(b.Doing) })
	return out
}

func (s *State) computerAwakeAgent(ag *Agent, now time.Time) (ComputerAwakeAgent, bool) {
	g := ComputerAwakeAgent{PaneID: ag.PaneID}
	if ag.Asleep || !s.runsOnThisComputer(ag) || s.EngineFaint(ag) || s.engineSilentSince(ag.PaneID, now) >= ComputerAwakeStill {
		return g, false
	}
	switch {
	case s.ownWaitKind(ag) != WaitNone && s.Settings.ComputerAwake.Waiting:
		g.Doing = AwakeWaits
	case s.ownWaitKind(ag) != WaitNone, ag.Status != Working && ag.Status != Done && ag.Status != Idle:
		if !ag.leftAny() {
			return g, false
		}
		g.leaves(ag)
	case ag.Status == Working:
		if ag.API.Kind == TroublePlanLimit && ag.API.RetryAt.After(now) {
			if ag.API.RetryAt.Sub(now) > ComputerAwakeLimitWithin {
				if !ag.leftAny() {
					return g, false
				}
				g.leaves(ag)
				break
			}
			g.Doing, g.At = AwakeLimit, ag.API.RetryAt
			break
		}
		if !ag.StillSince.IsZero() && now.Sub(ag.StillSince) >= ComputerAwakeStill {
			if !ag.leftAny() {
				return g, false
			}
			g.leaves(ag)
		}
	case ag.Subagents > 0:
	case ag.leftAny():
		g.leaves(ag)
	default:
		at, ok := ag.Schedule.dueWithin(now, ComputerAwakeScheduleWithin)
		if !ok {
			return g, false
		}
		g.Doing, g.At = AwakeSchedule, at
	}
	g.Name, g.Status = s.agentTitle(ag), s.AgentStatus(ag)
	return g, true
}

func (s *State) AgentsResuming() bool {
	for i := range s.Agents {
		if ag := &s.Agents[i]; ag.Status == Interrupted && ag.Resuming && !ag.Asleep && s.runsOnThisComputer(ag) {
			return true
		}
	}
	return false
}

func (s *State) runsOnThisComputer(ag *Agent) bool {
	p, ok := s.PlaceOfPane(ag.PaneID)
	return !ok || !p.remote()
}

func (s *State) engineSilentSince(paneID ID, now time.Time) time.Duration {
	for i := range s.Engines {
		if f := &s.Engines[i]; f.Silent != nil && slices.Contains(f.Silent.Panes, paneID) {
			return now.Sub(f.Silent.Since)
		}
	}
	return 0
}

func (ag *Agent) leftAny() bool { return ag.Shells > 0 || len(ag.listed()) > 0 }

func (ag *Agent) listed() []string {
	if ag.Status == Done || ag.Status == Idle {
		return ag.Running
	}
	return nil
}

func (s *State) AgentRests(ag *Agent) bool {
	return ag.Status != Working || s.ownWaitKind(ag) != WaitNone
}

func (g *ComputerAwakeAgent) leaves(ag *Agent) {
	g.Doing, g.Command = AwakeCommand, ag.leftRunning()
}

func (ag *Agent) leftRunning() string {
	for _, list := range [][]string{ag.ShellCommands, ag.listed()} {
		for _, c := range list {
			if c = oneLine(c); c != "" {
				return c
			}
		}
	}
	return ""
}

func (sc AgentSchedule) dueWithin(now time.Time, d time.Duration) (time.Time, bool) {
	var first time.Time
	take := func(t time.Time) {
		if t.IsZero() || now.Sub(t) >= ScheduleGrace || t.Sub(now) > d {
			return
		}
		if first.IsZero() || t.Before(first) {
			first = t
		}
	}
	take(sc.Wakeup)
	for _, j := range sc.Jobs {
		switch {
		case j.Cron != "":
			if at, ok := cronDueWithin(j.Cron, now, d); ok {
				take(at)
			}
		case !j.Next.IsZero():
			take(j.Next)
		default:
			take(j.Ends)
		}
	}
	return first, !first.IsZero()
}

type SetComputerAwake struct {
	On, Battery, Lid, Waiting, Display *bool
}

func (SetComputerAwake) isCommand() {}

func (a *applier) applyComputerAwake(cmd Command) error {
	if now, ok := cmd.(ComputerAwakeNow); ok {
		a.computerAwakeNow(now)
		return nil
	}
	c, ok := cmd.(SetComputerAwake)
	if !ok {
		return ErrUnknownCommand
	}
	set := a.s.Settings.ComputerAwake
	for _, f := range []struct {
		to *bool
		in *bool
	}{{&set.On, c.On}, {&set.Battery, c.Battery}, {&set.Waiting, c.Waiting}, {&set.Display, c.Display}} {
		if f.in != nil {
			*f.to = *f.in
		}
	}
	if c.Lid != nil {
		set.LidOff = !*c.Lid
	}
	if set == a.s.Settings.ComputerAwake {
		return nil
	}
	a.s.Settings.ComputerAwake = set
	a.emit(SettingsChanged{})
	return nil
}
