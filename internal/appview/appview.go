package appview

import (
	"fmt"
	"log"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/videoplay"
)

func New(th *theme.Theme, a *app.App, sink *ui.Sink) *ui.UI {
	view := ui.New(th, a.State, sink, func(paneID core.ID) ui.Terminal {
		if s := a.RemEnvTerminal(paneID); s != nil {
			return s
		}
		if s := a.Terminal(paneID); s != nil {
			return s
		}
		return nil
	})
	view.Sizes = a
	view.Clicks = a
	view.SetRepoTool(a.Worktrees)
	view.SetRepoReads(func(read func()) { crash.Go("asking git of a repository", read) })
	view.SetSpaceConfig(a)
	view.SetSpaceSettings(a)
	view.SetCardSecrets(a)
	view.SetRepoFiles(a)
	view.SetFinderLook(a.LookForFolders)
	view.SetLangOrder(a)
	view.SetSpaceConfigReads(func(read func()) { crash.Go("reading a space's config", read) })
	view.SetSandbox(a)
	view.SetRemEnvSource(a)
	view.SetForwardSource(a)
	view.SetTools(a)
	view.SetAgentSource(a)
	view.SetModelSource(a)
	view.SetAccounts(a)
	view.SetSignIns(a)
	view.SetPlanSignIns(a)
	view.SetChangesSource(a)
	view.SetEditorSource(a)
	view.SetLinkSource(a)
	view.SetOpensWith(a.OpensWith)
	a.PathReads = func(read func()) { crash.Go("reading a link's path", read) }
	view.SetSearchSource(a)
	view.SetFiles(a.Files)
	view.SetPathReads(func(read func()) {
		crash.Go("reading a typed folder", func() {
			read()
			if a.OnOutput != nil {
				a.OnOutput()
			}
		})
	})
	view.SetLangSource(a)
	view.SetPullSource(a)
	view.SetFeedbackSource(a)
	view.SetGitHubPageSource(a)
	view.SetPushSource(a)
	view.SetActions(a)
	view.SetTextSource(a)
	view.SetImageSource(a)
	view.SetRemoteImageSource(a)
	view.SetWhatsNewSource(a)
	view.SetVideoOpener(func(path string) (codeview.VideoPlayer, error) {
		p, err := videoplay.Open(path)
		if err != nil {
			return nil, err
		}
		return p, nil
	})
	view.SetPromptImageSource(a)
	view.SetImageTokenSource(a)
	view.SetDiagramSource(a)
	view.SetHistorySource(a)
	view.SetCommitSource(a)
	view.SetLogSource(a)
	view.SetBranchSource(a)
	view.SetFreshnessSource(a)
	view.SetRemoteSource(a)
	view.SetDirtySource(a)
	view.SetComposeSource(a)
	view.SetReviewSource(a)
	view.SetConciergeSource(a)
	view.SetMCPSource(a)
	view.SetCommandSource(a)
	view.SetGitHubChecker(a)
	if a.NotifyLog != nil {
		view.SetNotificationLog(a.NotifyLog.Path())
	}
	return view
}

func AfterFrame(a *app.App, view *ui.UI, sink *ui.Sink, now time.Time) bool {
	a.ConciergeShown = view.ConciergeOpen()
	a.OverviewHandsAt = view.OverviewHandsAt()
	a.HandsAt = view.HandsAt()
	a.NoticesDrawn(now, view.TakeDrawnNotices())
	a.PerfVisible = view.PerfShown()
	for card, n := range view.TakeShipUnread() {
		_ = a.Dispatch(now, core.SetShipUnread{CardID: card, Unread: n})
	}
	if trees, ok := view.TakeFileTrees(); ok {
		_ = a.Dispatch(now, core.SetFileTrees{Trees: trees})
	}
	cmds := sink.Drain()
	for _, cmd := range cmds {
		crash.Guard(fmt.Sprintf("applying %T", cmd), func() {
			if err := a.DispatchUser(now, cmd); err != nil {
				log.Printf("%T: %v", cmd, err)
				view.NoteRefused(cmd, err)
			}
		})
	}
	return len(cmds) > 0
}
