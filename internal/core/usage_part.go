package core

import (
	"strings"
	"time"
)

func (l UsageLimit) Weekly() bool {
	return l.Kind == "weekly_all" || l.Kind == "weekly_scoped"
}

func weeklyKey(key string) bool {
	return key == "weekly_all" || strings.HasPrefix(key, "weekly_scoped")
}

func (l UsageLimit) running(now time.Time) bool {
	return l.ResetsAt.IsZero() || now.Before(l.ResetsAt)
}

func (s *State) AgentPart(agentID ID, now time.Time) (percent float64, limit UsageLimit, account ID, ok bool) {
	ag := s.agent(agentID)
	if ag == nil {
		return 0, UsageLimit{}, "", false
	}
	acc, has := s.PaneAccount(ag.PaneID)
	if !has {
		return 0, UsageLimit{}, "", false
	}
	percent, limit, ok = s.partOn(acc.ID, agentID, now)
	return percent, limit, acc.ID, ok
}

func (s *State) AgentShare(agentID ID, now time.Time) AccountShare {
	return s.agentShare(agentID, now, false)
}

func (s *State) AgentShareHere(agentID ID, now time.Time) AccountShare {
	return s.agentShare(agentID, now, true)
}

func (s *State) agentShare(agentID ID, now time.Time, here bool) AccountShare {
	p, lim, account, ok := s.AgentPart(agentID, now)
	if !ok {
		return s.weeklyShare(UsageByAgent, agentID, now, here)
	}
	var remEnvs []ID
	if lim.running(now) {
		var all float64
		all, remEnvs = s.Usage.shareOf(account, lim, UsageByAgent, agentID, false)
		if here && len(remEnvs) > 0 {
			local, _ := s.Usage.shareOf(account, lim, UsageByAgent, agentID, true)
			p, remEnvs = max(0, p-(all-local)), nil
		}
	}
	return AccountShare{AccountID: account, Limit: lim, Percent: p, RemEnvs: remEnvs}
}

func (s *State) partOn(account, agentID ID, now time.Time) (percent float64, limit UsageLimit, ok bool) {
	return s.largestAgentPart(account, agentID, now, func(l UsageLimit) float64 {
		return s.partOf(account, l, agentID, now)
	})
}

func (s *State) largestAgentPart(account, agentID ID, now time.Time, part func(UsageLimit) float64) (percent float64, limit UsageLimit, ok bool) {
	if ag := s.agent(agentID); ag != nil && ag.Model != "" {
		model := ag.Model
		percent, limit, ok = s.largestPartOf(account, now, func(l UsageLimit) bool { return l.DrawnOnBy(model) }, part)
		if ok {
			return percent, limit, ok
		}
	}
	return s.largestPart(account, now, part)
}

func (s *State) largestPart(account ID, now time.Time, part func(UsageLimit) float64) (percent float64, limit UsageLimit, ok bool) {
	return s.largestPartOf(account, now, nil, part)
}

func (s *State) largestPartOf(account ID, now time.Time, in func(UsageLimit) bool, part func(UsageLimit) float64) (percent float64, limit UsageLimit, ok bool) {
	for _, l := range s.AccountMeter(account).Limits {
		if !l.Weekly() || in != nil && !in(l) {
			continue
		}
		if !l.running(now) {
			l.Percent = 0
		}
		p := part(l)
		if !ok || p > percent || (p == percent && l.Percent > limit.Percent) {
			percent, limit, ok = p, l, true
		}
	}
	return percent, limit, ok
}

func (s *State) partOf(account ID, l UsageLimit, agentID ID, now time.Time) float64 {
	var share float64
	if l.running(now) {
		share = s.Usage.ShareOf(account, l, UsageByAgent, agentID)
	}
	return share + s.waitingPart(account, l.Key(), agentID)
}

func (s *State) waitingPart(account ID, limitKey string, agentID ID) float64 {
	rate, ok := s.UsageRate(account, limitKey)
	if !ok {
		return 0
	}
	var weight float64
	for _, sp := range s.Usage.Pending {
		if sp.AccountID == account && sp.Limit == limitKey && sp.AgentID == agentID {
			weight += sp.Weight
		}
	}
	part := weight / rate
	for _, l := range s.AccountMeter(account).Limits {
		if l.Key() == limitKey {
			part = min(part, max(0, 100-l.Percent))
		}
	}
	return part
}

const (
	usageSlot       = 5 * time.Minute
	usageLatelyKeep = 12 * time.Hour
)

type UsageLately struct {
	AgentID   ID          `json:"agentId"`
	AccountID ID          `json:"accountId"`
	Limit     string      `json:"limit"`
	Slots     []UsageSlot `json:"slots"`
}

type UsageSlot struct {
	Slot    int64   `json:"slot"`
	Percent float64 `json:"percent"`
}

func slotOf(at time.Time) int64 { return at.Unix() / int64(usageSlot/time.Second) }

func slotTime(slot int64) time.Time { return time.Unix(slot*int64(usageSlot/time.Second), 0) }

func (s *State) agentUsed(account ID, lim UsageLimit, agentID ID, percent float64, had bool, now time.Time) {
	if agentID == "" || percent <= 0 || !had || !lim.Weekly() {
		return
	}
	s.whileCounts(account, lim, agentID, percent, now)
	series := s.latelyOf(agentID, account, lim.Key())
	if series == nil {
		s.UsageLately = append(s.UsageLately, UsageLately{AgentID: agentID, AccountID: account, Limit: lim.Key()})
		series = &s.UsageLately[len(s.UsageLately)-1]
	}
	oldest := slotOf(now.Add(-usageLatelyKeep))
	kept := series.Slots[:0]
	for _, sl := range series.Slots {
		if sl.Slot >= oldest {
			kept = append(kept, sl)
		}
	}
	series.Slots = kept
	slot := slotOf(now)
	if n := len(series.Slots); n > 0 && series.Slots[n-1].Slot == slot {
		series.Slots[n-1].Percent += percent
		return
	}
	series.Slots = append(series.Slots, UsageSlot{Slot: slot, Percent: percent})
}

func (s *State) latelyOf(agentID, account ID, limitKey string) *UsageLately {
	for i := range s.UsageLately {
		if l := &s.UsageLately[i]; l.AgentID == agentID && l.AccountID == account && l.Limit == limitKey {
			return l
		}
	}
	return nil
}

func (s *State) pruneLately(now time.Time) {
	oldest := slotOf(now.Add(-usageLatelyKeep))
	kept := s.UsageLately[:0]
	for _, l := range s.UsageLately {
		if n := len(l.Slots); n > 0 && l.Slots[n-1].Slot >= oldest {
			kept = append(kept, l)
		}
	}
	s.UsageLately = kept
}

func (s *State) usedWithin(account ID, limitKey string, agentID ID, window time.Duration, now time.Time) (percent float64, since time.Time) {
	series := s.latelyOf(agentID, account, limitKey)
	if series == nil {
		return 0, time.Time{}
	}
	from := slotOf(now.Add(-window))
	for _, sl := range series.Slots {
		if sl.Slot < from {
			continue
		}
		if since.IsZero() {
			since = slotTime(sl.Slot)
		}
		percent += sl.Percent
	}
	return percent, since
}

func (s *State) AgentUsedWithin(agentID ID, window time.Duration, now time.Time) (percent float64, limit UsageLimit, since time.Time, ok bool) {
	ag := s.agent(agentID)
	if ag == nil {
		return 0, UsageLimit{}, time.Time{}, false
	}
	acc, has := s.PaneAccount(ag.PaneID)
	if !has {
		return 0, UsageLimit{}, time.Time{}, false
	}
	percent, limit, since, ok = s.usedWithinOn(acc.ID, agentID, window, now)
	return percent, limit, since, ok
}

func (s *State) usedWithinOn(account, agentID ID, window time.Duration, now time.Time) (percent float64, limit UsageLimit, since time.Time, ok bool) {
	percent, limit, ok = s.largestAgentPart(account, agentID, now, func(l UsageLimit) float64 {
		used, _ := s.usedWithin(account, l.Key(), agentID, window, now)
		return used + s.waitingPart(account, l.Key(), agentID)
	})
	if ok {
		_, since = s.usedWithin(account, limit.Key(), agentID, window, now)
	}
	return percent, limit, since, ok
}

func (s *State) foldEndedShares(account ID, prev, cur []UsageLimit, now time.Time) {
	for _, sh := range s.Usage.Shares {
		if sh.AgentID == "" || sh.Percent <= 0 || !weeklyKey(sh.Limit) || !shareEnds(sh, account, prev, cur, now) {
			continue
		}
		ag := s.agent(sh.AgentID)
		if ag == nil {
			continue
		}
		if ag.UsedBefore == nil {
			ag.UsedBefore = map[string]float64{}
		}
		ag.UsedBefore[sh.Limit] += sh.Percent
	}
}

func shareEnds(sh UsageShare, account ID, prev, cur []UsageLimit, now time.Time) bool {
	if !sh.ResetsAt.IsZero() && !now.Before(sh.ResetsAt) {
		return true
	}
	if sh.Account() != account {
		return false
	}
	before, had := limitOf(prev, sh.Limit)
	after, has := limitOf(cur, sh.Limit)
	return had && has && sameCycle(sh.ResetsAt, before.ResetsAt) &&
		windowMove(before.ResetsAt, after.ResetsAt, now) == windowNext
}

func (s *State) AgentUsedInTotal(agentID ID) float64 {
	ag := s.agent(agentID)
	if ag == nil {
		return 0
	}
	sums := map[string]float64{}
	for key, p := range ag.UsedBefore {
		sums[key] += p
	}
	for _, sh := range s.Usage.Shares {
		if sh.AgentID == agentID && weeklyKey(sh.Limit) {
			sums[sh.Limit] += sh.Percent
		}
	}
	for _, sp := range s.Usage.Pending {
		if sp.AgentID != agentID || !weeklyKey(sp.Limit) {
			continue
		}
		if rate, ok := s.UsageRate(sp.AccountID, sp.Limit); ok {
			sums[sp.Limit] += sp.Weight / rate
		}
	}
	var total float64
	for _, p := range sums {
		total = max(total, p)
	}
	return total
}

func (s *State) noteLimitsRead(account ID, limits []UsageLimit, at time.Time) {
	if len(limits) == 0 {
		return
	}
	if s.UsageReadAt == nil {
		s.UsageReadAt = map[ID]time.Time{}
	}
	if at.After(s.UsageReadAt[account]) {
		s.UsageReadAt[account] = at
	}
}

func (s *State) usageReadAt(account ID) time.Time {
	at := s.AccountMeter(account).At
	if read := s.UsageReadAt[account]; read.After(at) {
		at = read
	}
	return at
}

func (s *State) UsageCantMeasure(account ID, now time.Time) (since time.Time, yes bool) {
	at := s.usageReadAt(account)
	if at.IsZero() {
		return time.Time{}, true
	}
	if now.Sub(at) > UsageStaleAfter {
		return at, true
	}
	return time.Time{}, false
}

const (
	BudgetWhyOwnSignIn = "runs on its own sign-in: bento can't count or hold it"
	BudgetWhyPerToken  = "no weekly window to take a part of"
)

func (s *State) CanBudget(agentID ID) (ok bool, why string) {
	ag := s.agent(agentID)
	if ag == nil {
		return false, ""
	}
	acc, has := s.PaneAccount(ag.PaneID)
	return s.canBudgetOn(ag, acc, has)
}

func (s *State) CanBudgetNew(spaceID ID, kind AgentKind, remEnv ID) (ok bool, why string) {
	if _, found := s.Space(spaceID); !found {
		return false, ""
	}
	if why := s.PlaceIn(remEnv).CountsUseWhy(); why != "" {
		return false, why
	}
	acc, _, has := s.SpaceAccount(spaceID, kind)
	if !has {
		acc, has = s.DefaultAccount(kind)
	}
	if !has {
		return false, BudgetWhyOwnSignIn
	}
	if acc.Kind != AccountPlan {
		return false, BudgetWhyPerToken
	}
	return true, ""
}

func (s *State) canBudgetOn(ag *Agent, acc Account, has bool) (ok bool, why string) {
	if !has || !s.canHoldOn(ag, acc) {
		return false, BudgetWhyOwnSignIn
	}
	if acc.Kind != AccountPlan {
		return false, BudgetWhyPerToken
	}
	return true, ""
}

func (s *State) canHold(ag *Agent) bool {
	acc, ok := s.PaneAccount(ag.PaneID)
	return ok && s.canHoldOn(ag, acc)
}

func (s *State) canHoldOn(ag *Agent, acc Account) bool { return true }
