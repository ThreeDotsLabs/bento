package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) Branches() uiview.BranchSource { return u.branches }

func (u *UI) Diagrams() uiview.DiagramSource { return u.diagrams }

func (u *UI) FilesOpen() map[core.ID]bool { return u.filesOpen }

func (u *UI) History() uiview.HistorySource { return u.history }

func (u *UI) Sink() *uiview.Sink { return u.sink }

func (u *UI) TreeFilters() map[string]*uiview.TreeFilter { return u.treeFilters }
