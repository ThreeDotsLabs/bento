package agent

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/pelletier/go-toml/v2"
)

func CodexHooksPath(home string) string { return filepath.Join(home, "hooks.json") }

func CodexConfigPath(home string) string { return filepath.Join(home, "config.toml") }

func InstallCodexHooks(fsys files.FS, home, binary string) (bool, error) {
	hooksPath := CodexHooksPath(home)
	settings, err := readSettings(fsys, hooksPath)
	if err != nil {
		return false, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	command := binary + HookCommandSuffix
	changed := false
	trust := map[string]string{}
	for _, ev := range CodexHookEvents {
		entries, _ := hooks[ev].([]any)
		if !hasOurHook(entries) {
			handler := map[string]any{"type": "command", "command": command}
			if set, _ := codexHookTimeout(ev); set > 0 {
				handler["timeout"] = set
			}
			entries = append(entries, map[string]any{"hooks": []any{handler}})
			hooks[ev] = entries
			changed = true
		}
		for i, e := range entries {
			if isOurHook(e) {
				cmd, timeout := ourHook(ev, e)
				key := fmt.Sprintf("%s:%s:%d:0", hooksPath, codexHookKeys[ev], i)
				trust[key] = CodexHookHash(ev, cmd, timeout)
			}
		}
	}
	if changed {
		settings["hooks"] = hooks
		if err := writeSettings(fsys, hooksPath, settings); err != nil {
			return false, err
		}
	}
	trusted, err := trustCodexHooks(fsys, CodexConfigPath(home), trust)
	if err != nil {
		return changed, err
	}
	return changed || trusted, nil
}

func UninstallCodexHooks(fsys files.FS, home string) (bool, error) {
	return UninstallHooks(fsys, CodexHooksPath(home))
}

func ourHook(event string, entry any) (command string, timeout int) {
	m, _ := entry.(map[string]any)
	inner, _ := m["hooks"].([]any)
	for _, h := range inner {
		hm, _ := h.(map[string]any)
		cmd, _ := hm["command"].(string)
		if !strings.HasSuffix(cmd, HookCommandSuffix) {
			continue
		}
		_, timeout = codexHookTimeout(event)
		if event == HookSessionEnd || event == HookInterrupt {
			timeout = 1
		}
		if t, ok := hm["timeout"].(float64); ok && t > 0 {
			timeout = int(t)
		} else if t, ok := hm["timeout"].(int); ok && t > 0 {
			timeout = t
		}
		return cmd, timeout
	}
	return "", 0
}

func trustCodexHooks(fsys files.FS, path string, trust map[string]string) (bool, error) {
	b, err := fsys.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	var doc struct {
		Hooks struct {
			State map[string]struct {
				TrustedHash string `toml:"trusted_hash"`
			} `toml:"state"`
		} `toml:"hooks"`
	}
	if len(bytes.TrimSpace(b)) > 0 {
		if err := toml.Unmarshal(b, &doc); err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}
	var add strings.Builder
	keys := make([]string, 0, len(trust))
	for k := range trust {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if st, ok := doc.Hooks.State[key]; ok && st.TrustedHash == trust[key] {
			continue
		}
		if _, ok := doc.Hooks.State[key]; ok {
			continue
		}
		fmt.Fprintf(&add, "\n[hooks.state.%s]\ntrusted_hash = %s\n", tomlString(key), tomlString(trust[key]))
	}
	if add.Len() == 0 {
		return false, nil
	}
	out := b
	if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	out = append(out, add.String()...)
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp := path + ".bento-tmp"
	if err := fsys.WriteFile(tmp, out, 0o600); err != nil {
		return false, err
	}
	return true, fsys.Rename(tmp, path)
}
