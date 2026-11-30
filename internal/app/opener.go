package app

import (
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const openerFor = 10 * time.Second

const openersKept = 1024

type openerEntry struct {
	name   string
	at     time.Time
	have   bool
	asking bool
}

type openers struct {
	mu sync.Mutex
	m  map[string]*openerEntry
}

func (a *App) OpensWith(target string) string {
	key := openerKey(target)
	if key == "" {
		return ""
	}
	c := &a.openers
	c.mu.Lock()
	if c.m == nil || len(c.m) > openersKept {
		c.m = map[string]*openerEntry{}
	}
	e := c.m[key]
	if e == nil {
		e = &openerEntry{}
		c.m[key] = e
	}
	ask := (!e.have || time.Since(e.at) >= openerFor) && !e.asking
	e.asking = e.asking || ask
	c.mu.Unlock()
	if ask {
		a.readPath(func() {
			name := a.askOpener(target)
			c.mu.Lock()
			changed := !e.have || e.name != name
			e.name, e.at, e.have, e.asking = name, time.Now(), true, false
			c.mu.Unlock()
			if changed && a.OnOutput != nil {
				a.OnOutput()
			}
		})
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return e.name
}

func openerKey(target string) string {
	if filepath.IsAbs(target) {
		return target
	}
	u, err := url.Parse(target)
	if err != nil || u.Scheme == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + ":"
}

func (a *App) askOpener(target string) string {
	if !filepath.IsAbs(target) {
		return a.defaultApp(target)
	}
	real, ok := safeFile(a.Files, target)
	if !ok {
		if _, err := a.Files.Stat(target); err == nil {
			return a.fileManager()
		}
		return ""
	}
	if st, err := a.Files.Stat(real); err == nil && st.IsDir() {
		return a.fileManager()
	}
	return a.defaultApp(real)
}

func (a *App) defaultApp(target string) string {
	if a.DefaultApp == nil {
		return ""
	}
	return a.DefaultApp(target)
}

func (a *App) fileManager() string {
	if a.FileManager == "" {
		return "Finder"
	}
	return a.FileManager
}
