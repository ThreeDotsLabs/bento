package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type HistorySource interface {
	ReviewCommits(wt core.ID, pr int) ([]gitdiff.Commit, bool)
	ScopeChanges(wt core.ID, pr int, s core.CommitScope) (gitdiff.Changes, bool)
	ScopeDiff(wt core.ID, pr int, s core.CommitScope, path string) (gitdiff.FileDiff, bool)
}

func ShortOID(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
