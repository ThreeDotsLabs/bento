package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const TypedOpencodeWait = time.Minute

var opencodeCommands = []string{"upgrade", "update", "uninstall", "acp", "api", "debug", "auth", "login", "mcp", "plugin", "models", "stats", "mini", "run", "session", "service", "reload", "machine", "pair", "serve"}

type TypedOpencode struct {
	Folder   string
	Continue bool
	Session  string
	Prompt   string
	Auto     bool
	Screen   []string
}

func ParseTypedOpencode(args []string) (t TypedOpencode, ok bool) {
	words := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !words && a == "--" {
			words = true
			continue
		}
		if words || !strings.HasPrefix(a, "-") || a == "-" {
			if t.Folder != "" {
				return t, false
			}
			if !words && slices.Contains(opencodeCommands, a) {
				return t, false
			}
			t.Folder = a
			continue
		}
		name, value, inline := a, "", false
		if strings.HasPrefix(a, "--") {
			name, value, inline = strings.Cut(a, "=")
		}
		next := func() (string, bool) {
			if inline {
				return value, true
			}
			if i+1 < len(args) {
				i++
				return args[i], true
			}
			return "", false
		}
		switch name {
		case "-c", "--continue":
			t.Continue = !inline
		case "--auto", "--yolo", "--dangerously-skip-permissions":
			t.Auto = !inline
		case "--print-logs":
			t.Screen = append(t.Screen, a)
		case "-s", "--session":
			v, has := next()
			if !has || !strings.HasPrefix(v, "ses") || !core.PlainSessionID(v) {
				return t, false
			}
			t.Session = v
			continue
		case "-p", "--prompt":
			v, has := next()
			if !has {
				return t, false
			}
			t.Prompt = v
			continue
		case "--log-level":
			v, has := next()
			if !has {
				return t, false
			}
			t.Screen = append(t.Screen, "--log-level", v)
			continue
		default:
			return t, false
		}
		if inline {
			return t, false
		}
	}
	return t, true
}

func OpencodeAuto(decide func(context.Context, Event, json.RawMessage, bool) (PermissionAnswer, bool)) func(context.Context, Event, json.RawMessage, bool) (PermissionAnswer, bool) {
	return func(ctx context.Context, ev Event, input json.RawMessage, mayWait bool) (PermissionAnswer, bool) {
		if decide != nil {
			if answer, ok := decide(ctx, ev, input, mayWait); ok {
				return answer, true
			}
			if _, _, mcpTool := SplitMCPTool(ev.ToolName); mcpTool && !mayWait {
				return PermissionAnswer{}, false
			}
		}
		return PermissionAnswer{Allow: true}, true
	}
}
