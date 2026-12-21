package hookevent

import "slices"

const (
	SessionStart       = "SessionStart"
	UserPromptSubmit   = "UserPromptSubmit"
	PreToolUse         = "PreToolUse"
	PostToolUse        = "PostToolUse"
	PostToolUseFailure = "PostToolUseFailure"
	PermissionRequest  = "PermissionRequest"
	Notification       = "Notification"
	Stop               = "Stop"
	StopFailure        = "StopFailure"
	SessionEnd         = "SessionEnd"
	SubagentStart      = "SubagentStart"
	SubagentStop       = "SubagentStop"
	Interrupt          = "Interrupt"
	PromptLate         = "UserPromptLate"
	StatusLine         = "statusline"
	Clipboard          = "clipboard"
	Browser            = "browser"
	Typed              = "typed"
	Rewake             = "rewake"
	Password           = "password"
	Check              = "check"
)

var Claude = []string{SessionStart, UserPromptSubmit, PreToolUse, PostToolUse, PostToolUseFailure, PermissionRequest, Notification, Stop, StopFailure, SessionEnd, SubagentStart, SubagentStop}

var Codex = []string{SessionStart, UserPromptSubmit, PreToolUse, PostToolUse, PermissionRequest, Stop, SessionEnd, SubagentStart, SubagentStop, Interrupt}

var Agent = union(Claude, Codex, []string{PromptLate, StatusLine, Clipboard, Browser, Typed, Rewake, Password})

func Sent(event string) bool { return slices.Contains(Agent, event) }

const (
	Working = "working"
	Asking  = "asking"
	Idle    = "idle"
)

func Status(event string) string {
	switch event {
	case UserPromptSubmit, PreToolUse, PostToolUse, PostToolUseFailure, SubagentStart:
		return Working
	case PermissionRequest:
		return Asking
	case Stop, StopFailure, SessionEnd, Interrupt:
		return Idle
	}
	return ""
}

func union(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		for _, e := range l {
			if !slices.Contains(out, e) {
				out = append(out, e)
			}
		}
	}
	return out
}
