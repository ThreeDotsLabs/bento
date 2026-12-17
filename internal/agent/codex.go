package agent

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
)

const (
	HookSessionStart = hookevent.SessionStart
	HookInterrupt    = hookevent.Interrupt
)

var CodexHookEvents = hookevent.Codex

var codexHookKeys = map[string]string{
	HookSessionStart:      "session_start",
	HookUserPromptSubmit:  "user_prompt_submit",
	HookPreToolUse:        "pre_tool_use",
	HookPostToolUse:       "post_tool_use",
	HookPermissionRequest: "permission_request",
	HookStop:              "stop",
	HookSessionEnd:        "session_end",
	HookSubagentStart:     "subagent_start",
	HookSubagentStop:      "subagent_stop",
	HookInterrupt:         "interrupt",
	"PreCompact":          "pre_compact",
	"PostCompact":         "post_compact",
}

const codexSessionFlagsSource = "/<session-flags>/config.toml"

func codexHookTimeout(event string) (set, effective int) {
	switch event {
	case HookPreToolUse:
		return int(AskWait.Seconds()) + 10, int(AskWait.Seconds()) + 10
	case HookSessionEnd, HookInterrupt:
		return 3, 3
	}
	return 0, 600
}

func codexPostCommand(event string) string {
	if event != HookPreToolUse {
		return postCommand(event)
	}
	return `curl -sf -m ` + itoa(int(AskWait.Seconds())) + ` -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/PreToolUse" 2>/dev/null || printf '%s\n' ` + shellQuote(codexUnconfirmed)
}

const codexUnconfirmed = `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"bento could not confirm permission; reconnect or restart the agent before trying again"}}`

func CodexOverrides(toolsURL string, post func(event string) string) []string {
	var out, state []string
	for _, ev := range CodexHookEvents {
		cmd := post(ev) + " || true"
		set, effective := codexHookTimeout(ev)
		handler := `{type="command",command=` + tomlString(cmd)
		if set > 0 {
			handler += `,timeout=` + itoa(set)
		}
		handler += "}"
		out = append(out, "hooks."+ev+"=[{hooks=["+handler+"]}]")
		key := codexSessionFlagsSource + ":" + codexHookKeys[ev] + ":0:0"
		state = append(state, tomlString(key)+"={trusted_hash="+tomlString(CodexHookHash(ev, cmd, effective))+"}")
	}
	out = append(out, "hooks.state={"+strings.Join(state, ",")+"}")
	out = append(out, codexTitleOverride)
	if toolsURL != "" {
		name := "mcp_servers." + CodexMCPAlias("bento", toolsURL)
		out = append(out, name+".url="+tomlString(toolsURL))
		out = append(out, name+`.default_tools_approval_mode="approve"`)
		out = append(out, name+".tool_timeout_sec="+itoa(int(CodexToolTimeout/time.Second)))
	}
	return out
}

func CodexMCPOff(servers []string, off func(name string) bool, offTools func(name string) []string) []string {
	var out []string
	for _, name := range servers {
		key := "mcp_servers." + tomlKey(name)
		if off(name) {
			out = append(out, key+".enabled=false")
			continue
		}
		tools := offTools(name)
		if len(tools) == 0 {
			continue
		}
		quoted := make([]string, len(tools))
		for i, t := range tools {
			quoted[i] = tomlString(t)
		}
		out = append(out, key+".disabled_tools=["+strings.Join(quoted, ",")+"]")
	}
	return out
}

func tomlKey(k string) string {
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return tomlString(k)
		}
	}
	return k
}

const CodexToolTimeout = core.AwayAfter + time.Minute

const codexTitleOverride = `tui.terminal_title=["app-name","thread-name"]`

func CodexTitle(title string) (name string, up bool) {
	var parts []string
	for _, part := range strings.Split(title, " | ") {
		part = strings.TrimSpace(strings.TrimFunc(part, func(r rune) bool {
			return r == ' ' || r >= 0x2800 && r <= 0x28ff
		}))
		if part != "" {
			parts = append(parts, part)
		}
	}
	title = strings.Join(parts, " | ")
	if title == "" {
		return "", false
	}
	if title == "codex" {
		return "", true
	}
	if rest, ok := strings.CutPrefix(title, "codex | "); ok {
		return strings.TrimSpace(rest), true
	}
	return title, true
}

func CodexHookHash(event, command string, timeout int) string {
	identity := map[string]any{
		"event_name": codexHookKeys[event],
		"hooks": []map[string]any{{
			"type":    "command",
			"command": command,
			"timeout": timeout,
			"async":   false,
		}},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(identity)
	sum := sha256.Sum256(bytes.TrimRight(buf.Bytes(), "\n"))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				b.WriteString(hex.EncodeToString([]byte{byte(r)}))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func CodexHome(fsys files.FS) string {
	if dir := fsys.Getenv("CODEX_HOME"); dir != "" {
		return dir
	}
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

func CodexSessionExists(fsys files.FS, home, sessionID string) bool {
	if sessionID == "" || home == "" {
		return false
	}
	for _, pattern := range []string{
		filepath.Join(home, "sessions", "*", "*", "*", "rollout-*-"+sessionID+".jsonl"),
		filepath.Join(home, "sessions", "*", "*", "*", "rollout-*-"+sessionID+"_*.jsonl"),
		filepath.Join(home, "archived_sessions", "rollout-*-"+sessionID+".jsonl"),
	} {
		if matches, err := fsys.Glob(pattern); err == nil && len(matches) > 0 {
			return true
		}
	}
	return CodexThreadName(fsys, home, sessionID) != "" || codexIndexed(fsys, home, sessionID)
}

func codexIndexed(fsys files.FS, home, sessionID string) bool {
	found := false
	scanCodexIndex(fsys, home, func(id, _ string) {
		if id == sessionID {
			found = true
		}
	})
	return found
}

func CodexThreadName(fsys files.FS, home, sessionID string) string {
	name := ""
	scanCodexIndex(fsys, home, func(id, n string) {
		if id == sessionID && n != "" {
			name = n
		}
	})
	return name
}

const maxCodexIndex = 64 << 20

func scanCodexIndex(fsys files.FS, home string, visit func(id, name string)) {
	if home == "" {
		return
	}
	r, err := fsys.OpenRoot(home)
	if err != nil {
		return
	}
	defer r.Close()
	fr, err := files.Fence(r)
	if err != nil {
		return
	}
	defer fr.Close()
	f, err := files.OpenPlain(fr, "session_index.jsonl")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, maxCodexIndex))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e struct {
			ID   string `json:"id"`
			Name string `json:"thread_name"`
		}
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.ID != "" {
			visit(e.ID, e.Name)
		}
	}
}

func SessionExistsFor(fsys files.FS, kind core.AgentKind, sessionID string) bool {
	return ProviderFor(kind).SessionExists(fsys, sessionID)
}

func ResolveCodex(fsys files.FS) string {
	if p := fsys.Getenv("BENTO_CODEX"); p != "" {
		return p
	}
	if home, err := fsys.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "codex")
		if st, err := fsys.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := lookPath(fsys, "codex"); err == nil {
		return absIn(fsys, p)
	}
	return "codex"
}

func IsBareCodex(command string) bool {
	command = strings.TrimSpace(command)
	return command == "codex" || filepath.Base(command) == "codex" && !strings.ContainsAny(command, " \t")
}

func PatchFiles(patch string) []string {
	var files []string
	seen := map[string]bool{}
	for line := range strings.Lines(patch) {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"*** Update File:", "*** Add File:", "*** Delete File:"} {
			if rest, ok := strings.CutPrefix(line, prefix); ok {
				if f := strings.TrimSpace(rest); f != "" && !seen[f] {
					seen[f] = true
					files = append(files, f)
				}
			}
		}
	}
	return files
}
