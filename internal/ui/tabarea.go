package ui

import (
	"image"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type tabArea struct {
	tabs        tabsView
	pane        paneView
	window      bool
	focusedTab  core.ID
	previousTab core.ID
	refocus     bool
	shownPane   core.ID
	paneAt      image.Point
}

type areaHome struct {
	wt    *core.Worktree
	strip *core.TabStrip
	area  uiview.FocusArea
}

func (h areaHome) worktree() core.Worktree {
	if h.wt == nil {
		return core.Worktree{}
	}
	return *h.wt
}

func (h areaHome) activeTab() (core.Tab, bool) {
	for i := range h.strip.Tabs {
		if h.strip.Tabs[i].ID == h.strip.ActiveTabID {
			return h.strip.Tabs[i], true
		}
	}
	return core.Tab{}, false
}

func (a *tabArea) home(u *UI) (areaHome, bool) {
	if a.window {
		return areaHome{strip: &u.state.Terminal.TabStrip, area: uiview.AreaTerminal}, true
	}
	wt := u.activeWorktreePlace()
	if wt == nil {
		return areaHome{}, false
	}
	return areaHome{wt: wt, strip: &wt.TabStrip, area: uiview.AreaPane}, true
}

func (u *UI) activeWorktreePlace() *core.Worktree {
	id := u.state.ActiveWorktreeID
	if id == "" {
		return nil
	}
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			if sp.Worktrees[j].ID == id {
				return &sp.Worktrees[j]
			}
		}
	}
	return nil
}

func (u *UI) askRefocus() { u.main.refocus, u.terminal.refocus = true, true }
