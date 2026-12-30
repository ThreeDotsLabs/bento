package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) ChecksWords(pr forge.PR) string { return shipview.ChecksWords(pr) }

func (u *UI) OpenTypedPR(wt core.Worktree, c localcmd.Call) {
	u.OpenCreatePR(wt)
	if u.dialog == nil || u.dialog.kind != uiview.DialogCreatePR {
		return
	}
	f := &u.dialog.pr.PrForm
	if c.Title != "" {
		f.Title.SetText(c.Title)
	}
	if c.Base != "" {
		f.Base.SetText(c.Base)
	}
	if c.Draft {
		f.Draft.Value = true
	}
}

func (u *UI) OpenTypedIssue(wt core.Worktree, title string) {
	u.OpenNewIssue(wt)
	if u.dialog != nil && u.dialog.kind == uiview.DialogNewIssue {
		u.dialog.ni.title.SetText(title)
		u.dialog.ni.title.SetCaret(len([]rune(title)), len([]rune(title)))
	}
}
