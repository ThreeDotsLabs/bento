package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/pelletier/go-toml/v2"
)

func PrepareCodexHome(fsys files.FS, source string, swapped map[string]bool) (string, func(), error) {
	return prepareCodexHome(fsys, source, swapped, true, "")
}

func PrepareCodexHomeTimed(fsys files.FS, source string, swapped map[string]bool, times string) (string, func(), error) {
	return prepareCodexHome(fsys, source, swapped, true, times)
}

func prepareCodexHome(fsys files.FS, source string, swapped map[string]bool, back bool, times string) (string, func(), error) {
	if source == "" {
		return "", nil, errors.New("Codex's source configuration home is missing")
	}
	home, err := fsys.MkdirTemp("", "bento-codex-home-")
	if err != nil {
		return "", nil, fmt.Errorf("making Codex's private configuration: %w", err)
	}
	var gave []byte
	var look *codexLook
	removeHome := func() { _ = fsys.RemoveAll(home) }
	fail := func(err error) (string, func(), error) { removeHome(); return "", nil, err }
	cleanup := func() {
		if back && gave != nil {
			seen := look.stop()
			if err := codexSettingsBack(fsys, filepath.Join(home, "config.toml"), filepath.Join(source, "config.toml"), gave, times, seen); err != nil {
				log.Printf("settings that come back: Codex's config.toml stays as it is: %v", err)
			}
		}
		removeHome()
	}
	configs := []string{"config.toml"}
	profiles, err := fsys.Glob(filepath.Join(source, "*.config.toml"))
	if err != nil {
		return fail(err)
	}
	for _, p := range profiles {
		configs = append(configs, filepath.Base(p))
	}
	trustMoves := map[string]string{}
	canonicalHome, _ := fsys.EvalSymlinks(home)
	if canonicalHome == "" {
		canonicalHome = home
	}
	for _, name := range append(append([]string(nil), configs...), "hooks.json") {
		original := filepath.Join(source, name)
		trustMoves[original] = filepath.Join(canonicalHome, name)
		if canonical, err := fsys.EvalSymlinks(original); err == nil {
			trustMoves[canonical] = filepath.Join(canonicalHome, name)
		}
	}
	for _, name := range configs {
		data, err := fsys.ReadFile(filepath.Join(source, name))
		if errors.Is(err, os.ErrNotExist) {
			if name != "config.toml" {
				continue
			}
			data, err = nil, nil
		}
		if err != nil {
			return fail(fmt.Errorf("reading Codex's %s: %w", name, err))
		}
		data, err = privateCodexConfig(data, swapped)
		if err != nil {
			return fail(fmt.Errorf("preparing Codex's %s: %w", name, err))
		}
		data, err = moveCodexHookTrust(data, trustMoves)
		if err != nil {
			return fail(err)
		}
		if err := fsys.WriteFile(filepath.Join(home, name), data, 0o600); err != nil {
			return fail(err)
		}
		if name == "config.toml" {
			gave = data
		}
	}
	if data, err := fsys.ReadFile(filepath.Join(source, "hooks.json")); err == nil {
		if err := fsys.WriteFile(filepath.Join(home, "hooks.json"), data, 0o600); err != nil {
			return fail(err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	for _, name := range []string{"AGENTS.md", "skills", "rules", "prompts", "plugins", "hooks", "models_cache.json"} {
		path := filepath.Join(source, name)
		if _, err := fsys.Stat(path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return fail(err)
		}
		if err := fsys.Symlink(path, filepath.Join(home, name)); err != nil {
			return fail(err)
		}
	}
	for _, name := range []string{"sessions", "archived_sessions"} {
		path := filepath.Join(source, name)
		if err := fsys.MkdirAll(path, 0o700); err != nil {
			return fail(err)
		}
		if err := fsys.Symlink(path, filepath.Join(home, name)); err != nil {
			return fail(err)
		}
	}
	for _, name := range []string{"session_index.jsonl", "history.jsonl"} {
		path := filepath.Join(source, name)
		f, err := fsys.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600)
		if err != nil {
			return fail(err)
		}
		if err := f.Close(); err != nil {
			return fail(err)
		}
		if err := fsys.Symlink(path, filepath.Join(home, name)); err != nil {
			return fail(err)
		}
	}
	if back && gave != nil {
		look = lookAtCodexConfig(fsys, filepath.Join(home, "config.toml"))
	}
	return home, cleanup, nil
}

func PrepareCodexRestrictedHome(fsys files.FS, source string) (string, func(), error) {
	home, cleanup, err := prepareCodexHome(fsys, source, nil, false, "")
	if err != nil {
		return "", nil, err
	}
	fail := func(err error) (string, func(), error) { cleanup(); return "", nil, err }
	data, err := fsys.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil {
		return fail(err)
	}
	var cfg map[string]any
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return fail(err)
	}
	safe := map[string]any{"cli_auth_credentials_store": "file"}
	for _, key := range []string{"model", "model_reasoning_effort", "model_reasoning_summary", "model_verbosity"} {
		if value, ok := cfg[key]; ok {
			safe[key] = value
		}
	}
	if tui, ok := cfg["tui"].(map[string]any); ok {
		selected := map[string]any{}
		for _, key := range []string{"theme", "animations", "terminal_title", "status_line", "alternate_screen", "notifications", "notification_method", "show_tooltips", "show_startup_tooltips"} {
			if value, ok := tui[key]; ok {
				selected[key] = value
			}
		}
		if len(selected) > 0 {
			safe["tui"] = selected
		}
	}
	data, err = toml.Marshal(safe)
	if err != nil {
		return fail(err)
	}
	if err := fsys.WriteFile(filepath.Join(home, "config.toml"), data, 0o600); err != nil {
		return fail(err)
	}
	profiles, err := fsys.Glob(filepath.Join(home, "*.config.toml"))
	if err != nil {
		return fail(err)
	}
	for _, path := range profiles {
		if err := fsys.Remove(path); err != nil {
			return fail(err)
		}
	}
	for _, name := range []string{"skills", "plugins", "prompts", "rules", "hooks", "hooks.json"} {
		if err := fsys.Remove(filepath.Join(home, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(err)
		}
	}
	return home, cleanup, nil
}

func moveCodexHookTrust(data []byte, moves map[string]string) ([]byte, error) {
	var cfg map[string]any
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	hooks, _ := cfg["hooks"].(map[string]any)
	state, _ := hooks["state"].(map[string]any)
	for key, value := range state {
		for original, destination := range moves {
			if strings.HasPrefix(key, original+":") {
				state[destination+strings.TrimPrefix(key, original)] = value
				delete(state, key)
				break
			}
		}
	}
	return toml.Marshal(cfg)
}

func privateCodexConfig(data []byte, swapped map[string]bool) ([]byte, error) {
	cfg := map[string]any{}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	var clean func(map[string]any)
	clean = func(table map[string]any) {
		if servers, ok := table["mcp_servers"].(map[string]any); ok {
			for name := range servers {
				if swapped[name] {
					delete(servers, name)
				}
			}
		}
		if providers, ok := table["model_providers"].(map[string]any); ok {
			for _, value := range providers {
				if p, ok := value.(map[string]any); ok {
					for _, key := range []string{"auth", "env_key", "experimental_bearer_token", "http_headers", "env_http_headers"} {
						delete(p, key)
					}
				}
			}
		}
		for key, value := range table {
			if child, ok := value.(map[string]any); ok && key != "model_providers" && key != "mcp_servers" {
				clean(child)
			}
		}
	}
	clean(cfg)
	delete(cfg, "forced_login_method")
	delete(cfg, "forced_chatgpt_workspace_id")
	cfg["cli_auth_credentials_store"] = "file"
	b, err := toml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return []byte(strings.TrimSpace(string(b)) + "\n"), nil
}

func ScrubCodexHomeMCP(fsys files.FS, home string, swapped map[string]bool) error {
	root, err := files.OpenFenced(fsys, home)
	if err != nil {
		return err
	}
	defer root.Close()
	names, err := fs.Glob(root.FS(), "*.config.toml")
	if err != nil {
		return err
	}
	for _, name := range append(names, "config.toml") {
		info, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errors.New("Codex's private configuration unexpectedly links to another file")
		}
		data, err := files.ReadIn(root, name, maxPrivateConfig)
		if err != nil {
			return err
		}
		data, err = privateCodexConfig(data, swapped)
		if err != nil {
			return err
		}
		if err := files.Replace(root, name, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}
