package computerawake

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type lidMark struct {
	files files.FS
	path  string
}

const lidMarkName = "lid-held"

func lidMarkIn(f files.FS, dir string) lidMark {
	if dir == "" {
		return lidMark{}
	}
	return lidMark{files: f, path: filepath.Join(dir, lidMarkName)}
}

func (k lidMark) put() (had bool, err error) {
	if had, err = k.there(); err != nil || had || k.path == "" {
		return had, err
	}
	return false, k.hold()
}

func (k lidMark) hold() error {
	if k.path == "" {
		return nil
	}
	return k.files.WriteFile(k.path, nil, 0o600)
}

func (k lidMark) handOver(now time.Time) error {
	if k.path == "" {
		return errors.New("no folder for it")
	}
	return k.files.WriteFile(k.path, []byte(now.UTC().Format(time.RFC3339Nano)), 0o600)
}

func (k lidMark) handedAt() (time.Time, bool) {
	b, err := k.files.ReadFile(k.path)
	if err != nil {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, string(b))
	return at, err == nil
}

func (k lidMark) there() (bool, error) {
	if k.path == "" {
		return false, nil
	}
	_, err := k.files.Lstat(k.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (k lidMark) remove() error {
	if k.path == "" {
		return nil
	}
	if err := k.files.Remove(k.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
