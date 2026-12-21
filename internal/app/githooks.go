package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func startHooksOf(sb core.Sandbox, g sandbox.GitFacts, worktree string) (core.StartHooks, bool) {
	if !sb.AgentsWriteGitConfig() || g.None() || g.Common == "" {
		return core.StartHooks{}, false
	}
	if rel, ok := strings.CutPrefix(g.HooksPath, worktree+"/"); ok {
		return core.StartHooks{Rel: rel}, true
	}
	return core.StartHooks{Abs: g.HooksPath}, true
}

func pinnedHooks(sp core.Space, dir, common string) string {
	if !sp.Sandbox.AgentsWriteGitConfig() || common == "" {
		return ""
	}
	common = filepath.Clean(common)
	hooks := filepath.Join(common, "hooks")
	known, ok := sp.StartHooks[common]
	folder := ""
	switch {
	case !ok:
	case known.Rel != "":
		folder = filepath.Join(dir, known.Rel)
	case known.Abs != "":
		folder = filepath.Clean(known.Abs)
	}
	if folder == "" || folder != hooks && (folder == common || strings.HasPrefix(folder, common+"/")) {
		return hooks
	}
	return folder
}

func gitHooks(ctx context.Context, sp core.Space, r git.Facts, dir string) string {
	if !sp.Sandbox.AgentsWriteGitConfig() {
		return ""
	}
	paths, err := r.Paths(ctx)
	if err != nil {
		return os.DevNull
	}
	common := paths.CommonDir
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	return pinnedHooks(sp, dir, common)
}

func taskHooks(sp core.Space, main, dir string) string {
	return pinnedHooks(sp, dir, filepath.Join(main, ".git"))
}

func (a *App) taskHooksOf(sp core.Space, dir string) string {
	main := expandHome(a.Files, sp.Path)
	pl := termPlaceOf(dir)
	if pl.remEnv != "" {
		h, ok := a.State.RemEnv(pl.remEnv)
		if !ok && sp.Sandbox.AgentsWriteGitConfig() {
			return os.DevNull
		}
		if !ok {
			return ""
		}
		main = remEnvAbs(h, remEnvCloneDir(h, main))
	}
	return taskHooks(sp, main, pl.own(dir))
}
