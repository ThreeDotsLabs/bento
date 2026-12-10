package settingsback

import "time"

type Values map[string]string

type Change struct {
	Key    string
	Value  string
	Remove bool
}

type Conflict struct {
	Key, Agent, Mac string
	AgentWon        bool
	NoBase          bool
}

func Merge(base, agent, mac Values, keys []string, agentLater func(key string) bool) ([]Change, []Conflict) {
	var changes []Change
	var conflicts []Conflict
	for _, k := range keys {
		a, aok := agent[k]
		b, bok := base[k]
		m, mok := mac[k]
		switch {
		case same(a, aok, b, bok), same(a, aok, m, mok):
			continue
		case same(m, mok, b, bok):
			changes = append(changes, Change{Key: k, Value: a, Remove: !aok})
		default:
			later := agentLater(k)
			conflicts = append(conflicts, Conflict{Key: k, Agent: a, Mac: m, AgentWon: later})
			if later {
				changes = append(changes, Change{Key: k, Value: a, Remove: !aok})
			}
		}
	}
	return changes, conflicts
}

func Differ(agent, mac Values, keys []string) []Conflict {
	var out []Conflict
	for _, k := range keys {
		a, aok := agent[k]
		m, mok := mac[k]
		if !same(a, aok, m, mok) {
			out = append(out, Conflict{Key: k, Agent: a, Mac: m, NoBase: true})
		}
	}
	return out
}

func same(x string, xok bool, y string, yok bool) bool {
	return xok == yok && (!xok || x == y)
}

var ClaudeKeys = []string{
	"model", "effortLevel", "alwaysThinkingEnabled", "outputStyle", "language",
	"autoCompactEnabled", "autoCompactWindow", "theme", "verbose", "showTurnDuration",
	"spinnerTipsEnabled", "spinnerVerbs", "prefersReducedMotion", "terminalProgressBarEnabled",
	"respectGitignore", "includeCoAuthoredBy", "attribution", "teammateMode", "tui",
}

var CodexKeys = []string{
	"model", "model_reasoning_effort", "model_reasoning_summary", "model_verbosity",
	"tui.theme", "tui.animations", "tui.show_tooltips", "tui.notifications",
}

var neverBack = []string{
	"hooks", "permissions", "env", "apiKeyHelper", "awsAuthRefresh", "awsCredentialExport",
	"statusLine", "fileSuggestion", "enabledPlugins", "extraKnownMarketplaces",
	"skipDangerousModePermissionPrompt", "skipAutoPermissionPrompt", "skipWorkflowUsageWarning",
	"cleanupPeriodDays", "forceLoginMethod", "forceLoginOrgUUID", "otelHeadersHelper",
	"enableAllProjectMcpServers", "enabledMcpjsonServers", "disabledMcpjsonServers", "sandbox",
	"model_provider", "model_providers", "mcp_servers", "approval_policy", "sandbox_mode",
	"sandbox_workspace_write", "shell_environment_policy", "notify", "profiles", "projects",
}

func Never(key string) bool {
	for _, n := range neverBack {
		if key == n || len(key) > len(n) && key[:len(n)+1] == n+"." {
			return true
		}
	}
	return false
}

type Offer struct {
	Target  string        `json:"target"`
	Changes []OfferChange `json:"changes"`
}

type OfferChange struct {
	Change
	At time.Time `json:"at"`
}

const (
	OfferPrefix = "codex-offer-"
	OfferSuffix = ".json"
)
