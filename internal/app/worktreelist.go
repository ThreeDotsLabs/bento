package app

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type listPlace struct {
	remEnv    core.ID
	checkouts []string
	own       bool
	rows      []core.WorktreeInfo
}

func (p listPlace) has(path string) bool {
	return slices.ContainsFunc(p.rows, func(r core.WorktreeInfo) bool { return r.Path == path })
}

func (p listPlace) key(space core.ID) string { return string(space) + "\x00" + string(p.remEnv) }

func (a *App) placesOf(sp core.Space) []listPlace {
	a.wtWatch.init()
	var out []listPlace
	at := map[core.ID]int{}
	for i, w := range sp.Worktrees {
		if j, seen := at[w.RemEnv]; seen {
			if !out[j].own {
				out[j].rows = append(out[j].rows, core.WorktreeInfo{Branch: w.Branch, Path: listedPath(out[j], expandHome(a.Files, w.Path)), RemEnv: w.RemEnv})
			}
			continue
		}
		at[w.RemEnv] = len(out)
		p := listPlace{remEnv: w.RemEnv, own: i == 0}
		if !p.own {
			p.rows = []core.WorktreeInfo{{Branch: w.Branch, Path: listedPath(p, expandHome(a.Files, w.Path)), RemEnv: w.RemEnv}}
		}
		for _, c := range a.checkoutsOf(sp, w) {
			p.checkouts = append(p.checkouts, listedPath(p, c))
		}
		if common := a.wtWatch.common[p.key(sp.ID)]; common != "" {
			p.checkouts = append(p.checkouts, repoOfCommon(common))
		}
		if h, ok := a.State.RemEnv(p.remEnv); ok && !p.own {
			p.checkouts = append(p.checkouts, remenv.RemEnvPath(string(h.ID), remEnvAbs(h, remEnvCloneDir(h, expandHome(a.Files, sp.Path)))))
		}
		out = append(out, p)
	}
	return out
}

type listedSpace struct {
	found  []core.WorktreeInfo
	listed []core.ID
	places []listPlace
	err    error
}

func (a *App) listSpace(places []listPlace) listedSpace {
	var out listedSpace
	for _, p := range places {
		list, err := a.listPlace(p)
		if err != nil {
			if p.own {
				out.err = err
			}
			continue
		}
		var found []core.WorktreeInfo
		if p.own {
			for _, w := range list {
				found = append(found, core.WorktreeInfo{Branch: w.Branch, Path: w.Path, Main: w.Main})
			}
		} else {
			found = a.ownRowsOf(p, list)
		}
		out.places = append(out.places, p)
		if !p.own {
			out.listed = append(out.listed, p.remEnv)
		}
		out.found = append(out.found, found...)
	}
	return out
}

func (a *App) ownRowsOf(p listPlace, list []worktree.Info) []core.WorktreeInfo {
	var found []core.WorktreeInfo
	named := map[string]bool{}
	for _, w := range list {
		path := listedPath(p, w.Path)
		named[path] = true
		if w.Main || !p.has(path) {
			continue
		}
		found = append(found, core.WorktreeInfo{Branch: w.Branch, Path: path, RemEnv: p.remEnv})
	}
	for _, r := range p.rows {
		if named[r.Path] {
			continue
		}
		if a.goneFrom(r.Path) {
			continue
		}
		found = append(found, r)
	}
	return found
}

func listedPath(p listPlace, listed string) string {
	if p.remEnv == "" {
		return listed
	}
	return remenv.ListedPath(string(p.remEnv), listed)
}

func (a *App) listPlace(p listPlace) ([]worktree.Info, error) {
	var first error
	for _, dir := range p.checkouts {
		list, err := a.Worktrees.List(dir)
		if err == nil {
			return list, nil
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = errors.New("no checkout to ask")
	}
	return nil, first
}

func (a *App) goneFrom(path string) bool {
	_, err := a.Files.Stat(path)
	return errors.Is(err, fs.ErrNotExist) && reached(a.Files, path)
}

func reached(fsys files.FS, dir string) bool {
	if r, ok := fsys.(interface{ Reached(string) bool }); ok {
		return r.Reached(dir)
	}
	return true
}

func (a *App) noteListed(space core.ID, places []listPlace) {
	a.wtWatch.init()
	for _, p := range places {
		a.wtWatch.listed[p.key(space)] = true
	}
}
