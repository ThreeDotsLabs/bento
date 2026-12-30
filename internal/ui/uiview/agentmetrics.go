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

type Fact struct{ Name, Value, ID string }

func AgentMetricsFacts(ag core.Agent) []Fact {
	var out []Fact
	if words := AgentModelWords(ag); words != "" {
		out = append(out, Fact{Name: "Model", Value: strings.ReplaceAll(words, " · ", ", ")})
	}
	if ag.CostKnown || ag.Cost > 0 {
		cost := fmt.Sprintf("$%.2f at list price", ag.Cost)
		if ag.APIDuration > 0 {
			cost += ", " + core.FormatDuration(ag.APIDuration) + " of API time"
		}
		out = append(out, Fact{Name: "Session cost", Value: cost})
	} else if ag.APIDuration > 0 {
		out = append(out, Fact{Name: "API time", Value: core.FormatDuration(ag.APIDuration)})
	}
	return out
}
