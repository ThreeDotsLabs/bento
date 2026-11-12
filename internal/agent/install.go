package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const HookCommandSuffix = " hook"

var InstalledHookEvents = append([]string{"SessionStart"}, HookEvents...)

func UserSettingsPath(fsys files.FS) (string, error) {
	dir := fsys.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := fsys.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, "settings.json"), nil
}

func InstallHooks(fsys files.FS, path, binary string) (bool, error) {
	settings, err := readSettings(fsys, path)
	if err != nil {
		return false, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	command := binary + HookCommandSuffix
	changed := false
	for _, ev := range InstalledHookEvents {
		entries, _ := hooks[ev].([]any)
		if hasOurHook(entries) {
			continue
		}
		entries = append(entries, map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": command}},
		})
		hooks[ev] = entries
		changed = true
	}
	if !changed {
		return false, nil
	}
	settings["hooks"] = hooks
	return true, writeSettings(fsys, path, settings)
}

func UninstallHooks(fsys files.FS, path string) (bool, error) {
	settings, err := readSettings(fsys, path)
	if err != nil {
		return false, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	changed := false
	for ev, raw := range hooks {
		entries, _ := raw.([]any)
		kept := make([]any, 0, len(entries))
		for _, e := range entries {
			if isOurHook(e) {
				changed = true
				continue
			}
			kept = append(kept, e)
		}
		if len(kept) == 0 {
			delete(hooks, ev)
		} else {
			hooks[ev] = kept
		}
	}
	if !changed {
		return false, nil
	}
	if len(hooks) == 0 {
		delete(settings, "hooks")
	}
	return true, writeSettings(fsys, path, settings)
}

func hasOurHook(entries []any) bool {
	for _, e := range entries {
		if isOurHook(e) {
			return true
		}
	}
	return false
}

func isOurHook(entry any) bool {
	m, _ := entry.(map[string]any)
	inner, _ := m["hooks"].([]any)
	for _, h := range inner {
		hm, _ := h.(map[string]any)
		if cmd, _ := hm["command"].(string); strings.HasSuffix(cmd, HookCommandSuffix) && strings.Contains(cmd, "bento") {
			return true
		}
	}
	return false
}

func readSettings(fsys files.FS, path string) (map[string]any, error) {
	settings := map[string]any{}
	b, err := fsys.ReadFile(path)
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return settings, nil
	}
	if err := json.Unmarshal(b, &settings); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return settings, nil
}

func writeSettings(fsys files.FS, path string, settings map[string]any) error {
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".bento-tmp"
	if err := fsys.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return fsys.Rename(tmp, path)
}

func RunHook(stdin io.Reader, getenv func(string) string) {
	base := getenv("BENTO_HOOK_URL")
	if base == "" || getenv("BENTO_HOOKS") == "http" {
		return
	}
	body, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
	if err != nil {
		return
	}
	var p struct {
		HookEventName string `json:"hook_event_name"`
	}
	_ = json.Unmarshal(body, &p)
	event := p.HookEventName
	if event == "" {
		event = "hook"
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post(base+"/"+event, "application/json", bytes.NewReader(body))
	if err == nil {
		resp.Body.Close()
	}
}
