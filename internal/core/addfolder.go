package core

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type FolderAt struct {
	Path, Real string
	Git        bool
}

func (f FolderAt) is(p string) bool {
	if p == "" {
		return false
	}
	p = filepath.Clean(p)
	return p == filepath.Clean(f.Path) || f.Real != "" && p == filepath.Clean(f.Real)
}

func (f FolderAt) Under(p string) bool {
	return p != "" && (underAny(f.Path, []string{p}) || f.Real != "" && underAny(f.Real, []string{p}))
}

func (s *State) FolderHeld(f FolderAt, home func(string) string) (Space, Worktree, bool) {
	return s.placeOfFolder(home, func(_ *Space, p string) bool { return f.is(p) })
}

func (s *State) FolderInside(f FolderAt, home func(string) string) (Space, Worktree, bool) {
	return s.placeOfFolder(home, func(sp *Space, p string) bool { return f.is(p) || f.Under(p) && !(sp.NoGit && f.Git) })
}

func (s *State) placeOfFolder(home func(string) string, holds func(*Space, string) bool) (Space, Worktree, bool) {
	var best Worktree
	var in *Space
	deepest := -1
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if sp.ID == DraftSpaceID {
			continue
		}
		for j := range sp.Worktrees {
			wt := sp.Worktrees[j]
			if wt.Path == "" || !s.WorktreePlace(wt).FoldersOnThisMac() {
				continue
			}
			paths := []string{home(wt.Path)}
			if j == 0 {
				paths = append(paths, sp.RepoPath)
			}
			for _, p := range paths {
				if len(p) > deepest && holds(sp, p) {
					best, in, deepest = wt, sp, len(p)
				}
			}
		}
	}
	if in == nil {
		return Space{}, Worktree{}, false
	}
	return *in, best, true
}

func (s *State) FreeSpaceName(base, repo string) string {
	taken := func(name string) bool {
		sp, ok := s.SpaceByName(name)
		return ok && sp.ID != DraftSpaceID
	}
	if owner, _, ok := strings.Cut(repo, "/"); ok && taken(base) {
		base = owner + "-" + base
	}
	name := base
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func FolderSilent(path string) string { return path + " doesn't answer" }

const HomeNoProject = "The home folder can't be a project. Run bento in a project's folder."

const HomeNoProjectDropped = "The home folder can't be a project. Drop a project's folder."

type AddingFolder struct {
	Path  string
	Since time.Time
}

type SetAddingFolder struct {
	Path string
	On   bool
}

func (SetAddingFolder) isCommand() {}

const AddingSaid = 300 * time.Millisecond

func (s *State) FolderAdding(path string) (AddingFolder, bool) {
	for _, f := range s.Adding {
		if f.Path == filepath.Clean(path) {
			return f, true
		}
	}
	return AddingFolder{}, false
}

func (a *applier) setAddingFolder(c SetAddingFolder) {
	path := filepath.Clean(c.Path)
	kept := a.s.Adding[:0:0]
	for _, f := range a.s.Adding {
		if f.Path != path {
			kept = append(kept, f)
		}
	}
	if c.On {
		kept = append(kept, AddingFolder{Path: path, Since: a.now})
	}
	a.s.Adding = kept
}
