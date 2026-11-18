package uiview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type AttachmentPicture = diffimage.AttachmentPicture

type PullSource interface {
	GitHubAuth() github.AuthState
	CancelLogin()
	PullRequests(worktreeID core.ID) (github.PRList, bool)
	MergedPRs(worktreeID core.ID) (prs []github.PR, err string, loaded bool)
	PRForBranch(worktreeID core.ID) (github.PR, bool)
	PRDetail(worktreeID core.ID, number int) (github.Detail, bool)
	PRDetailError(worktreeID core.ID, number int) string
	PRDetailRead(worktreeID core.ID, number int) github.DetailRead
	PRChanges(worktreeID core.ID, number int) (gitdiff.Changes, bool)
	PRDiff(worktreeID core.ID, number int, path string) (gitdiff.FileDiff, bool)
	PRInsights(worktreeID core.ID, number int) (review.Insights, bool)
	CreatePRDefaults(worktreeID core.ID) (github.CreatePRInfo, bool)
	PRWant(worktreeID core.ID) (core.PRWant, bool)
	Attachments(worktreeID core.ID, paths []string) ([]github.AttachmentFile, bool)
	AttachmentPicture(worktreeID core.ID, path string) (AttachmentPicture, bool)
	AttachmentPath(worktreeID core.ID, path string) (string, bool)
	PasteAttachment(then func(paths []string, clipboard bool, problem string))
	CreatePRSteps(worktreeID core.ID) []core.ProgressStep
	CreatePRStoppable(worktreeID core.ID) bool
	OpenURL(url string)
}

func PrFileKey(number int, p string) string { return fmt.Sprintf("pr:%d:%s", number, p) }

type PrFileRow struct {
	Path          string
	File          gitdiff.File
	Score         review.Score
	Mark          core.MarkState
	Threads, Open int
	AutoReviewed  bool
}
