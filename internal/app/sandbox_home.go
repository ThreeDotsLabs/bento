package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

var safeSettingKeys = []string{
	"model", "effortLevel", "alwaysThinkingEnabled", "outputStyle", "language",
	"enabledPlugins", "includeCoAuthoredBy", "cleanupPeriodDays", "spinnerTipsEnabled",
	"autoCompactEnabled", "skipDangerousModePermissionPrompt", "skipAutoPermissionPrompt",
	"skipWorkflowUsageWarning", "teammateMode", "tui", "theme", "verbose", "forceLoginMethod",
}

func safeSettings(settings []byte) string {
	var in map[string]json.RawMessage
	if json.Unmarshal(settings, &in) != nil {
		return "{}"
	}
	out := map[string]json.RawMessage{}
	for _, k := range safeSettingKeys {
		if v, ok := in[k]; ok {
			out[k] = v
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func readWholeJSON(fsys files.FS, path string) ([]byte, error) {
	var b []byte
	var err error
	for i := 0; i < 10; i++ {
		b, err = fsys.ReadFile(path)
		if err != nil || json.Valid(b) {
			return b, err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, fmt.Errorf("%s isn't whole JSON", path)
}

func claudeJSONKeys(claudeJSON []byte, startDir string) string {
	var in map[string]json.RawMessage
	_ = json.Unmarshal(claudeJSON, &in)
	out := map[string]any{"hasCompletedOnboarding": true, "autoUpdates": false}
	for _, k := range []string{"lastOnboardingVersion", "theme", "bypassPermissionsModeAccepted", "tipsHistory", "hasSeenTasksHint", "firstStartTime", "userID"} {
		if v, ok := in[k]; ok {
			out[k] = v
		}
	}
	var projects map[string]map[string]json.RawMessage
	if raw, ok := in["projects"]; ok && json.Unmarshal(raw, &projects) == nil {
		if p, ok := projects[startDir]; ok {
			if v, ok := p["hasTrustDialogAccepted"]; ok {
				out["projects"] = map[string]any{startDir: map[string]json.RawMessage{"hasTrustDialogAccepted": v}}
			}
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func splitArgs(line string) ([]string, error) {
	var out []string
	var cur strings.Builder
	in := false
	var quote rune
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, in = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote in " + line)
	}
	if in {
		out = append(out, cur.String())
	}
	return out, nil
}
