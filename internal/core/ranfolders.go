package core

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type RanFolder struct {
	Path    string    `json:"path"`
	Agent   AgentKind `json:"agent"`
	At      time.Time `json:"at"`
	Guarded bool      `json:"-"`
}

const RanFoldersMost = 40

func RanFoldersThere(found []RanFolder, place func(string) (string, bool), skip []string) []RanFolder {
	sorted := slices.Clone(found)
	slices.SortStableFunc(sorted, func(a, b RanFolder) int { return b.At.Compare(a.At) })
	looked := map[string]bool{}
	seen := map[string]bool{}
	var out []RanFolder
	for _, f := range sorted {
		p := filepath.Clean(f.Path)
		if looked[p] || p == "/" || !filepath.IsAbs(p) {
			continue
		}
		looked[p] = true
		if underAny(p, skip) {
			continue
		}
		root, ok := place(p)
		if !ok {
			continue
		}
		root = filepath.Clean(root)
		if seen[root] || underAny(root, skip) {
			continue
		}
		seen[root] = true
		f.Path = root
		out = append(out, f)
	}
	return out
}

func RanFoldersShown(kept []RanFolder, spaces []Space) []RanFolder {
	var out []RanFolder
	for _, f := range kept {
		if spaceHolds(spaces, f.Path) {
			continue
		}
		out = append(out, f)
		if len(out) == RanFoldersMost {
			break
		}
	}
	return out
}

func (s *State) ProjectFolders() ([]RanFolder, bool) {
	return RanFoldersShown(s.RanFolders, s.Spaces), s.RanFoldersKnown
}

func (s *State) RanThere(dir string) AgentKind {
	dir = filepath.Clean(dir)
	for _, f := range s.RanFolders {
		if f.Path == dir {
			return f.Agent
		}
	}
	return ""
}

type SetRanFolders struct{ Folders []RanFolder }

func (SetRanFolders) isCommand() {}

func spaceHolds(spaces []Space, p string) bool {
	for i := range spaces {
		sp := &spaces[i]
		if sp.ID == DraftSpaceID {
			continue
		}
		for _, root := range []string{sp.Path, sp.RepoPath} {
			if root != "" && underAny(p, []string{root}) {
				return true
			}
		}
		for j := range sp.Worktrees {
			if w := sp.Worktrees[j].Path; w != "" && underAny(p, []string{w}) {
				return true
			}
		}
	}
	return false
}

func underAny(p string, dirs []string) bool {
	for _, d := range dirs {
		d = filepath.Clean(d)
		if d == "" || d == "." {
			continue
		}
		if p == d || strings.HasPrefix(p, d+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
