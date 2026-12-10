package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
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
	line := a.sharedFillLine(claudeHome)
	if slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return e.Name() != ".DS_Store" && !slices.Contains(inspect.SeedNames, e.Name()) && !slices.ContainsFunc(line.Mount, func(s statusline.Script) bool {
			first, _, _ := strings.Cut(s.Rel, "/")
			return first == e.Name()
		})
	}) {
		if err := a.Files.WriteFile(ready, []byte(a.now().Format(time.RFC3339)+"\n"), 0o600); err != nil {
			return "", err
		}
		slog.Warn("shared config kept as it was: it holds agents' files, but its first fill didn't finish", "folder", dir)
		a.post(func() {
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "bento kept " + dir + " as it was",
				Body: "It holds agents' files, but its first fill didn't finish: skills or settings may be missing in sandboxes with a shared home."}})
		})
		return dir, nil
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
		for _, name := range inspect.SeedNames {
			if err := copyLinks(a.Files, filepath.Join(claudeHome, name), filepath.Join(dir, name)); err != nil {
				return "", fmt.Errorf("filling %s from %s: %w", dir, claudeHome, err)
			}
		}
	}
	record := sharedLine{Command: line.command, Need: line.need}
	for _, s := range line.Mount {
		to := filepath.Join(dir, filepath.FromSlash(s.Rel))
		if !noLinkOnTheWay(a.Files, dir, s.Rel) {
			continue
		}
		if _, err := a.Files.Lstat(to); err == nil {
			record.Scripts = append(record.Scripts, s.Rel)
			continue
		}
		if err := a.Files.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return "", err
		}
		st, err := a.Files.Stat(s.Source)
		if err != nil {
			continue
		}
		if err := copyRegular(a.Files, s.Source, to, st.Mode().Perm()); err != nil {
			return "", fmt.Errorf("filling %s from %s: %w", dir, claudeHome, err)
		}
		record.Scripts = append(record.Scripts, s.Rel)
	}
	b, _ := json.Marshal(record)
	if err := a.Files.WriteFile(filepath.Join(root, sharedLineName), b, 0o600); err != nil {
		return "", err
	}
	return dir, a.Files.WriteFile(ready, []byte(a.now().Format(time.RFC3339)+"\n"), 0o600)
}

func noLinkOnTheWay(fsys files.FS, dir, rel string) bool {
	p := dir
	for _, part := range strings.Split(rel, "/") {
		p = filepath.Join(p, part)
		st, err := fsys.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return true
		}
		if err != nil || st.Mode()&fs.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

type sharedFill struct {
	statusline.Brought
	command string
	need    []string
}

func (a *App) sharedFillLine(claudeHome string) sharedFill {
	b, err := a.Files.ReadFile(filepath.Join(claudeHome, "settings.json"))
	if err != nil {
		return sharedFill{}
	}
	macHome, _ := a.Files.UserHomeDir()
	cmd := statusline.Command(b)
	mac := inspect.StatusMac(a.Files, macHome, claudeHome)
	got := mac.Bring(statusline.Both(cmd, statusline.FileSuggestionCommand(b)), inspect.SeedNames, nil)
	return sharedFill{Brought: got, command: cmd, need: statusline.Needs(mac.Read(cmd), sandbox.ClaudeConfigIn("$HOME"))}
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

func copyLinks(fsys files.FS, from, to string) error {
	return fsys.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == from && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		rel, _ := filepath.Rel(from, p)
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
	c, err := a.dialEngine(e.Endpoint, engineName(e))
	if err != nil {
		return nil
	}
	return c
}

func bentoImage() string { return image.Tag() }

const sharedLineName = sharedName + ".statusline.json"

type sharedLine struct {
	Command string   `json:"command"`
	Scripts []string `json:"scripts,omitempty"`
	Need    []string `json:"need,omitempty"`
}

func (a *App) sharedStatusLine() (sharedLine, bool) {
	var l sharedLine
	if a.Sandbox.SharedConfig == "" {
		return l, false
	}
	b, err := a.Files.ReadFile(filepath.Join(a.Sandbox.SharedConfig, sharedLineName))
	if err != nil || json.Unmarshal(b, &l) != nil {
		return sharedLine{}, false
	}
	return l, true
}
