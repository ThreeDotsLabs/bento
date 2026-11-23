package filelist

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const MaxFolderFiles = 50_000

var maxFolderFiles = MaxFolderFiles

var folderSkips = map[string]bool{
	".git":         true,
	".obsidian":    true,
	".trash":       true,
	"node_modules": true,
	".DS_Store":    true,
}

func NewFolder(fsys files.FS, root string) *List {
	l := New(fsys, root)
	l.folder = true
	return l
}

var errFull = errors.New("full")

func (l *List) walk(ctx context.Context) (paths, empty []string, full bool, err error) {
	var dirs []string
	err = l.fsys.WalkDir(l.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == l.root {
				return err
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == l.root {
			return nil
		}
		if folderSkips[d.Name()] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(l.root, path)
			dirs = append(dirs, filepath.ToSlash(rel))
			return nil
		}
		if len(paths) == maxFolderFiles {
			full = true
			return errFull
		}
		rel, _ := filepath.Rel(l.root, path)
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if errors.Is(err, errFull) {
		err = nil
	}
	slices.Sort(paths)
	return paths, notHolding(dirs, paths), full, err
}

func skipped(p string) bool {
	for part := range strings.SplitSeq(p, "/") {
		if folderSkips[part] {
			return true
		}
	}
	return false
}
