package shipview

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (u *ShipView) DraftItem(wt core.Worktree, pr forge.PR) (menus.MenuItem, bool) {
	if !pr.Open() {
		return menus.MenuItem{}, false
	}
	act := core.PRAction{WorktreeID: wt.ID, Number: pr.Number, Kind: core.PRToDraft}
	item := menus.MenuItem{Id: "pr-to-draft", Label: "Convert to Draft", Hint: u.Hint(keymap.PRToDraft), Of: keymap.PRToDraft}
	if pr.Draft {
		act.Kind = core.PRReady
		item = menus.MenuItem{Id: "pr-ready", Label: "Ready for Review", Hint: u.Hint(keymap.PRReady), Of: keymap.PRReady}
	}
	if u.CommandBusy(act) {
		item = item.Unless("under way")
	}
	item.Action = func() { u.Sink().Push(act) }
	return item, true
}

func (u *ShipView) PRInFront() (core.Worktree, forge.PR, bool) {
	wt, ok := u.State().ActiveWorktree()
	if !ok || u.Pulls() == nil {
		return core.Worktree{}, forge.PR{}, false
	}
	if k, ok := u.keyPR(false); ok {
		if pr, ok := u.KnownPR(k.wt.ID, k.pr.Number); ok {
			return k.wt, pr, true
		}
		return k.wt, k.pr, true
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
	return wt, forge.PR{}, false
}

func (u *ShipView) ReRequestItem(wt core.Worktree, n int) menus.MenuItem {
	item := menus.MenuItem{Id: "pr-rerequest-review", Label: "Re-request Review", Hint: u.Hint(keymap.PRRerequestReview), Of: keymap.PRRerequestReview}
	d, ok := forge.Detail{}, false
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
		if edit, ok := u.EditItem(wt, pr); ok {
			items = append(items, edit)
		}
		if closed, ok := u.CloseItem(wt, pr); ok {
			items = append(items, closed)
		}
		items = append(items, u.RerunFailedItem(wt, n))
	}
	return append(items, u.LinesFoldItem())
}

func (u *ShipView) prCloseWhy(wt core.Worktree, n int) string {
	if u.Pulls() == nil {
		return ""
	}
	if d, ok := u.Pulls().PRDetail(wt.ID, n); ok {
		return closeAllowed(d, u.WordsOf(wt.ID))
	}
	return ""
}

func (u *ShipView) prDetailOf(wt core.Worktree, n int) (forge.Detail, bool) {
	if u.Pulls() == nil {
		return forge.Detail{}, false
	}
	return u.Pulls().PRDetail(wt.ID, n)
}

func (u *ShipView) CloseItem(wt core.Worktree, pr forge.PR) (menus.MenuItem, bool) {
	act := core.PRAction{WorktreeID: wt.ID, Number: pr.Number, Kind: core.PRClose}
	w := u.WordsOf(wt.ID)
	item := menus.MenuItem{Id: "pr-close", Label: "Close " + w.PRTitle, Hint: u.Hint(keymap.PRClose), Of: keymap.PRClose}
	switch pr.State {
	case "MERGED":
		return menus.MenuItem{}, false
	case "CLOSED":
		act.Kind = core.PRReopen
		item = menus.MenuItem{Id: "pr-reopen", Label: "Reopen " + w.PRTitle, Hint: u.Hint(keymap.PRReopen), Of: keymap.PRReopen}
	}
	why := u.prCloseWhy(wt, pr.Number)
	if d, ok := u.prDetailOf(wt, pr.Number); ok && why == "" && act.Kind == core.PRReopen {
		why = forge.ReopenGoneWhy(d, w.Ref(pr.Number))
	}
	if why != "" {
		item.Disabled, item.Line = true, why
		return item, true
	}
	if u.CommandBusy(act) {
		item = item.Unless("under way")
	}
	item.Action = func() { u.Sink().Push(act) }
	return item, true
}

func (u *ShipView) EditItem(wt core.Worktree, pr forge.PR) (menus.MenuItem, bool) {
	if !pr.Open() {
		return menus.MenuItem{}, false
	}
	item := menus.MenuItem{Id: "pr-edit", Label: "Edit Pull Request…", Hint: u.Hint(keymap.PREdit), Of: keymap.PREdit}
	if why := u.prCloseWhy(wt, pr.Number); why != "" {
		item.Disabled, item.Line = true, strings.Replace(why, "close or reopen", "edit", 1)
		return item, true
	}
	item.Action = func() {
		u.PendingPREdit = u.State().PRKeyOf(wt.ID, pr.Number)
		u.OpenPR(wt, pr)
	}
	return item, true
}

func pressItem(item menus.MenuItem, name string) (run func(), no core.Notice) {
	if !item.Disabled && item.Action != nil {
		return item.Action, core.Notice{}
	}
	return nil, core.Notice{Title: name, Body: cmp.Or(item.Line, "It is on its way")}
}

func (u *ShipView) CloseKey(reopen bool) (run func(), no core.Notice) {
	wt, pr, ok := u.PRInFront()
	w := u.WordsOf(wt.ID)
	name := "Close " + w.PRTitle
	if reopen {
		name = "Reopen " + w.PRTitle
	}
	why := ""
	switch {
	case !ok:
		why = "No " + w.PR + " in front: open one, or a worktree with one"
	case pr.State == "MERGED":
		why = w.Ref(pr.Number) + " is merged"
	case reopen && pr.Open():
		why = w.Ref(pr.Number) + " is open"
	case !reopen && !pr.Open():
		why = w.Ref(pr.Number) + " is closed already"
	}
	if why != "" {
		return nil, core.Notice{Title: name, Body: why}
	}
	item, _ := u.CloseItem(wt, pr)
	return pressItem(item, name)
}

func (u *ShipView) EditKey() (run func(), no core.Notice) {
	wt, pr, ok := u.PRInFront()
	w := u.WordsOf(wt.ID)
	name := "Edit " + w.PRTitle
	if !ok {
		return nil, core.Notice{Title: name, Body: "No " + w.PR + " in front: open one, or a worktree with one"}
	}
	item, open := u.EditItem(wt, pr)
	if !open {
		return nil, core.Notice{Title: name, Body: w.Ref(pr.Number) + " is " + PrStateWord(pr)}
	}
	return pressItem(item, name)
}

const noPRInFront = "No pull request in front: open one, or a worktree with one"

func (u *ShipView) ReRequestKey() (run func(), no core.Notice) {
	const name = "Re-request Review"
	wt, pr, ok := u.PRInFront()
	if !ok {
		return nil, core.Notice{Title: name, Body: noPRInFront}
	}
	return pressItem(u.ReRequestItem(wt, pr.Number), name)
}

func (u *ShipView) DraftKey(ready bool) (run func(), no core.Notice) {
	wt, pr, ok := u.PRInFront()
	name := "Convert to Draft"
	if ready {
		name = "Ready for Review"
	}
	why := ""
	switch {
	case !ok:
		why = noPRInFront
	case !pr.Open():
		why = fmt.Sprintf("#%d is %s", pr.Number, PrStateWord(pr))
	case pr.Draft && !ready:
		why = fmt.Sprintf("#%d is a draft already", pr.Number)
	case !pr.Draft && ready:
		why = fmt.Sprintf("#%d is ready for review already", pr.Number)
	}
	if why != "" {
		return nil, core.Notice{Title: name, Body: why}
	}
	item, _ := u.DraftItem(wt, pr)
	return pressItem(item, name)
}
