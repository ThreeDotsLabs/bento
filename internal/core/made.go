package core

import (
	"slices"
	"time"
)

type MadeCommit struct {
	OID      string    `json:"oid"`
	By       string    `json:"by"`
	Agent    ID        `json:"agent,omitempty"`
	Approved time.Time `json:"approved,omitzero"`
}

const MaxMade = 500

type AgentCommitted struct {
	AgentID  ID
	OIDs     []string
	Approved time.Time
}

func (AgentCommitted) isCommand() {}

func (wt Worktree) MadeBy(oid string) (string, bool) {
	for i := len(wt.Made) - 1; i >= 0; i-- {
		if wt.Made[i].OID == oid {
			return wt.Made[i].By, true
		}
	}
	return "", false
}

func (a *applier) agentCommitted(c AgentCommitted) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	_, wt := a.s.worktree(ag.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", ag.WorktreeID}
	}
	added := false
	for _, oid := range c.OIDs {
		if oid == "" || slices.ContainsFunc(wt.Made, func(m MadeCommit) bool { return m.OID == oid }) {
			continue
		}
		wt.Made = append(wt.Made, MadeCommit{OID: oid, By: ag.Name, Agent: ag.ID, Approved: c.Approved})
		added = true
	}
	if n := len(wt.Made); n > MaxMade {
		wt.Made = slices.Clone(wt.Made[n-MaxMade:])
	}
	if added {
		a.emit(ChangesChanged{wt.ID})
	}
	return nil
}
