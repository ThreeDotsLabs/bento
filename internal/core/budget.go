package core

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type BudgetOwnerKind string

const (
	BudgetOfAgent      BudgetOwnerKind = "agent"
	BudgetOfWorktree   BudgetOwnerKind = "worktree"
	BudgetOfSpace      BudgetOwnerKind = "space"
	BudgetOfEverything BudgetOwnerKind = "everything"
)

type BudgetOwner struct {
	Kind BudgetOwnerKind `json:"kind"`
	ID   ID              `json:"id,omitempty"`
}

type BudgetPeriod string

const (
	BudgetEachWeek BudgetPeriod = "each-week"
	BudgetInTotal  BudgetPeriod = "total"
)

type Budget struct {
	ID        ID           `json:"id"`
	Owner     BudgetOwner  `json:"owner"`
	Percent   int          `json:"percent"`
	Period    BudgetPeriod `json:"period"`
	Unlimited bool         `json:"unlimited,omitempty"`
}

const unlimitedWords = "unlimited"

func (b Budget) Words() string {
	if b.Unlimited {
		return unlimitedWords
	}
	if b.Period == BudgetInTotal {
		return strconv.Itoa(b.Percent) + "% in total"
	}
	return strconv.Itoa(b.Percent) + "% a week"
}

func (b Budget) LongWords() string {
	if b.Unlimited {
		return unlimitedWords
	}
	if b.Period == BudgetInTotal {
		return strconv.Itoa(b.Percent) + "% in total"
	}
	return strconv.Itoa(b.Percent) + "% of each week"
}

func BudgetWords(b Budget, ownerName string) string {
	switch b.Owner.Kind {
	case BudgetOfAgent:
		return b.Words() + " · its own"
	case BudgetOfEverything:
		return b.Words() + " · every agent's"
	}
	return b.Words() + " · " + ownerName + "'s"
}

const BudgetParamUnlimited = "unlimited"

func StartBudgetOf(v string) (percent int, unlimited bool) {
	if v == BudgetParamUnlimited {
		return 0, true
	}
	n, _ := strconv.Atoi(v)
	return n, false
}

func StartBudgetWords(v string) string {
	percent, unlimited := StartBudgetOf(v)
	if !unlimited && percent == 0 {
		return ""
	}
	return Budget{Percent: percent, Unlimited: unlimited}.Words()
}

var BudgetRows = []int{5, 10, 25, 40}

const RaiseStep = 5

func nextRaise(percent int) (int, bool) {
	next := (percent/RaiseStep + 1) * RaiseStep
	if next > 100 {
		return 0, false
	}
	return next, true
}

type Allowance struct {
	AgentID  ID          `json:"agentId"`
	BudgetID ID          `json:"budgetId,omitempty"`
	Rule     UsageRuleID `json:"rule,omitempty"`
	Percent  int         `json:"percent"`
	Until    time.Time   `json:"until,omitzero"`
}

const AllowMore = 5

const BudgetUndoFor = 10 * time.Second

const (
	UsageBudgetNotice = "usage-budget"
	UsageWarnNotice   = "usage-warn"
)

type SetBudget struct {
	Owner     BudgetOwner
	Percent   int
	Period    BudgetPeriod
	Unlimited bool
	Quiet     bool
	By        string
}

type RemoveBudget struct {
	Owner BudgetOwner
	Quiet bool
	By    string
}

type UndoBudget struct {
	Owner      BudgetOwner
	Was        *Budget
	Allowances []Allowance
}

type AllowBudgetMore struct{ AgentID ID }

type OpenBudgetSheet struct{ AgentID ID }

type OpenUsageTab struct{}

type OpenUsageSettings struct{}

type SetOwnBudgetsShown struct{ Shown bool }

type BudgetsChanged struct{}

func (SetBudget) isCommand()          {}
func (RemoveBudget) isCommand()       {}
func (UndoBudget) isCommand()         {}
func (AllowBudgetMore) isCommand()    {}
func (OpenBudgetSheet) isCommand()    {}
func (OpenUsageTab) isCommand()       {}
func (OpenUsageSettings) isCommand()  {}
func (SetOwnBudgetsShown) isCommand() {}

func (BudgetsChanged) isEvent() {}

func (s *State) BudgetFor(owner BudgetOwner) (Budget, bool) {
	for _, b := range s.Budgets {
		if b.Owner == owner {
			return b, true
		}
	}
	return Budget{}, false
}

func (s *State) budgetInForce(ag *Agent) (Budget, bool) {
	for _, owner := range []BudgetOwner{
		{Kind: BudgetOfAgent, ID: ag.ID},
		{Kind: BudgetOfWorktree, ID: ag.WorktreeID},
		{Kind: BudgetOfSpace, ID: ag.SpaceID},
		{Kind: BudgetOfEverything},
	} {
		if b, ok := s.BudgetFor(owner); ok {
			return b, true
		}
	}
	return Budget{}, false
}

func (s *State) BudgetOf(agentID ID) (b Budget, ownerName string, ok bool) {
	ag := s.agent(agentID)
	if ag == nil {
		return Budget{}, "", false
	}
	b, ok = s.budgetInForce(ag)
	if !ok {
		return Budget{}, "", false
	}
	return b, s.budgetOwnerName(b.Owner), true
}

func (s *State) budgetOwnerName(owner BudgetOwner) string {
	switch owner.Kind {
	case BudgetOfWorktree:
		if _, wt := s.worktree(owner.ID); wt != nil {
			return wt.DisplayName()
		}
	case BudgetOfSpace:
		if sp := s.space(owner.ID); sp != nil {
			return sp.Name
		}
	}
	return ""
}

func (o BudgetOwner) owns(ag *Agent) bool {
	switch o.Kind {
	case BudgetOfAgent:
		return ag.ID == o.ID
	case BudgetOfWorktree:
		return ag.WorktreeID == o.ID
	case BudgetOfSpace:
		return ag.SpaceID == o.ID
	}
	return o.Kind == BudgetOfEverything
}

func (o BudgetOwner) level() int {
	return slices.Index([]BudgetOwnerKind{BudgetOfAgent, BudgetOfWorktree, BudgetOfSpace, BudgetOfEverything}, o.Kind)
}

func (s *State) allowed(agentID ID, b Budget, now time.Time) int {
	sum := 0
	for _, al := range s.Allowances {
		if al.AgentID == agentID && al.BudgetID == b.ID && al.runs(now) {
			sum += al.Percent
		}
	}
	return sum
}

func (al Allowance) runs(now time.Time) bool {
	return al.Until.IsZero() || now.Before(al.Until)
}

func (a *applier) pruneAllowances(now time.Time) {
	before := len(a.s.Allowances)
	a.s.Allowances = slices.DeleteFunc(a.s.Allowances, func(al Allowance) bool {
		if !al.runs(now) {
			return true
		}
		return al.BudgetID != "" && !slices.ContainsFunc(a.s.Budgets, func(b Budget) bool { return b.ID == al.BudgetID })
	})
	if len(a.s.Allowances) != before {
		a.emit(BudgetsChanged{})
	}
}

func (s *State) budgetUsed(ag *Agent, b Budget, now time.Time) (used float64, lim UsageLimit, account ID, ok bool) {
	acc, has := s.PaneAccount(ag.PaneID)
	if !has {
		return 0, UsageLimit{}, "", false
	}
	used, lim, ok = s.budgetUsedOn(acc.ID, ag, b, now)
	return used, lim, acc.ID, ok
}

func (s *State) budgetUsedOn(account ID, ag *Agent, b Budget, now time.Time) (used float64, lim UsageLimit, ok bool) {
	used, lim, ok = s.partOn(account, ag.ID, now)
	if ok && b.Period == BudgetInTotal {
		used = s.AgentUsedInTotal(ag.ID)
	}
	return used, lim, ok
}

func (s *State) BudgetUse(agentID ID, now time.Time) (b Budget, used, mayUse float64, ok bool) {
	ag := s.agent(agentID)
	if ag == nil {
		return Budget{}, 0, 0, false
	}
	b, ok = s.budgetInForce(ag)
	if !ok || b.Unlimited {
		return Budget{}, 0, 0, false
	}
	used, _, _, _ = s.budgetUsed(ag, b, now)
	return b, used, float64(b.Percent + s.allowed(ag.ID, b, now)), true
}

func (s *State) BudgetHoldsNow(owner BudgetOwner, percent int, period BudgetPeriod, now time.Time) int {
	would := Budget{Owner: owner, Percent: percent, Period: period}
	n := 0
	for i := range s.Agents {
		ag := &s.Agents[i]
		if !owner.owns(ag) {
			continue
		}
		if in, has := s.budgetInForce(ag); has && in.Owner.level() < owner.level() {
			continue
		}
		if can, _ := s.CanBudget(ag.ID); !can {
			continue
		}
		used, _, account, ok := s.budgetUsed(ag, would, now)
		if _, blind := s.UsageCantMeasure(account, now); !ok || blind {
			continue
		}
		if used >= float64(percent) {
			n++
		}
	}
	return n
}

func (a *applier) applyBudgets(cmd Command) error {
	switch c := cmd.(type) {
	case SetBudget:
		return a.setBudget(c)
	case RemoveBudget:
		return a.removeBudget(c)
	case UndoBudget:
		a.putBudget(c.Owner, c.Was)
		a.s.Allowances = append(a.s.Allowances, c.Allowances...)
		a.emit(BudgetsChanged{})
		a.judgeUsage(a.now)
		return nil
	case AllowBudgetMore:
		return a.allowBudgetMore(c)
	case SetOwnBudgetsShown:
		a.s.Settings.OwnBudgetsShown = c.Shown
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) setBudget(c SetBudget) error {
	if c.Unlimited {
		return a.setUnlimited(c)
	}
	period := c.Period
	if period == "" {
		period = BudgetEachWeek
	}
	if c.Percent < 1 || c.Percent > 100 {
		return ValidationError{"A budget is between 1 and 100% of a week."}
	}
	if period != BudgetEachWeek && period != BudgetInTotal {
		return ValidationError{fmt.Sprintf("a budget is of each week or in total, not %q", period)}
	}
	if err := a.s.checkBudgetOwner(c.Owner); err != nil {
		return err
	}
	was, had := a.s.BudgetFor(c.Owner)
	if had && !was.Unlimited && was.Percent == c.Percent && was.Period == period {
		return nil
	}
	undo := a.s.undoOf(c.Owner)
	b := Budget{ID: a.s.newID("budget"), Owner: c.Owner, Percent: c.Percent, Period: period}
	a.putBudget(c.Owner, &b)
	a.emit(BudgetsChanged{})
	a.answerLine(HoldBudget, c.Owner.owns, func(r HoldReason) string {
		return "Go on. bento held you " + r.how() + "; it is " + b.Words() + " now."
	})
	a.judgeUsage(a.now)
	if !c.Quiet {
		a.budgetBalloon(b, undo, c.By)
	}
	return nil
}

func (a *applier) setUnlimited(c SetBudget) error {
	if c.Owner.Kind != BudgetOfAgent {
		return ValidationError{"Unlimited is an agent's own budget, not a worktree's, a space's or everything's"}
	}
	if c.Percent != 0 || c.Period != "" {
		return ValidationError{"an unlimited budget has no percent or period"}
	}
	if err := a.s.checkBudgetOwner(c.Owner); err != nil {
		return err
	}
	if was, had := a.s.BudgetFor(c.Owner); had && was.Unlimited {
		return nil
	}
	undo := a.s.undoOf(c.Owner)
	b := Budget{ID: a.s.newID("budget"), Owner: c.Owner, Unlimited: true}
	a.putBudget(c.Owner, &b)
	a.emit(BudgetsChanged{})
	for _, kind := range []HoldKind{HoldBudget, HoldPace, HoldWhile} {
		a.answerLine(kind, c.Owner.owns, func(r HoldReason) string {
			return "Go on. bento held you " + r.how() + "; you are unlimited now."
		})
	}
	a.judgeUsage(a.now)
	if c.Quiet {
		return nil
	}
	n := Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Title:   a.s.agentTitle(a.s.agent(c.Owner.ID)) + ": " + unlimitedWords,
		Body:    doneBy("no budget or rule on pace holds it", "set by", c.By),
		Actions: []NoticeAction{{Label: "Undo", Cmd: undo}}}
	return a.apply(AddNotice{Notice: n})
}

func (s *State) Unlimited(agentID ID) bool {
	b, ok := s.BudgetFor(BudgetOwner{Kind: BudgetOfAgent, ID: agentID})
	return ok && b.Unlimited
}

func (s *State) UnlimitedAgents() []string {
	var out []string
	for i := range s.Agents {
		if ag := &s.Agents[i]; s.Unlimited(ag.ID) {
			out = append(out, s.agentTitle(ag))
		}
	}
	return out
}

func UnlimitedWords(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0] + " is unlimited"
	}
	return fmt.Sprintf("%d agents are unlimited", len(names))
}

func (a *applier) removeBudget(c RemoveBudget) error {
	was, had := a.s.BudgetFor(c.Owner)
	if !had {
		return nil
	}
	undo := a.s.undoOf(c.Owner)
	a.putBudget(c.Owner, nil)
	a.emit(BudgetsChanged{})
	a.answerLine(HoldBudget, c.Owner.owns, func(r HoldReason) string {
		return "Go on. bento held you " + r.how() + "; that budget is removed."
	})
	a.judgeUsage(a.now)
	if !c.Quiet {
		a.removedBalloon(was, undo, c.By)
	}
	return nil
}

func (s *State) checkBudgetOwner(owner BudgetOwner) error {
	switch owner.Kind {
	case BudgetOfAgent:
		ag := s.agent(owner.ID)
		if ag == nil {
			return NotFoundError{"agent", owner.ID}
		}
		if ok, why := s.CanBudget(ag.ID); !ok {
			return ValidationError{s.agentTitle(ag) + " " + why}
		}
	case BudgetOfWorktree:
		if _, wt := s.worktree(owner.ID); wt == nil {
			return NotFoundError{"worktree", owner.ID}
		}
	case BudgetOfSpace:
		if s.space(owner.ID) == nil {
			return NotFoundError{"space", owner.ID}
		}
	case BudgetOfEverything:
		if owner.ID != "" {
			return ValidationError{"the budget for everything has no owner"}
		}
	default:
		return ValidationError{fmt.Sprintf("a budget is set on an agent, a worktree, a space or everything, not %q", owner.Kind)}
	}
	return nil
}

func (s *State) undoOf(owner BudgetOwner) UndoBudget {
	undo := UndoBudget{Owner: owner}
	if was, had := s.BudgetFor(owner); had {
		undo.Was = &was
		for _, al := range s.Allowances {
			if al.BudgetID == was.ID {
				undo.Allowances = append(undo.Allowances, al)
			}
		}
	}
	return undo
}

func (a *applier) putBudget(owner BudgetOwner, b *Budget) {
	i := slices.IndexFunc(a.s.Budgets, func(x Budget) bool { return x.Owner == owner })
	if i >= 0 {
		gone := a.s.Budgets[i].ID
		a.s.Allowances = slices.DeleteFunc(a.s.Allowances, func(al Allowance) bool { return al.BudgetID == gone })
	}
	switch {
	case b == nil && i >= 0:
		a.s.Budgets = slices.Delete(a.s.Budgets, i, i+1)
	case b != nil && i >= 0:
		a.s.Budgets[i] = *b
	case b != nil:
		a.s.Budgets = append(a.s.Budgets, *b)
	}
}

func (a *applier) allowBudgetMore(c AllowBudgetMore) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	b, ok := a.s.budgetInForce(ag)
	if !ok || b.Unlimited {
		return ValidationError{a.s.agentTitle(ag) + " has no budget to allow more of"}
	}
	used, lim, _, _ := a.s.budgetUsed(ag, b, a.now)
	had := b.Percent + a.s.allowed(ag.ID, b, a.now)
	al := Allowance{AgentID: ag.ID, BudgetID: b.ID, Percent: allowedTo(had, used, AllowMore) - had}
	if b.Period == BudgetEachWeek {
		al.Until = lim.ResetsAt
	}
	a.allowMore(al)
	if mayUse := float64(b.Percent + a.s.allowed(ag.ID, b, a.now)); used >= mayUse*4/5 {
		ag.said().NearBudget, ag.said().NearBudgetWeek = mayUse, al.Until
	}
	a.answerLine(HoldBudget, BudgetOwner{Kind: BudgetOfAgent, ID: ag.ID}.owns, func(r HoldReason) string {
		return fmt.Sprintf("Go on. bento held you %s; %d%% more is allowed.", r.how(), al.Percent)
	})
	a.judgeUsage(a.now)
	return nil
}

func allowedTo(mayUse int, used float64, more int) int {
	if to := mayUse + more; used < float64(to) {
		return to
	}
	return int(math.Floor(used)) + more
}

func (a *applier) allowMore(al Allowance) {
	for i := range a.s.Allowances {
		x := &a.s.Allowances[i]
		if x.Rule != al.Rule {
			continue
		}
		if x.AgentID == al.AgentID && x.BudgetID == al.BudgetID && x.runs(a.now) {
			x.Percent += al.Percent
			a.emit(BudgetsChanged{})
			return
		}
	}
	a.s.Allowances = append(a.s.Allowances, al)
	a.emit(BudgetsChanged{})
}

func (a *applier) judgeBudget(j *agentJudge) {
	b, has := a.s.budgetInForce(j.ag)
	if !has || !j.can || b.Unlimited {
		j.drop(HoldBudget)
		return
	}
	used, lim, ok := a.s.budgetUsedOn(j.account, j.ag, b, j.now)
	if !ok {
		return
	}
	account := j.account
	mayUse := float64(b.Percent + a.s.allowed(j.ag.ID, b, j.now))
	if used < mayUse {
		j.drop(HoldBudget)
		a.warnNearBudget(j, b, used, mayUse, lim, account)
		return
	}
	r := HoldReason{Kind: HoldBudget, Since: j.now, AccountID: account, Limit: lim.Key(), BudgetID: b.ID, Percent: b.Percent, Period: b.Period}
	if b.Period == BudgetEachWeek {
		r.Week = lim.ResetsAt
	}
	if old, held := j.reason(HoldBudget); held {
		r.Since = old.Since
		j.put(r)
		return
	}
	if !j.blind {
		j.put(r)
	}
}

func (a *applier) warnNearBudget(j *agentJudge, b Budget, used, mayUse float64, lim UsageLimit, account ID) {
	if j.blind || used < mayUse*4/5 {
		return
	}
	week := lim.ResetsAt
	if b.Period == BudgetInTotal {
		week = time.Time{}
	}
	if said := j.ag.UsageSaid; said != nil && said.NearBudget == mayUse && sameCycle(said.NearBudgetWeek, week) {
		return
	}
	said := j.ag.said()
	said.NearBudget, said.NearBudgetWeek = mayUse, week
	name := a.s.agentTitle(j.ag)
	n := Notice{Kind: UsageWarnNotice, AccountID: account, PaneIDs: []ID{j.ag.PaneID},
		Title: fmt.Sprintf("%s has used %s of its %s %s", name, wholePercent(used), wholePercent(mayUse), a.s.periodWordsOn(account, b.Period, lim.Key())),
		Body: fmt.Sprintf("%s, on %s. At %s bento holds it before its next request and it asks you.",
			a.s.agentPlace(j.ag), a.s.accountName(account), wholePercent(mayUse))}
	set := NoticeAction{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: j.ag.ID}, Plain: true}
	if next, ok := nextRaise(b.Percent); ok {
		raise := Budget{Percent: next, Period: b.Period}
		n.Actions = append(n.Actions, NoticeAction{Label: raiseLabel(raise), Cmd: SetBudget{Owner: BudgetOwner{Kind: BudgetOfAgent, ID: j.ag.ID}, Percent: next, Period: b.Period}})
		set.Plain, set.Variant = false, true
	}
	n.Actions = append(n.Actions, set,
		NoticeAction{Label: "Show Tab", Cmd: FocusAgent{ID: j.ag.ID}, Plain: true},
		NoticeAction{Label: "Not Now", Cmd: NotNow{}, Quiet: true},
	)
	a.tell(UsageToldNearBudget, account, []ID{j.ag.ID}, n)
}

func raiseLabel(to Budget) string {
	if to.Period == BudgetInTotal {
		return fmt.Sprintf("Raise to %d%% in Total", to.Percent)
	}
	return fmt.Sprintf("Raise to %d%% a Week", to.Percent)
}

func (a *applier) budgetBalloon(b Budget, undo UndoBudget, by string) {
	n := Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: undo}}}
	defer func() {
		n.Body = doneBy(n.Body, "set by", by)
		_ = a.apply(AddNotice{Notice: n})
	}()
	if b.Owner.Kind == BudgetOfAgent {
		ag := a.s.agent(b.Owner.ID)
		used, _, account, _ := a.s.budgetUsed(ag, b, a.now)
		n.Title = a.s.agentTitle(ag) + ": a budget of " + b.LongWords()
		switch {
		case ag.Hold.has(HoldBudget):
			n.Body = "it has used " + usedPercent(used) + ": held at its next request"
		case b.Period == BudgetInTotal:
			n.Body = usedPercent(used) + " used so far"
		default:
			n.Title += " on " + a.s.accountName(account)
			n.Body = usedPercent(used) + " used so far"
		}
		return
	}
	n.Title = a.s.eachAgentOf(b.Owner) + " may use " + b.LongWords()
	var keep, held []string
	var heldUsed float64
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if !b.Owner.owns(ag) {
			continue
		}
		in, _ := a.s.budgetInForce(ag)
		switch {
		case in.ID != b.ID:
			keep = append(keep, a.s.agentTitle(ag)+", "+in.percentWords())
		case ag.Hold.has(HoldBudget):
			held = append(held, a.s.agentTitle(ag))
			heldUsed, _, _, _ = a.s.budgetUsed(ag, b, a.now)
		}
	}
	var body []string
	switch len(keep) {
	case 0:
	case 1:
		body = append(body, "1 agent keeps its own ("+keep[0]+")")
	default:
		body = append(body, fmt.Sprintf("%d agents keep their own (%s)", len(keep), strings.Join(keep, "; ")))
	}
	switch len(held) {
	case 0:
	case 1:
		body = append(body, held[0]+" is held at its next request ("+usedPercent(heldUsed)+" used)")
	default:
		body = append(body, fmt.Sprintf("%d agents are held at their next request", len(held)))
	}
	n.Body = strings.Join(body, " · ")
}

func (b Budget) percentWords() string {
	if b.Unlimited {
		return unlimitedWords
	}
	return strconv.Itoa(b.Percent) + "%"
}

func doneBy(body, verb, by string) string {
	switch {
	case by == "":
		return body
	case body == "":
		return verb + " " + by
	}
	return body + " · " + verb + " " + by
}

func (s *State) eachAgentOf(owner BudgetOwner) string {
	if name := s.budgetOwnerName(owner); name != "" {
		return name + ": each agent"
	}
	return "Every agent"
}

func (a *applier) removedBalloon(was Budget, undo UndoBudget, by string) {
	n := Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: undo}}}
	if was.Owner.Kind != BudgetOfAgent {
		n.Title = a.s.eachAgentOf(was.Owner) + " has no budget from here"
		n.Body = doneBy("an agent's own, and one set further up, still apply", "removed by", by)
		_ = a.apply(AddNotice{Notice: n})
		return
	}
	ag := a.s.agent(was.Owner.ID)
	if ag == nil {
		return
	}
	n.Title = a.s.agentTitle(ag) + ": no budget of its own"
	n.Body = "nothing holds it but the rules on pace"
	if next, name, ok := a.s.BudgetOf(ag.ID); ok {
		n.Body = "the next one up applies: " + BudgetWords(next, name)
	}
	n.Body = doneBy(n.Body, "removed by", by)
	_ = a.apply(AddNotice{Notice: n})
}
