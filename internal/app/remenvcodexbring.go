package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) remEnvCodexTree(remEnv core.ID) string {
	if a.RemEnvConversationsDir == "" {
		return ""
	}
	return filepath.Join(a.RemEnvConversationsDir, string(remEnv), "codex")
}

func codexRolloutIn(fsys files.FS, home, id string) (file, rel string) {
	for _, pattern := range []string{
		filepath.Join(home, "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl"),
		filepath.Join(home, "sessions", "*", "*", "*", "rollout-*-"+id+"_*.jsonl"),
	} {
		if m, err := fsys.Glob(pattern); err == nil && len(m) > 0 {
			if r, err := filepath.Rel(home, m[0]); err == nil {
				return m[0], filepath.ToSlash(r)
			}
		}
	}
	return "", ""
}

func codexRolloutOnlyIn(fsys files.FS, tree, id string) (file, rel string, err error) {
	var all []string
	for _, pattern := range []string{
		filepath.Join(tree, "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl"),
		filepath.Join(tree, "sessions", "*", "*", "*", "rollout-*-"+id+"_*.jsonl"),
	} {
		m, _ := fsys.Glob(pattern)
		all = append(all, m...)
	}
	switch len(all) {
	case 0:
		return "", "", nil
	case 1:
		r, err := filepath.Rel(tree, all[0])
		if err != nil {
			return "", "", err
		}
		return all[0], filepath.ToSlash(r), nil
	}
	return "", "", fmt.Errorf("the remote environment has %d files of Codex's conversation %s, which has one: bento brings none of them", len(all), id)
}

func bringCodexRollout(fsys files.FS, tree, home, id string, now time.Time) (string, error) {
	if !core.PlainSessionID(id) {
		return "", errors.New("its thread id isn't a plain id, so bento makes no file name of it")
	}
	from, _, err := codexRolloutOnlyIn(fsys, tree, id)
	if err != nil {
		return "", err
	}
	if from == "" {
		return "", fmt.Errorf("Codex's conversation %s isn't among what bento copied from the remote environment", id)
	}
	if have, _ := codexRolloutIn(fsys, home, id); have != "" {
		return "", fmt.Errorf("this Mac's Codex already has a conversation %s of its own: bento doesn't write onto it", id)
	}
	info, err := fsys.Lstat(from)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxCopiedFile {
		return "", fmt.Errorf("Codex's conversation %s from the remote environment isn't a file bento brings", id)
	}
	data, err := fsys.ReadFile(from)
	if err != nil {
		return "", err
	}
	day := filepath.Join(home, "sessions", now.Format("2006"), now.Format("01"), now.Format("02"))
	if err := fsys.MkdirAll(day, 0o700); err != nil {
		return "", err
	}
	to := filepath.Join(day, "rollout-"+now.Format("2006-01-02T15-04-05")+"-"+id+".jsonl")
	f, err := fsys.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("this Mac's Codex already has a file %s: bento doesn't write onto it", filepath.Base(to))
	}
	if err != nil {
		return "", err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return to, werr
}

func (a *App) worktreeAt(dir string) (core.Worktree, bool) {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.Path == dir {
				return wt, true
			}
		}
	}
	return core.Worktree{}, false
}
