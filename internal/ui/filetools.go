package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
)

func (u *UI) StepToolsKey(wt core.Worktree, steps []*shipview.FileTools, cur string) uint64 {
	set := u.state.Settings
	h := shipview.StrHash(string(set.ChangesSort))
	hide := set.ChangesHide()
	for i, on := range []bool{hide.Reviewed, hide.Generated, hide.Identical} {
		if on {
			h ^= 1 << (60 + i)
		}
	}
	h ^= uint64(len(wt.Review.Marks))<<32 ^ uint64(uintptr(shipview.SliceAt(wt.Review.Marks)))
	if hide.Reviewed || hide.Generated || hide.Identical {
		h ^= shipview.StrHash(cur) * 7
	}
	for _, ft := range steps {
		if ft.Filter.Active() {
			h ^= shipview.StrHash(ft.Filter.Query()) * 31
		}
	}
	return h
}
