package core

import "slices"

type FileTrees struct {
	Shown     []ID            `json:"shown,omitempty"`
	Open      map[ID][]string `json:"open,omitempty"`
	SpacesSel TreeSel         `json:"spacesSel,omitzero"`
	WindowSel TreeSel         `json:"windowSel,omitzero"`
	SpacesTop TreeTop         `json:"spacesTop,omitzero"`
	WindowTop TreeTop         `json:"windowTop,omitzero"`
}

type TreeSel struct {
	Worktree ID     `json:"worktree,omitempty"`
	Path     string `json:"path,omitempty"`
}

type TreeTop struct {
	Row    int `json:"row,omitempty"`
	Offset int `json:"offset,omitempty"`
}

type SetFileTrees struct{ Trees FileTrees }

type FileTreesChanged struct{}

func (SetFileTrees) isCommand()   {}
func (FileTreesChanged) isEvent() {}

func (a *applier) setFileTrees(c SetFileTrees) error {
	known := func(id ID) bool {
		_, ok := a.s.Worktree(id)
		return ok
	}
	t := c.Trees
	t.Shown = slices.DeleteFunc(slices.Clone(t.Shown), func(id ID) bool { return !known(id) })
	if len(t.Shown) == 0 {
		t.Shown = nil
	}
	open := map[ID][]string{}
	for id, dirs := range t.Open {
		if known(id) && len(dirs) > 0 {
			open[id] = slices.Clone(dirs)
		}
	}
	t.Open = nil
	if len(open) > 0 {
		t.Open = open
	}
	if !known(t.SpacesSel.Worktree) {
		t.SpacesSel = TreeSel{}
	}
	if !known(t.WindowSel.Worktree) {
		t.WindowSel = TreeSel{}
	}
	a.s.FileTrees = t
	a.emit(FileTreesChanged{})
	return nil
}
