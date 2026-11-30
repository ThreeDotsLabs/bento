package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) CountUse(f func(*reportpb.Usage)) { u.analytics.CountBy(analytics.You, f) }

func (u *UI) countPushed(cmd core.Command) {
	switch cmd := cmd.(type) {
	case core.NewTab:
		switch {
		case cmd.Kind == core.PaneShell && cmd.InSandbox:
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.Opened.Sandbox++ })
		case cmd.Kind == core.PaneShell:
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.Opened.Shell++ })
		}
	case core.OpenFile:
		if !u.inEditorTab(cmd.WorktreeID, cmd.Path) {
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.Opened.Editor++ })
		}
	case core.OpenPR:
		if !cmd.Quiet {
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.Opened.PullRequest++ })
		}
	case core.OpenGitHubLink:
		if _, pull, ok := core.GitHubRef(cmd.Link); ok && pull {
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.Opened.PullRequest++ })
		} else if ok {
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.Opened.Issue++ })
		}
	case core.CloseTab, core.CloseOtherTabs, core.CloseAllTabs, core.CloseTabsIn, core.KillAgent, core.KillAgents:
		u.CountUse(func(c *reportpb.Usage) { c.Tabs.Closed++ })
	case core.UndoClose:
		u.CountUse(func(c *reportpb.Usage) { c.Tabs.UndoneFromBalloon++ })
	case core.SplitPane:
		u.CountUse(func(c *reportpb.Usage) { c.Tabs.PaneSplit++ })
	case core.SelectChange:
		u.countDiffOpened(cmd.Open, cmd.Browse)
	case core.SelectBranchFile:
		u.countDiffOpened(cmd.Open, cmd.Browse)
	case core.SelectPRFile:
		u.countDiffOpened(cmd.Open, cmd.Browse)
	case core.OpenSandboxes:
		u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.SandboxesPage++ })
	case core.OpenUsageTab:
		u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.UsageTab++ })
	case core.NewScratch:
		u.CountUse(func(c *reportpb.Usage) { c.Editor.ScratchFileCreated++ })
	case core.SendBatch:
		u.CountUse(func(c *reportpb.Usage) { c.Review.CommentBatchSent++ })
	case core.DiscardBatch:
		u.CountUse(func(c *reportpb.Usage) { c.Review.CommentBatchDiscarded++ })
	}
}

func (u *UI) countDiffOpened(open, browse bool) {
	if open && !browse {
		u.CountUse(func(c *reportpb.Usage) { c.Diffs.Opened++ })
	}
}

func (u *UI) inEditorTab(worktreeID core.ID, path string) bool {
	for _, t := range u.state.EditorTabs(worktreeID) {
		if t.Active().Path == path {
			return true
		}
	}
	return false
}
