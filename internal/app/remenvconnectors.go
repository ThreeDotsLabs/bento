package app

import (
	"encoding/json"
	"slices"
	"strings"
)

const claudeAIConnectorsVar = "ENABLE_CLAUDEAI_MCP_SERVERS"

func remEnvConnectorsOff(args []string) (_ []string, off bool) {
	out := slices.Clone(args)
	for i := 0; i+1 < len(out); i++ {
		if out[i] != "--settings" || !strings.HasPrefix(strings.TrimSpace(out[i+1]), "{") {
			continue
		}
		var settings map[string]any
		if json.Unmarshal([]byte(out[i+1]), &settings) != nil {
			continue
		}
		env, _ := settings["env"].(map[string]any)
		if env == nil {
			env = map[string]any{}
		}
		env[claudeAIConnectorsVar] = "false"
		settings["env"] = env
		if b, err := json.Marshal(settings); err == nil {
			out[i+1] = string(b)
			off = true
		}
	}
	return out, off
}
