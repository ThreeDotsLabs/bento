package shipview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func NeedsGit(sp core.Space, it menus.MenuItem) menus.MenuItem {
	if !sp.NoGit {
		return it
	}
	it.Disabled, it.Hint, it.Action, it.Sub, it.Danger = true, core.NeedsGit, nil, nil, false
	return it
}

func NeedsGitAll(sp core.Space, items []menus.MenuItem) []menus.MenuItem {
	if !sp.NoGit {
		return items
	}
	for i := range items {
		if items[i].Id != "" {
			items[i] = NeedsGit(sp, items[i])
		}
	}
	return items
}
