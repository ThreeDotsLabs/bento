package shipview

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func conversationCount(d github.Detail) int {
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

const (
	navConversation = iota
	navFiles
)

func (u *ShipView) prNavPair(gtx layout.Context, id string, conversation, files *widget.Clickable, d github.Detail, filesN int, on int) layout.Dimensions {
	conv := fmt.Sprintf("Conversation %d", conversationCount(d))
	fl := "Files"
	if filesN > 0 {
		fl = fmt.Sprintf("Files %d", filesN)
	}
	tips := prNavTips(d, filesN)
	return u.SegmentedTips(gtx, kit.ButtonSmall, id, []*widget.Clickable{conversation, files}, []string{conv, fl}, []string{"conversation", "files"}, []string{tips[0], tips[3]}, on)
}

func prNavTips(d github.Detail, files int) []string {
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
	as := core.TabBranch
	if wt.PR.Tab == core.TabPR && wt.PR.Other == number {
		as = core.TabPR
	}
	u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: number, Title: title, As: as})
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

func prTitleOf(d github.Detail, pr github.PR) string {
	if d.PR.Title != "" {
		return d.PR.Title
	}
	return pr.Title
}

func (u *ShipView) OpenActiveConversation() {
	wt, ok := u.State().ActiveWorktree()
	if !ok || u.Pulls() == nil {
		return
	}
	n := wt.PR.Number
	if n == 0 {
		pr, ok := u.Pulls().PRForBranch(wt.ID)
		if !ok {
			return
		}
		n = pr.Number
	}
	pr, _ := u.KnownPR(wt.ID, n)
	d, _ := u.Pulls().PRDetail(wt.ID, n)
	u.openConversation(wt, n, prTitleOf(d, pr))
}
