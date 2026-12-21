package agent

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const opencodeQuestion = "question"

func (l Launch) opencodeRestrictedServers(servers map[string]any) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(servers)) {
		out = append(out, opencodeName(name))
	}
	return out
}

func (l Launch) opencodeRestricted(config map[string]any, servers map[string]any) {
	names := l.opencodeRestrictedServers(servers)
	ask := l.ProjectFiles == core.FilesAsk
	rules := []map[string]any{{"action": "*", "resource": "*", "effect": "deny"}}
	for _, name := range names {
		rules = append(rules, map[string]any{"action": name + "_*", "resource": "*", "effect": "allow"})
	}
	if ask && slices.Contains(names, opencodeToolServer) {
		for _, tool := range ConciergeProjectTools {
			rules = append(rules, map[string]any{"action": opencodeToolServer + "_" + tool, "resource": "*", "effect": "ask"})
		}
	}
	rules = append(rules, map[string]any{"action": opencodeQuestion, "resource": "*", "effect": "allow"})
	config["permissions"] = opencodeRestrictedRules(rules)

	policies := []map[string]any{{"action": "tool.use", "resource": "*", "effect": "deny"}}
	for _, name := range names {
		policies = append(policies, map[string]any{"action": "tool.use", "resource": name + "_*", "effect": "allow"})
	}
	policies = append(policies,
		map[string]any{"action": "tool.use", "resource": opencodeQuestion + ":*", "effect": "allow"},
		map[string]any{"action": "plugin.use", "resource": "*", "effect": "deny"},
		map[string]any{"action": "skill.use", "resource": "*", "effect": "deny"},
		map[string]any{"action": "websearch.use", "resource": "*", "effect": "deny"},
		map[string]any{"action": "experimental.server.pair", "resource": "*", "effect": "deny"},
		map[string]any{"action": "mcp.use", "resource": "*", "effect": "deny"},
	)
	for _, name := range names {
		policies = append(policies, map[string]any{"action": "mcp.use", "resource": name, "effect": "allow"})
	}

	config["policies"] = policies
	config["share"] = "disabled"
}

var opencodeRestrictedRules = func(rules []map[string]any) []map[string]any { return rules }

var ConciergeProjectTools = []string{"read_project_file", "search_project_files"}

type OpencodeRestrictedHome string

func (h OpencodeRestrictedHome) config() string { return filepath.Join(string(h), "config") }

func (h OpencodeRestrictedHome) Env() []string {
	root := string(h)
	return []string{
		"OPENCODE_CONFIG_DIR=" + h.config(),
		"XDG_CONFIG_HOME=" + filepath.Join(root, "xdg-config"),
		"XDG_STATE_HOME=" + filepath.Join(root, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(root, "cache"),
		"OPENCODE_DISABLE_PROJECT_CONFIG=1",
		"OPENCODE_CONFIG_PROJECT_DISABLE=1",
		"OPENCODE_DISABLE_CLAUDE_CODE=1",
		"OPENCODE_DISABLE_CLAUDE_CODE_PROMPT=1",
		"OPENCODE_DISABLE_CLAUDE_CODE_SKILLS=1",
		"OPENCODE_DISABLE_FREE_MODELS=1",
		"OPENCODE_DISABLE_AUTOUPDATE=1",
	}
}

var opencodeRestrictedUnset = []string{"OPENCODE_CONFIG", "OPENCODE_PERMISSION", "OPENCODE_CLI_CONFIG_CONTENT"}

func (h OpencodeRestrictedHome) shellLine() string {
	line := "unset " + strings.Join(opencodeRestrictedUnset, " ") + "; export"
	for _, kv := range h.Env() {
		k, v, _ := strings.Cut(kv, "=")
		line += " " + k + "=" + shellQuote(v)
	}
	return line + "; "
}

func (h OpencodeRestrictedHome) screenLine() string {
	return h.shellLine() + "export OPENCODE_CLI_CONFIG_CONTENT=" + shellQuote(opencodeTabsOff) + "; "
}

func PrepareOpencodeRestrictedHome(fsys files.FS, dir string) (OpencodeRestrictedHome, error) {
	h := OpencodeRestrictedHome(dir)
	if err := fsys.RemoveAll(h.config()); err != nil {
		return "", err
	}
	for _, d := range []string{h.config(), filepath.Join(dir, "xdg-config"), filepath.Join(dir, "state"), filepath.Join(dir, "cache")} {
		if err := fsys.MkdirAll(d, 0o700); err != nil {
			return "", err
		}
	}
	if err := fsys.WriteFile(filepath.Join(h.config(), "opencode.json"), []byte("{}\n"), 0o600); err != nil {
		return "", err
	}
	return h, nil
}
