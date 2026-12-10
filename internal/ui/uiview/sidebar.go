package uiview

import (
	"image/color"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type TreeRow struct {
	Space              *core.Space
	Worktree           *core.Worktree
	File               *FileRow
	Marks              []int
	Scratch            string
	Index              int
	N, Of, Dirty       int32
	Reason             core.WorktreeKind
	Hidden, HiddenOpen bool
	InGroup            bool
	Depth              int8
	ScratchHead        bool
	Filtered           bool
	Coming             bool
	Said               bool
}

func AgentAgeInk(shown core.Status) color.NRGBA {
	switch shown {
	case core.Blocked:
		return theme.StatusColor(core.Blocked)
	case core.Done, core.Interrupted:
		return theme.TextDim
	}
	return theme.TextFaint
}

func IsNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
