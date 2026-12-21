package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type LogSource interface {
	LogFacts(wt core.ID, ref string) (facts gitdiff.LogFacts, ready bool, err error)
	LogPage(wt core.ID, ref string, part gitdiff.LogPart, n int) (commits []gitdiff.Commit, more, ready bool, err error)
	LogCount(wt core.ID, ref string, part gitdiff.LogPart) (int, bool)
	FilterLog(wt core.ID, ref, query string) (matches []gitdiff.Commit, of int, ready bool, err error)
	RetryLog(wt core.ID)
}
