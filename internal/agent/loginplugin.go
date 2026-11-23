package agent

import (
	"path/filepath"
	"strings"
)

const LoginCommand = "/bento:login"

const LoginBlocked = "bento opened its sign-in."

const PluginName = "bento"

const SandboxPluginDir = "/tmp/bento/claude-plugin"

func PluginFiles() map[string]string {
	return map[string]string{
		filepath.Join(".claude-plugin", "plugin.json"): `{"name":"` + PluginName + `","version":"1.0.0","description":"bento's own commands for Claude Code: /login signs in through bento."}` + "\n",
		filepath.Join("commands", "login.md"): "---\ndescription: Sign in to Claude through bento\n---\n" +
			"bento opens its sign-in for this agent's account. Your sign-in never goes into a sandbox, and you switch accounts in one click.\n",
	}
}

func PluginArgs(dir string) []string {
	if dir == "" {
		return nil
	}
	return []string{"--plugin-dir", dir}
}

func IsLoginCommand(prompt string) bool {
	p := strings.TrimSpace(prompt)
	return p == LoginCommand || strings.HasPrefix(p, LoginCommand+" ")
}
