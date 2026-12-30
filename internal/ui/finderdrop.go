package ui

import (
	"slices"
	"sync"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	FinderDragLeave = iota
	FinderDragOver
	FinderDrop
)

type finderDrops struct {
	mu         sync.Mutex
	kind       int
	paths      []string
	mods       key.Modifiers
	drop       bool
	answer     int
	invalidate func()
	target     fileDrop
	targetHost string
	at         f32.Point
	look       func(paths []string, then func(folder bool))
	noFolder   bool
	unasked    bool
	field      string
	dropped    map[string]string
}

func (u *UI) FinderOverField(key string, over bool) bool {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kind == FinderDragLeave && !f.drop {
		if f.field == key {
			f.field = ""
		}
		return false
	}
	switch {
	case over:
		f.field, f.target = key, fileDrop{}
		f.answer = 1
	case f.field == key:
		f.field, f.answer = "", 0
	}
	return over
}

func (u *UI) TakeFinderDrop(key string) (string, bool) {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.dropped[key]
	delete(f.dropped, key)
	return p, ok
}

func (u *UI) FinderDrag(kind int, paths []string, mods key.Modifiers) int {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kind, f.mods = kind, mods
	if paths != nil && !slices.Equal(paths, f.paths) {
		f.paths, f.noFolder = paths, false
		if f.look != nil {
			f.look(paths, func(folder bool) { f.looked(paths, folder) })
		}
	}
	if kind == FinderDrop {
		f.drop = true
	}
	if kind == FinderDragLeave {
		f.target, f.answer = fileDrop{}, 0
	}
	if f.invalidate != nil {
		f.invalidate()
	}
	if f.onWindow() && kind != FinderDragLeave {
		if f.noFolder && f.unasked {
			return 0
		}
		return 1
	}
	return f.answer
}

func (f *finderDrops) looked(paths []string, folder bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.Equal(paths, f.paths) {
		f.noFolder = !folder
	}
}

func (u *UI) SetFinderLook(look func(paths []string, then func(folder bool))) {
	u.finder.mu.Lock()
	defer u.finder.mu.Unlock()
	u.finder.look = look
}

func (u *UI) projectAsked() (d *dialogState, asked bool) {
	switch {
	case u.dialog.kind == uiview.DialogNewSpace:
		return u.dialog, true
	case !u.startShows() || u.Modal() != "":
		return nil, false
	case u.startNoAgent():
		return nil, true
	}
	return u.startDraft(), true
}

func (f *finderDrops) onWindow() bool {
	return f.field == "" && !f.target.ok && f.target.why == ""
}

func (u *UI) FilesDropped() bool {
	u.finder.mu.Lock()
	defer u.finder.mu.Unlock()
	return u.finder.drop && (!u.finder.noFolder || u.startShows())
}

func (u *UI) SetFinderInvalidate(f func()) {
	u.finder.mu.Lock()
	u.finder.invalidate = f
	u.finder.mu.Unlock()
}

func (u *UI) finderOver(host string, at f32.Point, geo uiview.TreeGeo) {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kind == FinderDragLeave && !f.drop {
		return
	}
	drop := u.dropAt(host, geo, at, "", nil)
	if drop.pane != "" {
		drop = fileDrop{}
	}
	if why := u.state.RemEnvFileWhy(core.FileOpFinderDrop, "", drop.wt); drop.ok && why != "" {
		drop = fileDrop{why: why}
	}
	f.target, f.targetHost, f.at = drop, host, at
	f.answer = 0
	if drop.ok {
		f.answer = 1
		if f.mods.Contain(keymap.Shortcut()) {
			f.answer = 2
		}
	}
}

func (u *UI) finderLeft(host string) {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.targetHost == host {
		f.target, f.answer = fileDrop{}, 0
	}
}

func (u *UI) finderTick() {
	f := &u.finder
	form, asked := u.projectAsked()
	f.mu.Lock()
	f.unasked = !asked
	if !f.drop {
		f.mu.Unlock()
		return
	}
	t, paths, move := f.target, f.paths, f.mods.Contain(keymap.Shortcut())
	field, onWindow, noFolder := f.field, f.onWindow(), f.noFolder
	f.drop, f.kind, f.target, f.answer, f.paths, f.field = false, FinderDragLeave, fileDrop{}, 0, nil, ""
	if field == projectDropKey && (len(paths) > 1 || form == nil) {
		field, onWindow = "", true
	}
	if onWindow && noFolder && form != nil {
		field = projectDropKey
	}
	if field != "" && len(paths) > 0 {
		if f.dropped == nil {
			f.dropped = map[string]string{}
		}
		f.dropped[field] = paths[0]
		f.mu.Unlock()
		u.WakeAt(u.now)
		return
	}
	f.mu.Unlock()
	if onWindow && len(paths) > 0 {
		u.sink.Push(core.AddDropped{Paths: paths, Behind: u.Modal() != "", Asked: asked})
		return
	}
	if !t.ok || len(paths) == 0 {
		return
	}
	u.sink.Push(core.PasteFiles{WorktreeID: t.wt, Dir: t.dir, Sources: paths, Move: move})
	u.openPasteDir(t.wt, t.dir)
}

func (u *UI) finderRing(host string, wt core.ID, p string) (ring, under bool) {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.target
	if f.kind != FinderDragOver || f.targetHost != host || !t.ok || t.wt != wt || t.ring == "" {
		return false, false
	}
	return p == t.ring, p != t.ring && core.Under(p, t.ring)
}

func (u *UI) finderActive() bool {
	u.finder.mu.Lock()
	defer u.finder.mu.Unlock()
	return u.finder.kind == FinderDragOver
}

func (u *UI) finderWhy(host string) (f32.Point, string) {
	f := &u.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kind != FinderDragOver || f.targetHost != host {
		return f32.Point{}, ""
	}
	return f.at, f.target.why
}
