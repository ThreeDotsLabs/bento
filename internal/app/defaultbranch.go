package app

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type defaultBranches struct {
	mu sync.Mutex
	of map[core.ID]string
}

func (d *defaultBranches) keep(spaceID core.ID, branch string) {
	if branch == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.of == nil {
		d.of = map[core.ID]string{}
	}
	d.of[spaceID] = branch
}

func (d *defaultBranches) get(spaceID core.ID) (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b, ok := d.of[spaceID]
	return b, ok
}

func (a *App) withDefaultBranch(spaceID core.ID, dir string, then func(branch string)) {
	if b, ok := a.defaults.get(spaceID); ok {
		then(b)
		return
	}
	tool := a.Worktrees
	a.background(func() {
		b := tool.DefaultBranch(dir)
		a.defaults.keep(spaceID, b)
		a.post(func() { then(b) })
	})
}
