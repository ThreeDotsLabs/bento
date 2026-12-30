package agent

import (
	"fmt"
	"path"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
)

const (
	HookUserPromptSubmit   = hookevent.UserPromptSubmit
	HookPromptLate         = hookevent.PromptLate
	HookPreToolUse         = hookevent.PreToolUse
	HookPostToolUse        = hookevent.PostToolUse
	HookPostToolUseFailure = hookevent.PostToolUseFailure
	HookPermissionRequest  = hookevent.PermissionRequest
	HookNotification       = hookevent.Notification
	HookStop               = hookevent.Stop
	HookStopFailure        = hookevent.StopFailure
	HookSessionEnd         = hookevent.SessionEnd
	HookSubagentStart      = hookevent.SubagentStart
	HookSubagentStop       = hookevent.SubagentStop
	HookStatusLine         = hookevent.StatusLine
	HookTitle              = "title"

	NotificationPermission = "permission_prompt"
	NotificationIdle       = "idle_prompt"
	NotificationSignedIn   = "auth_success"
)

var HookEvents = hookevent.Claude

const (
	peerMessageLine = "Another Claude session sent a message:"
	peerMessageTag  = "<agent-message "
)

func TaskNotice(e Event) bool {
	if e.Hook != HookUserPromptSubmit {
		return false
	}
	prompt := strings.TrimSpace(e.Prompt)
	if strings.HasPrefix(prompt, taskNoticePrefix) {
		return true
	}
	message, _ := strings.CutPrefix(prompt, peerMessageLine)
	return strings.HasPrefix(strings.TrimSpace(message), peerMessageTag)
}

func StatusOf(e Event) (core.Status, bool) {
	switch e.Hook {
	case HookPreToolUse:
		if promptingTools[e.ToolName] {
			return core.Blocked, true
		}
		return core.Working, true
	case HookUserPromptSubmit, HookPostToolUse:
		return core.Working, true
	case HookPermissionRequest:
		return core.Blocked, true
	case HookNotification:
		switch e.Notification {
		case NotificationPermission:
			return core.Blocked, true
		case NotificationIdle:
			return core.Idle, true
		}
		return core.Idle, false
	case HookStop:
		return core.Done, true
	case HookSessionEnd, HookInterrupt:
		return core.Idle, true
	}
	return core.Idle, false
}

var promptingTools = map[string]bool{"AskUserQuestion": true, "ExitPlanMode": true}

func Answered(e Event) bool {
	return e.Hook == HookPostToolUse && !e.Failed && promptingTools[e.ToolName]
}

func Activity(e Event) (text string, prompting bool, ok bool) {
	switch e.Hook {
	case HookPreToolUse, HookPermissionRequest:
	default:
		return "", false, false
	}
	prompting = promptingTools[e.ToolName]
	file := path.Base(e.ToolPath)
	switch e.ToolName {
	case "Edit", "Write", "MultiEdit", "NotebookEdit", "apply_patch":
		text = "Editing " + file
		if file == "." {
			text = "Editing"
		}
	case "Read":
		text = "Reading " + file
	case "Bash":
		cmd := e.ToolDescription
		if cmd == "" {
			cmd = e.ToolCommand
		}
		cmd, _, _ = strings.Cut(strings.TrimSpace(cmd), "\n")
		if cmd = clip(cmd, 60); cmd == "" {
			cmd = "a command"
		}
		text = "Running " + cmd
	case "Grep", "Glob", "WebSearch", "WebFetch":
		text = "Searching"
	case "Agent", "spawn_agent":
		text = "Delegating"
	case "update_plan":
		text = "Planning"
	case "AskUserQuestion":
		text = "Asking you"
	case "ExitPlanMode":
		text = "Plan ready for approval"
	case "":
		return "", false, false
	default:
		text = e.ToolName
	}
	if e.Hook == HookPermissionRequest {
		text = "Permission: " + text
	}
	return text, prompting, true
}

func Edits(e Event) (string, bool) {
	if e.Hook != HookPostToolUse || e.Failed || e.ToolPath == "" {
		return "", false
	}
	switch e.ToolName {
	case "Edit", "Write", "MultiEdit", "NotebookEdit", "apply_patch":
		return e.ToolPath, true
	}
	return "", false
}

func Waiting(e Event) (core.Waiting, bool) {
	switch e.Hook {
	case HookPreToolUse, HookPermissionRequest:
	case HookPostToolUse, HookUserPromptSubmit:
		return core.Waiting{}, true
	case HookNotification:
		if e.Notification != NotificationPermission {
			return core.Waiting{}, false
		}
		return core.Waiting{Kind: core.WaitPermission, Detail: summary(e.Message, 100)}, true
	default:
		return core.Waiting{}, false
	}
	switch e.ToolName {
	case "AskUserQuestion":
		detail := ""
		if len(e.Questions) > 0 {
			detail = summary(e.Questions[0], 100)
		}
		if n := len(e.Questions) - 1; n > 0 {
			detail += fmt.Sprintf(" (+%d more)", n)
		}
		return core.Waiting{Kind: core.WaitQuestion, Detail: detail}, true
	case "ExitPlanMode":
		return core.Waiting{Kind: core.WaitPlan, Detail: summary(e.Plan, 80)}, true
	}
	if e.Hook != HookPermissionRequest {
		return core.Waiting{}, true
	}
	return core.Waiting{Kind: core.WaitPermission, Detail: permission(e), Tool: e.ToolName}, true
}

func permission(e Event) string {
	file := path.Base(e.ToolPath)
	switch e.ToolName {
	case "Bash":
		cmd := summary(e.ToolCommand, 100)
		if cmd == "" {
			cmd = summary(e.ToolDescription, 100)
		}
		return "Run " + cmd
	case "Edit", "MultiEdit", "NotebookEdit", "apply_patch":
		if file == "." {
			return "Edit files"
		}
		return "Edit " + file
	case "Write":
		return "Write " + file
	case "Read":
		return "Read " + file
	case "WebFetch", "WebSearch", "web_search":
		return "Search the web"
	}
	return "Use " + e.ToolName
}

func Reply(e Event) (string, bool) {
	if e.Hook != HookStop {
		return "", false
	}
	return summary(e.Reply, 100), true
}

func summary(s string, max int) string {
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "#>*- ")
		for _, mark := range []string{"**", "__", "`"} {
			line = strings.ReplaceAll(line, mark, "")
		}
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if r := []rune(line); len(r) > max {
			line = string(r[:max-1]) + "…"
		}
		return line
	}
	return ""
}
