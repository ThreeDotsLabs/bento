package app

import (
	"cmp"
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type ranFoldersRead struct {
	looking bool
	again   bool
	silent  sync.Map
}

const sqliteWait = 3 * time.Second

func (a *App) RefreshRanFolders() {
	if a.ranFolders.looking {
		a.ranFolders.again = true
		return
	}
	a.ranFolders.looking = true
	skip := a.ranFoldersSkip()
	a.background(func() {
		kept := a.readRanFolders(skip)
		a.post(func() {
			a.ranFolders.looking = false
			a.apply(a.now(), core.SetRanFolders{Folders: kept})
			if a.ranFolders.again {
				a.ranFolders.again = false
				a.RefreshRanFolders()
			}
		})
	})
}

func (a *App) readRanFolders(skip []string) []core.RanFolder {
	found := agent.RanFolders(agent.FolderReading{Files: a.Files, Query: a.sqliteQuery})
	kept := core.RanFoldersThere(found, a.ranPlaces(found), skip)
	goos, home := cmp.Or(a.LocalOS, runtime.GOOS), a.homeDir()
	for i := range kept {
		kept[i].Guarded = macGuarded(goos, home, kept[i].Path)
	}
	return kept
}

func (a *App) ranPlaces(found []core.RanFolder) func(string) (string, bool) {
	var paths []string
	seen := map[string]bool{}
	for _, f := range found {
		if p := filepath.Clean(f.Path); !seen[p] && filepath.IsAbs(p) {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	type place struct {
		at string
		ok bool
	}
	places := make([]place, len(paths))
	sideBySide("looking at folders agents ran in", len(paths), func(i int) {
		p := paths[i]
		if _, silent := a.ranFolders.silent.LoadOrStore(p, true); silent {
			return
		}
		places[i], _ = answersIn("looking at a folder agents ran in", ranFolderLookFor, func() place {
			defer a.ranFolders.silent.Delete(p)
			at, ok := a.projectPlace(p)
			return place{at, ok}
		})
	})
	by := make(map[string]place, len(paths))
	for i, p := range paths {
		by[p] = places[i]
	}
	return func(p string) (string, bool) { return by[p].at, by[p].ok }
}

func (a *App) ranFoldersSkip() []string {
	var skip []string
	if a.ConciergeDir != "" {
		skip = append(skip, a.ConciergeDir)
	}
	if a.TempFolders != nil {
		return append(skip, a.TempFolders...)
	}
	return append(skip, osTempFolders(a.Files.Getenv("TMPDIR"))...)
}

func osTempFolders(tmpdir string) []string {
	out := []string{"/tmp", "/private/tmp", "/var/tmp", "/private/var/tmp", "/var/folders", "/private/var/folders"}
	if tmpdir != "" && filepath.IsAbs(tmpdir) && filepath.Clean(tmpdir) != "/" {
		out = append(out, filepath.Clean(tmpdir))
	}
	return out
}

func (a *App) projectPlace(p string) (string, bool) {
	return projectPlaceIn(a.Files, cmp.Or(a.LocalOS, runtime.GOOS), a.homeDir(), p)
}

func projectPlaceIn(fsys files.FS, goos, home, p string) (string, bool) {
	if home != "" && p == filepath.Clean(home) {
		return "", false
	}
	if macGuarded(goos, home, p) {
		return p, true
	}
	if !isDirIn(fsys, p) {
		return "", false
	}
	root, ok := repoRootOf(fsys, home, p)
	if !ok {
		return p, true
	}
	if root == "" || root != p && !isDirIn(fsys, root) {
		return "", false
	}
	return root, true
}

func isDirIn(fsys files.FS, p string) bool {
	st, err := fsys.Stat(p)
	if err != nil {
		return false
	}
	return st.IsDir()
}

func repoRootOf(fsys files.FS, home, dir string) (string, bool) {
	home = filepath.Clean(home)
	for d := dir; d != "/" && d != "." && (home == "." || d != home); d = filepath.Dir(d) {
		info, err := fsys.Lstat(filepath.Join(d, ".git"))
		switch {
		case err != nil:
			continue
		case info.IsDir():
			return d, true
		case !info.Mode().IsRegular():
			return "", false
		}
		b, err := files.ReadUnder(fsys, d, ".git", 4096)
		if err != nil {
			return "", true
		}
		line, _, _ := strings.Cut(string(b), "\n")
		gitdir, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
		if !ok {
			return "", true
		}
		gitdir = strings.TrimSpace(gitdir)
		if !filepath.IsAbs(gitdir) {
			gitdir = filepath.Join(d, gitdir)
		}
		c, err := files.ReadUnder(fsys, gitdir, "commondir", 4096)
		if err != nil {
			return "", true
		}
		common := strings.TrimSpace(string(c))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitdir, common)
		}
		common = filepath.Clean(common)
		if filepath.Base(common) != ".git" {
			return d, true
		}
		return filepath.Dir(common), true
	}
	return "", false
}

func macGuarded(goos, home, p string) bool {
	if goos != "darwin" || home == "" {
		return false
	}
	for _, d := range []string{"Desktop", "Documents", "Downloads"} {
		dir := filepath.Join(home, d)
		if p == dir || strings.HasPrefix(p, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (a *App) sqliteQuery(db, query string) ([]byte, error) {
	if a.Programs == nil {
		return nil, ErrNoPrograms
	}
	ctx, cancel := context.WithTimeout(context.Background(), sqliteWait)
	defer cancel()
	return a.Programs.Command(ctx, "sqlite3", "-readonly", "-json", db, query).Output()
}
