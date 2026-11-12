package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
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

func (u *UI) prNavPair(gtx layout.Context, id string, conversation, files *widget.Clickable, d github.Detail, filesN int, on int) layout.Dimensions {
	conv := fmt.Sprintf("Conversation %d", conversationCount(d))
	fl := "Files"
	if filesN > 0 {
		fl = fmt.Sprintf("Files %d", filesN)
	}
	tips := prNavTips(d, filesN)
	return u.segmentedTips(gtx, buttonSmall, id, []*widget.Clickable{conversation, files}, []string{conv, fl}, []string{"conversation", "files"}, []string{tips[0], tips[3]}, on)
}

func prNavTips(d github.Detail, files int) []string {
	tips := []string{
		plural(conversationCount(d), "review thread, comment or review with words", "review threads, comments and reviews with words"),
		plural(len(d.Commits), "commit", "commits") + " on the pull request",
		plural(max(d.ChecksTotal, len(d.Checks)), "check", "checks") + " on its last commit",
		"",
	}
	if files > 0 {
		tips[3] = plural(files, "file", "files") + " changed"
	}
	return tips
}

func (u *UI) openConversation(wt core.Worktree, number int, title string) {
	as := core.TabBranch
	if wt.PR.Tab == core.TabPR && wt.PR.Other == number {
		as = core.TabPR
	}
	u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: number, Title: title, As: as})
}

func (u *UI) showPRFiles(gtx layout.Context, wt core.Worktree) {
	u.showToolWindow(twPulls)
	u.focusToolWindow(gtx, twPulls)
	for _, f := range u.prs.files {
		if f.mark != core.Reviewed {
			u.sink.Push(core.SelectPRFile{WorktreeID: wt.ID, Path: f.path, Open: true})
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

func (u *UI) openActiveConversation() {
	wt, ok := u.state.ActiveWorktree()
	if !ok || u.pulls == nil {
		return
	}
	n := wt.PR.Number
	if n == 0 {
		pr, ok := u.pulls.PRForBranch(wt.ID)
		if !ok {
			return
		}
		n = pr.Number
	}
	pr, _ := u.knownPR(wt.ID, n)
	d, _ := u.pulls.PRDetail(wt.ID, n)
	u.openConversation(wt, n, prTitleOf(d, pr))
}
