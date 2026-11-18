package main

import (
	"fmt"
	"os"
	"strings"
)

func inheritedFromAgent(env []string) []string {
	agent := false
	for _, kv := range env {
		switch key, _, _ := strings.Cut(kv, "="); key {
		case "BENTO_PANE_ID", "CLAUDECODE", "CODEX_CI", "CODEX_THREAD_ID":
			agent = true
		}
	}
	if !agent {
		return nil
	}
	var drop []string
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		switch {
		case key == "NO_COLOR", key == "FORCE_COLOR", key == "TERM", key == "COLORTERM",
			key == "TERM_PROGRAM", key == "TERM_PROGRAM_VERSION",
			key == "LANG", key == "LC_ALL", key == "LC_CTYPE",
			key == "PAGER", key == "GIT_PAGER", key == "GH_PAGER":
		case strings.HasPrefix(key, "CODEX_"),
			key == "CLAUDECODE", key == "CLAUDE_CODE_CHILD_SESSION", key == "CLAUDE_CODE_ENTRYPOINT", key == "CLAUDE_CODE_SSE_PORT":
		case strings.HasPrefix(key, "BENTO_") && key != "BENTO_CLAUDE" && key != "BENTO_CODEX" && key != "BENTO_TRACE":
		default:
			continue
		}
		drop = append(drop, key)
	}
	return drop
}

func dropInheritedFromAgent() error {
	for _, key := range inheritedFromAgent(macFiles.Environ()) {
		if err := os.Unsetenv(key); err != nil {
			return fmt.Errorf("unsetting %s: %w", key, err)
		}
	}
	return nil
}

func adoptShellEnv(env []string) {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			_ = os.Setenv(k, v)
		}
	}
}
