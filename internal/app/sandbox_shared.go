package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

const sharedName = "claude_config"

func (a *App) sharedDir() string {
	if a.Sandbox.SharedConfig == "" {
		return ""
	}
	return filepath.Join(a.Sandbox.SharedConfig, sharedName)
}

func (a *App) sharedConfig(ctx context.Context, claudeHome string, macEng sandbox.Engine, image string) (string, error) {
	dir := a.sharedDir()
	if dir == "" {
		return "", nil
	}
	a.sbx.sharedMu.Lock()
	defer a.sbx.sharedMu.Unlock()
	root := a.Sandbox.SharedConfig
	ready := filepath.Join(root, sharedName+".ready")
	if _, err := a.Files.Lstat(ready); err == nil {
		return dir, nil
	}
	if err := a.Files.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	excludeFromBackups(root)
	if err := a.Files.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	entries, err := a.Files.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if err := a.Files.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return "", err
		}
	}
	moved, err := moveVolume(ctx, macEng, sharedName, image, dir)
	if err != nil {
		return "", fmt.Errorf("moving the claude_config volume to %s: %w", dir, err)
	}
	if !moved {
		if err := copyLinks(a.Files, claudeHome, dir, map[string]bool{".credentials.json": true}); err != nil {
			return "", fmt.Errorf("filling %s from %s: %w", dir, claudeHome, err)
		}
	}
	return dir, a.Files.WriteFile(ready, []byte(a.now().Format(time.RFC3339)+"\n"), 0o600)
}

func excludeFromBackups(dir string) {
	const value = "bplist00_\x10\x11com.apple.backupd\x08" +
		"\x00\x00\x00\x00\x00\x00\x01\x01" +
		"\x00\x00\x00\x00\x00\x00\x00\x01" +
		"\x00\x00\x00\x00\x00\x00\x00\x00" +
		"\x00\x00\x00\x00\x00\x00\x00\x1c"
	_ = unix.Setxattr(dir, "com.apple.metadata:com_apple_backup_excludeItem", []byte(value), 0)
}

func moveVolume(ctx context.Context, eng sandbox.Engine, volume, image, dir string) (bool, error) {
	if eng == nil || image == "" {
		return false, nil
	}
	disk, err := eng.DiskUsage(ctx)
	if err != nil {
		return false, nil
	}
	found := false
	for _, v := range disk.Volumes {
		found = found || v.Name == volume
	}
	if !found {
		return false, nil
	}
	with := ""
	for _, ref := range []string{image, bentoImage()} {
		if ok, err := eng.ImageExists(ctx, ref); err == nil && ok {
			with = ref
			break
		}
	}
	if with == "" {
		return false, errors.New("no image in your Mac's Docker can copy it: start this space once in Docker, then switch")
	}
	code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: with, User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{"cp -a /from/. /to/"},
		Mounts: []sandbox.Mount{
			{Kind: sandbox.Volume, Source: volume, Target: "/from", ReadOnly: true},
			{Kind: sandbox.Bind, Source: dir, Target: "/to"},
		},
		Labels:  map[string]string{sandbox.LabelManaged: "true"},
		Network: "none",
	})
	if err == nil && code != 0 {
		err = errors.New(strings.TrimSpace(out))
	}
	return err == nil, err
}

func copyLinks(fsys files.FS, from, to string, skip map[string]bool) error {
	return fsys.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == from && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if rel == "." {
			return nil
		}
		if skip[rel] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := fsys.Readlink(p)
			if err != nil {
				return err
			}
			return fsys.Symlink(target, dst)
		case d.IsDir():
			return fsys.Mkdir(dst, 0o700)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return copyRegular(fsys, p, dst, info.Mode().Perm())
		}
		return nil
	})
}

func copyRegular(fsys files.FS, from, to string, mode fs.FileMode) error {
	in, err := fsys.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := fsys.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (a *App) macEngine(ctx context.Context, s *sandboxStart, eng sandbox.Engine) sandbox.Engine {
	if s.sb.Type != core.SandboxVM {
		return eng
	}
	if a.Sandbox.MacEngine != nil {
		return a.Sandbox.MacEngine
	}
	e, ok := s.det.Engine(s.settings.Engine)
	if !ok {
		return nil
	}
	c, err := docker.Dial(e.Endpoint)
	if err != nil {
		return nil
	}
	return c
}

func bentoImage() string { return image.Tag() }
