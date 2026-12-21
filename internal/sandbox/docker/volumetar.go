package docker

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func renamed(in io.Reader, rename func(*tar.Header) error) (stream io.ReadCloser, done <-chan error) {
	r, w := io.Pipe()
	out := make(chan error, 1)
	crash.Go("renaming a volume's tar", func() {
		err := copyRenamed(in, w, rename)
		out <- err
		_ = w.CloseWithError(err)
	})
	return r, out
}

func copyRenamed(in io.Reader, w io.Writer, rename func(*tar.Header) error) error {
	tr, tw := tar.NewReader(in), tar.NewWriter(w)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return tw.Close()
		}
		if err != nil {
			return err
		}
		if err := rename(h); err != nil {
			return err
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return err
		}
	}
}

func underArchiveDir(h *tar.Header) error {
	fix := func(name string) string {
		if !strings.HasPrefix(name, "/") {
			return name
		}
		return path.Join(sandbox.VolumeArchiveDir, name)
	}
	h.Name = fix(h.Name)
	if h.Typeflag == tar.TypeLink {
		h.Linkname = fix(h.Linkname)
	}
	return nil
}

func insideVolume(archive io.Reader) (stream io.ReadCloser, done <-chan error, sent *sentTar) {
	sent = &sentTar{}
	stream, done = renamed(archive, func(h *tar.Header) error {
		name, ok := nameInside(h.Name)
		if !ok {
			return fmt.Errorf("the volume's tar has %q, outside %s/", h.Name, sandbox.VolumeArchiveDir)
		}
		if name == "." {
			c := *h
			sent.folder = &c
			name = "./"
		}
		if h.Typeflag == tar.TypeReg && sent.file == "" {
			sent.file = name
		}
		if h.Typeflag == tar.TypeLink {
			to, ok := nameInside(h.Linkname)
			if !ok {
				return fmt.Errorf("the volume's tar links %q to %q, outside %s/", h.Name, h.Linkname, sandbox.VolumeArchiveDir)
			}
			h.Linkname = to
		}
		h.Name = name
		return nil
	})
	return stream, done, sent
}

type sentTar struct {
	folder *tar.Header
	file   string
}

func nameInside(name string) (string, bool) {
	clean := path.Clean(name)
	if clean == sandbox.VolumeArchiveDir {
		return ".", true
	}
	return strings.CutPrefix(clean, sandbox.VolumeArchiveDir+"/")
}

func folderOnly(h *tar.Header) ([]byte, error) {
	own := *h
	own.Name = sandbox.VolumeArchiveDir + "/"
	own.Typeflag, own.Size, own.Linkname = tar.TypeDir, 0, ""
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&own); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
