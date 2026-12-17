package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

var ErrConversationGone = errors.New("its conversation isn't where it keeps it any more")

type Launch struct {
	Files              files.FS
	ArgsDir            string
	AgentKind          core.AgentKind
	RemoteURL          string
	RemoteEnv          []string
	DecidePermission   func(ctx context.Context, ev Event, input json.RawMessage, mayWait bool) (PermissionAnswer, bool)
	Instructions       string
	CodexPost          func(event string) string
	ConfigureCodexMCP  func(context.Context, CodexEffectiveMCP) (CodexMCPSetup, error)
	PrivateCodexHome   string
	SourceConfigHome   string
	SettingsTimes      string
	ControlDir         string
	KeepControl        bool
	Profile            string
	Command            string
	SessionID          string
	Resume             bool
	MustResume         bool
	ForkFrom           string
	ContinueNewest     bool
	ServerWrap         func(term.Options) term.Options
	TerminalWrap       func(term.Options) term.Options
	ServerPort         int
	CarryIn            json.RawMessage
	HookURL            string
	PaneID             core.ID
	Dir                string
	Shell              string
	UserSettings       string
	ClaudeConfig       string
	Channel            string
	MCPConfig          string
	ToolsURL           string
	ManagedMCP         bool
	PermissionMode     string
	Effort, EffortFrom string
	Model              string
	Key                AccountKey
	AskMCP             []string
	DenyMCP            []string
	RepoMCP            mcp.Answers
	CodexMCP           []string
	CodexConfig        []string
	CodexMCPOriginals  []string
	UserSession        bool
	OwnSettings        string
	NoSettings         bool
	OwnSettingsIn      string
	MacSandbox         *MacSandboxLine
	Restricted         bool
	ProjectFiles       core.FilesAccess
	NoTrack            bool
}

type AccountKey struct {
	Ask            bool
	KeepMinutes    int
	Variable       string
	Proxy          bool
	SignsInItself  bool
	Gateway        bool
	CAPath         string
	Env            []string
	Clear          []string
	Codex          *CodexProvider
	Opencode       []string
	OpencodeModels map[string][]string
	Models         *core.Gateway
}

func (k AccountKey) On() bool {
	return k.Ask || k.Variable != "" || k.Proxy || len(k.Env) > 0 || len(k.Clear) > 0 || k.Codex != nil || len(k.Opencode) > 0
}

const KeyHelper = `curl -fsS -m 25 "$BENTO_HOOK_URL/key"`

const preludeKey = `curl -fs -m 25 "$BENTO_HOOK_URL/key"`

func (k AccountKey) TTLEnv() string {
	ms := 0
	if k.KeepMinutes > 0 {
		ms = k.KeepMinutes * 60 * 1000
	}
	return fmt.Sprintf("CLAUDE_CODE_API_KEY_HELPER_TTL_MS=%d", ms)
}

func (k AccountKey) Prelude() string {
	return k.prelude()
}

func (l Launch) MacKey() AccountKey {
	k := l.Key
	if !k.Proxy || l.HookURL == "" {
		return k
	}
	k.Env = append([]string(nil), k.Env...)
	if k.Gateway {
		k.Env = append(k.Env, "ANTHROPIC_BASE_URL="+l.HookURL+AnthropicPath)
	}
	if https := HTTPSEnv(l.HookURL, k.CAPath); len(https) > 0 {
		k.Env = append(k.Env, https...)
		k.Clear = append(append([]string(nil), k.Clear...), "https_proxy", "no_proxy")
	}
	return k
}

func HTTPSEnv(hookURL, caPath string) []string {
	proxy := ProxyURL(hookURL)
	if proxy == "" || caPath == "" {
		return nil
	}
	noProxy := []string{"localhost", "127.0.0.1", "::1"}
	if u, err := url.Parse(hookURL); err == nil && u.Hostname() != "" && !slices.Contains(noProxy, u.Hostname()) {
		noProxy = append(noProxy, u.Hostname())
	}
	return []string{"HTTPS_PROXY=" + proxy, "NO_PROXY=" + strings.Join(noProxy, ","), "NODE_EXTRA_CA_CERTS=" + caPath}
}

func (k AccountKey) shown() []string {
	out := slices.Clone(k.Env)
	if k.Variable != "" {
		out = append(out, k.Variable+"="+Masked)
	}
	return out
}

func (k AccountKey) prelude() string {
	var b strings.Builder
	if len(k.Clear) > 0 {
		b.WriteString("unset " + strings.Join(k.Clear, " ") + "; ")
	}
	for _, kv := range k.Env {
		name, value, _ := strings.Cut(kv, "=")
		b.WriteString("export " + name + "=" + shellQuote(value) + "; ")
	}
	if k.Variable != "" {
		b.WriteString(k.Variable + `="$(` + preludeKey + `)" || { c=$?; ` + launchnote.ShellFailed(launchnote.CauseKey, "", "c") + `; exit 1; }; export ` + k.Variable + "; ")
	}
	return b.String()
}

func (l Launch) Options() term.Options {
	return l.Resolve(Provenance{}).Options()
}

func (l Launch) commonEnv() []string {
	env := []string{
		"BENTO_PANE_ID=" + string(l.PaneID),
		"BENTO_SESSION_ID=" + l.SessionID,
		"BENTO_HOOK_URL=" + l.HookURL,
		"BENTO_AGENT=" + l.Kind().Name(),
	}
	env = append(env, core.AgentTerminalEnv()...)
	env = append(env, core.NoTrackEnv(l.NoTrack)...)
	if l.Resume {
		env = append(env, "BENTO_RESUME=1")
	}
	if l.PermissionMode != "" && !l.Resume {
		env = append(env, "BENTO_PERMISSION_MODE="+l.PermissionMode)
	}
	if l.Effort != "" {
		env = append(env, "BENTO_EFFORT="+l.Effort)
	}
	if l.Model != "" {
		env = append(env, "BENTO_MODEL="+l.Model)
	}
	return env
}

func (l Launch) env() []string {
	return append(l.commonEnv(), ProviderFor(l.Kind()).Configure(l).Env...)
}

func (l Launch) mcpAndChannel() (mcp, channel string) {
	if l.ManagedMCP {
		return "", ""
	}
	return WithRepoServers(l.MCPConfig, l.RepoMCP.Servers), l.Channel
}

func WithRepoServers(cfg string, servers map[string]json.RawMessage) string {
	if len(servers) == 0 {
		return cfg
	}
	top := map[string]map[string]json.RawMessage{}
	if cfg != "" {
		if json.Unmarshal([]byte(cfg), &top) != nil {
			return cfg
		}
	}
	if top["mcpServers"] == nil {
		top["mcpServers"] = map[string]json.RawMessage{}
	}
	for name, def := range servers {
		if _, taken := top["mcpServers"][name]; !taken {
			top["mcpServers"][name] = def
		}
	}
	b, _ := json.Marshal(top)
	return string(b)
}

func (l Launch) claudeArgs() []string {
	mcp, channel := l.mcpAndChannel()
	var args []string
	switch {
	case l.UserSession:
	case l.ForkFrom != "":
		args = append(args, "--resume", l.ForkFrom, "--fork-session", "--session-id", l.SessionID)
	case l.Resume:
		args = append(args, "--resume", l.SessionID)
	default:
		args = append(args, "--session-id", l.SessionID)
	}
	if !l.NoSettings {
		args = append(args, "--settings", l.Settings())
	}
	if l.PermissionMode != "" && !l.Resume {
		args = append(args, "--permission-mode", l.PermissionMode)
	}
	args = append(args, ClaudeEffortArgs(l.Effort)...)
	args = append(args, ClaudeModelArgs(l.Model)...)
	if mcp != "" {
		args = append(args, "--mcp-config", mcp, "--allowedTools", "mcp__bento__*")
	}
	if l.RepoMCP.Strict {
		args = append(args, StrictMCPFlag)
	}
	if l.RepoMCP.NoRepoSettings {
		args = append(args, RepoSettingsOff...)
	}
	if channel != "" && l.HookURL != "" {
		args = append(args, ChannelArgs(channel, l.HookURL)...)
	}
	return args
}

func (l Launch) Invocation(from Provenance) Invocation {
	return l.Resolve(from).Invocation
}

func (l Launch) MCPLeftOut() bool {
	if !l.ManagedMCP || l.Kind() == core.AgentCodex {
		return false
	}
	return l.MCPConfig != "" || l.Channel != "" && IsClaudeCommand(l.Command)
}

func (l Launch) CodexOverrides() []string {
	post := l.CodexPost
	if post == nil {
		post = codexPostCommand
	}
	out := append(CodexOverrides(l.ToolsURL, post), l.CodexMCP...)
	out = append(out, l.CodexConfig...)
	out = append(out, core.CodexNoTrack(l.NoTrack)...)
	if l.Effort != "" {
		out = append(out, CodexEffortOverride(l.Effort))
	}
	if l.Model != "" {
		out = append(out, CodexModelOverride(l.Model))
	}
	out = append(out, CodexMCPPermissions(l.AskMCP, l.DenyMCP)...)
	out = append(out, CodexMCPOverrides(l.MCPConfig)...)
	if l.Key.Codex != nil {
		p := *l.Key.Codex
		if p.Proxy {
			p.BaseURL = l.HookURL + ResponsesPath + "/v1"
		}
		out = append(out, p.Overrides()...)
	}
	if l.Restricted {
		for _, feature := range []string{"shell_tool", "multi_agent", "goals", "view_image", "apps", "plugins", "browser_use", "computer_use", "image_generation", "sleep_tool", "memories", "skill_search"} {
			out = append(out, "features."+feature+"=false")
		}
		out = append(out, `web_search="disabled"`, `sandbox_mode="read-only"`)
	}
	return out
}

func (l Launch) CodexArgs() string {
	var quoted []string
	for _, o := range l.CodexOverrides() {
		quoted = append(quoted, "-c "+shellQuote(o))
	}
	return strings.Join(quoted, " ") + " --no-daemon"
}

func defaultShell(fsys files.FS) string {
	if shell := fsys.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/sh"
}

func SessionExists(fsys files.FS, sessionID string) bool {
	if sessionID == "" {
		return false
	}
	dir := fsys.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := fsys.UserHomeDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(home, ".claude")
	}
	return len(TranscriptFiles(fsys, dir, sessionID+".jsonl")) > 0
}

func ResolveClaude(fsys files.FS) string {
	if p := fsys.Getenv("BENTO_CLAUDE"); p != "" {
		return p
	}
	if home, err := fsys.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "claude")
		if st, err := fsys.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := lookPath(fsys, "claude"); err == nil {
		return absIn(fsys, p)
	}
	return "claude"
}

func CanFork(kind core.AgentKind, command string, helper bool) bool {
	f, ok := ProviderFor(kind).(Forker)
	return ok && (helper || f.CanFork(Launch{AgentKind: kind, Command: command}))
}

func IsBareClaude(command string) bool {
	command = strings.TrimSpace(command)
	return command == "claude" || filepath.Base(command) == "claude" && !strings.ContainsAny(command, " \t")
}

func (l Launch) Settings() string {
	hooks := map[string]any{}
	for _, ev := range HookEvents {
		hooks[ev] = []map[string]any{{
			"hooks": []map[string]any{hookCommand(ev, postCommand(ev)+" || true")},
		}}
	}
	withRewake(hooks, rewakeCommand(rewakePost))
	report := postCommand(HookStatusLine)
	cmd := report
	user := l.userStatusLine()
	if l.MacSandbox != nil {
		user = l.MacSandbox.guard(user)
	}
	if own := statusLineOf(l.OwnSettings); own != "" {
		user = own
	}
	if user != "" {
		cmd = "__bento_in=$(cat); printf '%s' \"$__bento_in\" | " + report + "; printf '%s' \"$__bento_in\" | " + user
	}
	settings := map[string]any{
		"hooks":      hooks,
		"statusLine": map[string]any{"type": "command", "command": cmd},
	}
	mcpPermissions(settings, l.AskMCP, l.DenyMCP)
	repoAnswers(settings, l.RepoMCP)
	if l.Key.Ask {
		settings["apiKeyHelper"] = KeyHelper
	}
	if l.Key.Models != nil {
		gatewaySettings(settings, *l.Key.Models, l.Model)
	}
	if plainTheme(l.userTheme()) {
		settings["theme"] = "auto"
	}
	if l.OwnSettings != "" {
		if merged, err := mergeSettings(l.OwnSettings, settings); err == nil {
			settings = merged
		}
	}
	b, _ := json.Marshal(settings)
	return string(b)
}

type MacSandboxLine struct {
	Off     bool
	Scripts []statusline.Script
	Space   string
}

func (m MacSandboxLine) guard(cmd string) string {
	if m.Off || cmd == "" {
		return ""
	}
	if len(m.Scripts) == 0 {
		return cmd
	}
	var b strings.Builder
	b.WriteString("( ")
	for i, s := range m.Scripts {
		if i == 0 {
			b.WriteString("if")
		} else {
			b.WriteString(" elif")
		}
		b.WriteString(" [ ! -r " + statusline.Quote(s.Path) + " ]; then printf '%s' " + statusline.Quote(statusline.ScriptMissing(s.Tilde, statusline.Line{Space: m.Space})) + ";")
	}
	b.WriteString(" else " + cmd + "\n fi )")
	return b.String()
}

func SandboxSettings(helper string, askKey bool, ask, deny []string, repo mcp.Answers, line statusline.Line) string {
	hooks := map[string]any{}
	for _, ev := range HookEvents {
		hooks[ev] = []map[string]any{{
			"hooks": []map[string]any{hookCommand(ev, helper+" hook "+ev)},
		}}
	}
	withRewake(hooks, rewakeCommand(helper+" hook "+HookRewake+" 2>/dev/null"))
	settings := map[string]any{
		"hooks":      hooks,
		"statusLine": map[string]any{"type": "command", "command": statusline.SandboxCommand(helper, line)},
		"theme":      "auto",
	}
	mcpPermissions(settings, ask, deny)
	repoAnswers(settings, repo)
	if askKey {
		settings["apiKeyHelper"] = helper + " key"
	}
	b, _ := json.Marshal(settings)
	return string(b)
}

const AskWait = 24 * time.Hour

func hookCommand(event, command string) map[string]any {
	h := map[string]any{"type": "command", "command": command}
	if event == HookPermissionRequest {
		h["timeout"] = int(AskWait / time.Second)
	}
	return h
}

const RewakeWait = 30 * time.Second

func withRewake(hooks map[string]any, command string) {
	entry := map[string]any{"hooks": []map[string]any{{
		"type": "command", "command": command,
		"async": true, "asyncRewake": true, "timeout": int(RewakeWait / time.Second),
	}}}
	own, _ := hooks[HookSessionStart].([]map[string]any)
	hooks[HookSessionStart] = append([]map[string]any{entry}, own...)
}

var rewakePost = `curl -sf -m 5 -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/` + HookRewake + `" 2>/dev/null`

func rewakeCommand(post string) string {
	return `__bento_w=$(` + post + `); case "$__bento_w" in '` + RewakeMark + `'*) printf '%s\n' "${__bento_w#` + RewakeMark + `}" >&2; exit 2;; esac; exit 0`
}

func mcpPermissions(settings map[string]any, ask, deny []string) {
	perms := map[string]any{}
	if len(ask) > 0 {
		perms["ask"] = ask
	}
	if len(deny) > 0 {
		perms["deny"] = deny
	}
	if len(perms) > 0 {
		settings["permissions"] = perms
	}
}

const StrictMCPFlag = "--strict-mcp-config"

var RepoSettingsOff = []string{"--setting-sources", "user"}

func repoAnswers(settings map[string]any, repo mcp.Answers) {
	if len(repo.Disabled) > 0 {
		settings["disabledMcpjsonServers"] = repo.Disabled
	}
	if len(repo.Plugins) > 0 {
		off := map[string]bool{}
		for _, p := range repo.Plugins {
			off[p] = false
		}
		settings["enabledPlugins"] = off
	}
}

func postCommand(event string) string {
	switch event {
	case HookPermissionRequest:
		return `curl -sf -m ` + strconv.Itoa(int(AskWait/time.Second)) + ` -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/` + event + `" 2>/dev/null`
	case HookUserPromptSubmit:
		return promptCommand()
	case HookPreToolUse:
		return decisionCommand(event, "permissionDecision")
	case HookSessionStart, HookPostToolUse, HookPostToolUseFailure:
		return decisionCommand(event, "additionalContext")
	}
	return `curl -s -m 2 -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/` + event + `" >/dev/null 2>&1`
}

func decisionCommand(event string, keys ...string) string {
	var pattern []string
	for _, k := range keys {
		pattern = append(pattern, `*'"`+k+`"'*`)
	}
	return `__bento_out=$(curl -sf -m 2 -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/` + event + `" 2>/dev/null); case "$__bento_out" in ` + strings.Join(pattern, "|") + `) printf '%s' "$__bento_out";; esac`
}

func promptCommand() string {
	post := func(event, limit string) string {
		return `curl -sf -m ` + limit + ` -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/` + event + `"`
	}
	return `__bento_in=$(cat); __bento_out=$(printf '%s' "$__bento_in" | ` + post(HookUserPromptSubmit, "2") + ` 2>/dev/null); ` +
		`case $? in 0|22) ;; *) (printf '%s' "$__bento_in" | ` + post(HookPromptLate, strconv.Itoa(int(lateWait/time.Second))) + ` >/dev/null 2>&1 &) </dev/null >/dev/null 2>&1;; esac; ` +
		`case "$__bento_out" in *'"decision"'*|*'"additionalContext"'*) printf '%s' "$__bento_out";; esac`
}

const lateWait = 30 * time.Second

func (l Launch) userStatusLine() string {
	path := l.settingsPath()
	if path == "" {
		return ""
	}
	b, err := l.Files.ReadFile(path)
	if err != nil {
		return ""
	}
	var s struct {
		StatusLine struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if json.Unmarshal(b, &s) != nil || s.StatusLine.Type != "command" {
		return ""
	}
	return strings.TrimSpace(s.StatusLine.Command)
}

func (l Launch) settingsPath() string {
	if l.UserSettings != "" {
		return l.UserSettings
	}
	dir := l.Files.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := l.Files.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, "settings.json")
}

func plainTheme(theme string) bool {
	switch theme {
	case "", "dark", "light", "auto":
		return true
	}
	return false
}

func (l Launch) userTheme() string {
	if theme := readTheme(l.Files, l.settingsPath()); theme != "" {
		return theme
	}
	path := l.ClaudeConfig
	if path == "" {
		if dir := l.Files.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			path = filepath.Join(dir, ".claude.json")
		} else if home, err := l.Files.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".claude.json")
		}
	}
	return readTheme(l.Files, path)
}

func readTheme(fsys files.FS, path string) string {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return ""
	}
	var s struct {
		Theme string `json:"theme"`
	}
	if json.Unmarshal(b, &s) != nil {
		return ""
	}
	return s.Theme
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func Title(prompt string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
	line = strings.Join(strings.Fields(line), " ")
	const max = 32
	if len(line) > max {
		cut := strings.LastIndex(line[:max], " ")
		if cut < max/2 {
			cut = max
		}
		line = strings.TrimRight(line[:cut], " ,.;:") + "…"
	}
	return line
}

func SkipsPermissions(command string) bool {
	for _, flag := range []string{"--dangerously-skip-permissions", "bypassPermissions", "--dangerously-bypass-approvals-and-sandbox", "--yolo"} {
		if strings.Contains(command, flag) {
			return true
		}
	}
	return false
}

func LookPath(fsys files.FS, name string) (string, error) { return lookPath(fsys, name) }

func lookPath(fsys files.FS, name string) (string, error) {
	for _, dir := range filepath.SplitList(fsys.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if st, err := fsys.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s: not found in the world's PATH", name)
}

func absIn(fsys files.FS, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	wd, err := fsys.Getwd()
	if err != nil {
		return p
	}
	return filepath.Join(wd, p)
}

const (
	minCompactWindow = 100_000
	unknownWindow    = 1_000_000
)

func gatewaySettings(settings map[string]any, g core.Gateway, start string) {
	env := map[string]any{}
	var options []map[string]any
	windows := map[string]any{}
	window := func(name string) {
		if w := g.ContextOf(name); w >= minCompactWindow && w < unknownWindow {
			windows[name] = map[string]any{"autoCompactWindow": w}
		}
	}
	for _, s := range g.ClaudeSlots() {
		if s.Model == "" {
			continue
		}
		env[s.Var] = s.Model
		options = append(options, map[string]any{"model": strings.ToLower(s.Name), "label": s.Name, "description": s.Model})
		window(s.Model)
	}
	for _, m := range g.Models {
		options = append(options, map[string]any{"model": m.ID, "label": m.ID})
		window(m.ID)
	}
	if start != "" {
		if w := g.ContextOf(g.Named(start)); w > 0 && w < unknownWindow {
			env["CLAUDE_CODE_MAX_CONTEXT_TOKENS"] = strconv.Itoa(w)
		}
	}
	if len(env) > 0 {
		settings["env"] = env
	}
	if len(options) > 0 {
		settings["modelPicker"] = map[string]any{"options": options, "replaceBuiltInOptions": true}
	}
	if len(windows) > 0 {
		settings["modelSettings"] = windows
	}
}
