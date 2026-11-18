package uiview

import (
	"fmt"

	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type ChangesSource interface {
	Changes(worktreeID core.ID) (gitdiff.Changes, bool)
	Diff(worktreeID core.ID, path string) (gitdiff.FileDiff, bool)
	HeadMessage(worktreeID core.ID) string
	Insights(worktreeID core.ID) (review.Insights, bool)
}

func QuietKindLabel(k review.Kind) (string, bool) {
	switch k {
	case review.KindTest:
		return "Test", true
	case review.KindGenerated:
		return "Generated", true
	}
	return "", false
}

func Signed(n int) string {
	if n < 0 {
		return fmt.Sprintf("−%d", -n)
	}
	return fmt.Sprintf("+%d", n)
}

const CommitFormHeight unit.Dp = 220
