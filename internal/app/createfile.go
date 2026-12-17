package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/newfile"
)

const maxGoPackageFile = 4 << 20

func (a *App) createFile(ev core.FileCreateRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	root := expandHome(a.Files, wt.Path)
	a.background(func() {
		err := makeNew(a.Files, root, ev)
		a.post(func() {
			if err != nil {
				title := "New file failed"
				if ev.Dir {
					title = "New directory failed"
				}
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: title, Body: errSentence(err)}})
				return
			}
			if ev.Dir {
				a.addEmptyDir(wt.ID, ev.Path)
			} else {
				a.apply(a.now(), core.OpenFile{WorktreeID: wt.ID, Path: ev.Path, Pin: true})
			}
			a.refreshFileList(wt.ID)
			a.refreshChanges(wt.ID)
		})
	})
}

func makeNew(fsys files.FS, root string, ev core.FileCreateRequested) error {
	rel := filepath.FromSlash(ev.Path)
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("%s is not a path in the worktree", ev.Path)
	}
	r, err := treeRoot(fsys, root)
	if err != nil {
		return err
	}
	defer r.Close()
	if ev.Dir {
		return r.MkdirAll(rel, 0o755)
	}
	dir := filepath.Dir(rel)
	if err := r.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	text := newfile.Content(ev.Path, ev.Template, goPackageIn(r, dir, filepath.Join(root, dir)))
	f, err := r.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists", filepath.Base(rel))
	}
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func goPackageIn(r files.Root, dir, abs string) string {
	entries, _ := files.ReadDirIn(r, dir)
	fromTest := ""
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".go") {
			continue
		}
		src, err := files.ReadIn(r, filepath.Join(dir, name), maxGoPackageFile)
		if err != nil {
			continue
		}
		pkg := newfile.GoPackage(string(src))
		switch {
		case pkg == "":
		case !strings.HasSuffix(name, "_test.go"):
			return pkg
		case fromTest == "":
			fromTest = strings.TrimSuffix(pkg, "_test")
		}
	}
	if fromTest != "" {
		return fromTest
	}
	return newfile.PackageOfDir(filepath.ToSlash(abs))
}

func (a *App) EmptyDirs(wt core.ID) []string {
	a.editor.mu.Lock()
	made := a.editor.emptyDirs[wt]
	l, ok := a.editor.lists[wt]
	a.editor.mu.Unlock()
	if !ok || len(l.EmptyDirs()) == 0 {
		return made
	}
	if len(made) == 0 {
		return l.EmptyDirs()
	}
	dirs := slices.Concat(l.EmptyDirs(), made)
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

func (a *App) addEmptyDir(wt core.ID, dir string) {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	if a.editor.emptyDirs == nil {
		a.editor.emptyDirs = map[core.ID][]string{}
	}
	if !slices.Contains(a.editor.emptyDirs[wt], dir) {
		a.editor.emptyDirs[wt] = append(slices.Clone(a.editor.emptyDirs[wt]), dir)
	}
}

func (a *App) renameEmptyDirs(wt core.ID, from, to string) {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	dirs := slices.Clone(a.editor.emptyDirs[wt])
	changed := false
	for i, d := range dirs {
		if d == from || strings.HasPrefix(d, from+"/") {
			dirs[i], changed = path.Join(to, strings.TrimPrefix(d, from)), true
		}
	}
	if changed {
		a.editor.emptyDirs[wt] = dirs
	}
}

func (a *App) pruneEmptyDirs(wt core.ID, root string) {
	a.editor.mu.Lock()
	dirs := a.editor.emptyDirs[wt]
	a.editor.mu.Unlock()
	if len(dirs) == 0 {
		return
	}
	gone := map[string]bool{}
	r, rerr := treeRoot(a.Files, root)
	if rerr == nil {
		defer r.Close()
	}
	for _, d := range dirs {
		if rerr != nil {
			gone[d] = true
		} else if st, err := r.Lstat(filepath.FromSlash(d)); err != nil || !st.IsDir() {
			gone[d] = true
		}
	}
	if len(gone) == 0 {
		return
	}
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	a.editor.emptyDirs[wt] = slices.DeleteFunc(slices.Clone(a.editor.emptyDirs[wt]), func(d string) bool { return gone[d] })
}
