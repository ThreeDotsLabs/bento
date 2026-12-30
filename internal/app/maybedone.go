package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const stillSettle = 3 * time.Second

const stillReadEvery = time.Second

func (s *session) outBytes() (uint64, bool) {
	switch {
	case s.run != nil:
		return s.run.Cost().Output, true
	case s.term != nil:
		_, out := s.term.Cost()
		return out, true
	}
	return 0, false
}

func (a *App) stillTurn(ag *core.Agent) time.Duration {
	return agent.StillAfter(a.State.PaneAgentKind(ag.PaneID))
}

func (a *App) tickStill(now time.Time) {
	due, ok := a.stillWakeAt()
	if now.Sub(a.stillRead) < stillReadEvery && (!ok || now.Before(due)) {
		return
	}
	a.stillRead = now
	var cmds []core.Command
	for i := range a.State.Agents {
		ag := &a.State.Agents[i]
		if !a.State.StillCounts(ag) {
			if !ag.StillSince.IsZero() {
				cmds = append(cmds, core.AgentStill{AgentID: ag.ID})
			}
			continue
		}
		s, ok := a.sessions.lookup(ag.PaneID)
		if !ok || s.exited {
			continue
		}
		out, ok := s.outBytes()
		if !ok {
			continue
		}
		if out != s.stillOut {
			s.stillOut = out
			if ag.StillSince.IsZero() || now.Sub(s.stillShown) >= stillSettle {
				s.stillOutAt = now
			}
		}
		if s.stillOutAt.IsZero() {
			s.stillOutAt = s.started
		}
		since := a.State.StillSince(ag, s.stillOutAt, now, a.stillTurn(ag))
		if since.Equal(ag.StillSince) {
			continue
		}
		if ag.StillSince.IsZero() {
			s.stillShown = now
		}
		cmds = append(cmds, core.AgentStill{AgentID: ag.ID, Since: since})
	}
	for _, c := range cmds {
		a.apply(now, c)
	}
}

func (a *App) stillWakeAt() (t time.Time, ok bool) {
	for i := range a.State.Agents {
		ag := &a.State.Agents[i]
		s, found := a.sessions.lookup(ag.PaneID)
		if !found || s.exited || !s.live() {
			continue
		}
		out := s.stillOutAt
		if out.IsZero() {
			out = s.started
		}
		due := a.State.StillDue(ag, out, a.stillTurn(ag))
		if due.IsZero() {
			continue
		}
		if !ok || due.Before(t) {
			t, ok = due, true
		}
	}
	return t, ok
}
