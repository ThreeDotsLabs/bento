package app

import (
	"cmp"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type spaceSettingsCache struct {
	mu     sync.Mutex
	last   map[string]spaceSettingsRead
	silent map[string]bool
}

const spaceSettingsWait = 500 * time.Millisecond

type spaceSettingsRead struct {
	stamp string
	space *spacesettings.Space
}

func (a *App) SpaceSettings(root string) *spacesettings.Space {
	dir := expandPath(a.Files, root)
	c := &a.spaceSettings
	kept := func(silent bool) *spacesettings.Space {
		c.mu.Lock()
		defer c.mu.Unlock()
		if silent {
			c.silent[dir] = true
		}
		return cmp.Or(c.last[dir].space, spacesettings.Unread(dir))
	}
	c.mu.Lock()
	if c.last == nil {
		c.last, c.silent = map[string]spaceSettingsRead{}, map[string]bool{}
	}
	silent := c.silent[dir]
	c.mu.Unlock()
	if silent {
		return kept(false)
	}
	s, ok := answersIn("space settings", spaceSettingsWait, func() *spacesettings.Space { return a.readSpaceSettings(dir) })
	if !ok {
		return kept(true)
	}
	return s
}

func (a *App) spaceSettingsSilent(dir string) {
	c := &a.spaceSettings
	c.mu.Lock()
	if c.last == nil {
		c.last, c.silent = map[string]spaceSettingsRead{}, map[string]bool{}
	}
	c.silent[dir] = true
	c.mu.Unlock()
	crash.Go("space settings", func() { a.readSpaceSettings(dir) })
}

func (a *App) readSpaceSettings(dir string) *spacesettings.Space {
	c := &a.spaceSettings
	stamp := settingsStamp(a.Files, dir)
	c.mu.Lock()
	was, ok := c.last[dir]
	c.mu.Unlock()
	s := was.space
	if !ok || was.stamp != stamp {
		s = spacesettings.Read(a.Files, dir, was.space, nil)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last[dir] = spaceSettingsRead{stamp: stamp, space: s}
	delete(c.silent, dir)
	return s
}

func settingsStamp(fsys files.FS, dir string) string {
	var out string
	for _, l := range []spacefile.Layer{spacefile.Project, spacefile.Mine} {
		if fi, err := fsys.Stat(filepath.Join(dir, l.Rel())); err == nil {
			out += fi.ModTime().Format(time.RFC3339Nano) + "/" + strconv.FormatInt(fi.Size(), 10)
		}
		out += "|"
	}
	return out
}

func (a *App) removeSpaceSetting(now time.Time, ev core.SpaceSettingRemoveRequested) {
	side := spacesettings.You
	if ev.Team {
		side = spacesettings.Team
	}
	root := expandPath(a.Files, ev.Path)
	was, _ := a.State.Space(ev.SpaceID)
	allows := ev.Key == editsKey && !ev.Team && spacefile.SameValue(ev.Text, string(core.EditsAllow))
	err := spacesettings.Set(a.Files, root, side, ev.Key, ev.Text)
	if allows && allowEnded(was) {
		err = nil
	}
	if err != nil {
		n := core.Notice{Title: "Couldn't change " + ev.Key, Body: fullStop(spaceWriteWords(a.State.PlaceNameOfPath(root), root, err)), SpacePath: ev.Path}
		if ev.Key == editsKey && !ev.Team && allowEnded(was) {
			n = a.stillSaysAllow(was, root, err)
		}
		a.apply(now, core.AddNotice{Notice: n})
		return
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[ev.SpaceID] = f.Hash
		if allows {
			a.apply(now, core.SetAllowGiven{SpaceID: ev.SpaceID, Given: &core.AllowGiven{In: f.Sandbox.Type}})
		}
	}
	if err := a.loadSpaceFile(now, ev.SpaceID); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't read the space's files", Body: spaceReadWords(err), SpacePath: ev.Path}})
		return
	}
	a.tryAfterHand(now, ev.SpaceID, was.Sandbox, ev.Team)
}
