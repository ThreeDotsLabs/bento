package langkit

import (
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func Upward(root, file string) []string {
	var out []string
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return out
		}
		out = append(out, dir)
		if rel == "." {
			return out
		}
	}
}

func FirstWith(fsys files.FS, dirs []string, names ...string) (dir, name string) {
	for _, d := range dirs {
		for _, n := range names {
			if _, err := fsys.Stat(filepath.Join(d, n)); err == nil {
				return d, n
			}
		}
	}
	return "", ""
}
