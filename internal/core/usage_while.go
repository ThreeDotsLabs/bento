package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type BudgetWhile struct {
	Started time.Time        `json:"started"`
	Until   time.Time        `json:"until"`
	Percent int              `json:"percent"`
	Counts  []WhileCount     `json:"counts,omitempty"`
	More    map[ID]int       `json:"more,omitempty"`
	Reached map[ID]time.Time `json:"reached,omitempty"`
	Warned  map[ID]int       `json:"warned,omitempty"`
}

type WhileCount struct {
	AccountID ID      `json:"accountId"`
	Limit     string  `json:"limit"`
	Used      float64 `json:"used,omitempty"`
	Before    float64 `json:"before,omitempty"`
	Stood     float64 `json:"stood"`
}

type StartBudgetWhile struct {
	Until   time.Time
	Percent int
}

type EndBudgetWhile struct{}

type RestoreBudgetWhile struct{ While BudgetWhile }

type AllowWhileMore struct{ AccountID ID }

func (StartBudgetWhile) isCommand()   {}
func (EndBudgetWhile) isCommand()     {}
func (RestoreBudgetWhile) isCommand() {}
func (AllowWhileMore) isCommand()     {}

func (a *applier) applyBudgetWhile(cmd Command) error {
	switch c := cmd.(type) {
	case StartBudgetWhile:
		return a.startWhile(c)
	case EndBudgetWhile:
		return a.endWhileNow()
	case RestoreBudgetWhile:
		if a.s.While != nil {
			return ValidationError{"a budget for a while runs already, until " + usageClock(a.s.While.Until, a.now)}
		}
		w := c.While
		a.s.While = &w
		a.emit(BudgetsChanged{})
		a.judgeUsage(a.now)
		return nil
	case AllowWhileMore:
		w := a.s.While
		if w == nil {
			return ValidationError{"no budget for a while runs"}
		}
		if w.More == nil {
			w.More = map[ID]int{}
		}
		had := w.Percent + w.More[c.AccountID]
		more := allowedTo(had, a.s.whileUsed(c.AccountID), AllowMore) - had
		w.More[c.AccountID] += more
		if mayUse := w.Percent + w.More[c.AccountID]; a.s.whileUsed(c.AccountID) >= float64(mayUse)*4/5 {
			w.warned(c.AccountID, mayUse)
		}
		a.answerLine(HoldWhile, func(ag *Agent) bool {
			acc, ok := a.s.PaneAccount(ag.PaneID)
			return ok && acc.ID == c.AccountID
		}, func(r HoldReason) string {
			return fmt.Sprintf("Go on. bento's budget for a while held you from %s; %d%% more is allowed.", usageClock(r.Since, a.now), more)
		})
		a.emit(BudgetsChanged{})
		a.judgeUsage(a.now)
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) startWhile(c StartBudgetWhile) error {
	if w := a.s.While; w != nil {
		return ValidationError{"a budget for a while runs already, until " + usageClock(w.Until, a.now) + ": end it first"}
	}
	if c.Percent < 1 || c.Percent > 100 {
		return ValidationError{"A budget for a while is between 1 and 100% of a week."}
	}
	if !c.Until.After(a.now) {
		return ValidationError{"A budget for a while ends at a time to come."}
	}
	w := &BudgetWhile{Started: a.now, Until: c.Until, Percent: c.Percent}
	for _, acc := range a.s.usageAccounts() {
		for _, l := range a.s.AccountMeter(acc.ID).Limits {
			if l.Weekly() && l.running(a.now) {
				w.Counts = append(w.Counts, WhileCount{AccountID: acc.ID, Limit: l.Key(), Stood: l.Percent, Before: a.s.agentsWaiting(acc.ID, l.Key())})
			}
		}
	}
	a.s.While = w
	a.emit(BudgetsChanged{})
	a.judgeUsage(a.now)
	body := fmt.Sprintf("all agents together, %d%% of a week on each account", w.Percent)
	if but := UnlimitedWords(a.s.UnlimitedAgents()); but != "" {
		body += " · " + but
	}
	return a.apply(AddNotice{Notice: Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Title:   "Budget until " + usageClock(w.Until, a.now) + " started",
		Body:    body,
		Actions: []NoticeAction{{Label: "End Now", Cmd: EndBudgetWhile{}}}}})
}

func (s *State) usageAccounts() []Account {
	out := []Account{s.terminalSignIn(AgentClaude), s.terminalSignIn(AgentCodex)}
	for _, acc := range s.Settings.Accounts {
		if acc.Way != WayTerminal {
			out = append(out, acc)
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		out = append(out, sp.Accounts...)
	}
	if s.OpencodeGoInUse() || !s.AccountMeter(OpencodeOwnSignIn).At.IsZero() {
		out = append(out, OpencodeGoAccount())
	}
	return out
}

func (s *State) agentsWaiting(account ID, limitKey string) float64 {
	var weight float64
	for _, sp := range s.Usage.Pending {
		if sp.AccountID == account && sp.Limit == limitKey && sp.AgentID != "" && !s.Unlimited(sp.AgentID) {
			weight += sp.Weight
		}
	}
	return weight
}

func (w *BudgetWhile) count(account ID, limitKey string) *WhileCount {
	for i := range w.Counts {
		if c := &w.Counts[i]; c.AccountID == account && c.Limit == limitKey {
			return c
		}
	}
	return nil
}

func (s *State) whileCounts(account ID, lim UsageLimit, agentID ID, percent float64, now time.Time) {
	w := s.While
	if w == nil || now.Before(w.Started) || !now.Before(w.Until) || s.Unlimited(agentID) {
		return
	}
	c := w.count(account, lim.Key())
	if c == nil {
		was, _ := limitOf(s.AccountMeter(account).Limits, lim.Key())
		w.Counts = append(w.Counts, WhileCount{AccountID: account, Limit: lim.Key(), Stood: was.Percent})
		c = &w.Counts[len(w.Counts)-1]
	}
	since := 1.0
	if waiting := s.agentsWaiting(account, lim.Key()); c.Before > 0 && waiting > 0 {
		since = max(0, waiting-c.Before) / waiting
	}
	c.Used += percent * since
}

func (s *State) whileRead() {
	if s.While == nil {
		return
	}
	for i := range s.While.Counts {
		if c := &s.While.Counts[i]; c.Before > 0 && s.agentsWaiting(c.AccountID, c.Limit) < c.Before {
			c.Before = 0
		}
	}
}

func (s *State) whileUsedOn(account ID) (used float64, limitKey string, ok bool) {
	if s.While == nil {
		return 0, "", false
	}
	for _, c := range s.While.Counts {
		if c.AccountID != account {
			continue
		}
		u := c.Used
		if rate, known := s.UsageRate(account, c.Limit); known {
			u += max(0, s.agentsWaiting(account, c.Limit)-c.Before) / rate
		}
		if !ok || u > used {
			used, limitKey, ok = u, c.Limit, true
		}
	}
	return used, limitKey, ok
}

func (a *applier) judgeWhile(j *agentJudge, run *judgeRun) (ended bool) {
	w := a.s.While
	if w == nil || !j.can || a.s.Unlimited(j.ag.ID) {
		_, held := j.reason(HoldWhile)
		j.drop(HoldWhile)
		return held && run.ended != nil
	}
	used, key, _ := a.s.whileUsedOn(j.account)
	if used < float64(w.Percent+w.More[j.account]) {
		j.drop(HoldWhile)
		delete(w.Reached, j.account)
		return false
	}
	if old, held := j.reason(HoldWhile); held {
		old.Until = w.Until
		j.put(old)
		return false
	}
	if j.blind {
		return false
	}
	if _, reached := w.Reached[j.account]; !reached {
		if w.Reached == nil {
			w.Reached = map[ID]time.Time{}
		}
		w.Reached[j.account] = j.now
		a.emit(BudgetsChanged{})
	}
	j.put(HoldReason{Kind: HoldWhile, Since: j.now, AccountID: j.account, Limit: key, Percent: w.Percent, Until: w.Until})
	return false
}

func (s *State) whileUsed(account ID) float64 {
	used, _, _ := s.whileUsedOn(account)
	return used
}

func (w *BudgetWhile) warned(account ID, mayUse int) {
	if w.Warned == nil {
		w.Warned = map[ID]int{}
	}
	w.Warned[account] = mayUse
}

func (a *applier) warnNearWhile(run *judgeRun) {
	w := a.s.While
	if w == nil {
		return
	}
	for _, acc := range a.s.usageAccounts() {
		used, _, ok := a.s.whileUsedOn(acc.ID)
		mayUse := w.Percent + w.More[acc.ID]
		if !ok || used < float64(mayUse)*4/5 || used >= float64(mayUse) || w.Warned[acc.ID] == mayUse {
			continue
		}
		if _, blind := a.s.UsageCantMeasure(acc.ID, run.now); blind {
			continue
		}
		w.warned(acc.ID, mayUse)
		until := usageClock(w.Until, run.now)
		n := Notice{Kind: UsageWarnNotice, AccountID: acc.ID,
			Title: fmt.Sprintf("bento's agents have used %s of their %d%% until %s", wholePercent(used), mayUse, until),
			Body: fmt.Sprintf("on %s, since %s. At %d%% bento holds every agent on it before its next request, and asks you once for all.",
				acc.Name, usageClock(w.Started, run.now), mayUse),
			Actions: []NoticeAction{
				{Label: fmt.Sprintf("Allow %d%% More for All", AllowMore), Cmd: AllowWhileMore{AccountID: acc.ID}},
				{Label: "End It Now", Cmd: EndBudgetWhile{}, Plain: true},
				{Label: "Open Usage", Cmd: OpenUsageTab{}, Plain: true},
				{Label: "Not Now", Cmd: NotNow{}, Quiet: true},
			}}
		a.tell(UsageToldNearWhile, acc.ID, nil, n)
	}
}

func (a *applier) whileEnds(run *judgeRun) {
	a.s.whileRead()
	if w := a.s.While; w != nil && !run.now.Before(w.Until) {
		a.endWhile(run, w.Until)
	}
}

func (a *applier) endWhile(run *judgeRun, at time.Time) {
	w := a.s.While
	a.answerLine(HoldWhile, func(*Agent) bool { return true }, func(r HoldReason) string {
		return fmt.Sprintf("Go on. bento's budget for a while held you from %s to %s.", usageClock(r.Since, run.now), usageClock(at, run.now))
	})
	for _, ag := range a.s.heldBy(HoldWhile, "") {
		r, _ := ag.Hold.reason(HoldWhile)
		run.whileHeld = append(run.whileHeld, whileHeld{agent: ag.ID, account: r.AccountID})
	}
	run.ended = w
	a.s.While = nil
	a.emit(BudgetsChanged{})
}

func (a *applier) endWhileNow() error {
	w := a.s.While
	if w == nil {
		return nil
	}
	run := &judgeRun{now: a.now, endedByHand: true}
	held := a.s.heldBy(HoldWhile, "")
	a.endWhile(run, a.now)
	a.judge(run)
	n := Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Title:   "Budget until " + usageClock(w.Until, a.now) + " ended",
		Body:    "Nothing holds bento's agents together until you set another.",
		Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreBudgetWhile{While: *w}}}}
	if len(held) > 0 {
		n.Body = agentsCount(len(held)) + " " + forCount(len(held), "is", "are") + " held by it no longer. " + n.Body
	}
	return a.apply(AddNotice{Notice: n})
}

func (s *State) heldBy(kind HoldKind, account ID) []*Agent {
	var out []*Agent
	for i := range s.Agents {
		ag := &s.Agents[i]
		if r, held := ag.Hold.reason(kind); held && (account == "" || r.AccountID == account) {
			out = append(out, ag)
		}
	}
	return out
}

type whileHeld struct {
	agent   ID
	account ID
}

func (a *applier) sayWhileEnded(run *judgeRun) {
	w := run.ended
	if w == nil || run.endedByHand {
		return
	}
	n := Notice{Kind: UsageBudgetNotice, Info: true, Title: "Budget until " + usageClock(w.Until, run.now) + " ended"}
	if len(run.whileHeld) == 0 {
		n.Body, n.Until = "It held no agent.", run.now.Add(BudgetUndoFor)
		_ = a.apply(AddNotice{Notice: n})
		return
	}
	var accounts []ID
	for _, h := range run.whileHeld {
		if !slices.Contains(accounts, h.account) {
			accounts = append(accounts, h.account)
		}
	}
	var held []string
	for _, account := range accounts {
		count := 0
		for _, h := range run.whileHeld {
			if h.account == account {
				count++
			}
		}
		part := agentsCount(count) + " on " + a.s.accountName(account)
		if at, ok := w.Reached[account]; ok {
			part += " from " + usageClock(at, run.now)
		}
		held = append(held, part)
	}
	body := []string{"It held " + andList(held) + "."}
	went := 0
	var ended []*Agent
	for _, h := range run.whileHeld {
		ag := a.s.agent(h.agent)
		if ag != nil && ag.Hold == nil {
			went++
		}
		if ag != nil && ag.Hold != nil && ag.Hold.Phase == HoldFree {
			ended = append(ended, ag)
		}
	}
	if went > 0 {
		body = append(body, fmt.Sprintf("%d went on by %s at %s.", went, forCount(went, "itself", "themselves"), usageClock(w.Until, run.now)))
	}
	n.Body = strings.Join(body, " ")
	a.resumeOffer(&n, ended)
	n.Actions = append(n.Actions,
		NoticeAction{Label: "Open Usage", Cmd: OpenUsageTab{}, Plain: true},
		NoticeAction{Label: "Not Now", Cmd: NotNow{}, Quiet: true})
	_ = a.apply(AddNotice{Notice: n})
}

type WhileAccount struct {
	AccountID ID
	Name      string
	PerToken  bool
	Limit     UsageLimit
	Used      float64
	MayUse    int
	Stood     float64
	HoldsAt   float64
	PlanFirst bool
	Reached   time.Time
	Line      string
}

type WhileStatus struct {
	Started  time.Time
	Until    time.Time
	Percent  int
	Words    string
	Accounts []WhileAccount
}

func (s *State) WhileStatus(now time.Time) (WhileStatus, bool) {
	w := s.While
	if w == nil {
		return WhileStatus{}, false
	}
	st := WhileStatus{Started: w.Started, Until: w.Until, Percent: w.Percent}
	most := WhileAccount{MayUse: w.Percent}
	for _, acc := range s.usageAccounts() {
		if acc.Kind != AccountPlan {
			st.Accounts = append(st.Accounts, WhileAccount{AccountID: acc.ID, Name: acc.Name, PerToken: true, Line: whilePerToken})
			continue
		}
		used, key, ok := s.whileUsedOn(acc.ID)
		if !ok {
			continue
		}
		l, _ := limitOf(s.AccountMeter(acc.ID).Limits, key)
		c := w.count(acc.ID, key)
		wa := WhileAccount{AccountID: acc.ID, Name: acc.Name, Limit: l, Used: used, MayUse: w.Percent + w.More[acc.ID],
			Stood: c.Stood, Reached: w.Reached[acc.ID]}
		wa.HoldsAt = l.Percent + max(0, float64(wa.MayUse)-used)
		wa.PlanFirst = wa.HoldsAt >= 100
		of := strings.TrimSuffix(usedPercent(used), "%") + " of " + strconv.Itoa(wa.MayUse) + "%"
		switch {
		case !wa.Reached.IsZero():
			wa.Line = of + ": its agents are held since " + usageClock(wa.Reached, now)
		case wa.PlanFirst:
			wa.Line = of + " (the plan's own limit comes first, now " + wholePercent(l.Percent) + ")"
		default:
			wa.Line = of + " (held at " + wholePercent(wa.HoldsAt) + ", now " + wholePercent(l.Percent) + ")"
		}
		st.Accounts = append(st.Accounts, wa)
		if wa.Used > most.Used || most.AccountID == "" {
			most = wa
		}
	}
	st.Words = fmt.Sprintf("budget until %s · %s of %d%% used", usageClock(w.Until, now), strings.TrimSuffix(wholePercent(most.Used), "%"), most.MayUse)
	return st, true
}

const whilePerToken = "billed per token: not counted"

func (s *State) WhilePreview(percent int, now time.Time) []WhileAccount {
	var out []WhileAccount
	for _, acc := range s.usageAccounts() {
		if acc.Kind != AccountPlan {
			out = append(out, WhileAccount{AccountID: acc.ID, Name: acc.Name, PerToken: true, Line: whilePerToken})
			continue
		}
		_, l, ok := s.largestPart(acc.ID, now, func(l UsageLimit) float64 { return l.Percent })
		if !ok {
			continue
		}
		wa := WhileAccount{AccountID: acc.ID, Name: acc.Name, Limit: l, MayUse: percent, Stood: l.Percent, HoldsAt: l.Percent + float64(percent)}
		wa.PlanFirst = wa.HoldsAt >= 100
		wa.Line = "at " + wholePercent(wa.Stood) + ": held at " + wholePercent(wa.HoldsAt)
		if wa.PlanFirst {
			wa.Line = "at " + wholePercent(wa.Stood) + ": the plan's own limit comes first"
		}
		out = append(out, wa)
	}
	return out
}
