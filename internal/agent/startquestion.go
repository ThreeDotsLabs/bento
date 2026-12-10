package agent

import (
	"strings"

	"github.com/pelletier/go-toml/v2"
)

var startQuestions = []struct{ words, what string }{
	{"MCP server found in this project", "whether to use a new MCP server of the repository"},
	{"MCP servers found in this project", "whether to use new MCP servers of the repository"},
	{"Is this a project you created or one you trust", "whether you trust this folder"},
	{"Allow external CLAUDE.md file imports", "whether to allow CLAUDE.md's imports from outside the folder"},
	{"Codex can read, edit, and run files here", "whether you trust this folder"},
}

func StartQuestion(screen string) string {
	for _, q := range startQuestions {
		if strings.Contains(screen, q.words) {
			return q.what
		}
	}
	return ""
}

func StartQuestionOfMCP(what string) bool {
	return what == startQuestions[0].what || what == startQuestions[1].what
}

func CodexTrusts(config []byte, dir string) bool {
	var c struct {
		Projects map[string]struct {
			TrustLevel string `toml:"trust_level"`
		} `toml:"projects"`
	}
	if toml.Unmarshal(config, &c) != nil {
		return false
	}
	return c.Projects[dir].TrustLevel == "trusted"
}

func CodexTrustLine(dir string) string {
	return "projects." + tomlString(dir) + `.trust_level = "trusted"`
}
