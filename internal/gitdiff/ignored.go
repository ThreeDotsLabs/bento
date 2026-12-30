package gitdiff

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

var CacheNames = []string{"node_modules", ".cache", "__pycache__", ".venv", "venv", ".next", ".turbo", ".gradle", "target", ".pytest_cache", ".mypy_cache", ".ruff_cache"}

func IsCache(p string) bool {
	name := filepath.Base(strings.TrimSuffix(p, "/"))
	for _, c := range CacheNames {
		if name == c {
			return true
		}
	}
	return false
}

var errOver = errors.New("over")

func SizeUpTo(fsys files.FS, path string, max int64) (size int64, over bool, err error) {
	err = fsys.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if size += info.Size(); size > max {
			return errOver
		}
		return nil
	})
	if errors.Is(err, errOver) {
		return max, true, nil
	}
	return size, false, err
}

func CopyIgnored(ctx context.Context, fsys files.FS, src, dst string, paths []string, made func(rel string, size int64)) error {
	return CopyIgnoredAs(ctx, fsys, src, dst, paths, newCopyID(), made)
}

func CopyIgnoredAs(ctx context.Context, fsys files.FS, src, dst string, paths []string, id string, made func(rel string, size int64)) error {
	return CopyIgnoredBut(ctx, fsys, src, dst, paths, id, nil, made)
}

func CopyIgnoredBut(ctx context.Context, fsys files.FS, src, dst string, paths []string, id string, skip func(rel string) bool, made func(rel string, size int64)) error {
	if len(paths) == 0 {
		return nil
	}
	from, err := Hold(fsys, src)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := Hold(fsys, dst)
	if err != nil {
		return err
	}
	defer to.Close()
	for _, p := range paths {
		p = strings.TrimSuffix(p, "/")
		if !InsideRel(p) {
			return errors.New(p + " is not inside the worktree")
		}
		if link, err := behindLink(fsys, src, p); err != nil {
			return err
		} else if link != "" {
			return BehindLinkError{Path: link}
		}
		found, err := ignoredUnder(ctx, fsys, src, p, skip)
		if err != nil {
			return err
		}
		if err := copyFound(ctx, from, to, found, id, made); err != nil {
			return err
		}
	}
	return nil
}

type foundIgnored struct {
	rel  string
	dir  bool
	size int64
}

func ignoredUnder(ctx context.Context, fsys files.FS, src, p string, skip func(rel string) bool) ([]foundIgnored, error) {
	var out []foundIgnored
	err := fsys.WalkDir(filepath.Join(src, p), func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(src, at)
		if err != nil {
			return err
		}
		if InSettings(rel) || skip != nil && skip(rel) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		out = append(out, foundIgnored{rel: rel, dir: d.IsDir(), size: plainSize(d)})
		return nil
	})
	return out, err
}

var errThere = errors.New("there already")

func copyFound(ctx context.Context, from, to *Held, found []foundIgnored, id string, made func(rel string, size int64)) error {
	sizes := make([]int64, len(found))
	for i, f := range found {
		sizes[i] = f.size
	}
	next, written, stop := openAhead(ctx, sizes, func(i int) (files.File, error) {
		if err := to.lacks(found[i].rel); err != nil {
			return nil, err
		}
		return from.open(found[i].rel)
	})
	defer stop()
	for _, f := range found {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		switch {
		case f.dir:
			if err := makeAbove(to.fsys, to.root, to.dir, filepath.Join(f.rel, "x")); err != nil {
				return err
			}
			continue
		case f.size >= 0:
			in := next()
			if err = in.err; err == nil {
				err = copyOpened(ctx, in.file, to, f.rel, id)
				_ = in.file.Close()
			}
			written()
		default:
			if err = to.lacks(f.rel); err == nil {
				err = copyFile(from.fsys, from.dir, to.dir, f.rel, id)
			}
		}
		switch {
		case errors.Is(err, errThere):
			continue
		case errors.Is(err, fs.ErrExist):
			return err
		case err != nil:
			if rerr := to.root.Remove(Beside(f.rel, id)); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
				return CopyCut{Rel: Beside(f.rel, id), Err: err}
			}
			return err
		}
		if made != nil {
			made(f.rel, max(f.size, 0))
		}
	}
	return nil
}

func (h *Held) lacks(rel string) error {
	if link, err := behindLink(h.fsys, h.dir, rel); err != nil {
		return err
	} else if link != "" {
		return BehindLinkError{Path: link}
	}
	if _, err := h.fsys.Lstat(filepath.Join(h.dir, rel)); err == nil {
		return errThere
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func InsideRel(p string) bool {
	if p == "" || filepath.IsAbs(p) {
		return false
	}
	c := filepath.Clean(p)
	return c != ".." && !strings.HasPrefix(c, "../")
}

type CopyCut struct {
	Rel string
	Err error
}

func (c CopyCut) Error() string { return c.Err.Error() }
func (c CopyCut) Unwrap() error { return c.Err }

const copyPiece = 1 << 20

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}

type writerOnly struct{ w io.Writer }

func (w writerOnly) Write(b []byte) (int, error) { return w.w.Write(b) }

func copyOpened(ctx context.Context, in files.File, to *Held, rel, id string) error {
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := makeAbove(to.fsys, to.root, to.dir, rel); err != nil {
		return err
	}
	half := Beside(rel, id)
	w, err := to.root.OpenFile(half, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.CopyBuffer(writerOnly{w}, ctxReader{ctx: ctx, r: in}, make([]byte, copyPiece)); err != nil {
		w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return renameWhole(to.root, to.dir, half, rel)
}

const besideMark = ".bento-move-"

func Beside(rel, id string) string {
	return filepath.Join(filepath.Dir(rel), besideName(filepath.Base(rel), id))
}

const nameLimit = 255

func besideName(name, id string) string {
	if half := "." + name + besideMark + id; len(half) <= nameLimit {
		return half
	}
	sum := sha256.Sum256([]byte(name))
	return besideMark[:len(besideMark)-1] + "-" + id + "-" + hex.EncodeToString(sum[:8])
}

func renameWhole(r files.Root, dir, half, rel string) error {
	if _, err := r.Lstat(rel); err == nil {
		_ = r.Remove(half)
		return fmt.Errorf("%s: %w", filepath.Join(dir, rel), fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return r.Rename(half, rel)
}

func RemoveHalves(fsys files.FS, dst, id string, paths []string) []string {
	if id == "" {
		return nil
	}
	var gone []string
	for _, p := range paths {
		rel := Beside(strings.TrimSuffix(p, "/"), id)
		if link, err := behindLink(fsys, dst, rel); err != nil || link != "" {
			continue
		}
		info, err := fsys.Lstat(filepath.Join(dst, rel))
		if err != nil || info.IsDir() {
			continue
		}
		if removeInside(fsys, dst, rel) == nil {
			gone = append(gone, rel)
		}
	}
	return gone
}

func newCopyID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "copy-" + hex.EncodeToString(b)
}
