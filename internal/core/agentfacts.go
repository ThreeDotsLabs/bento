package core

import "strings"

const (
	AgentClaude   AgentKind = "claude"
	AgentCodex    AgentKind = "codex"
	AgentOpencode AgentKind = "opencode"
)

const DefaultAgent = AgentClaude

type AgentFacts struct {
	Kind                                  AgentKind
	Display                               string
	SignInName                            string
	Needs                                 string
	OwnSignInStep                         string
	SaysSignedIn                          bool
	InstallLine                           string
	NotesFile                             string
	OneShotArgs                           []string
	PictureTypes                          []string
	Efforts                               []string
	TakesModel                            bool
	Models                                []Model
	ConversationHoldsModel                bool
	RunsConcierge                         bool
	ConciergeDropsTools                   bool
	ConciergeReadsThroughBento            bool
	ResumeArgs                            string
	ConversationsOwnFolder                bool
	ConversationsKeptIn                   string
	CarriedByExport                       bool
	NotesThroughOutbox                    bool
	WakesByHook                           bool
	TrustPicksNo                          bool
	SessionControls                       bool
	SandboxSetup                          *SandboxSetup
	TypedMovesAlong                       bool
	ProviderLoginArgs, ProviderLogoutArgs []string
	ProviderLoginCancelled                int
	RemEnvLoginArgs                       []string
	BoxHome                               [3]string
	BoxSkills                             string
	SkillsAt                              []string
}

var agentRows = [...]AgentFacts{
	{
		Kind:                AgentClaude,
		Display:             "Claude Code",
		SignInName:          "Claude",
		Needs:               "Needs a Claude plan or an Anthropic API key.",
		OwnSignInStep:       "Type /login here.",
		SaysSignedIn:        true,
		InstallLine:         "curl -fsSL https://claude.ai/install.sh | bash",
		NotesFile:           "CLAUDE.md",
		OneShotArgs:         []string{"-p", "--print"},
		PictureTypes:        []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		Efforts:             EffortLevels,
		TakesModel:          true,
		Models:              []Model{{ID: "fable", Name: "Fable"}, {ID: "opus", Name: "Opus"}, {ID: "sonnet", Name: "Sonnet"}, {ID: "haiku", Name: "Haiku"}},
		RunsConcierge:       true,
		ResumeArgs:          "--resume",
		ConversationsKeptIn: "sandbox home",
		WakesByHook:         true,
		TrustPicksNo:        true,
		TypedMovesAlong:     true,
		BoxHome:             [3]string{"~/.claude's CLAUDE.md and plugins, read-only", "a copy of ~/.claude, made once", "nothing of ~/.claude"},
		BoxSkills:           "~/.claude/skills",
		SkillsAt:            []string{".claude/skills"},
	},
	{
		Kind:                       AgentCodex,
		Display:                    "Codex",
		SignInName:                 "ChatGPT",
		Needs:                      "Needs a ChatGPT plan or an OpenAI API key.",
		OwnSignInStep:              "Run codex login {place}.",
		InstallLine:                "npm install -g @openai/codex",
		NotesFile:                  "AGENTS.md",
		OneShotArgs:                []string{"exec", "e", "review"},
		PictureTypes:               []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		Efforts:                    EffortLevels[:len(EffortLevels)-1],
		TakesModel:                 true,
		Models:                     nil,
		RunsConcierge:              true,
		ConciergeDropsTools:        true,
		ConciergeReadsThroughBento: true,
		ResumeArgs:                 "resume",
		ConversationsOwnFolder:     true,
		ConversationsKeptIn:        "Codex state",
		SessionControls:            true,
		BoxHome:                    [3]string{"~/.codex's AGENTS.md, rules and config, read-only", "~/.codex's AGENTS.md, rules and config, read-only, its state shared between spaces", "nothing of ~/.codex"},
		BoxSkills:                  "~/.agents/skills and ~/.codex/skills",
		SkillsAt:                   []string{".agents/skills", ".codex/skills"},
	},
	{
		Kind:                       AgentOpencode,
		Display:                    "OpenCode",
		SignInName:                 "OpenCode",
		Needs:                      "Works with the provider you pick, on its key.",
		OwnSignInStep:              "Run opencode auth login {place}.",
		InstallLine:                "npm install -g @opencode/cli",
		NotesFile:                  "AGENTS.md",
		OneShotArgs:                []string{"run"},
		PictureTypes:               []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		Efforts:                    EffortLevels,
		TakesModel:                 true,
		Models:                     nil,
		ConversationHoldsModel:     true,
		RunsConcierge:              true,
		ConciergeDropsTools:        true,
		ConciergeReadsThroughBento: true,
		ResumeArgs:                 "--session",
		ConversationsOwnFolder:     true,
		ConversationsKeptIn:        "OpenCode database",
		CarriedByExport:            true,
		NotesThroughOutbox:         true,
		SessionControls:            true,
		ProviderLoginArgs:          []string{"auth", "login", "--standalone"},
		ProviderLogoutArgs:         []string{"auth", "logout", "--standalone"},
		ProviderLoginCancelled:     130,
		RemEnvLoginArgs:            []string{"auth", "login", "--standalone", "opencode"},
		SandboxSetup:               &opencodeSandboxSetup,
		BoxHome:                    [3]string{"~/.config/opencode, read-only, opencode.json without keys", "~/.config/opencode, read-only, opencode.json without keys", "nothing of ~/.config/opencode"},
		BoxSkills:                  "~/.claude/skills, ~/.agents/skills and ~/.config/opencode/skills",
		SkillsAt:                   []string{".claude/skills", ".agents/skills"},
	},
}

var ownTypeRow = AgentFacts{
	Display:             "Claude Code",
	SignInName:          "Claude",
	NotesFile:           "CLAUDE.md",
	PictureTypes:        []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
	Efforts:             EffortLevels,
	ResumeArgs:          "--resume",
	ConversationsKeptIn: "sandbox home",
	BoxHome:             [3]string{"a home of its own, nothing of your Mac's", "a home of its own, nothing of your Mac's", "a home of its own, nothing of your Mac's"},
	BoxSkills:           "~/.claude/skills",
	SkillsAt:            []string{".claude/skills"},
}

var BuiltInAgents = func() []AgentKind {
	out := make([]AgentKind, len(agentRows))
	for i, r := range agentRows {
		out[i] = r.Kind
	}
	return out
}()

func FactsOf(kind AgentKind) (f AgentFacts, builtIn bool) {
	if kind == "" {
		kind = DefaultAgent
	}
	if r := rowOf(kind); r != nil {
		return *r, true
	}
	return ownTypeRow, false
}

func rowOf(kind AgentKind) *AgentFacts {
	for i := range agentRows {
		if agentRows[i].Kind == kind {
			return &agentRows[i]
		}
	}
	return nil
}

func (k AgentKind) BuiltIn() bool { return rowOf(k) != nil }

func (k AgentKind) Display() string {
	f, _ := FactsOf(k)
	return f.Display
}

func (k AgentKind) signInName() string {
	f, _ := FactsOf(k)
	return f.SignInName
}

func (k AgentKind) OwnSignInStep(place string) string {
	f, _ := FactsOf(k)
	return strings.ReplaceAll(f.OwnSignInStep, "{place}", place)
}

func (k AgentKind) saysSignedIn() bool {
	f, _ := FactsOf(k)
	return f.SaysSignedIn
}

func OwnProviderSignIn(kind AgentKind) (ID, bool) {
	if r := rowOf(kind); r != nil && r.ProviderLoginArgs != nil {
		return TerminalAccountID(kind), true
	}
	return "", false
}

func OwnProviderSignInOf(id ID) (AgentKind, bool) {
	for i := range agentRows {
		if r := &agentRows[i]; r.ProviderLoginArgs != nil && TerminalAccountID(r.Kind) == id {
			return r.Kind, true
		}
	}
	return "", false
}

func OwnProviderSignInName(kind AgentKind) string {
	f, _ := FactsOf(kind)
	return f.Display + "'s own sign-in"
}

func (k AgentKind) BoxHomeWords(h HomeMode) string {
	f, _ := FactsOf(k)
	switch h {
	case HomeShared:
		return f.BoxHome[1]
	case HomeNone:
		return f.BoxHome[2]
	}
	return f.BoxHome[0]
}
