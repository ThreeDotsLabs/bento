package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type CommitSource interface {
	CommitsNamed(wt core.ID, hash string) (commits []gitdiff.Commit, ready bool)
	ShownCommit(wt core.ID, oid string) (shown gitdiff.CommitShown, ready bool, err error)
	CommitDiff(wt core.ID, oid, path string) (gitdiff.FileDiff, bool)
	CommitInsights(wt core.ID, oid string) (review.Insights, bool)
}
