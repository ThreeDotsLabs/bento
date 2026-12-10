package core

import (
	"cmp"
	"strconv"
)

type WorkingAgent struct {
	ID     ID
	PaneID ID
	Name   string
	Title  string
}

func (s *State) WorkingIn(wt, not ID) (w WorkingAgent, ok bool) {
	for i := range s.Agents {
		ag := &s.Agents[i]
		if ag.WorktreeID != wt || not != "" && ag.PaneID == not || s.AgentStatus(ag) != Working {
			continue
		}
		return WorkingAgent{ID: ag.ID, PaneID: ag.PaneID, Name: cmp.Or(ag.Name, string(AgentClaude)), Title: s.agentTitle(ag)}, true
	}
	return WorkingAgent{}, false
}

func (w WorkingAgent) Here() string {
	return w.Name + " is working here: files change under it"
}

func (w WorkingAgent) In(where string, files int) string {
	what := "files change"
	switch {
	case files == 1:
		what = "1 file changes"
	case files > 1:
		what = strconv.Itoa(files) + " files change"
	}
	return w.Name + " is working in " + where + ": " + what + " under it"
}

func (w WorkingAgent) Who() string {
	if w.Title != "" && w.Title != w.Name {
		return w.Name + " (" + w.Title + ")"
	}
	return w.Name
}

func (w WorkingAgent) Told(working bool) string {
	if working {
		return w.Who() + " was told on its card and is resolving them."
	}
	return w.Who() + " was told on its card."
}

func (s *State) NamedAgent(id ID) (WorkingAgent, bool) {
	for i := range s.Agents {
		if ag := &s.Agents[i]; ag.ID == id {
			return WorkingAgent{ID: ag.ID, PaneID: ag.PaneID, Name: cmp.Or(ag.Name, string(AgentClaude)), Title: s.agentTitle(ag)}, true
		}
	}
	return WorkingAgent{}, false
}

func (s *State) MergeAgentTask(wt, not ID, rebase bool, ref, branch string) string {
	_, works := s.WorkingIn(wt, not)
	return s.Settings.Freshness.AgentTaskFor(rebase, ref, branch, works)
}
