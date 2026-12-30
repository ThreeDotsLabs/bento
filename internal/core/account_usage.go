package core

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

type UsageCredits struct {
	HasCredits bool    `json:"hasCredits"`
	Unlimited  bool    `json:"unlimited"`
	Balance    *string `json:"balance,omitempty"`
}

func (c UsageCredits) Words() string {
	if c.Unlimited {
		return "Credits · unlimited"
	}
	if c.Balance != nil {
		return "Credits · " + *c.Balance + " remaining"
	}
	if c.HasCredits {
		return "Credits · available"
	}
	return "Credits · none available"
}

type AccountMeter struct {
	Plan           string               `json:"plan,omitempty"`
	Credits        *UsageCredits        `json:"credits,omitempty"`
	Limits         []UsageLimit         `json:"limits,omitempty"`
	At             time.Time            `json:"at,omitzero"`
	Spent          float64              `json:"spent,omitempty"`
	SpentFrom      time.Time            `json:"spentFrom,omitzero"`
	Billed         bool                 `json:"billed,omitempty"`
	Out            map[string]time.Time `json:"out,omitempty"`
	Today          APIDay               `json:"today,omitzero"`
	LifetimeTokens *int64               `json:"lifetimeTokens,omitempty"`
}

func (s *State) AccountMeter(id ID) AccountMeter {
	return s.AccountUsage[id]
}

func (s *State) AccountRoom(id ID, now time.Time) (float64, bool) {
	m := s.AccountMeter(id)
	if len(m.Limits) == 0 {
		return 0, false
	}
	used := 0.0
	for _, l := range m.Limits {
		if l.Overage() || !l.ResetsAt.IsZero() && !now.Before(l.ResetsAt) {
			continue
		}
		used = max(used, l.Percent)
	}
	return max(100-used, 0), true
}

func (s *State) SuggestAccount(spaceID ID, kind AgentKind, from ID, now time.Time) (Account, bool) {
	var best Account
	bestRoom := 0.0
	for _, a := range s.switchAccounts(spaceID, kind) {
		if a.ID == from || ReadingStale(s.AccountMeter(a.ID).At, now) {
			continue
		}
		if room, ok := s.AccountRoom(a.ID, now); ok && room > bestRoom {
			best, bestRoom = a, room
		}
	}
	return best, bestRoom > 0
}

func (s *State) switchAccounts(spaceID ID, kind AgentKind) []Account {
	var out []Account
	if sp, ok := s.Space(spaceID); ok {
		for _, a := range sp.Accounts {
			if a.Agent.Name() == kind.Name() {
				out = append(out, a)
			}
		}
	}
	return append(out, s.MacAccounts(kind)...)
}

func (s *State) SwitchAccounts(paneID ID) []Account {
	sp, _, _, ok := s.Pane(paneID)
	ag, found := s.AgentForPane(paneID)
	if !ok || !found {
		return nil
	}
	return s.switchAccounts(sp.ID, AgentKindOfName(ag.Name))
}

func (s *State) PaneAccount(paneID ID) (Account, bool) {
	p := s.spacePane(paneID)
	if p == nil {
		return Account{}, false
	}
	if _, own := s.OwnSignIn(paneID); own {
		return Account{}, false
	}
	if s.OpencodePane(paneID) {
		return s.opencodePaneAccount(paneID, *p)
	}
	if p.AccountRan != "" {
		if a, ok := s.Account(p.AccountRan); ok {
			return a, true
		}
	}
	kind := AgentClaude
	if ag, ok := s.AgentForPane(paneID); ok {
		kind = AgentKindOfName(ag.Name)
	}
	a, _, ok := s.AccountFor(paneID, kind)
	return a, ok
}

func (s *State) AgentsOn(id ID) []Agent {
	var out []Agent
	for _, ag := range s.Agents {
		if a, ok := s.PaneAccount(ag.PaneID); ok && a.ID == id {
			out = append(out, ag)
		}
	}
	return out
}

func (s *State) SpaceAccountInView(kind AgentKind) (Account, bool) {
	if s.ActiveSpaceID != "" {
		if a, _, ok := s.SpaceAccount(s.ActiveSpaceID, kind); ok {
			return a, true
		}
	}
	return s.DefaultAccount(kind)
}

type ReportAccountLimits struct {
	PaneID ID
	Limits []UsageLimit
	At     time.Time
}

type ReportAccountUsage struct {
	Plan           string
	Credits        *UsageCredits
	AccountID      ID
	Limits         []UsageLimit
	At             time.Time
	LifetimeTokens *int64
}

type AccountRanOut struct {
	AccountID ID
	Limit     UsageLimit
}

type RestartOnAccount struct {
	PaneIDs   []ID
	AccountID ID
	From      ChoiceFrom
	Now       []ID
	Quiet     bool
	Waiting   bool
}

type AgentMovedToAccount struct {
	PaneID ID
	From   ChoiceFrom
}

type CancelAccountRestart struct{ PaneID ID }

type AccountRefused struct {
	PaneID ID
	Line   string
	Output string
}

type AccountUsageChanged struct{ AccountID ID }

const AccountSwitchNotice = "account-switch"

func (ReportAccountLimits) isCommand()  {}
func (ReportAccountUsage) isCommand()   {}
func (AccountRanOut) isCommand()        {}
func (RestartOnAccount) isCommand()     {}
func (CancelAccountRestart) isCommand() {}
func (AccountRefused) isCommand()       {}
func (AccountUsageChanged) isEvent()    {}

func (a *applier) reportAccountUsage(c ReportAccountUsage, own, lowers bool) error {
	if _, ok := a.s.Account(c.AccountID); !ok || len(c.Limits) == 0 && c.LifetimeTokens == nil && c.Plan == "" && c.Credits == nil {
		return nil
	}
	m := a.s.AccountUsage[c.AccountID]
	at := c.At
	if at.IsZero() {
		at = a.now
	}
	a.s.noteLimitsRead(c.AccountID, c.Limits, at)
	lowers = lowers && !at.Before(m.At)
	limits := meterReading(m.Limits, c.Limits, at, own, lowers)
	if len(c.Limits) == 0 {
		limits = m.Limits
	}
	a.accountUsageRead(c, m.Limits, limits, at)
	if slices.Equal(m.Limits, limits) && c.LifetimeTokens == nil && c.Plan == "" && c.Credits == nil {
		return nil
	}
	if len(c.Limits) > 0 {
		a.s.Usage.attribute(a.s, c.AccountID, m.Limits, limits, at)
		m.Limits = limits
	}
	m.At = at
	if c.Plan != "" {
		m.Plan = c.Plan
	}
	if c.Credits != nil {
		credits := *c.Credits
		if credits.Balance != nil {
			balance := *credits.Balance
			credits.Balance = &balance
		}
		m.Credits = &credits
	}
	if c.LifetimeTokens != nil {
		tokens := *c.LifetimeTokens
		m.LifetimeTokens = &tokens
	}
	a.setMeter(c.AccountID, m)
	a.judgeUsage(at)
	for _, l := range limits {
		if _, out := m.Out[l.Key()]; out && l.Percent < 100 {
			if err := a.apply(AccountBack{AccountID: c.AccountID, Limit: l}); err != nil {
				return err
			}
		}
	}
	for _, l := range limits {
		if l.Percent >= 100 && !l.Overage() {
			if err := a.apply(AccountRanOut{AccountID: c.AccountID, Limit: l}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *applier) applyAccountUsage(cmd Command) error {
	switch c := cmd.(type) {
	case ReportAccountLimits:
		acc, ok := a.s.PaneAccount(c.PaneID)
		if !ok || len(c.Limits) == 0 {
			return nil
		}
		p := a.s.pane(c.PaneID)
		if p == nil {
			return nil
		}
		said := p.LimitsSaid
		p.LimitsSaid = slices.Clone(c.Limits)
		if p.MovedAtOnce {
			return nil
		}
		if slices.Equal(said, c.Limits) {
			return nil
		}
		return a.reportAccountUsage(ReportAccountUsage{AccountID: acc.ID, Limits: c.Limits, At: c.At}, false, said != nil)
	case ReportAccountUsage:
		return a.reportAccountUsage(c, true, true)
	case AccountRanOut:
		return a.accountRanOut(c)
	case RestartOnAccount:
		return a.restartOnAccount(c)
	case CancelAccountRestart:
		p := a.s.pane(c.PaneID)
		if p == nil || p.AccountNext == "" {
			return nil
		}
		p.AccountNext, p.AccountNextFrom, p.AccountNextSignIn = "", ChoiceFromOther, false
		a.emit(PaneAccountChanged{PaneID: c.PaneID})
		return nil
	case AccountRefused:
		return a.accountRefused(c)
	case AccountKeyFailed:
		return a.accountKeyFailed(c)
	case AccountKeyCame:
		return a.accountKeyCame(c)
	case SwitchNewAgents:
		return a.switchNewAgents(c)
	case AccountBack:
		return a.accountBack(c)
	case CancelAccountRestarts:
		for _, id := range c.PaneIDs {
			if err := a.apply(CancelAccountRestart{PaneID: id}); err != nil {
				return err
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) setMeter(id ID, m AccountMeter) {
	if a.s.AccountUsage == nil {
		a.s.AccountUsage = map[ID]AccountMeter{}
	}
	a.s.AccountUsage[id] = m
	a.emit(AccountUsageChanged{AccountID: id})
}

func (a *applier) addSpent(ag *Agent, cost float64) {
	spent := cost - ag.Cost
	if cost < ag.Cost {
		spent = cost
	}
	if spent <= 0 {
		return
	}
	acc, ok := a.s.PaneAccount(ag.PaneID)
	if !ok {
		return
	}
	if ag.BilledOn == acc.ID {
		return
	}
	m := a.s.AccountUsage[acc.ID].spentThisMonth(a.now)
	m.Spent += spent
	a.setMeter(acc.ID, m)
}

func (m AccountMeter) addBilled(cost float64, at time.Time) AccountMeter {
	if !m.Billed {
		m.Spent, m.Billed = 0, true
	}
	m = m.spentThisMonth(at)
	m.Spent += cost
	return m
}

func (m AccountMeter) spentThisMonth(now time.Time) AccountMeter {
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if m.SpentFrom.Before(month) {
		m.Spent, m.SpentFrom = 0, month
	}
	return m
}

func (a *applier) accountRanOut(c AccountRanOut) error {
	acc, ok := a.s.Account(c.AccountID)
	if !ok {
		return nil
	}
	m := a.s.AccountUsage[acc.ID]
	if at, ok := m.Out[c.Limit.Key()]; ok && at.Equal(c.Limit.ResetsAt) {
		return nil
	}
	if m.Out == nil {
		m.Out = map[string]time.Time{}
	}
	m.Out[c.Limit.Key()] = c.Limit.ResetsAt
	if a.s.AccountUsage == nil {
		a.s.AccountUsage = map[ID]AccountMeter{}
	}
	a.s.AccountUsage[acc.ID] = m
	a.lookAtLimits()

	spaceID := acc.SpaceID
	if spaceID == "" {
		spaceID = a.s.ActiveSpaceID
	}
	body := "It resets " + FormatReset(c.Limit.ResetsAt, a.now) + "."
	if n := len(a.s.AgentsOn(acc.ID)); n > 0 {
		body += " " + agentsAre(n) + " waiting."
	}
	n := Notice{Title: a.s.AgentTypeName(acc.Agent) + " · " + acc.Name + " reached its " + limitWords(c.Limit) + " limit", Body: body, Kind: AccountSwitchNotice}
	if next, ok := a.s.SuggestAccount(spaceID, acc.Agent, acc.ID, a.now); ok {
		room, _ := a.s.AccountRoom(next.ID, a.now)
		n.Body += fmt.Sprintf(" %s has %d%% of its %s left.", next.Name, int(room), limitWindow(c.Limit))
		n.Actions = append(n.Actions, NoticeAction{Label: "Use " + next.Name + " for New Agents", Cmd: SwitchNewAgents{Agent: acc.Agent, From: acc.ID, To: next.ID}})
	}
	n.Actions = append(n.Actions,
		NoticeAction{Label: "Another Account…", Cmd: OpenUsagePopup{}, Variant: len(n.Actions) > 0, Plain: len(n.Actions) == 0},
		NoticeAction{Label: "Not Now", Cmd: NotNow{}, Plain: true},
	)
	return a.apply(AddNotice{Notice: n})
}

func limitWords(l UsageLimit) string {
	switch l.Kind {
	case "session":
		return "5-hour"
	case "weekly_all":
		return "weekly"
	case "weekly_scoped":
		return "weekly " + l.ScopeName()
	case "spend":
		return "spend"
	case "overage":
		return "overage"
	}
	return l.Kind
}

func limitWindow(l UsageLimit) string {
	if l.Kind == "session" {
		return "5 hours"
	}
	return "week"
}

func agentsAre(n int) string {
	if n == 1 {
		return "1 agent is"
	}
	return fmt.Sprintf("%d agents are", n)
}

type SwitchNewAgents struct {
	Agent    AgentKind
	From, To ID
}

type AccountBack struct {
	AccountID ID
	Limit     UsageLimit
}

type OpenUsagePopup struct{}

type NotNow struct{}

func (SwitchNewAgents) isCommand() {}
func (AccountBack) isCommand()     {}
func (OpenUsagePopup) isCommand()  {}
func (NotNow) isCommand()          {}

func (a *applier) switchNewAgents(c SwitchNewAgents) error {
	if err := a.apply(SetDefaultAccount{Agent: c.Agent, ID: c.To}); err != nil {
		return err
	}
	from, _ := a.s.Account(c.From)
	to, _ := a.s.Account(c.To)
	var names []string
	var panes []ID
	for _, ag := range a.s.AgentsOn(c.From) {
		names, panes = append(names, a.s.agentTitle(&ag)), append(panes, ag.PaneID)
	}
	n := Notice{Title: "New " + a.s.AgentTypeName(c.Agent) + " agents use " + to.Name, Info: true, Kind: AccountSwitchNotice,
		Until: a.now.Add(AccountUndoFor), Actions: []NoticeAction{}}
	if len(names) > 0 {
		verb := "still waits"
		if len(names) > 1 {
			verb = "still wait"
		}
		n.Body = joinNames(names) + " " + verb + " on " + from.Name + ". They can go on with " + to.Name + " only by a restart."
		move := NoticeAction{Label: "Restart Them on " + to.Name, Cmd: RestartOnAccount{PaneIDs: panes, AccountID: c.To, From: ChoiceFromMoveThem}, Plain: true,
			Line: forCount(len(panes), "It restarts at its prompt or when its turn ends; its conversation resumes.", "Each restarts at its prompt or when its turn ends; its conversation resumes.")}
		if a.s.AllMoveAtOnce(panes, to) {
			n.Body = joinNames(names) + " " + verb + " on " + from.Name + ". They can move to " + to.Name + " without a restart."
			move = NoticeAction{Label: "Move Them to " + to.Name, Cmd: RestartOnAccount{PaneIDs: panes, AccountID: c.To, From: ChoiceFromMoveThem}, Plain: true}
		}
		n.Actions = append(n.Actions, move)
	}
	n.Actions = append(n.Actions, NoticeAction{Label: "Undo", Cmd: SetDefaultAccount{Agent: c.Agent, ID: c.From, From: ChoiceFromBalloon}, Plain: true})
	return a.apply(AddNotice{Notice: n})
}

func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	if len(names) > 3 {
		return fmt.Sprintf("%s, %s and %d more", names[0], names[1], len(names)-2)
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (a *applier) accountBack(c AccountBack) error {
	acc, ok := a.s.Account(c.AccountID)
	if !ok {
		return nil
	}
	m := a.s.AccountUsage[acc.ID]
	if _, out := m.Out[c.Limit.Key()]; !out {
		return nil
	}
	delete(m.Out, c.Limit.Key())
	a.s.AccountUsage[acc.ID] = m
	def, _ := a.s.DefaultAccount(acc.Agent)
	if acc.Project() || def.ID == acc.ID {
		return nil
	}
	return a.apply(AddNotice{Notice: Notice{
		Title: a.s.AgentTypeName(acc.Agent) + " · " + acc.Name + " is back", Info: true, Kind: AccountSwitchNotice,
		Body: "Its " + limitWords(c.Limit) + " limit reset. New agents still use " + def.Name + ".",
		Actions: []NoticeAction{
			{Label: "Use " + acc.Name + " Again", Cmd: SetDefaultAccount{Agent: acc.Agent, ID: acc.ID, From: ChoiceFromBalloon}},
			{Label: "Stay", Cmd: NotNow{}, Plain: true},
		},
	}})
}

func (a *applier) restartOnAccount(c RestartOnAccount) error {
	to, ok := a.s.Account(c.AccountID)
	if !ok {
		return NotFoundError{"account", c.AccountID}
	}
	if c.Waiting {
		c.PaneIDs = slices.DeleteFunc(slices.Clone(c.PaneIDs), func(id ID) bool {
			p := a.s.pane(id)
			return p == nil || p.AccountNext != to.ID
		})
		if len(c.PaneIDs) == 0 {
			return nil
		}
	}
	for _, id := range c.PaneIDs {
		p := a.s.pane(id)
		ag := a.s.agentByPane(id)
		if p == nil || ag == nil {
			return NotFoundError{"agent", id}
		}
		if AgentKindOfName(ag.Name).Name() != to.Agent.Name() {
			return ValidationError{fmt.Sprintf("%s is a %s account; this agent is %s", to.Name, to.Agent.Name(), ag.Name)}
		}
		who := ""
		if len(c.PaneIDs) > 1 {
			who = a.s.agentTitle(ag)
		}
		if why := a.s.moveRefusesRestartAs(id, a.now, who); why != "" {
			return ValidationError{why}
		}
	}
	var moved, now, waits []string
	var waiting, movedIDs []ID
	froms := map[ID]bool{}
	var from ID
	for _, id := range c.PaneIDs {
		p := a.s.pane(id)
		ag := a.s.agentByPane(id)
		asked := c.From
		if p.AccountNext == to.ID && p.AccountNextFrom != ChoiceFromOther {
			asked = p.AccountNextFrom
		}
		if a.s.MovesAtOnce(id, to) {
			from = p.AccountRan
			froms[from] = true
			moved, movedIDs = append(moved, a.s.agentTitle(ag)), append(movedIDs, id)
			a.moveAtOnce(p, to.ID)
			a.movedAsked(id, asked, c.Quiet)
			continue
		}
		if a.s.moveWaitsForSignIn(id, to) {
			p.AccountNext, p.AccountNextFrom, p.AccountNextSignIn = to.ID, asked, true
			a.emit(PaneAccountChanged{PaneID: id})
			waits, waiting = append(waits, a.s.agentTitle(ag)), append(waiting, id)
			continue
		}
		if a.s.MoveWaitsForTurn(id, to, a.now) && !slices.Contains(c.Now, id) {
			p.AccountNext, p.AccountNextFrom, p.AccountNextSignIn = to.ID, asked, false
			a.emit(PaneAccountChanged{PaneID: id})
			waits, waiting = append(waits, a.s.agentTitle(ag)), append(waiting, id)
			continue
		}
		now = append(now, a.s.agentTitle(ag))
		a.switchPane(p, to.ID)
		a.movedAsked(id, asked, c.Quiet)
	}
	if c.Quiet {
		return nil
	}
	if len(c.PaneIDs) == 1 {
		id := c.PaneIDs[0]
		if len(waits) == 0 {
			a.movedNotice(id, to, len(moved) > 0)
		}
		return nil
	}
	n := Notice{Info: true, Kind: AccountSwitchNotice, Until: a.now.Add(AccountUndoFor)}
	if len(moved) > 0 {
		n.Title = movedTitle(moved, len(now)+len(waits) > 0) + " on " + to.Name
		var body []string
		if len(now) > 0 {
			body = append(body, agentsCount(len(now))+" restarted on it.")
		}
		if len(waits) > 0 {
			body = append(body, fmt.Sprintf("%s %s on it when %s.", joinNames(waits), forCount(len(waits), "restarts", "restart"), forCount(len(waits), "its turn ends", "their turns end")))
		}
		n.Body = strings.Join(body, " ")
		if len(froms) == 1 {
			n.Actions = append(n.Actions, NoticeAction{Label: "Undo", Cmd: RestartOnAccount{PaneIDs: movedIDs, AccountID: from, Quiet: true}})
		}
		if len(waits) > 0 {
			n.Actions = append(n.Actions, NoticeAction{Label: callOffLabel(waits), Cmd: CancelAccountRestarts{PaneIDs: waiting}, Plain: true})
		}
		return a.apply(AddNotice{Notice: n})
	}
	switch {
	case len(now) > 0:
		n.Title = fmt.Sprintf("%s restarted on %s", agentsCount(len(now)), to.Name)
	case len(waits) == 1:
		n.Title = waits[0] + " restarts on " + to.Name + " when its turn ends"
	default:
		n.Title = fmt.Sprintf("%s restart on %s when their turns end", agentsCount(len(waits)), to.Name)
	}
	if len(waits) > 0 && len(now) > 0 {
		verb := "restarts when its turn ends"
		if len(waits) > 1 {
			verb = "restart when their turns end"
		}
		n.Body = joinNames(waits) + " " + verb + "."
	}
	if len(waits) > 0 {
		n.Actions = []NoticeAction{{Label: callOffLabel(waits), Cmd: CancelAccountRestarts{PaneIDs: waiting}, Plain: true}}
	}
	return a.apply(AddNotice{Notice: n})
}

func movedTitle(moved []string, others bool) string {
	if len(moved) == 1 && !others {
		return moved[0] + " now runs"
	}
	return agentsCount(len(moved)) + " now " + forCount(len(moved), "runs", "run")
}

func callOffLabel(waits []string) string {
	if len(waits) > 1 {
		return "Call Off the Waiting Ones"
	}
	return "Call Off " + waits[0]
}

func forCount(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func agentsCount(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}

func (s *State) MoveWaitsForTurn(paneID ID, to Account, now time.Time) bool {
	ag := s.agentByPane(paneID)
	if ag == nil || !ag.InTurn() || s.MovesAtOnce(paneID, to) || s.moveWaitsForSignIn(paneID, to) {
		return false
	}
	return !ag.StoppedAtPlanLimit(now)
}

func (ag Agent) StoppedAtPlanLimit(now time.Time) bool {
	return ag.API.Kind == TroublePlanLimit && ag.API.Lasting(now)
}

func (s *State) MovesAtOnce(paneID ID, to Account) bool {
	p := s.pane(paneID)
	ag := s.agentByPane(paneID)
	if p == nil || ag == nil {
		return false
	}
	if pl, ok := s.PlaceOfPane(paneID); !ok || !pl.SwapsAccountsMidTurn() {
		return false
	}
	from, ok := s.Account(p.AccountRan)
	if !ok || from.ID == to.ID || from.Agent.Name() != to.Agent.Name() || from.Agent.Name() != AgentKindOfName(ag.Name).Name() {
		return false
	}
	if from.SignsInItself() || to.SignsInItself() {
		return false
	}
	return from.Agent == AgentClaude || from.Agent == AgentCodex
}

func (s *State) AllMoveAtOnce(paneIDs []ID, to Account) bool {
	for _, p := range paneIDs {
		if !s.MovesAtOnce(p, to) {
			return false
		}
	}
	return len(paneIDs) > 0
}

func (a *applier) movedAsked(paneID ID, from ChoiceFrom, quiet bool) {
	if !quiet {
		a.emit(AgentMovedToAccount{PaneID: paneID, From: from})
	}
}

func (a *applier) moveAtOnce(p *Pane, to ID) {
	p.AccountFrom = p.AccountRan
	p.AccountPick, p.AccountRan, p.AccountNext, p.AccountNextFrom, p.AccountNextSignIn = a.s.pickFor(p, to), to, "", ChoiceFromOther, false
	p.MovedAtOnce = true
	a.emit(PaneAccountChanged{PaneID: p.ID})
	a.emit(PaneKeyMoved{PaneID: p.ID})
}

type CancelAccountRestarts struct{ PaneIDs []ID }

func (CancelAccountRestarts) isCommand() {}

func (a *applier) switchPane(p *Pane, to ID) {
	if p.AccountRan != to {
		p.AccountFrom = p.AccountRan
	}
	p.AccountPick, p.AccountNext, p.AccountNextFrom, p.AccountNextSignIn = a.s.restartPickFor(p, to), "", ChoiceFromOther, false
	a.emit(PaneAccountChanged{PaneID: p.ID})
	if ag := a.s.agentByPane(p.ID); ag != nil {
		cut := ag.InTurn()
		a.stopsForRestart(ag)
		if cut {
			a.restartCutTurn(p, ag)
		}
	}
	a.emit(PaneRestartRequested{PaneID: p.ID, Cause: RestartAfterAccount})
}

func (a *applier) accountTurnEnded(ag *Agent, from, to Status) {
	if to != Done && to != Idle {
		return
	}
	p := a.s.pane(ag.PaneID)
	if p == nil {
		return
	}
	if from == Working && p.AccountNext == "" {
		p.AccountFrom = ""
	}
	if p.AccountNext != "" && !p.AccountNextSignIn && (from == Working || from == Blocked) {
		to, asked := p.AccountNext, p.AccountNextFrom
		a.switchPane(p, to)
		a.movedAsked(p.ID, asked, false)
		if acc, ok := a.s.Account(to); ok {
			a.movedNotice(p.ID, acc, false)
		}
	}
}

func (a *applier) movedNotice(paneID ID, to Account, atOnce bool) {
	p := a.s.pane(paneID)
	ag := a.s.agentByPane(paneID)
	if p == nil || ag == nil {
		return
	}
	n := Notice{Info: true, Kind: AccountSwitchNotice, Until: a.now.Add(AccountUndoFor),
		Title: "Moved to " + to.Name + " · restarted", Body: a.s.agentTitle(ag) + " · conversation resumed"}
	if atOnce {
		n.Title, n.Body = "Moved to "+to.Name+" · no restart", a.s.agentTitle(ag)
	}
	if p.AccountFrom != "" {
		n.Actions = []NoticeAction{{Label: "Undo", Cmd: RestartOnAccount{PaneIDs: []ID{paneID}, AccountID: p.AccountFrom, Quiet: true}}}
	}
	_ = a.apply(AddNotice{Notice: n})
}

var accountRefusal = regexp.MustCompile(`API Error: 40[13]\b|"type":"(authentication_error|permission_error)"|Invalid API key|OAuth token has expired|OAuth token revoked|Credit balance is too low|organization has been disabled|does not have access to Claude`)

func (a *applier) accountRefused(c AccountRefused) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	var tried Account
	program := "the agent"
	if ag := a.s.agentByPane(p.ID); ag != nil {
		tried, _, _ = a.s.AccountFor(p.ID, AgentKindOfName(ag.Name))
		program = ag.Name
	}
	back, ok := a.s.Account(p.AccountFrom)
	body := program + " ended as it started and said nothing."
	if line := strings.TrimSpace(c.Line); line != "" {
		body = program + " said: " + strings.TrimSuffix(line, ".") + "."
	}
	title := program + " exited before it started a session"
	n := Notice{Title: title, Body: body + " The session is intact; new tabs already start on " + tried.Name + ".", Kind: AccountSwitchNotice}
	if tried.Name != "" && accountRefusal.MatchString(c.Line) {
		n.Title = tried.Name + " refused the session"
		n.Body = tried.Name + " would not continue this session. " + n.Body
	}
	if tried.Name == "" {
		n.Body = body
	}
	if c.Output != "" {
		n.Progress = &NoticeProgress{Output: c.Output}
	}
	if ok {
		n.Actions = []NoticeAction{{Label: "Go Back to " + back.Name, Cmd: RestartOnAccount{PaneIDs: []ID{c.PaneID}, AccountID: back.ID, Quiet: true}}}
	}
	n.Actions = append(n.Actions, NoticeAction{Label: "Not Now", Cmd: NotNow{}, Plain: true})
	p.AccountFrom = ""
	return a.apply(AddNotice{Notice: n})
}

type OpenAccountsSettings struct{}

type TestAccountAgain struct{ AccountID ID }

func (OpenAccountsSettings) isCommand() {}
func (TestAccountAgain) isCommand()     {}

type EditAccount struct{ AccountID ID }

func (EditAccount) isCommand() {}

const AccountKeyNotice = "account-key"

type AccountKeyFailed struct {
	AccountID ID
	Why       string
	PaneID    ID
	Refused   string
	Own       bool
	Trouble   SignInTrouble
	Output    string
}

type AccountKeyCame struct{ AccountID ID }

func (AccountKeyFailed) isCommand() {}
func (AccountKeyCame) isCommand()   {}

func (a *applier) accountKeyFailed(c AccountKeyFailed) error {
	acc, ok := a.s.Account(c.AccountID)
	if !ok {
		return nil
	}
	i := slices.IndexFunc(a.s.Notices, func(x Notice) bool { return x.Kind == AccountKeyNotice && x.AccountID == acc.ID })
	n := Notice{Kind: AccountKeyNotice, AccountID: acc.ID}
	if i >= 0 {
		n = a.s.Notices[i]
		n.PaneIDs = slices.Clone(n.PaneIDs)
	}
	if c.PaneID != "" && !slices.Contains(n.PaneIDs, c.PaneID) {
		n.PaneIDs = append(n.PaneIDs, c.PaneID)
	}
	n.Title, n.Body = a.s.keyBalloonWords(acc, c, n.PaneIDs)
	n.Progress = nil
	if c.Output != "" {
		n.Progress = &NoticeProgress{Output: c.Output}
	}
	if acc.BrowserSignIn() {
		n.Actions = signInBalloonActions(acc, c.Trouble)
	} else {
		n.Actions = []NoticeAction{
			{Label: "Test Again", Cmd: TestAccountAgain{AccountID: acc.ID}},
			{Label: "Edit…", Cmd: EditAccount{AccountID: acc.ID}},
			{Label: "Not Now", Cmd: NotNow{}, Plain: true},
			{Label: "Open Accounts…", Cmd: OpenAccountsSettings{}, InDots: true},
		}
	}
	if i < 0 {
		return a.apply(AddNotice{Notice: n})
	}
	a.s.Notices[i] = n
	a.emit(NoticesChanged{})
	return nil
}

func signInBalloonActions(acc Account, t SignInTrouble) []NoticeAction {
	accounts := NoticeAction{Label: "Open Accounts…", Cmd: OpenAccountsSettings{}, InDots: true}
	notNow := NoticeAction{Label: "Not Now", Cmd: NotNow{}, Plain: true}
	again := NoticeAction{Label: "Sign In Again…", Cmd: SignInAgain{AccountID: acc.ID, From: SignInFromBalloon}}
	if acc.SignsInItself() {
		again.Cmd = SignInPlan{Account: acc.ID, Place: SignInThisMac, Asker: AskedFromBalloon}
	}
	switch {
	case t.NotReached():
		return []NoticeAction{{Label: "Open Accounts…", Cmd: OpenAccountsSettings{}}, notNow}
	case t.Missing:
		again.Label = "Sign In…"
	}
	return []NoticeAction{again, notNow, accounts}
}

func (s *State) keyBalloonWords(acc Account, c AccountKeyFailed, panes []ID) (title, body string) {
	browser := acc.BrowserSignIn()
	switch {
	case c.Own:
		title = acc.Name + " signs in through bento"
	case browser && c.Trouble.Renewal != "":
		title = "bento couldn't renew " + acc.Name
	case browser && c.Refused != "":
		title = acc.Name + " can't work: " + c.Refused + " refused its sign-in"
	case browser:
		title = acc.Name + " can't work: " + strings.TrimSuffix(c.Trouble.RefusedWhy(cmp.Or(c.Why, "its sign-in didn't come")), ".")
	case c.Refused != "":
		title = acc.Name + "'s key was refused"
	default:
		title = acc.Name + "'s key didn't come"
	}
	if c.Own {
		return title, cmp.Or(c.Why, "An agent tried to sign in by itself") + ": bento refused it. Agents on " + acc.Name + " sign in through bento, never inside an agent."
	}
	var who []string
	for _, id := range panes {
		if w := s.agentWhere(id, false); w != "" {
			who = append(who, w)
		}
	}
	seen := map[string]bool{}
	dup := false
	for _, w := range who {
		dup = dup || seen[w]
		seen[w] = true
	}
	if dup {
		who = who[:0]
		for _, id := range panes {
			if w := s.agentWhere(id, true); w != "" {
				who = append(who, w)
			}
		}
	}
	if browser {
		refused := "Its agents' requests were refused."
		switch len(who) {
		case 0:
		case 1:
			w := who[0]
			if strings.HasPrefix(w, "the ") {
				w = upperFirst(w)
			}
			refused = w + "'s request was refused."
		default:
			refused = "Requests of " + namesUpTo(who, sentenceNames) + " were refused."
		}
		switch t := c.Trouble; {
		case t.Step() != "":
			return title, refused + " " + t.Step()
		case t.Renewal != "" && !t.RenewAgain.IsZero():
			return title, strings.TrimSuffix(t.Renewal, ".") + ". " + refused + " bento tries to renew it again on the next request after " + ClockOf(t.RenewAgain) + "."
		case t.Renewal != "":
			return title, strings.TrimSuffix(t.Renewal, ".") + ". " + refused
		}
		if acc.Way == WayBrowser {
			return title, refused + " Sign in again to let them go on."
		}
		return title, refused + " Sign in through bento: your sign-in stays out of sandboxes, and accounts switch in one click."
	}
	first := strings.TrimSuffix(c.Why, ".")
	if c.Refused != "" {
		first = c.Refused + " refused its key, fetched again too"
	}
	until := "until its key comes"
	switch len(who) {
	case 0:
		return title, first + ". Its agents get an error " + until + "; their next message goes through then."
	case 1:
		return title, first + ". " + who[0] + " gets an error " + until + "; its next message goes through then."
	}
	return title, first + ". " + namesUpTo(who, sentenceNames) + " get an error " + until + "; their next message goes through then."
}

func (s *State) agentWhere(paneID ID, withSpace bool) string {
	if paneID == CallerConcierge {
		return "the Concierge"
	}
	sp, wt, p, ok := s.Pane(paneID)
	if !ok {
		return ""
	}
	name := p.Name
	if ag, found := s.AgentForPane(paneID); found && ag.Name != "" {
		name = ag.Name
	}
	where := cmp.Or(wt.Name, wt.Branch)
	if where == "" {
		return name
	}
	if withSpace {
		where += " of " + sp.Name
	}
	return name + " in " + where
}

func (a *applier) accountKeyCame(c AccountKeyCame) error {
	a.refusedKeyChanged(c.AccountID)
	for _, n := range slices.Clone(a.s.Notices) {
		if n.Kind == AccountKeyNotice && n.AccountID == c.AccountID {
			if err := a.apply(DismissNotice{ID: n.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *State) UsageInView(fallback ...AgentKind) (acc Account, us UsageSnapshot, named bool) {
	kind := AgentClaude
	if len(fallback) > 0 {
		kind = fallback[0]
	}
	if ag, ok := s.AgentInView(); ok {
		kind = AgentKindOfName(ag.Name)
	}
	acc, _ = s.SpaceAccountInView(kind)
	named = s.SeveralAccounts(s.ActiveSpaceID, kind)
	if ag, ok := s.AgentInView(); ok {
		if a, ok := s.PaneAccount(ag.PaneID); ok {
			acc = a
			named = named || s.OpencodePane(ag.PaneID)
		} else if s.OpencodePane(ag.PaneID) && OnOpencodeGo(ag.Model) {
			acc, named = OpencodeGoAccount(), false
		}
	}
	if acc.ID == "" {
		return acc, UsageSnapshot{}, named
	}
	m := s.AccountMeter(acc.ID)
	return acc, UsageSnapshot{At: m.At, Limits: m.Limits, Plan: m.Plan}, named
}

func (s *State) AccountSummary(id ID, now time.Time) string {
	if room, ok := s.AccountRoom(id, now); ok {
		return fmt.Sprintf("%d%% left", int(room))
	}
	m := s.AccountMeter(id)
	if m.Spent > 0 && !m.SpentFrom.Before(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())) {
		return fmt.Sprintf("$%.2f this month", m.Spent)
	}
	return "no meter yet"
}

func (s *State) SeveralAccounts(spaceID ID, kind AgentKind) bool {
	n := 0
	if HasTerminalSignIn(kind) {
		n++
	}
	for i := range s.Settings.Accounts {
		if a := &s.Settings.Accounts[i]; a.Agent.Name() == kind.Name() && a.Way != WayTerminal {
			n++
		}
	}
	for i := range s.Spaces {
		if s.Spaces[i].ID != spaceID {
			continue
		}
		for j := range s.Spaces[i].Accounts {
			if s.Spaces[i].Accounts[j].Agent.Name() == kind.Name() {
				n++
			}
		}
	}
	return n > 1
}

func (s *State) AnyAccountAtLimit(now time.Time) bool {
	for _, m := range s.AccountUsage {
		for _, l := range m.Limits {
			if l.Percent >= 100 && !l.Overage() && (l.ResetsAt.IsZero() || now.Before(l.ResetsAt)) {
				return true
			}
		}
	}
	return false
}

func (s *State) AgentInView() (Agent, bool) {
	tabID := s.ShownTab()
	if tabID == "" {
		return Agent{}, false
	}
	_, _, t := s.tab(tabID)
	if t == nil {
		return Agent{}, false
	}
	return s.AgentForPane(t.Active().ID)
}

func (s *State) RemEnvPaneAccountWords(paneID ID) (string, bool) {
	_, wt, p, ok := s.Pane(paneID)
	if !ok || wt.RemEnv == "" {
		return "", false
	}
	h, ok := s.RemEnv(wt.RemEnv)
	if !ok {
		return "", false
	}
	if a, ok := s.Account(p.AccountRan); ok {
		if a.Kind == AccountPlan && a.Agent.Name() == AgentCodex.Name() {
			return h.Name + "'s own ChatGPT sign-in", true
		}
		if a.SignsInItself() {
			return a.Name + ", signed in on " + h.Name, true
		}
		return a.Name + ", held by bento's server on " + h.Name, true
	}
	if words, own := s.OwnSignIn(paneID); own {
		return words, true
	}
	return h.RemEnvOwnSignIn(), true
}

func (s *State) AgentWhere(paneID ID) string { return s.agentWhere(paneID, false) }

func (s *State) StartAccounts(spaceID ID, kind AgentKind) []Account {
	return s.switchAccounts(spaceID, kind)
}
