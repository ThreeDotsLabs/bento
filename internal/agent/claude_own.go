package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/junegunn/go-shellwords"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

const maxOwnSettings = 4 << 20

func ClaudeWithArgs(command string) (program string, own []string, ok bool) {
	p := shellwords.NewParser()
	p.ParseEnv, p.ParseBacktick = false, false
	args, err := p.Parse(command)
	if err != nil || p.Position != -1 || len(args) < 2 || filepath.Base(args[0]) != "claude" {
		return "", nil, false
	}
	return args[0], args[1:], true
}

func ClaudeCommandLine(args []string) string {
	line := "claude"
	for _, a := range args {
		line += " " + shellQuote(a)
	}
	return line
}

func IsClaudeCommand(command string) bool {
	if IsBareClaude(command) {
		return true
	}
	_, _, ok := ClaudeWithArgs(command)
	return ok
}

func HasOwnSettings(command string) bool {
	_, own, ok := ClaudeWithArgs(command)
	return ok && hasFlag(own, "--settings")
}

const OwnSettingsWords = "Your --settings and bento's hooks go to claude as one --settings: Claude Code reads only the last one it's given, so bento merges its hooks into yours. If bento can't read your file, it passes yours alone and the agent's tab shows no status."

func (l Launch) WithOwnArgs(own []string) (Launch, []string) {
	if ClaudeResumes(own) {
		l.UserSession = true
	}
	if hasFlag(own, "--effort") {
		l.Effort, l.EffortFrom = "", ""
	}
	if hasFlag(own, "--permission-mode") {
		l.PermissionMode = ""
	}
	if l.Model != "" {
		own = WithoutOwnModel(core.AgentClaude, own)
	}
	value, rest, found := takeFlag(own, "--settings")
	if !found {
		return l, own
	}
	text, err := l.readOwnSettings(value)
	if err != nil {
		l.NoSettings = true
		return l, own
	}
	l.OwnSettings = text
	return l, rest
}

func (l Launch) OwnSettingsProblem() string {
	_, own, ok := ClaudeWithArgs(l.Command)
	if !ok {
		return ""
	}
	value, _, found := takeFlag(own, "--settings")
	if !found {
		return ""
	}
	if _, err := l.readOwnSettings(value); err != nil {
		return err.Error()
	}
	return ""
}

func (l Launch) readOwnSettings(value string) (string, error) {
	if l.OwnSettingsIn != "" {
		return readOwnSettingsIn(l.Files, l.OwnSettingsIn, l.Dir, value)
	}
	return ReadOwnSettings(l.Files, l.Dir, value)
}

func readOwnSettingsIn(fsys files.FS, root, dir, value string) (string, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "{") {
		return ReadOwnSettings(fsys, dir, value)
	}
	if st, err := fsys.Stat(root); !filepath.IsAbs(root) || err != nil || !st.IsDir() {
		return "", fmt.Errorf("bento can't read your --settings %s: in a sandbox it reads only a file inside the worktree, and the worktree's folder isn't there", value)
	}
	outside := fmt.Errorf("bento can't read your --settings %s: in a sandbox it reads only a file inside the worktree, %s", value, root)
	if value == "~" || strings.HasPrefix(value, "~/") {
		return "", outside
	}
	path := value
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	name, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(name) {
		return "", outside
	}
	b, err := files.ReadUnder(fsys, root, name, maxOwnSettings)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, files.ErrNotAFile) {
			return "", outside
		}
		return "", fmt.Errorf("bento can't read your --settings %s", value)
	}
	return ownSettingsObject(string(b), value)
}

func ReadOwnSettings(fsys files.FS, dir, value string) (string, error) {
	value = strings.TrimSpace(value)
	text := value
	if !strings.HasPrefix(value, "{") {
		path := value
		if path == "~" || strings.HasPrefix(path, "~/") {
			home, err := fsys.UserHomeDir()
			if err != nil {
				return "", err
			}
			path = filepath.Join(home, strings.TrimPrefix(path, "~"))
		} else if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		b, err := fsys.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("bento can't read your --settings %s", value)
		}
		text = string(b)
	}
	return ownSettingsObject(text, value)
}

func ownSettingsObject(text, value string) (string, error) {
	var obj map[string]any
	if json.Unmarshal([]byte(text), &obj) != nil || obj == nil {
		return "", fmt.Errorf("your --settings %s isn't a JSON object", value)
	}
	return text, nil
}

func mergeSettings(own string, ours map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal([]byte(own), &out); err != nil || out == nil {
		return nil, errors.New("not a JSON object")
	}
	hooks, _ := out["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	theirs, _ := ours["hooks"].(map[string]any)
	for ev, entries := range theirs {
		mine, _ := hooks[ev].([]any)
		hooks[ev] = append(mine, toAnySlice(entries)...)
	}
	out["hooks"] = hooks
	ownLine := statusLineOf(own)
	out["statusLine"] = ours["statusLine"]
	if sl, ok := ours["statusLine"].(map[string]any); ok && ownLine != "" {
		if cmd, ok := statusline.WithUser(fmt.Sprint(sl["command"]), ownLine); ok {
			out["statusLine"] = map[string]any{"type": "command", "command": cmd}
		}
	}
	if perms, ok := ours["permissions"].(map[string]any); ok {
		mine, _ := out["permissions"].(map[string]any)
		if mine == nil {
			mine = map[string]any{}
		}
		for _, kind := range []string{"ask", "deny"} {
			list, _ := mine[kind].([]any)
			for _, r := range toAnySlice(perms[kind]) {
				if !slices.Contains(list, r) {
					list = append(list, r)
				}
			}
			if len(list) > 0 {
				mine[kind] = list
			}
		}
		out["permissions"] = mine
	}
	if helper, ok := ours["apiKeyHelper"]; ok {
		out["apiKeyHelper"] = helper
	}
	for _, key := range []string{"env", "modelSettings"} {
		theirs, _ := ours[key].(map[string]any)
		if len(theirs) == 0 {
			continue
		}
		mine, _ := out[key].(map[string]any)
		if mine == nil {
			mine = map[string]any{}
		}
		maps.Copy(mine, theirs)
		out[key] = mine
	}
	for _, key := range []string{"modelPicker", noWarningKey} {
		if v, ok := ours[key]; ok {
			out[key] = v
		}
	}
	if _, has := out["theme"]; !has {
		if theme, ok := ours["theme"]; ok {
			out["theme"] = theme
		}
	}
	return out, nil
}

func statusLineOf(settings string) string {
	var s struct {
		StatusLine struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if json.Unmarshal([]byte(settings), &s) != nil || s.StatusLine.Type != "command" {
		return ""
	}
	return strings.TrimSpace(s.StatusLine.Command)
}

func toAnySlice(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	var out []any
	_ = json.Unmarshal(b, &out)
	return out
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if name, _, _ := strings.Cut(a, "="); name == flag {
			return true
		}
	}
	return false
}

func takeFlag(args []string, flag string) (value string, rest []string, found bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == flag && i+1 < len(args):
			value, found = args[i+1], true
			i++
		case strings.HasPrefix(a, flag+"="):
			value, found = strings.TrimPrefix(a, flag+"="), true
		default:
			rest = append(rest, a)
		}
	}
	return value, rest, found
}

func MergeSettings(own, ours string) (string, error) {
	var o map[string]any
	if json.Unmarshal([]byte(ours), &o) != nil || o == nil {
		return "", errors.New("bento's settings aren't a JSON object")
	}
	merged, err := mergeSettings(own, o)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(merged)
	return string(b), nil
}

func MergeSettingsArgs(fsys files.FS, dir string, argv []string) (out []string, problem string) {
	var at []int
	for i := 1; i+1 < len(argv); i++ {
		if argv[i] == "--settings" {
			at = append(at, i)
		}
	}
	if len(at) < 2 {
		return argv, ""
	}
	first, last := at[0], at[len(at)-1]
	var ours map[string]any
	if json.Unmarshal([]byte(argv[last+1]), &ours) != nil || ours == nil {
		return argv, ""
	}
	out = slices.Clone(argv)
	out = slices.Delete(out, last, last+2)
	own, err := ReadOwnSettings(fsys, dir, argv[first+1])
	if err != nil {
		return out, err.Error()
	}
	merged, err := mergeSettings(own, ours)
	if err != nil {
		return out, err.Error()
	}
	b, _ := json.Marshal(merged)
	out[first+1] = string(b)
	return out, ""
}
