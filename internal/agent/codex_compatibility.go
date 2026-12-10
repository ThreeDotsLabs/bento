package agent

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

type UnsupportedCodexCapability struct {
	Feature string
	Method  string
	Reason  string
}

func (e *UnsupportedCodexCapability) Error() string {
	message := "This Codex can't " + e.Feature + "."
	if e.Method != "" {
		message += " Update Codex, then Retry."
	}
	if e.Reason != "" {
		message += " " + e.Reason
	}
	return message
}

func codexMethodFeature(method string) string {
	switch method {
	case "initialize":
		return "initialize its session controls"
	case "config/read":
		return "resolve its effective MCP configuration"
	case "thread/settings/update":
		return "confirm its requested planning mode"
	case "thread/start":
		return "start an integrated conversation"
	case "thread/resume":
		return "resume an integrated conversation"
	case "thread/fork":
		return "go on with a conversation in another worktree as a copy of it"
	case "turn/steer":
		return "accept feedback during an active turn"
	case "turn/start":
		return "accept feedback as a new turn"
	case "thread/backgroundTerminals/list":
		return "report its background processes"
	default:
		return "perform " + method
	}
}

type codexDiagnostics struct {
	mu   sync.Mutex
	data []byte
}

const maxDiagnostics = 16 << 10

func (d *codexDiagnostics) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.data = append(d.data, p...)
	if over := len(d.data) - maxDiagnostics; over > 0 {
		d.data = append(d.data[:0], d.data[over:]...)
	}
	return len(p), nil
}

func (d *codexDiagnostics) output(env []string) string {
	d.mu.Lock()
	text := string(d.data)
	d.mu.Unlock()
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		if value != "" && secretName.MatchString(name) {
			text = strings.ReplaceAll(text, value, Masked)
		}
	}
	return maskText(text)
}

func (d *codexDiagnostics) failed(name, program string, err error, env []string) *StartFailed {
	out := d.output(env)
	return &StartFailed{Name: name, Program: program, Said: said.Why(out), Output: out, Err: err, Update: tooOld.MatchString(out)}
}

func (d *codexDiagnostics) exited(err error, env []string) error {
	if notFoundExit(err) {
		return fmt.Errorf("%w: %v", ErrNotInstalled, err)
	}
	return d.failed("Codex", "codex", err, env)
}

var tooOld = regexp.MustCompile(`(?m)^error: (unexpected argument '--listen'|unrecognized subcommand 'app-server')`)

type StartFailed struct {
	Name, Program string
	Said          string
	Output        string
	Err           error
	Update        bool
}

func (e *StartFailed) Error() string {
	s := e.Name + " didn't start"
	if e.Update {
		s += ": this " + e.Name + " is older than bento needs. Update " + e.Name + ", then Try Again"
	}
	if e.Said != "" {
		return s + ". " + e.Program + " said: " + e.Said
	}
	if e.Err == nil {
		return s + "."
	}
	return s + ". " + EndedWords(e.Program, e.Err)
}

func (e *StartFailed) Unwrap() error { return e.Err }

func EndedWords(program string, err error) string {
	w := said.Of(err)
	if rest, ok := strings.CutPrefix(w, "it "); ok {
		return program + " " + rest + " and said nothing."
	}
	return program + " said nothing (" + strings.TrimSuffix(w, ".") + ")."
}
