package core

import (
	"fmt"
	"slices"
	"strings"
)

var EffortLevels = []string{"low", "medium", "high", "xhigh", "max"}

const (
	EffortFromStart = "start"
	EffortFromSpace = "space"
)

func EffortName(level string) string {
	switch level {
	case "":
		return "Default (the model's own)"
	case "xhigh":
		return "Extra high"
	}
	return strings.ToUpper(level[:1]) + level[1:]
}

func (k AgentKind) EffortLevels() []string {
	f, _ := FactsOf(k)
	return f.Efforts
}

func (k AgentKind) EffortFor(level string) string {
	levels := k.EffortLevels()
	if level == "" || slices.Contains(levels, level) {
		return level
	}
	return levels[len(levels)-1]
}

func CheckEffort(level string) error {
	if level == "" || slices.Contains(EffortLevels, level) {
		return nil
	}
	return fmt.Errorf("effort %q is not one of %s", level, strings.Join(EffortLevels, ", "))
}

func (a *applier) followEffort(ag *Agent, level string) {
	if ag.Effort == "" || level == ag.Effort || !slices.Contains(AgentKindOfName(ag.Name).EffortLevels(), level) {
		return
	}
	if p := a.s.pane(ag.PaneID); p != nil && p.Kind == PaneAgent {
		p.Effort = level
	}
}
