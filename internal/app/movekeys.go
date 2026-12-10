package app

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) keysOff(from, to core.Worktree) core.Place {
	p := a.State.WorktreePlace(to)
	if !p.TakesNoKeys() || from.RemEnv == to.RemEnv {
		return core.Place{}
	}
	return p
}

func keysUnder(ctx context.Context, fsys files.FS, src string, paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		p = strings.TrimSuffix(p, "/")
		err := fsys.WalkDir(filepath.Join(src, p), func(at string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(src, at)
			if err != nil {
				return err
			}
			if !core.LooksSecret(filepath.ToSlash(rel)) {
				return nil
			}
			out = append(out, filepath.ToSlash(rel))
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func skipOf(keys []string) func(rel string) bool {
	if len(keys) == 0 {
		return nil
	}
	return func(rel string) bool { return slices.Contains(keys, filepath.ToSlash(rel)) }
}

func (a *App) untrackedKeys(ctx context.Context, src string, paths []string) ([]string, error) {
	ch, err := gitdiff.Status(ctx, a.gitAt(src))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range ch.Files {
		if f.Kind == gitdiff.Untracked && core.LooksSecret(f.Path) && slices.Contains(paths, f.Path) {
			out = append(out, f.Path)
		}
	}
	return out, nil
}

func (a *App) sayKeysStayed(now time.Time, title string, keys []string, to core.Place, from core.Worktree) {
	place := a.State.PlaceName(from.RemEnv)
	if strings.HasPrefix(title, "Moved ") {
		title += " · the old folder stays on " + place
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, WorktreeID: from.ID,
		Body: core.KeysStayedWords(keys, place, to.Name) + ". They stay in " + core.PlacePath(from.Path) + ".",
		Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Files"}})
}
