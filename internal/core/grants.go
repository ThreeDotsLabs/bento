package core

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const (
	MCPParamServer      = "server"
	MCPParamTool        = "tool"
	MCPParamTier        = "tier"
	MCPParamYours       = "yours"
	MCPParamWhy         = "why"
	MCPParamDescription = "description"
)

const MCPOutAnswer = "answer"

const MCPTierDestructive = "destructive"

const AnswerUndoFor = 10 * time.Second

type AskKind string

const (
	AskHeld   AskKind = "held"
	AskClaude AskKind = "claude"
	AskRead   AskKind = "read"
)

type AskRef struct {
	Kind AskKind
	ID   ID
}

type ReadMuch string

const (
	MuchArea   ReadMuch = ""
	MuchObject ReadMuch = "object"
	MuchRepo   ReadMuch = "repo"
)

type AnswerAsk struct {
	Ask     AskRef
	Allow   bool
	Scope   GrantScope
	Much    ReadMuch
	Off     bool
	Home    string
	MacPort int
	At      time.Time
}

type GrantRef struct {
	Scope      GrantScope   `json:"scope"`
	Caller     ID           `json:"caller,omitempty"`
	WorktreeID ID           `json:"worktreeId,omitempty"`
	SpaceID    ID           `json:"spaceId,omitempty"`
	Server     string       `json:"server,omitempty"`
	Tool       string       `json:"tool,omitempty"`
	Read       *GitHubGrant `json:"read,omitempty"`
	Kind       ApprovalKind `json:"kind,omitempty"`
	Show       bool         `json:"show,omitempty"`
	Change     *ChangeGrant `json:"change,omitempty"`
}

type RevokeGrant struct {
	Grant  GrantRef
	Quiet  bool
	AtOnce bool
	Why    string
	At     time.Time
}

type RestoreGrant struct {
	Grant GrantRef
	Rule  MCPRule
	Where string
	At    time.Time
}

type SaveSpaceRules struct {
	SpaceID ID
	Rules   []MCPToolRule
	Project bool
	Where   string
	At      time.Time
}

type SpaceRulesSaveRequested struct {
	SpaceID ID
	Path    string
	Rules   []MCPToolRule
	Project bool
}

type SetEverywhereRules struct {
	Rules []MCPToolRule
	Where string
	At    time.Time
}

type ForgetRulesBefore struct{ SpaceID ID }

func (ForgetRulesBefore) isCommand()     {}
func (AnswerAsk) isCommand()             {}
func (RevokeGrant) isCommand()           {}
func (RestoreGrant) isCommand()          {}
func (SaveSpaceRules) isCommand()        {}
func (SetEverywhereRules) isCommand()    {}
func (SpaceRulesSaveRequested) isEvent() {}

func (s *State) AllowsOf(caller ID, server, tool string) int {
	if p := s.pane(caller); p != nil {
		return p.Allows[allowKey(server, tool)]
	}
	return 0
}

func (s *State) ReadAllowsOf(caller ID, repo string, area GitHubArea) int {
	if p := s.pane(caller); p != nil {
		return p.Allows[readAllowKey(repo, area)]
	}
	return 0
}

func allowKey(server, tool string) string { return server + "\x00" + tool }

func readAllowKey(repo string, area GitHubArea) string {
	return "github\x00" + strings.ToLower(repo) + "\x00" + string(area)
}

func (a *applier) countAllow(caller ID, key string) {
	p := a.s.pane(caller)
	if p == nil {
		return
	}
	if p.Allows == nil {
		p.Allows = map[string]int{}
	}
	p.Allows[key]++
}

type Rung struct {
	Scope   GrantScope
	Label   string
	Words   PermWords
	Why     string
	Repeats int
	Page    string
	Open    OpenPermissions
}

type OpenPermissions struct {
	SpaceID      ID
	Server, Tool string
	Read         *GitHubGrant
	Task         ID
}

func (OpenPermissions) isCommand() {}

func permissionsOpen(sub AskSubject, scope GrantScope, much ReadMuch) (string, OpenPermissions) {
	o := OpenPermissions{Server: sub.Server, Tool: sub.Tool}
	if sub.Read != nil {
		g := readGrantOf(*sub.Read, much, time.Time{})
		g.Number = 0
		o.Server, o.Tool, o.Read = "", "", &g
	}
	switch scope {
	case ScopeSpace:
		if sub.SpaceID == "" {
			return "", OpenPermissions{}
		}
		o.SpaceID = sub.SpaceID
		return PermissionsPage(cmpOr(sub.Space, "its space")), o
	case ScopeEverywhere:
		return PermissionsPage(""), o
	}
	return "", OpenPermissions{}
}

type AskSubject struct {
	Caller                 ID
	Agent, Worktree, Space string
	SpaceID, WorktreeID    ID
	Server, Tool           string
	Mark                   MCPMark
	Yours                  bool
	Read                   *GitHubRead
	Object                 string
	JoinedFrom             string
	Port                   int
}

func (s *State) AskSubjectOf(ask AskRef) (AskSubject, bool) {
	var sub AskSubject
	switch ask.Kind {
	case AskHeld:
		card, ok := s.Card(ask.ID)
		if !ok || !card.MCP || len(card.Items) != 1 {
			return sub, false
		}
		it := card.Items[0]
		sub.Caller, sub.Server, sub.Tool = card.Caller, it.Param(MCPParamServer), it.Param(MCPParamTool)
		sub.Mark, sub.Yours = MarkOf(it.Param(MCPParamTier)), it.Param(MCPParamYours) == "true"
	case AskClaude:
		i := slices.IndexFunc(s.MCP.Asks, func(x MCPAsk) bool { return x.ID == ask.ID })
		if i < 0 {
			return sub, false
		}
		x := s.MCP.Asks[i]
		sub.Caller, sub.Server, sub.Tool, sub.Mark, sub.Yours, sub.SpaceID, sub.Object = x.Caller, x.Server, x.Tool, x.Mark, x.Yours, x.SpaceID, x.Object
		sub.Port = x.Port
	case AskRead:
		i := slices.IndexFunc(s.MCP.GitHubReads, func(r GitHubRead) bool { return r.ID == ask.ID })
		if i < 0 {
			return sub, false
		}
		r := s.MCP.GitHubReads[i]
		sub.Caller, sub.Read, sub.SpaceID, sub.WorktreeID = r.Caller, &r, r.SpaceID, r.WorktreeID
	default:
		return sub, false
	}
	sub.Agent = "the Concierge"
	if sub.Caller != CallerConcierge {
		sub.Agent = "the agent"
		if ag, ok := s.AgentForPane(sub.Caller); ok && ag.Name != "" {
			sub.Agent = ag.Name
		}
		if sp, wt, p, ok := s.Pane(sub.Caller); ok {
			sub.SpaceID, sub.WorktreeID, sub.Space, sub.Worktree = sp.ID, wt.ID, sp.Name, wt.DisplayName()
			sub.JoinedFrom = p.JoinedFrom
		}
	}
	if sub.Space == "" {
		if sp, ok := s.Space(sub.SpaceID); ok {
			sub.Space = sp.Name
		}
	}
	return sub, true
}

func ReadMuchWords(r GitHubRead, much ReadMuch) string {
	return readGrantOf(r, much, time.Time{}).Words()
}

func readGrantOf(r GitHubRead, much ReadMuch, at time.Time) GitHubGrant {
	g := GitHubGrant{Repo: r.Repo, Area: r.Area, At: at}
	switch much {
	case MuchObject:
		g.Number = r.Number
	case MuchRepo:
		g.Area = ""
	}
	return g
}

func subjectWords(sub AskSubject, scope GrantScope, much ReadMuch, at time.Time) PermWords {
	ps := PermSubject{Scope: scope, Agent: sub.Agent, Worktree: sub.Worktree, Space: sub.Space, Server: sub.Server, Tool: sub.Tool, Object: sub.Object}
	if sub.Read != nil {
		if scope == ScopeOnce && sub.Read.Number > 0 {
			much = MuchObject
		}
		g := readGrantOf(*sub.Read, much, at)
		ps.Read = &g
		if scope == ScopeOnce && sub.Read.Across() {
			ps.Object = sub.Read.Does()
		}
	}
	if sub.Caller == CallerConcierge && scope == ScopeSession {
		w := PermissionWords(ps)
		w.Who, w.Where, w.Until = "the Concierge", "in every space it works in", "until you quit bento"
		return w
	}
	if sub.Caller == CallerConcierge && scope == ScopeOnce {
		w := PermissionWords(ps)
		w.Who, w.Where = "the Concierge", "in bento"
		return w
	}
	return PermissionWords(ps)
}

func (s *State) Ladder(ask AskRef, much ReadMuch) []Rung {
	sub, ok := s.AskSubjectOf(ask)
	if !ok {
		return nil
	}
	if ForwardsPort(sub.Server, sub.Tool) {
		return forwardLadder(sub)
	}
	labels := map[GrantScope]string{ScopeOnce: "Allow Once", ScopeSession: "Allow Until You Close This Tab", ScopeSpace: "Always Allow in " + cmpOr(sub.Space, "This Space"), ScopeEverywhere: "Always Allow Everywhere"}
	if sub.Caller == CallerConcierge {
		labels[ScopeSession] = "Allow Until You Quit bento"
	}
	scopes := []GrantScope{ScopeOnce, ScopeSession, ScopeSpace, ScopeEverywhere}
	if readsWindow(sub.Server, sub.Tool) {
		scopes = scopes[:2]
	}
	var out []Rung
	for _, scope := range scopes {
		r := Rung{Scope: scope, Label: labels[scope], Words: subjectWords(sub, scope, much, time.Time{})}
		if scope == ScopeEverywhere && readsTerminal(sub.Server, sub.Tool) {
			r.Words.Who, r.Words.Where = "every agent in every space", "in every space it sees"
			r.Words.What = "reads the terminals of the agents and shells it sees without asking"
			r.Words.Until = "until you change " + TerminalsPlace + " back"
			r.Words.Not = "it can't type there"
		}
		r.Why = ladderWhy(sub, scope, much)
		r.Page, r.Open = permissionsOpen(sub, scope, much)
		if r.Page != "" && !strings.Contains(r.Words.Until+" "+r.Why, r.Page) {
			r.Page, r.Open = "", OpenPermissions{}
		}
		if scope == ScopeSession {
			if sub.Read != nil {
				r.Repeats = s.ReadAllowsOf(sub.Caller, sub.Read.Repo, sub.Read.Area)
			} else {
				r.Repeats = s.AllowsOf(sub.Caller, sub.Server, sub.Tool)
			}
		}
		out = append(out, r)
	}
	return out
}

type Refusal struct {
	Words string
	Off   Rung
}

func (s *State) RefusalOf(ask AskRef) (Refusal, bool) {
	sub, ok := s.AskSubjectOf(ask)
	if !ok {
		return Refusal{}, false
	}
	next := "the next " + sub.Tool
	switch {
	case sub.Read != nil && sub.Read.Across():
		next = "the next search"
	case sub.Read != nil:
		next = "the next read of " + sub.Read.Repo
	case readsTerminal(sub.Server, sub.Tool):
		next = "the next read"
	}
	agent := sub.Agent
	if strings.HasPrefix(agent, "the ") {
		agent = capitalise(agent)
	}
	ref := Refusal{Words: agent + " hears no and goes on without it; " + next + " asks again."}
	if ForwardsPort(sub.Server, sub.Tool) {
		ref.Words = agent + " hears no: nothing is forwarded, and the next forward_port asks again."
		return ref, true
	}
	space := cmpOr(sub.Space, "This Space")
	off := Rung{Label: "Turn " + sub.Tool + " Off in " + space}
	if sub.Read != nil {
		off.Label = "Turn Reads of " + sub.Read.Repo + " Off in " + space
	}
	ps := PermSubject{Rule: MCPRuleOff, Space: sub.Space, Server: sub.Server, Tool: sub.Tool, Kept: KeptMine}
	if sub.Read != nil {
		g := readGrantOf(*sub.Read, MuchArea, time.Time{})
		ps.Read = &g
	}
	off.Words = PermissionWords(ps)
	if sub.Read != nil && sub.Read.Across() {
		off.Label = "Turn Searches Off in " + space
	}
	switch {
	case sub.JoinedFrom != "":
		off.Why = JoinedRuleWhy(sub.JoinedFrom)
	case readsWindow(sub.Server, sub.Tool):
		off.Label, off.Why = "Turn Reads of the Terminal Window Off in "+space, TerminalWindowWhy
	case sub.SpaceID == "":
		off.Why = "the Concierge has no space to turn it off in"
	default:
		off.Page, off.Open = permissionsOpen(sub, ScopeSpace, MuchArea)
	}
	ref.Off = off
	return ref, true
}

func JoinedWhy(from string) string {
	return "an Allow is " + remenv.MacsTo(from, "give") + ": its bento serves this agent's tools and makes the call"
}

func (s *State) WaitsFor(ask AskRef) string {
	if ask.Kind != AskClaude {
		return ""
	}
	i := slices.IndexFunc(s.MCP.Asks, func(x MCPAsk) bool { return x.ID == ask.ID })
	if i < 0 || s.MCP.Asks[i].AgentsOwn {
		return ""
	}
	if _, _, p, ok := s.Pane(s.MCP.Asks[i].Caller); ok {
		return p.JoinedFrom
	}
	return ""
}

func WaitsWhy(from string) string {
	return "waits for " + from + ": its bento serves this agent's tools and makes the call"
}

func JoinedRuleWhy(from string) string {
	return "a rule is " + remenv.MacsTo(from, "set") + ": its bento serves this agent's tools and keeps their rules"
}

func ladderWhy(sub AskSubject, scope GrantScope, much ReadMuch) string {
	if sub.JoinedFrom != "" {
		return JoinedWhy(sub.JoinedFrom)
	}
	if readsWindow(sub.Server, sub.Tool) && scope != ScopeOnce && scope != ScopeSession {
		return TerminalWindowWhy
	}
	switch scope {
	case ScopeOnce, ScopeSession:
		return ""
	case ScopeTask:
		if sub.Read == nil {
			return "a tool is allowed for a session, a space or everywhere, not a worktree"
		}
		if sub.Caller == CallerConcierge || sub.WorktreeID == "" {
			return "the Concierge has no worktree: allow it until you quit bento"
		}
		if much == MuchObject && sub.Read.Number == 0 {
			return "this read isn't for a specific issue or pull request"
		}
		return ""
	case ScopeSpace:
		if sub.SpaceID == "" {
			return "the Concierge has no space: allow it until you quit bento, or everywhere"
		}
		if sub.Read != nil && much == MuchObject {
			return "a space allows an area or a whole repository, not one issue or pull request"
		}
		return ""
	case ScopeEverywhere:
		return ""
	}
	return "unknown scope " + string(scope)
}

const EverywhereNotForOne = "Everywhere is for an area or a whole repository"

func answerWhere(sub AskSubject, home string) string {
	if home == "" {
		home = "prompt"
	}
	out := "on " + sub.Agent + "'s " + home
	if sub.Caller == CallerConcierge {
		out = "on the Concierge's " + home
	}
	if sub.Worktree != "" {
		out += " in " + sub.Worktree
	}
	return out
}

func (a *applier) applyGrants(cmd Command) error {
	switch c := cmd.(type) {
	case AnswerAsk:
		return a.answerAsk(c)
	case AnswerReads:
		return a.answerReads(c)
	case RevokeGrant:
		return a.revokeGrant(c)
	case RevokeGrants:
		return a.revokeGrants(c)
	case RestoreGrant:
		return a.restoreGrant(c)
	case ShowRevokedTold:
		if p := a.s.pane(c.PaneID); p != nil {
			p.ShowRevoked = false
		}
		return nil
	case OpenPermissions:
		return nil
	case SaveSpaceRules:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := checkRules(c.Rules); err != nil {
			return err
		}
		where := c.Where
		if where == "" {
			where = "in " + PermissionsPage(sp.Name)
		}
		kept := KeptMine
		if c.Project {
			kept = KeptProject
		}
		a.setSpaceRules(sp, c.Rules, kept, where, c.At)
		a.emit(SpaceRulesSaveRequested{SpaceID: sp.ID, Path: sp.Path, Rules: slices.Clone(c.Rules), Project: c.Project})
		a.emit(MCPChanged{})
		return nil
	case ForgetRulesBefore:
		n := len(a.s.MCP.Rules)
		a.s.MCP.Rules = slices.DeleteFunc(a.s.MCP.Rules, func(r MCPToolRule) bool { return r.SpaceID == c.SpaceID })
		if len(a.s.MCP.Rules) != n {
			a.emit(MCPChanged{})
		}
		return nil
	case SetEverywhereRules:
		if err := checkRules(c.Rules); err != nil {
			return err
		}
		for _, r := range c.Rules {
			if r.Server == "" {
				return ValidationError{"an Everywhere rule names its server"}
			}
		}
		where := cmpOr(c.Where, "in Settings › Permissions")
		a.setEverywhere(c.Rules, where, c.At)
		a.emit(SettingsChanged{})
		a.emit(MCPChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func checkRules(rules []MCPToolRule) error {
	for _, r := range rules {
		switch r.Rule {
		case MCPRuleMark, MCPRuleAsks, MCPRuleRuns, MCPRuleOff:
		default:
			return ValidationError{"a rule is Off, Asks or Runs, not " + string(r.Rule)}
		}
		if r.Tool == "" && !slices.Contains(MCPGroups, r.Group) {
			return ValidationError{"a rule names a tool or a group: only reads, not marked as only reading, marked destructive"}
		}
		if r.Tool != "" && strings.TrimSpace(r.Server) == "" {
			return ValidationError{"server name is required for a tool rule"}
		}
	}
	return nil
}

func (a *applier) setSpaceRules(sp *Space, rules []MCPToolRule, kept RuleKept, where string, at time.Time) {
	for _, r := range rules {
		sp.MCP.Rules = layRule(sp.MCP.Rules, r, kept, at)
		a.s.MCP.Rules = slices.DeleteFunc(a.s.MCP.Rules, func(x MCPToolRule) bool { return x.SpaceID == sp.ID && x.same(r) })
		a.dropNote(sp.ID, r)
		if r.Rule == MCPRuleMark {
			continue
		}
		a.s.MCP.Notes = append(a.s.MCP.Notes, RuleNote{SpaceID: sp.ID, Server: r.Server, Tool: r.Tool, Group: r.Group, Where: where, At: at, Rule: r.Rule, Kept: kept})
	}
}

func (a *applier) setEverywhere(rules []MCPToolRule, where string, at time.Time) {
	p := &a.s.Settings.Permissions
	for _, r := range rules {
		r.SpaceID, r.Kept, r.Line, r.Problem, r.Hold = "", KeptSettings, 0, "", false
		if r.At.IsZero() {
			r.At = at
		}
		var was MCPRule
		if i := slices.IndexFunc(p.Tools, func(x MCPToolRule) bool { return x.same(r) }); i >= 0 {
			was = p.Tools[i].Rule
		}
		if was != r.Rule {
			a.made(everywhereChange(r, was))
		}
		p.Tools = slices.DeleteFunc(p.Tools, func(x MCPToolRule) bool { return x.same(r) })
		a.dropNote("", r)
		if r.Rule == MCPRuleMark {
			continue
		}
		p.Tools = append(p.Tools, r)
		a.s.MCP.Notes = append(a.s.MCP.Notes, RuleNote{Server: r.Server, Tool: r.Tool, Group: r.Group, Where: where, At: at, Rule: r.Rule, Kept: KeptSettings})
	}
}

func (a *applier) dropNote(space ID, r MCPToolRule) {
	a.s.MCP.Notes = slices.DeleteFunc(a.s.MCP.Notes, func(n RuleNote) bool {
		return n.SpaceID == space && n.Server == r.Server && n.Tool == r.Tool && (r.Tool != "" || n.Group == r.Group)
	})
}

func (a *applier) answerAsk(c AnswerAsk) error {
	sub, ok := a.s.AskSubjectOf(c.Ask)
	if !ok {
		return NotFoundError{"ask", c.Ask.ID}
	}
	if err := a.answerable(c.Ask); err != nil {
		return err
	}
	if from := a.s.WaitsFor(c.Ask); from != "" {
		return ValidationError{WaitsWhy(from)}
	}
	scope := c.Scope
	if scope == "" {
		scope = ScopeOnce
	}
	if !c.Allow {
		if c.Off && sub.JoinedFrom != "" {
			return ValidationError{JoinedRuleWhy(sub.JoinedFrom)}
		}
		if c.Off && readsWindow(sub.Server, sub.Tool) {
			return ValidationError{TerminalWindowWhy}
		}
		if c.Off && ForwardsPort(sub.Server, sub.Tool) {
			return ValidationError{"forward_port has no rule to turn off: Don't Allow forwards nothing"}
		}
		if c.Off {
			if err := a.turnOff(sub, c); err != nil {
				return err
			}
		}
		return a.answerTheAsk(c.Ask, false, c.At)
	}
	if ForwardsPort(sub.Server, sub.Tool) {
		if sub.JoinedFrom != "" {
			return ValidationError{JoinedWhy(sub.JoinedFrom)}
		}
		return a.answerForward(sub, c, scope)
	}
	if why := ladderWhy(sub, scope, c.Much); why != "" {
		return ValidationError{why}
	}
	where := answerWhere(sub, c.Home)
	var ref GrantRef
	standing := scope != ScopeOnce
	switch {
	case sub.Read != nil:
		return a.answerRead(sub, c, scope, where)
	case scope == ScopeSession:
		grants := a.s.sessionToolGrants(sub.Caller)
		if grants == nil {
			return NotFoundError{"pane", sub.Caller}
		}
		ref = GrantRef{Scope: ScopeSession, Caller: sub.Caller, Server: sub.Server, Tool: sub.Tool}
		if !slices.ContainsFunc(*grants, func(g PaneGrant) bool { return g.coversTool(sub.Server, sub.Tool) }) {
			*grants = append(*grants, PaneGrant{Server: sub.Server, Tool: sub.Tool, At: c.At, Where: where})
			a.grantMade(ref, true, where)
		}
	case scope == ScopeSpace:
		sp := a.s.space(sub.SpaceID)
		if sp == nil {
			return NotFoundError{"space", sub.SpaceID}
		}
		rule := MCPToolRule{Server: sub.Server, Tool: sub.Tool, Rule: MCPRuleRuns}
		a.setSpaceRules(sp, []MCPToolRule{rule}, KeptMine, where, c.At)
		a.emit(SpaceRulesSaveRequested{SpaceID: sp.ID, Path: sp.Path, Rules: []MCPToolRule{rule}})
		ref = GrantRef{Scope: ScopeSpace, SpaceID: sp.ID, Server: sub.Server, Tool: sub.Tool}
	case scope == ScopeEverywhere && readsTerminal(sub.Server, sub.Tool):
		was := a.s.Settings.Concierge
		st := was
		st.Terminals = TerminalsSeen
		if err := a.apply(SetConciergeSettings{Settings: st}); err != nil {
			return err
		}
		if err := a.apply(AddNotice{Notice: Notice{Title: "Every agent reads the terminals of every space it sees without asking",
			Body: TerminalsPlace + " is Every space they see now", Info: true, Until: c.At.Add(AnswerUndoFor),
			Actions: []NoticeAction{{Label: "Undo", Cmd: SetConciergeSettings{Settings: was}, Plain: true}}}}); err != nil {
			return err
		}
		a.emit(MCPChanged{})
		return a.answerTheAsk(c.Ask, true, c.At)
	case scope == ScopeEverywhere:
		a.setEverywhere([]MCPToolRule{{Server: sub.Server, Tool: sub.Tool, Rule: MCPRuleRuns}}, where, c.At)
		a.emit(SettingsChanged{})
		ref = GrantRef{Scope: ScopeEverywhere, Server: sub.Server, Tool: sub.Tool}
	}
	a.emit(MCPChanged{})
	if standing {
		a.answeredBalloon(sub, scope, c.Much, ref, c.At)
	}
	if err := a.answerTheAsk(c.Ask, true, c.At); err != nil {
		return err
	}
	if standing {
		a.settleMCPAsks()
	}
	return nil
}

func (s *State) joined(caller ID) bool {
	_, _, p, ok := s.Pane(caller)
	return ok && p.JoinedFrom != ""
}

func (a *applier) settleMCPAsks() {
	var allowed []MCPAsk
	a.s.MCP.Asks = slices.DeleteFunc(slices.Clone(a.s.MCP.Asks), func(x MCPAsk) bool {
		if x.Answered != "" || ForwardsPort(x.Server, x.Tool) || readsTerminal(x.Server, x.Tool) {
			return false
		}
		if a.s.WaitsFor(AskRef{Kind: AskClaude, ID: x.ID}) != "" {
			return false
		}
		if a.s.joined(x.Caller) {
			return false
		}
		if !a.s.Permission(PermissionCall{Caller: x.Caller, SpaceID: x.SpaceID, Server: x.Server, Tool: x.Tool, Mark: x.Mark, Yours: x.Yours}).Runs() {
			return false
		}
		allowed = append(allowed, x)
		return true
	})
	if len(allowed) == 0 {
		return
	}
	a.emit(MCPChanged{})
	for _, x := range allowed {
		a.countAsked(x, 0, 1)
		a.emit(MCPAskAnswered{ID: x.ID, Allow: true})
	}
}

func (a *applier) answerable(ask AskRef) error {
	switch ask.Kind {
	case AskHeld:
		card := a.s.card(ask.ID)
		if card == nil {
			return NotFoundError{"approval card", ask.ID}
		}
		if !card.Open() {
			return ValidationError{"the card was already decided"}
		}
		if why := a.s.ShipBlocked(*card); why != "" {
			return ValidationError{why}
		}
	case AskClaude:
		for _, x := range a.s.MCP.Asks {
			if x.ID == ask.ID && x.Answered != "" {
				return ValidationError{x.Answered}
			}
		}
	}
	return nil
}

func (a *applier) answerTheAsk(ask AskRef, allow bool, at time.Time) error {
	switch ask.Kind {
	case AskHeld:
		if allow {
			return a.apply(ApproveCard{CardID: ask.ID, At: at})
		}
		return a.apply(RejectCard{CardID: ask.ID, At: at})
	case AskClaude:
		return a.apply(AnswerMCPAsk{ID: ask.ID, Allow: allow, At: at})
	case AskRead:
		if !allow {
			return a.apply(AnswerGitHubRead{ID: ask.ID, Allow: DontAllow, At: at})
		}
	}
	return nil
}

func (a *applier) answerRead(sub AskSubject, c AnswerAsk, scope GrantScope, where string) error {
	r := *sub.Read
	g := readGrantOf(r, c.Much, c.At)
	g.Where = where
	var ref GrantRef
	if scope != ScopeOnce {
		a.countAllow(r.Caller, readAllowKey(r.Repo, r.Area))
	}
	switch scope {
	case ScopeOnce:
		return a.apply(AnswerGitHubRead{ID: r.ID, Allow: AllowOnce, At: c.At})
	case ScopeSession:
		if r.Caller == CallerConcierge {
			a.s.MCP.Concierge = append(a.s.MCP.Concierge, g)
		} else {
			p := a.s.pane(r.Caller)
			if p == nil {
				return NotFoundError{"pane", r.Caller}
			}
			p.Grants = append(p.Grants, PaneGrant{Read: &g, At: c.At, Where: where})
		}
		ref = GrantRef{Scope: ScopeSession, Caller: r.Caller, Read: &g}
		a.grantMade(ref, true, where)
	case ScopeTask:
		_, wt := a.s.worktree(r.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", r.WorktreeID}
		}
		wt.GitHubGrants = append(wt.GitHubGrants, g)
		ref = GrantRef{Scope: ScopeTask, WorktreeID: wt.ID, Read: &g}
		a.grantMade(ref, true, where)
	case ScopeSpace:
		sp := a.s.space(r.SpaceID)
		if sp == nil {
			return NotFoundError{"space", r.SpaceID}
		}
		was := cloneGitHubRows(sp.GitHub)
		allowInSpace(sp, r.Repo, g.Area)
		a.gitHubCellsMade(sp, was, where)
		ref = GrantRef{Scope: ScopeSpace, SpaceID: sp.ID, Read: &g}
	case ScopeEverywhere:
		a.s.Settings.Permissions.GitHub = append(a.s.Settings.Permissions.GitHub, g)
		a.emit(SettingsChanged{})
		a.made(everywhereReadChange(g, true, where))
		ref = GrantRef{Scope: ScopeEverywhere, Read: &g}
	}
	a.answeredBalloon(sub, scope, c.Much, ref, c.At)
	return a.answerReadsCovered(r, scope, g)
}

func (a *applier) answerReadsCovered(r GitHubRead, scope GrantScope, g GitHubGrant) error {
	var answered []GitHubRead
	a.s.MCP.GitHubReads = slices.DeleteFunc(a.s.MCP.GitHubReads, func(x GitHubRead) bool {
		answer, _ := a.s.GitHubGrantOf(x.Caller, x.Repo, x.Area, x.Number)
		done := x.ID == r.ID || answer == GrantYes && (x.Caller == r.Caller || !a.s.joined(x.Caller))
		if done {
			answered = append(answered, x)
		}
		return done
	})
	a.emit(MCPChanged{})
	for _, x := range answered {
		a.emit(GitHubReadAnswered{ID: x.ID, Caller: x.Caller, Allowed: true, Late: a.s.GitHubReadLateAt(x, scope, g)})
	}
	return nil
}

func (a *applier) turnOff(sub AskSubject, c AnswerAsk) error {
	sp := a.s.space(sub.SpaceID)
	if sp == nil {
		return ValidationError{"the Concierge has no space to turn it off in"}
	}
	where := answerWhere(sub, c.Home)
	if sub.Read != nil {
		was := cloneGitHubRows(sp.GitHub)
		denyInSpace(sp, sub.Read.Repo, sub.Read.Area)
		a.gitHubCellsMade(sp, was, where)
		a.emit(MCPChanged{})
		return nil
	}
	rule := MCPToolRule{Server: sub.Server, Tool: sub.Tool, Rule: MCPRuleOff}
	a.setSpaceRules(sp, []MCPToolRule{rule}, KeptMine, where, c.At)
	a.emit(SpaceRulesSaveRequested{SpaceID: sp.ID, Path: sp.Path, Rules: []MCPToolRule{rule}})
	a.emit(MCPChanged{})
	w := PermissionWords(PermSubject{Rule: MCPRuleOff, Space: sp.Name, Server: sub.Server, Tool: sub.Tool, Kept: KeptMine})
	ref := GrantRef{Scope: ScopeSpace, SpaceID: sp.ID, Server: sub.Server, Tool: sub.Tool}
	page, open := permissionsOpen(sub, ScopeSpace, MuchArea)
	return a.apply(AddNotice{Notice: Notice{Title: sub.Tool + " is off in " + sp.Name, Body: "no agent there gets it, " + w.Until, Info: true, Until: c.At.Add(AnswerUndoFor),
		Open: open, OpenLabel: page, OpenInBody: true,
		Actions: []NoticeAction{{Label: "Undo", Cmd: RevokeGrant{Grant: ref, Quiet: true, At: c.At}, Plain: true}}}})
}

func denyInSpace(sp *Space, repo string, area GitHubArea) {
	repo = rowFor(repo)
	allowInSpace(sp, repo, area)
	for i, r := range sp.GitHub {
		if strings.EqualFold(r.Repo, repo) {
			sp.GitHub[i].Areas[area] = GrantNo
		}
	}
}

func (a *applier) answeredBalloon(sub AskSubject, scope GrantScope, much ReadMuch, ref GrantRef, at time.Time) {
	if g := a.grouped; g != nil && sub.Read != nil {
		g.sub, g.scope = sub, scope
		g.objs = append(g.objs, readObject(*sub.Read, scope, much))
		g.refs = append(g.refs, ref)
		return
	}
	w := subjectWords(sub, scope, much, at)
	object, who := sub.Tool+" runs", ""
	if sub.Read != nil {
		g := readGrantOf(*sub.Read, much, at)
		object = g.Words() + " can be read"
		if g.Across() {
			object = capitalise(g.Words()) + " run"
		}
	}
	title, body := object+" without asking", w.Until
	switch scope {
	case ScopeSession:
		who = sub.Agent
		if sub.Worktree != "" {
			who += " in " + sub.Worktree
		}
		title += " for " + who
		if sub.Caller == CallerConcierge {
			title = object + " without asking for the Concierge"
		}
	case ScopeTask:
		title += " in " + cmpOr(sub.Worktree, "its worktree")
		body = "every agent there, " + w.Until
	case ScopeSpace:
		title += " in " + cmpOr(sub.Space, "its space")
		body = "every agent there, " + w.Until
	case ScopeEverywhere:
		title += " in every space"
		body = "every agent, " + w.Until
	}
	n := Notice{Title: title, Body: body, Info: true, Until: at.Add(AnswerUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: RevokeGrant{Grant: ref, Quiet: true, At: at}, Plain: true}}}
	if page, open := permissionsOpen(sub, scope, much); page != "" && strings.Contains(body, page) {
		n.Open, n.OpenLabel, n.OpenInBody = open, page, true
	}
	_ = a.apply(AddNotice{Notice: n})
}

func (a *applier) revokeGrant(c RevokeGrant) error {
	g := c.Grant
	restore := RestoreGrant{Grant: g, At: c.At}
	on := takeBackOn(c.Quiet)
	var told *SettingsChange
	if (g.Scope == ScopeSession || g.Scope == ScopeTask) && a.s.grantStands(g) {
		ch := a.s.grantChange(g, false, on)
		told = &ch
	}
	who, what := "", ""
	switch {
	case g.Show:
		if !a.dropShow(g.Caller) {
			return NotFoundError{"show grant of pane", g.Caller}
		}
		a.s.pane(g.Caller).ShowRevoked = true
		who, what = a.grantWho(g), "show you commits and pull requests in background tabs without asking"
	case g.Change != nil:
		p := a.s.pane(g.Caller)
		if p == nil {
			return NotFoundError{"pane", g.Caller}
		}
		n := len(p.Grants)
		p.Grants = slices.DeleteFunc(p.Grants, func(x PaneGrant) bool { return x.Change != nil && sameChangeGrant(*x.Change, *g.Change) })
		if len(p.Grants) == n {
			return NotFoundError{"grant of changes of pane", g.Caller}
		}
		who, what = a.grantWho(g), changeGrantVerb(g.Change.What())
	case g.Kind != "":
		if !a.s.SessionAllow[g.Kind] {
			return NotFoundError{"kind allowed until you quit", ID(g.Kind)}
		}
		delete(a.s.SessionAllow, g.Kind)
		who, what = "The Concierge", g.Kind.Label()+" without asking"
	case g.Read != nil:
		if err := a.revokeRead(g, on); err != nil {
			return err
		}
		who, what = a.grantWho(g), "read "+g.Read.Words()
	default:
		var err error
		if restore.Rule, restore.Where, err = a.revokeTool(g); err != nil {
			return err
		}
		who, what = a.grantWho(g), "call "+MCPServerWords(g.Server)+" · "+g.Tool+" without asking"
	}
	if told != nil {
		a.made(*told)
	}
	a.emit(MCPChanged{})
	switch {
	case c.Quiet:
		return nil
	case c.AtOnce:
		return a.noteTakeBack(TookBack{Line: who + " may no longer " + what, Why: c.Why, Space: a.s.grantSpace(g), Holds: TakeBackHolds, Restore: restore})
	}
	return a.apply(AddNotice{Notice: Notice{Title: who + " may no longer " + what, Body: TakeBackHolds, Info: true,
		Until: a.now.Add(AnswerUndoFor), Actions: []NoticeAction{{Label: "Undo", Cmd: restore, Plain: true}}}})
}

const TakeBackHolds = "Applies from the next call; any call already running finishes."

func (s *State) grantSpace(g GrantRef) ID {
	switch g.Scope {
	case ScopeSession:
		if sp, _, _, ok := s.Pane(g.Caller); ok {
			return sp.ID
		}
	case ScopeTask:
		if sp, _ := s.worktree(g.WorktreeID); sp != nil {
			return sp.ID
		}
	case ScopeSpace:
		return g.SpaceID
	}
	return ""
}

func (a *applier) grantWho(g GrantRef) string {
	switch g.Scope {
	case ScopeSession:
		if g.Caller == CallerConcierge {
			return "The Concierge"
		}
		name := "The agent"
		if ag, ok := a.s.AgentForPane(g.Caller); ok && ag.Name != "" {
			name = ag.Name
		}
		if _, wt, _, ok := a.s.Pane(g.Caller); ok {
			name += " in " + wt.DisplayName()
		}
		return name
	case ScopeTask:
		if _, wt := a.s.worktree(g.WorktreeID); wt != nil {
			return "Agents in " + wt.DisplayName()
		}
	case ScopeSpace:
		if sp := a.s.space(g.SpaceID); sp != nil {
			return "Agents in " + sp.Name
		}
	}
	return "Agents in every space"
}

func (a *applier) revokeTool(g GrantRef) (MCPRule, string, error) {
	switch g.Scope {
	case ScopeSession:
		grants := a.s.sessionToolGrants(g.Caller)
		if grants == nil {
			return "", "", NotFoundError{"pane", g.Caller}
		}
		i := slices.IndexFunc(*grants, func(x PaneGrant) bool { return x.coversTool(g.Server, g.Tool) })
		if i < 0 {
			return "", "", NotFoundError{"grant", ID(g.Tool)}
		}
		where := (*grants)[i].Where
		*grants = slices.Delete(*grants, i, i+1)
		return MCPRuleRuns, where, nil
	case ScopeSpace:
		sp := a.s.space(g.SpaceID)
		if sp == nil {
			return "", "", NotFoundError{"space", g.SpaceID}
		}
		at := MCPToolRule{Server: g.Server, Tool: g.Tool}
		r, _, ok := pickRule(sp.MCP.Rules, at)
		if !ok {
			r, _, ok = pickRule(a.s.permBefore(sp.ID), at)
		}
		if !ok {
			return "", "", NotFoundError{"rule", ID(g.Tool)}
		}
		where := ""
		if n := noteOf(a.s.MCP.Notes, sp.ID, r); n != nil {
			where = n.Where
		}
		project := r.Kept == KeptProject
		kept := KeptMine
		if project {
			kept = KeptProject
		}
		gone := MCPToolRule{Server: g.Server, Tool: g.Tool}
		a.setSpaceRules(sp, []MCPToolRule{gone}, kept, "", a.now)
		a.emit(SpaceRulesSaveRequested{SpaceID: sp.ID, Path: sp.Path, Rules: []MCPToolRule{gone}, Project: project})
		return r.Rule, where, nil
	case ScopeEverywhere:
		i := slices.IndexFunc(a.s.Settings.Permissions.Tools, func(x MCPToolRule) bool { return x.Server == g.Server && x.Tool == g.Tool })
		if i < 0 {
			return "", "", NotFoundError{"rule", ID(g.Tool)}
		}
		r := a.s.Settings.Permissions.Tools[i]
		where := ""
		if n := noteOf(a.s.MCP.Notes, "", r); n != nil {
			where = n.Where
		}
		a.setEverywhere([]MCPToolRule{{Server: g.Server, Tool: g.Tool}}, "", a.now)
		a.emit(SettingsChanged{})
		return r.Rule, where, nil
	}
	return "", "", ValidationError{"a tool's answer stands for a session, a space or everywhere"}
}

func (a *applier) revokeRead(g GrantRef, on string) error {
	same := func(x GitHubGrant) bool {
		return strings.EqualFold(x.Repo, g.Read.Repo) && x.Area == g.Read.Area && x.Number == g.Read.Number
	}
	switch g.Scope {
	case ScopeSession:
		if g.Caller == CallerConcierge {
			if !slices.ContainsFunc(a.s.MCP.Concierge, same) {
				return NotFoundError{"grant", ID(g.Read.Repo)}
			}
			a.s.MCP.Concierge = slices.DeleteFunc(a.s.MCP.Concierge, same)
			return nil
		}
		p := a.s.pane(g.Caller)
		if p == nil {
			return NotFoundError{"pane", g.Caller}
		}
		n := len(p.Grants)
		p.Grants = slices.DeleteFunc(p.Grants, func(x PaneGrant) bool { return x.Read != nil && same(*x.Read) })
		if len(p.Grants) == n {
			return NotFoundError{"grant", ID(g.Read.Repo)}
		}
	case ScopeTask:
		_, wt := a.s.worktree(g.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", g.WorktreeID}
		}
		wt.GitHubGrants = slices.DeleteFunc(wt.GitHubGrants, same)
	case ScopeSpace:
		sp := a.s.space(g.SpaceID)
		if sp == nil {
			return NotFoundError{"space", g.SpaceID}
		}
		was := cloneGitHubRows(sp.GitHub)
		for i, r := range sp.GitHub {
			if strings.EqualFold(r.Repo, rowFor(g.Read.Repo)) {
				delete(sp.GitHub[i].Areas, g.Read.Area)
			}
		}
		a.gitHubCellsMade(sp, was, on)
	case ScopeEverywhere:
		if slices.ContainsFunc(a.s.Settings.Permissions.GitHub, same) {
			a.made(everywhereReadChange(*g.Read, false, on))
		}
		a.s.Settings.Permissions.GitHub = slices.DeleteFunc(a.s.Settings.Permissions.GitHub, same)
		a.emit(SettingsChanged{})
	}
	return nil
}

func (a *applier) restoreGrant(c RestoreGrant) error {
	g := c.Grant
	stood := a.s.grantStands(g)
	defer func() {
		if (g.Scope == ScopeSession || g.Scope == ScopeTask) && !stood && a.s.grantStands(g) {
			a.grantMade(g, true, onBalloonUndo)
		}
	}()
	switch {
	case g.Show:
		if p := a.s.pane(g.Caller); p != nil && !a.s.ShowsWithoutAsking(g.Caller) {
			p.Grants = append(p.Grants, PaneGrant{Show: true, At: c.At, Where: cmpOr(c.Where, "on its card")})
			p.ShowRevoked = false
		}
	case g.Change != nil:
		if p := a.s.pane(g.Caller); p != nil && !a.s.grantStands(g) {
			ch := *g.Change
			p.Grants = append(p.Grants, PaneGrant{Change: &ch, At: c.At, Where: cmpOr(c.Where, "on its card")})
		}
	case g.Kind != "":
		if a.s.SessionAllow == nil {
			a.s.SessionAllow = map[ApprovalKind]bool{}
		}
		a.s.SessionAllow[g.Kind] = true
	case g.Read != nil:
		r := *g.Read
		switch g.Scope {
		case ScopeSession:
			if g.Caller == CallerConcierge {
				a.s.MCP.Concierge = append(a.s.MCP.Concierge, r)
				break
			}
			if p := a.s.pane(g.Caller); p != nil {
				p.Grants = append(p.Grants, PaneGrant{Read: &r, At: c.At, Where: r.Where})
			}
		case ScopeTask:
			if _, wt := a.s.worktree(g.WorktreeID); wt != nil {
				wt.GitHubGrants = append(wt.GitHubGrants, r)
			}
		case ScopeSpace:
			if sp := a.s.space(g.SpaceID); sp != nil {
				was := cloneGitHubRows(sp.GitHub)
				allowInSpace(sp, r.Repo, r.Area)
				a.gitHubCellsMade(sp, was, onBalloonUndo)
			}
		case ScopeEverywhere:
			a.s.Settings.Permissions.GitHub = append(a.s.Settings.Permissions.GitHub, r)
			a.emit(SettingsChanged{})
			a.made(everywhereReadChange(r, true, onBalloonUndo))
		}
	default:
		rule := cmpOrRule(c.Rule, MCPRuleRuns)
		switch g.Scope {
		case ScopeSession:
			if grants := a.s.sessionToolGrants(g.Caller); grants != nil && !slices.ContainsFunc(*grants, func(x PaneGrant) bool { return x.coversTool(g.Server, g.Tool) }) {
				*grants = append(*grants, PaneGrant{Server: g.Server, Tool: g.Tool, At: c.At, Where: c.Where})
			}
		case ScopeSpace:
			if sp := a.s.space(g.SpaceID); sp != nil {
				r := MCPToolRule{Server: g.Server, Tool: g.Tool, Rule: rule}
				a.setSpaceRules(sp, []MCPToolRule{r}, KeptMine, cmpOr(c.Where, "in "+PermissionsPage(sp.Name)), c.At)
				a.emit(SpaceRulesSaveRequested{SpaceID: sp.ID, Path: sp.Path, Rules: []MCPToolRule{r}})
			}
		case ScopeEverywhere:
			a.setEverywhere([]MCPToolRule{{Server: g.Server, Tool: g.Tool, Rule: rule}}, cmpOr(c.Where, "in Settings › Permissions"), c.At)
			a.emit(SettingsChanged{})
		}
	}
	a.emit(MCPChanged{})
	return nil
}

func cmpOrRule(a, b MCPRule) MCPRule {
	if a != MCPRuleMark {
		return a
	}
	return b
}

type Standing struct {
	Ref   GrantRef
	Words PermWords
	At    time.Time
}

func (s *State) StandingOf(caller ID) []Standing {
	sp, wt, p, ok := s.Pane(caller)
	if !ok {
		return nil
	}
	agent := "the agent"
	if ag, ok := s.AgentForPane(caller); ok && ag.Name != "" {
		agent = ag.Name
	}
	var out []Standing
	for _, g := range p.Grants {
		if g.Show {
			w := s.showGrantWords(caller, false)
			if g.Where != "" {
				w.SetBy = "you, " + g.Where + ", " + dayWords(g.At)
			}
			out = append(out, Standing{Ref: GrantRef{Scope: ScopeSession, Caller: caller, Show: true}, Words: w, At: g.At})
			continue
		}
		if g.Change != nil {
			w := s.changeGrantWords(caller, *g.Change, false)
			if g.Where != "" {
				w.SetBy = "you, " + g.Where + ", " + dayWords(g.At)
			}
			out = append(out, Standing{Ref: GrantRef{Scope: ScopeSession, Caller: caller, Change: g.Change}, Words: w, At: g.At})
			continue
		}
		ps := PermSubject{Scope: ScopeSession, Agent: agent, Worktree: wt.DisplayName(), Space: sp.Name, Server: g.Server, Tool: g.Tool, Read: g.Read}
		if g.Where != "" {
			ps.Note = &RuleNote{Where: g.Where, At: g.At}
		}
		ref := GrantRef{Scope: ScopeSession, Caller: caller, Server: g.Server, Tool: g.Tool, Read: g.Read}
		out = append(out, Standing{Ref: ref, Words: PermissionWords(ps), At: g.At})
	}
	for _, g := range wt.GitHubGrants {
		g := g
		ps := PermSubject{Scope: ScopeTask, Agent: agent, Worktree: wt.DisplayName(), Space: sp.Name, Read: &g}
		if g.Where != "" {
			ps.Note = &RuleNote{Where: g.Where, At: g.At}
		}
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeTask, WorktreeID: wt.ID, Read: &g}, Words: PermissionWords(ps), At: g.At})
	}
	return out
}

func (s *State) StandingIn(space ID) []Standing {
	sp := s.space(space)
	if sp == nil {
		return nil
	}
	var out []Standing
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		for i := range wt.Tabs {
			t := &wt.Tabs[i]
			for i := range t.Panes {
				p := &t.Panes[i]
				if p.Kind == PaneAgent || len(p.Grants) > 0 {
					out = append(out, s.StandingOf(p.ID)...)
				}
			}
		}
		if !slices.ContainsFunc(wt.Tabs, func(t Tab) bool {
			return slices.ContainsFunc(t.Panes, func(p Pane) bool { return p.Kind == PaneAgent })
		}) {
			for _, g := range wt.GitHubGrants {
				g := g
				out = append(out, Standing{Ref: GrantRef{Scope: ScopeTask, WorktreeID: wt.ID, Read: &g},
					Words: PermissionWords(PermSubject{Scope: ScopeTask, Worktree: wt.DisplayName(), Space: sp.Name, Read: &g}), At: g.At})
			}
		}
	}
	for _, r := range sp.MCP.Rules {
		n := noteOf(s.MCP.Notes, sp.ID, r)
		if r.Tool == "" || r.Rule != MCPRuleRuns || n == nil || n.Rule != r.Rule || n.Kept != r.Kept {
			continue
		}
		w := PermissionWords(PermSubject{Scope: ScopeSpace, Space: sp.Name, Server: r.Server, Tool: r.Tool, Kept: r.Kept, Note: n})
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeSpace, SpaceID: sp.ID, Server: r.Server, Tool: r.Tool}, Words: w, At: n.At})
	}
	return dedupeStanding(out)
}

func (s *State) StandingEverywhere() []Standing {
	var out []Standing
	for _, grant := range s.Concierge.Grants {
		w := PermissionWords(PermSubject{Scope: ScopeSession, Agent: "the Concierge", Server: grant.Server, Tool: grant.Tool})
		w.Who, w.Where, w.Until = "the Concierge", "in every space it works in", "until you quit bento"
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeSession, Caller: CallerConcierge, Server: grant.Server, Tool: grant.Tool}, Words: w, At: grant.At})
	}
	for _, r := range s.Settings.Permissions.Tools {
		if r.Tool == "" || r.Rule != MCPRuleRuns {
			continue
		}
		w := PermissionWords(PermSubject{Scope: ScopeEverywhere, Server: r.Server, Tool: r.Tool, Kept: KeptSettings, Note: noteOf(s.MCP.Notes, "", r)})
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeEverywhere, Server: r.Server, Tool: r.Tool}, Words: w, At: r.At})
	}
	for _, g := range s.Settings.Permissions.GitHub {
		g := g
		ps := PermSubject{Scope: ScopeEverywhere, Read: &g}
		if g.Where != "" {
			ps.Note = &RuleNote{Where: g.Where, At: g.At}
		}
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeEverywhere, Read: &g}, Words: PermissionWords(ps), At: g.At})
	}
	for _, g := range s.MCP.Concierge {
		g := g
		w := PermissionWords(PermSubject{Scope: ScopeSession, Agent: "the Concierge", Read: &g})
		w.Who, w.Where, w.Until = "the Concierge", "in every space it works in", "until you quit bento"
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeSession, Caller: CallerConcierge, Read: &g}, Words: w, At: g.At})
	}
	kinds := make([]ApprovalKind, 0, len(s.SessionAllow))
	for k, on := range s.SessionAllow {
		if on {
			kinds = append(kinds, k)
		}
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		out = append(out, Standing{Ref: GrantRef{Scope: ScopeSession, Caller: CallerConcierge, Kind: k}, Words: sessionAllowWords([]ApprovalKind{k})})
	}
	return out
}

func dedupeStanding(in []Standing) []Standing {
	var out []Standing
	seen := map[string]bool{}
	for _, x := range in {
		k := string(x.Ref.Scope) + "\x00" + string(x.Ref.Caller) + "\x00" + string(x.Ref.WorktreeID) + "\x00" + string(x.Ref.SpaceID) + "\x00" + x.Ref.Server + "\x00" + x.Ref.Tool
		if x.Ref.Show {
			k += "\x00show"
		}
		if x.Ref.Read != nil {
			k += "\x00" + x.Ref.Read.Repo + "\x00" + string(x.Ref.Read.Area) + "\x00" + strconv.Itoa(x.Ref.Read.Number)
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, x)
	}
	return out
}

type SessionAllowOffer struct {
	Label string
	Words PermWords
	Kinds []ApprovalKind
	Asks  []ApprovalKind
}

func (s *State) SessionAllowOffer(card ApprovalCard) (SessionAllowOffer, bool) {
	if card.Caller != CallerConcierge {
		return SessionAllowOffer{}, false
	}
	var o SessionAllowOffer
	for _, it := range card.Items {
		if it.Off {
			continue
		}
		switch {
		case it.Kind.Skippable() && !slices.Contains(o.Kinds, it.Kind):
			o.Kinds = append(o.Kinds, it.Kind)
		case !it.Kind.Skippable() && !slices.Contains(o.Asks, it.Kind):
			o.Asks = append(o.Asks, it.Kind)
		}
	}
	if len(o.Kinds) == 0 {
		return SessionAllowOffer{}, false
	}
	o.Label = "Approve, and Allow Until You Quit bento"
	o.Words = sessionAllowWords(o.Kinds)
	return o, true
}

func sessionAllowWords(kinds []ApprovalKind) PermWords {
	labels := make([]string, len(kinds))
	for i, k := range kinds {
		labels[i] = k.Label()
	}
	return PermWords{Who: "the Concierge", What: "runs " + strings.Join(labels, ", ") + " without asking", Where: "in every space",
		Until: "until you quit bento", Not: "anything that leaves the Mac, and what always asks, still asks"}
}
