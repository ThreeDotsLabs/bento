package settingsview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var pageOpened = map[uiview.SettingsPage]func(*reportpb.Usage){
	uiview.PageGeneral:       func(c *reportpb.Usage) { c.Settings.PageOpened.General++ },
	uiview.PageNotifications: func(c *reportpb.Usage) { c.Settings.PageOpened.Notifications++ },
	uiview.PageKeymap:        func(c *reportpb.Usage) { c.Settings.PageOpened.Keymap++ },
	uiview.PageTerminal:      func(c *reportpb.Usage) { c.Settings.PageOpened.Terminal++ },
	uiview.PageEditor:        func(c *reportpb.Usage) { c.Settings.PageOpened.Editor++ },
	uiview.PageDiff:          func(c *reportpb.Usage) { c.Settings.PageOpened.Diff++ },
	uiview.PageReview:        func(c *reportpb.Usage) { c.Settings.PageOpened.Review++ },
	uiview.PagePulls:         func(c *reportpb.Usage) { c.Settings.PageOpened.PullRequests++ },
	uiview.PageWorktrees:     func(c *reportpb.Usage) { c.Settings.PageOpened.Worktrees++ },
	uiview.PageAccounts:      func(c *reportpb.Usage) { c.Settings.PageOpened.Accounts++ },
	uiview.PageSandboxing:    func(c *reportpb.Usage) { c.Settings.PageOpened.Sandboxing++ },
	uiview.PagePermissions:   func(c *reportpb.Usage) { c.Settings.PageOpened.Permissions++ },
	uiview.PageHistory:       func(c *reportpb.Usage) { c.Settings.PageOpened.History++ },
	uiview.PageGitHub:        func(c *reportpb.Usage) { c.Settings.PageOpened.Github++ },
	uiview.PageSearch:        func(c *reportpb.Usage) { c.Settings.PageOpened.Search++ },
	uiview.PageConcierge:     func(c *reportpb.Usage) { c.Settings.PageOpened.Concierge++ },
	uiview.PageUsage:         func(c *reportpb.Usage) { c.Settings.PageOpened.Usage++ },
	uiview.PageAnalytics:     func(c *reportpb.Usage) { c.Settings.PageOpened.Analytics++ },
	uiview.PageBeta:          func(c *reportpb.Usage) { c.Settings.PageOpened.Beta++ },
	uiview.PageDebug:         func(c *reportpb.Usage) { c.Settings.PageOpened.Debug++ },
	uiview.PageSpaces:        func(c *reportpb.Usage) { c.Settings.PageOpened.Spaces++ },
	uiview.PageMCP:           func(c *reportpb.Usage) { c.Settings.PageOpened.McpSignIns++ },
	uiview.PageGitLab:        func(c *reportpb.Usage) { c.Settings.PageOpened.Gitlab++ },
	uiview.PageAgents:        func(c *reportpb.Usage) { c.Settings.PageOpened.Agents++ },
}

var pagesNotCounted = map[uiview.SettingsPage]string{
	uiview.PageRemEnvs: "a Beta's page: remote environments are counted by Setup and their moves, decisions 15",
}

func (u *SettingsView) countPage(p uiview.SettingsPage) {
	s := &u.Settings
	if s.pageCounted && s.countedPage == p {
		return
	}
	s.pageCounted, s.countedPage = true, p
	if f := pageOpened[p]; f != nil {
		u.CountUse(f)
	}
}

func (u *SettingsView) countShortcut(cmd core.Command) {
	switch cmd.(type) {
	case core.SetKeybinding, core.ResetKeybinding:
		u.CountUse(func(c *reportpb.Usage) { c.Settings.ShortcutChanged++ })
	}
}

type newSpaceRed int

const (
	redNone newSpaceRed = iota
	redFolder
	redClone
	redSandbox
	redAccount
)

var newSpaceCancelled = [...]func(*reportpb.Usage){
	redNone:    func(c *reportpb.Usage) { c.NewSpace.CancelledWhileShowing.NoProblem++ },
	redFolder:  func(c *reportpb.Usage) { c.NewSpace.CancelledWhileShowing.FolderProblem++ },
	redClone:   func(c *reportpb.Usage) { c.NewSpace.CancelledWhileShowing.CloneProblem++ },
	redSandbox: func(c *reportpb.Usage) { c.NewSpace.CancelledWhileShowing.SandboxProblem++ },
	redAccount: func(c *reportpb.Usage) { c.NewSpace.CancelledWhileShowing.AccountProblem++ },
}

func (u *SettingsView) NewSpaceCancelled(d SettingsDialog) {
	if newSpaceUntouched(d) {
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.CancelledWhileShowing.Untouched++ })
		return
	}
	_, red := u.newSpaceProblem(d)
	u.CountUse(newSpaceCancelled[red])
}

var newSpaceChoose = [...]func(*reportpb.Usage){
	uiview.ChooseOpened:    func(c *reportpb.Usage) { c.NewSpace.Choose.Opened++ },
	uiview.ChoosePicked:    func(c *reportpb.Usage) { c.NewSpace.Choose.Picked++ },
	uiview.ChooseCancelled: func(c *reportpb.Usage) { c.NewSpace.Choose.Cancelled++ },
	uiview.ChooseFailed:    func(c *reportpb.Usage) { c.NewSpace.Choose.Failed++ },
}

func (u *SettingsView) countNewSpaceChoose(end uiview.ChooseEnd) { u.CountUse(newSpaceChoose[end]) }

func newSpaceUntouched(d SettingsDialog) bool {
	dr := d.Draft()
	if strings.TrimSpace(d.PathField().Text()) != "" || strings.TrimSpace(d.NameField().Text()) != "" {
		return false
	}
	if dr != nil && (dr.picked || dr.link != "") {
		return false
	}
	return !d.Agent().edited() || dr != nil && dr.agentRan != ""
}

func (u *SettingsView) conciergeOpened(way func(*reportpb.Usage)) {
	if u.ConciergeSrc != nil && !u.ConciergeOpen() {
		u.CountUse(way)
	}
}
