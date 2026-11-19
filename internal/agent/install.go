package agent

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const HookCommandSuffix = " hook"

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

func OldHooks(fsys files.FS, path string) string {
	b, err := fsys.ReadFile(path)
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return ""
	}
	var settings map[string]any
	if json.Unmarshal(b, &settings) != nil {
		return ""
	}
	hooks, _ := settings["hooks"].(map[string]any)
	for _, ev := range slices.Sorted(maps.Keys(hooks)) {
		entries, _ := hooks[ev].([]any)
		for _, e := range entries {
			if cmd := ourHookCommand(e); cmd != "" {
				return strings.TrimSuffix(cmd, HookCommandSuffix)
			}
		}
	}
	return ""
}

func ourHookCommand(entry any) string {
	m, _ := entry.(map[string]any)
	inner, _ := m["hooks"].([]any)
	for _, h := range inner {
		hm, _ := h.(map[string]any)
		if cmd, _ := hm["command"].(string); strings.HasSuffix(cmd, HookCommandSuffix) && strings.Contains(cmd, "bento") {
			return cmd
		}
	}
	return ""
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
