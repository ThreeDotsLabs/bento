package trash

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type System struct{}

func (System) Trash(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(abs); err != nil {
		return "", err
	}
	dir, err := trashFor(abs)
	if err != nil {
		return "", err
	}
	return moveInto(dir, abs, time.Now(), func(dest string) error { return os.Rename(abs, dest) })
}

func (System) TrashIn(r files.Root, dir, name string) (string, error) {
	abs, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	if _, err := r.Lstat(name); err != nil {
		return "", err
	}
	trash, err := trashFor(abs)
	if err != nil {
		return "", err
	}
	return moveInto(trash, abs, time.Now(), func(dest string) error { return files.MoveOut(r, name, dest) })
}

func trashFor(abs string) (string, error) {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home = filepath.Join(h, ".local", "share")
	}
	homeTrash := filepath.Join(home, "Trash")
	fileDev, err := device(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	if homeDev, err := device(home); err == nil && homeDev == fileDev {
		return homeTrash, nil
	}
	top, err := topOf(abs, fileDev)
	if err != nil {
		return "", err
	}
	uid := strconv.Itoa(os.Getuid())
	if fi, err := os.Lstat(filepath.Join(top, ".Trash")); err == nil && fi.IsDir() && fi.Mode()&os.ModeSticky != 0 {
		return filepath.Join(top, ".Trash", uid), nil
	}
	return filepath.Join(top, ".Trash-"+uid), nil
}

func device(path string) (uint64, error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Dev), nil
}

func topOf(abs string, dev uint64) (string, error) {
	top := filepath.Dir(abs)
	for {
		up := filepath.Dir(top)
		if up == top {
			return top, nil
		}
		d, err := device(up)
		if err != nil || d != dev {
			return top, nil
		}
		top = up
	}
}

func moveInto(trash, abs string, now time.Time, move func(dest string) error) (string, error) {
	files, info := filepath.Join(trash, "files"), filepath.Join(trash, "info")
	for _, d := range []string{files, info} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return "", err
		}
	}
	base := filepath.Base(abs)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem, ext = base, ""
	}
	body := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: abs}).EscapedPath(), now.Format("2006-01-02T15:04:05"))
	for n := 1; n < 10000; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s %d%s", stem, n, ext)
		}
		infoPath := filepath.Join(info, name+".trashinfo")
		f, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.WriteString(body)
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			_ = os.Remove(infoPath)
			return "", err
		}
		dest := filepath.Join(files, name)
		if err := move(dest); err != nil {
			_ = os.Remove(infoPath)
			return "", err
		}
		return dest, nil
	}
	return "", fmt.Errorf("trash: no free name for %s", base)
}
