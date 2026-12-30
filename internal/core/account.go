package core

import (
	"fmt"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type AccountKind string

const (
	AccountPlan    AccountKind = "plan"
	AccountAPIKey  AccountKind = "api-key"
	AccountGateway AccountKind = "gateway"
)

var AccountKinds = []AccountKind{AccountPlan, AccountAPIKey, AccountGateway}

type AccountWay string

const (
	WayTerminal AccountWay = "terminal"
	WayBrowser  AccountWay = "browser"
	WayPaste    AccountWay = "paste"
	WayEnv      AccountWay = "env"
	WayScript   AccountWay = "script"
	WayFile     AccountWay = "file"
)

var AccountWays = []AccountWay{WayBrowser, WayTerminal, WayPaste, WayEnv, WayScript, WayFile}

type Handover string

const (
	HandoverAsked    Handover = ""
	HandoverVariable Handover = "variable"
)

const (
	DefaultKeep   = 60
	KeepUntilQuit = -1
)

type Gateway struct {
	URL     string         `json:"url,omitempty"`
	Fable   string         `json:"fable,omitempty"`
	Opus    string         `json:"opus,omitempty"`
	Sonnet  string         `json:"sonnet,omitempty"`
	Haiku   string         `json:"haiku,omitempty"`
	Model   string         `json:"model,omitempty"`
	Models  []GatewayPick  `json:"models,omitempty"`
	Windows map[string]int `json:"windows,omitempty"`
}

func (g Gateway) Equal(o Gateway) bool {
	return g.URL == o.URL && g.Fable == o.Fable && g.Opus == o.Opus && g.Sonnet == o.Sonnet && g.Haiku == o.Haiku &&
		g.Model == o.Model && slices.Equal(g.Models, o.Models) && maps.Equal(g.Windows, o.Windows)
}

type GatewayPick struct {
	ID      string `json:"id"`
	Context int    `json:"context,omitempty"`
}

type GatewaySlot struct {
	Name  string
	Var   string
	Model string
}

func (g Gateway) ClaudeSlots() []GatewaySlot {
	return []GatewaySlot{
		{"Fable", "ANTHROPIC_DEFAULT_FABLE_MODEL", g.Fable},
		{"Opus", "ANTHROPIC_DEFAULT_OPUS_MODEL", g.Opus},
		{"Sonnet", "ANTHROPIC_DEFAULT_SONNET_MODEL", g.Sonnet},
		{"Haiku", "ANTHROPIC_DEFAULT_HAIKU_MODEL", g.Haiku},
	}
}

func (g Gateway) ClaudeEnv() []string {
	var env []string
	for _, s := range g.ClaudeSlots() {
		if s.Model != "" {
			env = append(env, s.Var+"="+s.Model)
		}
	}
	return env
}

func (g Gateway) ContextOf(id string) int {
	for _, m := range g.Models {
		if m.ID == id && m.Context > 0 {
			return m.Context
		}
	}
	return g.Windows[id]
}

func (g Gateway) Named(model string) string {
	for _, s := range g.ClaudeSlots() {
		if strings.EqualFold(model, s.Name) && s.Model != "" {
			return s.Model
		}
	}
	return model
}

type Account struct {
	ID            ID                 `json:"id"`
	Name          string             `json:"name"`
	Agent         AgentKind          `json:"agent,omitempty"`
	Kind          AccountKind        `json:"kind,omitempty"`
	Way           AccountWay         `json:"way,omitempty"`
	Value         string             `json:"value,omitempty"`
	Sources       []SecretSource     `json:"sources,omitempty"`
	Keep          int                `json:"keep,omitempty"`
	Handover      Handover           `json:"handover,omitempty"`
	KeyVar        string             `json:"keyVar,omitempty"`
	Gets          []KeyValue         `json:"gets,omitempty"`
	Gateway       Gateway            `json:"gateway,omitzero"`
	SpaceID       ID                 `json:"spaceId,omitempty"`
	Mine          bool               `json:"mine,omitempty"`
	OverTeam      bool               `json:"overTeam,omitempty"`
	TeamChanged   bool               `json:"teamChanged,omitempty"`
	FromSecret    string             `json:"fromSecret,omitempty"`
	SignedInAs    string             `json:"signedInAs,omitempty"`
	SignInFolders map[SignInPlace]ID `json:"signInFolders,omitempty"`
}

func (a Account) SignInFolder(p SignInPlace) ID {
	if f := a.SignInFolders[p]; f != "" {
		return f
	}
	return a.ID
}

func (a Account) KeepMinutes() int {
	if a.Keep == 0 {
		return DefaultKeep
	}
	return a.Keep
}

func (a Account) Project() bool { return a.SpaceID != "" }

func (a Account) BrowserSignIn() bool {
	if a.Project() || a.Kind != AccountPlan {
		return false
	}
	switch a.Agent.Name() {
	case string(AgentClaude), string(AgentCodex):
		return a.Way == WayBrowser || a.Way == WayTerminal
	}
	return false
}

func (a Account) KeyAsked() bool {
	if a.Kind == AccountPlan && a.Agent.Name() == string(AgentClaude) {
		return false
	}
	return a.Handover != HandoverVariable
}

func (a Account) KeyVariable() string {
	if a.KeyVar != "" {
		return a.KeyVar
	}
	switch a.Agent.Name() {
	case string(AgentCodex):
		if a.Kind == AccountGateway {
			return "BENTO_CODEX_GATEWAY_KEY"
		}
		return "OPENAI_API_KEY"
	case string(AgentClaude):
		switch a.Kind {
		case AccountAPIKey:
			return "ANTHROPIC_API_KEY"
		case AccountGateway:
			return "ANTHROPIC_AUTH_TOKEN"
		}
		return "CLAUDE_CODE_OAUTH_TOKEN"
	}
	return ""
}

func TerminalAccountID(kind AgentKind) ID {
	switch kind.Name() {
	case string(AgentClaude):
		return "terminal-" + ID(AgentClaude)
	case string(AgentCodex):
		return "terminal-" + ID(AgentCodex)
	}
	return ID("terminal-" + kind.Name())
}

const TerminalAccountName = "This Mac's sign-in"

func terminalAccount(kind AgentKind) Account {
	return Account{ID: TerminalAccountID(kind), Name: TerminalAccountName, Agent: kind, Kind: AccountPlan, Way: WayTerminal}
}

func HasTerminalSignIn(kind AgentKind) bool {
	return kind.Name() == string(AgentClaude) || kind.Name() == string(AgentCodex)
}

type AgentType struct {
	Name     string    `json:"name"`
	Command  string    `json:"command"`
	Provider AgentKind `json:"provider,omitempty"`
	Test     string    `json:"test,omitempty"`
}

func (s *State) AgentTypeOf(command string) AgentKind {
	return AgentTypeIn(s.Settings.AgentTypes, command)
}

func AgentTypeIn(types []AgentType, command string) AgentKind {
	if k, ok := ownTypeKind(command); ok {
		return k
	}
	if k := AgentKindOf(command); k != AgentClaude {
		return k
	}
	for word := range strings.FieldsSeq(command) {
		base := filepath.Base(strings.Trim(word, `"'`))
		for _, t := range types {
			if t.Command != "" && base == t.Command {
				if t.Provider != "" {
					return t.Provider
				}
				return AgentKind(t.Command)
			}
		}
	}
	return AgentClaude
}

func (s *State) AgentTypeName(kind AgentKind) string {
	if cmd, ok := strings.CutPrefix(string(kind), OwnTypePrefix); ok {
		for _, t := range s.Settings.AgentTypes {
			if t.Command == cmd {
				return cmpOr(t.Name, cmd) + " (your type)"
			}
		}
	}
	if AgentKind(kind.Name()).BuiltIn() {
		return kind.Display()
	}
	for _, t := range s.Settings.AgentTypes {
		if t.Command == string(kind) && t.Name != "" {
			return t.Name
		}
	}
	return string(kind)
}

func (s *State) MacAccounts(kind AgentKind) []Account {
	var out []Account
	if HasTerminalSignIn(kind) {
		out = append(out, s.terminalSignIn(kind))
	}
	for _, a := range s.Settings.Accounts {
		if kind.holds(a) && a.Way != WayTerminal {
			out = append(out, a)
		}
	}
	return out
}

func (s *State) terminalSignIn(kind AgentKind) Account {
	t := terminalAccount(kind)
	if a, ok := s.storedAccount(t.ID); ok {
		t.Name = a.Name
		t.Handover, t.Keep, t.Gets = a.Handover, a.Keep, a.Gets
		t.SignedInAs, t.SignInFolders = a.SignedInAs, a.SignInFolders
	}
	return t
}

func (s *State) ProjectAccounts(kind AgentKind) []Account {
	var out []Account
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for _, a := range sp.Accounts {
			if kind.holds(a) {
				out = append(out, a)
			}
		}
	}
	return out
}

func (sp Space) AccountNotes() []string {
	var out []string
	for _, a := range sp.Accounts {
		if w := a.TokenWayIgnored(); w != "" {
			out = append(out, w)
		}
	}
	return out
}

func (s *State) storedAccount(id ID) (Account, bool) {
	for _, a := range s.Settings.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

func (s *State) Account(id ID) (Account, bool) {
	if id == "" {
		return Account{}, false
	}
	if id == OpencodeOwnSignIn {
		return OpencodeGoAccount(), true
	}
	for _, kind := range []AgentKind{AgentClaude, AgentCodex} {
		if id == TerminalAccountID(kind) {
			return s.terminalSignIn(kind), true
		}
	}
	if a, ok := s.storedAccount(id); ok {
		return a, true
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for _, a := range sp.Accounts {
			if a.ID == id {
				return a, true
			}
		}
	}
	return Account{}, false
}

func (s *State) AccountNamed(spaceID ID, kind AgentKind, name string) (Account, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Account{}, false
	}
	if sp, ok := s.Space(spaceID); ok {
		for _, a := range sp.Accounts {
			if kind.holds(a) && sameAccountName(a.Name, name) {
				return a, true
			}
		}
	}
	for _, a := range s.MacAccounts(kind) {
		if sameAccountName(a.Name, name) || strings.EqualFold(string(a.ID), name) {
			return a, true
		}
	}
	return Account{}, false
}

func sameAccountName(a, b string) bool {
	return strings.EqualFold(straightApostrophes.Replace(a), straightApostrophes.Replace(b))
}

var straightApostrophes = strings.NewReplacer("\u2018", "'", "\u2019", "'")

type AccountSource int

const (
	AccountFromDefault AccountSource = iota
	AccountFromTab
	AccountFromSpaceMine
	AccountFromSpaceProject
)

func (s *State) DefaultAccount(kind AgentKind) (Account, bool) {
	if id, ok := s.Settings.DefaultAccounts[kind.Name()]; ok {
		if a, ok := s.Account(id); ok && kind.holds(a) {
			return a, true
		}
	}
	accts := s.MacAccounts(kind)
	if len(accts) == 0 {
		return Account{}, false
	}
	return accts[0], true
}

const DefaultAccountKeyPrefix = "default_account."

func DefaultAccountKey(kind AgentKind) string { return DefaultAccountKeyPrefix + kind.Name() }

const AccountNameKeyPrefix = "account_name."

const MacAccountKeyPrefix = "mac_account."

func SameAccountName(a, b string) bool { return sameAccountName(a, b) }

func (s *State) AccountAgentTypes() []AgentKind {
	out := []AgentKind{AgentClaude, AgentCodex}
	for _, t := range s.Settings.AgentTypes {
		switch {
		case t.Provider != "":
		case BuiltInAgentWord(t.Command):
			out = append(out, AgentKind(OwnTypeKey(t.Command)))
		default:
			out = append(out, AgentKind(t.Command))
		}
	}
	return out
}

func (s *State) SpaceAccount(spaceID ID, kind AgentKind) (Account, AccountSource, bool) {
	sp, ok := s.Space(spaceID)
	if !ok {
		return Account{}, AccountFromDefault, false
	}
	if sp.Account != "" {
		if a, ok := s.AccountNamed(spaceID, kind, sp.Account); ok {
			src := AccountFromSpaceProject
			if sp.AccountMine {
				src = AccountFromSpaceMine
			}
			return a, src, true
		}
		return Account{}, AccountFromDefault, false
	}
	for _, a := range sp.Accounts {
		if kind.holds(a) {
			return a, AccountFromSpaceProject, true
		}
	}
	return Account{}, AccountFromDefault, false
}

func (s *State) RemEnvKeyAccounts() []Account {
	var out []Account
	for _, a := range s.Settings.Accounts {
		if a.Project() || !remEnvKeyAgent(a.Agent) {
			continue
		}
		if a.Kind == AccountAPIKey || a.Kind == AccountGateway || a.Kind == AccountPlan && a.Agent.Name() == AgentCodex.Name() {
			out = append(out, a)
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for _, a := range sp.Accounts {
			if remEnvKeyAgent(a.Agent) && (a.Kind == AccountAPIKey || a.Kind == AccountGateway) {
				out = append(out, a)
			}
		}
	}
	return out
}

func (s *State) AccountAgentsDisplay(acc Account) string {
	names := acc.Agent.Display()
	if acc.Kind != AccountPlan && slices.ContainsFunc(s.AgentsFound, func(f FoundAgent) bool { return f.Word == string(AgentOpencode) }) {
		names += " and " + AgentOpencode.Display()
	}
	return names
}

func remEnvKeyAgent(k AgentKind) bool {
	return k.Name() == AgentClaude.Name() || k.Name() == AgentCodex.Name()
}

func (s *State) AccountFor(paneID ID, kind AgentKind) (Account, AccountSource, bool) {
	if p := s.spacePane(paneID); p != nil && p.AccountPick != "" {
		if a, ok := s.Account(p.AccountPick); ok && kind.holds(a) {
			return a, AccountFromTab, true
		}
	}
	return s.SpaceAccountFor(paneID, kind)
}

func (s *State) StartsOn(paneID ID, kind AgentKind, resume bool) (Account, bool) {
	acc, src, ok := s.AccountFor(paneID, kind)
	if p := s.spacePane(paneID); p != nil && resume && p.AccountRan != "" && src == AccountFromDefault {
		if ran, known := s.Account(p.AccountRan); known && ran.Agent.Name() == kind.Name() {
			acc, ok = ran, true
		}
	}
	return acc, ok
}

func (s *State) SpaceAccountFor(paneID ID, kind AgentKind) (Account, AccountSource, bool) {
	if sp, _, _, p := s.PanePlace(paneID); sp != nil && p != nil {
		if a, src, ok := s.SpaceAccount(sp.ID, kind); ok {
			return a, src, true
		}
	}
	a, ok := s.DefaultAccount(kind)
	return a, AccountFromDefault, ok
}

func (s *State) TabOnlyAccount(paneID ID) bool {
	p := s.pane(paneID)
	ag := s.agentByPane(paneID)
	if p == nil || ag == nil || p.AccountPick == "" {
		return false
	}
	want, _, ok := s.SpaceAccountFor(paneID, AgentKindOfName(ag.Name))
	return !ok || want.ID != p.AccountPick
}

func (s *State) pickFor(p *Pane, to ID) ID {
	ag := s.agentByPane(p.ID)
	if ag == nil {
		return to
	}
	if want, _, ok := s.SpaceAccountFor(p.ID, AgentKindOfName(ag.Name)); ok && want.ID == to {
		return ""
	}
	return to
}

func (s *State) restartPickFor(p *Pane, to ID) ID {
	pick := s.pickFor(p, to)
	ag := s.agentByPane(p.ID)
	if pick != "" || ag == nil {
		return pick
	}
	if _, src, ok := s.SpaceAccountFor(p.ID, AgentKindOfName(ag.Name)); ok && src == AccountFromDefault {
		return to
	}
	return pick
}

type AddAccount struct{ Account Account }

type UpdateAccount struct{ Account Account }

type RemoveAccount struct{ ID ID }

type RestoreAccount struct {
	Account Account
	Index   int
}

type SetDefaultAccount struct {
	Agent AgentKind
	ID    ID
	From  ChoiceFrom
}

type ChoiceFrom int

const (
	ChoiceFromOther ChoiceFrom = iota
	ChoiceFromUsagePopup
	ChoiceFromMoveThem
	ChoiceFromSearch
	ChoiceFromSettings
	ChoiceFromBalloon
	ChoiceFromTool
)

type SetPaneAccount struct {
	PaneID   ID
	ID       ID
	Provider Provider
}

type SetPaneAccountRan struct {
	PaneID ID
	ID     ID
	Resume bool
}

type SetSpaceAccount struct {
	SpaceID  ID
	Name     string
	Mine     bool
	FromFile bool
	Project  bool
}

type SetSpaceAccounts struct {
	SpaceID  ID
	Accounts []Account
}

type SeeTeamAccount struct {
	SpaceID ID
	Name    string
	Text    string
}

type SetAgentTypes struct{ Types []AgentType }

type MarkAccountsMigrated struct{}

type AccountsChanged struct{}

type SpaceAccountChanged struct {
	SpaceID ID
	Name    string
	Project bool
}

type PaneAccountChanged struct{ PaneID ID }

type PaneKeyMoved struct{ PaneID ID }

func (AddAccount) isCommand()           {}
func (UpdateAccount) isCommand()        {}
func (RemoveAccount) isCommand()        {}
func (RestoreAccount) isCommand()       {}
func (SetDefaultAccount) isCommand()    {}
func (SetPaneAccount) isCommand()       {}
func (SetPaneAccountRan) isCommand()    {}
func (SetSpaceAccount) isCommand()      {}
func (SetSpaceAccounts) isCommand()     {}
func (SeeTeamAccount) isCommand()       {}
func (SetAgentTypes) isCommand()        {}
func (MarkAccountsMigrated) isCommand() {}

func (AccountsChanged) isEvent()     {}
func (SpaceAccountChanged) isEvent() {}
func (PaneAccountChanged) isEvent()  {}
func (AgentMovedToAccount) isEvent() {}
func (PaneKeyMoved) isEvent()        {}

const (
	AccountNotice  = "account"
	AccountUndoFor = 10 * time.Second
)

func (s *State) ValidateAccount(a Account) error {
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		return ValidationError{"an account needs a name"}
	}
	if a.Agent == "" {
		return ValidationError{"an account belongs to an agent type"}
	}
	if !slices.Contains(AccountKinds, a.Kind) {
		return ValidationError{fmt.Sprintf("unknown account kind %q", a.Kind)}
	}
	if !slices.Contains(AccountWays, a.Way) {
		return ValidationError{fmt.Sprintf("unknown way to a key %q", a.Way)}
	}
	switch a.Handover {
	case HandoverAsked, HandoverVariable:
	default:
		return ValidationError{fmt.Sprintf("unknown hand-over %q", a.Handover)}
	}
	if a.Keep < KeepUntilQuit {
		return ValidationError{"a key is kept for a number of minutes"}
	}
	switch a.Way {
	case WayTerminal:
		if !HasTerminalSignIn(a.Agent) {
			return ValidationError{s.AgentTypeName(a.Agent) + " has no sign-in of its own on this Mac"}
		}
	case WayEnv:
		if !variableName(a.Value) {
			return ValidationError{"the variable's name is letters, digits and _, not starting with a digit"}
		}
	case WayScript:
		if strings.TrimSpace(a.Value) == "" {
			return ValidationError{"the script is empty"}
		}
	case WayFile:
		v := strings.TrimSpace(a.Value)
		if !strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "~/") {
			return ValidationError{"the file's path starts with / or ~/"}
		}
	}
	if a.Kind == AccountGateway {
		if why := GatewayURLProblem(a.Gateway.URL); why != "" {
			return ValidationError{why}
		}
		if err := checkGatewayModels(a.Gateway); err != nil {
			return err
		}
	}
	if a.KeyVar != "" && !variableName(a.KeyVar) {
		return ValidationError{"the key's variable name is letters, digits and _"}
	}
	for _, kv := range a.Gets {
		if !variableName(kv.Key) {
			return ValidationError{fmt.Sprintf("%q is not a variable name", kv.Key)}
		}
		if EnvClassOf(kv.Key) == EnvBentoSets {
			return ValidationError{"Bento sets " + kv.Key + " for the agent itself: agents never get this one"}
		}
	}
	for _, other := range s.MacAccounts(a.Agent) {
		if other.ID != a.ID && sameAccountName(other.Name, a.Name) {
			return ValidationError{"there is already an account named " + other.Name}
		}
	}
	return nil
}

func (s *State) ValidateSpaceAccount(spaceID ID, a Account, was string) error {
	sp, ok := s.Space(spaceID)
	if !ok {
		return NotFoundError{"space", spaceID}
	}
	if a.SignsInItself() && len(a.Sources) > 0 {
		a.Way = WayScript
	}
	if err := a.TokenWayRefused(); err != nil {
		return err
	}
	switch {
	case a.SignsInItself():
	case a.Way == WayBrowser:
		return ValidationError{"A space's files say how to get a key, never the key: a sign-in stays in This Mac's Keychain."}
	case a.Way == WayPaste:
		return ValidationError{"A space's files say how to get a key, never the key: a token stays in This Mac's Keychain."}
	}
	if len(a.Sources) > 0 {
		for _, src := range a.Sources {
			if strings.TrimSpace(src.Value) == "" {
				return ValidationError{"each place to try says where: a command, a variable or a file"}
			}
		}
		a.Way, a.Value = WayScript, a.Sources[0].Value
	}
	mac := *s
	mac.Settings.Accounts = nil
	a.ID = ""
	if err := mac.ValidateAccount(a); err != nil {
		return err
	}
	for _, other := range sp.Accounts {
		if other.Agent.Name() == a.Agent.Name() && sameAccountName(other.Name, a.Name) && !sameAccountName(other.Name, was) {
			return ValidationError{other.Name + " is the name of another account of " + sp.Name + " already: a name tells accounts apart, and its files pick one by it."}
		}
	}
	return nil
}

func variableName(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func (a *applier) applyAccounts(cmd Command) error {
	st := &a.s.Settings
	switch c := cmd.(type) {
	case AddAccount:
		acc := c.Account
		acc.Name = strings.TrimSpace(acc.Name)
		acc.SpaceID = ""
		if acc.Way == WayTerminal {
			return ValidationError{"the terminal's sign-in is there already"}
		}
		if err := acc.TokenWayRefused(); err != nil {
			return err
		}
		if err := a.s.ValidateAccount(acc); err != nil {
			return err
		}
		acc.ID = a.s.newID("acct")
		st.Accounts = append(st.Accounts, acc)
		a.emit(AccountsChanged{})
		return nil
	case UpdateAccount:
		acc := c.Account
		acc.Name = strings.TrimSpace(acc.Name)
		if acc.Project() {
			return ValidationError{"a project's account is changed in its space.yml"}
		}
		isTerminal := acc.ID == TerminalAccountID(acc.Agent)
		if isTerminal {
			acc.Way, acc.Kind, acc.Value = WayTerminal, AccountPlan, ""
		}
		if err := a.s.ValidateAccount(acc); err != nil {
			return err
		}
		if was, ok := a.s.Account(acc.ID); ok {
			acc.SignedInAs, acc.SignInFolders = was.SignedInAs, was.SignInFolders
			if was.Kind != acc.Kind || was.Way != acc.Way {
				if err := acc.TokenWayRefused(); err != nil {
					return err
				}
			}
		}
		i := slices.IndexFunc(st.Accounts, func(x Account) bool { return x.ID == acc.ID })
		switch {
		case i >= 0:
			st.Accounts[i] = acc
		case isTerminal:
			st.Accounts = append(st.Accounts, acc)
		default:
			return NotFoundError{"account", acc.ID}
		}
		a.refusedKeyChanged(acc.ID)
		a.emit(AccountsChanged{})
		return nil
	case RemoveAccount:
		i := slices.IndexFunc(st.Accounts, func(x Account) bool { return x.ID == c.ID })
		if i < 0 || st.Accounts[i].Way == WayTerminal {
			if _, ok := a.s.Account(c.ID); ok {
				return ValidationError{"this account can't be removed"}
			}
			return NotFoundError{"account", c.ID}
		}
		gone := st.Accounts[i]
		st.Accounts = slices.Delete(st.Accounts, i, i+1)
		for k, id := range st.DefaultAccounts {
			if id == c.ID {
				delete(st.DefaultAccounts, k)
			}
		}
		a.emit(AccountsChanged{})
		if a.s.SignIn == c.ID {
			if err := a.apply(CloseSignIn{}); err != nil {
				return err
			}
		}
		return a.apply(AddNotice{Notice: Notice{
			Title: "Removed " + gone.Name, Info: true, Kind: AccountNotice,
			Until:   a.now.Add(AccountUndoFor),
			Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreAccount{Account: gone, Index: i}}},
		}})
	case RestoreAccount:
		if _, ok := a.s.storedAccount(c.Account.ID); ok {
			return nil
		}
		i := min(max(c.Index, 0), len(st.Accounts))
		st.Accounts = slices.Insert(st.Accounts, i, c.Account)
		a.emit(AccountsChanged{})
		return nil
	case SetDefaultAccount:
		acc, ok := a.s.Account(c.ID)
		if !ok {
			return NotFoundError{"account", c.ID}
		}
		if acc.Project() {
			return ValidationError{"a project's account is for its space only"}
		}
		if acc.Agent.Name() != c.Agent.Name() {
			return ValidationError{acc.Name + " is an account of " + a.s.AgentTypeName(acc.Agent)}
		}
		if st.DefaultAccounts == nil {
			st.DefaultAccounts = map[string]ID{}
		}
		if acc.ID == TerminalAccountID(c.Agent) {
			delete(st.DefaultAccounts, c.Agent.Name())
		} else {
			st.DefaultAccounts[c.Agent.Name()] = acc.ID
		}
		a.emit(AccountsChanged{})
		return nil
	case SetProviderDefault:
		return a.setProviderDefault(c)
	case SetPaneAccount:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if a.s.OpencodePane(c.PaneID) {
			return a.setProviderPick(p, c)
		}
		if c.ID != "" {
			if _, ok := a.s.Account(c.ID); !ok {
				return NotFoundError{"account", c.ID}
			}
		}
		if p.AccountPick == c.ID {
			return nil
		}
		p.AccountPick = c.ID
		a.emit(PaneAccountChanged{PaneID: c.PaneID})
		return nil
	case SetPaneAccountRan:
		if p := a.s.pane(c.PaneID); p != nil {
			if c.Resume && p.AccountRan != "" && p.AccountRan != c.ID {
				p.AccountFrom = p.AccountRan
			}
			p.AccountRan = c.ID
			p.MovedAtOnce = false
		}
		return nil
	case SetSpaceAccount:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		name := strings.TrimSpace(c.Name)
		if sp.Account == name && sp.AccountMine == c.Mine {
			return nil
		}
		sp.Account, sp.AccountMine = name, c.Mine
		if !c.FromFile {
			a.emit(SpaceAccountChanged{SpaceID: sp.ID, Name: name, Project: c.Project})
		}
		return nil
	case SetSpaceAccounts:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		accts := slices.Clone(c.Accounts)
		for i := range accts {
			accts[i].SpaceID = sp.ID
			if accts[i].ID == "" {
				accts[i].ID = ID("space-" + string(sp.ID) + "-" + strings.ToLower(accts[i].Name))
			}
		}
		sp.Accounts = accts
		return nil
	case SeeTeamAccount:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Text == "" {
			delete(sp.AccountsSeen, c.Name)
			if len(sp.AccountsSeen) == 0 {
				sp.AccountsSeen = nil
			}
			return nil
		}
		if sp.AccountsSeen == nil {
			sp.AccountsSeen = map[string]string{}
		}
		sp.AccountsSeen[c.Name] = c.Text
		return nil
	case MarkAccountsMigrated:
		st.AccountsMigrated = true
		return nil
	case SetAgentTypes:
		seen := map[string]bool{}
		for _, t := range c.Types {
			if t.Provider != "" && !t.Provider.BuiltIn() {
				return ValidationError{"a wrapper must use Claude Code, Codex or OpenCode as its provider"}
			}
			cmd := strings.TrimSpace(t.Command)
			if cmd == "" || strings.ContainsAny(cmd, " \t/") {
				return ValidationError{"an agent type is told by one word of its command"}
			}
			if cmd == string(AgentClaude) || cmd == string(AgentCodex) {
				return ValidationError{cmd + " is built in"}
			}
			if seen[cmd] {
				return ValidationError{cmd + " is listed twice"}
			}
			seen[cmd] = true
		}
		st.AgentTypes = slices.Clone(c.Types)
		a.emit(AccountsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func LegacySignIn(sb Sandbox, spaceName string) (Account, bool) {
	for _, sec := range sb.Secrets {
		if sec.Group != SecretSignIn && sec.Name != "CLAUDE_CODE_OAUTH_TOKEN" {
			continue
		}
		if len(sec.Sources) == 0 {
			continue
		}
		acc := Account{Name: spaceName, Agent: AgentClaude, Kind: AccountPlan, Way: WayScript, Sources: slices.Clone(sec.Sources)}
		if len(sec.Sources) == 1 {
			acc.Sources = nil
			switch src := sec.Sources[0]; src.Kind {
			case SourceEnv:
				acc.Way, acc.Value = WayEnv, src.Value
			case SourceFile:
				acc.Way, acc.Value = WayFile, src.Value
			case SourceKeychain:
				acc.Sources = []SecretSource{src}
			default:
				acc.Value = src.Value
			}
		}
		if sec.Name != "CLAUDE_CODE_OAUTH_TOKEN" {
			acc.KeyVar = sec.Name
		}
		acc.FromSecret = sec.Name
		return acc, true
	}
	return Account{}, false
}

func checkGatewayModels(g Gateway) error {
	names := []string{g.Model}
	for _, s := range g.ClaudeSlots() {
		names = append(names, s.Model)
	}
	seen := map[string]bool{}
	for _, m := range g.Models {
		if m.ID == "" {
			return ValidationError{"a model of the list has no name"}
		}
		if seen[m.ID] {
			return ValidationError{m.ID + " is in the list twice"}
		}
		seen[m.ID] = true
		names = append(names, m.ID)
	}
	for _, n := range names {
		if err := CheckModel(strings.TrimPrefix(n, "~")); err != nil {
			return ValidationError{err.Error()}
		}
	}
	return nil
}

func GatewayURLProblem(u string) string {
	u = strings.TrimSpace(u)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return "a gateway's address starts with https://"
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return "a gateway's address is https:// and a host"
	}
	if p.User != nil {
		return "a gateway's address has no name or password before its host (" + p.Host + ")"
	}
	return ""
}

func (a Account) AgentGets() []KeyValue { return AgentVars(a.Gets) }
