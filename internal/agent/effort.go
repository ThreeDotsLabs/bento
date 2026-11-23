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

func ClaudeModelArgs(model string) []string {
	if model == "" {
		return nil
	}
	return []string{"--model", model}
}

const codexModelKey = "model"

func CodexModelOverride(model string) string {
	v, _ := json.Marshal(model)
	return codexModelKey + "=" + string(v)
}

func WithoutOwnModel(kind core.AgentKind, own []string) []string {
	_, rest, _ := takeFlag(own, "--model")
	if kind == core.AgentCodex {
		_, rest, _ = takeFlag(rest, "-m")
	}
	return rest
}
