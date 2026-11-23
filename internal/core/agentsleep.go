package core

import (
	"fmt"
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

type AgentScheduled struct{ AgentID ID }

func (SetSleepAfter) isCommand()  {}
func (SleepAgents) isCommand()    {}
func (WakeAgents) isCommand()     {}
func (AgentScheduled) isCommand() {}

type AgentsSlept struct{ PaneIDs []ID }

type AgentsWoke struct{ PaneIDs []ID }

func (AgentsSlept) isEvent() {}
func (AgentsWoke) isEvent()  {}

func (s *State) SleepBlocker(paneID ID) string {
	_, _, p, ok := s.Pane(paneID)
	ag, found := s.AgentForPane(paneID)
	if !ok || !found || p.Kind != PaneAgent {
		return "it isn't an agent"
	}
	switch {
	case ag.Asleep:
		return "it's asleep"
	case p.HeldCommand != "" || p.StartError != "":
		return "it isn't running"
	case p.StartUnderway(), p.Starting.Active() && !p.Starting.Waiting():
		return "it's still starting"
	case ag.Status == Working:
		return "it's working"
	case ag.Status == Blocked || ag.Prompting:
		return "it waits for your answer"
	case p.RestartNext != nil:
		return "a restart waits for its turn to end"
	case ag.Subagents > 0:
		return "its subagents are working"
	case len(ag.Running) > 0:
		return howMany(len(ag.Running), "command it started runs", "commands it started run") + " in the background"
	case ag.Shells > 0:
		return howMany(ag.Shells, "background shell runs", "background shells run")
	case ag.Scheduled:
		return "it has work scheduled for later (a /loop or a cron)"
	case ag.Unsent:
		return "you typed into it and haven't sent it"
	case len(ag.Outbox) > 0:
		return "messages wait to be typed into it"
	}
	return ""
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
			why := a.s.SleepBlocker(id)
			if why != "" {
				if c.Auto || why == "it's asleep" {
					continue
				}
				return ValidationError{a.s.agentTitle(a.s.agentByPane(id)) + " can't sleep now: " + why}
			}
			ag := a.s.agentByPane(id)
			ag.Asleep, ag.AsleepAt = true, a.now
			ag.Ready = false
			slept = append(slept, id)
			a.emit(PaneChanged{id})
		}
		if len(slept) > 0 {
			a.emit(AgentsSlept{PaneIDs: slept})
		}
		return nil
	case WakeAgents:
		var woke []ID
		for _, id := range c.PaneIDs {
			ag := a.s.agentByPane(id)
			if ag == nil {
				return NotFoundError{"agent", id}
			}
			if !ag.Asleep {
				continue
			}
			ag.Asleep, ag.AsleepAt = false, time.Time{}
			woke = append(woke, id)
			a.emit(PaneChanged{id})
		}
		if len(woke) > 0 {
			a.emit(AgentsWoke{PaneIDs: woke})
		}
		return nil
	case AgentScheduled:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if !ag.Scheduled {
			ag.Scheduled = true
			a.emit(PaneChanged{ag.PaneID})
		}
		return nil
	}
	return ErrUnknownCommand
}
