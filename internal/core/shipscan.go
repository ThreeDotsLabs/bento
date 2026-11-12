package core

import (
	"strconv"
	"time"
)

type ShipScan struct {
	Lines, Done int
	Pane        ID
	Since       time.Time
}

type SetShipScan struct {
	WorktreeID ID
	Pane       ID
	Lines      int
	Done       int
}

func (SetShipScan) isCommand() {}

func (s *State) ShipScanOf(wt ID) (ShipScan, bool) {
	sc, ok := s.ShipScans[wt]
	return sc, ok
}

func (s *State) AgentScan(ag Agent) (string, bool) {
	if s == nil {
		return "", false
	}
	sc, ok := s.ShipScans[ag.WorktreeID]
	if !ok || sc.Pane == "" || sc.Pane != ag.PaneID {
		return "", false
	}
	return sc.Words(), true
}

func (sc ShipScan) Words() string {
	pct := 0
	if sc.Lines > 0 {
		pct = min(sc.Done*100/sc.Lines, 99)
	}
	return "Scanning " + kilo(sc.Lines) + " lines for secrets · " + strconv.Itoa(pct) + "%"
}

func kilo(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return strconv.Itoa((n+500)/1000) + "k"
}

func (a *applier) applyShipScan(c SetShipScan) error {
	if c.Lines <= 0 {
		if _, ok := a.s.ShipScans[c.WorktreeID]; !ok {
			return nil
		}
		delete(a.s.ShipScans, c.WorktreeID)
		return nil
	}
	if a.s.ShipScans == nil {
		a.s.ShipScans = map[ID]ShipScan{}
	}
	sc, ok := a.s.ShipScans[c.WorktreeID]
	if !ok {
		sc.Since = a.now
	}
	sc.Lines, sc.Done, sc.Pane = c.Lines, c.Done, c.Pane
	a.s.ShipScans[c.WorktreeID] = sc
	return nil
}
