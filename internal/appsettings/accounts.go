package appsettings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

const (
	pageAccounts      = "Accounts"
	defaultAccountKey = core.DefaultAccountKeyPrefix + "*"
	accountNameKey    = core.AccountNameKeyPrefix + "*"
	offerKey          = "new_tab.offer.*"
)

var accountWrites = []core.Command{core.SwitchNewAgents{}}

func accountRows() []Row {
	return []Row{newSpaceAgentRow(), defaultAccountRow(), accountNameRow(), macAccountRow(), offerRow(), opencodeSignInBoxedRow()}
}

func opencodeSignInBoxedRow() Row {
	r := switchRow("opencode.sign_in_in_sandboxes", pageAccounts, "Use in sandboxes and on remote environments",
		"Every OpenCode tab started in a sandbox (Docker or the Mac's) or on a remote environment, in every space, gets a copy of the sign-ins OpenCode keeps on this Mac (/login in its screen: OpenCode Go and Zen, GitHub Copilot…), kept in that sandbox's or host's own OpenCode data, until you turn this off and remove them there. Anthropic's and OpenAI's models still run on bento's accounts there. Off, OpenCode there has only bento's accounts and what was signed in there itself.",
		NewTabs, onLooser,
		func(st core.Settings) bool { return st.OpencodeSignInBoxed },
		func(_ *core.State, on bool) core.Command { return core.SetOpencodeSignInBoxed{On: on} })
	r.AlwaysAsks = true
	return r
}

const macAccountKey = core.MacAccountKeyPrefix + "*"

func macAccountRow() Row {
	return Row{Key: macAccountKey, Page: pageAccounts, Label: "Account of This Mac",
		Help: "One of This Mac's accounts as a whole (mac_account.<name>): {for: claude | codex | your agent's command, kind: plan | api-key | gateway, key: {script | env | file: …, keep: minutes | until-quit}, gateway: {url, fable, opus, sonnet, haiku, model, models: [name | {model, context}]}} (a slot may be {model, context} too; fable to haiku are what Claude Code sends for each, models more of the gateway's, offered in /model and bento's Model menu, context their window), as a space's accounts: entry is written. A new name adds an account, an existing one changes it; its agents get it at their next request. A pasted token, a browser sign-in or a Claude plan (it names no key: it signs in with claude) is never a value: the user adds those in Settings › Accounts › Add Account….",
		Type: Text, Effect: NewAgents, change: macAccountDirection, AlwaysAsks: true,
		get: func(s *core.State, key string) string {
			a, ok := macAccountNamed(s, name(macAccountKey, key), "")
			if !ok || !fileWay(a.Way) {
				return ""
			}
			return spacefile.AccountText(a)
		},
		set: func(s *core.State, key, v string) (core.Command, error) {
			n := strings.TrimSpace(name(macAccountKey, key))
			if refusesKey(v) {
				return nil, errors.New("a token or a sign-in is the user's, by hand: Settings › Accounts › Add Account…")
			}
			a, err := spacefile.ParseAccount(n, v)
			if err != nil {
				return nil, err
			}
			if a.SignsInItself() && a.Way == core.WayBrowser {
				return nil, errors.New("a Claude plan signs in with claude: the user adds it in Settings › Accounts › Add Account…")
			}
			was, ok := macAccountNamed(s, n, a.Agent)
			if ok && was.Way == core.WayTerminal {
				if a.Way != core.WayTerminal || a.Kind != core.AccountPlan {
					return nil, errors.New(was.Name + " is This Mac's sign-in: it has no kind or way to change")
				}
				was.Keep, was.Handover = a.Keep, a.Handover
				return core.UpdateAccount{Account: was}, nil
			}
			if !ok {
				if err := a.TokenWayRefused(); err != nil {
					return nil, err
				}
				if err := s.ValidateAccount(a); err != nil {
					return nil, err
				}
				return core.AddAccount{Account: a}, nil
			}
			if err := a.TokenWayRefused(); err != nil && (was.Kind != a.Kind || was.Way != a.Way) {
				return nil, err
			}
			a.ID, a.Name = was.ID, was.Name
			if err := s.ValidateAccount(a); err != nil {
				return nil, err
			}
			return core.UpdateAccount{Account: a}, nil
		},
		each: func(s *core.State) map[string]string {
			out := map[string]string{}
			for _, kind := range s.AccountAgentTypes() {
				for _, a := range s.MacAccounts(kind) {
					if fileWay(a.Way) {
						out[core.MacAccountKeyPrefix+a.Name] = spacefile.AccountText(a)
					}
				}
			}
			return out
		},
		words: macAccountWords,
	}
}

func macAccountNamed(s *core.State, n string, kind core.AgentKind) (core.Account, bool) {
	for _, k := range s.AccountAgentTypes() {
		if kind != "" && k.Name() != kind.Name() {
			continue
		}
		for _, a := range s.MacAccounts(k) {
			if core.SameAccountName(a.Name, n) {
				return a, true
			}
		}
	}
	return core.Account{}, false
}

func fileWay(w core.AccountWay) bool {
	return w == core.WayScript || w == core.WayEnv || w == core.WayFile || w == core.WayTerminal
}

func macAccountLets(key, new string) Lets {
	n := name(macAccountKey, key)
	a, err := spacefile.ParseAccount(n, new)
	if err != nil {
		return Lets{}
	}
	when := "when an agent on " + n + " needs its key"
	switch a.Way {
	case core.WayScript:
		return say("bento", "runs "+firstLine(a.Value)+" on your Mac, as you, in your login shell, "+when, "no agent sees what it prints")
	case core.WayEnv:
		return say("bento", "reads $"+a.Value+" from your login shell "+when, "no agent sees it")
	case core.WayFile:
		return say("bento", "reads the file "+a.Value+" "+when, "no agent sees it")
	}
	return Lets{}
}

func refusesKey(v string) bool {
	for _, w := range []string{"token:", "paste:", "browser:", "sk-ant-", "sk-or-"} {
		if strings.Contains(v, w) {
			return true
		}
	}
	return false
}

func macAccountDirection(_ Row, old, new string) Direction {
	if strings.TrimSpace(old) == strings.TrimSpace(new) {
		return neutralDir
	}
	a, errA := spacefile.ParseAccount("x", old)
	b, errB := spacefile.ParseAccount("x", new)
	switch {
	case errB != nil:
		return neutralDir
	case errA != nil || a.Way != b.Way || a.Value != b.Value || a.Gateway.URL != b.Gateway.URL:
		return looser
	}
	return neutralDir
}

func macAccountWords(v string) (string, bool) {
	if strings.TrimSpace(v) == "" {
		return "", false
	}
	a, err := spacefile.ParseAccount("x", v)
	if err != nil {
		return "", false
	}
	parts := []string{map[string]string{"claude": "Claude Code", "codex": "Codex"}[a.Agent.Name()]}
	if parts[0] == "" {
		parts[0] = string(a.Agent)
	}
	parts = append(parts, map[core.AccountKind]string{core.AccountPlan: "a plan", core.AccountAPIKey: "an API key", core.AccountGateway: "a gateway"}[a.Kind])
	switch a.Way {
	case core.WayScript:
		parts = append(parts, "a script, run on your Mac in your login shell: "+firstLine(a.Value))
	case core.WayEnv:
		parts = append(parts, "the variable $"+a.Value+" from your terminal")
	case core.WayFile:
		parts = append(parts, "the file "+a.Value)
	}
	if a.Kind == core.AccountGateway && a.Gateway.URL != "" {
		parts = append(parts, a.Gateway.URL)
	}
	keep := "kept for an hour"
	switch {
	case a.Keep == core.KeepUntilQuit:
		keep = "kept until bento quits"
	case a.Keep > 0 && a.Keep != core.DefaultKeep:
		keep = "kept for " + strconv.Itoa(a.Keep) + " minutes"
	}
	return strings.Join(append(parts, keep), " · "), true
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

func defaultAccountRow() Row {
	return Row{Key: defaultAccountKey, Page: pageAccounts, Label: "Use for New Agents",
		Help:   "Which of This Mac's accounts new agents of a type start with (default_account.claude, default_account.codex, or a type of the user's own), in every space and tab that names none; agents running now keep theirs. OpenCode runs each provider's models on its own account: default_account.opencode.anthropic and default_account.opencode.openai are one of Claude Code's or Codex's API keys or gateways of that provider (never a plan), or \"" + core.OpencodeOwnSignInName + "\" for the providers OpenCode signed in itself.",
		Type:   OneOf,
		Effect: NewAgents, change: neutral, AlwaysAsks: true,
		CardLine: "Spaces that name their own account keep theirs.",
		choices: func(s *core.State, key string) []Choice {
			if prov, ok := opencodeProvider(key); ok {
				var out []Choice
				for _, a := range s.ProviderAccounts(prov) {
					out = append(out, Choice{Value: a.Name, Label: a.Name})
				}
				return append(out, Choice{Value: core.OpencodeOwnSignInName, Label: core.OpencodeOwnSignInName})
			}
			kind, ok := accountType(s, key)
			if !ok {
				return nil
			}
			var out []Choice
			for _, a := range s.MacAccounts(kind) {
				out = append(out, Choice{Value: a.Name, Label: a.Name})
			}
			return out
		},
		get: func(s *core.State, key string) string {
			if prov, ok := opencodeProvider(key); ok {
				if a, ok := s.DefaultProviderAccount(prov); ok {
					return a.Name
				}
				return core.OpencodeOwnSignInName
			}
			kind, ok := accountType(s, key)
			if !ok {
				return ""
			}
			a, _ := s.DefaultAccount(kind)
			return a.Name
		},
		set: func(s *core.State, key, v string) (core.Command, error) {
			if prov, ok := opencodeProvider(key); ok {
				return setProviderDefault(s, prov, v)
			}
			kind, ok := accountType(s, key)
			if !ok {
				return nil, fmt.Errorf("no agent type %s: %s", name(defaultAccountKey, key), wordList(defaultAccountKeys(s)))
			}
			a, ok := s.AccountNamed("", kind, v)
			if !ok {
				var names []string
				for _, a := range s.MacAccounts(kind) {
					names = append(names, a.Name)
				}
				return nil, fmt.Errorf("%q is no account of %s on this Mac: %s", v, s.AgentTypeName(kind), wordList(names))
			}
			return core.SetDefaultAccount{Agent: kind, ID: a.ID, From: core.ChoiceFromSettings}, nil
		},
		each: func(s *core.State) map[string]string {
			out := map[string]string{}
			for _, kind := range s.AccountAgentTypes() {
				if a, ok := s.DefaultAccount(kind); ok {
					out[core.DefaultAccountKey(kind)] = a.Name
				}
			}
			for _, prov := range core.Providers {
				if len(s.ProviderAccounts(prov)) == 0 {
					continue
				}
				if a, ok := s.DefaultProviderAccount(prov); ok {
					out[core.DefaultProviderAccountKey(prov)] = a.Name
				} else {
					out[core.DefaultProviderAccountKey(prov)] = core.OpencodeOwnSignInName
				}
			}
			return out
		},
	}
}

func opencodeProvider(key string) (core.Provider, bool) {
	word, ok := strings.CutPrefix(name(defaultAccountKey, key), core.AgentOpencode.Name()+".")
	if !ok {
		return "", false
	}
	p := core.Provider(word)
	return p, p.Agent() != ""
}

func setProviderDefault(s *core.State, prov core.Provider, v string) (core.Command, error) {
	if core.SameAccountName(v, core.OpencodeOwnSignInName) {
		return core.SetProviderDefault{Provider: prov, ID: core.OpencodeOwnSignIn}, nil
	}
	names := []string{core.OpencodeOwnSignInName}
	for _, a := range s.ProviderAccounts(prov) {
		if core.SameAccountName(a.Name, v) {
			return core.SetProviderDefault{Provider: prov, ID: a.ID}, nil
		}
		names = append(names, a.Name)
	}
	return nil, fmt.Errorf("%q is no API key or gateway of %s on this Mac: %s", v, prov.Display(), wordList(names))
}

func accountNameRow() Row {
	return Row{Key: accountNameKey, Page: pageAccounts, Label: "Name",
		Help: "An account's name on This Mac (account_name.<id>, by the account's id), as Settings › Accounts and list_accounts name it; a space's files pick an account by its name, so a rename always waits on the user's card, which names the spaces whose new agents it moves.",
		Type: Text, Effect: NewAgents, change: neutral, AlwaysAsks: true,
		get: func(s *core.State, key string) string {
			a, _ := macAccount(s, key)
			return a.Name
		},
		set: func(s *core.State, key, v string) (core.Command, error) {
			a, ok := macAccount(s, key)
			if !ok {
				return nil, fmt.Errorf("no account %s on this Mac: account_name.<id>, the ids get_settings lists", name(accountNameKey, key))
			}
			for _, other := range s.MacAccounts(a.Agent) {
				if other.ID != a.ID && core.SameAccountName(other.Name, v) {
					return nil, fmt.Errorf("%s is the name of another %s account already: a name tells accounts apart, and a space's files pick one by it", other.Name, s.AgentTypeName(a.Agent))
				}
			}
			a.Name = v
			if err := s.ValidateAccount(a); err != nil {
				return nil, err
			}
			return core.UpdateAccount{Account: a}, nil
		},
		each: func(s *core.State) map[string]string {
			out := map[string]string{}
			for _, kind := range s.AccountAgentTypes() {
				for _, a := range s.MacAccounts(kind) {
					out[core.AccountNameKeyPrefix+string(a.ID)] = a.Name
				}
			}
			return out
		},
	}
}

func macAccount(s *core.State, key string) (core.Account, bool) {
	a, ok := s.Account(core.ID(name(accountNameKey, key)))
	if !ok || a.Project() {
		return core.Account{}, false
	}
	return a, true
}

func renamed(s *core.State, key, old, new string) (olds, news []string, isDefault, moves bool) {
	a, ok := macAccount(s, key)
	if !ok {
		return nil, nil, false, false
	}
	for _, sp := range s.Spaces {
		if sp.Account == "" {
			continue
		}
		if own, ok := s.AccountNamed(sp.ID, a.Agent, sp.Account); ok && own.Project() {
			continue
		}
		switch {
		case core.SameAccountName(sp.Account, old):
			olds = append(olds, sp.Name)
		case core.SameAccountName(sp.Account, new):
			news = append(news, sp.Name)
		}
	}
	d, ok := s.DefaultAccount(a.Agent)
	isDefault = ok && d.ID == a.ID
	return olds, news, isDefault, len(news) > 0 || len(olds) > 0 && !isDefault
}

func RenameWords(s *core.State, key, old, new string) string {
	olds, news, isDefault, _ := renamed(s, key, old, new)
	var parts []string
	switch {
	case len(olds) > 0 && isDefault:
		parts = append(parts, spaceList(olds)+": new agents keep starting on it, bento's default")
	case len(olds) > 0:
		parts = append(parts, spaceList(olds)+": new agents start on bento's default")
	}
	switch {
	case len(news) > 0 && len(parts) > 0:
		parts = append(parts, spaceList(news)+": on this account")
	case len(news) > 0:
		parts = append(parts, spaceList(news)+": new agents start on this account")
	}
	if len(parts) == 0 {
		return "No space's files name " + old + " or " + new
	}
	return strings.Join(parts, "; ")
}

func spaceList(names []string) string {
	if len(names) <= 3 {
		return andList(names)
	}
	return strings.Join(names[:3], ", ") + " and " + strconv.Itoa(len(names)-3) + " more"
}

func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func offerRow() Row {
	return Row{Key: offerKey, Page: pageAccounts, Label: "Offer in New Tab",
		Help: "Whether New Agent Tab with… offers the agent when its program is on this Mac (new_tab.offer.claude, new_tab.offer.codex, or an agent type of the user's own by its command's word).",
		Type: Switch, Effect: AtOnce, change: switchNeutral,
		get: func(s *core.State, key string) string {
			return strconv.FormatBool(s.AgentOffered(name(offerKey, key)))
		},
		set: func(s *core.State, key, v string) (core.Command, error) {
			word := name(offerKey, key)
			if !slices.ContainsFunc(s.AgentCandidates(), func(f core.FoundAgent) bool { return f.Word == word }) {
				var words []string
				for _, f := range s.AgentCandidates() {
					words = append(words, f.Word)
				}
				return nil, fmt.Errorf("no agent %s: %s", word, wordList(words))
			}
			b, err := parseBool(v)
			if err != nil {
				return nil, err
			}
			not := []string{}
			for _, w := range s.Settings.AgentsNotOffered {
				if w != word {
					not = append(not, w)
				}
			}
			if !b {
				not = append(not, word)
			}
			slices.Sort(not)
			return core.SetAgentsOffered{NotOffered: not}, nil
		},
		each: func(s *core.State) map[string]string {
			out := map[string]string{}
			for _, f := range s.AgentCandidates() {
				out["new_tab.offer."+f.Word] = strconv.FormatBool(s.AgentOffered(f.Word))
			}
			return out
		},
	}
}

func accountType(s *core.State, key string) (core.AgentKind, bool) {
	word := name(defaultAccountKey, key)
	for _, kind := range s.AccountAgentTypes() {
		if kind.Name() == word {
			return kind, true
		}
	}
	return "", false
}

func defaultAccountKeys(s *core.State) []string {
	var out []string
	for _, kind := range s.AccountAgentTypes() {
		if _, ok := s.DefaultAccount(kind); ok {
			out = append(out, core.DefaultAccountKey(kind))
		}
	}
	return out
}

func newAgentsOf(s *core.State, key string) string {
	if prov, ok := opencodeProvider(key); ok {
		return "OpenCode's " + prov.Display() + " models"
	}
	word := name(defaultAccountKey, key)
	switch word {
	case string(core.AgentClaude), string(core.AgentCodex):
		return "New " + core.AgentKind(word).Display() + " agents"
	}
	if s != nil {
		return "New " + s.AgentTypeName(core.AgentKind(word)) + " agents"
	}
	return "New " + word + " agents"
}

func accountNameLets(old, new string) Lets {
	return say("new agents in spaces whose files name "+old+" or "+new, "start on another account once it is renamed", "agents running now keep theirs")
}

func offerOf(s *core.State, key string) string {
	word := name(offerKey, key)
	agent := word
	switch word {
	case string(core.AgentClaude), string(core.AgentCodex):
		agent = core.AgentKind(word).Display()
	default:
		if s != nil {
			for _, f := range s.AgentCandidates() {
				if f.Word == word {
					agent = f.Name
				}
			}
		}
	}
	return "Offer " + agent + " in New Tab"
}

func DefaultAccountWords(key, new string) string {
	return say(lowerFirst(newAgentsOf(nil, key)), "start on "+new,
		"agents running now, and spaces that name their own account, keep theirs").String()
}

func newSpaceAgentRow() Row {
	return Row{Key: core.NewSpaceAgentKey, Page: pageAccounts, Label: core.NewSpaceAgentLabel,
		Help:   "The agent new spaces start on, and the Concierge's next conversation when Settings › Concierge › Agent is Same as New Spaces: claude, codex, or an agent type of the user's own by its command's word. Empty: nobody chose, and the only agent on this Mac stands in. A space keeps its own agent (its agent.command).",
		Type:   OneOf,
		Effect: NewSpaces, change: neutral,
		CardLine: "New spaces and the Concierge's next conversation start on it; a space keeps its own.",
		choices: func(s *core.State, _ string) []Choice {
			var out []Choice
			for _, c := range s.AgentCandidates() {
				label := c.Name
				if f, known := s.FoundAgentOf(c.Word); known && !f.Installed() {
					label += " (not on this Mac)"
				}
				out = append(out, Choice{Value: c.Word, Label: label})
			}
			return out
		},
		get: func(s *core.State, _ string) string { return s.Settings.NewSpaceAgent },
		set: func(s *core.State, _ string, v string) (core.Command, error) {
			v = strings.TrimSpace(v)
			if v == s.Settings.NewSpaceAgent {
				return core.SetNewSpaceAgent{Word: v}, nil
			}
			var words []string
			for _, c := range s.AgentCandidates() {
				words = append(words, c.Word)
			}
			if !slices.Contains(words, v) {
				return nil, fmt.Errorf("no agent %q: %s, or a type of your own added in Settings › Accounts › Agent Types…", v, wordList(words))
			}
			return core.SetNewSpaceAgent{Word: v}, nil
		},
	}
}
