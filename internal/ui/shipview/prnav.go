package shipview

import (
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func conversationCount(d forge.Detail) int {
	n := len(d.Threads)
	for _, e := range d.Events {
		if e.Kind == "IssueComment" {
			n++
		}
	}
	for _, r := range d.Reviews {
		if strings.TrimSpace(r.Body) != "" {
			n++
		}
	}
	return n
}

func prNavTips(d forge.Detail, files int) []string {
	tips := []string{
		kit.Plural(conversationCount(d), "review thread, comment or review with words", "review threads, comments and reviews with words"),
		kit.Plural(len(d.Commits), "commit", "commits") + " on the pull request",
		kit.Plural(max(d.ChecksTotal, len(d.Checks)), "check", "checks") + " on its last commit",
		"",
	}
	if files > 0 {
		tips[3] = kit.Plural(files, "file", "files") + " changed"
	}
	return tips
}

func (u *ShipView) openConversation(wt core.Worktree, number int, title string) {
	u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: number, Title: title, As: core.TabPR})
}

func (u *ShipView) showPRFiles(gtx layout.Context, wt core.Worktree) {
	u.ShowToolWindow(uiview.TwPulls)
	u.FocusToolWindow(gtx, uiview.TwPulls)
	for _, f := range u.Prs.Files {
		if f.Mark != core.Reviewed {
			u.Sink().Push(core.SelectPRFile{WorktreeID: wt.ID, Path: f.Path, Open: true})
			return
		}
	}
}

func prTitleOf(d forge.Detail, pr forge.PR) string {
	if d.PR.Title != "" {
		return d.PR.Title
	}
	return pr.Title
}

func (u *ShipView) activePR(wt core.Worktree) int {
	if u.Pulls() == nil {
		return 0
	}
	if wt.PR.Number != 0 {
		return wt.PR.Number
	}
	pr, _ := u.Pulls().PRForBranch(wt.ID)
	return pr.Number
}

func (u *ShipView) OpenConversationWhy(wt core.Worktree) string {
	if u.activePR(wt) == 0 {
		return NoPRFor(wt)
	}
	return ""
}

func (u *ShipView) OpenActiveConversation() {
	wt, ok := u.State().ActiveWorktree()
	if !ok {
		return
	}
	n := u.activePR(wt)
	if n == 0 {
		return
	}
	pr, _ := u.KnownPR(wt.ID, n)
	d, _ := u.Pulls().PRDetail(wt.ID, n)
	u.openConversation(wt, n, prTitleOf(d, pr))
}
