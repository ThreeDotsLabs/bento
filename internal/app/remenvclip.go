package app

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvCopies struct {
	mu    sync.Mutex
	panes map[core.ID]remenv.WaitingCopy
}

func (a *App) waitRemEnvCopy(pane core.ID, text string) {
	c := &a.remEnvsState().copies
	c.mu.Lock()
	if c.panes == nil {
		c.panes = map[core.ID]remenv.WaitingCopy{}
	}
	c.panes[pane] = remenv.WaitingCopy{Text: text, At: a.now(), Fresh: true}
	c.mu.Unlock()
	a.redraw()
}

func (a *App) RemEnvCopy(pane core.ID) (remenv.WaitingCopy, bool) {
	c := &a.remEnvsState().copies
	c.mu.Lock()
	defer c.mu.Unlock()
	w, ok := c.panes[pane]
	return w, ok
}

func (a *App) HoldRemEnvCopy(pane core.ID) {
	c := &a.remEnvsState().copies
	c.mu.Lock()
	defer c.mu.Unlock()
	if w, ok := c.panes[pane]; ok {
		w.Fresh = false
		c.panes[pane] = w
	}
}

func (a *App) DropRemEnvCopy(pane core.ID) {
	c := &a.remEnvsState().copies
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.panes, pane)
}
