package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
)

func (a *App) conversationSpaces(sp core.Space) (spaces []sandbox.SpaceFolders, at int) {
	home, _ := a.Files.UserHomeDir()
	norm := func(list []string, p string) []string {
		if n := core.NormFolder(p, home); n != "" && !slices.Contains(list, n) {
			list = append(list, n)
		}
		return list
	}
	at = -1
	for i, s := range a.State.Spaces {
		var f sandbox.SpaceFolders
		f.Mains = norm(norm(nil, s.Path), s.RepoPath)
		for _, p := range worktreePaths(s) {
			f.Worktrees = norm(f.Worktrees, p)
		}
		for _, r := range a.State.Removed {
			if r.SpaceID == s.ID {
				f.Removed = norm(f.Removed, r.Worktree.Path)
			}
		}
		if s.ID == sp.ID {
			at = i
		}
		spaces = append(spaces, f)
	}
	return spaces, at
}

func (a *App) conversationsOf(s *sandboxStart, claudeHome string) ([]sandbox.ConversationFolder, error) {
	return a.conversationsBy(s, claudeHome, s.sb.Worktrees)
}

func (a *App) conversationsBy(s *sandboxStart, claudeHome string, mode core.WorktreesMode) ([]sandbox.ConversationFolder, error) {
	return inspect.Conversations(a.Files, inspect.ConversationsIn{
		Projects: filepath.Join(claudeHome, "projects"),
		StartDir: s.startDir, ForkDir: s.forkDir,
		Spaces: s.spaces, Space: s.spaceAt,
		Mode: mode,
	})
}

func (a *App) macConversations(s *sandboxStart, claudeHome string) (share, space []sandbox.ConversationFolder, err error) {
	share, err = a.conversationsOf(s, claudeHome)
	if err != nil || s.sb.Worktrees != core.WorktreesHidden {
		return share, share, err
	}
	space, err = a.conversationsBy(s, claudeHome, core.WorktreesRead)
	return share, space, err
}

func linkConversations(fsys files.FS, dir string, share, space []sandbox.ConversationFolder) ([]string, error) {
	root, err := ownFolder(fsys, dir)
	if err != nil {
		return nil, err
	}
	defer root.close()
	if st, err := root.stat("projects"); err == nil && kindOf(st) == unix.S_IFLNK {
		if err := unix.Unlinkat(root.fd, "projects", 0); err != nil {
			return nil, &fs.PathError{Op: "remove", Path: filepath.Join(dir, "projects"), Err: err}
		}
	}
	projects, err := root.walk(true, "projects")
	if err != nil {
		return nil, err
	}
	defer projects.close()
	want := map[string]string{}
	for _, f := range slices.Concat(space, share) {
		want[f.Name] = f.Path
	}
	links, err := projects.entries(unix.S_IFLNK)
	if err != nil {
		return nil, err
	}
	for _, name := range links {
		to, err := projects.readlink(name)
		if err != nil {
			return nil, err
		}
		if path, ok := want[name]; ok && filepath.Clean(to) == filepath.Clean(path) {
			continue
		}
		if err := unix.Unlinkat(projects.fd, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
			return nil, &fs.PathError{Op: "remove", Path: filepath.Join(projects.path, name), Err: err}
		}
	}
	var writes []string
	for _, f := range share {
		writes = append(writes, f.Path)
		st, err := projects.stat(f.Name)
		if err == nil {
			if kindOf(st) != unix.S_IFLNK {
				slog.Info("one history: the Mac sandbox keeps a folder of conversations of its own", "folder", filepath.Join(projects.path, f.Name))
			}
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err := unix.Symlinkat(f.Path, projects.fd, f.Name); err != nil && !errors.Is(err, unix.EEXIST) {
			return nil, &fs.PathError{Op: "link", Path: filepath.Join(projects.path, f.Name), Err: err}
		}
	}
	return writes, nil
}

func (a *App) sharedConversationsHome(s *sandboxStart, f sandbox.Facts) error {
	if s.kind != sandbox.KindAgent || s.agentKind() == core.AgentCodex || s.sb.Home != core.HomeShared || f.SharedConfig == "" {
		return nil
	}
	var ids []string
	if s.resume {
		ids = append(ids, s.sessionID)
	}
	if s.forkFrom != "" {
		ids = append(ids, s.forkFrom)
	}
	for _, id := range ids {
		moved, err := moveIntoMac(a.Files, f.SharedConfig, f.ClaudeHome, id, f.Conversations)
		if err != nil {
			return fmt.Errorf("moving claude's conversation into your Mac's ~/.claude/projects: %w", err)
		}
		if moved != "" {
			slog.Info("one history: moved a conversation from the shared config into the Mac's", "pane", s.paneID, "session", id, "folder", moved)
		}
	}
	return nil
}

func moveIntoMac(fsys files.FS, shared, mac, id string, folders []sandbox.ConversationFolder) (string, error) {
	if !core.PlainSessionID(id) {
		return "", nil
	}
	file := id + ".jsonl"
	held := false
	for _, f := range folders {
		if _, err := fsys.Lstat(filepath.Join(shared, "projects", f.Name, file)); err == nil {
			held = true
		}
	}
	if !held {
		return "", nil
	}
	projects, err := openTree(fsys, filepath.Join(mac, "projects"), true)
	if err != nil {
		return "", err
	}
	defer projects.close()
	if there, err := projects.holding("", file); err != nil || there != "" {
		return "", err
	}
	src, err := openTree(fsys, shared, false)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer src.close()
	for _, f := range folders {
		dir, err := src.walk(false, "projects", f.Name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		moved, err := moveConversation(dir, projects, f.Name, id)
		dir.close()
		if err != nil || moved {
			return f.Name, err
		}
	}
	return "", nil
}

func moveConversation(dir, projects tree, name, id string) (bool, error) {
	file := id + ".jsonl"
	st, err := dir.stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if kindOf(st) != unix.S_IFREG {
		return false, fmt.Errorf("%s is not a file: bento doesn't follow it", filepath.Join(dir.path, file))
	}
	into, err := projects.walk(true, name)
	if err != nil {
		return false, err
	}
	defer into.close()
	if err := moveFolder(dir, into, id, 0); err != nil {
		return false, err
	}
	return true, moveFile(dir, into, file)
}

func moveFolder(from, into tree, name string, depth int) error {
	st, err := from.stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if kindOf(st) != unix.S_IFDIR || depth > 4 {
		return nil
	}
	src, err := from.walk(false, name)
	if err != nil {
		return err
	}
	defer src.close()
	dst, err := into.walk(true, name)
	if err != nil {
		return err
	}
	defer dst.close()
	files, err := src.files()
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := moveFile(src, dst, f); err != nil {
			return err
		}
	}
	folders, err := src.folders()
	if err != nil {
		return err
	}
	for _, d := range folders {
		if err := moveFolder(src, dst, d, depth+1); err != nil {
			return err
		}
	}
	if err := unix.Unlinkat(from.fd, name, unix.AT_REMOVEDIR); err != nil && !errors.Is(err, unix.ENOTEMPTY) && !errors.Is(err, unix.EEXIST) {
		return &fs.PathError{Op: "remove", Path: filepath.Join(from.path, name), Err: err}
	}
	return nil
}

func moveFile(from, into tree, name string) error {
	f, err := from.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	var vetted unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &vetted); err != nil {
		return err
	}
	err = unix.Linkat(from.fd, name, into.fd, name, 0)
	switch {
	case errors.Is(err, unix.EEXIST):
		if got, err := into.stat(name); err != nil || got.Dev != vetted.Dev || got.Ino != vetted.Ino {
			return nil
		}
	case errors.Is(err, unix.EXDEV), errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP):
		if err := into.place(name, f, mtime(vetted)); errors.Is(err, fs.ErrExist) {
			return nil
		} else if err != nil {
			return err
		}
	case err != nil:
		return &fs.PathError{Op: "move", Path: filepath.Join(from.path, name), Err: err}
	default:
		got, err := into.stat(name)
		if err != nil || got.Dev != vetted.Dev || got.Ino != vetted.Ino {
			_ = unix.Unlinkat(into.fd, name, 0)
			return fmt.Errorf("%s changed while bento moved it: bento left it out", filepath.Join(from.path, name))
		}
	}
	if err := unix.Unlinkat(from.fd, name, 0); err != nil {
		_ = unix.Unlinkat(into.fd, name, 0)
		return &fs.PathError{Op: "remove", Path: filepath.Join(from.path, name), Err: err}
	}
	return nil
}

func unlinkConversations(fsys files.FS, dir string) error {
	root, err := openTree(fsys, dir, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.close()
	if st, err := root.stat("projects"); err == nil && kindOf(st) == unix.S_IFLNK {
		if err := unix.Unlinkat(root.fd, "projects", 0); err != nil && !errors.Is(err, unix.ENOENT) {
			return &fs.PathError{Op: "remove", Path: filepath.Join(dir, "projects"), Err: err}
		}
		return nil
	}
	projects, err := root.walk(false, "projects")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer projects.close()
	links, err := projects.entries(unix.S_IFLNK)
	if err != nil {
		return err
	}
	for _, name := range links {
		if err := unix.Unlinkat(projects.fd, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
			return &fs.PathError{Op: "remove", Path: filepath.Join(projects.path, name), Err: err}
		}
	}
	return nil
}

const plantedDepth = 4

func removePlantedLinks(fsys files.FS, folders []string) {
	for _, dir := range folders {
		parent, err := openTree(fsys, filepath.Dir(dir), false)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				slog.Warn("one history: can't look for links in a folder of conversations", "folder", dir, "err", err)
			}
			continue
		}
		t, err := parent.walk(false, filepath.Base(dir))
		parent.close()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			slog.Warn("one history: can't look for links in a folder of conversations", "folder", dir, "err", err)
			continue
		}
		if err := unlinkBelow(t, 0); err != nil {
			slog.Warn("one history: a link in a folder of conversations stays", "folder", dir, "err", err)
		}
		t.close()
	}
}

func unlinkBelow(t tree, depth int) error {
	links, err := t.entries(unix.S_IFLNK)
	if err != nil {
		return err
	}
	for _, name := range links {
		if err := unix.Unlinkat(t.fd, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
			return &fs.PathError{Op: "remove", Path: filepath.Join(t.path, name), Err: err}
		}
		slog.Info("one history: removed a link a sandboxed agent left in a folder of conversations", "link", filepath.Join(t.path, name))
	}
	if depth >= plantedDepth {
		return nil
	}
	folders, err := t.folders()
	if err != nil {
		return err
	}
	for _, name := range folders {
		sub, err := t.walk(false, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		err = unlinkBelow(sub, depth+1)
		sub.close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *App) sweepShared(s *session) {
	shared := s.shared
	if len(shared) == 0 {
		return
	}
	s.shared = nil
	a.background(func() { removePlantedLinks(a.Files, shared) })
}
