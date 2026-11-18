package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type ShipReadFile struct {
	Seg, Group, Path string
	Content, Hash    string
	File             gitdiff.File
	Src              ShipSource
	Scope            core.CommitScope
	Mark             core.MarkState
	Reviewed, Unread bool
}
