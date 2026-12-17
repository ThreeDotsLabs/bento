package spacefile

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type LocalVerdict int

const (
	LocalAsking LocalVerdict = iota
	LocalMine
	LocalTracked
	LocalUnasked
)

type Local struct {
	Verdict LocalVerdict
	Store   string
}

var locals struct {
	sync.Mutex
	by map[string]Local
}

func SetLocal(root string, l Local) {
	locals.Lock()
	defer locals.Unlock()
	if locals.by == nil {
		locals.by = map[string]Local{}
	}
	locals.by[filepath.Clean(root)] = l
}

func LocalOf(root string) (Local, bool) {
	locals.Lock()
	defer locals.Unlock()
	l, ok := locals.by[filepath.Clean(root)]
	return l, ok
}

func LayerPath(fsys files.FS, root string, l Layer) string {
	own := filepath.Join(root, l.Rel())
	if l != Mine {
		return own
	}
	loc, ok := LocalOf(root)
	switch {
	case !ok, loc.Verdict == LocalMine:
		return own
	case loc.Verdict == LocalAsking:
		if wroteLocal(root) {
			return own
		}
		return ""
	}
	return loc.Store
}

func layerFile(root string, l Layer) (string, error) {
	if loc, ok := LocalOf(root); l == Mine && ok && loc.Verdict == LocalAsking {
		return filepath.Join(root, l.Rel()), nil
	}
	p := LayerPath(nil, root, l)
	if p == "" {
		return "", &Error{Path: l.Rel(), Msg: Mine.Rel() + " isn't read as yours: git tracks it, or git can't say (git rm --cached " + Mine.Rel() + ")"}
	}
	return p, nil
}

var ownLocal struct {
	sync.Mutex
	by map[string]bool
}

func noteOwnLocal(root string) {
	ownLocal.Lock()
	defer ownLocal.Unlock()
	if ownLocal.by == nil {
		ownLocal.by = map[string]bool{}
	}
	ownLocal.by[filepath.Clean(root)] = true
}

func wroteLocal(root string) bool {
	ownLocal.Lock()
	defer ownLocal.Unlock()
	return ownLocal.by[filepath.Clean(root)]
}

func ReadLayer(fsys files.FS, root string, l Layer) ([]byte, error) {
	p := LayerPath(fsys, root, l)
	if p == "" {
		return nil, nil
	}
	b, err := ReadIn(fsys, root, p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err == nil && b == nil {
		b = []byte{}
	}
	return b, err
}

func LayerFile(root string, l Layer) (string, error) { return layerFile(root, l) }
