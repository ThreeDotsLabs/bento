package agent

import (
	"fmt"
	"strings"
	"sync"
)

type UnsupportedCodexCapability struct {
	Feature string
	Method  string
	Reason  string
}

func (e *UnsupportedCodexCapability) Error() string {
	message := "Installed Codex cannot " + e.Feature + "."
	if e.Method != "" {
		message += " Update Codex to a version supporting " + e.Method + " before using this feature."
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

func (d *codexDiagnostics) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := len(p)
	if len(d.data) < 8192 {
		take := min(len(p), 8192-len(d.data))
		d.data = append(d.data, p[:take]...)
	}
	return n, nil
}
func (d *codexDiagnostics) summary(env []string) string {
	d.mu.Lock()
	text := string(d.data)
	d.mu.Unlock()
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		if value != "" && secretName.MatchString(name) {
			text = strings.ReplaceAll(text, value, Masked)
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "WARNING: proceeding,") {
			continue
		}
		return firstLine(maskText(line))
	}
	return ""
}
func (d *codexDiagnostics) exited(err error, env []string) error {
	detail := d.summary(env)
	if detail != "" {
		detail = " " + detail
	}
	return fmt.Errorf("Codex ended before opening its session connection (%v). Integrated sessions require app-server Unix WebSocket and native --remote support; update Codex if these are unavailable.%s", err, detail)
}
