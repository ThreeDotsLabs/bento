package remenv

import (
	"regexp"
	"strings"
)

const (
	MaxAgentEnv      = 256
	MaxAgentEnvValue = 32 << 10
	MaxAgentEnvBytes = 256 << 10
)

var agentEnvNames = []string{
	"CLAUDE_CONFIG_DIR", "CODEX_HOME",
	"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy", "ALL_PROXY", "all_proxy",
	"NODE_USE_ENV_PROXY", "NODE_EXTRA_CA_CERTS",
	"CLAUDE_CODE_OAUTH_TOKEN", "CODEX_API_KEY", "OPENAI_API_KEY",
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
	"BENTO_KEY_KIND", "BENTO_ANTHROPIC_OPENED", "BENTO_CODEX_KEY", "BENTO_TOOLS_PATH",
	"PATH",
}

var agentEnvPrefixes = []string{"BENTO_MODEL_"}

func AgentEnvNames() []string {
	return append(append([]string(nil), agentEnvNames...), agentEnvPrefixes...)
}

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

func AgentEnvRefused(name string) bool {
	for _, n := range agentEnvNames {
		if n == name {
			return true
		}
	}
	for _, p := range agentEnvPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func AgentEnv(env []string) (kept, dropped []string) {
	total := 0
	for _, kv := range env {
		name, value, ok := strings.Cut(kv, "=")
		if !ok || !envNameRe.MatchString(name) || AgentEnvRefused(name) || len(value) > MaxAgentEnvValue ||
			strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) ||
			len(kept) == MaxAgentEnv || total+len(kv) > MaxAgentEnvBytes {
			dropped = append(dropped, kv)
			continue
		}
		total += len(kv)
		kept = append(kept, kv)
	}
	return kept, dropped
}
