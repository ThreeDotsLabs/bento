package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) newScratch(now time.Time, ev core.ScratchRequested) {
	if a.ScratchDir == "" {
		return
	}
	if err := a.Files.MkdirAll(a.ScratchDir, 0o755); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create the scratch folder", Body: errSentence(err)}})
		return
	}
	for n := 1; ; n++ {
		p := filepath.Join(a.ScratchDir, fmt.Sprintf("scratch_%d%s", n, ev.Ext))
		f, err := a.Files.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create a scratch file", Body: errSentence(err)}})
			return
		}
		_ = f.Close()
		a.editor.mu.Lock()
		a.editor.scratches = append([]string{p}, a.editor.scratches...)
		a.editor.scratchesAt = time.Time{}
		a.editor.mu.Unlock()
		a.apply(now, core.OpenFile{WorktreeID: ev.WorktreeID, Path: p, Scratch: true, Pin: true})
		return
	}
}

func (a *App) Scratches() []string {
	if a.ScratchDir == "" {
		return nil
	}
	a.editor.mu.Lock()
	cached := a.editor.scratches
	fresh := a.now().Sub(a.editor.scratchesAt) < 5*time.Second
	start := !fresh && !a.editor.scratchesBusy
	if start {
		a.editor.scratchesBusy = true
	}
	a.editor.mu.Unlock()
	if start {
		dir := a.ScratchDir
		a.background(func() {
			listed := listScratches(a.Files, dir)
			a.post(func() {
				a.editor.mu.Lock()
				a.editor.scratches, a.editor.scratchesAt, a.editor.scratchesBusy = listed, a.now(), false
				a.editor.mu.Unlock()
			})
		})
	}
	return cached
}

func listScratches(fsys files.FS, dir string) []string {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil
	}
	type item struct {
		path string
		mod  time.Time
	}
	var items []item
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, item{filepath.Join(dir, e.Name()), info.ModTime()})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mod.After(items[j].mod) })
	var out []string
	for _, it := range items {
		out = append(out, it.path)
	}
	return out
}

func (a *App) filePath(wt core.ID, path string) (string, bool) {
	if filepath.IsAbs(path) {
		return path, true
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return "", false
	}
	return filepath.Join(dir, filepath.FromSlash(path)), true
}
