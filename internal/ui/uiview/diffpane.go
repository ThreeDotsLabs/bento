package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type DiffSrc struct {
	Path   string
	Pr     int
	Branch bool
	List   core.BranchList
	Scope  core.CommitScope
	Commit string
	Ship   *DiffShip
}
