package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type usageWindowOut struct {
	Name       string           `json:"name"`
	Percent    float64          `json:"percent"`
	ResetsAt   time.Time        `json:"resets_at,omitzero"`
	ResetSince bool             `json:"reset_since,omitempty"`
	Forecast   string           `json:"forecast,omitempty"`
	Itself     float64          `json:"bento_itself,omitempty"`
	Outside    *usageOutsideOut `json:"outside_bento,omitempty"`
	Legacy     float64          `json:"other_before_told_apart,omitempty"`
}

type usageOutsideOut struct {
	Percent  float64          `json:"percent"`
	BySource []usageSourceOut `json:"by_source,omitempty"`
}

type usageSourceOut struct {
	Source  string  `json:"source"`
	About   string  `json:"about,omitempty"`
	Percent float64 `json:"percent"`
}

type usageAccountOut struct {
	ID          core.ID          `json:"id"`
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	Windows     []usageWindowOut `json:"windows,omitempty"`
	AsOf        time.Time        `json:"as_of,omitzero"`
	Age         string           `json:"age,omitempty"`
	Asking      bool             `json:"asking,omitempty"`
	CantMeasure string           `json:"cant_measure,omitempty"`
	PerToken    bool             `json:"billed_per_token,omitempty"`
}

type usageBudgetOut struct {
	Words   string  `json:"words"`
	Percent int     `json:"percent"`
	Period  string  `json:"period"`
	SetOn   string  `json:"set_on"`
	Used    float64 `json:"used"`
	MayUse  float64 `json:"may_use"`
	Left    float64 `json:"left"`
}

type heldOut struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until,omitzero"`
	For   string    `json:"for"`
}

type usageAgentOut struct {
	ID         core.ID         `json:"id"`
	Title      string          `json:"title"`
	Account    string          `json:"account,omitempty"`
	Week       string          `json:"week,omitempty"`
	AsReported string          `json:"as_reported,omitempty"`
	Part       float64         `json:"part_of_week"`
	LastHour   float64         `json:"last_hour"`
	InTotal    float64         `json:"in_total"`
	Budget     *usageBudgetOut `json:"budget,omitempty"`
	NoBudget   string          `json:"cant_have_budget,omitempty"`
	HeldNow    string          `json:"held_now,omitempty"`
	HeldSince  *heldOut        `json:"held_since,omitempty"`
	LastHeld   *heldOut        `json:"last_held,omitempty"`
}

type usageRuleOut struct {
	Rule    string `json:"rule"`
	Percent int    `json:"percent"`
	Hours   int    `json:"hours"`
	Action  string `json:"action"`
	Words   string `json:"words"`
}

func (a *App) getUsage(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Agent string `json:"agent"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sc := a.scopeOf(caller.ID)
	now := a.clock()
	out := map[string]any{}
	var agents []core.Agent
	switch {
	case strings.TrimSpace(args.Agent) != "" || caller.Agent():
		ag, err := a.restartTarget(sc, args.Agent)
		if err != nil {
			return nil, err
		}
		agents = []core.Agent{ag}
		key := "you"
		if ag.PaneID != sc.pane {
			key = "agent"
		}
		out[key] = a.usageAgentOut(ag, now)
	default:
		var list []usageAgentOut
		for _, ag := range a.State.Agents {
			if sc.sees(ag.SpaceID) {
				agents = append(agents, ag)
				list = append(list, a.usageAgentOut(ag, now))
			}
		}
		out["agents"] = list
	}
	out["accounts"] = a.usageAccountsOut(agents, now)
	var rules []usageRuleOut
	for _, id := range core.UsageRuleIDs {
		r := a.State.Settings.UsageRule(id)
		rules = append(rules, usageRuleOut{Rule: string(id), Percent: r.Percent, Hours: r.Hours, Action: string(r.Action), Words: "when one agent " + r.Words() + ": " + ruleActionWords(r.Action)})
	}
	out["rules"] = rules
	if w, ok := a.State.WhileStatus(now); ok {
		out["budget_for_a_while"] = map[string]any{"words": w.Words, "percent": w.Percent, "started": w.Started, "until": w.Until}
	}
	if a.keyUses != nil {
		out["keys"] = keyUsesOut(a.keyUses(), now)
	}
	return out, nil
}

func (a *App) SetKeyUses(f func() keytally.Tally) { a.keyUses = f }

func keyUsesOut(t keytally.Tally, now time.Time) map[string]any {
	type actionOut struct {
		Action string `json:"action"`
		Name   string `json:"name"`
		ByKey  int    `json:"by_key"`
		ByHand int    `json:"by_hand"`
	}
	var actions []actionOut
	var all keytally.Split
	for a, s := range t.Splits(now) {
		all.Key += s.Key
		all.Hand += s.Hand
		name := string(a)
		if info, ok := keymap.Lookup(a); ok {
			name = info.Label
		}
		actions = append(actions, actionOut{Action: string(a), Name: name, ByKey: s.Key, ByHand: s.Hand})
	}
	slices.SortFunc(actions, func(x, y actionOut) int {
		return cmp.Or(cmp.Compare(y.ByHand-y.ByKey, x.ByHand-x.ByKey), cmp.Compare(x.Action, y.Action))
	})
	out := map[string]any{
		"words":   "this Mac's uses of bento's actions by their key and by hand (a click, a menu, Find Action) in the last 30 days; the user sees them in Keyboard Shortcuts",
		"days":    keytally.SplitDays,
		"by_key":  all.Key,
		"by_hand": all.Hand,
		"actions": actions,
	}
	if total := all.Key + all.Hand; total > 0 {
		out["percent_by_key"] = (all.Key*100 + total/2) / total
	}
	if !t.SplitSince.IsZero() {
		out["counted_since"] = t.SplitSince
	}
	return out
}

func ruleActionWords(a core.UsageRuleAction) string {
	switch a {
	case core.UsageRuleHold:
		return "bento holds it before its next request and asks the user"
	case core.UsageRuleTell:
		return "bento tells the user"
	}
	return "off"
}

func (a *App) usageAccountsOut(agents []core.Agent, now time.Time) []usageAccountOut {
	var ids []core.ID
	for _, ag := range agents {
		if acc, ok := a.State.PaneAccount(ag.PaneID); ok && !slices.Contains(ids, acc.ID) {
			ids = append(ids, acc.ID)
		}
	}
	for _, kind := range []core.AgentKind{core.AgentClaude, core.AgentCodex} {
		for _, acc := range a.State.MacAccounts(kind) {
			if !slices.Contains(ids, acc.ID) {
				ids = append(ids, acc.ID)
			}
		}
	}
	if (a.State.OpencodeGoInUse() || !a.State.AccountMeter(core.OpencodeOwnSignIn).At.IsZero()) && !slices.Contains(ids, core.OpencodeOwnSignIn) {
		ids = append(ids, core.OpencodeOwnSignIn)
	}
	out := []usageAccountOut{}
	for _, id := range ids {
		acc, ok := a.State.Account(id)
		if !ok {
			continue
		}
		m := a.State.AccountMeter(id)
		o := usageAccountOut{ID: id, Name: acc.Name, Kind: string(acc.Kind), AsOf: m.At, PerToken: acc.Kind != core.AccountPlan, Asking: a.State.AskingLimits(id)}
		if !m.At.IsZero() {
			o.Age = core.ReadingAge(m.At, now)
		}
		for _, l := range m.Limits {
			w := usageWindowOut{Name: l.Name(), Percent: l.Percent, ResetsAt: l.ResetsAt}
			if !l.ResetsAt.IsZero() && !now.Before(l.ResetsAt) {
				w.Percent, w.ResetSince = 0, true
			}
			if f, ok := a.State.UsageForecast(id, l.Key()); ok && l.Weekly() {
				w.Forecast = core.ForecastWords(f, l.ResetsAt, now.Location())
			}
			if l.Weekly() {
				a.usageFromOut(&w, acc, l, now)
			}
			o.Windows = append(o.Windows, w)
		}
		if since, blind := a.State.UsageCantMeasure(id, now); blind && !o.PerToken {
			o.CantMeasure = "no reading yet"
			if !since.IsZero() {
				o.CantMeasure = "no reading since " + since.Format(time.RFC3339)
			}
		}
		out = append(out, o)
	}
	return out
}

func (a *App) usageFromOut(w *usageWindowOut, acc core.Account, l core.UsageLimit, now time.Time) {
	s := a.State
	end := l.ResetsAt
	this := core.SplitUsageWeek(s.UsageHours(acc.ID, end.Add(-7*24*time.Hour), end), l.Key(), end)
	from := s.UsageFrom(acc.ID, l, this, now)
	w.Itself, w.Legacy = round1(from.Itself), round1(from.Legacy)
	if round1(from.Outside) == 0 {
		return
	}
	out := &usageOutsideOut{Percent: round1(from.Outside)}
	for _, p := range from.Parts {
		if round1(p.Percent) == 0 {
			continue
		}
		name, about := from.SourceWords(p, acc.Agent, now)
		out.BySource = append(out.BySource, usageSourceOut{Source: name, About: about, Percent: round1(p.Percent)})
	}
	w.Outside = out
}

func (a *App) usageAgentOut(ag core.Agent, now time.Time) usageAgentOut {
	s := a.State
	o := usageAgentOut{ID: ag.ID, Title: s.AgentTitle(ag.ID), InTotal: round1(s.AgentUsedInTotal(ag.ID))}
	if h := s.AgentRemEnv(ag.ID); h != "" {
		o.AsReported = "in a remote environment: " + s.RemEnvReportsWords(h) + "; this Mac can't check it"
	}
	if p, lim, account, ok := s.AgentPart(ag.ID, now); ok {
		o.Part, o.Week, o.Account = round1(p), s.WeekWordsOn(account, lim), s.AccountName(account)
	}
	if p, _, _, ok := s.AgentUsedWithin(ag.ID, time.Hour, now); ok {
		o.LastHour = round1(p)
	}
	if can, why := s.CanBudget(ag.ID); !can {
		o.NoBudget = why
	}
	if b, name, ok := s.BudgetOf(ag.ID); ok {
		_, used, mayUse, _ := s.BudgetUse(ag.ID, now)
		period := "each_week"
		if b.Period == core.BudgetInTotal {
			period = "in_total"
		}
		if b.Unlimited {
			period = "unlimited"
		}
		o.Budget = &usageBudgetOut{Words: core.BudgetWords(b, name), Percent: b.Percent, Period: period, SetOn: budgetSetOn(b.Owner, name),
			Used: round1(used), MayUse: mayUse, Left: round1(max(mayUse-used, 0))}
	}
	if ag.Hold.Holds() {
		o.HeldNow = "held: its next request waits until the user answers"
		if ask, ok := s.HoldAsk(ag.ID, now); ok && ask.Bar.Under != "" {
			o.HeldNow = ask.Bar.Under
		}
		o.HeldSince = &heldOut{From: ag.Hold.Since, For: now.Sub(ag.Hold.Since).Round(time.Minute).String()}
	}
	if span := ag.LastHeld; span != nil {
		h := &heldOut{From: span.From, Until: span.Until}
		end := span.Until
		if end.IsZero() {
			end = now
		}
		h.For = end.Sub(span.From).Round(time.Minute).String()
		o.LastHeld = h
	}
	return o
}

func budgetSetOn(owner core.BudgetOwner, name string) string {
	switch owner.Kind {
	case core.BudgetOfAgent:
		return "the agent itself"
	case core.BudgetOfWorktree:
		return "its worktree " + name
	case core.BudgetOfSpace:
		return "its space " + name
	}
	return "every agent"
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

type budgetItem struct {
	On        string `json:"on"`
	Agent     string `json:"agent"`
	Worktree  string `json:"worktree"`
	Space     string `json:"space"`
	Percent   *int   `json:"percent"`
	Period    string `json:"period"`
	Remove    bool   `json:"remove"`
	Unlimited bool   `json:"unlimited"`
	Rule      string `json:"rule"`
	Hours     *int   `json:"hours"`
	Action    string `json:"action"`
	While     string `json:"while"`
	Until     string `json:"until"`
	Why       string `json:"why"`
	Ref       string `json:"ref"`
}

type budgetChange struct {
	change     string
	owner      core.BudgetOwner
	keys       []string
	old, value []string
	rule       core.UsageRuleID
	ruleNew    core.UsageRule
	until      time.Time
	percent    int
	dir        spacesettings.Direction
	why, ref   string
	self       bool
	reaches    bool
	title      string
	detail     string
	asks       string
	lets       string
	discard    string
}

func (a *App) setBudgetTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var out any
	var err error
	if lerr := a.onLoop(ctx, func() {
		out, err = a.setBudgets(a.now(), caller, t, raw)
	}); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) setBudgets(now time.Time, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if len(args.Items) == 0 {
		return nil, errors.New("items is empty: one item per change, each with why")
	}
	sc := a.scopeOf(caller.ID)
	var changes []budgetChange
	for i, b := range args.Items {
		var it budgetItem
		if err := json.Unmarshal(b, &it); err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		ch, err := a.budgetChangeOf(sc, caller, it, now)
		if err != nil {
			if len(args.Items) > 1 {
				return nil, fmt.Errorf("item %d: %w; nothing was changed or staged", i+1, err)
			}
			return nil, err
		}
		changes = append(changes, ch)
	}
	var rows []core.ApprovalItem
	var stage []bool
	for _, ch := range changes {
		askFirst := !caller.Agent() && a.State.Settings.Concierge.AskFirst()
		owner := a.budgetOwnerSpace(ch.owner)
		outside := owner != "" && a.outsideItsSpace(sc, owner)
		staged := ch.dir == spacesettings.Looser || ch.self || caller.Agent() && ch.reaches || askFirst || outside
		stage = append(stage, staged)
		if staged {
			rows = append(rows, a.budgetRow(caller, ch))
		}
	}
	if len(rows) > 0 {
		if _, err := a.stageBuilt(now, caller, t, rows); err != nil {
			return nil, err
		}
	}
	var lines []string
	var made []core.ID
	blocks := map[core.ID]string{}
	for i, ch := range changes {
		if stage[i] {
			continue
		}
		ids, held, err := a.budgetAtOnce(now, caller, sc, ch)
		if err != nil {
			lines = append(lines, "failed: "+ch.title+": "+err.Error())
			continue
		}
		made = append(made, ids...)
		line := "done at once: " + ch.title + " (it tightens)"
		if len(held) > 0 {
			line += "; held now: " + strings.Join(held, ", ")
			if len(ids) > 0 {
				blocks[ids[len(ids)-1]] = heldNowWords(held)
			}
		}
		lines = append(lines, line+"; the user has Undo and Settings › History for it")
	}
	if len(made) > 0 && !caller.Agent() {
		a.apply(now, core.NoteChangesAtOnce{IDs: made, Blocks: blocks})
	}
	for _, row := range rows {
		ref := a.stagedRef(caller.ID, row.Ref)
		var note string
		switch {
		case row.SelfRequest():
			note = "your own budget: the user approves or discards it; Discard means no, and a new request replaces this one"
		case row.Param("direction") == "looser":
			note = "it loosens: " + row.Param(core.BudgetParamLets) + "; staged for the user's approval"
		default:
			note = "it reaches every space's agents: staged for the user's approval"
		}
		lines = append(lines, fmt.Sprintf("%s staged: %s; %s", ref, row.Title, note))
	}
	if len(rows) > 0 {
		lines = append(lines, "when everything for this request is staged, call request_approval with every row, in the order they run")
	}
	return strings.Join(lines, "\n"), nil
}

func heldNowWords(held []string) string {
	if len(held) == 1 {
		return held[0] + " is held now"
	}
	return strconv.Itoa(len(held)) + " agents are held now"
}

func (a *App) budgetChangeOf(sc toolScope, caller concierge.Caller, it budgetItem, now time.Time) (budgetChange, error) {
	ch := budgetChange{why: strings.TrimSpace(it.Why), ref: strings.TrimSpace(it.Ref)}
	if ch.why == "" {
		return ch, errors.New("why is empty: say the user's words or what the work needs; the user reads it")
	}
	switch {
	case it.While != "":
		return a.whileChangeOf(caller, it, ch, now)
	case it.Rule != "":
		return a.ruleChangeOf(it, ch)
	}
	return a.ownerChangeOf(sc, caller, it, ch, now)
}

func (a *App) whileChangeOf(caller concierge.Caller, it budgetItem, ch budgetChange, now time.Time) (budgetChange, error) {
	ch.reaches = true
	running, runs := a.State.WhileStatus(now)
	switch it.While {
	case "start":
		if runs {
			return ch, fmt.Errorf("a budget for a while runs already, until %s: end it first (while: end), then start the new one", core.UsageClock(running.Until, now))
		}
		if it.Percent == nil || *it.Percent < 1 || *it.Percent > 100 {
			return ch, errors.New("percent is required: at most 1 to 100% of a week, for all agents together on each account")
		}
		until, err := time.Parse(time.RFC3339, strings.TrimSpace(it.Until))
		if err != nil {
			return ch, fmt.Errorf("until %q is no ISO time (2026-11-15T08:00:00+01:00)", it.Until)
		}
		if !until.After(now) {
			return ch, errors.New("until is past: the budget for a while ends at a time to come")
		}
		ch.change, ch.until, ch.percent, ch.dir = "start_while", until, *it.Percent, spacesettings.Tighter
		ch.title = fmt.Sprintf("Budget until %s: all agents together, %d%% of a week on each account", core.UsageClock(until, now), *it.Percent)
	case "end":
		if !runs {
			return ch, errors.New("no budget for a while runs")
		}
		ch.change, ch.until, ch.dir = core.BudgetChangeEndWhile, running.Until, spacesettings.Looser
		ch.title = "End the budget until " + core.UsageClock(running.Until, now) + " now"
		ch.detail = running.Words
		ch.lets = "every agent it holds goes on, and nothing holds bento's agents together until a new one starts"
	default:
		return ch, fmt.Errorf("while is start or end, not %q", it.While)
	}
	return ch, nil
}

func (a *App) ruleChangeOf(it budgetItem, ch budgetChange) (budgetChange, error) {
	ch.reaches, ch.change, ch.rule = true, core.BudgetChangeRule, core.UsageRuleID(it.Rule)
	if !slices.Contains(core.UsageRuleIDs, ch.rule) {
		return ch, fmt.Errorf("rule is burst (the first) or day (the second), not %q", it.Rule)
	}
	was := a.State.Settings.UsageRule(ch.rule)
	r := was
	if it.Percent != nil {
		r.Percent = *it.Percent
	}
	if it.Hours != nil {
		r.Hours = *it.Hours
	}
	if it.Action != "" {
		r.Action = core.UsageRuleAction(it.Action)
	}
	if r == was {
		return ch, fmt.Errorf("the %s rule is %s already: %s", it.Rule, ruleShort(was), "nothing to change")
	}
	cmd := core.SetUsageRule{Rule: ch.rule, Percent: r.Percent, Hours: r.Hours, Action: r.Action}
	if _, err := core.Apply(cloneRules(a.State), cmd); err != nil {
		return ch, err
	}
	ch.ruleNew = r
	ch.dir = spacesettings.Neutral
	prefix := "usage.rules." + string(ch.rule) + "."
	for _, kv := range [][3]string{
		{"percent", strconv.Itoa(was.Percent), strconv.Itoa(r.Percent)},
		{"hours", strconv.Itoa(was.Hours), strconv.Itoa(r.Hours)},
		{"action", string(was.Action), string(r.Action)},
	} {
		if kv[1] == kv[2] {
			continue
		}
		row, _ := appsettings.Find(prefix + kv[0])
		ch.keys, ch.old, ch.value = append(ch.keys, prefix+kv[0]), append(ch.old, kv[1]), append(ch.value, kv[2])
		switch d := row.Direction(kv[1], kv[2]); {
		case d == spacesettings.Looser:
			ch.dir = d
			if l := appsettings.LetsOf(prefix+kv[0], kv[1], kv[2], d); l.What != "" && ch.lets == "" {
				ch.lets = l.Who + " " + l.What
			}
		case d == spacesettings.Tighter && ch.dir == spacesettings.Neutral:
			ch.dir = d
		}
	}
	name := []string{"First rule on pace", "Second rule on pace"}[slices.Index(core.UsageRuleIDs, ch.rule)]
	ch.title = name + ": " + ruleShort(was) + " → " + ruleShort(r)
	return ch, nil
}

func cloneRules(s *core.State) *core.State {
	c := core.NewState()
	c.Settings.UsageBurst, c.Settings.UsageDay = s.Settings.UsageBurst, s.Settings.UsageDay
	return c
}

func ruleShort(r core.UsageRule) string {
	action := map[core.UsageRuleAction]string{core.UsageRuleTell: "Tell Me", core.UsageRuleHold: "Hold It", core.UsageRuleOff: "Off"}[r.Action]
	return fmt.Sprintf("%d%% within %s, %s", r.Percent, hoursOf(r.Hours), action)
}

func hoursOf(h int) string {
	if h == 1 {
		return "1 hour"
	}
	return strconv.Itoa(h) + " hours"
}

func (a *App) ownerChangeOf(sc toolScope, caller concierge.Caller, it budgetItem, ch budgetChange, now time.Time) (budgetChange, error) {
	ch.change = core.BudgetChangeBudget
	s := a.State
	var where string
	switch on := cmp.Or(it.On, "agent"); on {
	case "agent":
		ag, err := a.restartTarget(sc, it.Agent)
		if err != nil {
			return ch, err
		}
		if can, why := s.CanBudget(ag.ID); !can {
			return ch, errors.New(s.AgentTitle(ag.ID) + " " + why + ": no budget reaches it")
		}
		ch.owner = core.BudgetOwner{Kind: core.BudgetOfAgent, ID: ag.ID}
		ch.self = caller.Agent() && ag.PaneID == sc.pane
		sp, wt := a.whereIs(ag)
		where = "in " + sp.Name + " · " + wt.DisplayName()
	case "worktree":
		sp, wt, err := a.findWorktree(sc, it.Worktree)
		if err != nil {
			return ch, err
		}
		ch.owner = core.BudgetOwner{Kind: core.BudgetOfWorktree, ID: wt.ID}
		where = "in " + sp.Name
	case "space":
		sp, err := a.findSpace(sc, it.Space)
		if err != nil {
			return ch, err
		}
		ch.owner = core.BudgetOwner{Kind: core.BudgetOfSpace, ID: sp.ID}
	case "everything":
		ch.owner, ch.reaches = core.BudgetOwner{Kind: core.BudgetOfEverything}, true
	default:
		return ch, fmt.Errorf("on is agent, worktree, space or everything, not %q", on)
	}
	value := ""
	switch {
	case it.Unlimited:
		if ch.owner.Kind != core.BudgetOfAgent {
			return ch, errors.New("unlimited is an agent's own budget: on is agent")
		}
		if it.Percent != nil || it.Period != "" || it.Remove {
			return ch, errors.New("unlimited takes no percent, period or remove")
		}
		value = appsettings.UnlimitedValue
	case !it.Remove:
		if it.Percent == nil {
			return ch, errors.New("percent is required (1 to 100% of a week), or remove: true")
		}
		v := strconv.Itoa(*it.Percent) + "%"
		switch it.Period {
		case "", "each_week":
			v += " each week"
		case "in_total":
			v += " in total"
		default:
			return ch, fmt.Errorf("period is each_week or in_total, not %q", it.Period)
		}
		percent, period, _, err := appsettings.ParseBudget(v)
		if err != nil {
			return ch, err
		}
		value = appsettings.BudgetValue(core.Budget{Percent: percent, Period: period})
	}
	key := appsettings.BudgetKey(ch.owner)
	row, _ := appsettings.Find(key)
	old := row.Get(s, key)
	stands := a.budgetStands(ch.owner, old)
	name := appsettings.BudgetOwnerName(s, ch.owner)
	if old == value {
		return ch, fmt.Errorf("the budget %s is %s already: nothing to change", name, cmp.Or(old, "none"))
	}
	ch.keys, ch.old, ch.value = []string{key}, []string{old}, []string{value}
	ch.dir = appsettings.DirectionOn(s, key, old, value)
	if it.Unlimited {
		ch.dir = spacesettings.Looser
	}
	ch.title = "Budget " + name + ": " + cmp.Or(old, "none") + " → " + cmp.Or(value, "none")
	ch.detail = where
	who := strings.TrimPrefix(strings.TrimPrefix(name, "of "), "for ")
	ch.lets = a.budgetLets(ch, who, stands, value, now)
	ch.self = ch.self && ch.dir == spacesettings.Looser
	if ch.self {
		ch.title = s.AgentTitle(ch.owner.ID) + " asks for a higher budget"
		switch value {
		case "":
			ch.title = s.AgentTitle(ch.owner.ID) + " asks to have no budget of its own"
		case appsettings.UnlimitedValue:
			ch.title = s.AgentTitle(ch.owner.ID) + " asks to be unlimited"
		}
		ch.asks = cmp.Or(value, "no budget of its own")
		if stands != "" {
			ch.asks += ", in place of " + stands
		}
		ch.detail = where + " · asked just now"
		if b, used, _, ok := s.BudgetUse(ch.owner.ID, now); ok {
			ch.detail += fmt.Sprintf(" · it stands at %s of its %s%s", core.UsedPercent(used), b.Words(), s.AgentPartMark(ch.owner.ID))
			ch.discard = fmt.Sprintf("it goes on with %s and is held there", b.Words())
		}
	}
	return ch, nil
}

func (a *App) budgetLets(ch budgetChange, who, old, value string, now time.Time) string {
	s := a.State
	if ch.owner.Kind != core.BudgetOfAgent {
		who = "each agent " + strings.TrimPrefix(who, "each agent ")
	}
	if value == "" {
		lets := who + " go on with no budget here"
		if ch.owner.Kind == core.BudgetOfAgent {
			if above, name, ok := s.BudgetAbove(ch.owner); ok {
				return lets + ": the next one up holds it, " + core.BudgetWords(above, name)
			}
			return lets + ": nothing holds it but the rules on pace"
		}
		return lets + ": a budget set nearer, or further up, still holds them"
	}
	if appsettings.IsUnlimited(value) {
		return who + " is held by none of bento's limits: no budget above it, no rule on pace, not the budget for a while; only its account's own week. No other agent changes."
	}
	lets := who + " use " + value
	if old != "" {
		lets += ", in place of " + old
	}
	if len(ch.keys) == 1 && appsettings.LeavesPaceRule(s, ch.keys[0], ch.old[0], ch.value[0]) {
		lets += "; its own budget replaces the rules on pace"
	}
	if ch.owner.Kind == core.BudgetOfAgent {
		if p, lim, account, ok := s.AgentPart(ch.owner.ID, now); ok {
			lets += fmt.Sprintf(", on %s (%s: %s used so far%s)", s.AccountName(account), s.WeekWordsOn(account, lim), core.UsedPercent(p), s.AgentPartMark(ch.owner.ID))
		}
		return lets + ". No other agent changes."
	}
	return lets + "."
}

func (a *App) budgetStands(owner core.BudgetOwner, own string) string {
	if own != "" {
		return own
	}
	above, name, ok := a.State.BudgetAbove(owner)
	if !ok {
		return ""
	}
	whose := "every agent's"
	if name != "" {
		whose = name + "'s"
	}
	return appsettings.BudgetValue(above) + " · " + whose
}

func (a *App) budgetRow(caller concierge.Caller, ch budgetChange) core.ApprovalItem {
	p := map[string]string{core.BudgetParamChange: ch.change, core.BudgetParamWhy: ch.why, core.BudgetParamLets: ch.lets, "direction": ch.dir.String()}
	switch ch.change {
	case core.BudgetChangeBudget:
		p[core.BudgetParamOwnerKind], p[core.BudgetParamOwnerID] = string(ch.owner.Kind), string(ch.owner.ID)
		p[core.BudgetParamValue], p[core.BudgetParamOld] = ch.value[0], ch.old[0]
	case core.BudgetChangeRule:
		p[core.BudgetParamRule] = string(ch.rule)
		p[core.BudgetParamPercent], p[core.BudgetParamHours], p[core.BudgetParamAction] = strconv.Itoa(ch.ruleNew.Percent), strconv.Itoa(ch.ruleNew.Hours), string(ch.ruleNew.Action)
	case "start_while":
		p["until"], p[core.BudgetParamPercent] = ch.until.Format(time.RFC3339), strconv.Itoa(ch.percent)
	}
	if ch.self {
		p[core.BudgetParamSelf] = "true"
		p["asks"], p["discard"] = ch.asks, ch.discard
	}
	row := core.ApprovalItem{Kind: core.KindSetBudget, Title: ch.title, Detail: ch.detail, Params: p, Replaces: ch.ref}
	if ch.self {
		if card, ok := a.State.ProposalOf(caller.ID); ok {
			for _, list := range [][]core.ApprovalItem{card.Next, card.Items} {
				for _, it := range list {
					if it.SelfRequest() && it.Result == core.ResultPending {
						row.Replaces = it.CallerRef()
					}
				}
			}
		}
	}
	return row
}

func (a *App) budgetOwnerSpace(o core.BudgetOwner) core.ID {
	switch o.Kind {
	case core.BudgetOfAgent:
		if ag, ok := a.State.Agent(o.ID); ok {
			return ag.SpaceID
		}
	case core.BudgetOfWorktree:
		if sp, _, ok := a.worktreeOf(o.ID); ok {
			return sp.ID
		}
	case core.BudgetOfSpace:
		return o.ID
	}
	return ""
}

func (a *App) budgetAtOnce(now time.Time, caller concierge.Caller, sc toolScope, ch budgetChange) ([]core.ID, []string, error) {
	by := changeBy{by: core.SetByConciergeAtOnce, why: ch.why}
	quiet := !caller.Agent()
	if caller.Agent() {
		by = changeBy{by: core.SetByAgent, pane: sc.pane, why: ch.why}
		if ag, ok := a.State.AgentForPane(sc.pane); ok {
			by.agent = ag.Name
		}
	}
	var cmds []core.Command
	switch ch.change {
	case core.BudgetChangeBudget:
		who := ""
		if caller.Agent() {
			who = a.callerName(caller.ID)
		}
		percent, period, none, _ := appsettings.ParseBudget(ch.value[0])
		switch {
		case appsettings.IsUnlimited(ch.value[0]):
			cmds = append(cmds, core.SetBudget{Owner: ch.owner, Unlimited: true, Quiet: quiet, By: who})
		case none:
			cmds = append(cmds, core.RemoveBudget{Owner: ch.owner, Quiet: quiet, By: who})
		default:
			cmds = append(cmds, core.SetBudget{Owner: ch.owner, Percent: percent, Period: period, Quiet: quiet, By: who})
		}
	case core.BudgetChangeRule:
		cmds = append(cmds, core.SetUsageRule{Rule: ch.rule, Percent: ch.ruleNew.Percent, Hours: ch.ruleNew.Hours, Action: ch.ruleNew.Action})
	case "start_while":
		cmds = append(cmds, core.StartBudgetWhile{Until: ch.until, Percent: ch.percent})
	}
	heldBefore := map[core.ID]bool{}
	for _, ag := range a.State.Agents {
		heldBefore[ag.ID] = ag.Hold.Holds()
	}
	seen := map[core.ID]bool{}
	for _, c := range a.State.SettingsHistory {
		seen[c.ID] = true
	}
	restore := a.actAs(by)
	defer restore()
	for _, c := range cmds {
		if err := a.Dispatch(now, c); err != nil {
			return nil, nil, err
		}
	}
	var ids []core.ID
	for _, c := range a.State.SettingsHistory {
		if !seen[c.ID] {
			ids = append(ids, c.ID)
		}
	}
	var held []string
	for _, ag := range a.State.Agents {
		if ag.Hold.Holds() && !heldBefore[ag.ID] {
			word := a.State.AgentTitle(ag.ID)
			if _, used, _, ok := a.State.BudgetUse(ag.ID, now); ok {
				word += " (" + core.UsedPercent(used) + " used" + a.State.AgentPartMark(ag.ID) + ")"
			}
			held = append(held, word)
		}
	}
	return ids, held, nil
}

func (a *App) budgetRowAgain(row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	switch p[core.BudgetParamChange] {
	case core.BudgetChangeBudget, core.BudgetChangeRule, core.BudgetChangeEndWhile, "start_while":
		return row, nil
	}
	return row, fmt.Errorf("a budget's row changes a budget, a rule or the budget for a while, not %q", p[core.BudgetParamChange])
}

func budgetRowCommands(it core.ApprovalItem) ([]core.Command, error) {
	p := it.Param
	switch p(core.BudgetParamChange) {
	case core.BudgetChangeBudget:
		owner := core.BudgetOwner{Kind: core.BudgetOwnerKind(p(core.BudgetParamOwnerKind)), ID: core.ID(p(core.BudgetParamOwnerID))}
		if appsettings.IsUnlimited(p(core.BudgetParamValue)) {
			return []core.Command{core.SetBudget{Owner: owner, Unlimited: true}}, nil
		}
		percent, period, none, err := appsettings.ParseBudget(p(core.BudgetParamValue))
		if err != nil {
			return nil, err
		}
		if none {
			return []core.Command{core.RemoveBudget{Owner: owner}}, nil
		}
		return []core.Command{core.SetBudget{Owner: owner, Percent: percent, Period: period}}, nil
	case core.BudgetChangeRule:
		percent, _ := strconv.Atoi(p(core.BudgetParamPercent))
		hours, _ := strconv.Atoi(p(core.BudgetParamHours))
		return []core.Command{core.SetUsageRule{Rule: core.UsageRuleID(p(core.BudgetParamRule)), Percent: percent, Hours: hours, Action: core.UsageRuleAction(p(core.BudgetParamAction))}}, nil
	case core.BudgetChangeEndWhile:
		return []core.Command{core.EndBudgetWhile{}}, nil
	case "start_while":
		until, err := time.Parse(time.RFC3339, p("until"))
		if err != nil {
			return nil, err
		}
		percent, _ := strconv.Atoi(p(core.BudgetParamPercent))
		return []core.Command{core.StartBudgetWhile{Until: until, Percent: percent}}, nil
	}
	return nil, errors.New("the row names no budget, rule or budget for a while")
}

func (a *App) budgetStillInScope(sc toolScope, it core.ApprovalItem) error {
	if it.Param(core.BudgetParamChange) != core.BudgetChangeBudget {
		return nil
	}
	id := core.ID(it.Param(core.BudgetParamOwnerID))
	switch core.BudgetOwnerKind(it.Param(core.BudgetParamOwnerKind)) {
	case core.BudgetOfAgent:
		if ag, ok := a.State.Agent(id); !ok || !sc.allows(ag.SpaceID) {
			return errors.New("the agent is gone")
		}
	case core.BudgetOfWorktree:
		if sp, _, ok := a.worktreeOf(id); !ok || !sc.allows(sp.ID) {
			return errors.New("the worktree is gone")
		}
	case core.BudgetOfSpace:
		if _, ok := a.State.Space(id); !ok || !sc.allows(id) {
			return errors.New("the space is gone")
		}
	}
	return nil
}
