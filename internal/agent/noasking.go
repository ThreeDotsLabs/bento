package agent

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	claudeNoAsking  = "--dangerously-skip-permissions"
	claudeMayNotAsk = "--allow-dangerously-skip-permissions"
)

func noAskingWords(kind core.AgentKind, plan bool) []string {
	switch kind.Name() {
	case string(core.AgentClaude):
		if plan {
			return []string{claudeMayNotAsk}
		}
		return []string{claudeNoAsking}
	case string(core.AgentCodex):
		return []string{"--ask-for-approval", codexNeverAsks}
	case string(core.AgentOpencode):
		return []string{"--auto"}
	}
	return nil
}

var ownModeWords = map[string][]string{
	string(core.AgentClaude):   {claudeNoAsking, claudeMayNotAsk, "--permission-mode"},
	string(core.AgentCodex):    {"-a", "--ask-for-approval", "--yolo", "--dangerously-bypass-approvals-and-sandbox", "--full-auto"},
	string(core.AgentOpencode): {"--auto", "--yolo", claudeNoAsking},
}

func saysWhenItAsks(kind core.AgentKind, args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		name, _, _ := strings.Cut(a, "=")
		return slices.Contains(ownModeWords[kind.Name()], name) ||
			kind.Name() == string(core.AgentCodex) && strings.Contains(a, "approval_policy")
	})
}

func WithoutAsking(kind core.AgentKind, command string, plan bool) (words string, ok bool) {
	add := noAskingWords(kind, plan)
	if len(add) == 0 {
		return command, false
	}
	if strings.TrimSpace(command) == "" {
		command = kind.Name()
	}
	if saysWhenItAsks(kind, strings.Fields(command)) {
		return command, false
	}
	end := programEnd(kind, command)
	if end < 0 {
		return command, false
	}
	return command[:end] + " " + strings.Join(add, " ") + command[end:], true
}

func programEnd(kind core.AgentKind, command string) int {
	at := 0
	for _, word := range strings.Fields(command) {
		at += strings.Index(command[at:], word) + len(word)
		if filepath.Base(word) == kind.Name() {
			return at
		}
	}
	return -1
}

func WithoutAskingArgs(kind core.AgentKind, args []string, plan bool) ([]string, bool) {
	add := noAskingWords(kind, plan)
	if len(add) == 0 || saysWhenItAsks(kind, args) {
		return args, false
	}
	return append(slices.Clone(add), args...), true
}

func AskingArgs(kind core.AgentKind, args []string) []string {
	for _, plan := range []bool{true, false} {
		add := noAskingWords(kind, plan)
		for i := 0; len(add) > 0 && i+len(add) <= len(args); i++ {
			if slices.Equal(args[i:i+len(add)], add) {
				return slices.Delete(slices.Clone(args), i, i+len(add))
			}
		}
	}
	return args
}

func (l Launch) StartingWith(words string, noAsking bool) Launch {
	if !noAsking {
		return l
	}
	l.NoAsking = true
	if l.Kind() == core.AgentCodex && IsBareCodex(l.Command) {
		l.CodexConfig = append(slices.Clone(l.CodexConfig), "approval_policy="+strconv.Quote(codexNeverAsks))
		return l
	}
	l.Command = words
	return l
}

func NoWarning(flags []string) []string {
	out := slices.Clone(flags)
	for i := 0; i+1 < len(out); i++ {
		if out[i] != "--settings" {
			continue
		}
		var s map[string]json.RawMessage
		if json.Unmarshal([]byte(out[i+1]), &s) != nil || s == nil {
			continue
		}
		s[noWarningKey] = json.RawMessage("true")
		b, _ := json.Marshal(s)
		out[i+1] = string(b)
		return out
	}
	return out
}

const noWarningKey = "skipDangerousModePermissionPrompt"

const noAskingWhy = "edits files and runs commands without asking, in this sandbox only"

func explainNoAsking(kind core.AgentKind, lines []core.CommandLine) []core.CommandLine {
	texts := []string{claudeNoAsking, claudeMayNotAsk, "--ask-for-approval " + codexNeverAsks, `-c approval_policy="` + codexNeverAsks + `"`}
	for i := range lines {
		if !slices.Contains(texts, lines[i].Text) {
			continue
		}
		lines[i].Why, lines[i].Setting = noAskingWhy, core.CommandFromSandboxing
		if lines[i].Text == claudeMayNotAsk {
			lines[i].CompareText = claudeNoAsking
		}
		return lines
	}
	add := strings.Join(noAskingWords(kind, false), " ")
	return slices.Insert(lines, min(1, len(lines)), core.CommandLine{Text: add, Why: noAskingWhy, Setting: core.CommandFromSandboxing})
}

func withoutNoAsking(kind core.AgentKind, command string) string {
	for _, plan := range []bool{true, false} {
		if add := noAskingWords(kind, plan); len(add) > 0 {
			command = strings.Replace(command, " "+strings.Join(add, " "), "", 1)
		}
	}
	return command
}
