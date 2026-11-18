package uiview

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func AgentMetricsWords(ag core.Agent) string {
	parts := []string{}
	if ag.Model == "" {
		parts = append(parts, "Model not reported")
	} else {
		parts = append(parts, ag.Model)
	}
	if ag.Model != "" && ag.ContextUsed >= 0 {
		parts = append(parts, fmt.Sprintf("%d%% context", ag.ContextUsed))
	} else {
		parts = append(parts, "context unavailable")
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
