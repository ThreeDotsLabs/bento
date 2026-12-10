package uiview

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func AgentModelWords(ag core.Agent) string {
	if ag.Model == "" {
		return ""
	}
	parts := []string{ag.Model}
	if ag.Effort != "" {
		parts = append(parts, EffortWord(ag.Effort))
	}
	if ag.ContextUsed >= 0 {
		parts = append(parts, fmt.Sprintf("%d%% context", ag.ContextUsed))
	}
	return strings.Join(parts, " · ")
}

func EffortWord(level string) string {
	if level == "xhigh" {
		return "extra high"
	}
	return level
}

func AgentMetricsWords(ag core.Agent) string {
	parts := []string{}
	if ag.Model == "" {
		parts = append(parts, "Model not reported", "context unavailable")
	} else {
		parts = append(parts, AgentModelWords(ag))
		if ag.ContextUsed < 0 {
			parts = append(parts, "context unavailable")
		}
	}
	if ag.CostKnown || ag.Cost > 0 {
		parts = append(parts, fmt.Sprintf("session cost $%.2f at list price", ag.Cost))
	} else {
		parts = append(parts, "cost unavailable")
	}
	if ag.APIDuration > 0 {
		parts = append(parts, core.FormatDuration(ag.APIDuration)+" of API time")
	}
	return strings.Join(parts, " · ")
}
