package agent

import "path/filepath"

func CodexHooksPath(home string) string { return filepath.Join(home, "hooks.json") }

func CodexConfigPath(home string) string { return filepath.Join(home, "config.toml") }
