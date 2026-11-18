package windowview

import (
	"image/color"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func shellDiscWord(n *core.ShellNews) string {
	switch {
	case n.Wait != "":
		return "waiting"
	case n.End.Kind.Failure():
		return "failure"
	case n.End.Kind == core.EndPassed:
		return "passed"
	case n.End.Kind == core.EndUnknown:
		return "unknown"
	}
	return "plain"
}

func shellWord(p *core.Pane) (string, color.NRGBA, bool) {
	if p == nil {
		return "", color.NRGBA{}, false
	}
	if p.Waiting != nil {
		return "may be waiting", theme.Batch, true
	}
	e := p.Ended
	if e == nil || e.Stale || p.Cmd != nil || !p.Running.None() {
		return "", color.NRGBA{}, false
	}
	switch {
	case e.Kind.Failure() && e.Unread:
		return e.Word(), theme.PRClosed, true
	case e.Kind == core.EndPassed:
		return e.Word(), theme.PROpen, true
	case e.Kind == core.EndPlain:
		return e.Word(), theme.TextDim, true
	case e.Kind == core.EndUnknown:
		return e.Word(), theme.TextFaint, true
	}
	return "", color.NRGBA{}, false
}

func shellLine(p *core.Pane) (string, bool) {
	if p == nil {
		return "", false
	}
	if p.Waiting != nil {
		return p.Waiting.Line, true
	}
	e := p.Ended
	if e == nil || e.Stale || p.Cmd != nil || !p.Running.None() {
		return "", false
	}
	if len(e.Picked) > 0 && e.Picked[0] < len(e.Rows) {
		return strings.TrimSpace(e.Rows[e.Picked[0]]), true
	}
	for i := len(e.Rows) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(e.Rows[i]); t != "" {
			return t, true
		}
	}
	return "", false
}
