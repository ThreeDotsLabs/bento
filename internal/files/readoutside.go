package files

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/text/unicode/norm"
)

type InsideError struct {
	Path, Folder string
}

func (e *InsideError) Error() string { return e.Path + " is in " + e.Folder }

const maxLinks = 32

var afterJudge func()

func ReadOutside(fsys FS, p string, keepOut []string) ([]byte, error) {
	if !filepath.IsAbs(p) {
		return nil, &fs.PathError{Op: "open", Path: p, Err: errors.New("not a path from /")}
	}
	kept := keptFolders(fsys, keepOut)
	judge := func(dir string) error {
		if k := kept.holding(fsys, dir); k != "" {
			return &InsideError{Path: p, Folder: k}
		}
		return nil
	}
	real, err := walkLinks(fsys, p, judge)
	if err != nil {
		return nil, err
	}
	dir, name := filepath.Dir(real), filepath.Base(real)
	if err := judge(dir); err != nil {
		return nil, err
	}
	if afterJudge != nil {
		afterJudge()
	}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	fr, err := Fence(r)
	if err != nil {
		r.Close()
		return nil, err
	}
	defer fr.Close()
	f, err := fr.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: p, Err: ErrNotAFile}
	}
	return io.ReadAll(f)
}

func walkLinks(fsys FS, p string, judge func(dir string) error) (string, error) {
	rest := strings.Split(filepath.Clean(p), string(filepath.Separator))
	cur := string(filepath.Separator)
	links := 0
	for len(rest) > 0 {
		c := rest[0]
		rest = rest[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, c)
		info, err := fsys.Lstat(next)
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			cur = next
			continue
		}
		if err := judge(cur); err != nil {
			return "", err
		}
		if links++; links > maxLinks {
			return "", &fs.PathError{Op: "open", Path: p, Err: syscall.ELOOP}
		}
		to, err := fsys.Readlink(next)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(to) {
			cur = string(filepath.Separator)
		}
		rest = append(strings.Split(to, string(filepath.Separator)), rest...)
	}
	return cur, nil
}

type kept []keptFolder

type keptFolder struct {
	name   string
	names  []string
	info   fs.FileInfo
	exists bool
}

func keptFolders(fsys FS, dirs []string) kept {
	var out kept
	for _, d := range dirs {
		if d == "" || !filepath.IsAbs(d) {
			continue
		}
		k := keptFolder{name: d, names: []string{d}}
		if real, err := fsys.EvalSymlinks(d); err == nil {
			k.names = append(k.names, real)
		}
		if info, err := fsys.Stat(d); err == nil {
			k.info, k.exists = info, true
		}
		out = append(out, k)
	}
	return out
}

func (k kept) holding(fsys FS, dir string) string {
	if len(k) == 0 {
		return ""
	}
	for _, f := range k {
		for _, n := range f.names {
			if foldWithin(n, dir) {
				return f.name
			}
		}
	}
	for at := dir; ; at = filepath.Dir(at) {
		if info, err := fsys.Stat(at); err == nil {
			for _, f := range k {
				if !f.exists {
					continue
				}
				if same, known := SameFile(f.info, info); known && same {
					return f.name
				}
			}
		}
		if up := filepath.Dir(at); up == at {
			break
		}
	}
	return ""
}

func foldWithin(dir, p string) bool {
	fold := func(s string) string { return strings.ToLower(norm.NFC.String(filepath.Clean(s))) }
	rel, err := filepath.Rel(fold(dir), fold(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}
