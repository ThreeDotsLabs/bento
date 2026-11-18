package core

func (s *State) holdAsks(ag *Agent) bool {
	h := ag.Hold
	if !h.Asks() || h.Kept {
		return false
	}
	first := h.Reasons[0]
	if first.Kind != HoldWhile {
		return true
	}
	for i := range s.Agents {
		o := s.Agents[i].Hold
		if o.Asks() && o.Kept && o.Reasons[0].Kind == HoldWhile && o.Reasons[0].AccountID == first.AccountID {
			return false
		}
	}
	return true
}

func (s *State) holdRepresents(ag *Agent) bool {
	h := ag.Hold
	if !h.Holds() || h.Reasons[0].Kind != HoldWhile {
		return true
	}
	account := h.Reasons[0].AccountID
	before := true
	for i := range s.Agents {
		o := &s.Agents[i]
		if o.ID == ag.ID {
			before = false
			continue
		}
		oh := o.Hold
		if !oh.Asks() || oh.Reasons[0].Kind != HoldWhile || oh.Reasons[0].AccountID != account {
			continue
		}
		if oh.Since.Before(h.Since) || before && oh.Since.Equal(h.Since) {
			return false
		}
	}
	return true
}

func (s *State) holdWaiting(ag *Agent) Waiting {
	return Waiting{Kind: WaitHold, Detail: s.holdUnder(ag)}
}

func (s *State) holdUnder(ag *Agent) string {
	h := ag.Hold
	if !h.Holds() {
		return ""
	}
	w := holdWords{s: s, ag: ag, h: h, now: h.Since, name: s.agentTitle(ag)}
	first := h.Reasons[0]
	switch {
	case h.ByYou():
		return "held by you"
	case h.Phase == HoldOver && first.Kind == HoldBudget:
		return w.under(first)
	case h.Phase == HoldOver:
		return "at " + w.under(first)
	}
	return w.under(first)
}

func (s *State) HoldUnder(ag *Agent) string {
	if s.holdAsks(ag) {
		return ""
	}
	text := s.holdUnder(ag)
	if h := ag.Hold; text != "" && !h.ByYou() && (h.Phase == HoldWaits || h.Phase == HoldEnded) {
		return WaitWord(WaitHold) + " · " + text
	}
	return text
}
