package appsettings

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	budgetKey     = "usage.budget"
	budgetEachKey = "usage.budget.*"
	budgetsGroup  = "Budgets"
)

var ruleGroups = map[core.UsageRuleID]string{
	core.UsageRuleBurst: "First rule on pace",
	core.UsageRuleDay:   "Second rule on pace",
}

var ruleActions = choices(string(core.UsageRuleHold), "Hold It", string(core.UsageRuleTell), "Tell Me", string(core.UsageRuleOff), "Off")

const UnlimitedValue = "unlimited"

func IsUnlimited(v string) bool {
	return strings.EqualFold(strings.TrimSpace(v), UnlimitedValue)
}

func BudgetValue(b core.Budget) string {
	if b.Unlimited {
		return UnlimitedValue
	}
	if b.Period == core.BudgetInTotal {
		return strconv.Itoa(b.Percent) + "% in total"
	}
	return strconv.Itoa(b.Percent) + "% each week"
}

func ParseBudget(v string) (percent int, period core.BudgetPeriod, none bool, err error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || v == "none" || v == "no budget" {
		return 0, "", true, nil
	}
	digits := strings.IndexFunc(v, func(r rune) bool { return r < '0' || r > '9' })
	if digits < 0 {
		digits = len(v)
	}
	num, rest := v[:digits], strings.TrimPrefix(strings.TrimSpace(v[digits:]), "%")
	n, convErr := strconv.Atoi(num)
	if convErr != nil {
		return 0, "", false, fmt.Errorf("%q is no budget: a percent of a week, of each week or in total (\"25%% each week\", \"15%% in total\")", v)
	}
	if n < 1 || n > 100 {
		return 0, "", false, fmt.Errorf("a budget is between 1 and 100%% of a week, not %d%%", n)
	}
	rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "of"))
	switch rest {
	case "", "each week", "a week", "week", "weekly", "of each week", "each-week":
		return n, core.BudgetEachWeek, false, nil
	case "in total", "total":
		return n, core.BudgetInTotal, false, nil
	}
	return 0, "", false, fmt.Errorf("%q is no budget: say each week or in total after the percent", v)
}

func budgetTighter(_ Row, old, new string) Direction {
	switch {
	case IsUnlimited(old) && IsUnlimited(new):
		return neutralDir
	case IsUnlimited(new):
		return looser
	case IsUnlimited(old):
		return tighter
	}
	op, oper, oNone, oErr := ParseBudget(old)
	np, nper, nNone, nErr := ParseBudget(new)
	switch {
	case oErr != nil || nErr != nil:
		return looser
	case oNone && nNone:
		return neutralDir
	case oNone:
		return tighter
	case nNone:
		return looser
	}
	loosens := np > op || oper == core.BudgetInTotal && nper == core.BudgetEachWeek
	tightens := np < op || oper == core.BudgetEachWeek && nper == core.BudgetInTotal
	switch {
	case loosens:
		return looser
	case tightens:
		return tighter
	}
	return neutralDir
}

func DirectionOn(s *core.State, key, old, new string) Direction {
	r, _ := Find(key)
	if r.Key == accountNameKey && strings.TrimSpace(old) != strings.TrimSpace(new) {
		if _, _, _, moves := renamed(s, key, strings.TrimSpace(old), strings.TrimSpace(new)); moves {
			return looser
		}
	}
	if key != budgetKey && !matches(budgetEachKey, key) {
		return r.Direction(old, new)
	}
	owner, err := budgetOwner(key)
	if err != nil {
		return r.Direction(old, new)
	}
	if LeavesPaceRule(s, key, old, new) {
		return looser
	}
	if above, _, ok := s.BudgetAbove(owner); ok {
		if _, _, none, err := ParseBudget(old); err == nil && none {
			old = BudgetValue(above)
		}
		if _, _, none, err := ParseBudget(new); err == nil && none {
			new = BudgetValue(above)
		}
	}
	return r.Direction(old, new)
}

func LeavesPaceRule(s *core.State, key, old, new string) bool {
	owner, err := budgetOwner(key)
	if err != nil || owner.Kind != core.BudgetOfAgent {
		return false
	}
	_, _, hadNone, oErr := ParseBudget(old)
	percent, _, none, nErr := ParseBudget(new)
	return oErr == nil && nErr == nil && hadNone && !none && percent > heldAtPace(s)
}

func heldAtPace(s *core.State) int {
	least := 101
	for _, id := range core.UsageRuleIDs {
		if r := s.Settings.UsageRule(id); r.Action == core.UsageRuleHold && r.Percent < least {
			least = r.Percent
		}
	}
	return least
}

func budgetCommand(owner core.BudgetOwner, v string) (core.Command, error) {
	if IsUnlimited(v) {
		return core.SetBudget{Owner: owner, Unlimited: true, Quiet: true}, nil
	}
	percent, period, none, err := ParseBudget(v)
	if err != nil {
		return nil, err
	}
	if none {
		return core.RemoveBudget{Owner: owner, Quiet: true}, nil
	}
	return core.SetBudget{Owner: owner, Percent: percent, Period: period, Quiet: true}, nil
}

func budgetOf(s *core.State, owner core.BudgetOwner) string {
	if b, ok := s.BudgetFor(owner); ok {
		return BudgetValue(b)
	}
	return ""
}

func BudgetKey(owner core.BudgetOwner) string {
	if owner.Kind == core.BudgetOfEverything {
		return budgetKey
	}
	return "usage.budget." + string(owner.Kind) + "." + string(owner.ID)
}

func budgetOwner(key string) (core.BudgetOwner, error) {
	if key == budgetKey {
		return core.BudgetOwner{Kind: core.BudgetOfEverything}, nil
	}
	kind, id, ok := strings.Cut(name(budgetEachKey, key), ".")
	if !ok || id == "" {
		return core.BudgetOwner{}, fmt.Errorf("%s names no budget: usage.budget.agent.‹id›, usage.budget.worktree.‹id› or usage.budget.space.‹id›", key)
	}
	switch k := core.BudgetOwnerKind(kind); k {
	case core.BudgetOfAgent, core.BudgetOfWorktree, core.BudgetOfSpace:
		return core.BudgetOwner{Kind: k, ID: core.ID(id)}, nil
	}
	return core.BudgetOwner{}, fmt.Errorf("%s names no budget: a budget is set on an agent, a worktree or a space", key)
}

func BudgetOwnerName(s *core.State, owner core.BudgetOwner) string {
	switch owner.Kind {
	case core.BudgetOfAgent:
		return "of " + s.AgentTitle(owner.ID)
	case core.BudgetOfWorktree:
		if wt, ok := s.Worktree(owner.ID); ok {
			return "for each agent in " + wt.DisplayName()
		}
	case core.BudgetOfSpace:
		if sp, ok := s.Space(owner.ID); ok {
			return "for each agent in " + sp.Name
		}
	case core.BudgetOfEverything:
		return "for each agent, everywhere"
	}
	return "of " + string(owner.ID)
}

func NameOn(s *core.State, key string) string {
	if matches(defaultAccountKey, key) {
		return pageAccounts + " › " + newAgentsOf(s, key)
	}
	if matches(accountNameKey, key) {
		if a, ok := macAccount(s, key); ok {
			return pageAccounts + " › Name of " + a.Name
		}
	}
	if matches(offerKey, key) {
		return pageAccounts + " › " + offerOf(s, key)
	}
	if matches(macAccountKey, key) {
		n := name(macAccountKey, key)
		if _, ok := macAccountNamed(s, n, ""); ok {
			return "Change the account " + n + " on This Mac"
		}
		return "Add the account " + n + " on This Mac"
	}
	if !matches(budgetEachKey, key) {
		return Name(key)
	}
	owner, err := budgetOwner(key)
	if err != nil {
		return Name(key)
	}
	return pageUsage + " › Budget " + BudgetOwnerName(s, owner)
}

var usageWrites = []core.Command{core.SetBudget{}, core.HoldAtPace{}, core.DontHoldAtPace{}, core.UndoBudget{}, core.AnswerAndResume{}, core.StartBudgetWhile{}, core.RestoreBudgetWhile{}}

func budgetRows() []Row {
	return []Row{
		grouped(budgetsGroup, Row{Key: budgetKey, Page: pageUsage, Label: "Each agent, everywhere",
			Help: "What each agent may use of a week of the account it runs on (\"25% each week\", \"15% in total\"; empty for none), unless a budget set on the agent, its worktree or its space comes first.",
			Type: Text, Effect: AtOnce, change: budgetTighter,
			get: func(s *core.State, _ string) string {
				return budgetOf(s, core.BudgetOwner{Kind: core.BudgetOfEverything})
			},
			set: func(_ *core.State, _, v string) (core.Command, error) {
				return budgetCommand(core.BudgetOwner{Kind: core.BudgetOfEverything}, v)
			}}),
		{Key: budgetEachKey, Page: pageUsage, Label: "Budget set in a menu",
			Help: "One agent's budget (usage.budget.agent.‹id›), or each agent's of a worktree (usage.budget.worktree.‹id›) or a space (usage.budget.space.‹id›), as their menus' Budget sets it: \"25% each week\", \"15% in total\", empty for none; an agent's may be \"unlimited\": none of bento's limits hold it.",
			Type: Text, Effect: AtOnce, change: budgetTighter,
			get: func(s *core.State, key string) string {
				owner, err := budgetOwner(key)
				if err != nil {
					return ""
				}
				return budgetOf(s, owner)
			},
			set: func(_ *core.State, key, v string) (core.Command, error) {
				owner, err := budgetOwner(key)
				if err != nil {
					return nil, err
				}
				return budgetCommand(owner, v)
			},
			each: func(s *core.State) map[string]string {
				out := map[string]string{}
				add := func(owner core.BudgetOwner) { out[BudgetKey(owner)] = budgetOf(s, owner) }
				for _, sp := range s.Spaces {
					add(core.BudgetOwner{Kind: core.BudgetOfSpace, ID: sp.ID})
					for _, wt := range sp.Worktrees {
						add(core.BudgetOwner{Kind: core.BudgetOfWorktree, ID: wt.ID})
					}
				}
				for _, ag := range s.Agents {
					add(core.BudgetOwner{Kind: core.BudgetOfAgent, ID: ag.ID})
				}
				for _, b := range s.Budgets {
					if b.Owner.Kind != core.BudgetOfEverything {
						add(b.Owner)
					}
				}
				return out
			}},
	}
}

func ruleRows(id core.UsageRuleID) []Row {
	prefix := "usage.rules." + string(id) + "."
	group := ruleGroups[id]
	set := func(s *core.State, change func(r *core.UsageRule)) core.Command {
		r := s.Settings.UsageRule(id)
		change(&r)
		return core.SetUsageRule{Rule: id, Percent: r.Percent, Hours: r.Hours, Action: r.Action}
	}
	whole := func(v string, min, max int, what string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "%")))
		if err != nil || n < min || n > max {
			return 0, fmt.Errorf("%q is not %s between %d and %d", v, what, min, max)
		}
		return n, nil
	}
	return []Row{
		grouped(group, Row{Key: prefix + "percent", Page: pageUsage, Label: "Uses (% of a week)",
			Help: "How much of a week one agent, with its subagents, uses before the rule acts.",
			Type: Number, Min: 1, Max: 100, Effect: AtOnce, change: lowerTighter,
			get: func(s *core.State, _ string) string { return strconv.Itoa(s.Settings.UsageRule(id).Percent) },
			set: func(s *core.State, _, v string) (core.Command, error) {
				n, err := whole(v, 1, 100, "a percent of a week")
				if err != nil {
					return nil, err
				}
				return set(s, func(r *core.UsageRule) { r.Percent = n }), nil
			}}),
		grouped(group, Row{Key: prefix + "hours", Page: pageUsage, Label: "Within (hours)",
			Help: "How far back the rule looks, in hours.",
			Type: Number, Min: 1, Max: float64(core.UsageRuleMaxHours), Effect: AtOnce, change: longerTighter,
			get: func(s *core.State, _ string) string { return strconv.Itoa(s.Settings.UsageRule(id).Hours) },
			set: func(s *core.State, _, v string) (core.Command, error) {
				n, err := whole(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(v), "hours"), "hour"), 1, core.UsageRuleMaxHours, "a number of hours")
				if err != nil {
					return nil, err
				}
				return set(s, func(r *core.UsageRule) { r.Hours = n }), nil
			}}),
		grouped(group, Row{Key: prefix + "action", Page: pageUsage, Label: "Then",
			Help: "What the rule does: Hold It holds the agent before its next request and asks you, Tell Me is a notice, Off does nothing.",
			Type: OneOf, Choices: ruleActions, Effect: AtOnce, change: ranked(string(core.UsageRuleHold), string(core.UsageRuleTell), string(core.UsageRuleOff)),
			get: func(s *core.State, _ string) string { return string(s.Settings.UsageRule(id).Action) },
			set: func(s *core.State, _, v string) (core.Command, error) {
				w, err := oneOf(v, Row{Type: OneOf, Choices: ruleActions}.Values())
				if err != nil {
					return nil, err
				}
				return set(s, func(r *core.UsageRule) { r.Action = core.UsageRuleAction(w) }), nil
			}}),
	}
}

func lowerTighter(_ Row, old, new string) Direction {
	a, errA := strconv.ParseFloat(strings.TrimSpace(old), 64)
	b, errB := strconv.ParseFloat(strings.TrimSpace(new), 64)
	switch {
	case errA != nil || errB != nil || b > a:
		return looser
	case b < a:
		return tighter
	}
	return neutralDir
}

func longerTighter(r Row, old, new string) Direction {
	switch lowerTighter(r, old, new) {
	case looser:
		if _, err := strconv.ParseFloat(strings.TrimSpace(new), 64); err != nil {
			return looser
		}
		if _, err := strconv.ParseFloat(strings.TrimSpace(old), 64); err != nil {
			return looser
		}
		return tighter
	case tighter:
		return looser
	}
	return neutralDir
}

func usageLets(r Row, key, old, new string, looser bool) Lets {
	if strings.HasPrefix(r.Key, "usage.rules.") {
		group := strings.ToLower(r.Group[:1]) + r.Group[1:]
		switch {
		case r.Key == key && strings.HasSuffix(key, ".action"):
			if new == string(core.UsageRuleOff) {
				return say("bento", "no longer watches the pace of "+group+": no agent is told of it or held by it", "budgets still hold")
			}
			if looser {
				return say("bento", "only tells you when an agent reaches "+group+": it no longer holds it", "budgets still hold")
			}
			return say("bento", "holds any agent that reaches "+group+" before its next request, and asks you", "")
		case strings.HasSuffix(key, ".percent"):
			return say("bento", "acts on "+group+" at "+new+"% of a week, in place of "+old+"%", "")
		}
		return say("bento", "looks back "+new+" hours for "+group+", in place of "+old, "")
	}
	who := "every agent"
	if owner, err := budgetOwner(key); err == nil {
		switch owner.Kind {
		case core.BudgetOfAgent:
			who = "the agent"
		case core.BudgetOfWorktree:
			who = "each agent of the worktree"
		case core.BudgetOfSpace:
			who = "each agent of the space"
		}
	}
	if IsUnlimited(new) {
		return say(who, "is held by none of bento's limits: no budget above it, no rule on pace, not the budget for a while", "the plan's own limit still applies")
	}
	np, nper, nNone, _ := ParseBudget(new)
	if nNone {
		return say(who, "is no longer held at "+old+": a budget set further up, if any, holds it", "the rules on pace still hold")
	}
	is := BudgetValue(core.Budget{Percent: np, Period: nper})
	if !looser {
		return say(who, "is held before its next request once it has used "+is, "")
	}
	if old == "" && who == "the agent" {
		return say(who, "may use "+is+" before bento holds it, however fast: with a budget of its own it is held at that, and no longer by the rules on pace", "the plan's own limit still applies")
	}
	if old == "" {
		return say(who, "may use "+is+" before bento holds it", "the rules on pace still hold")
	}
	return say(who, "may use "+is+" before bento holds it, in place of "+old, "the plan's own limit still applies")
}

func usageRuleRows() []Row {
	var out []Row
	for _, id := range core.UsageRuleIDs {
		out = append(out, ruleRows(id)...)
	}
	return out
}
