package core

import (
	"slices"
	"strings"
)

type Provider string

const (
	ProviderAnthropic Provider = "anthropic"
	ProviderOpenAI    Provider = "openai"
)

var Providers = []Provider{ProviderAnthropic, ProviderOpenAI}

func (p Provider) Display() string {
	switch p {
	case ProviderAnthropic:
		return "Anthropic"
	case ProviderOpenAI:
		return "OpenAI"
	}
	return string(p)
}

func (p Provider) Agent() AgentKind {
	switch p {
	case ProviderAnthropic:
		return AgentClaude
	case ProviderOpenAI:
		return AgentCodex
	}
	return ""
}

func ProviderOf(model string) Provider {
	for _, p := range Providers {
		if len(model) > len(p) && model[:len(p)] == string(p) && model[len(p)] == '/' {
			return p
		}
	}
	return ""
}

func (a Account) Provider() Provider {
	if a.Kind != AccountAPIKey && a.Kind != AccountGateway {
		return ""
	}
	switch a.Agent.Name() {
	case string(AgentClaude):
		return ProviderAnthropic
	case string(AgentCodex):
		return ProviderOpenAI
	}
	return ""
}

const OpencodeOwnSignIn ID = "terminal-opencode"

const OpencodeGoProvider = "opencode-go"

func OnOpencodeGo(model string) bool { return strings.HasPrefix(model, OpencodeGoProvider+"/") }

func (s *State) OpencodeGoInUse() bool {
	for _, ag := range s.Agents {
		if AgentKindOfName(ag.Name) == AgentOpencode && OnOpencodeGo(ag.Model) {
			return true
		}
	}
	return false
}

func OpencodeGoAccount() Account {
	return Account{ID: OpencodeOwnSignIn, Name: "OpenCode Go", Agent: AgentOpencode, Kind: AccountPlan, Way: WayTerminal}
}

func OwnSignInRow() Account {
	a := OpencodeGoAccount()
	a.Name = OpencodeOwnSignInName
	return a
}

func (s *State) ProviderDefaultKeys() map[ID][]string {
	out := map[ID][]string{}
	for _, p := range Providers {
		id := OpencodeOwnSignIn
		if a, ok := s.DefaultProviderAccount(p); ok {
			id = a.ID
		}
		out[id] = append(out[id], DefaultProviderAccountKey(p))
	}
	return out
}

func (s *State) ProviderAccounts(p Provider) []Account {
	var out []Account
	for _, a := range s.MacAccounts(p.Agent()) {
		if a.Provider() == p {
			out = append(out, a)
		}
	}
	return out
}

func ProviderDefaultKey(p Provider) string { return AgentOpencode.Name() + "/" + string(p) }

func (s *State) DefaultProviderAccount(p Provider) (Account, bool) {
	if id, ok := s.Settings.DefaultAccounts[ProviderDefaultKey(p)]; ok {
		if id == OpencodeOwnSignIn {
			return Account{}, false
		}
		if a, ok := s.Account(id); ok && a.Provider() == p {
			return a, true
		}
	}
	accts := s.ProviderAccounts(p)
	if len(accts) == 0 {
		return Account{}, false
	}
	return accts[0], true
}

func (s *State) OwnSignInDefault(p Provider) bool {
	return s.Settings.DefaultAccounts[ProviderDefaultKey(p)] == OpencodeOwnSignIn
}

func (s *State) ProviderAccountFor(paneID ID, p Provider) (Account, AccountSource, bool) {
	sp, _, pane, ok := s.Pane(paneID)
	sandboxed := ok && s.OpencodeBoxed(paneID)
	if ok {
		if id := pane.ProviderPicks[p]; id != "" {
			if id == OpencodeOwnSignIn && !sandboxed {
				return Account{}, AccountFromTab, false
			}
			if a, ok := s.Account(id); ok && a.Provider() == p {
				return a, AccountFromTab, true
			}
		}
		if a, src, ok := s.SpaceAccount(sp.ID, p.Agent()); ok && a.Provider() == p {
			return a, src, true
		}
	}
	a, ok := s.DefaultProviderAccount(p)
	if !ok && sandboxed {
		if accts := s.ProviderAccounts(p); len(accts) > 0 {
			return accts[0], AccountFromDefault, true
		}
	}
	return a, AccountFromDefault, ok
}

const OwnSignInSandboxed = "OpenCode's own sign-in is for the Mac only: in a sandbox, OpenCode runs on bento's accounts"

type SetProviderDefault struct {
	Provider Provider
	ID       ID
}

func (SetProviderDefault) isCommand() {}

func (a *applier) setProviderDefault(c SetProviderDefault) error {
	if c.Provider.Agent() == "" {
		return ValidationError{"no provider " + string(c.Provider) + ": anthropic or openai"}
	}
	st := &a.s.Settings
	key := ProviderDefaultKey(c.Provider)
	switch c.ID {
	case "":
		if _, ok := st.DefaultAccounts[key]; !ok {
			return nil
		}
		delete(st.DefaultAccounts, key)
	case OpencodeOwnSignIn:
		if st.DefaultAccounts == nil {
			st.DefaultAccounts = map[string]ID{}
		}
		st.DefaultAccounts[key] = c.ID
	default:
		acc, ok := a.s.Account(c.ID)
		if !ok {
			return NotFoundError{"account", c.ID}
		}
		if acc.Project() {
			return ValidationError{"a project's account is for its space only"}
		}
		if acc.Provider() != c.Provider {
			return ValidationError{acc.Name + " isn't an API key or a gateway of " + c.Provider.Display() + ": OpenCode can't run its models on it"}
		}
		if st.DefaultAccounts == nil {
			st.DefaultAccounts = map[string]ID{}
		}
		st.DefaultAccounts[key] = c.ID
	}
	a.emit(AccountsChanged{})
	return nil
}

func (a *applier) setProviderPick(p *Pane, c SetPaneAccount) error {
	prov := c.Provider
	if c.ID != "" && c.ID != OpencodeOwnSignIn {
		acc, ok := a.s.Account(c.ID)
		if !ok {
			return NotFoundError{"account", c.ID}
		}
		if acc.Provider() == "" {
			return ValidationError{acc.Name + " can't run OpenCode's models: only API keys and gateways of Anthropic and OpenAI can"}
		}
		prov = acc.Provider()
	}
	if prov.Agent() == "" {
		return ValidationError{"which provider's models: anthropic or openai"}
	}
	if c.ID == OpencodeOwnSignIn && a.s.RunsSandboxed(p.ID) {
		return ValidationError{OwnSignInSandboxed}
	}
	id := c.ID
	if id != "" {
		was := p.ProviderPicks[prov]
		delete(p.ProviderPicks, prov)
		got, _, ok := a.s.ProviderAccountFor(p.ID, prov)
		if (ok && got.ID == id) || (!ok && id == OpencodeOwnSignIn) {
			id = ""
		}
		if was != "" {
			p.ProviderPicks[prov] = was
		}
	}
	if p.ProviderPicks[prov] == id {
		return nil
	}
	if id == "" {
		delete(p.ProviderPicks, prov)
	} else {
		if p.ProviderPicks == nil {
			p.ProviderPicks = map[Provider]ID{}
		}
		p.ProviderPicks[prov] = id
	}
	a.emit(PaneAccountChanged{PaneID: p.ID})
	a.emit(PaneKeyMoved{PaneID: p.ID})
	return nil
}

func (s *State) OpencodePane(paneID ID) bool {
	if ag := s.agentByPane(paneID); ag != nil {
		return AgentKindOfName(ag.Name) == AgentOpencode
	}
	return false
}

const OpencodeOwnSignInName = "OpenCode's own sign-in"

func DefaultProviderAccountKey(p Provider) string {
	return DefaultAccountKeyPrefix + AgentOpencode.Name() + "." + string(p)
}

func (s *State) opencodePaneAccount(paneID ID, p Pane) (Account, bool) {
	if ag, ok := s.AgentForPane(paneID); ok && ag.Model != "" {
		prov := ProviderOf(ag.Model)
		if prov == "" {
			return Account{}, false
		}
		a, _, ok := s.ProviderAccountFor(paneID, prov)
		return a, ok
	}
	if p.AccountRan != "" {
		if a, ok := s.Account(p.AccountRan); ok {
			return a, true
		}
	}
	return Account{}, false
}

func (s *State) SwitchProviderAccounts(paneID ID, p Provider) []Account {
	out := s.ProviderAccounts(p)
	if sp, _, _, ok := s.Pane(paneID); ok {
		for _, a := range sp.Accounts {
			if a.Provider() == p {
				out = append(out, a)
			}
		}
	}
	return out
}

func (s *State) ProviderAccountOnRemEnv(spaceID ID, p Provider) (Account, bool) {
	if a, _, ok := s.SpaceAccount(spaceID, p.Agent()); ok && a.Provider() == p {
		return a, true
	}
	if a, ok := s.DefaultProviderAccount(p); ok {
		return a, true
	}
	if accts := s.ProviderAccounts(p); len(accts) > 0 {
		return accts[0], true
	}
	return Account{}, false
}

func (s *State) CanMoveAccount(paneID ID) bool {
	if !s.OpencodePane(paneID) {
		return len(s.SwitchAccounts(paneID)) >= 2
	}
	if _, _, _, ok := s.Pane(paneID); !ok {
		return false
	}
	own := !s.OpencodeBoxed(paneID)
	for _, p := range Providers {
		n := len(s.SwitchProviderAccounts(paneID, p))
		if own {
			n++
		}
		if n >= 2 {
			return true
		}
	}
	return false
}

type OpencodeReach struct {
	Runs      bool
	SignIn    bool
	Why       string
	SignInCmd Command
	HandOver  bool
	Account   ID
	Nothing   bool
}

func (s *State) PaneReachOnRemEnv(paneID ID, h RemEnv, model string, keyed []string) OpencodeReach {
	provider, _, _ := strings.Cut(model, "/")
	r := s.OpencodeReachAt(provider, h.ID, true, keyed)
	if p := Provider(provider); p.Agent() != "" {
		acc, _, ok := s.ProviderAccountFor(paneID, p)
		switch {
		case ok && RemEnvProviderWhy(h, acc, true) == "":
			r = OpencodeReach{Runs: true}
		case ok && (acc.Kind == AccountAPIKey || acc.Kind == AccountGateway):
			r = OpencodeReach{HandOver: true, Account: acc.ID, Why: RemEnvProviderWhy(h, acc, true)}
		case ok:
			r = OpencodeReach{Why: RemEnvProviderWhy(h, acc, true)}
		case s.Settings.OpencodeSignInBoxed && slices.Contains(keyed, provider):
			r = OpencodeReach{Runs: true}
		default:
			r = OpencodeReach{Why: "no account of bento's is for " + p.Display() + " (Settings › Accounts)"}
		}
	}
	r.Nothing = !r.Runs && !s.opencodeRunsAnyOn(paneID, h, keyed)
	return r
}

func (s *State) opencodeRunsAnyOn(paneID ID, h RemEnv, keyed []string) bool {
	if h.OpencodeSignIn != "" {
		return true
	}
	for _, p := range Providers {
		acc, _, ok := s.ProviderAccountFor(paneID, p)
		if ok && RemEnvProviderWhy(h, acc, true) == "" {
			return true
		}
		if !ok && s.Settings.OpencodeSignInBoxed && slices.Contains(keyed, string(p)) {
			return true
		}
	}
	return false
}

func (s *State) OpencodeReachAt(provider string, remEnv ID, sandboxed bool, keyed []string) OpencodeReach {
	p := Provider(provider)
	account := slices.Contains(OpencodeAccountProviders, provider)
	if remEnv != "" {
		h, ok := s.RemEnv(remEnv)
		switch {
		case !ok:
			return OpencodeReach{Why: "its remote environment was removed from bento"}
		case p.Agent() != "":
			if len(s.ProviderAccounts(p)) > 0 || s.Settings.OpencodeSignInBoxed && slices.Contains(keyed, provider) {
				return OpencodeReach{Runs: true}
			}
			return OpencodeReach{Why: "no account of bento's is for " + p.Display() + " (Settings › Accounts)"}
		case account && h.OpencodeSignIn != "":
			return OpencodeReach{Runs: true}
		case account:
			return OpencodeReach{SignIn: true, Why: "OpenCode isn't signed in on " + h.Name, SignInCmd: SignInRemEnvOpencode{ID: remEnv}}
		}
		return OpencodeReach{Why: "its sign-in is this Mac's OpenCode's and stays on this Mac"}
	}
	switch {
	case !sandboxed:
		return OpencodeReach{Runs: true}
	case p.Agent() != "":
		if len(s.ProviderAccounts(p)) > 0 {
			return OpencodeReach{Runs: true}
		}
		return OpencodeReach{Why: "no account of bento's is for " + p.Display() + " (Settings › Accounts)"}
	case account:
		return OpencodeReach{Runs: true}
	case provider == "ollama":
		return OpencodeReach{Why: "Ollama runs on this Mac alone"}
	case !slices.Contains(keyed, provider):
		return OpencodeReach{Why: "its sign-in is this Mac's OpenCode's, in the browser: it isn't copied into a sandbox"}
	case !s.Settings.OpencodeSignInBoxed:
		return OpencodeReach{Why: "this Mac's OpenCode key of it goes into sandboxes only with Settings › Accounts › OpenCode's In sandboxes and on remote environments"}
	}
	return OpencodeReach{Runs: true}
}

func (s *State) OpencodeModelReach(model string, remEnv ID, sandboxed bool, keyed []string) OpencodeReach {
	provider, _, _ := strings.Cut(model, "/")
	return s.OpencodeReachAt(provider, remEnv, sandboxed, keyed)
}

func KeyedProviders(conns []ProviderConnection) []string {
	var out []string
	for _, c := range conns {
		if c.Key && !c.Env && c.Provider != "" {
			out = append(out, c.Provider)
		}
	}
	return out
}

var OpencodeAccountProviders = []string{"opencode", "opencode-go"}

type ProviderConnection struct {
	ID       string
	Name     string
	How      string
	Env      bool
	Provider string
	Key      bool
}

const ConnectedThroughBento = "through bento"
