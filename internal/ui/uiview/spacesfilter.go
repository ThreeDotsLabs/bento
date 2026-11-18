package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func (f *TreeFilter) SpaceMarks(path, space string) []int {
	if !f.Active() || !f.Match(path) {
		return nil
	}
	var out []int
	for _, p := range f.hits[path] {
		if p < len(space) {
			out = append(out, p)
		}
	}
	return out
}

const SpacesNamesKey = "spaces-names"

func WorktreePath(sp *core.Space, wt *core.Worktree) string {
	return sp.Name + "/" + wt.DisplayName()
}
