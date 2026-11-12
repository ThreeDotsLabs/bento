package helperbin

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

//go:embed bin
var bins embed.FS

var ErrMissing = errors.New("this build of bento has no sandbox helper: build it with `make helper` (make install and make run do)")

var Shims = []string{"xclip", "xsel", "wl-paste", "wl-copy"}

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
	path := filepath.Join(folder, "bento-agent")
	if cur, err := fsys.ReadFile(path); err != nil || !bytes.Equal(cur, b) {
		tmp := path + ".tmp"
		if err := fsys.WriteFile(tmp, b, 0o755); err != nil {
			return "", fmt.Errorf("installing the sandbox helper: %w", err)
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
