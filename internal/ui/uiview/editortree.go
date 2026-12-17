package uiview

import (
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FileHost struct {
	Area       FocusArea
	Sel        *string
	Indent     unit.Dp
	Key        string
	ChevronEnd bool
}

type FileTree struct {
	Version     uint64
	Children    map[string][]TreeEntry
	Files, Dirs map[string]bool
	Empty       []string
	Ignored     map[string]bool
}

type TreeEntry struct {
	Name    string
	Path    string
	Dir     bool
	Ignored bool
}

func DirKey(wt core.ID, dir string) string { return string(wt) + "\x00" + dir }

type FileRow struct {
	Path         string
	Name         string
	Dir          bool
	Depth        int
	Loading      bool
	Ignored      bool
	ForcedOpen   bool
	Marks        []int
	OwnFold      bool
	Filter, Foot bool
}

func FileCursor(rows []TreeRow, sel string) int {
	for i, r := range rows {
		if r.File != nil && r.Worktree != nil && DirKey(r.Worktree.ID, r.File.Path) == sel {
			return i
		}
	}
	return -1
}
