package launchnote

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

const OSC = "7502"

const Intro = "\x1b]" + OSC + ";"

const (
	KindAsking  = "asking"
	KindExec    = "exec"
	KindFailed  = "failed"
	KindWarning = "warning"
)

const (
	CauseNoAnswer = "no-answer"
	CauseUnknown  = "unknown-start"
	CauseSetup    = "setup"
	CauseAttach   = "attach"
	CauseSignIn   = "sign-in"
	CauseKey      = "key"
	CauseOther    = "other"
)

const (
	WarnSudo         = "sudo"
	WarnClaudeConfig = "claude-config"
	WarnSettings     = "settings"
	WarnClaudeJSON   = "claude-json"
)

type Note struct {
	Kind           string
	Cause, Warning string
	Command        string
	Code           int
	Waited         time.Duration
	Words          string
	Line           string
}

func (n Note) String() string {
	v := url.Values{}
	set := func(k, s string) {
		if s != "" {
			v.Set(k, s)
		}
	}
	set("cause", n.Cause)
	set("warning", n.Warning)
	set("command", n.Command)
	if n.Code != 0 {
		v.Set("code", strconv.Itoa(n.Code))
	}
	if n.Waited > 0 {
		v.Set("waited", strconv.FormatInt(n.Waited.Milliseconds(), 10))
	}
	set("words", n.Words)
	set("line", n.Line)
	return Intro + n.Kind + ";" + v.Encode() + "\a"
}

func Parse(body string) (Note, bool) {
	kind, query, _ := strings.Cut(body, ";")
	switch kind {
	case KindAsking, KindExec, KindFailed, KindWarning:
	default:
		return Note{}, false
	}
	v, err := url.ParseQuery(query)
	if err != nil {
		return Note{}, false
	}
	n := Note{Kind: kind, Cause: v.Get("cause"), Warning: v.Get("warning"), Command: v.Get("command"), Words: v.Get("words"), Line: v.Get("line")}
	n.Code, _ = strconv.Atoi(v.Get("code"))
	if ms, err := strconv.ParseInt(v.Get("waited"), 10, 64); err == nil && ms > 0 {
		n.Waited = time.Duration(ms) * time.Millisecond
	}
	if n.Kind == KindFailed && n.Cause == "" {
		n.Cause = CauseOther
	}
	return n, true
}

func ShellFailed(cause, command, codeVar string) string {
	v := url.Values{}
	v.Set("cause", cause)
	if command != "" {
		v.Set("command", command)
	}
	return `printf '\033]` + OSC + `;` + KindFailed + `;%s&code=%s\007' '` + v.Encode() + `' "$` + codeVar + `" >&2`
}

func Last(notes []Note, kind string) (Note, bool) {
	for i := len(notes) - 1; i >= 0; i-- {
		if notes[i].Kind == kind {
			return notes[i], true
		}
	}
	return Note{}, false
}

func Holds(notes []Note) bool {
	if len(notes) == 0 {
		return false
	}
	_, exec := Last(notes, KindExec)
	_, failed := Last(notes, KindFailed)
	return !exec || failed
}

func Failed(notes []Note) (Note, bool) {
	for _, n := range notes {
		switch n.Kind {
		case KindExec:
			return Note{}, false
		case KindFailed:
			return n, true
		}
	}
	return Note{}, false
}

func ParseAll(bodies []string) []Note {
	var out []Note
	for _, b := range bodies {
		if n, ok := Parse(b); ok {
			out = append(out, n)
		}
	}
	return out
}
