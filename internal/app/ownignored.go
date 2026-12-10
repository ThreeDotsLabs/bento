package app

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const ownReadMax = 1 << 20

const ownWalkMax = 2000

func dropping(name string) bool {
	return name == ".DS_Store" || name == "Thumbs.db"
}

func ownRepository(rel string) string {
	return strings.TrimSuffix(rel, "/") + "/ (a git repository of its own)"
}

func holdsRepository(fsys files.FS, p string) bool {
	_, err := fsys.Lstat(filepath.Join(p, ".git"))
	return err == nil
}

type ignoredLook struct {
	own        []string
	others     []string
	otherFiles int
}

func (a *App) lookIgnored(path, main string, ignored []string, copies ...string) ignoredLook {
	var l ignoredLook
	for _, p := range ignored {
		rel := strings.TrimSuffix(p, "/")
		parts := strings.Split(rel, "/")
		if !strings.HasSuffix(p, "/") {
			if dropping(parts[len(parts)-1]) {
				continue
			}
			own, other := a.judge(path, main, rel, copies)
			switch {
			case own != "":
				l.own = append(l.own, own)
			case other:
				l.others = append(l.others, p)
				l.otherFiles++
			}
			continue
		}
		if holdsRepository(a.Files, filepath.Join(path, rel)) {
			l.own = append(l.own, ownRepository(rel))
			continue
		}
		if core.LooksOwn(p) {
			l.own = append(l.own, p)
			continue
		}
		own, other, over := a.walkIgnored(path, main, rel, copies)
		l.own = append(l.own, own...)
		switch {
		case over:
			l.own = append(l.own, rel+"/ (2,000+ files)")
		case other > 0:
			l.others = append(l.others, p)
			l.otherFiles += other
		}
	}
	return l
}

var errWalkOver = errors.New("over")

func (a *App) walkIgnored(path, main, rel string, copies []string) (own []string, other int, over bool) {
	n := 0
	err := a.Files.WalkDir(filepath.Join(path, rel), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			in, _ := filepath.Rel(path, p)
			own = append(own, filepath.ToSlash(in)+" (couldn't be read: "+said.Of(err)+")")
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if n++; n > ownWalkMax {
			return errWalkOver
		}
		in, _ := filepath.Rel(path, p)
		in = filepath.ToSlash(in)
		if d.IsDir() {
			if in == rel {
				return nil
			}
			if holdsRepository(a.Files, p) {
				own = append(own, ownRepository(in))
				return fs.SkipDir
			}
			return nil
		}
		if dropping(d.Name()) {
			return nil
		}
		switch o, oth := a.judge(path, main, in, copies); {
		case o != "":
			own = append(own, o)
		case oth:
			other++
		}
		return nil
	})
	return own, other, errors.Is(err, errWalkOver)
}

func (a *App) judge(path, main, rel string, copies []string) (own string, other bool) {
	looksOwn := core.LooksOwn(rel)
	for _, c := range copies {
		if same, err := a.sameAsMain(path, c, rel); c != "" && err == nil && same {
			return "", true
		}
	}
	same, err := a.sameAsMain(path, main, rel)
	switch {
	case err != nil:
		return rel + " (couldn't be read: " + said.Of(err) + ")", false
	case same:
		return "", false
	case looksOwn:
		return rel, false
	}
	return "", true
}

func (a *App) sameAsMain(path, main, rel string) (bool, error) {
	if main == "" {
		return false, nil
	}
	x, err := readUpTo(a.Files, filepath.Join(path, rel))
	if err != nil || x == nil {
		return false, err
	}
	y, err := readUpTo(a.Files, filepath.Join(main, rel))
	if err != nil || y == nil {
		return false, err
	}
	return bytes.Equal(x, y), nil
}

func readUpTo(fsys files.FS, name string) ([]byte, error) {
	fi, err := fsys.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > ownReadMax {
		return nil, nil
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, ownReadMax+1))
	if err != nil {
		return nil, err
	}
	if len(b) > ownReadMax {
		return nil, nil
	}
	if b == nil {
		b = []byte{}
	}
	return b, nil
}

func foldIgnored(ignored []string) []string {
	var out []string
	for _, p := range ignored {
		if slices.Contains(out, p) || slices.ContainsFunc(ignored, func(d string) bool {
			return d != p && strings.HasSuffix(d, "/") && strings.HasPrefix(p, d)
		}) {
			continue
		}
		out = append(out, p)
	}
	return out
}
