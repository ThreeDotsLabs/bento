package uiview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var SpacePageOrder = [...]struct {
	Tab      SpaceTab
	ID, Name string
}{
	{SpaceTabOverview, "overview", "Overview"},
	{SpaceTabAgent, "agent", "Agent"},
	{SpaceTabSandbox, "sandbox", "Sandbox"},
	{SpaceTabMCP, "permissions", core.PermissionsPageName},
	{SpaceTabWorktrees, "worktrees", "Worktrees"},
	{SpaceTabReview, "review", "Review"},
	{SpaceTabGitHub, "github", "GitHub"},
	{SpaceTabImage, "image", "Image and tools"},
	{SpaceTabScripts, "runs-on-mac", "Runs on your Mac"},
}

func SpaceTabName(t SpaceTab) string {
	for _, p := range SpacePageOrder {
		if p.Tab == t {
			return p.Name
		}
	}
	return ""
}

func SpaceTabID(t SpaceTab) string {
	for _, p := range SpacePageOrder {
		if p.Tab == t {
			return p.ID
		}
	}
	return ""
}

func TabOfKey(key string) SpaceTab {
	switch {
	case key == "mac.script-consent", strings.HasPrefix(key, spacesettings.ScriptKeyPrefix):
		return SpaceTabScripts
	case strings.HasPrefix(key, "agent."), key == "run", key == "run-name", key == "account", strings.HasPrefix(key, "accounts."), key == "mac.agent-tools",
		strings.HasPrefix(key, "sandbox.env."), key == "sandbox.agent":
		return SpaceTabAgent
	case strings.HasPrefix(key, "sandbox.image."), strings.HasPrefix(key, "tools."), strings.HasPrefix(key, "tool-updates."), key == "packages":
		return SpaceTabImage
	case strings.HasPrefix(key, "sandbox."), key == core.ForwardRulesKey:
		return SpaceTabSandbox
	case strings.HasPrefix(key, "mcp."), key == "mac.server-reviews", key == "mac.github-reads", key == spacesettings.GitHubWritesKey, key == spacesettings.ChangesKey:
		return SpaceTabMCP
	case strings.HasPrefix(key, "review."):
		return SpaceTabReview
	case strings.HasPrefix(key, "worktree."):
		return SpaceTabWorktrees
	}
	return SpaceTabOverview
}

func SourceInk(s spacesettings.Source) kit.Colour {
	switch s {
	case spacesettings.Team:
		return theme.Accent
	case spacesettings.You:
		return theme.PRMerged
	case spacesettings.ThisMac:
		return theme.TextDim
	}
	return theme.TextFaint
}
