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
		from := filepath.Join(src, p)
		err := fsys.WalkDir(from, func(at string, d fs.DirEntry, err error) error {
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
			if InSettings(rel) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if skip != nil && skip(rel) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			to := filepath.Join(dst, rel)
			reach := rel
			if d.IsDir() {
				reach = filepath.Join(rel, "x")
			}
			if link, err := behindLink(fsys, dst, reach); err != nil {
				return err
			} else if link != "" {
				return BehindLinkError{Path: link}
			}
			if d.IsDir() {
				r, err := fencedRoot(fsys, dst)
				if err != nil {
					return err
				}
				defer r.Close()
				return r.MkdirAll(rel, 0o755)
			}
			if _, err := fsys.Lstat(to); err == nil {
				return nil
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err := copyFileCtx(ctx, fsys, src, dst, rel, id); err != nil {
				if errors.Is(err, fs.ErrExist) {
					return err
				}
				if rerr := removeInside(fsys, dst, Beside(rel, id)); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
					return CopyCut{Rel: Beside(rel, id), Err: err}
				}
				return err
			}
			if made != nil {
				var size int64
				if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
					size = info.Size()
				}
				made(rel, size)
			}
			return nil
		})
		if err != nil {
			return err
		}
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

func copyFileCtx(ctx context.Context, fsys files.FS, src, dst, rel, id string) error {
	if link, err := behindLink(fsys, src, rel); err != nil {
		return err
	} else if link != "" {
		return BehindLinkError{Path: link}
	}
	info, err := fsys.Lstat(filepath.Join(src, rel))
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return copyFile(fsys, src, dst, rel, id)
	}
	out, err := openTarget(fsys, dst, rel)
	if err != nil {
		return err
	}
	defer out.Close()
	in, err := openIn(fsys, src, rel)
	if err != nil {
		return err
	}
	defer in.Close()
	half := Beside(rel, id)
	w, err := out.OpenFile(half, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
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
	return renameWhole(out, dst, half, rel)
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
