package core

import "time"

const RowOutWaitsIn = "waits_in"

func (s *State) TabWaitOf(it ApprovalItem) (Pane, bool) {
	id := ID(it.Out[RowOutWaitsIn])
	if id == "" || it.Result != ResultDone {
		return Pane{}, false
	}
	_, _, p, ok := s.Pane(id)
	if !ok || p.Sandbox.Phase != PhaseBlocked {
		return Pane{}, false
	}
	return p, true
}

func (s *State) waitsInTab(card *ApprovalCard) bool {
	for _, it := range card.Items {
		if _, ok := s.TabWaitOf(it); ok {
			return true
		}
	}
	return false
}

func (a *applier) keepWhileWaiting(pane ID) {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.State != CardDone || card.IsShip() {
			continue
		}
		if _, failed, _ := card.Counts(); failed > 0 {
			continue
		}
		if !card.namesTab(pane) {
			continue
		}
		switch waits := a.s.waitsInTab(card); {
		case waits && !card.Until.IsZero():
			card.Until = time.Time{}
		case !waits && card.Until.IsZero():
			card.Until = a.now.Add(CardDoneFor)
		default:
			continue
		}
		a.emit(ApprovalsChanged{card.ID})
	}
}

func (c *ApprovalCard) namesTab(pane ID) bool {
	for _, it := range c.Items {
		if ID(it.Out[RowOutWaitsIn]) == pane {
			return true
		}
	}
	return false
}
