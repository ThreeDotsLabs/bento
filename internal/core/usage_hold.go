package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type HoldKind string

const (
	HoldBudget HoldKind = "budget"
	HoldPace   HoldKind = "pace"
	HoldWhile  HoldKind = "while"
	HoldByHand HoldKind = "hand"
)

var holdKinds = []HoldKind{HoldBudget, HoldPace, HoldWhile, HoldByHand}

type HoldReason struct {
	Kind      HoldKind     `json:"kind"`
	Since     time.Time    `json:"since"`
	AccountID ID           `json:"accountId,omitempty"`
	Limit     string       `json:"limit,omitempty"`
	Week      time.Time    `json:"week,omitzero"`
	Percent   int          `json:"percent,omitempty"`
	BudgetID  ID           `json:"budgetId,omitempty"`
	Period    BudgetPeriod `json:"period,omitempty"`
	Rule      UsageRuleID  `json:"rule,omitempty"`
	Hours     int          `json:"hours,omitempty"`
	Until     time.Time    `json:"until,omitzero"`
}

type HoldPhase string

const (
	HoldOver  HoldPhase = "over"
	HoldWaits HoldPhase = "waits"
	HoldEnded HoldPhase = "ended"
	HoldFree  HoldPhase = "free"
)

type UsageHold struct {
	Reasons    []HoldReason `json:"reasons,omitempty"`
	Since      time.Time    `json:"since"`
	Phase      HoldPhase    `json:"phase"`
	Broke      time.Time    `json:"broke,omitzero"`
	Kept       bool         `json:"kept,omitempty"`
	WaitsSince time.Time    `json:"waitsSince,omitzero"`
	Line       string       `json:"line,omitempty"`
	Was        []HoldReason `json:"was,omitempty"`
	Freed      time.Time    `json:"freed,omitzero"`
	FreedBy    HoldFreedBy  `json:"freedBy,omitempty"`
}

type HoldFreedBy string

const (
	FreedByReset    HoldFreedBy = "reset"
	FreedByWhileEnd HoldFreedBy = "while-ended"
	FreedByAnswer   HoldFreedBy = "answer"
)

type HeldSpan struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}

type UsageSaid struct {
	NearBudget     float64                 `json:"nearBudget,omitempty"`
	NearBudgetWeek time.Time               `json:"nearBudgetWeek,omitzero"`
	Told           map[UsageRuleID]bool    `json:"told,omitempty"`
	Near           map[UsageRuleID]float64 `json:"near,omitempty"`
	SentAt         time.Time               `json:"sentAt,omitzero"`
	SentMayUse     float64                 `json:"sentMayUse,omitempty"`
	SentBudget     int                     `json:"sentBudget,omitempty"`
}

func (ag *Agent) said() *UsageSaid {
	if ag.UsageSaid == nil {
		ag.UsageSaid = &UsageSaid{}
	}
	return ag.UsageSaid
}

func (h *UsageHold) has(kind HoldKind) bool {
	_, ok := h.reason(kind)
	return ok
}

func (h *UsageHold) reason(kind HoldKind) (HoldReason, bool) {
	if h == nil {
		return HoldReason{}, false
	}
	for _, r := range h.Reasons {
		if r.Kind == kind {
			return r, true
		}
	}
	return HoldReason{}, false
}

func (h *UsageHold) Holds() bool { return h != nil && len(h.Reasons) > 0 }

func (h *UsageHold) ByYou() bool {
	return h != nil && len(h.Reasons) == 1 && h.Reasons[0].Kind == HoldByHand
}

func (h *UsageHold) Asks() bool {
	return h.Holds() && !h.ByYou() && (h.Phase == HoldWaits || h.Phase == HoldEnded)
}

const HoldWaitFor = 10 * time.Minute

func (h *UsageHold) WaitsUntil() time.Time {
	if !h.Holds() || h.ByYou() || h.Phase != HoldWaits || h.WaitsSince.IsZero() {
		return time.Time{}
	}
	return h.WaitsSince.Add(HoldWaitFor)
}

func (h *UsageHold) EndSentence() string {
	if h.ByYou() {
		return ""
	}
	return HeldEndSentence(h.Sentence())
}

func HeldEndSentence(sentence string) string {
	if sentence == "" {
		return ""
	}
	return fmt.Sprintf("bento held this request for %d min ", int(HoldWaitFor/time.Minute)) + strings.TrimPrefix(sentence, "bento: held ")
}

func (h *UsageHold) Sentence() string {
	if !h.Holds() {
		return ""
	}
	r := h.Reasons[0]
	switch r.Kind {
	case HoldBudget:
		of := weekWords(r.Limit)
		if r.Period == BudgetInTotal {
			of = "a week in total"
		}
		return fmt.Sprintf("bento: held at its budget, %d%% of %s. Allow more in bento.", r.Percent, of)
	case HoldPace:
		return fmt.Sprintf("bento: held for using %s of %s %s. Allow more in bento.", partOfWeek(r.Percent), weekWords(r.Limit), withinWords(r.Hours))
	case HoldWhile:
		return "bento: held by the budget for all agents until " + r.Until.Format("15:04") + ". Allow more in bento."
	}
	return "bento: held by its user. Let it go on in bento."
}

func (r HoldReason) how() string {
	switch r.Kind {
	case HoldBudget:
		return "at your budget of " + Budget{Percent: r.Percent, Period: r.Period}.Words()
	case HoldPace:
		return "for using " + partOfWeek(r.Percent) + " of a week " + withinWords(r.Hours)
	case HoldWhile:
		return "with its budget for a while"
	}
	return "by hand"
}

type UsageHoldChanged struct {
	AgentID     ID
	PaneID      ID
	Wait        bool
	Sentence    string
	WaitsUntil  time.Time
	EndSentence string
}

func holdEvent(ag *Agent) UsageHoldChanged {
	return UsageHoldChanged{AgentID: ag.ID, PaneID: ag.PaneID, Wait: ag.Hold.Holds(), Sentence: ag.Hold.Sentence(),
		WaitsUntil: ag.Hold.WaitsUntil(), EndSentence: ag.Hold.EndSentence()}
}

func (UsageHoldChanged) isEvent() {}

type UsageToldKind int

const (
	UsageToldNearBudget UsageToldKind = iota
	UsageToldPace
	UsageToldNearPace
	UsageToldNearWhile
)

type UsageTold struct {
	Kind      UsageToldKind
	AccountID ID
	AgentIDs  []ID
	Title     string
	Body      string
}

func (UsageTold) isEvent() {}

func (a *applier) tell(kind UsageToldKind, account ID, agents []ID, n Notice) {
	_ = a.apply(AddNotice{Notice: n})
	a.emit(UsageTold{Kind: kind, AccountID: account, AgentIDs: agents, Title: n.Title, Body: n.Body})
}

func (s *State) HoldWait(paneID ID) (until time.Time, sentence string) {
	ag := s.agentByPane(paneID)
	if ag == nil {
		return time.Time{}, ""
	}
	ev := holdEvent(ag)
	return ev.WaitsUntil, ev.EndSentence
}

func (s *State) HoldsRequests(paneID ID) (sentence string, yes bool) {
	ag := s.agentByPane(paneID)
	if ag == nil || !ag.Hold.Holds() {
		return "", false
	}
	return ag.Hold.Sentence(), true
}

func (a *applier) answerLine(kind HoldKind, owns func(*Agent) bool, line func(HoldReason) string) {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if r, held := ag.Hold.reason(kind); held && owns(ag) {
			ag.Hold.Line = line(r)
		}
	}
}

func sameReason(x, y HoldReason) bool {
	if x.Rule != y.Rule {
		return false
	}
	return x.Kind == y.Kind
}

func (a *applier) settleHold(ag *Agent, reasons []HoldReason, by HoldFreedBy, now time.Time) {
	slices.SortStableFunc(reasons, func(x, y HoldReason) int {
		return slices.Index(holdKinds, x.Kind) - slices.Index(holdKinds, y.Kind)
	})
	h := ag.Hold
	var was []HoldReason
	var phase HoldPhase
	if h != nil {
		was, phase = h.Reasons, h.Phase
	}
	switch {
	case h == nil && len(reasons) == 0:
		return
	case h == nil:
		ag.Hold = &UsageHold{Reasons: reasons, Since: now, Phase: HoldOver}
	case len(reasons) > 0:
		if h.Phase == HoldFree {
			h.Phase, h.Since, h.Was, h.Freed, h.FreedBy = HoldEnded, now, nil, time.Time{}, ""
		}
		h.Reasons, h.Line = reasons, ""
	case h.Phase == HoldFree:
		return
	case h.Phase == HoldEnded:
		ag.LastHeld = &HeldSpan{From: h.Since, Until: now}
		if h.Line == "" && len(was) > 0 {
			h.Line = fmt.Sprintf("Go on. bento held you %s from %s to %s.", was[0].how(), usageClock(h.Since, now), usageClock(now, now))
		}
		h.Phase, h.Was, h.Reasons, h.Freed, h.FreedBy = HoldFree, was, nil, now, by
		h.Broke, h.Kept = time.Time{}, false
	default:
		ag.LastHeld = &HeldSpan{From: h.Since, Until: now}
		ag.Hold = nil
	}
	if ag.Hold != nil && ag.Hold.Phase == phase && slices.Equal(ag.Hold.Reasons, was) {
		return
	}
	a.emit(holdEvent(ag))
}
