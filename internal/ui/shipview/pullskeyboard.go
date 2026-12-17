package shipview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type keyRowPR struct {
	frame  int
	wt     core.Worktree
	pr     forge.PR
	merged bool
	menu   func() []menus.MenuItem
}

type keyRowTree struct {
	frame int
	name  string
	menu  func() []menus.MenuItem
}

func (u *ShipView) keyPR(merged bool) (keyRowPR, bool) {
	v := u.Review()
	k := v.keyRow
	if k.menu == nil || !InReview(u.FocusArea()) || v.TreeShown() || k.frame < v.Frame-1 {
		return keyRowPR{}, false
	}
	if k.merged && !merged {
		return keyRowPR{}, false
	}
	return k, true
}

func (u *ShipView) KeyboardPRMenu(focus uiview.FocusArea) (string, []menus.MenuItem, bool) {
	if !InReview(focus) || focus != u.FocusArea() {
		return "", nil, false
	}
	v := u.Review()
	if t := v.keyTree; v.TreeShown() {
		if t.menu == nil || t.frame < v.Frame-1 {
			return "", nil, false
		}
		return t.name, t.menu(), true
	}
	k, ok := u.keyPR(true)
	if !ok {
		return "", nil, false
	}
	return fmt.Sprintf("#%d %s", k.pr.Number, k.pr.Title), k.menu(), true
}
