package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type MarkChange struct {
	Files  []gitdiff.File
	Scores map[string]review.Score
}
