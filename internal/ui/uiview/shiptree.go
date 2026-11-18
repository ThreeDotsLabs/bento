package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type ShipSource uint8

type ShipFile struct {
	Seg, Group, Label string
	File              gitdiff.File
	Src               ShipSource
	Scope             core.CommitScope
	Content           string
	Quiet             bool
	Note              string
	Marked            review.Score
	MarkBy            string
}
