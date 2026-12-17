package core

import "strings"

var noTrackEnv = []string{
	"DO_NOT_TRACK=1",
	"COPILOT_TELEMETRY_DISABLED=true",
	"KIRO_DISABLE_TELEMETRY=1",
	"QWEN_USAGE_STATISTICS_ENABLED=false",
	"AIDER_ANALYTICS=false",
	"GOOSE_TELEMETRY_ENABLED=false",
	"GOOSE_TELEMETRY_OFF=1",
}

func NoTrackEnv(on bool) []string {
	if !on {
		return nil
	}
	return append([]string(nil), noTrackEnv...)
}

func CodexNoTrack(on bool) []string {
	if !on {
		return nil
	}
	return []string{codexNoTrack}
}

const codexNoTrack = "analytics.enabled=false"

func IsNoTrack(nameOrOverride string) bool {
	if nameOrOverride == codexNoTrack {
		return true
	}
	for _, kv := range noTrackEnv {
		if name, _, _ := strings.Cut(kv, "="); name == nameOrOverride {
			return true
		}
	}
	return false
}

func noTrackName(name string) bool {
	for _, kv := range noTrackEnv {
		if n, _, _ := strings.Cut(kv, "="); n == name {
			return true
		}
	}
	return false
}
