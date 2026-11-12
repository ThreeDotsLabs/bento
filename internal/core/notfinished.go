package core

import (
	"fmt"
	"strings"
	"time"
)

func (s *State) NotFinished(wt Worktree, now time.Time, except ID) string {
	var working []Agent
	var stopped []Agent
	for _, ag := range s.Agents {
		if ag.WorktreeID != wt.ID || ag.ID == except {
			continue
		}
		switch {
		case ag.InTurn():
			working = append(working, ag)
		case ag.Status == Done && len(ag.Running) > 0:
			stopped = append(stopped, ag)
		}
	}
	var parts []string
	if len(working) > 0 {
		who, verb := namesOf(working), "is"
		if len(working) > 1 {
			verb = "are"
		}
		line := fmt.Sprintf("%s %s still working in %s", who, verb, wt.DisplayName())
		if len(working) == 1 && !working[0].TurnAt.IsZero() && now.After(working[0].TurnAt) {
			line += " (" + ShortDuration(now.Sub(working[0].TurnAt)) + ")"
		}
		parts = append(parts, line+".")
	}
	for _, ag := range stopped {
		what := make([]string, len(ag.Running))
		for i, r := range ag.Running {
			what[i] = strings.TrimRight(r, ". ")
		}
		if len(what) == 1 {
			parts = append(parts, fmt.Sprintf("%s stopped, but a command it started still runs: %s.", ag.Name, what[0]))
		} else {
			parts = append(parts, fmt.Sprintf("%s stopped, but %d commands it started still run: %s.", ag.Name, len(what), strings.Join(what, "; ")))
		}
	}
	switch {
	case len(parts) == 0:
		return ""
	case len(working)+len(stopped) > 1:
		parts = append(parts, "What they change after you commit stays for the next commit.")
	case len(working) == 1:
		parts = append(parts, "What it changes after you commit stays for the next commit.")
	default:
		last := strings.TrimSuffix(parts[0], ".")
		ends := "it ends"
		if len(stopped[0].Running) > 1 {
			ends = "they end"
		}
		parts[0] = last + ". It goes on when " + ends + "; what it changes then stays for the next commit."
	}
	return strings.Join(parts, " ")
}

func namesOf(ags []Agent) string {
	names := make([]string, len(ags))
	for i, ag := range ags {
		names[i] = ag.Name
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func ShortDuration(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}
