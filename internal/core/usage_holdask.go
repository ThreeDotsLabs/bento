package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type HoldBarKind string

const (
	BarHeld     HoldBarKind = "held"
	BarHeldRule HoldBarKind = "held-rule"
	BarHeldPool HoldBarKind = "held-pool"
	BarHeldBoth HoldBarKind = "held-both"
	BarByYou    HoldBarKind = "by-you"
	BarAtBudget HoldBarKind = "at-budget"
	BarFree     HoldBarKind = "free"
	BarPlanOut  HoldBarKind = "plan-out"
	BarCant     HoldBarKind = "cant"
	BarWent     HoldBarKind = "went"
	BarClose    HoldBarKind = "close"
)

type HoldAnswer struct {
	Label string
	Line  string
	Cmd   Command
}

type HoldBar struct {
	Kind   HoldBarKind
	Title  string
	Note   string
	Under  string
	Button *HoldAnswer
}

type HoldRow struct {
	Label     string
	Text      string
	AccountID ID
	Limit     UsageLimit
}

type HoldAsk struct {
	AgentID  ID
	Bar      HoldBar
	Asks     bool
	Folded   bool
	Head     string
	Sub      string
	Rows     []HoldRow
	Answers  []HoldAnswer
	Keep     HoldAnswer
	KeepMenu []HoldAnswer
}

func (s *State) HoldAsk(agentID ID, now time.Time) (HoldAsk, bool) {
	ag := s.agent(agentID)
	if ag == nil {
		return HoldAsk{}, false
	}
	out := HoldAsk{AgentID: agentID}
	h := ag.Hold
	switch {
	case h == nil:
		bar, ok := s.unheldBar(ag, now)
		out.Bar = bar
		return out, ok
	case h.Phase == HoldFree:
		out.Bar = s.freeBar(ag, now)
		return out, true
	}
	w := holdWords{s: s, ag: ag, h: h, now: now, name: s.agentTitle(ag)}
	out.Bar = w.bar()
	if l, reached := s.planOut(w.account(), ag.Model, now); reached {
		held := out.Bar.Title
		out.Bar = HoldBar{Kind: BarPlanOut, Title: "The plan's limit is reached · resets " + FormatReset(l.ResetsAt, now),
			Note: "also " + strings.ToLower(held[:1]) + held[1:]}
		if r := h.Reasons[0]; r.Kind == HoldBudget {
			out.Bar.Note += ", " + Budget{Percent: r.Percent, Period: r.Period}.LongWords()
		}
	}
	if !h.Asks() {
		return out, true
	}
	out.Asks, out.Folded = true, h.Kept
	w.ask(&out)
	out.KeepMenu = w.keepMenu(out.Keep)
	return out, true
}

func (w holdWords) keepMenu(keep HoldAnswer) []HoldAnswer {
	var until time.Time
	switch r := w.h.Reasons[0]; {
	case r.Kind == HoldWhile && w.s.While != nil:
		until = w.s.While.Until
	case r.Kind != HoldBudget || r.Period != BudgetInTotal:
		until = r.Week
	}
	if !until.IsZero() {
		keep.Label += " Until " + w.clock(until)
	}
	return []HoldAnswer{keep, {Label: "Close the Agent", Cmd: CloseTab{ID: w.ag.TabID},
		Line: "Closes " + w.name + " (" + w.s.KeyOf(KeyCloseTab) + "). Undo restores it, still held."}}
}

func (s *State) planOut(account ID, model string, now time.Time) (UsageLimit, bool) {
	for _, l := range s.AccountMeter(account).Limits {
		if model != "" && !l.DrawnOnBy(model) {
			continue
		}
		if l.Percent >= 100 && l.running(now) {
			return l, true
		}
	}
	return UsageLimit{}, false
}

func (s *State) unheldBar(ag *Agent, now time.Time) (HoldBar, bool) {
	if ok, _ := s.CanBudget(ag.ID); !ok || s.Unlimited(ag.ID) {
		return HoldBar{}, false
	}
	acc, _ := s.PaneAccount(ag.PaneID)
	b, budgeted := s.budgetInForce(ag)
	if since, blind := s.UsageCantMeasure(acc.ID, now); blind && ag.InTurn() {
		bar := HoldBar{Kind: BarCant, Title: "Can't measure " + acc.Name + " yet",
			Note: "pace rules are waiting for the next reading; nothing is held in the meantime"}
		if !since.IsZero() {
			bar.Title = "Can't measure " + acc.Name + " since " + usageClock(since, now)
		}
		if budgeted {
			bar.Note = "its budget of " + b.Words() + " is waiting for the next reading; nothing is held in the meantime"
		}
		return bar, true
	}
	if !budgeted {
		return HoldBar{}, false
	}
	more := s.allowed(ag.ID, b, now)
	r, ok := s.ReachOf(ag.ID, now)
	close := ok && r.Close
	if !close && more == 0 {
		return HoldBar{}, false
	}
	_, lim, _, _ := s.budgetUsed(ag, b, now)
	period := s.periodWordsOn(acc.ID, b.Period, lim.Key())
	if !close {
		return HoldBar{Kind: BarWent, Title: fmt.Sprintf("Goes on to %d%% %s", b.Percent+more, period)}, true
	}
	bar := HoldBar{Kind: BarClose, Title: "Close to its budget",
		Note: fmt.Sprintf("used %s of its %s %s", wholePercent(r.Used), wholePercent(r.MayUse), period)}
	if more > 0 {
		bar.Title = fmt.Sprintf("Goes on to %d%% %s", b.Percent+more, period)
	}
	if when := r.reachWords(now); when != "" {
		bar.Note += " · at its pace it reaches it " + when
	}
	act := closeActions(ag, r.Budget)[0]
	bar.Button = &HoldAnswer{Label: act.Label, Cmd: act.Cmd, Line: "Its budget, before it is held."}
	return bar, true
}

func (w holdWords) accountRow(account ID, lim UsageLimit) HoldRow {
	text := w.s.accountName(account) + " · " + weekRead(lim)
	if f, ok := w.s.UsageForecast(account, lim.Key()); ok && (f.Kind == ForecastLikely || f.Kind == ForecastEnough) {
		text += " · " + ForecastWords(f, lim.ResetsAt, w.now.Location())
	} else if !lim.ResetsAt.IsZero() {
		text += " · resets " + FormatReset(lim.ResetsAt, w.now)
	}
	return HoldRow{Label: "the account", Text: text, AccountID: account, Limit: lim}
}

func weekRead(l UsageLimit) string {
	name := "week"
	if l.Scope != "" {
		name = l.Scope
	}
	return name + " " + wholePercent(l.Percent) + " used"
}

func countWord(n int) string {
	words := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func typedWords(line string) string { return "bento types into it: " + strconv.Quote(line) }

func (s *State) freeBar(ag *Agent, now time.Time) HoldBar {
	h := ag.Hold
	bar := HoldBar{Kind: BarFree, Title: "No longer held",
		Button: &HoldAnswer{Label: "Resume", Line: typedWords(h.Line), Cmd: ResumeHeld{AgentIDs: []ID{ag.ID}}}}
	var first HoldReason
	if len(h.Was) > 0 {
		first = h.Was[0]
	}
	why := "since " + usageClock(h.Freed, now)
	switch h.FreedBy {
	case FreedByReset:
		why = "the week reset " + usageClock(first.Week, now)
		if first.Kind == HoldBudget {
			bar.Title = "Its budget is free again"
		}
	case FreedByWhileEnd:
		bar.Title = "bento's budget for a while ended"
		why = "at " + usageClock(h.Freed, now)
	}
	bar.Note = why + " · its turn ended while it was held · Resume types " + strconv.Quote(h.Line)
	return bar
}

type holdWords struct {
	s    *State
	ag   *Agent
	h    *UsageHold
	now  time.Time
	name string
}

func (w holdWords) account() ID {
	if id := w.h.Reasons[0].AccountID; id != "" {
		return id
	}
	acc, _ := w.s.PaneAccount(w.ag.PaneID)
	return acc.ID
}

func (w holdWords) clock(at time.Time) string { return usageClock(at, w.now) }

func (w holdWords) what(r HoldReason) string {
	switch r.Kind {
	case HoldBudget:
		return "its budget"
	case HoldPace:
		return partOfWeek(r.Percent) + " of this week " + withinWords(r.Hours)
	case HoldWhile:
		return "bento's budget until " + w.clock(r.Until)
	}
	return "you"
}

func (w holdWords) under(r HoldReason) string {
	switch r.Kind {
	case HoldBudget:
		return "at its budget, " + Budget{Percent: r.Percent, Period: r.Period}.Words()
	case HoldPace:
		return partOfWeek(r.Percent) + " of the week " + withinWords(r.Hours)
	}
	return w.what(r)
}

func (w holdWords) resumes() bool { return w.h.Phase == HoldEnded && len(w.h.Reasons) == 1 }

func (w holdWords) andResume(a HoldAnswer) HoldAnswer {
	a.Label += " and Resume"
	a.Cmd = AnswerAndResume{AgentID: w.ag.ID, Answer: a.Cmd}
	return a
}

func (w holdWords) bar() HoldBar {
	first, rest := w.h.Reasons[0], w.h.Reasons[1:]
	if w.h.ByYou() {
		return w.byYouBar(first)
	}
	atNext := "its next request will wait and ask you"
	var held, at HoldBar
	switch first.Kind {
	case HoldBudget:
		b, used := w.budget(first)
		held = HoldBar{Kind: BarHeld, Title: "Held at its budget", Note: b.LongWords() + " · used " + usedPercent(used) + w.s.AgentPartMark(w.ag.ID)}
		at = HoldBar{Title: "At its budget", Note: b.LongWords() + " · " + atNext, Under: w.under(first)}
	case HoldPace:
		used, _, since, _ := w.s.AgentUsedWithin(w.ag.ID, time.Duration(first.Hours)*time.Hour, w.now)
		held = HoldBar{Kind: BarHeldRule, Title: "Held: " + w.what(first), Note: "used " + usedPercent(used)}
		if !since.IsZero() {
			held.Note += " since " + w.clock(since)
		}
		held.Note += w.s.AgentPartMark(w.ag.ID)
		at = HoldBar{Title: "At " + w.what(first), Note: atNext, Under: "at " + w.under(first)}
	default:
		n := len(w.s.heldBy(HoldWhile, first.AccountID))
		held = HoldBar{Kind: BarHeldPool, Title: "Held: " + w.what(first),
			Note: "reached at " + w.clock(w.reached(first)) + " · " + agentsCount(n) + " " + forCount(n, "waits", "wait")}
		at = HoldBar{Title: "At " + w.what(first), Note: atNext, Under: "at " + w.under(first)}
	}
	bar := held
	bar.Under = "held · " + w.under(first)
	if until := w.h.WaitsUntil(); !until.IsZero() {
		if w.now.Before(until) {
			bar.Note += " · its request waits until " + w.clock(until) + ", then its turn ends"
		} else {
			bar.Note += " · its request waited until " + w.clock(until) + ": its turn ends"
		}
	}
	if w.h.Phase == HoldOver {
		bar = at
		bar.Kind = BarAtBudget
	}
	if len(rest) > 0 {
		if w.h.Phase != HoldOver {
			bar.Kind, bar.Note = BarHeldBoth, ""
		}
		for _, r := range rest {
			bar.Title += ", and by " + w.what(r)
		}
	}
	return bar
}

func (w holdWords) byYouBar(r HoldReason) HoldBar {
	bar := HoldBar{Kind: BarByYou, Title: "Held by you", Under: "held by you"}
	letGo := HoldAnswer{Label: "Let It Go On", Cmd: LetGoOn{AgentIDs: []ID{w.ag.ID}},
		Line: w.name + " goes on from its next request. Nothing else changes."}
	switch w.h.Phase {
	case HoldWaits:
		bar.Note = "since " + w.clock(r.Since) + " · its request waits"
		letGo.Line = w.name + " resumes and sends its waiting request. Nothing else changes."
	case HoldEnded:
		bar.Note = "since " + w.clock(r.Since) + " · its turn ended while it was held"
		letGo.Line = w.name + " goes on. " + typedWords(fmt.Sprintf("Go on. bento held you %s from %s to %s.", r.how(), w.clock(w.h.Since), w.clock(w.now)))
		letGo = w.andResume(letGo)
	default:
		bar.Note = "since " + w.clock(r.Since) + " · its next request waits"
	}
	bar.Button = &letGo
	return bar
}

func (w holdWords) reached(r HoldReason) time.Time {
	if wh := w.s.While; wh != nil {
		if at, ok := wh.Reached[r.AccountID]; ok {
			return at
		}
	}
	return r.Since
}

func (w holdWords) budget(r HoldReason) (Budget, float64) {
	b := Budget{ID: r.BudgetID, Percent: r.Percent, Period: r.Period}
	if in, ok := w.s.budgetInForce(w.ag); ok {
		b = in
	}
	used, _, _, _ := w.s.budgetUsed(w.ag, b, w.now)
	return b, used
}

func (w holdWords) ask(out *HoldAsk) {
	first, rest := w.h.Reasons[0], w.h.Reasons[1:]
	place := w.s.agentPlace(w.ag)
	held := "held " + FormatAge(w.h.Since, w.now) + ", before its next request"
	turn := "its turn and terminal stay as they are"
	if w.h.Phase == HoldEnded {
		turn = "its turn ended when bento held it; its conversation is intact"
	}
	switch first.Kind {
	case HoldBudget:
		out.Head = w.name + " is held at its budget"
		out.Sub = place + " · " + held + " · " + turn
		w.budgetAsk(out, first, rest)
	case HoldPace:
		out.Head = w.name + " is held: " + w.what(first)
		out.Sub = place + " · " + held + " · bento holds an agent at this pace unless you say otherwise"
		if w.h.Phase == HoldEnded {
			out.Sub += " · " + turn
		}
		w.paceAsk(out, first, rest)
	default:
		w.whileAsk(out, first, rest)
		return
	}
	if len(rest) == 0 {
		return
	}
	out.Head = w.name + " is held twice: " + w.what(first)
	out.Sub = place + " · " + w.what(first) + " reached at " + w.clock(first.Since)
	if first.Kind == HoldBudget {
		out.Sub = place + " · its own " + Budget{Percent: first.Percent, Period: first.Period}.Words() + " reached at " + w.clock(first.Since)
	}
	var still []string
	for _, r := range rest {
		if r.Kind != HoldWhile {
			out.Head += ", and by you"
			out.Sub += " · held by you since " + w.clock(r.Since)
			still = append(still, "your own hold, until Let It Go On")
			continue
		}
		out.Head += ", and " + w.what(r)
		out.Sub += " · bento's budget for a while reached at " + w.clock(w.reached(r))
		text := w.what(r)
		if others := len(w.s.heldBy(HoldWhile, r.AccountID)) - 1; others > 0 {
			text += fmt.Sprintf(", with %d other %s", others, forCount(others, "agent", "agents"))
		}
		still = append(still, text)
	}
	out.Rows = append(out.Rows[:1:1], HoldRow{Label: "still holds", Text: "after any answer here: " + strings.Join(still, "; ")})
}

func (w holdWords) stays(rest []HoldReason) string {
	var parts []string
	for _, r := range rest {
		if r.Kind == HoldWhile {
			until := w.clock(r.Until)
			parts = append(parts, "It stays held by bento's budget until "+until+". End it from the status bar or wait until "+until+".")
			continue
		}
		parts = append(parts, "It stays held by you until Let It Go On.")
	}
	return strings.Join(parts, " ")
}

func (w holdWords) budgetAsk(out *HoldAsk, r HoldReason, rest []HoldReason) {
	b, used := w.budget(r)
	account := w.s.accountName(r.AccountID)
	lim, _ := limitOf(w.s.AccountMeter(r.AccountID).Limits, r.Limit)
	mayUse := b.Percent + w.s.allowed(w.ag.ID, b, w.now)
	of, onAccount := w.s.weekWordsOn(r.AccountID, r.Limit), " on "+account
	if b.Period == BudgetInTotal {
		of, onAccount = "a week in total", ""
	}

	usedText := usedPercent(used) + " of " + of
	if len(rest) == 0 {
		usedText += ", its budget of " + b.Words()
		if mayUse > b.Percent {
			usedText += fmt.Sprintf(" and %d%% more", mayUse-b.Percent)
		}
		if b.Period == BudgetEachWeek && !lim.ResetsAt.IsZero() {
			usedText += ", since " + w.clock(lim.ResetsAt.Add(-lim.Length()))
		}
	}
	hour, _, _, _ := w.s.AgentUsedWithin(w.ag.ID, time.Hour, w.now)
	out.Rows = []HoldRow{
		{Label: "used", Text: usedText},
		{Label: "lately", Text: usedPercent(hour) + " in the last hour"},
	}
	out.Rows = append(out.Rows, w.countedRow()...)
	out.Rows = append(out.Rows, w.accountRow(r.AccountID, lim))

	agent := BudgetOwner{Kind: BudgetOfAgent, ID: w.ag.ID}
	how := r.how()

	goesTo := allowedTo(mayUse, used, AllowMore)
	allowed := fmt.Sprintf("Go on. bento held you %s; %d%% more is allowed.", how, goesTo-mayUse)
	allow := HoldAnswer{Label: fmt.Sprintf("Allow %d%% More", AllowMore), Cmd: AllowBudgetMore{AgentID: w.ag.ID},
		Line: fmt.Sprintf("%s goes on until it has used %d%% of %s%s, then is held again. Its budget stays %s. No other agent changes.",
			w.name, goesTo, of, onAccount, b.Words())}
	switch {
	case len(rest) > 0:
		then := "of this week"
		if b.Period == BudgetInTotal {
			then = "in total"
		}
		allow.Line = fmt.Sprintf("Its own budget then allows %d%% %s. %s", goesTo, then, w.stays(rest))
	case w.resumes():
		allow.Line = fmt.Sprintf("%s may use up to %d%% of %s%s, then is held again. %s Its budget stays %s.",
			w.name, goesTo, of, onAccount, typedWords(allowed), b.Words())
		allow = w.andResume(allow)
	}
	out.Answers = append(out.Answers, allow)

	set := HoldAnswer{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: w.ag.ID},
		Line: "Opens its budget: of each week, or in total. It stays held until you set one above what it used."}
	if len(rest) > 0 {
		set.Line += " " + w.stays(rest)
	}
	setLast := false
	if next, ok := nextRaise(max(b.Percent, int(math.Floor(used)))); ok {
		setLast = true
		to := Budget{Percent: next, Period: b.Period}
		raise := HoldAnswer{Label: raiseLabel(to), Cmd: SetBudget{Owner: agent, Percent: next, Period: b.Period},
			Line: fmt.Sprintf("Its budget becomes %d%% of a week%s, this week and the ones after, until you change it in its menu.", next, onAccount)}
		if b.Period == BudgetInTotal {
			raise.Line = fmt.Sprintf("Its budget becomes %d%% of a week in total, over its whole life, until you change it in its menu.", next)
		}
		if b.Owner.Kind != BudgetOfAgent {
			raise.Line = strings.Replace(raise.Line, "Its budget becomes", w.name+" gets a budget of its own:", 1)
		}
		raise.Line += " No other agent's budget changes."
		switch {
		case len(rest) > 0:
			raise.Line += " " + w.stays(rest)
		case w.resumes():
			raise.Label = fmt.Sprintf("Raise to %d%%", next)
			raise.Line += " " + typedWords("Go on. bento held you "+how+"; it is "+to.Words()+" now.")
			raise = w.andResume(raise)
		}
		out.Answers = append(out.Answers, raise)
	} else {
		out.Answers = append(out.Answers, set)
	}

	if b.Owner.Kind == BudgetOfAgent {
		remove := HoldAnswer{Label: "Remove Its Budget", Cmd: RemoveBudget{Owner: agent},
			Line: w.name + " has no budget until you set one; only pace rules apply."}
		frees := true
		if next, name, falls := w.s.budgetBeyond(w.ag); falls {
			nextUsed, _, _, _ := w.s.budgetUsed(w.ag, next, w.now)
			frees = nextUsed < float64(next.Percent)
			again := "so it is held again at"
			if !frees {
				again = "so it stays held, at"
			}
			remove.Line = fmt.Sprintf("%s has no budget of its own until you set one. Then %s, %s %d%%.", w.name, budgetApplies(next, name), again, next.Percent)
		}
		switch {
		case len(rest) > 0:
			remove.Line += " " + w.stays(rest)
		case frees && w.resumes():
			remove.Line += " " + typedWords("Go on. bento held you "+how+"; that budget is removed.")
			remove = w.andResume(remove)
		}
		out.Answers = append(out.Answers, remove)
	}
	if setLast {
		out.Answers = append(out.Answers, set)
	}

	until := "It stays held until you answer."
	if b.Period == BudgetEachWeek && !r.Week.IsZero() {
		until = "It stays held until the week resets (" + w.clock(r.Week) + ") or you answer."
	}
	out.Keep = HoldAnswer{Label: "Keep Holding", Cmd: KeepHolding{AgentID: w.ag.ID}, Line: until + " " + w.nothingLost()}
}

func (s *State) budgetBeyond(ag *Agent) (b Budget, ownerName string, ok bool) {
	for _, owner := range []BudgetOwner{
		{Kind: BudgetOfWorktree, ID: ag.WorktreeID},
		{Kind: BudgetOfSpace, ID: ag.SpaceID},
		{Kind: BudgetOfEverything},
	} {
		if b, ok := s.BudgetFor(owner); ok {
			return b, s.budgetOwnerName(owner), true
		}
	}
	return Budget{}, "", false
}

func budgetApplies(b Budget, ownerName string) string {
	switch b.Owner.Kind {
	case BudgetOfWorktree:
		return "its worktree's applies: " + ownerName + " gives each of its agents " + b.Words()
	case BudgetOfSpace:
		return "its space's applies: " + ownerName + " gives each of its agents " + b.Words()
	}
	return "the one for every agent applies: " + b.Words()
}

func (w holdWords) nothingLost() string {
	if w.h.Phase == HoldEnded {
		return "Its turn ended when bento held it; its conversation is intact."
	}
	if until := w.h.WaitsUntil(); !until.IsZero() {
		return "Its request waits until " + w.clock(until) + ", then its turn ends with bento's sentence; its conversation stays as it is."
	}
	return "Nothing is lost while it's held: its turn, subagents, and terminal stay as they are."
}

func (w holdWords) paceAsk(out *HoldAsk, r HoldReason, rest []HoldReason) {
	rule := w.s.Settings.UsageRule(r.Rule)
	lim, _ := limitOf(w.s.AccountMeter(r.AccountID).Limits, r.Limit)
	used, _, since, _ := w.s.AgentUsedWithin(w.ag.ID, time.Duration(r.Hours)*time.Hour, w.now)
	usedText := usedPercent(used) + " of " + w.s.weekWordsOn(r.AccountID, r.Limit)
	if !since.IsZero() {
		usedText += " since " + w.clock(since)
	}
	if len(rest) == 0 {
		if b, owner, ok := w.s.BudgetOf(w.ag.ID); ok {
			usedText += "; its budget: " + BudgetWords(b, owner)
		} else {
			usedText += "; it has no budget"
		}
	}
	hour, _, _, _ := w.s.AgentUsedWithin(w.ag.ID, time.Hour, w.now)
	out.Rows = []HoldRow{
		{Label: "used", Text: usedText},
		{Label: "lately", Text: usedPercent(hour) + " in the last hour"},
	}
	out.Rows = append(out.Rows, w.countedRow()...)
	out.Rows = append(out.Rows, w.accountRow(r.AccountID, lim))
	how := r.how()
	more := paceMore(rule)
	had := r.Percent + w.s.allowedPace(w.ag.ID, r.Rule, w.now)
	mayUse := allowedTo(had, used, more)

	allow := HoldAnswer{Label: fmt.Sprintf("Allow %d%% More", more), Cmd: AllowPaceMore{AgentID: w.ag.ID, Rule: r.Rule},
		Line: fmt.Sprintf("%s goes on until it has used %d%% of %s, then is held again. The rule stays: bento holds any agent that %s.",
			w.name, mayUse, w.s.weekWordsOn(r.AccountID, r.Limit), rule.Words())}
	dont := HoldAnswer{Label: onlyTellLabel(rule), Cmd: DontHoldAtPace{Rule: r.Rule, AgentID: w.ag.ID},
		Line: "From now on bento only tells you when an agent " + rule.Words() + ", for every agent, until you change it in " + usageSettingsPage + "."}
	switch {
	case len(rest) > 0:
		allow.Line += " " + w.stays(rest)
		dont.Line += " " + w.stays(rest)
	case w.resumes():
		allow.Line += " " + typedWords(fmt.Sprintf("Go on. bento held you %s; %d%% more is allowed.", how, mayUse-had))
		allow = w.andResume(allow)
		dont.Line += " This agent goes on: " + typedWords("Go on. bento held you "+how+"; it only tells at that pace now.")
		dont = w.andResume(dont)
	default:
		dont.Line += " This agent goes on."
	}
	out.Answers = []HoldAnswer{allow, dont,
		{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: w.ag.ID},
			Line: "Set a weekly or total budget for this agent. Its own budget takes precedence over this pace rule."},
	}
	out.Keep = HoldAnswer{Label: "Keep Holding", Cmd: KeepHolding{AgentID: w.ag.ID},
		Line: "It stays held until the week resets (" + w.clock(r.Week) + ") or you answer. " + w.nothingLost()}
}

func (w holdWords) whileAsk(out *HoldAsk, r HoldReason, rest []HoldReason) {
	wh := w.s.While
	if wh == nil {
		return
	}
	account := w.s.accountName(r.AccountID)
	until := w.clock(wh.Until)
	var names []string
	for _, ag := range w.s.heldBy(HoldWhile, r.AccountID) {
		names = append(names, w.s.agentTitle(ag))
	}
	n := len(names)
	out.Head = fmt.Sprintf("bento reached its budget until %s: %s are held", until, agentsCount(n))
	if n == 1 {
		out.Head = fmt.Sprintf("bento reached its budget until %s: %s is held", until, names[0])
	}
	set, untilDay := w.clock(wh.Started), until
	if strings.Contains(set, " ") && !strings.Contains(until, " ") {
		untilDay = "today " + until
	}
	out.Sub = fmt.Sprintf("you set it %s: all agents together, at most %d%% of a week on each account, until %s · reached on %s at %s",
		set, wh.Percent, untilDay, account, w.clock(w.reached(r)))

	used, key, _ := w.s.whileUsedOn(r.AccountID)
	lim, _ := limitOf(w.s.AccountMeter(r.AccountID).Limits, key)
	out.Rows = []HoldRow{
		{Label: "held", Text: namesUpTo(names, 4)},
		{Label: "used", Text: usedPercent(used) + " of a week since " + w.clock(wh.Started) + " · " + account + " stands at " + wholePercent(lim.Percent),
			AccountID: r.AccountID, Limit: lim},
	}
	var under []string
	for _, acc := range w.s.usageAccounts() {
		if u, _, ok := w.s.whileUsedOn(acc.ID); ok && acc.ID != r.AccountID && u < float64(wh.Percent+wh.More[acc.ID]) {
			under = append(under, acc.Name)
		}
	}
	switch len(under) {
	case 0:
	case 1:
		out.Rows = append(out.Rows, HoldRow{Label: "not held", Text: under[0] + " is under its limit; its agents keep running"})
	default:
		out.Rows = append(out.Rows, HoldRow{Label: "not held", Text: andList(under) + " are under their limits; their agents keep running"})
	}

	all, they := "All "+countWord(n), "they"
	switch n {
	case 1:
		all, they = w.name, "it"
	case 2:
		all = "Both"
	}
	allGo := all + " " + forCount(n, "goes on", "go on")
	theyGo := strings.ToLower(all[:1]) + all[1:] + " " + forCount(n, "goes on", "go on")
	if n == 1 {
		theyGo = allGo
	}
	allow := HoldAnswer{Label: fmt.Sprintf("Allow %d%% More for All", AllowMore), Cmd: AllowWhileMore{AccountID: r.AccountID},
		Line: fmt.Sprintf("%s until bento's agents have used %d%% of a week on %s since %s, or until %s, whichever comes first.",
			allGo, allowedTo(wh.Percent+wh.More[r.AccountID], w.s.whileUsed(r.AccountID), AllowMore), account, w.clock(wh.Started), until)}
	end := HoldAnswer{Label: "End It Now", Cmd: EndBudgetWhile{},
		Line: "Ends the budget for a while now: " + theyGo + ", and no shared budget applies until you set another."}
	also := ""
	if w.h.Phase == HoldEnded {
		also += " " + w.name + "'s turn ended while it was held; use Resume on its bar to continue."
	}
	for _, x := range rest {
		if x.Kind == HoldByHand {
			also += " " + w.name + " stays held by you until Let It Go On."
			out.Rows = append(out.Rows, HoldRow{Label: "still holds", Text: "your own hold of " + w.name + ", until Let It Go On"})
		}
	}
	allow.Line += also
	end.Line += also
	out.Answers = []HoldAnswer{allow, end}
	out.Keep = HoldAnswer{Label: "Keep Holding", Cmd: KeepHolding{AgentID: w.ag.ID},
		Line: fmt.Sprintf("%s %s held until %s or you answer. Nothing is lost while %s %s.", all, forCount(n, "stays", "stay"), until, they, forCount(n, "waits", "wait"))}
}

func (w holdWords) countedRow() []HoldRow {
	h := w.s.AgentRemEnv(w.ag.ID)
	if h == "" {
		return nil
	}
	name := w.s.remEnvMarkName(h)
	if name == "" {
		name = "a remote environment"
	}
	return []HoldRow{{Label: "counted", Text: "on " + name + ", " + w.s.RemEnvReportsWords(h)}}
}
