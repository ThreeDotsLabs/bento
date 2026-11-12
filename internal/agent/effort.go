package agent

import (
	"encoding/json"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const codexEffortKey = "model_reasoning_effort"

func ClaudeEffortArgs(level string) []string {
	if level == "" {
		return nil
	}
	return []string{"--effort", level}
}

func CodexEffortOverride(level string) string {
	v, _ := json.Marshal(core.AgentCodex.EffortFor(level))
	return codexEffortKey + "=" + string(v)
}
