package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

var safeSettingKeys = []string{
	"model", "effortLevel", "alwaysThinkingEnabled", "outputStyle", "language",
	"enabledPlugins", "includeCoAuthoredBy", "cleanupPeriodDays", "spinnerTipsEnabled",
	"autoCompactEnabled", "autoCompactWindow", "skipDangerousModePermissionPrompt", "skipAutoPermissionPrompt",
	"skipWorkflowUsageWarning", "teammateMode", "tui", "theme", "verbose", "forceLoginMethod",
	"attribution", "spinnerVerbs", "showTurnDuration", "prefersReducedMotion",
	"terminalProgressBarEnabled", "respectGitignore", "fileSuggestion",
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

func macClaudeJSON(fsys files.FS, macDir, remote string) string {
	macHome, _ := fsys.UserHomeDir()
	mine, _ := readWholeJSON(fsys, filepath.Join(macHome, ".claude.json"))
	return remEnvClaudeJSON(mine, macDir, remote)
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

func claudeJSONKeys(claudeJSON []byte, startDir, mainDir string) string {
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
		entry := map[string]json.RawMessage{}
		if trustedAbove(projects, startDir) {
			entry["hasTrustDialogAccepted"] = json.RawMessage("true")
		} else if v, ok := projects[startDir]["hasTrustDialogAccepted"]; ok {
			entry["hasTrustDialogAccepted"] = v
		}
		for _, k := range []string{"hasClaudeMdExternalIncludesApproved", "hasClaudeMdExternalIncludesWarningShown"} {
			for _, dir := range []string{startDir, mainDir} {
				if v := projects[dir][k]; dir != "" && string(v) == "true" {
					entry[k] = v
				}
			}
		}
		if len(entry) > 0 {
			out["projects"] = map[string]any{startDir: entry}
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func trustedAbove(projects map[string]map[string]json.RawMessage, dir string) bool {
	for {
		if string(projects[dir]["hasTrustDialogAccepted"]) == "true" {
			return true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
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
