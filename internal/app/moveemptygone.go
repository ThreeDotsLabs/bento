package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) targetGone(ctx context.Context, repo, dst string) (bool, error) {
	if _, err := a.Files.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if repo == "" {
		return false, errors.New("no repository of the space answers there")
	}
	if _, err := a.gitAt(repo).List(ctx); err != nil {
		return false, err
	}
	if fi, err := a.Files.Lstat(filepath.Dir(dst)); err != nil {
		return false, err
	} else if !fi.IsDir() {
		return false, errors.New(core.PlacePath(filepath.Dir(dst)) + " isn't a folder")
	}
	return true, nil
}

func repoThere(sp core.Space, remEnv, not core.ID) string {
	repo := ""
	for _, w := range sp.Worktrees {
		if w.RemEnv == remEnv && w.ID != not && !w.Gone && repo == "" {
			repo = w.Path
		}
	}
	return repo
}

func emptyTargetGone(m core.WorktreeMove, to, from, path, repo string, src core.Worktree, still int) core.Notice {
	files := func(n int) string {
		return strconv.Itoa(n) + " uncommitted " + map[bool]string{true: "file", false: "files"}[n == 1]
	}
	body := "Its folder there, " + core.PlacePath(path) + ", is gone; bento didn't remove it."
	if n := len(m.Copied); n > 0 {
		still = min(still, n)
		if still > 0 {
			body += " " + files(still) + " " + map[bool]string{true: "was", false: "were"}[still == 1] + " to move into it from " + from + ": " +
				map[bool]string{true: "it is", false: "they are"}[still == 1] + " still in " + core.PlacePath(src.Path) + " on " + from + "."
		}
		if left := n - still; left > 0 {
			body += " " + files(left) + " had left " + from + " for it: " + map[bool]string{true: "it was", false: "they were"}[left == 1] +
				" only in the folder that is gone, and bento has no copy."
		}
	}
	body += " " + m.Name + "'s commits are in " + filepath.Base(repo) + " on " + from + "."
	return core.Notice{Title: "bento quit while " + m.Name + " moved to " + to, Body: body,
		Open: core.OpenWorktree{ID: src.ID}, OpenLabel: "Show Worktree"}
}

func emptyTargetGoneUnread(m core.WorktreeMove, to, from, path string, src core.Worktree, err error) core.Notice {
	n := len(m.Copied)
	files := strconv.Itoa(n) + " uncommitted " + map[bool]string{true: "file was", false: "files were"}[n == 1]
	return core.Notice{Title: "bento quit while " + m.Name + " moved to " + to,
		Body: "Its folder there, " + core.PlacePath(path) + ", is gone; bento didn't remove it. " + files + " to move into it from " + from +
			": bento couldn't read " + core.PlacePath(src.Path) + " to see whether they are still there (" + said.Of(err) + ").",
		Open: core.OpenWorktree{ID: src.ID}, OpenLabel: "Show Worktree",
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.FinishWorktreeMove{WorktreeID: m.WorktreeID}}}}
}
