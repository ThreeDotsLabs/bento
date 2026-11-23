package uiview

type SettingsPage int

const (
	PageGeneral SettingsPage = iota
	PageKeymap
	PageTerminal
	PageDiff
	PageReview
	PageWorktrees
	PageConcierge
	PageUsage
	PageDebug
	PageSandboxing
	PageSpaces
	PageEditor
	PageSearch
	PageNotifications
	PagePulls
	PageAccounts
	PageBeta
	PageMCP
	PageGitHub
	PagePermissions
	PageHistory
	PageGitLab
)

var SettingsPages = []struct {
	Page     SettingsPage
	ID, Name string
}{
	{PageGeneral, "general", "General"},
	{PageNotifications, "notifications", "Notifications"},
	{PageKeymap, "keymap", "Keymap"},
	{PageTerminal, "terminal", "Terminal"},
	{PageEditor, "editor", "Editor"},
	{PageDiff, "diff", "Diff"},
	{PageReview, "review", "Review"},
	{PagePulls, "pull-requests", "Pull Requests"},
	{PageWorktrees, "worktrees", "Worktrees"},
	{PageSpaces, "spaces", "Spaces"},
	{PageAccounts, "accounts", "Accounts"},
	{PageSandboxing, "sandboxing", "Sandboxing"},
	{PagePermissions, "permissions", "Permissions"},
	{PageHistory, "history", "History"},
	{PageMCP, "mcp", "MCP Sign-ins"},
	{PageGitHub, "github", "GitHub"},
	{PageGitLab, "gitlab", "GitLab"},
	{PageSearch, "search", "Search"},
	{PageConcierge, "concierge", "Concierge"},
	{PageUsage, "usage", "Usage"},
	{PageBeta, "beta", "Beta"},
	{PageDebug, "debug", "Debug"},
}

func PageName(p SettingsPage) string {
	for _, sp := range SettingsPages {
		if sp.Page == p {
			return sp.Name
		}
	}
	return ""
}
