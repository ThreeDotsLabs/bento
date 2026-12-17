package helperbin

import (
	"archive/tar"
	"bytes"
	"embed"
	"errors"
	"fmt"
	"path"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

//go:embed bin
var bins embed.FS

var ErrMissing = errors.New("This build of Bento has no bento-agent. Build it with `make helper` (make install and make run do).")

var Shims = []string{"xclip", "xsel", "wl-paste", "wl-copy", "xdg-open"}

func Binary(arch string) ([]byte, error) {
	b, err := bins.ReadFile("bin/bento-agent-linux-" + normalize(arch))
	if err != nil {
		return nil, ErrMissing
	}
	return b, nil
}

func normalize(arch string) string {
	switch arch {
	case "aarch64", "arm64":
		return "arm64"
	case "x86_64", "amd64":
		return "amd64"
	}
	return arch
}

func Install(fsys files.FS, dir, arch string) (string, error) {
	b, err := Binary(arch)
	if err != nil {
		return "", err
	}
	return InstallBinary(fsys, dir, normalize(arch), b)
}

func InstallBinary(fsys files.FS, dir, arch string, b []byte) (string, error) {
	folder := filepath.Join(dir, arch)
	if err := fsys.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(folder, Name)
	if cur, err := fsys.ReadFile(path); err != nil || !bytes.Equal(cur, b) {
		tmp := path + ".tmp"
		if err := fsys.WriteFile(tmp, b, 0o755); err != nil {
			return "", fmt.Errorf("installing bento-agent: %w", err)
		}
		if err := fsys.Rename(tmp, path); err != nil {
			return "", err
		}
	}
	for _, s := range Shims {
		link := filepath.Join(folder, s)
		if target, err := fsys.Readlink(link); err == nil && target == "bento-agent" {
			continue
		}
		_ = fsys.Remove(link)
		if err := fsys.Symlink("bento-agent", link); err != nil {
			return "", err
		}
	}
	return folder, nil
}

const Name = "bento-agent"

func Archive(root string, bin []byte, dirs ...string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	write := func(h *tar.Header, body []byte) error {
		h.Name = path.Join(root, h.Name)
		if h.Typeflag == tar.TypeDir {
			h.Name += "/"
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err := tw.Write(body)
		return err
	}
	if err := write(&tar.Header{Typeflag: tar.TypeDir, Mode: 0o755}, nil); err != nil {
		return nil, err
	}
	if err := write(&tar.Header{Name: Name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(bin))}, bin); err != nil {
		return nil, err
	}
	for _, s := range Shims {
		if err := write(&tar.Header{Name: s, Typeflag: tar.TypeSymlink, Linkname: Name, Mode: 0o777}, nil); err != nil {
			return nil, err
		}
	}
	for _, d := range dirs {
		if err := write(&tar.Header{Name: d, Typeflag: tar.TypeDir, Mode: 0o755}, nil); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
