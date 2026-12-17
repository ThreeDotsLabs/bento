package core

import "time"

type HoldToast struct {
	Title, Line, Button string
}

func (s *State) HoldToastOf(agentID ID, now time.Time) (HoldToast, bool) {
	ask, ok := s.HoldAsk(agentID, now)
	if !ok || !ask.Asks || len(ask.Answers) == 0 {
		return HoldToast{}, false
	}
	return HoldToast{Title: ask.Bar.Title, Line: ask.Bar.Note, Button: ask.Answers[0].Label}, true
}

const HoldToastAction = "hold-answer"

type AnswerHoldFromToast struct{ AgentID ID }

func (AnswerHoldFromToast) isCommand() {}

func (a *applier) applyHoldToast(cmd Command) error {
	c, ok := cmd.(AnswerHoldFromToast)
	if !ok {
		return ErrUnknownCommand
	}
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	ask, ok := a.s.HoldAsk(c.AgentID, a.now)
	if !ok || !ask.Asks || len(ask.Answers) == 0 {
		return a.apply(AddNotice{Notice: Notice{Kind: UsageBudgetNotice, Title: a.s.agentTitle(ag) + " is held no longer",
			Body: "Nothing more was allowed: what held it was answered or ended.", PaneIDs: []ID{ag.PaneID}}})
	}
	return a.apply(ask.Answers[0].Cmd)
}
