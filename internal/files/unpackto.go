package files

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

func UnpackTo(fsys FS, dir, dest string) error {
	rel, err := filepath.Rel(dir, dest)
	if err != nil {
		return err
	}
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("%s: %w", rel, ErrLeadsOut)
	}
	at := dir
	for _, name := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
		at = filepath.Join(at, name)
		info, err := fsys.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if at != dir && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s goes through a link: %w", rel, ErrLeadsOut)
		}
	}
	info, err := fsys.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if rel != "." && info.Mode()&fs.ModeSymlink != 0 {
		return fsys.Remove(dest)
	}
	return nil
}
