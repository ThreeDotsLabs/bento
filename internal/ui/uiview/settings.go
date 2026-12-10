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
	PageRemEnvs
	PageAgents
	PageAnalytics
	PageRemovedWorktrees
)

var SettingsPages = []struct {
	Page            SettingsPage
	ID, Name, Group string
}{
	{PageAccounts, "accounts", "Accounts", ""},
	{PageConcierge, "concierge", "Concierge", ""},
	{PageAgents, "agents", "Agents", GroupAgents},
	{PagePermissions, "permissions", "Permissions", GroupAgents},
	{PageSandboxing, "sandboxing", "Sandboxing", GroupAgents},
	{PageRemEnvs, "remote-environments", "Remote Environments", GroupAgents},
	{PageMCP, "mcp", "MCP Sign-ins", GroupAgents},
	{PageUsage, "usage", "Usage", GroupAgents},
	{PageHistory, "history", "History", GroupAgents},
	{PageGitHub, "github", "GitHub", GroupCode},
	{PageGitLab, "gitlab", "GitLab", GroupCode},
	{PagePulls, "pull-requests", "Pull Requests", GroupCode},
	{PageReview, "review", "Review", GroupCode},
	{PageWorktrees, "worktrees", "Worktrees", GroupCode},
	{PageGeneral, "general", "General", GroupApp},
	{PageNotifications, "notifications", "Notifications", GroupApp},
	{PageKeymap, "keymap", "Keymap", GroupApp},
	{PageSearch, "search", "Search", GroupApp},
	{PageAnalytics, "analytics", "Analytics", GroupApp},
	{PageTerminal, "terminal", "Terminal", GroupEditors},
	{PageEditor, "editor", "Editor", GroupEditors},
	{PageDiff, "diff", "Diff", GroupEditors},
	{PageBeta, "beta", "Beta", GroupAdvanced},
	{PageDebug, "debug", "Debug", GroupAdvanced},
	{PageSpaces, "spaces", "Spaces", GroupSpaces},
}

const (
	GroupAgents   = "Agents"
	GroupCode     = "Code hosts and review"
	GroupApp      = "The app"
	GroupEditors  = "Editors"
	GroupAdvanced = "Advanced"
	GroupSpaces   = "Spaces"
)

var SubPages = []struct {
	Page, Parent      SettingsPage
	ID, Name, Crumbed string
}{
	{PageRemovedWorktrees, PageWorktrees, "removed-worktrees", "Removed Worktrees", "Removed"},
}

func ParentPage(p SettingsPage) SettingsPage {
	for _, sp := range SubPages {
		if sp.Page == p {
			return sp.Parent
		}
	}
	return p
}

func PageName(p SettingsPage) string {
	for _, sp := range SubPages {
		if sp.Page == p {
			return sp.Name
		}
	}
	for _, sp := range SettingsPages {
		if sp.Page == p {
			return sp.Name
		}
	}
	return ""
}

type PageSection struct {
	Page    SettingsPage
	Section string
}

var MovedSections = map[PageSection]PageSection{
	{PageGeneral, "agents-panel"}: {PageAgents, "agents-panel"},
	{PageGeneral, "sleep"}:        {PageAgents, "sleep"},
	{PageGeneral, "restart"}:      {PageAgents, "restart"},
	{PageGeneral, "overview"}:     {PageAgents, "overview"},
	{PagePulls, "badge"}:          {PagePulls, "after-push"},
	{PageWorktrees, "hide"}:       {PageWorktrees, "spaces-tree"},
}

func Landing(p SettingsPage, section string) (SettingsPage, string) {
	if to, ok := MovedSections[PageSection{p, section}]; ok {
		return to.Page, to.Section
	}
	return p, section
}
