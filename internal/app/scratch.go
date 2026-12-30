package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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
		a.editScratches(true, func(l []string) []string { return append([]string{p}, l...) })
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
	gen := a.editor.scratchesGen
	if start {
		a.editor.scratchesBusy = true
	}
	a.editor.mu.Unlock()
	if start {
		dir := a.ScratchDir
		a.background(func() {
			if a.scratchesListed(gen, listScratches(a.Files, dir)) && a.OnOutput != nil {
				a.OnOutput()
			}
		})
	}
	return cached
}

func (a *App) scratchesListed(gen int, listed []string) bool {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	a.editor.scratchesBusy = false
	if a.editor.scratchesGen != gen {
		return false
	}
	a.editor.scratchesAt = a.now()
	changed := !slices.Equal(listed, a.editor.scratches)
	a.editor.scratches = listed
	return changed
}

func (a *App) editScratches(relist bool, edit func([]string) []string) {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	a.editor.scratches = edit(slices.Clone(a.editor.scratches))
	a.editor.scratchesAt = a.now()
	if relist {
		a.editor.scratchesAt = time.Time{}
	}
	a.editor.scratchesGen++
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
