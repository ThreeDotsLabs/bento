package app

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const repositoriesListed = 40

const foldersLookedAt = 5000

type repositoriesOut struct {
	Total   int             `json:"total"`
	Listed  string          `json:"listed,omitempty"`
	Stopped string          `json:"stopped,omitempty"`
	Folders []repositoryOut `json:"folders,omitempty"`
}

type repositoryOut struct {
	Path    string `json:"path"`
	Changed string `json:"changed,omitempty"`
}

func (a *App) repositoriesInside(ctx context.Context, dir, shown string) (*repositoriesOut, error) {
	type found struct {
		path    string
		changed time.Time
	}
	var repos []found
	looked := 0
	stopped := false
	var look func(rel string, down int) error
	look = func(rel string, down int) error {
		entries, err := a.Files.ReadDir(filepath.Join(dir, rel))
		if err != nil {
			return ctx.Err()
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
				continue
			}
			if looked++; looked > foldersLookedAt {
				stopped = true
				return nil
			}
			inside := filepath.Join(rel, e.Name())
			git := filepath.Join(dir, inside, ".git")
			if fi, err := a.Files.Lstat(git); err == nil {
				if fi.IsDir() {
					repos = append(repos, found{path: inside, changed: a.repositoryChanged(git, fi)})
				}
				continue
			}
			if down > 1 {
				if err := look(inside, down-1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := look("", 2); err != nil {
		return nil, err
	}
	slices.SortStableFunc(repos, func(x, y found) int { return y.changed.Compare(x.changed) })
	out := &repositoriesOut{Total: len(repos)}
	if stopped {
		out.Stopped = "the folder holds too many folders to look through: these are the repositories found before the look stopped"
	}
	if len(repos) > repositoriesListed {
		repos = repos[:repositoriesListed]
		out.Listed = "the " + plural(repositoriesListed, "repository", "repositories") + " changed most recently"
	}
	for _, r := range repos {
		out.Folders = append(out.Folders, repositoryOut{Path: strings.TrimRight(shown, "/") + "/" + filepath.ToSlash(r.path), Changed: r.changed.Local().Format("2006-01-02 15:04")})
	}
	return out, nil
}

func (a *App) repositoryChanged(git string, gitDir fs.FileInfo) time.Time {
	last := time.Time{}
	for _, name := range []string{"HEAD", "index", filepath.Join("logs", "HEAD")} {
		if fi, err := a.Files.Stat(filepath.Join(git, name)); err == nil && fi.ModTime().After(last) {
			last = fi.ModTime()
		}
	}
	if last.IsZero() {
		return gitDir.ModTime()
	}
	return last
}
