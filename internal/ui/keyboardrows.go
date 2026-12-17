package ui

import (
	"path"
	"slices"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) keyboardRows(gtx layout.Context) []keyboardRow {
	switch u.popup.Origin {
	case uiview.AreaFiles, uiview.AreaSpaces:
		if k, ok := u.fileKeyboardRow(u.popup.Origin); ok {
			return []keyboardRow{k}
		}
	case uiview.AreaCommit:
		wt, ok := u.state.ActiveWorktree()
		if !ok || !u.docks.shown(uiview.TwCommit) {
			return nil
		}
		if about, items, ok := u.Commit.KeyboardMenu(&u.ShipView, gtx, wt); ok {
			return []keyboardRow{{source: "commit-row", about: "commit " + about, target: shortPath(about), items: items}}
		}
	case uiview.AreaPulls, uiview.AreaBranch:
		return u.pullsKeyboardRows(gtx, u.popup.Origin)
	case uiview.AreaCompose:
		if k, ok := u.composeKeyboardRow(); ok {
			return []keyboardRow{k}
		}
	case uiview.AreaAgents:
		if sp, items, ok := u.Agents.HeadMenu(&u.WindowView); ok {
			return []keyboardRow{{source: "agents-head:" + string(sp.ID), about: "space " + sp.Name + " agents group", target: sp.Name, items: items}}
		}
	case uiview.AreaTerminal:
		if !u.docks.shown(uiview.TwTerminal) {
			return nil
		}
		if tab, ok := u.state.TerminalTabActive(); ok && u.shells != nil {
			if pane := tab.Active(); pane.ID != "" {
				if t := u.shells(pane.ID); t != nil {
					return []keyboardRow{{source: "terminal-shell", about: "terminal " + tab.Title, target: tab.Title, items: u.TermMenu(gtx, u.Term.State(pane.ID), t, pane)}}
				}
			}
		}
	}
	if u.OverviewOpen() {
		if id, items, ok := u.Overview.SelectedTileMenu(&u.WindowView); ok {
			name := "tile"
			if ag, ok := u.state.AgentForPane(id); ok {
				name = u.AgentTitle(&ag)
			}
			return []keyboardRow{{source: "tile:" + string(id), about: "overview tile " + name, target: name, items: items}}
		}
	}
	return nil
}

func (u *UI) fileKeyboardRow(area uiview.FocusArea) (keyboardRow, bool) {
	host := u.SpacesFileHost(false, 0).Key
	if area == uiview.AreaFiles {
		host = u.WindowFileHost().Key
	}
	sel, rows := u.treeSel(host)
	i := uiview.FileCursor(rows, *sel)
	if i < 0 {
		return keyboardRow{}, false
	}
	r := rows[i]
	target := r.File.Name
	if n := u.SelectedCount(host, r.Worktree.ID, r.File.Path); n > 1 {
		target = kit.Plural(n, "item", "items")
	}
	wt, p := r.Worktree.ID, r.File.Path
	alive := func() bool {
		_, rows := u.treeSel(host)
		return slices.ContainsFunc(rows, func(r uiview.TreeRow) bool {
			return r.File != nil && r.Worktree != nil && r.Worktree.ID == wt && r.File.Path == p
		})
	}
	return keyboardRow{source: "file:" + host, about: "file " + r.File.Path, target: target, items: u.FileRowMenu(host, *r.Worktree, *r.File), alive: alive}, true
}

func (u *UI) composeKeyboardRow() (keyboardRow, bool) {
	i := slices.IndexFunc(u.compose.shown, func(r composeRow) bool { return r.id == u.compose.sel })
	if i < 0 || u.compose.sel == "" {
		return keyboardRow{}, false
	}
	r := u.compose.shown[i]
	id := r.id
	alive := func() bool {
		return slices.ContainsFunc(u.compose.shown, func(r composeRow) bool { return r.id == id })
	}
	wt, ok := u.state.Worktree(u.compose.wt)
	if !ok {
		return keyboardRow{}, false
	}
	if r.container != nil {
		name := r.container.Service
		return keyboardRow{source: "compose:" + r.id, about: "container " + name, target: name, items: u.composeContainerMenu(wt, r.stack, *r.container), alive: alive}, true
	}
	name := path.Base(r.stack.File.Path)
	return keyboardRow{source: "compose:" + r.id, about: "stack " + name, target: name, items: u.composeStackMenu(wt, r.stack), alive: alive}, true
}

func (u *UI) pullsKeyboardRows(gtx layout.Context, area uiview.FocusArea) []keyboardRow {
	if name, items, ok := u.KeyboardPRMenu(area); ok {
		return []keyboardRow{{source: "pr-row", about: "pull request " + name, target: name, items: items}}
	}
	return nil
}

func shortPath(p string) string {
	dir, base := path.Split(p)
	if dir == "" {
		return p
	}
	return path.Join(path.Base(dir), base)
}

func (u *UI) boxAgent() (core.Agent, string, bool) {
	if !u.OverviewOpen() {
		return u.ActiveAgent()
	}
	id := u.state.InFront()
	if id == "" {
		id = u.state.Overview.Selected
	}
	ag, ok := u.state.AgentForPane(id)
	if !ok {
		return core.Agent{}, "", false
	}
	return ag, u.AgentTitle(&ag), true
}
