package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetHistorySource(s uiview.HistorySource) { u.history = s }

func (u *UI) ScopedChanges(wt core.Worktree, src uiview.FileSource, all gitdiff.Changes, allOK bool) (gitdiff.Changes, bool) {
	s := shipview.ScopeOf(wt, src)
	if s.All() || u.history == nil {
		return all, allOK
	}
	return u.history.ScopeChanges(wt.ID, src.Number, s)
}

func (u *UI) CommitMenuItems(gtx layout.Context, wt core.Worktree, src uiview.FileSource, commits []gitdiff.Commit, i int) []menus.MenuItem {
	if i < 0 || i >= len(commits) {
		return nil
	}
	c := commits[i]
	one := core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}
	items := []menus.MenuItem{{
		Id:     "commit-open",
		Label:  "Open Commit",
		Hint:   keymap.Spell("↩"),
		Action: func() { u.OpenReviewCommit(wt, src, c) },
	}, menus.Separator(), {
		Id:     "commit-only",
		Label:  "Show Only This Commit",
		Action: func() { u.setScope(wt, src, one); u.ReviewOf(src).Hist.StopCompare() },
	}}
	head := menus.MenuItem{Id: "commit-with-head", Label: "Compare with Head"}
	if i == 0 {
		head.Disabled, head.Hint = true, "this is head"
	} else {
		after := core.CommitScope{From: c.OID, To: commits[0].OID, Count: i}
		head.Action = func() { u.setScope(wt, src, after); u.ReviewOf(src).Hist.StopCompare() }
	}
	items = append(items, head, menus.MenuItem{
		Id:    "commit-compare-from",
		Label: "Compare from Here",
		Action: func() {
			u.ReviewOf(src).Hist.Anchor = c.OID
			u.StartCompare(src)
		},
	}, menus.Separator(), menus.MenuItem{
		Id:    "commit-copy-sha",
		Label: "Copy SHA",
		Hint:  u.Hint(keymap.EditCopy), Of: keymap.EditCopy,
		Action: func() { uiview.CopyText(gtx, c.OID) },
	})
	return items
}

func scopeText(commits []gitdiff.Commit, s core.CommitScope) string {
	in := shipview.ScopedCommits(commits, s)
	if len(in) == 0 {
		return fmt.Sprintf("%s · %s", kit.Plural(s.Count, "commit", "commits"), s.Range())
	}
	newest, oldest := in[0], in[len(in)-1]
	const when = "Jan 2 15:04"
	of := fmt.Sprintf("%d of %s", len(in), kit.Plural(len(commits), "commit", "commits"))
	if len(in) == 1 {
		return strings.Join([]string{of, newest.Short, newest.When.Format(when)}, " · ")
	}
	return strings.Join([]string{of, oldest.Short + " → " + newest.Short, oldest.When.Format(when) + " – " + newest.When.Format(when)}, " · ")
}
