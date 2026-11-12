package app

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"path"
	"strings"

	"github.com/ulikunitz/xz"
)

func listArchive(format string, r io.ReaderAt, size int64) ([]entry, error) {
	if format == ".zip" {
		z, err := zip.NewReader(r, size)
		if err != nil {
			return nil, err
		}
		var out []entry
		for _, f := range z.File {
			if !f.FileInfo().IsDir() {
				out = append(out, entry{path: clean(f.Name), exec: f.Mode()&0o111 != 0})
			}
		}
		return out, nil
	}
	var rd io.Reader = io.NewSectionReader(r, 0, size)
	switch format {
	case ".tar.gz", ".tgz":
		g, err := gzip.NewReader(rd)
		if err != nil {
			return nil, err
		}
		rd = g
	case ".tar.xz":
		x, err := xz.NewReader(rd)
		if err != nil {
			return nil, err
		}
		rd = x
	default:
		return nil, errNoArchive
	}
	tr := tar.NewReader(rd)
	var out []entry
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, nil
		}
		if h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeSymlink {
			out = append(out, entry{path: clean(h.Name), exec: h.FileInfo().Mode()&0o111 != 0 || h.Typeflag == tar.TypeSymlink})
		}
	}
}

func clean(p string) string { return strings.TrimPrefix(path.Clean("/"+p), "/") }
