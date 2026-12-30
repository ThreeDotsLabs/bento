package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const SleepAfterDefault = 4 * time.Hour

func KeepAwakeFor(memory uint64) int {
	if memory == 0 {
		return 10
	}
	return max(4, int(memory>>30)/3)
}

var SleepAfterChoices = []time.Duration{0, 30 * time.Minute, time.Hour, 4 * time.Hour, 24 * time.Hour}

func (st Settings) SleepAfterFor() time.Duration {
	switch {
	case st.SleepAfter == nil:
		return SleepAfterDefault
	case *st.SleepAfter < 0:
		return 0
	}
	return *st.SleepAfter
}

func SleepAfterKey(d time.Duration) string {
	switch {
	case d <= 0:
		return "never"
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	return fmt.Sprintf("%dm", d/time.Minute)
}

func SleepAfterOf(key string) (time.Duration, bool) {
	for _, d := range SleepAfterChoices {
		if SleepAfterKey(d) == key {
			return d, true
		}
	}
	return 0, false
}

type SetSleepAfter struct{ After time.Duration }

type SleepAgents struct {
	PaneIDs []ID
	Auto    bool
}

type WakeAgents struct{ PaneIDs []ID }

type KeepAsleep struct{ PaneIDs []ID }

type AgentSchedule struct {
	Jobs   []ScheduledJob `json:"jobs,omitempty"`
	Wakeup time.Time      `json:"wakeup,omitzero"`
	Called string         `json:"called,omitempty"`
}

func (s AgentSchedule) Named() string {
	if s.Called == "" {
		return "/loop or cron"
	}
	return s.Called
}

type ScheduledJob struct {
	ID   string    `json:"id"`
	Ends time.Time `json:"ends,omitzero"`
	Next time.Time `json:"next,omitzero"`
	Cron string    `json:"cron,omitempty"`
}

const ScheduleGrace = 5 * time.Minute

func (sc AgentSchedule) Any() bool { return len(sc.Jobs) > 0 || !sc.Wakeup.IsZero() }

func (sc AgentSchedule) Until(now time.Time) AgentSchedule {
	over := func(t time.Time) bool { return !t.IsZero() && now.Sub(t) >= ScheduleGrace }
	out := AgentSchedule{Wakeup: sc.Wakeup, Called: sc.Called}
	if over(sc.Wakeup) {
		out.Wakeup = time.Time{}
	}
	for _, j := range sc.Jobs {
		if !over(j.Ends) {
			out.Jobs = append(out.Jobs, j)
		}
	}
	return out
}

func (sc AgentSchedule) Equal(o AgentSchedule) bool {
	return sc.Wakeup.Equal(o.Wakeup) && sc.Called == o.Called && slices.EqualFunc(sc.Jobs, o.Jobs, func(x, y ScheduledJob) bool {
		return x.ID == y.ID && x.Ends.Equal(y.Ends) && x.Next.Equal(y.Next) && x.Cron == y.Cron
	})
}

type AgentSetSchedule struct {
	AgentID  ID
	Schedule AgentSchedule
}

type ExpireSchedules struct{}

func (SetSleepAfter) isCommand()    {}
func (SleepAgents) isCommand()      {}
func (WakeAgents) isCommand()       {}
func (KeepAsleep) isCommand()       {}
func (AgentSetSchedule) isCommand() {}
func (ExpireSchedules) isCommand()  {}

type AgentsSlept struct{ PaneIDs []ID }

type AgentsWoke struct{ PaneIDs []ID }

func (AgentsSlept) isEvent() {}
func (AgentsWoke) isEvent()  {}

func (s *State) SleepBlocker(paneID ID) string {
	_, wt, p, ok := s.Pane(paneID)
	ag, found := s.AgentForPane(paneID)
	if !ok || !found || p.Kind != PaneAgent {
		return "it isn't an agent"
	}
	switch {
	case s.WorktreePlace(wt).SleepWhy() != "":
		return s.WorktreePlace(wt).SleepWhy()
	case s.moveLeftRefuses(paneID) != "":
		return s.moveLeftRefuses(paneID)
	case ag.Asleep:
		return asleepAlready
	case p.HeldCommand != "" || p.StartError != "":
		return "it isn't running"
	case p.StartUnderway(), p.Starting.Active() && !p.Starting.Waiting():
		return "it's still starting"
	case s.MoveRefusesRestart(p.ID, time.Time{}) != "":
		return s.MoveRefusesRestart(p.ID, time.Time{})
	case ag.Status == Working:
		return "it's working"
	case ag.Status == Blocked || ag.Prompting:
		return "it waits for your answer"
	case p.RestartNext != nil:
		return "a restart waits for its turn to end"
	case BackgroundWork(ag) != "":
		return BackgroundWork(ag)
	case ag.Unsent:
		return "you typed into it and haven't sent it"
	case len(ag.Outbox) > 0:
		return "messages wait to be typed into it"
	case ag.ResumeWaits():
		return "it goes on with its interrupted turn"
	}
	return ""
}

const asleepAlready = "it's asleep"

func (s *State) SleepRefused(paneID ID) string {
	why := s.SleepBlocker(paneID)
	ag := s.agentByPane(paneID)
	if why == "" || why == asleepAlready || ag == nil {
		return ""
	}
	return s.agentTitle(ag) + " can't sleep now: " + why
}

func BackgroundWork(ag Agent) string {
	switch {
	case ag.Subagents > 0:
		return "its subagents are working"
	case len(ag.Running) > 0:
		return howMany(len(ag.Running), "command it started runs", "commands it started run") + " in the background"
	case ag.Shells > 0:
		return howMany(ag.Shells, "background shell runs", "background shells run")
	case ag.Schedule.Any():
		return scheduledWorkOf(ag.Schedule)
	}
	return ""
}

const ScheduledWork = "it has work scheduled for later (a /loop or a cron)"

func scheduledWorkOf(s AgentSchedule) string {
	if s.Called == "" {
		return ScheduledWork
	}
	return "it has work scheduled for later (its " + s.Called + ")"
}

func howMany(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (ag Agent) IdleSince() time.Time {
	t := ag.TurnAt
	for _, u := range []time.Time{ag.LastEventAt, ag.DoneAt, ag.StartedAt} {
		if u.After(t) {
			t = u
		}
	}
	return t
}

func (a *applier) applyAgentSleep(cmd Command) error {
	switch c := cmd.(type) {
	case SetSleepAfter:
		v := c.After
		if v == 0 {
			v = -1
		}
		if a.s.Settings.SleepAfter != nil && *a.s.Settings.SleepAfter == v {
			return nil
		}
		a.s.Settings.SleepAfter = &v
		a.emit(SettingsChanged{})
		return nil
	case SleepAgents:
		var slept []ID
		for _, id := range c.PaneIDs {
			switch why := a.s.SleepBlocker(id); {
			case why == "":
				if !slices.Contains(slept, id) {
					slept = append(slept, id)
				}
			case c.Auto || why == asleepAlready:
			case a.s.agentByPane(id) == nil:
				return NotFoundError{"agent", id}
			default:
				return ValidationError{a.s.SleepRefused(id)}
			}
		}
		for _, id := range slept {
			ag := a.s.agentByPane(id)
			ag.Asleep, ag.AsleepAt = true, a.now
			ag.SleptByHelper = false
			ag.Ready = false
			ag.Schedule = AgentSchedule{}
			a.emit(PaneChanged{id})
		}
		if len(slept) > 0 {
			a.emit(AgentsSlept{PaneIDs: slept})
		}
		return nil
	case WakeAgents:
		var wake []ID
		var refused, said []string
		for _, id := range c.PaneIDs {
			ag := a.s.agentByPane(id)
			if ag == nil {
				return NotFoundError{"agent", id}
			}
			if !ag.Asleep {
				continue
			}
			if why := cmpOr(a.s.MoveRefusesRestart(id, a.now), a.s.StartRefused(id)); why != "" {
				who := a.s.agentTitle(ag)
				if len(c.PaneIDs) > 1 {
					if _, wt, _, ok := a.s.Pane(id); ok {
						who += " in " + wt.DisplayName()
					}
				}
				refused = append(refused, who+" can't wake now: "+why)
				said = append(said, wakeRefusedWords(who, a.s.moveRefusesRestartAs(id, a.now, who), why))
				continue
			}
			wake = append(wake, id)
		}
		if len(wake) == 0 && len(refused) > 0 {
			return ValidationError{strings.Join(refused, "; ")}
		}
		for _, id := range wake {
			ag := a.s.agentByPane(id)
			ag.Asleep, ag.AsleepAt, ag.SleptByHelper = false, time.Time{}, false
			a.emit(PaneChanged{id})
		}
		if len(wake) > 0 {
			a.emit(AgentsWoke{PaneIDs: wake})
		}
		if len(refused) > 0 {
			return a.apply(AddNotice{Notice: Notice{
				Title: strconv.Itoa(len(wake)) + " woke, " + strconv.Itoa(len(refused)) + " can't wake now",
				Body:  strings.Join(said, " "),
			}})
		}
		return nil
	case KeepAsleep:
		for _, id := range c.PaneIDs {
			if ag := a.s.agentByPane(id); ag != nil {
				ag.SleptByHelper = false
			}
		}
		return nil
	case AgentSetSchedule:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.setSchedule(ag, c.Schedule)
		return nil
	case ExpireSchedules:
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			if ag.Schedule.Any() {
				a.setSchedule(ag, ag.Schedule.Until(a.now))
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) startWakes(paneID ID) {
	ag := a.s.agentByPane(paneID)
	if ag == nil || !ag.Asleep {
		return
	}
	ag.Asleep, ag.AsleepAt, ag.SleptByHelper = false, time.Time{}, false
	a.emit(PaneChanged{paneID})
}

func (a *applier) setSchedule(ag *Agent, sc AgentSchedule) {
	if ag.Schedule.Equal(sc) {
		return
	}
	ag.Schedule = AgentSchedule{Jobs: slices.Clone(sc.Jobs), Wakeup: sc.Wakeup, Called: sc.Called}
	a.emit(PaneChanged{ag.PaneID})
}

func wakeRefusedWords(who, said, why string) string {
	out := said
	if !strings.Contains(said, who) {
		out = who + " can't wake now: " + why
	}
	if !strings.HasSuffix(out, ".") {
		out += "."
	}
	return out
}
