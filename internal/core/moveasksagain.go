package core

import "time"

const AskedByBalloon = "a balloon of an earlier move (Move Again, Try Again)"

const StaleMoveAfter = 5 * time.Minute

type MoveAsksAgain struct {
	PaneID ID
	Agent  string
	Since  time.Time
	Why    string
}

func (MoveAsksAgain) isEvent() {}

type AskStaleMoves struct{}

func (AskStaleMoves) isCommand() {}

func (a *applier) movesAskAgain(pc *PendingContinue) bool {
	if pc == nil || !pc.Moves || pc.Fork || pc.Along != "" || pc.Starting || pc.Now || pc.Since.IsZero() {
		return false
	}
	return pc.AsksAgain || !a.now.Before(pc.Since.Add(StaleMoveAfter))
}

func (a *applier) holdStaleMove(p *Pane, why string) bool {
	if !a.movesAskAgain(p.ContinueNext) {
		return false
	}
	if p.ContinueNext.AsksAgain {
		return true
	}
	next := p.ContinueNext.clone()
	next.AsksAgain = true
	p.ContinueNext = &next
	a.emit(PaneChanged{p.ID})
	a.emit(MoveAsksAgain{PaneID: p.ID, Agent: cmpOr(a.s.agentNameOfPane(p.ID), string(AgentClaude)), Since: next.Since, Why: why})
	return true
}

func (a *applier) askStaleMoves() error {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if p := a.s.pane(ag.PaneID); a.s.staleUnheard(ag, p, a.now) {
			a.holdStaleMove(p, staleWhy(ag, p))
		}
	}
	return nil
}

func (s *State) staleUnheard(ag *Agent, p *Pane, now time.Time) bool {
	return s.staleHeld(ag, p) && !now.Before(p.ContinueNext.Since.Add(StaleMoveAfter))
}

func (s *State) staleHeld(ag *Agent, p *Pane) bool {
	if p == nil || p.ContinueNext == nil || p.ContinueNext.AsksAgain {
		return false
	}
	pc := p.ContinueNext
	if !pc.Moves || pc.Fork || pc.Along != "" || pc.Starting || pc.Now || pc.Since.IsZero() {
		return false
	}
	return !ag.InTurn() && ag.Subagents == 0 && !p.RemEnvLinkDown && !moveStopCurrent(p) && !s.carriedHolds(pc)
}

func (s *State) NextStaleMove() (time.Time, bool) {
	var at time.Time
	for i := range s.Agents {
		p := s.pane(s.Agents[i].PaneID)
		if !s.staleHeld(&s.Agents[i], p) {
			continue
		}
		if due := p.ContinueNext.Since.Add(StaleMoveAfter); at.IsZero() || due.Before(at) {
			at = due
		}
	}
	return at, !at.IsZero()
}

func staleWhy(ag *Agent, p *Pane) string {
	why := "nothing holds it: " + ag.Status.String()
	if p.ContinueNext.EscUnheard {
		why += ", an Esc its program never confirmed"
	}
	if p.MoveStop != nil {
		why += ", a Stop of an earlier move"
	}
	return why
}

func (s *State) StaleMoveDue(now time.Time) bool {
	for i := range s.Agents {
		if s.staleUnheard(&s.Agents[i], s.pane(s.Agents[i].PaneID), now) {
			return true
		}
	}
	return false
}

func MoveAskedAtWords(since, now time.Time) string {
	since, now = since.Local(), now.Local()
	ago := agoWords(now.Sub(since))
	y1, m1, d1 := since.Date()
	if y2, m2, d2 := now.Date(); y1 != y2 || m1 != m2 || d1 != d2 {
		return "asked " + since.Format("Mon 15:04") + ", " + ago
	}
	return "asked at " + since.Format("15:04") + ", " + ago
}

func agoWords(d time.Duration) string {
	m := int(d / time.Minute)
	switch {
	case m < 1:
		return "less than a minute ago"
	case m < 60:
		return itoa(m) + " min ago"
	case m%60 == 0:
		return itoa(m/60) + " h ago"
	}
	return itoa(m/60) + " h " + itoa(m%60) + " min ago"
}

func MoveAsksAgainTitle(agent, to string) string {
	return agent + " still waits to move to " + to
}

func MoveAsksAgainBody(agent string, since, now time.Time) string {
	return "You " + MoveAskedAtWords(since, now) + ". After so long " + agent + " doesn't move by itself: Move Now moves it, Cancel keeps it where it is."
}

func MoveAskedLead(since, now time.Time) string {
	if since.IsZero() || now.Sub(since) < time.Minute {
		return ""
	}
	return "You " + MoveAskedAtWords(since, now) + ". "
}
