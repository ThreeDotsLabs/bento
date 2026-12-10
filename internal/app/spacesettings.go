package app

import (
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"

	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type spaceSettingsCache struct {
	mu   sync.Mutex
	last map[string]spaceSettingsRead
}

type spaceSettingsRead struct {
	stamp string
	space *spacesettings.Space
}

func (a *App) SpaceSettings(root string) *spacesettings.Space {
	dir := expandPath(a.Files, root)
	stamp := settingsStamp(a.Files, dir)
	c := &a.spaceSettings
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[string]spaceSettingsRead{}
	}
	was, ok := c.last[dir]
	if ok && was.stamp == stamp {
		return was.space
	}
	s := spacesettings.Read(a.Files, dir, was.space, nil)
	c.last[dir] = spaceSettingsRead{stamp: stamp, space: s}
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
	if err := spacesettings.Set(a.Files, root, side, ev.Key, ev.Text); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't change " + ev.Key, Body: fullStop(spaceWriteWords(a.State.PlaceNameOfPath(root), root, err)), SpacePath: ev.Path}})
		return
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[ev.SpaceID] = f.Hash
	}
	if err := a.loadSpaceFile(now, ev.SpaceID); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't read the space's files", Body: spaceReadWords(err), SpacePath: ev.Path}})
	}
}
