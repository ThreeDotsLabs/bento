package agent

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func DefaultModel(fsys files.FS, kind core.AgentKind) (model, from string) {
	switch kind {
	case core.AgentClaude, "":
		path, err := UserSettingsPath(fsys)
		if err != nil {
			return "", ""
		}
		from = homeWords(fsys, path)
		b, err := fsys.ReadFile(path)
		if err != nil {
			return "", from
		}
		var s struct {
			Model string `json:"model"`
		}
		if json.Unmarshal(b, &s) != nil {
			return "", from
		}
		return strings.TrimSpace(s.Model), from
	case core.AgentCodex:
		home := CodexHome(fsys)
		if home == "" {
			return "", ""
		}
		path := filepath.Join(home, "config.toml")
		from = homeWords(fsys, path)
		b, err := fsys.ReadFile(path)
		if err != nil {
			return "", from
		}
		var c struct {
			Model string `toml:"model"`
		}
		if toml.Unmarshal(b, &c) != nil {
			return "", from
		}
		return strings.TrimSpace(c.Model), from
	}
	return "", ""
}

func homeWords(fsys files.FS, path string) string {
	home, err := fsys.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return path
}
