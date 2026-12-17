package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
)

func (a *App) SandboxCacheState(spaceID core.ID) sandbox.CacheState {
	return a.sbx.caches[spaceID]
}

func (a *App) RefreshSandboxCaches(spaceID core.ID) { a.cacheJob(spaceID, false) }

func (a *App) EmptySandboxCaches(spaceID core.ID) { a.cacheJob(spaceID, true) }

func (a *App) cacheJob(spaceID core.ID, empty bool) {
	sp, ok := a.State.Space(spaceID)
	if !ok || a.sbx.caches[spaceID].Doing != "" || (sp.Sandbox.Type != core.SandboxMac && sp.Sandbox.Type != core.SandboxDocker) {
		return
	}
	if a.sbx.caches == nil {
		a.sbx.caches = map[core.ID]sandbox.CacheState{}
	}
	st := a.sbx.caches[spaceID]
	st.Doing, st.Problem = "Reading", ""
	if empty {
		st.Doing = "Emptying"
	}
	a.sbx.caches[spaceID] = st
	s := &sandboxStart{sp: startSpace(sp), sb: sp.Sandbox, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	mac := a.macDirs(spaceID)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var bytes int64
		var err error
		if sp.Sandbox.Type == core.SandboxMac {
			folders := []string{mac.gocache, mac.gomod, mac.npm, filepath.Join(mac.root, "caches")}
			if empty {
				err = emptyFolders(a.Files, folders)
			}
			bytes = folderBytes(a.Files, folders)
		} else {
			bytes, err = a.dockerCaches(ctx, s, empty)
		}
		a.post(func() {
			st := sandbox.CacheState{Bytes: bytes, At: a.now()}
			if err != nil {
				st.Problem = err.Error()
			}
			a.sbx.caches[spaceID] = st
		})
	})
}

func (a *App) dockerCaches(ctx context.Context, s *sandboxStart, empty bool) (int64, error) {
	eng, _, err := a.sandboxEngine(ctx, s)
	if err != nil {
		return 0, err
	}
	own := map[string]bool{}
	found, _ := caches.Detect(a.Files, expandPath(a.Files, s.sp.Path))
	for _, m := range caches.Resolve(s.settings.InstallID, s.sp.ID, caches.Choices(s.sb.Caches, found), "", "", a.Files.Getenv) {
		if m.Owned && m.Strategy != core.CacheShared {
			own[m.Volume] = true
		}
	}
	var problem error
	if empty {
		for name := range own {
			if err := eng.RemoveVolume(ctx, name); err != nil && problem == nil {
				problem = fmt.Errorf("a cache is in use: close this space's agents and empty again (%v)", err)
			}
		}
	}
	d, err := eng.DiskUsage(ctx)
	if err != nil {
		return 0, err
	}
	var bytes int64
	for _, v := range d.Volumes {
		if own[v.Name] && v.Size > 0 {
			bytes += v.Size
		}
	}
	return bytes, problem
}

func folderBytes(fsys files.FS, dirs []string) int64 {
	var n int64
	for _, dir := range dirs {
		_ = fsys.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if info, err := d.Info(); err == nil {
					n += info.Size()
				}
			}
			return nil
		})
	}
	return n
}

func emptyFolders(fsys files.FS, dirs []string) error {
	for _, dir := range dirs {
		r, err := files.OpenFenced(fsys, filepath.Dir(dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		err = emptyIn(r, filepath.Base(dir))
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func emptyIn(r files.Root, name string) error {
	info, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return r.Remove(name)
	}
	entries, err := files.ReadDirIn(r, name)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := files.RemoveAllIn(r, filepath.Join(name, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
