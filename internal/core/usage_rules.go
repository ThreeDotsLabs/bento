package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type UsageRuleID string

const (
	UsageRuleBurst UsageRuleID = "burst"
	UsageRuleDay   UsageRuleID = "day"
)

var UsageRuleIDs = []UsageRuleID{UsageRuleBurst, UsageRuleDay}

type UsageRuleAction string

const (
	UsageRuleTell UsageRuleAction = "tell"
	UsageRuleHold UsageRuleAction = "hold"
	UsageRuleOff  UsageRuleAction = "off"
)

type UsageRule struct {
	Percent int             `json:"percent,omitempty"`
	Hours   int             `json:"hours,omitempty"`
	Action  UsageRuleAction `json:"action,omitempty"`
}

const UsageRuleMaxHours = int(usageLatelyKeep / time.Hour)

func usageRuleDefault(id UsageRuleID) UsageRule {
	if id == UsageRuleDay {
		return UsageRule{Percent: 50, Hours: 12, Action: UsageRuleHold}
	}
	return UsageRule{Percent: 10, Hours: 1, Action: UsageRuleTell}
}

func (st Settings) UsageRule(id UsageRuleID) UsageRule {
	r, def := st.UsageBurst, usageRuleDefault(id)
	if id == UsageRuleDay {
		r = st.UsageDay
	}
	if r.Percent == 0 {
		r.Percent = def.Percent
	}
	if r.Hours == 0 {
		r.Hours = def.Hours
	}
	if r.Action == "" {
		r.Action = def.Action
	}
	return r
}

func (r UsageRule) Words() string {
	return "uses " + partOfWeek(r.Percent) + " of a week " + withinWords(r.Hours)
}

func partOfWeek(percent int) string {
	return strconv.Itoa(percent) + "%"
}

func withinWords(hours int) string {
	if hours == 1 {
		return "within an hour"
	}
	return fmt.Sprintf("within %d hours", hours)
}

func lastWords(hours int) string {
	if hours == 1 {
		return "in the last hour"
	}
	return fmt.Sprintf("in the last %d hours", hours)
}

const sentenceNames = 3

func namesUpTo(names []string, show int) string {
	if len(names) <= show {
		return andList(names)
	}
	return strings.Join(names[:show], ", ") + fmt.Sprintf(" and %d more", len(names)-show)
}

type SetUsageRule struct {
	Rule    UsageRuleID
	Percent int
	Hours   int
	Action  UsageRuleAction
}

type HoldAtPace struct{ Rule UsageRuleID }

type DontHoldAtPace struct {
	Rule    UsageRuleID
	AgentID ID
}

type AllowPaceMore struct {
	AgentID ID
	Rule    UsageRuleID
}

type HoldAgents struct{ AgentIDs []ID }

type LetGoOn struct{ AgentIDs []ID }

func (SetUsageRule) isCommand()   {}
func (HoldAtPace) isCommand()     {}
func (DontHoldAtPace) isCommand() {}
func (AllowPaceMore) isCommand()  {}
func (HoldAgents) isCommand()     {}
func (LetGoOn) isCommand()        {}

func (a *applier) applyUsageRules(cmd Command) error {
	switch c := cmd.(type) {
	case SetUsageRule:
		return a.setUsageRule(c.Rule, UsageRule{Percent: c.Percent, Hours: c.Hours, Action: c.Action})
	case HoldAtPace:
		return a.holdAtPace(c)
	case DontHoldAtPace:
		return a.dontHoldAtPace(c)
	case AllowPaceMore:
		return a.allowPaceMore(c)
	case HoldAgents:
		return a.holdAgents(c)
	case LetGoOn:
		for _, id := range c.AgentIDs {
			if a.s.agent(id) == nil {
				return NotFoundError{"agent", id}
			}
		}
		a.judge(&judgeRun{now: a.now, lift: func(ag *Agent, r HoldReason) bool {
			return r.Kind == HoldByHand && slices.Contains(c.AgentIDs, ag.ID)
		}})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) setUsageRule(id UsageRuleID, r UsageRule) error {
	if !slices.Contains(UsageRuleIDs, id) {
		return ValidationError{fmt.Sprintf("unknown pace rule %q", id)}
	}
	if r.Percent < 1 || r.Percent > 100 {
		return ValidationError{"Pace rule must be between 1% and 100% of a week."}
	}
	if r.Hours < 1 || r.Hours > UsageRuleMaxHours {
		return ValidationError{fmt.Sprintf("Pace rule window must be between 1 and %d hours.", UsageRuleMaxHours)}
	}
	if !slices.Contains([]UsageRuleAction{UsageRuleTell, UsageRuleHold, UsageRuleOff}, r.Action) {
		return ValidationError{fmt.Sprintf("pace rule action must be tell, hold, or off, not %q", r.Action)}
	}
	if a.s.Settings.UsageRule(id) == r {
		return nil
	}
	kept, def := r, usageRuleDefault(id)
	if kept.Percent == def.Percent {
		kept.Percent = 0
	}
	if kept.Hours == def.Hours {
		kept.Hours = 0
	}
	if kept.Action == def.Action {
		kept.Action = ""
	}
	if id == UsageRuleDay {
		a.s.Settings.UsageDay = kept
	} else {
		a.s.Settings.UsageBurst = kept
	}
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		used, _, _, ok := a.s.AgentUsedWithin(ag.ID, time.Duration(r.Hours)*time.Hour, a.now)
		if ok && r.Action == UsageRuleTell && used >= float64(r.Percent) {
			ag.said().setTold(id)
		}
	}
	a.emit(SettingsChanged{})
	a.emit(BudgetsChanged{})
	a.judgeUsage(a.now)
	return nil
}

func (a *applier) holdAtPace(c HoldAtPace) error {
	was := a.s.Settings.UsageRule(c.Rule)
	now := was
	now.Action = UsageRuleHold
	if err := a.setUsageRule(c.Rule, now); err != nil || was == now {
		return err
	}
	return a.apply(AddNotice{Notice: Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Title: "From now on bento holds any agent that " + now.Words() + ", and asks you",
		Body:  usageSettingsPage, Open: OpenUsageSettings{}, OpenLabel: usageSettingsPage, OpenInBody: true,
		Actions: []NoticeAction{{Label: "Undo", Cmd: SetUsageRule{Rule: c.Rule, Percent: was.Percent, Hours: was.Hours, Action: was.Action}}}}})
}

const usageSettingsPage = "Settings › Usage"

func (a *applier) dontHoldAtPace(c DontHoldAtPace) error {
	was := a.s.Settings.UsageRule(c.Rule)
	now := was
	now.Action = UsageRuleTell
	if !slices.Contains(UsageRuleIDs, c.Rule) || was == now {
		return a.setUsageRule(c.Rule, now)
	}
	for i := range a.s.Agents {
		if r, held := a.s.Agents[i].Hold.paceReason(c.Rule); held {
			a.s.Agents[i].Hold.Line = "Go on. bento held you " + r.how() + "; it only tells at that pace now."
		}
	}
	if err := a.setUsageRule(c.Rule, now); err != nil {
		return err
	}
	body := usageSettingsPage
	if ag := a.s.agent(c.AgentID); ag != nil {
		body = a.s.agentTitle(ag) + " goes on · " + body
	}
	return a.apply(AddNotice{Notice: Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Title: "bento now only tells you when an agent " + now.Words(),
		Body:  body, Open: OpenUsageSettings{}, OpenLabel: usageSettingsPage, OpenInBody: true,
		Actions: []NoticeAction{{Label: "Undo", Cmd: SetUsageRule{Rule: c.Rule, Percent: was.Percent, Hours: was.Hours, Action: was.Action}}}}})
}

func paceMore(r UsageRule) int { return max(AllowMore, r.Percent/5) }

func (a *applier) allowPaceMore(c AllowPaceMore) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	if !slices.Contains(UsageRuleIDs, c.Rule) {
		return ValidationError{fmt.Sprintf("unknown pace rule %q", c.Rule)}
	}
	rule := a.s.Settings.UsageRule(c.Rule)
	more := paceMore(rule)
	used, lim, _, _ := a.s.AgentUsedWithin(ag.ID, time.Duration(rule.Hours)*time.Hour, a.now)
	had := rule.Percent + a.s.allowedPace(ag.ID, c.Rule, a.now)
	more = allowedTo(had, used, more) - had
	a.allowMore(Allowance{AgentID: ag.ID, Rule: c.Rule, Percent: more, Until: lim.ResetsAt})
	if mayUse := float64(rule.Percent + a.s.allowedPace(ag.ID, c.Rule, a.now)); used >= mayUse*4/5 {
		said := ag.said()
		if said.Near == nil {
			said.Near = map[UsageRuleID]float64{}
		}
		said.Near[c.Rule] = mayUse
	}
	if r, held := ag.Hold.paceReason(c.Rule); held {
		ag.Hold.Line = fmt.Sprintf("Go on. bento held you %s; %d%% more is allowed.", r.how(), more)
	}
	a.judge(&judgeRun{now: a.now, lift: func(x *Agent, r HoldReason) bool {
		return x.ID == ag.ID && r.Kind == HoldPace && r.Rule == c.Rule
	}})
	return nil
}

func (h *UsageHold) paceReason(rule UsageRuleID) (HoldReason, bool) {
	if h == nil {
		return HoldReason{}, false
	}
	for _, r := range h.Reasons {
		if r.Kind == HoldPace && r.Rule == rule {
			return r, true
		}
	}
	return HoldReason{}, false
}

func (said *UsageSaid) told(rule UsageRuleID) bool { return said != nil && said.Told[rule] }

func (said *UsageSaid) near(rule UsageRuleID) float64 {
	if said == nil {
		return 0
	}
	return said.Near[rule]
}

func (said *UsageSaid) setTold(rule UsageRuleID) {
	if said.Told == nil {
		said.Told = map[UsageRuleID]bool{}
	}
	said.Told[rule] = true
}

func (s *State) allowedPace(agentID ID, rule UsageRuleID, now time.Time) int {
	sum := 0
	for _, al := range s.Allowances {
		if al.AgentID == agentID && al.Rule == rule && al.runs(now) {
			sum += al.Percent
		}
	}
	return sum
}

func (a *applier) holdAgents(c HoldAgents) error {
	var names []string
	for _, id := range c.AgentIDs {
		ag := a.s.agent(id)
		if ag == nil {
			return NotFoundError{"agent", id}
		}
		if !a.s.canHold(ag) {
			return ValidationError{a.s.agentTitle(ag) + " " + BudgetWhyOwnSignIn}
		}
		names = append(names, a.s.agentTitle(ag))
	}
	if len(names) == 0 {
		return nil
	}
	a.judge(&judgeRun{now: a.now, hold: func(ag *Agent) bool { return slices.Contains(c.AgentIDs, ag.ID) }})
	n := Notice{Kind: UsageBudgetNotice, Info: true, Until: a.now.Add(BudgetUndoFor),
		Title:   names[0] + " is held by you",
		Body:    "Its next request will wait until you resume it.",
		Actions: []NoticeAction{{Label: "Undo", Cmd: LetGoOn{AgentIDs: slices.Clone(c.AgentIDs)}}}}
	if len(names) > 1 {
		n.Title = fmt.Sprintf("%d agents are held by you", len(names))
		n.Body = namesUpTo(names, 4) + ". Their next requests will wait until you resume them."
	}
	return a.apply(AddNotice{Notice: n})
}

func (a *applier) judgePace(j *agentJudge, run *judgeRun) {
	own, budgeted := a.s.BudgetFor(BudgetOwner{Kind: BudgetOfAgent, ID: j.ag.ID})
	for _, id := range UsageRuleIDs {
		rule := a.s.Settings.UsageRule(id)
		at := slices.IndexFunc(j.reasons, func(r HoldReason) bool { return r.Kind == HoldPace && r.Rule == id })
		has := at >= 0
		if has && (!j.can || rule.Action != UsageRuleHold || budgeted || j.reasons[at].AccountID != j.account ||
			j.reasons[at].Percent != rule.Percent || j.reasons[at].Hours != rule.Hours) {
			j.reasons = slices.Delete(j.reasons, at, at+1)
			has = false
		}
		if !j.can || rule.Action == UsageRuleOff || own.Unlimited {
			continue
		}
		used, lim, since, ok := a.s.usedWithinOn(j.account, j.ag.ID, time.Duration(rule.Hours)*time.Hour, j.now)
		if !ok {
			continue
		}
		if said := j.ag.UsageSaid; said != nil && used < float64(rule.Percent)/2 {
			delete(said.Told, id)
			delete(said.Near, id)
		}
		if has || j.blind {
			continue
		}
		switch {
		case rule.Action == UsageRuleTell:
			if used >= float64(rule.Percent) && !j.ag.UsageSaid.told(id) {
				j.ag.said().setTold(id)
				run.told = append(run.told, paceCrossed{rule: id, account: j.account, agent: j.ag.ID})
			}
		case budgeted:
		default:
			mayUse := float64(rule.Percent + a.s.allowedPace(j.ag.ID, id, j.now))
			if used >= mayUse {
				j.put(HoldReason{Kind: HoldPace, Since: j.now, AccountID: j.account, Limit: lim.Key(), Week: lim.ResetsAt, Percent: rule.Percent, Rule: id, Hours: rule.Hours})
				continue
			}
			if used >= mayUse*4/5 && j.ag.UsageSaid.near(id) != mayUse {
				said := j.ag.said()
				if said.Near == nil {
					said.Near = map[UsageRuleID]float64{}
				}
				said.Near[id] = mayUse
				a.warnNearPace(j, id, rule, used, mayUse, since)
			}
		}
	}
}

func (a *applier) warnNearPace(j *agentJudge, id UsageRuleID, rule UsageRule, used, mayUse float64, since time.Time) {
	at := partOfWeek(rule.Percent)
	if mayUse != float64(rule.Percent) {
		at = wholePercent(mayUse)
	}
	where := a.s.agentPlace(j.ag) + ", on " + a.s.accountName(j.account)
	if !since.IsZero() {
		where += ", since " + usageClock(since, j.now)
	}
	n := Notice{Kind: UsageWarnNotice, AccountID: j.account, PaneIDs: []ID{j.ag.PaneID},
		Title: fmt.Sprintf("%s has used %s of this week %s", a.s.agentTitle(j.ag), wholePercent(used), withinWords(rule.Hours)),
		Body:  where + ". At " + at + " bento holds it.",
		Actions: []NoticeAction{
			{Label: holdThisAgent, Cmd: HoldAgents{AgentIDs: []ID{j.ag.ID}}, Line: holdThisAgentLine},
			{Label: onlyTellLabel(rule), Cmd: DontHoldAtPace{Rule: id, AgentID: j.ag.ID}, Plain: true, Line: ruleLastsLine},
			{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: j.ag.ID}, Plain: true},
			{Label: "Not Now", Cmd: NotNow{}, Quiet: true},
		}}
	a.tell(UsageToldNearPace, j.account, []ID{j.ag.ID}, n)
}

const (
	holdThisAgent     = "Hold This Agent"
	holdThisAgentLine = "It waits before its next request until you let it go."
	ruleLastsLine     = "Every agent on every account, from now on, until you change it in " + usageSettingsPage + "."
)

func (r UsageRule) atWords() string {
	if r.Hours == 1 {
		return "at " + partOfWeek(r.Percent) + " an Hour"
	}
	return fmt.Sprintf("at %s in %d Hours", partOfWeek(r.Percent), r.Hours)
}

func alwaysHoldLabel(r UsageRule) string { return "Always Hold " + r.atWords() }

func onlyTellLabel(r UsageRule) string { return "Only Tell Me " + r.atWords() }

type paceCrossed struct {
	rule    UsageRuleID
	account ID
	agent   ID
}

type paceTold struct {
	rule    UsageRuleID
	account ID
	at      time.Time
	agents  []ID
	notice  ID
}

const paceToldTogether = 5 * time.Minute

func (a *applier) sayPace(run *judgeRun) {
	s := a.s
	s.usageTold = slices.DeleteFunc(s.usageTold, func(t paceTold) bool {
		return run.now.Sub(t.at) > paceToldTogether || !slices.ContainsFunc(s.Notices, func(n Notice) bool { return n.ID == t.notice })
	})
	for len(run.told) > 0 {
		first := run.told[0]
		var agents []ID
		run.told = slices.DeleteFunc(run.told, func(c paceCrossed) bool {
			if c.rule != first.rule || c.account != first.account {
				return false
			}
			agents = append(agents, c.agent)
			return true
		})
		i := slices.IndexFunc(s.usageTold, func(t paceTold) bool { return t.rule == first.rule && t.account == first.account })
		if i < 0 {
			n := a.paceNotice(first.rule, first.account, agents, run.now)
			n.ID = s.newID("notice")
			s.Notices = append(s.Notices, n)
			s.usageTold = append(s.usageTold, paceTold{rule: first.rule, account: first.account, at: run.now, agents: agents, notice: n.ID})
			a.emit(NoticesChanged{})
			a.emit(UsageTold{Kind: UsageToldPace, AccountID: first.account, AgentIDs: agents, Title: n.Title, Body: n.Body})
			continue
		}
		told := &s.usageTold[i]
		told.agents = append(told.agents, agents...)
		n := a.paceNotice(first.rule, first.account, told.agents, run.now)
		n.ID = told.notice
		s.Notices[slices.IndexFunc(s.Notices, func(x Notice) bool { return x.ID == told.notice })] = n
		a.emit(NoticesChanged{})
		a.emit(UsageTold{Kind: UsageToldPace, AccountID: first.account, AgentIDs: agents, Title: n.Title, Body: n.Body})
	}
}

func (a *applier) paceNotice(id UsageRuleID, account ID, agents []ID, now time.Time) Notice {
	rule := a.s.Settings.UsageRule(id)
	n := Notice{Kind: UsageWarnNotice, AccountID: account}
	var names []string
	var live []ID
	for _, agentID := range agents {
		if ag := a.s.agent(agentID); ag != nil {
			names, live = append(names, a.s.agentTitle(ag)), append(live, ag.ID)
			n.PaneIDs = append(n.PaneIDs, ag.PaneID)
		}
	}
	holdAtPace := NoticeAction{Label: alwaysHoldLabel(rule), Cmd: HoldAtPace{Rule: id}, Plain: true, Line: ruleLastsLine}
	notNow := NoticeAction{Label: "Not Now", Cmd: NotNow{}, Quiet: true}
	if len(live) != 1 {
		n.Title = fmt.Sprintf("%d agents each used %s of the week %s", len(live), partOfWeek(rule.Percent), withinWords(rule.Hours))
		n.Body = "on " + a.s.accountName(account) + ": " + namesUpTo(names, sentenceNames) + "."
		if _, tightest, ok := a.s.largestPart(account, now, func(l UsageLimit) float64 { return l.Percent }); ok {
			if full, says := a.s.likelyFull(account, tightest, now); says {
				n.Body += " " + upperFirst(full) + "."
			}
		}
		n.Actions = []NoticeAction{
			{Label: fmt.Sprintf("Hold All %d", len(live)), Cmd: HoldAgents{AgentIDs: live}},
			holdAtPace,
			{Label: "Open Usage", Cmd: OpenUsageTab{}, Plain: true},
			notNow,
		}
		return n
	}
	ag := a.s.agent(live[0])
	budget := "It has no budget."
	if b, owner, ok := a.s.BudgetOf(ag.ID); ok {
		budget = "Its budget: " + BudgetWords(b, owner) + "."
	}
	forecast := ""
	if _, lim, _, ok := a.s.usedWithinOn(account, ag.ID, time.Duration(rule.Hours)*time.Hour, now); ok {
		if full, says := a.s.likelyFull(account, lim, now); says {
			forecast = "If it goes on, " + full + ". "
		}
	}
	n.Title = fmt.Sprintf("%s used %s of the week %s", names[0], partOfWeek(rule.Percent), lastWords(rule.Hours))
	n.Body = a.s.agentPlace(ag) + ", on " + a.s.accountName(account) + ". " + forecast + budget
	n.Actions = []NoticeAction{
		{Label: holdThisAgent, Cmd: HoldAgents{AgentIDs: live}, Line: holdThisAgentLine},
		holdAtPace,
		{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: ag.ID}, Plain: true},
		notNow,
	}
	return n
}
