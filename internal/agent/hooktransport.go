package agent

import (
	"strconv"
	"strings"
	"time"
)

type HookTransport interface {
	Program() string
	Post(event string) string
	CodexPost(event string) string
	Rewake() string
	StatusReport() string
	Key() string
	QuietKey() string
	Check() string
}

const MacCurl = "/usr/bin/curl"

var MacHooks HookTransport = CurlHooks{Path: MacCurl}

type CurlHooks struct{ Path string }

func (c CurlHooks) Program() string { return c.Path }

func (c CurlHooks) curl(flags string, limit time.Duration) string {
	return shellWord(c.Path) + " --noproxy '*' " + flags + " -m " + strconv.Itoa(int(limit/time.Second))
}

func (c CurlHooks) post(flags, event string, limit time.Duration) string {
	return c.curl(flags, limit) + ` -X POST -H 'Content-Type: application/json' --data-binary @- "$BENTO_HOOK_URL/` + event + `"`
}

func (c CurlHooks) Post(event string) string {
	switch event {
	case HookPermissionRequest:
		return c.post("-sf", event, AskWait) + ` 2>/dev/null`
	case HookUserPromptSubmit:
		return c.promptCommand()
	case HookPreToolUse:
		return c.decisionCommand(event, "permissionDecision")
	case HookSessionStart, HookPostToolUse, HookPostToolUseFailure:
		return c.decisionCommand(event, "additionalContext")
	}
	return c.post("-s", event, 2*time.Second) + ` >/dev/null 2>&1`
}

func (c CurlHooks) decisionCommand(event string, keys ...string) string {
	var pattern []string
	for _, k := range keys {
		pattern = append(pattern, `*'"`+k+`"'*`)
	}
	return `__bento_out=$(` + c.post("-sf", event, 2*time.Second) + ` 2>/dev/null); case "$__bento_out" in ` + strings.Join(pattern, "|") + `) printf '%s' "$__bento_out";; esac`
}

func (c CurlHooks) promptCommand() string {
	return `__bento_in=$(cat); __bento_out=$(printf '%s' "$__bento_in" | ` + c.post("-sf", HookUserPromptSubmit, 2*time.Second) + ` 2>/dev/null); ` +
		`case $? in 0|22) ;; *) (printf '%s' "$__bento_in" | ` + c.post("-sf", HookPromptLate, lateWait) + ` >/dev/null 2>&1 &) </dev/null >/dev/null 2>&1;; esac; ` +
		`case "$__bento_out" in *'"decision"'*|*'"additionalContext"'*) printf '%s' "$__bento_out";; esac`
}

func (c CurlHooks) CodexPost(event string) string {
	if event != HookPreToolUse {
		return c.Post(event)
	}
	return c.post("-sf", event, AskWait) + ` 2>/dev/null || printf '%s\n' ` + shellQuote(codexUnconfirmed)
}

func (c CurlHooks) Rewake() string {
	return c.post("-sf", HookRewake, 5*time.Second) + ` 2>/dev/null`
}

func (c CurlHooks) StatusReport() string { return c.Post(HookStatusLine) }

func (c CurlHooks) Key() string { return c.curl("-fsS", 25*time.Second) + ` "$BENTO_HOOK_URL/key"` }

func (c CurlHooks) QuietKey() string { return c.curl("-fs", 25*time.Second) + ` "$BENTO_HOOK_URL/key"` }

func (c CurlHooks) Check() string {
	return `printf '{}' | ` + c.post("-fsS", HookCheck, 5*time.Second) + ` >/dev/null`
}

type HelperHooks struct{ Path string }

func (h HelperHooks) Program() string { return h.Path }

func (h HelperHooks) Post(event string) string { return shellWord(h.Path) + " hook " + event }

func (h HelperHooks) CodexPost(event string) string { return h.Post(event) }

func (h HelperHooks) Rewake() string { return h.Post(HookRewake) + " 2>/dev/null" }

func (h HelperHooks) StatusReport() string { return h.Post(HookStatusLine) + " >/dev/null 2>&1" }

func (h HelperHooks) Key() string { return shellWord(h.Path) + " key" }

func (h HelperHooks) QuietKey() string { return h.Key() + " 2>/dev/null" }

func (h HelperHooks) Check() string { return shellWord(h.Path) + " " + HelperCheck }

const HelperCheck = "check-hooks"

func shellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+") == "" {
		return s
	}
	return shellQuote(s)
}
