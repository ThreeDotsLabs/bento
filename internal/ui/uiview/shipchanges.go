package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type DiffShip struct {
	F               ShipFile
	File            ShipReadFile
	Reviewed        func(wt core.Worktree)
	Editable, Newer bool
	Saved           func(path string)
}
