package agent

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

func ReadMCPJSON(fsys files.FS, dir string) []mcp.File {
	if dir == "" {
		return nil
	}
	var out []mcp.File
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if f, ok := readRepoFile(fsys, d, ".mcp.json"); ok {
			out = append(out, f)
		}
		if up := filepath.Dir(d); up == d {
			return out
		}
	}
}

func RepoSettingsFiles(fsys files.FS, dir, root string) []mcp.File {
	if dir == "" {
		return nil
	}
	dirs := []string{filepath.Clean(dir)}
	if root != "" {
		root = filepath.Clean(root)
		if rel, err := filepath.Rel(root, dirs[0]); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			for d := filepath.Dir(dirs[0]); ; d = filepath.Dir(d) {
				dirs = append(dirs, d)
				if d == root || filepath.Dir(d) == d {
					break
				}
			}
		} else if rel != "." {
			dirs = append(dirs, root)
		}
	}
	var out []mcp.File
	for _, d := range dirs {
		for _, name := range []string{"settings.json", "settings.local.json"} {
			if f, ok := readRepoFile(fsys, d, filepath.Join(".claude", name)); ok {
				out = append(out, f)
			}
		}
	}
	return out
}

const maxRepoFile = 1 << 20

func readRepoFile(fsys files.FS, dir, name string) (mcp.File, bool) {
	path := filepath.Join(dir, name)
	b, err := files.ReadUnder(fsys, dir, name, maxRepoFile)
	if err == nil {
		return mcp.File{Path: path, Data: b}, true
	}
	if _, lerr := fsys.Lstat(path); lerr != nil || errors.Is(err, fs.ErrPermission) {
		return mcp.File{}, false
	}
	return mcp.File{Path: path, Unread: true}, true
}
