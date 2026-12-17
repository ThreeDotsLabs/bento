package git

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxIgnoreFile = 16 << 20

func IgnorePattern(path string) (string, error) {
	if path == "" || strings.ContainsAny(path, "\n\r\x00") {
		return "", fmt.Errorf("%q can't be a line of an ignore file: it holds a line break", path)
	}
	var b strings.Builder
	for i, r := range path {
		switch {
		case strings.ContainsRune(`\*?[`, r):
			b.WriteByte('\\')
		case i == 0 && (r == '!' || r == '#'):
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	s := b.String()
	if t := strings.TrimRight(s, " "); len(t) < len(s) {
		s = t + strings.Repeat(`\ `, len(s)-len(t))
	}
	return s, nil
}

func AppendIgnore(root files.Root, name, line string) error {
	existing, err := files.ReadIn(root, name, maxIgnoreFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := root.Lstat(name); err == nil {
		mode = info.Mode().Perm()
	}
	for _, l := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	content := string(existing)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += line + "\n"
	return files.Replace(root, name, []byte(content), mode)
}

func Exclude(fsys files.FS, p Paths, line string) error {
	if p.CommonDir == "" || p.InfoExclude == "" {
		return errors.New("git named no exclude file")
	}
	rel, err := filepath.Rel(p.CommonDir, p.InfoExclude)
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("%s is not in the git folder %s", p.InfoExclude, p.CommonDir)
	}
	root, err := files.OpenFenced(fsys, p.CommonDir)
	if err != nil {
		return err
	}
	defer root.Close()
	return AppendIgnore(root, rel, line)
}
