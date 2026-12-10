package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/secrets"
)

func (a *App) remEnvOwnWords(paneID core.ID, h core.RemEnv, kind core.AgentKind, resume bool) ([]string, error) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || kind == core.AgentOpencode {
		return nil, nil
	}
	words, contained := a.remEnvContained(paneID, resume)
	if words == "" || contained != kind || kind.BuiltIn() && core.AgentKindOf(words) != kind {
		return nil, nil
	}
	argv, err := agentArgv(words, kind, p.Model)
	if err != nil {
		return nil, fmt.Errorf("the space's agent command %s doesn't read: %w", words, err)
	}
	if !kind.BuiltIn() {
		return argv, nil
	}
	own := argv[1:]
	if kind == core.AgentCodex && slices.ContainsFunc(own, codexConfigFlag) {
		return nil, fmt.Errorf("Codex on %s doesn't start with the -c of the space's agent command: an argument there is in every account's process list, and a setting may hold a key. Take the -c out of the command to start it there", h.Name)
	}
	if kind == core.AgentClaude {
		own = splitClaudeConfig(own)
	}
	return own, nil
}

var claudeConfigFlags = []string{"--settings", "--mcp-config"}

func splitClaudeConfig(words []string) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		if flag, v, eq := strings.Cut(w, "="); eq && slices.Contains(claudeConfigFlags, flag) {
			out = append(out, flag, v)
			continue
		}
		if !slices.Contains(claudeConfigFlags, w) || i+1 == len(words) {
			out = append(out, w)
			continue
		}
		out = append(out, w, words[i+1])
		i++
		for w == "--mcp-config" && i+1 < len(words) && !cliFlag(words[i+1]) {
			out = append(out, w, words[i+1])
			i++
		}
	}
	return out
}

func cliFlag(w string) bool { return len(w) > 1 && w[0] == '-' }

func jsonWord(w string) bool { return strings.HasPrefix(strings.TrimSpace(w), "{") }

func remEnvOwnKey(h core.RemEnv, program string, own []string) error {
	for i, w := range own {
		if i > 0 && slices.Contains(claudeConfigFlags, own[i-1]) && jsonWord(w) {
			continue
		}
		if len(secrets.Default().Scan("agent-command", []secrets.Line{{N: 1, Text: w}})) > 0 {
			return fmt.Errorf("%s on %s doesn't start with a key in the space's agent command: an argument there is in every account's process list. Put the key in the account's variables (Settings › Accounts) and take it out of the command", program, h.Name)
		}
	}
	return nil
}

func remEnvArgvJSON(h core.RemEnv, args []string) error {
	for i, w := range args {
		if jsonWord(w) {
			flag := "a word"
			if i > 0 {
				flag = args[i-1]
			}
			return fmt.Errorf("Claude Code on %s doesn't start with JSON after %s in its command line: an argument there is in every account's process list, and bento puts only one --settings and one --mcp-config of JSON into files there. Give the others as files", h.Name, flag)
		}
	}
	return nil
}

func codexConfigFlag(w string) bool {
	return w == "-c" || w == "--config" || strings.HasPrefix(w, "--config=") ||
		strings.HasPrefix(w, "-c") && !strings.HasPrefix(w, "--")
}

func remEnvOwnConfig(ctx context.Context, api remenv.API, h core.RemEnv, worktree string, args []string) (out []string, err error) {
	out = slices.Clone(args)
	first := -1
	for i := 0; i+1 < len(out); {
		if out[i] != "--mcp-config" || !jsonWord(out[i+1]) {
			i++
			continue
		}
		if first < 0 {
			first = i
			i += 2
			continue
		}
		var theirs struct {
			Servers map[string]any `json:"mcpServers"`
		}
		if json.Unmarshal([]byte(out[i+1]), &theirs) == nil {
			out[first+1] = withServers(out[first+1], theirs.Servers)
		}
		out = slices.Delete(out, i, i+2)
	}
	var settings []int
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "--settings" {
			settings = append(settings, i)
			i++
		}
	}
	if len(settings) < 2 {
		return out, nil
	}
	ours, theirs := settings[0], settings[len(settings)-1]
	own := strings.TrimSpace(out[theirs+1])
	unread := func(why string) error {
		return fmt.Errorf("Claude Code on %s doesn't start: %s, and Claude Code reads one --settings. bento's alone would drop your rules; yours alone, the asks bento holds for MCP servers and the switch that keeps the account's claude.ai connectors from running unasked there. Give your settings as JSON in the space's agent command, or as a file in the worktree", h.Name, why)
	}
	if !strings.HasPrefix(own, "{") {
		if strings.HasPrefix(own, "~") {
			return nil, unread("bento can't read your --settings " + own + " there")
		}
		file := own
		if !path.IsAbs(file) {
			file = path.Join(worktree, file)
		}
		b, rerr := api.ReadFile(ctx, file)
		if rerr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, unread("bento can't read your --settings " + own + " there")
		}
		own = string(b)
	}
	merged, merr := agent.MergeSettings(own, out[ours+1])
	if merr != nil {
		return nil, unread("your --settings " + out[theirs+1] + " isn't a JSON object")
	}
	out[ours+1] = merged
	for _, i := range slices.Backward(settings[1:]) {
		out = slices.Delete(out, i, i+2)
	}
	return out, nil
}
