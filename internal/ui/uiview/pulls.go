package uiview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type AttachmentPicture = diffimage.AttachmentPicture

type PullSource interface {
	GitHubAuth() forge.AuthState
	CancelLogin()
	LoginShown(open bool)
	PullRequests(worktreeID core.ID) (forge.PRList, bool)
	MergedPRs(worktreeID core.ID) (prs []forge.PR, err string, loaded bool)
	PRForBranch(worktreeID core.ID) (forge.PR, bool)
	PRDetail(worktreeID core.ID, number int) (forge.Detail, bool)
	PRDetailError(worktreeID core.ID, number int) string
	BaseCompare(worktreeID core.ID, number int, base string) (forge.Comparison, string)
	DispatchWorkflows(worktreeID core.ID, ref string) ([]forge.Workflow, string)
	Issues(worktreeID core.ID, state forge.IssueState) (forge.IssueList, string)
	RefreshIssues(worktreeID core.ID)
	KnownPullRequests(worktreeID core.ID) (forge.PRList, bool)
	KnownIssues(worktreeID core.ID, state forge.IssueState) (forge.IssueList, string)
	ReadNumber(worktreeID core.ID, number int, pull bool)
	Numbered(worktreeID core.ID, number int, pull bool) (forge.NumberRead, bool)
	RepoChoices(repo string) (forge.RepoChoices, string)
	PRDetailRead(worktreeID core.ID, number int) forge.DetailRead
	PRChanges(worktreeID core.ID, number int) (gitdiff.Changes, bool)
	PRChangesError(worktreeID core.ID, number int) string
	PRDiff(worktreeID core.ID, number int, path string) (gitdiff.FileDiff, bool)
	PRInsights(worktreeID core.ID, number int) (review.Insights, bool)
	CreatePRDefaults(worktreeID core.ID) (forge.CreatePRInfo, bool)
	PRWant(worktreeID core.ID) (core.PRWant, bool)
	Attachments(worktreeID core.ID, paths []string) ([]forge.AttachmentFile, bool)
	AttachmentPicture(worktreeID core.ID, path string) (AttachmentPicture, bool)
	AttachmentPath(worktreeID core.ID, path string) (string, bool)
	PasteAttachment(text string, then func(paths []string, clipboard bool, problem string), typeText func())
	CreatePRSteps(worktreeID core.ID) []core.ProgressStep
	CreatePRStoppable(worktreeID core.ID) bool
	OpenURL(url string)
	Host(worktreeID core.ID) forge.HostView
	HostState(worktreeID core.ID) forge.HostState
	CodeHosts() []forge.CodeHost
	RetryHostProbe(host string)
	ForgetCodeHost(host string)
	GitLabAdd() forge.GitLabAdd
	GitLabSignIns() []forge.HostSignIn
	GitLabView() forge.HostView
	SignInWithToken(address, token string)
	SignOutHost(host string)
	SignInWithGlab(host string)
	StopGlabSignIn(host string)
	GitLabTokenStore() string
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
