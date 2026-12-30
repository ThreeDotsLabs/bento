package core

import "slices"

func (k ApprovalKind) Removes() bool {
	switch k {
	case KindRemoveWorktree, KindKillAgent, KindInterrupt, KindCloseTab, KindCloseSpace, KindRemoveRemEnv, KindRemoveRemEnvServer:
		return true
	}
	return false
}

func (s *State) RemovesFirst(c ApprovalCard) []ApprovalItem {
	if !c.Open() || c.IsShip() {
		return c.Items
	}
	outOfOrder := false
	for i := range c.Items {
		if i > 0 && c.Items[i].Kind.Removes() && !c.Items[i-1].Kind.Removes() {
			outOfOrder = true
		}
	}
	if !outOfOrder {
		return c.Items
	}
	for i, it := range c.Items {
		if !it.Kind.Removes() {
			continue
		}
		place := s.rowPlace(it)
		if place == "" {
			continue
		}
		if slices.ContainsFunc(c.Items[:i], func(o ApprovalItem) bool {
			return (o.Kind == KindMoveChanges || o.Kind == KindMoveAgent) && (s.rowPlace(o) == place || ID(o.Param("into")) == place)
		}) {
			return c.Items
		}
	}
	first := make([]ApprovalItem, 0, len(c.Items))
	for _, removes := range []bool{true, false} {
		for _, it := range c.Items {
			if it.Kind.Removes() == removes {
				first = append(first, it)
			}
		}
	}
	return first
}

func (s *State) rowPlace(it ApprovalItem) ID {
	if wt := it.Param("worktree"); wt != "" {
		return ID(wt)
	}
	if ag, ok := s.Agent(ID(it.Param("agent"))); ok {
		return ag.WorktreeID
	}
	return ""
}

func SharedPrompt(rows []ApprovalItem, alone func(ID) bool) (text string, lead ID) {
	shares := func(it ApprovalItem) bool {
		_, newer := it.Newer["text"]
		return it.Kind == KindSendPrompt && !newer && it.Param("text") != "" && !IsPRSend(it) && len(PromptNotes(it)) == 0 && !alone(it.ID)
	}
	for i, it := range rows {
		if !shares(it) {
			continue
		}
		for _, o := range rows[i+1:] {
			if o.Param("text") != it.Param("text") || !shares(o) {
				continue
			}
			text, lead = it.Param("text"), it.ID
			for _, r := range rows[i:] {
				if !r.Off && r.Param("text") == text && shares(r) {
					return text, r.ID
				}
			}
			return text, lead
		}
	}
	return "", ""
}
