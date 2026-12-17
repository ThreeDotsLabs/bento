package langkit

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func unpack(fsys files.FS, a Asset, part, dir string) error {
	switch a.Format {
	case Raw:
		if a.File == "" {
			return errors.New("a raw download needs its file's name")
		}
		dest := filepath.Join(dir, a.File)
		if err := fsys.Rename(part, dest); err != nil {
			return err
		}
		return fsys.Chmod(dest, 0o755)
	case Gz:
		if a.File == "" {
			return errors.New("a gzipped download needs its file's name")
		}
		src, err := fsys.Open(part)
		if err != nil {
			return err
		}
		defer src.Close()
		gz, err := gzip.NewReader(src)
		if err != nil {
			return fmt.Errorf("not gzip: %w", err)
		}
		return writeFile(fsys, dir, filepath.Join(dir, a.File), gz, 0o755)
	case TarGz:
		return untar(fsys, part, dir)
	case Zip:
		return unzip(fsys, part, dir)
	}
	return fmt.Errorf("unknown format %d", a.Format)
}

func inside(dir, name string) (string, error) {
	clean := path.Clean(strings.TrimPrefix(filepath.ToSlash(name), "./"))
	if clean == "." {
		return dir, nil
	}
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%q leaves the folder", name)
	}
	return filepath.Join(dir, filepath.FromSlash(clean)), nil
}

func link(fsys files.FS, dir, dest, target string) error {
	if filepath.IsAbs(target) {
		return fmt.Errorf("the link %s points outside the folder", dest)
	}
	resolved := filepath.Join(filepath.Dir(dest), target)
	if resolved != dir && !strings.HasPrefix(resolved, dir+string(filepath.Separator)) {
		return fmt.Errorf("the link %s points outside the folder", dest)
	}
	if err := files.UnpackTo(fsys, dir, dest); err != nil {
		return err
	}
	if err := fsys.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	_ = fsys.Remove(dest)
	return fsys.Symlink(target, dest)
}

func writeFile(fsys files.FS, dir, dest string, r io.Reader, mode fs.FileMode) error {
	if err := files.UnpackTo(fsys, dir, dest); err != nil {
		return err
	}
	if err := fsys.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	perm := mode.Perm() | 0o600
	f, err := fsys.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return fsys.Chmod(dest, perm)
}

func untar(fsys files.FS, part, dir string) error {
	src, err := fsys.Open(part)
	if err != nil {
		return err
	}
	defer src.Close()
	gz, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("not gzip: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		dest, err := inside(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := files.UnpackTo(fsys, dir, dest); err != nil {
				return err
			}
			if err := fsys.MkdirAll(dest, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(fsys, dir, dest, tr, fs.FileMode(h.Mode)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := link(fsys, dir, dest, h.Linkname); err != nil {
				return err
			}
		case tar.TypeLink:
			from, err := inside(dir, h.Linkname)
			if err != nil {
				return err
			}
			data, err := fsys.ReadFile(from)
			if err != nil {
				return err
			}
			if err := writeFile(fsys, dir, dest, strings.NewReader(string(data)), fs.FileMode(h.Mode)); err != nil {
				return err
			}
		}
	}
}

func unzip(fsys files.FS, part, dir string) error {
	src, err := fsys.Open(part)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(src, st.Size())
	if err != nil {
		return fmt.Errorf("not zip: %w", err)
	}
	for _, f := range zr.File {
		dest, err := inside(dir, f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := files.UnpackTo(fsys, dir, dest); err != nil {
				return err
			}
			if err := fsys.MkdirAll(dest, 0o755); err != nil {
				return err
			}
		case mode&fs.ModeSymlink != 0:
			target, err := readAll(f)
			if err != nil {
				return err
			}
			if err := link(fsys, dir, dest, target); err != nil {
				return err
			}
		default:
			if mode.Perm() == 0 {
				mode = 0o644
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = writeFile(fsys, dir, dest, r, mode)
			r.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func readAll(f *zip.File) (string, error) {
	r, err := f.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, 4096))
	return string(b), err
}
