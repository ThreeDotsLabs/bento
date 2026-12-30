package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
)

var typedRuns = map[string]func(*reportpb.Usage){
	localcmd.NewAgent:               func(c *reportpb.Usage) { c.TypedSentences.Ran.NewAgent++ },
	localcmd.NewWorktree:            func(c *reportpb.Usage) { c.TypedSentences.Ran.NewWorktree++ },
	localcmd.NewShell:               func(c *reportpb.Usage) { c.TypedSentences.Ran.NewShellTab++ },
	localcmd.OpenWorktree:           func(c *reportpb.Usage) { c.TypedSentences.Ran.OpenWorktree++ },
	localcmd.Commit:                 func(c *reportpb.Usage) { c.TypedSentences.Ran.Commit++ },
	localcmd.Find:                   func(c *reportpb.Usage) { c.TypedSentences.Ran.Find++ },
	localcmd.StartWork:              func(c *reportpb.Usage) { c.TypedSentences.Ran.StartWork++ },
	localcmd.CreatePR:               func(c *reportpb.Usage) { c.TypedSentences.Ran.CreatePullRequest++ },
	localcmd.NewIssue:               func(c *reportpb.Usage) { c.TypedSentences.Ran.NewIssue++ },
	search.Set(localcmd.SetRestart): func(c *reportpb.Usage) { c.TypedSentences.Ran.RestartSet++ },
	search.Set(localcmd.SetSleep):   func(c *reportpb.Usage) { c.TypedSentences.Ran.SleepSet++ },
	search.Set(localcmd.SetWake):    func(c *reportpb.Usage) { c.TypedSentences.Ran.WakeSet++ },
	localcmd.Mute:                   func(c *reportpb.Usage) { c.TypedSentences.Ran.Mute++ },
	localcmd.Unmute:                 func(c *reportpb.Usage) { c.TypedSentences.Ran.Unmute++ },
	localcmd.SetBudget:              func(c *reportpb.Usage) { c.TypedSentences.Ran.Budget++ },
	localcmd.Rename:                 func(c *reportpb.Usage) { c.TypedSentences.Ran.Rename++ },
	localcmd.ForwardPort:            func(c *reportpb.Usage) { c.TypedSentences.Ran.PortForward++ },
	localcmd.Several:                func(c *reportpb.Usage) { c.TypedSentences.Ran.Several++ },
}

var typedNotCounted = map[string]string{
	localcmd.Show:       "a tool window counts coming on screen",
	localcmd.ListAgents: "a list to look at, nothing runs",
	localcmd.None:       "no command",
}

func (u *UI) CountUse(f func(*reportpb.Usage)) { u.analytics.CountBy(analytics.You, f) }

func (u *UI) countPushed(cmd core.Command) {
	switch cmd := cmd.(type) {
	case core.MarkMisread:
		u.CountUse(func(c *reportpb.Usage) { c.TypedSentences.NotWhatIMeant++ })
	case core.UndoTyped:
		if cmd.Misread {
			u.CountUse(func(c *reportpb.Usage) { c.TypedSentences.NotWhatIMeant++ })
		}
	case core.NoteSentence:
		if cmd.What == core.SentenceNoRow {
			u.CountUse(func(c *reportpb.Usage) { c.TypedSentences.NothingFound++ })
		}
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
