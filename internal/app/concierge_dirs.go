package app

import (
	"time"
)

const DirRecheck = 30 * time.Second

type dirCheck struct {
	ok   bool
	at   time.Time
	busy bool
}

func (a *App) dirExists(dir string) bool {
	if a.DirExists != nil {
		return a.DirExists(dir)
	}
	info, err := a.Files.Stat(dir)
	return err == nil && info.IsDir()
}

func (a *App) checkedDir(dir string) bool {
	if a.conc.dirs == nil {
		a.conc.dirs = map[string]*dirCheck{}
	}
	c, seen := a.conc.dirs[dir]
	if !seen {
		c = &dirCheck{ok: true}
		a.conc.dirs[dir] = c
	}
	if !c.busy && (!seen || a.now().Sub(c.at) >= DirRecheck) {
		c.busy = true
		a.background(func() {
			ok := a.dirExists(dir)
			a.post(func() {
				c.ok, c.at, c.busy = ok, a.now(), false
			})
		})
	}
	return c.ok
}
