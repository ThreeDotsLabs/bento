package core

import "strconv"

func (s *State) MoveHoldsForwards(sp Space, p Pane, remEnv ID) bool {
	return s.PlaceIn(remEnv).ForwardsFrom(sp.Sandbox.Type, p)
}

func MovedForwards(p Pane) []PortForward {
	var out []PortForward
	for _, f := range p.Forwards {
		if f.Stopped || f.MacPort != 0 {
			out = append(out, f)
		}
	}
	return out
}

func (s *State) MoveForwardsWords(wt ID, remEnv ID, to string) string {
	name, what := s.MoveForwardsParts(wt, remEnv, to)
	switch {
	case name == "":
		return ""
	case what == "go along":
		return "their port forwards go along"
	}
	return name + ": " + what
}

func (s *State) MoveForwardsParts(wt ID, remEnv ID, to string) (string, string) {
	sp, ok := s.SpaceOfWorktree(wt)
	w, found := s.Worktree(wt)
	if !ok || !found {
		return "", ""
	}
	var ports []string
	forwards := false
	for i := range w.Tabs {
		tab := &w.Tabs[i]
		for i := range tab.Panes {
			p := &tab.Panes[i]
			if !forwardsAny(*p) {
				continue
			}
			forwards = true
			if s.MoveHoldsForwards(sp, *p, remEnv) {
				continue
			}
			for _, f := range p.Forwards {
				if !f.Stopped && f.MacPort != 0 {
					ports = append(ports, strconv.Itoa(f.MacPort))
				}
			}
		}
	}
	switch {
	case !forwards:
		return "", ""
	case len(ports) == 0:
		return "Its tabs' port forwards", "go along"
	}
	at := make([]string, len(ports))
	for i, p := range ports {
		at[i] = "localhost:" + p
	}
	stop, them := " stop being forwarded", "them"
	if len(ports) == 1 {
		stop, them = " stops being forwarded", "it"
	}
	return NamesAndMore(ports, 3) + stop,
		"nothing answers on " + NamesAndMore(at, 3) + " after the move: on " + to + " bento has no Docker sandbox to forward " + them + " from"
}

func forwardsAny(p Pane) bool {
	for _, f := range p.Forwards {
		if !f.Stopped && f.MacPort != 0 {
			return true
		}
	}
	return false
}

type ForwardAgain struct {
	PaneID  ID
	Port    int
	Address string
	MacPort int
}

type ForwardAgainRequested struct {
	PaneID  ID
	Port    int
	Address string
	MacPort int
}

func (ForwardAgain) isCommand()        {}
func (ForwardAgainRequested) isEvent() {}

func (a *applier) applyMoveForwards(cmd Command) error {
	c, ok := cmd.(ForwardAgain)
	if !ok {
		return ErrUnknownCommand
	}
	if a.s.pane(c.PaneID) == nil {
		return nil
	}
	if !validPort(c.Port) || !validPort(c.MacPort) {
		return ValidationError{"A port is a number from 1 to 65535"}
	}
	a.emit(ForwardAgainRequested(c))
	return nil
}
