package agent

import (
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

var startQuestions = []struct{ words, what string }{
	{"MCP server found in this project", "whether to use a new MCP server of the repository"},
	{"MCP servers found in this project", "whether to use new MCP servers of the repository"},
	{"Is this a project you created or one you trust", AskTrustFolder},
	{"Trust this repository?", AskTrustFolder},
	{"Claude in Chrome extension detected", AskChromeBrowser},
	{"Allow external CLAUDE.md file imports", AskClaudeMDImports},
	{"Codex can read, edit, and run files here", AskTrustFolder},
}

const (
	AskTrustFolder     = core.AskTrustFolder
	AskClaudeMDImports = "whether to allow CLAUDE.md's imports from outside the folder"
	AskChromeBrowser   = "whether to use your Chrome browser"
	AskOnScreen        = "a question on its screen"
)

const anyQuestionWords = "enter to confirm"

func StartQuestion(screen string) string {
	for _, q := range startQuestions {
		if strings.Contains(screen, q.words) {
			return q.what
		}
	}
	if strings.Contains(strings.ToLower(lastLine(screen)), anyQuestionWords) {
		return AskOnScreen
	}
	return ""
}

func lastLine(screen string) string {
	lines := strings.Split(screen, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return lines[i]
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
