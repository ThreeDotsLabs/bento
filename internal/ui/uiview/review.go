package uiview

import (
	"fmt"
	"time"

	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type ReviewTarget struct {
	Agent    core.ID
	NewAgent bool
}

type ThreadFold struct {
	Collapsed bool
	known     bool
	resolved  bool
}

func (f *ThreadFold) Folded(resolved bool) bool {
	if !f.known || f.resolved != resolved {
		f.Collapsed, f.known, f.resolved = resolved, true, resolved
	}
	return f.Collapsed
}

func (f *ThreadFold) Toggle() bool {
	f.Collapsed = !f.Collapsed
	return f.Collapsed
}

func (t ReviewTarget) Core() core.SendTarget {
	return core.SendTarget{Agent: t.Agent, NewAgent: t.NewAgent}
}

func TargetOf(t core.SendTarget) ReviewTarget {
	return ReviewTarget{Agent: t.Agent, NewAgent: t.NewAgent}
}

func Since(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < 5*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 2*day:
		return fmt.Sprintf("%d h", int(d.Hours()))
	case d < 60*day:
		return kit.Plural(int(d/day), "day", "days")
	case d < 365*day:
		return kit.Plural(int(d/(30*day)), "month", "months")
	}
	return kit.Plural(int(d/(365*day)), "year", "years")
}

const day = 24 * time.Hour

func Ago(now, t time.Time) string {
	s := Since(now, t)
	if s == "just now" || s == "" {
		return s
	}
	return s + " ago"
}

const SendMenuWidth unit.Dp = 400

func QuoteLines(d gitdiff.FileDiff, side core.ThreadSide, start, end int) []string {
	var out []string
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			no := l.NewNo
			if side == core.SideOld {
				no = l.OldNo
			}
			if no >= start && no <= end && (side == core.SideOld || l.Kind != gitdiff.Removed) && (side == core.SideNew || l.Kind != gitdiff.AddedLine) {
				out = append(out, l.Text)
			}
		}
	}
	return out
}
