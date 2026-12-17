package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type DiffSrc struct {
	Path   string
	Pr     int
	Branch bool
	Scope  core.CommitScope
	Commit string
	Ship   *DiffShip
}
