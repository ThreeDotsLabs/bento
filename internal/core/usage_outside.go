package core

import (
	"slices"
	"time"
)

type CountOutsideTokens struct {
	AccountID ID
	Agent     AgentKind
	Session   string
	Model     string
	Tokens    Tokens
	At        time.Time
}

func (CountOutsideTokens) isCommand() {}

func (a *applier) applyUsageOutside(cmd Command) error {
	switch c := cmd.(type) {
	case CountOutsideTokens:
		return a.countOutsideTokens(c)
	case ReportOutsideReader:
		return a.reportOutsideReader(c)
	}
	return ErrUnknownCommand
}

func (a *applier) countOutsideTokens(c CountOutsideTokens) error {
	account := c.AccountID
	ag := a.s.agentOfSession(c.Agent, c.Session)
	if ag != nil {
		if acc, ok := a.s.PaneAccount(ag.PaneID); ok {
			account = acc.ID
		} else {
			ag = nil
		}
	}
	if _, ok := a.s.Account(account); !ok {
		return nil
	}
	weight := TokenWeight(c.Model, c.Tokens)
	if weight <= 0 {
		return nil
	}
	at := c.At
	if at.IsZero() {
		at = a.now
	}
	spend := UsageSpend{AccountID: account, Source: UsageSourceTerminal, Program: AgentKind(c.Agent.Name()), Weight: weight}
	if ag != nil {
		spend = a.s.spendOf(account, ag, weight)
	}
	if at.Before(a.s.usageReadAt(account).Add(-UsageStaleAfter)) {
		a.s.Usage.takeLate(a.s, spend, c.Model, at)
	} else {
		a.s.Usage.addSpend(a.s, spend, c.Model)
	}
	a.recordOutsideTokens(spend, c.Model, c.Tokens, at)
	a.emit(AccountUsageChanged{AccountID: account})
	if ag != nil {
		a.judgeUsage(a.now)
	}
	return nil
}

func (s *State) agentOfSession(kind AgentKind, session string) *Agent {
	if session == "" {
		return nil
	}
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			for k := range s.Spaces[i].Worktrees[j].Tabs {
				tab := &s.Spaces[i].Worktrees[j].Tabs[k]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					if p.SessionID != session || p.AgentID == "" {
						continue
					}
					if ag := s.agent(p.AgentID); ag != nil && AgentKindOfName(ag.Name).Name() == kind.Name() {
						return ag
					}
				}
			}
		}
	}
	return nil
}

func (u *Usage) takeLate(s *State, sp UsageSpend, model string, at time.Time) {
	for _, l := range s.AccountMeter(sp.AccountID).Limits {
		if !l.DrawnOnBy(model) || !l.running(at) || at.Before(l.ResetsAt.Add(-l.Length())) {
			continue
		}
		rate, ok := s.UsageRate(sp.AccountID, l.Key())
		if !ok {
			continue
		}
		to := UsageShare{AccountID: sp.AccountID, Limit: l.Key(), ResetsAt: l.ResetsAt, AgentID: sp.AgentID, WorktreeID: sp.WorktreeID, SpaceID: sp.SpaceID, Title: sp.Title, Source: sp.Source, Program: sp.Program, RemEnv: sp.RemEnv}
		want := sp.Weight / rate
		for _, from := range []UsageSource{UsageSourceElsewhere, UsageSourceUntold} {
			want -= u.moveShare(sp.AccountID, l, from, to, want)
		}
	}
}

func (u *Usage) moveShare(account ID, lim UsageLimit, from UsageSource, to UsageShare, percent float64) float64 {
	if percent <= 0 {
		return 0
	}
	i := slices.IndexFunc(u.Shares, func(sh UsageShare) bool {
		return sh.AgentID == "" && sh.Source == from && sh.Account() == account && sh.Limit == lim.Key() && sameCycle(sh.ResetsAt, lim.ResetsAt)
	})
	if i < 0 {
		return 0
	}
	moved := min(percent, u.Shares[i].Percent)
	if moved <= 0 {
		return 0
	}
	u.Shares[i].Percent -= moved
	to.Percent = moved
	u.addShare(to)
	return moved
}
