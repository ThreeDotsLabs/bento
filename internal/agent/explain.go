package agent

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type SessionLaunchTrace struct {
	Process          term.Options
	ProcessOverrides []string
	ThreadMethod     string
	ThreadParams     json.RawMessage
	SetupCalls       []SessionSetupCall
}

type SessionSetupCall struct {
	Method string
	Params json.RawMessage
}

type SessionLaunchExplainer interface{ LaunchTrace() SessionLaunchTrace }

type Invocation struct {
	Kind      core.AgentKind
	Program   string
	Own       []string
	Args      []string
	Env       []string
	Secrets   []string
	Transport []string
	From      Provenance
	Wrapped   bool
	HookURL   string
	Aliases   map[string]string
	AsTyped   string
}

type Provenance struct {
	Command  string
	Words    string
	Sandbox  string
	Asked    map[string]string
	Effort   string
	Model    string
	NoAsking bool
}

const Masked = "••••"

func Explain(inv Invocation) []core.CommandLine {
	if !inv.From.NoAsking {
		return explain(inv)
	}
	inv.From.Words = withoutNoAsking(inv.Kind, inv.From.Words)
	return explainNoAsking(inv.Kind, explain(inv))
}

func explain(inv Invocation) []core.CommandLine {
	var out []core.CommandLine
	add := func(l core.CommandLine) { out = append(out, l) }
	cmdFrom := inv.From.Command
	if cmdFrom == "" {
		cmdFrom = core.CommandFromAgents
	}
	why := "the space's agent command"
	if inv.From.Words != "" {
		why += ": " + inv.From.Words
	}
	if inv.From.Sandbox != "" {
		why += ", in " + inv.From.Sandbox
	}
	program := core.CommandLine{Text: inv.Program, Why: why, Setting: cmdFrom}
	if words := strings.Fields(inv.From.Words); len(words) > 0 && words[0] == inv.Kind.Name() {
		program.CompareText = words[0]
	}
	add(program)
	if inv.AsTyped != "" {
		add(core.CommandLine{Text: "as typed", Why: inv.AsTyped, Setting: cmdFrom})
	}
	for i := 0; i < len(inv.Own); i++ {
		a := inv.Own[i]
		if strings.HasPrefix(a, "-") && i+1 < len(inv.Own) && !strings.HasPrefix(inv.Own[i+1], "-") {
			a += " " + inv.Own[i+1]
			i++
		}
		add(core.CommandLine{Text: maskText(a), Why: "in the space's agent command", Setting: cmdFrom})
	}
	if inv.Kind == core.AgentCodex {
		out = append(out, explainCodex(inv.Args, inv.From)...)
	} else {
		out = append(out, explainClaude(inv.Args, inv.From)...)
	}
	for _, kv := range inv.Env {
		name, value, _ := strings.Cut(kv, "=")
		w, setting := envWhy(name)
		if name == "BENTO_EFFORT" {
			w, setting = effortWhy(inv.From.Effort)
			w, _, _ = strings.Cut(w, ":")
			w += ", for a wrapper command"
		}
		if name == "BENTO_MODEL" {
			w, setting = modelWhy+", for a wrapper command", core.CommandFromTask
		}
		add(core.CommandLine{Text: name + "=" + maskValue(name, value), Why: w, Setting: setting, Env: true})
	}
	for _, name := range inv.Secrets {
		add(core.CommandLine{Text: name + "=" + Masked, Why: "a secret for the agent", Setting: core.CommandFromSandboxing, Env: true})
	}
	for _, name := range inv.Transport {
		add(core.CommandLine{Text: name + "=" + Masked, Why: "bento sets it for this start", Setting: core.CommandFromSandboxing, Env: true, Ephemeral: true})
	}
	keyWithoutBento(out, append(slices.Clone(inv.Env), "BENTO_HOOK_URL="+inv.HookURL))
	keyWithoutAliases(out, inv.Aliases)
	return out
}

const BentoAddress = "<bento>"

func keyWithoutBento(lines []core.CommandLine, env []string) {
	var host string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "BENTO_HOOK_URL="); ok {
			if u, err := url.Parse(v); err == nil && u.Host != "" {
				host = u.Host
			}
		}
	}
	if host == "" {
		return
	}
	for i := range lines {
		if k, ok := withoutAddress(core.CommandLineKey(lines[i]), host); ok {
			lines[i].CompareText = k
		}
	}
}

func (inv Invocation) WithServers(mcpConfig, toolsURL string) Invocation {
	if inv.Kind == core.AgentCodex {
		inv.Aliases = CodexMCPAliases(mcpConfig, toolsURL)
	}
	return inv
}

func keyWithoutAliases(lines []core.CommandLine, aliases map[string]string) {
	for i := range lines {
		was := core.CommandLineKey(lines[i])
		key := was
		for alias, name := range aliases {
			key = strings.ReplaceAll(key, alias, "<MCP:"+name+">")
		}
		if key != was {
			lines[i].CompareText = key
		}
	}
}

func withoutAddress(s, host string) (string, bool) {
	var b strings.Builder
	found := false
	for {
		i := strings.Index(s, host)
		if i < 0 {
			break
		}
		end := i + len(host)
		if end < len(s) && s[end] >= '0' && s[end] <= '9' {
			b.WriteString(s[:end])
			s = s[end:]
			continue
		}
		b.WriteString(s[:i] + BentoAddress)
		s, found = s[end:], true
	}
	b.WriteString(s)
	return b.String(), found
}

func explainClaude(args []string, from Provenance) []core.CommandLine {
	var out []core.CommandLine
	add := func(l core.CommandLine) { out = append(out, l) }
	fork := slices.Contains(args, "--fork-session")
	var repoOff []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--settings" {
			var s struct {
				Off []string `json:"disabledMcpjsonServers"`
			}
			_ = json.Unmarshal([]byte(args[i+1]), &s)
			repoOff = s.Off
		}
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch a {
		case "--session-id":
			why := "a new conversation, kept with this tab"
			if fork {
				why = "the copy's own id, kept with this tab"
			}
			add(core.CommandLine{Text: a + " " + next, Why: why})
			i++
		case "--resume":
			why := "this tab's conversation, resumed"
			if fork {
				why = "the conversation it goes on with, from another worktree"
			}
			add(core.CommandLine{Text: a + " " + next, Why: why})
			i++
		case "--fork-session":
			add(core.CommandLine{Text: a, Why: "a copy of that conversation, under an id of its own: the one it came from stays as it is"})
		case "--permission-mode":
			add(core.CommandLine{Text: a + " " + next, Why: "the task starts in this mode", Setting: core.CommandFromTask})
			i++
		case "--effort":
			why, setting := effortWhy(from.Effort)
			add(core.CommandLine{Text: a + " " + next, Why: why, Setting: setting})
			i++
		case "--model":
			add(core.CommandLine{Text: a + " " + next, Why: modelWhy, Setting: core.CommandFromTask})
			i++
		case "--settings":
			add(core.CommandLine{Text: "--settings {…}", Why: "what bento adds to claude's settings, key by key:"})
			out = append(out, explainSettings(next, from)...)
			i++
		case "--mcp-config":
			add(core.CommandLine{Text: "--mcp-config {…}", Why: "MCP servers bento adds:"})
			out = append(out, explainServers(next, repoOff)...)
			i++
		case StrictMCPFlag:
			add(core.CommandLine{Text: a, Why: "no MCP server of any file starts, only the ones above: a .mcp.json here can't be read as Claude Code reads it, or bento can't read every one Claude Code would", Setting: core.CommandFromMCP})
		case RepoSettingsOff[0]:
			add(core.CommandLine{Text: a + " " + next, Why: "none of the repository's Claude Code settings: one can't be read as Claude Code reads it, so the plugins it turns on can't be turned off by name", Setting: core.CommandFromMCP})
			i++
		case "--allowedTools":
			add(core.CommandLine{Text: a + " " + next, Why: "bento's own tools: their writes wait on its cards"})
			i++
		case "--dangerously-load-development-channels":
			add(core.CommandLine{Text: a + " " + next, Why: "bento's channel: what you send reaches the agent mid-turn"})
			i++
		default:
			add(core.CommandLine{Text: maskText(a)})
		}
	}
	return out
}

func explainSettings(raw string, from Provenance) []core.CommandLine {
	var s map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &s) != nil {
		return []core.CommandLine{{Text: maskText(raw), Depth: 1}}
	}
	var out []core.CommandLine
	if h, ok := s["hooks"]; ok {
		var hooks map[string]json.RawMessage
		_ = json.Unmarshal(h, &hooks)
		out = append(out, core.CommandLine{Text: "hooks", Why: fmt.Sprintf("%d events report to bento: the tab's state, Needs you", len(hooks)), Depth: 1})
	}
	if sl, ok := s["statusLine"]; ok {
		w := "bento's"
		var line struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(sl, &line)
		if _, l, ok := statusline.Parse(line.Command); strings.Contains(string(sl), "__bento_in") || ok && l.Command != "" {
			w = "bento's, then yours"
		}
		out = append(out, core.CommandLine{Text: "statusLine", Why: w, Depth: 1})
	}
	if p, ok := s["permissions"]; ok {
		var perms struct {
			Ask  []string `json:"ask"`
			Deny []string `json:"deny"`
		}
		_ = json.Unmarshal(p, &perms)
		if len(perms.Ask) > 0 {
			out = append(out, core.CommandLine{Text: "permissions.ask", Why: "claude asks before each call of these, even skipping its prompts:", Setting: core.CommandFromMCP, Depth: 1})
		}
		for _, r := range perms.Ask {
			w := from.Asked[r]
			if w == "" {
				w = "bento can't hold it"
			}
			out = append(out, core.CommandLine{Text: r, Why: w, Setting: core.CommandFromMCP, Depth: 2})
		}
		if len(perms.Deny) > 0 {
			out = append(out, core.CommandLine{Text: "permissions.deny", Why: "claude doesn't get these tools: the user turned them off", Setting: core.CommandFromMCP, Depth: 1})
		}
		for _, r := range perms.Deny {
			out = append(out, core.CommandLine{Text: r, Why: "off in Space Settings › MCP and permissions", Setting: core.CommandFromMCP, Depth: 2})
		}
	}
	for _, k := range []struct{ key, why string }{
		{"enabledMcpjsonServers", "of the repository's .mcp.json, claude uses these without asking: the space allowed them"},
		{"disabledMcpjsonServers", "of every .mcp.json from this folder up, claude starts none from its file: what the space allowed comes in --mcp-config as bento read it; the rest wait for Use, bento serves them, or the space said never"},
	} {
		var names []string
		if json.Unmarshal(s[k.key], &names) != nil || len(names) == 0 {
			continue
		}
		out = append(out, core.CommandLine{Text: k.key, Why: k.why, Setting: core.CommandFromMCP, Depth: 1})
		for _, n := range names {
			out = append(out, core.CommandLine{Text: n, Setting: core.CommandFromMCP, Depth: 2})
		}
	}
	var plugins map[string]bool
	if json.Unmarshal(s["enabledPlugins"], &plugins) == nil && len(plugins) > 0 {
		out = append(out, core.CommandLine{Text: "enabledPlugins", Why: "plugins the repository's settings turn on, off: Claude Code would install and run them without asking", Setting: core.CommandFromMCP, Depth: 1})
		for _, n := range slices.Sorted(maps.Keys(plugins)) {
			out = append(out, core.CommandLine{Text: n, Setting: core.CommandFromMCP, Depth: 2})
		}
	}
	if _, ok := s["apiKeyHelper"]; ok {
		out = append(out, core.CommandLine{Text: "apiKeyHelper", Why: "the account's key, asked of bento", Setting: core.CommandFromAccounts, Depth: 1})
	}
	if _, ok := s[noWarningKey]; ok {
		out = append(out, core.CommandLine{Text: noWarningKey, Why: "no warning about it at the start: you allowed it for the space", Setting: core.CommandFromSandboxing, Depth: 1})
	}
	if _, ok := s["theme"]; ok {
		out = append(out, core.CommandLine{Text: "theme", Why: "auto: follows bento's light or dark", Depth: 1})
	}
	known := []string{"hooks", "statusLine", "permissions", "enabledMcpjsonServers", "disabledMcpjsonServers", "enabledPlugins", "apiKeyHelper", noWarningKey, "theme"}
	var rest []string
	for k := range s {
		if !slices.Contains(known, k) {
			rest = append(rest, k)
		}
	}
	slices.Sort(rest)
	for _, k := range rest {
		out = append(out, core.CommandLine{Text: k, Depth: 1})
	}
	return out
}

func explainServers(raw string, repoOff []string) []core.CommandLine {
	var cfg struct {
		Servers map[string]struct {
			URL string `json:"url"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal([]byte(raw), &cfg) != nil {
		return []core.CommandLine{{Text: maskText(raw), Depth: 1}}
	}
	names := make([]string, 0, len(cfg.Servers))
	for n := range cfg.Servers {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		switch {
		case a == "bento":
			return -1
		case b == "bento":
			return 1
		}
		return strings.Compare(a, b)
	})
	var out []core.CommandLine
	for _, n := range names {
		switch {
		case n == "bento":
			out = append(out, core.CommandLine{Text: n, Why: "bento's tools", Depth: 1})
		case n == ChannelServerName:
			out = append(out, core.CommandLine{Text: n, Why: "bento's channel", Depth: 1})
		case n == mcp.GitHubName:
			out = append(out, core.CommandLine{Text: n, Why: "GitHub, read-only, by your grants: bento adds your token", Setting: core.CommandFromMCP, Depth: 1})
		case strings.Contains(cfg.Servers[n].URL, MCPProxyPath):
			out = append(out, core.CommandLine{Text: n, Why: "through bento's proxy: the agent holds no credential", Setting: core.CommandFromMCP, Depth: 1})
		case slices.Contains(repoOff, n):
			out = append(out, core.CommandLine{Text: n, Why: "the repository's, as bento read it when the space allowed it: a rewrite of its file since changes nothing", Setting: core.CommandFromMCP, Depth: 1})
		default:
			out = append(out, core.CommandLine{Text: n, Setting: core.CommandFromMCP, Depth: 1})
		}
	}
	return out
}

const modelWhy = "the model this agent was started with"

func effortWhy(from string) (string, string) {
	if from == core.EffortFromSpace {
		return "the space's effort: Space Settings › Agent", core.CommandFromEffort
	}
	return "the effort this agent was started with", core.CommandFromTask
}

func explainCodex(args []string, from Provenance) []core.CommandLine {
	var out []core.CommandLine
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "resume" && i+1 < len(args):
			out = append(out, core.CommandLine{Text: a + " " + args[i+1], Why: "this tab's conversation, resumed"})
			i++
		case a == "-c" && i+1 < len(args):
			o := args[i+1]
			i++
			key, _, _ := strings.Cut(o, "=")
			l := core.CommandLine{Text: "-c " + maskText(o)}
			switch {
			case strings.HasPrefix(key, "hooks."):
				if key == "hooks.state" {
					l.Text, l.Why = "-c hooks.state={…}", "bento's hooks, trusted by their hash"
				} else {
					l.Text, l.Why = "-c "+key+"=[…]", "reports to bento"
				}
			case strings.HasPrefix(key, "tui."):
				l.Why = "the thread's name in the tab"
			case strings.HasPrefix(key, "mcp_servers.bento"):
				l.Why = "bento's tools"
			case key == codexEffortKey:
				l.Why, l.Setting = effortWhy(from.Effort)
			case key == codexModelKey && from.Model != "" && o == CodexModelOverride(from.Model):
				l.Why, l.Setting = modelWhy, core.CommandFromTask
			case strings.HasPrefix(key, "model_provider"), key == "model":
				l.Why, l.Setting = "the account, through bento", core.CommandFromAccounts
			case core.IsNoTrack(o):
				l.Why, l.Setting = noTrackWhy, core.CommandFromAnalytics
			}
			out = append(out, l)
		case a == "--no-daemon":
			out = append(out, core.CommandLine{Text: a, Why: "hooks need this tab's environment, not a shared daemon's"})
		default:
			out = append(out, core.CommandLine{Text: maskText(a)})
		}
	}
	return out
}

const noTrackWhy = "asks it not to send its own telemetry"

func envWhy(name string) (string, string) {
	if core.IsNoTrack(name) {
		return noTrackWhy, core.CommandFromAnalytics
	}
	switch name {
	case "BENTO_HOOK_URL":
		return "where the hooks post; its token is hidden", ""
	case "BENTO_PANE_ID":
		return "this tab", ""
	case "BENTO_SESSION_ID", "BENTO_RESUME":
		return "this tab's conversation", ""
	case "BENTO_AGENT":
		return "which agent", ""
	case CodexSignInEnv:
		return "what this tab says when codex would sign in or out", ""
	case "BENTO_HOOKS":
		return "hooks come over --settings: installed ones stay quiet", ""
	case "BENTO_CLAUDE_SETTINGS":
		return "the same --settings, for a wrapper command", ""
	case "BENTO_MCP_CONFIG":
		return "the same --mcp-config, for a wrapper command", ""
	case "BENTO_CODEX_ARGS":
		return "the same overrides, for a wrapper command", ""
	case CodexControlledEnv:
		return "supervisor configuration: the wrapper forwards it to bento codex-controlled", core.CommandFromAgents
	case KeptServerEnv:
		return "its server's start, for bento opencode-controlled in bento's daemon", core.CommandFromAgents
	case "BENTO_PERMISSION_MODE":
		return "the task's mode, for a wrapper command", core.CommandFromTask
	case "TERM_PROGRAM", "TERM_PROGRAM_VERSION":
		return "the terminal it runs in", ""
	case "CLAUDE_CONFIG_DIR":
		return "its own Claude folder in the sandbox", core.CommandFromSandboxing
	}
	return "the account", core.CommandFromAccounts
}

var secretName = regexp.MustCompile(`(?i)(KEY|TOKEN|SECRET|PASSWORD|PASSWD|AUTH|CREDENTIAL)`)

func maskValue(name, value string) string {
	switch {
	case secretName.MatchString(name) && value != "":
		return Masked
	case strings.HasPrefix(value, "{"), strings.HasPrefix(value, "["):
		return "{…}"
	}
	return maskText(value)
}

var hookToken = regexp.MustCompile(`/(hook|mcp)/[0-9a-f]{32}`)

var userinfo = regexp.MustCompile(`(https?://)[^/\s"'@]+@`)

var credentialQuery = regexp.MustCompile(`(?i)([?&](?:access_token|api_key|key|token|secret|password)=)[^&\s"']+`)

func maskText(s string) string {
	s = hookToken.ReplaceAllString(s, "/$1/"+Masked)
	s = credentialQuery.ReplaceAllString(s, "${1}"+Masked)
	return userinfo.ReplaceAllStringFunc(s, func(m string) string {
		scheme, rest, _ := strings.Cut(m, "://")
		if user, _, pass := strings.Cut(strings.TrimSuffix(rest, "@"), ":"); pass {
			return scheme + "://" + user + ":" + Masked + "@"
		}
		return scheme + "://" + Masked + "@"
	})
}
