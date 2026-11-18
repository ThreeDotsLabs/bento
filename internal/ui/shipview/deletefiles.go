package shipview

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func OnDisk(files []gitdiff.File) []string {
	var out []string
	for _, f := range files {
		if f.Kind != gitdiff.Deleted {
			out = append(out, f.Path)
		}
	}
	return out
}

func (v *CommitView) FileAfter(paths []string) (string, bool) {
	last := -1
	for i, r := range v.Rows {
		if r.Kind == RowFile && slices.Contains(paths, r.Path) {
			last = i
		}
	}
	if last < 0 {
		return "", false
	}
	for _, r := range v.Rows[last+1:] {
		if r.Kind == RowFile && !slices.Contains(paths, r.Path) {
			return r.Path, true
		}
	}
	return "", false
}

func (v *PullsView) BranchFilesDeletable() bool { return v.Src.Branch || v.Src.Carry }
