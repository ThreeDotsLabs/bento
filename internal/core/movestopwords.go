package core

import "strings"

const moveStopStillRuns = "still runs: "

func MoveStopStillRunsWhy(reason string) string { return moveStopStillRuns + reason }

func MoveStopStillRunsReason(why string) (string, bool) {
	return strings.CutPrefix(why, moveStopStillRuns)
}

func MoveStopStillRunsWords(place, agent, reason string) string {
	return place + " says " + agent + "'s program still runs: it couldn't end it (" + reason + ")"
}

func MoveStopSays(place, agent, why string) string {
	if why == MoveStopTermUnknown {
		return MoveStopTermUnknownWords(place, agent)
	}
	if reason, ok := MoveStopStillRunsReason(why); ok {
		return MoveStopStillRunsWords(place, agent, reason)
	}
	return MoveOwnerSilentWords(place, agent)
}

func MoveStopFailedFoot(place, agent string) string {
	return "Nothing moved. " + agent + " may still run " + RunsOn(place) + ". Try Again asks " + place + " to end it once more, then the move goes on."
}

func (a *applier) closedStopSays(m *WorktreeMove, p *Pane, why string) {
	agent := cmpOr(m.Agent.Name, string(AgentClaude))
	place := HelperPlace
	if !p.MoveStop.Helper && p.ContinueNext != nil {
		place = a.s.moveFrom(*p.ContinueNext)
	}
	to := ThisMac
	if p.ContinueNext != nil {
		to = a.s.moveToName(*p.ContinueNext)
	}
	n := Notice{Title: agent + "'s move to " + to + " stopped: " + MoveStopSays(place, agent, why)}
	if m.Agent.Tab != "" {
		n.Open, n.OpenLabel = ReopenTab{ID: m.Agent.Tab}, "Open Its Tab"
	}
	n.ID = a.s.newID("notice")
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
}

func MoveStoppedForFoot(agent string) string {
	return agent + " was stopped for the move. Start It Again, on its tab, starts it here with this conversation."
}

func MoveAskedBy(agent string, byHand, goes bool) string {
	what := "move"
	if !goes {
		what = "copy"
	}
	if byHand {
		return "you started this " + what
	}
	return agent + " asked for this " + what + " on its card"
}

func StoppedForMoveBalloon(agent, from string) string {
	return agent + " " + RunsOn(from) + " was stopped for the move: Start It Again on its tab"
}

func StoppedRunsAgainBalloon(agent, from string) string {
	return agent + " " + RunsOn(from) + " was stopped for the move, and runs there again"
}

func MoveRunsAgainWords(agent, from string) string {
	return agent + " runs here again, " + RunsOn(from) + ", with this conversation."
}

func (a *applier) stoppedRunsAgain(p *Pane) {
	if pc := p.ContinueStopped; pc != nil && !pc.RunsAgain {
		was := pc.clone()
		was.RunsAgain = true
		p.ContinueStopped = &was
		a.emit(PaneChanged{p.ID})
	}
	changed := false
	for i := range a.s.Notices {
		n := &a.s.Notices[i]
		if n.StoppedPane != p.ID {
			continue
		}
		if n.StoppedSaid != "" && strings.Contains(n.Body, n.StoppedSaid) {
			again := strings.Replace(n.StoppedSaid, ": Start It Again on its tab", ", and runs there again", 1)
			n.Body = strings.Replace(n.Body, n.StoppedSaid, again, 1)
			changed = true
		}
		n.StoppedPane, n.StoppedSaid = "", ""
	}
	if changed {
		a.emit(NoticesChanged{})
	}
}

func MoveCancelLeavesStoppedWords(agent string) string {
	return "Cancel stops the move; " + agent + " stays stopped here until Start It Again."
}
