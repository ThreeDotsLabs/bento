package worktree

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

var systemFolders = []string{"System", "Library", "etc", "usr", "bin", "sbin", "private", "var", "opt", "Applications", "dev", "proc", "sys", "boot", "root"}

func steps(p string) []string {
	s := strings.Trim(filepath.ToSlash(filepath.Clean(p)), "/")
	if s == "" || s == "." {
		return nil
	}
	return strings.Split(s, "/")
}

func shown(home, q string) string {
	if home != "" && within(home, q) {
		if rest := steps(q)[len(steps(home)):]; len(rest) > 0 {
			return "~/" + strings.Join(rest, "/")
		}
	}
	return q
}

func systemFolder(name string) (string, bool) {
	for _, f := range systemFolders {
		if core.SameName(f, name) {
			return f, true
		}
	}
	return "", false
}

func insideWords(step string) string {
	if core.LoadedFolder(step) {
		return "is in " + step + " inside the checkout, a folder agents and tools load from"
	}
	return ""
}

func stepWords(home, q, name string, i int, inHome bool) string {
	switch {
	case inHome && (core.HiddenStep(name) || core.SameName(name, "Library")):
		return "is in ~/" + name + ", a folder programs on your Mac load from"
	case core.HiddenStep(name):
		return "is in " + shown(home, q) + ", a hidden folder programs may load from"
	}
	if f, ok := systemFolder(name); ok && i == 0 {
		return "is in /" + f + ", the system's own folder"
	}
	return ""
}

func loadedFolder(home, main, p string) string {
	if within(main, p) {
		for _, s := range steps(p)[len(steps(main)):] {
			if why := insideWords(s); why != "" {
				return why
			}
		}
		return ""
	}
	ps := steps(p)
	for i, s := range ps {
		q := "/" + strings.Join(ps[:i+1], "/")
		if within(q, main) {
			continue
		}
		inHome := home != "" && core.FoldPath(filepath.Dir(q)) == core.FoldPath(home)
		if why := stepWords(home, q, s, i, inHome); why != "" {
			return why
		}
	}
	return ""
}

func within(dir, p string) bool { return core.PathWithin(dir, p) }

type Resolver interface {
	EvalSymlinks(name string) (string, error)
	Stat(name string) (fs.FileInfo, error)
	Lstat(name string) (fs.FileInfo, error)
}

type folder struct {
	path string
	fi   fs.FileInfo
}

func same(a, b folder) bool {
	if a.fi == nil || b.fi == nil {
		return false
	}
	if s, known := files.SameFile(a.fi, b.fi); known {
		return s
	}
	return filepath.Clean(a.path) == filepath.Clean(b.path)
}

func chain(fsys Resolver, p string) []folder {
	var out []folder
	for q := filepath.Clean(p); ; q = filepath.Dir(q) {
		fi, err := fsys.Stat(q)
		if err != nil {
			fi = nil
		}
		out = append(out, folder{q, fi})
		if q == filepath.Dir(q) {
			return out
		}
	}
}

func Landing(fsys Resolver, home, main, p string) (string, string) {
	real, realMain := realPath(fsys, p), realPath(fsys, main)
	realHome := home
	if home != "" {
		realHome = realPath(fsys, home)
	}
	have, tail := existingPart(fsys, real)
	ups := chain(fsys, have)
	holders := chain(fsys, realMain)
	if holders[0].fi == nil {
		return real, loadedFolder(realHome, realMain, real)
	}
	inMain := -1
	for i, u := range ups {
		if same(u, holders[0]) {
			inMain = i
			break
		}
	}
	if inMain < 0 && core.PathWithinOn(main, p, diskFolds(fsys, realMain)) {
		return real, "leads out of the checkout through a link, to " + real
	}
	if inMain >= 0 {
		var after []string
		for i := inMain - 1; i >= 0; i-- {
			after = append(after, filepath.Base(ups[i].path))
		}
		for _, s := range append(after, tail...) {
			if why := insideWords(s); why != "" {
				return real, why
			}
		}
		return real, ""
	}
	holds := func(f folder) bool {
		for _, h := range holders {
			if same(f, h) {
				return true
			}
		}
		return false
	}
	var homeF, libF folder
	if realHome != "" {
		homeF = chain(fsys, realHome)[0]
		libF = chain(fsys, filepath.Join(realHome, "Library"))[0]
	}
	var sys []folder
	for _, f := range systemFolders {
		sys = append(sys, chain(fsys, "/"+f)[0])
	}
	for i := len(ups) - 2; i >= 0; i-- {
		u := ups[i]
		if holds(u) {
			continue
		}
		name := filepath.Base(u.path)
		inHome := same(ups[i+1], homeF)
		if same(u, libF) {
			return real, "is in ~/Library, a folder programs on your Mac load from"
		}
		if why := stepWords(realHome, u.path, name, len(ups)-2-i, inHome); why != "" {
			return real, why
		}
		for j, s := range sys {
			if same(u, s) {
				return real, "is in /" + systemFolders[j] + ", the system's own folder"
			}
		}
	}
	parent := ups[0]
	depth := len(ups) - 1
	for _, s := range tail {
		q := filepath.Join(parent.path, s)
		inHome := realHome != "" && (same(parent, homeF) ||
			(parent.fi == nil || homeF.fi == nil) && core.FoldPath(parent.path) == core.FoldPath(realHome))
		if why := stepWords(realHome, q, s, depth, inHome); why != "" {
			return real, why
		}
		parent, depth = folder{path: q}, depth+1
	}
	return real, ""
}

func existingPart(fsys Resolver, p string) (string, []string) {
	var tail []string
	q := filepath.Clean(p)
	for {
		if _, err := fsys.Lstat(q); err == nil || q == filepath.Dir(q) {
			return q, tail
		}
		tail = append([]string{filepath.Base(q)}, tail...)
		q = filepath.Dir(q)
	}
}

func diskFolds(fsys Resolver, dir string) bool {
	for q := filepath.Clean(dir); q != filepath.Dir(q); q = filepath.Dir(q) {
		b := filepath.Base(q)
		o := strings.Map(func(r rune) rune {
			if unicode.IsUpper(r) {
				return unicode.ToLower(r)
			}
			return unicode.ToUpper(r)
		}, b)
		if o == b {
			continue
		}
		a, err := fsys.Lstat(q)
		if err != nil {
			return false
		}
		c, err := fsys.Lstat(filepath.Join(filepath.Dir(q), o))
		if err != nil {
			return false
		}
		s, known := files.SameFile(a, c)
		return s && known
	}
	return false
}

func realPath(fsys Resolver, p string) string {
	p = filepath.Clean(p)
	for q := p; ; q = filepath.Dir(q) {
		if r, err := fsys.EvalSymlinks(q); err == nil {
			rest, _ := filepath.Rel(q, p)
			return filepath.Join(r, rest)
		}
		if q == filepath.Dir(q) {
			return p
		}
	}
}

type Parent struct {
	root files.Root
	rel  string
	Path string
}

func MakeParent(fsys files.FS, real string) (*Parent, error) {
	real = filepath.Clean(real)
	dir := filepath.Dir(real)
	base := dir
	for {
		fi, err := fsys.Lstat(base)
		if err == nil {
			if !fi.IsDir() {
				return nil, fmt.Errorf("%s is no folder now: a link or a file stands there", base)
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) || base == filepath.Dir(base) {
			return nil, err
		}
		base = filepath.Dir(base)
	}
	root, err := fsys.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	fenced, err := files.Fence(root)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	rel, _ := filepath.Rel(base, dir)
	if err := fenced.MkdirAll(rel, 0o755); err != nil {
		_ = fenced.Close()
		return nil, err
	}
	held, err := fenced.Lstat(rel)
	if err == nil {
		var byPath fs.FileInfo
		if byPath, err = fsys.Stat(dir); err == nil {
			if s, known := files.SameFile(held, byPath); known && !s {
				err = fmt.Errorf("%s changed while Bento made it: a link stands on its way", dir)
			}
		}
	}
	if err != nil {
		_ = fenced.Close()
		return nil, err
	}
	return &Parent{root: fenced, rel: filepath.Join(rel, filepath.Base(real)), Path: real}, nil
}

func (p *Parent) Landed(fsys files.FS, at string) error {
	entry, err := p.root.Lstat(p.rel)
	if err != nil || !entry.IsDir() {
		return fmt.Errorf("git made it at %s, not in the folder Bento made", at)
	}
	got, err := fsys.Stat(at)
	if err != nil {
		return fmt.Errorf("git made it at %s, not in the folder Bento made", at)
	}
	if s, known := files.SameFile(entry, got); known && !s {
		return fmt.Errorf("git made it at %s, not in the folder Bento made", at)
	}
	return nil
}

func (p *Parent) Close() error { return p.root.Close() }
