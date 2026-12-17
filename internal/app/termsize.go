package app

import (
	"fmt"
	"path/filepath"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type termSizes struct {
	pane    map[core.ID][2]int
	tab     atomic.Pointer[[2]int]
	lastRun [2]int
}

var defaultGrid = [2]int{80, 24}

func (a *App) PaneSized(pane core.ID, cols, rows int) {
	if a.sizes.pane == nil {
		a.sizes.pane = map[core.ID][2]int{}
	}
	a.sizes.pane[pane] = [2]int{cols, rows}
}

func (a *App) TabSized(cols, rows int) {
	grid := [2]int{cols, rows}
	old := a.sizes.tab.Load()
	if old != nil && *old == grid {
		return
	}
	a.sizes.tab.Store(&grid)
	for id, s := range a.sessions.each() {
		if had, drawn := a.sizes.pane[id]; drawn && (old == nil || had != *old) {
			continue
		}
		t := s.terminal()
		if t == nil {
			continue
		}
		if err := t.Resize(cols, rows); err == nil {
			a.PaneSized(id, cols, rows)
		}
	}
}

func (a *App) tabGrid() ([2]int, bool) {
	if g := a.sizes.tab.Load(); g != nil {
		return *g, true
	}
	return defaultGrid, false
}

type termGrid struct {
	cols, rows int
	wait       bool
}

func (a *App) startSize(pane core.ID) (cols, rows int) {
	g := a.paneGrid(pane, false)
	return g.cols, g.rows
}

func (a *App) paneGrid(pane core.ID, running bool) termGrid {
	if g, ok := a.sizes.pane[pane]; ok {
		return termGrid{cols: g[0], rows: g[1]}
	}
	g, ok := a.tabGrid()
	if !ok && a.sizes.lastRun[0] > 0 {
		g = a.sizes.lastRun
	}
	return termGrid{cols: g[0], rows: g[1], wait: running}
}

const tabGridFile = "tab.grid"

func (a *App) saveTabGrid() {
	g, ok := a.tabGrid()
	if a.HistoryDir == "" || !ok {
		return
	}
	if err := a.Files.MkdirAll(a.HistoryDir, historyDirMode); err != nil {
		return
	}
	_ = a.Files.WriteFile(filepath.Join(a.HistoryDir, tabGridFile), fmt.Appendf(nil, "%d %d\n", g[0], g[1]), historyFileMode)
}

func (a *App) readLastTabGrid() {
	if a.HistoryDir == "" {
		return
	}
	b, err := a.Files.ReadFile(filepath.Join(a.HistoryDir, tabGridFile))
	if err != nil {
		return
	}
	var cols, rows int
	if n, _ := fmt.Sscanf(string(b), "%d %d", &cols, &rows); n == 2 && cols > 0 && rows > 0 {
		a.sizes.lastRun = [2]int{cols, rows}
	}
}
