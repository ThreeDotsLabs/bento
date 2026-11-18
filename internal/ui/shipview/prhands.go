package shipview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (u *ShipView) DraftItem(wt core.Worktree, pr github.PR) (menus.MenuItem, bool) {
	if !pr.Open() {
		return menus.MenuItem{}, false
	}
	act := core.PRAction{WorktreeID: wt.ID, Number: pr.Number, Kind: core.PRToDraft}
	item := menus.MenuItem{Id: "pr-to-draft", Label: "Convert to Draft", Hint: u.Hint(keymap.PRToDraft)}
	if pr.Draft {
		act.Kind = core.PRReady
		item = menus.MenuItem{Id: "pr-ready", Label: "Ready for Review", Hint: u.Hint(keymap.PRReady)}
	}
	item.Disabled = u.CommandBusy(act)
	item.Action = func() { u.Sink().Push(act) }
	return item, true
}

func (u *ShipView) PRInFront() (core.Worktree, github.PR, bool) {
	wt, ok := u.State().ActiveWorktree()
	if !ok || u.Pulls() == nil {
		return core.Worktree{}, github.PR{}, false
	}
	n := wt.PR.Number
	if tab, ok := u.State().ActiveTab(); ok && len(tab.Panes) > 0 && tab.Active().Kind == core.PanePR {
		n = tab.Active().PR
	}
	if n > 0 {
		if pr, ok := u.KnownPR(wt.ID, n); ok {
			return wt, pr, true
		}
	}
	if pr, ok := u.Pulls().PRForBranch(wt.ID); ok {
		return wt, pr, true
	}
	return wt, github.PR{}, false
}

func (u *ShipView) ReRequestItem(wt core.Worktree, n int) menus.MenuItem {
	item := menus.MenuItem{Id: "pr-rerequest-review", Label: "Re-request Review", Hint: u.Hint(keymap.PRRerequestReview)}
	d, ok := github.Detail{}, false
	if u.Pulls() != nil {
		d, ok = u.Pulls().PRDetail(wt.ID, n)
	}
	var again []string
	for _, s := range PrSideOf(d) {
		for _, l := range s.Lines {
			if l.Again != "" {
				again = append(again, l.Again)
			}
		}
	}
	switch {
	case !ok:
		item.Disabled, item.Line = true, fmt.Sprintf("Reading #%d's reviews", n)
	case !d.PR.Open():
		item.Disabled, item.Line = true, fmt.Sprintf("#%d is %s", n, PrStateWord(d.PR))
	case len(again) == 0:
		item.Disabled, item.Line = true, fmt.Sprintf("Nobody reviewed #%d who isn't asked already", n)
	default:
		item.Label = "Re-request Review from " + reviewerWords(again)
		item.Action = func() {
			u.Sink().Push(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRRequestReview, Reviewers: again})
		}
	}
	return item
}

func reviewerWords(logins []string) string {
	switch len(logins) {
	case 1:
		return logins[0]
	case 2:
		return logins[0] + " and " + logins[1]
	}
	return fmt.Sprintf("%d Reviewers", len(logins))
}

func (u *ShipView) PRTabItems(wt core.Worktree, n int) []menus.MenuItem {
	var items []menus.MenuItem
	if pr, ok := u.KnownPR(wt.ID, n); ok {
		if draft, ok := u.DraftItem(wt, pr); ok {
			items = append(items, draft)
		}
		if pr.Open() {
			items = append(items, u.ReRequestItem(wt, n))
		}
	}
	return items
}

func (u *ShipView) ReRequestKey() {
	wt, pr, ok := u.PRInFront()
	why := "No pull request in front: open one, or a worktree with one"
	if ok {
		item := u.ReRequestItem(wt, pr.Number)
		if !item.Disabled {
			item.Action()
			return
		}
		why = item.Line
	}
	u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "Re-request Review", Body: why}})
}

func (u *ShipView) DraftKey(ready bool) {
	wt, pr, ok := u.PRInFront()
	name := "Convert to Draft"
	if ready {
		name = "Ready for Review"
	}
	why := ""
	switch {
	case !ok:
		why = "No pull request in front: open one, or a worktree with one"
	case !pr.Open():
		why = fmt.Sprintf("#%d is %s", pr.Number, PrStateWord(pr))
	case pr.Draft && !ready:
		why = fmt.Sprintf("#%d is a draft already", pr.Number)
	case !pr.Draft && ready:
		why = fmt.Sprintf("#%d is ready for review already", pr.Number)
	}
	if why != "" {
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: name, Body: why}})
		return
	}
	if item, ok := u.DraftItem(wt, pr); ok && !item.Disabled {
		item.Action()
	}
}
