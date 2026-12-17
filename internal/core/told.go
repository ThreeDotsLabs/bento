package core

func (s *State) ToldAgent(n Notice) (w WorkingAgent, st Status, ok bool) {
	if n.Told == "" {
		return WorkingAgent{}, 0, false
	}
	for i := range s.Agents {
		if ag := &s.Agents[i]; ag.ID == n.Told {
			w, _ = s.NamedAgent(ag.ID)
			return w, s.AgentStatus(ag), true
		}
	}
	return WorkingAgent{}, 0, false
}

func (s *State) NoticeAsShown(n Notice) Notice {
	n = s.updateFollows(n)
	if n.Told == "" {
		return n
	}
	_, st, there := s.ToldAgent(n)
	acts := make([]NoticeAction, 0, len(n.Actions))
	for _, act := range n.Actions {
		switch c := act.Cmd.(type) {
		case FocusAgent:
			if c.ID == n.Told && !there {
				continue
			}
		case AskMergeWithAgent:
			if there && st == Working {
				continue
			}
		}
		acts = append(acts, act)
	}
	n.Actions = acts
	if !there {
		n.Told = ""
	}
	return n
}
