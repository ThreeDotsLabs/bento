package forge

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type API interface {
	ChecksOf(ctx context.Context, repo Repo, numbers []int) (map[int]ChecksSummary, error)
	ChecksListOf(ctx context.Context, repo Repo, numbers []int) (map[int][]Check, error)
	ActivityOf(ctx context.Context, repo Repo, numbers []int) (map[int]Activity, error)
	OutcomesOf(ctx context.Context, repo Repo, numbers []int) (map[int]Outcome, error)
	RepoID(ctx context.Context, repo Repo) (int64, error)
	UploadAttachment(fsys files.FS, ctx context.Context, repoID int64, path string) (string, error)
	UpdatePRBody(ctx context.Context, repo Repo, number int, body string) error
	PRBody(ctx context.Context, repo Repo, number int) (string, error)
	StartDeviceFlow(ctx context.Context) (DeviceCode, error)
	PollDeviceFlow(ctx context.Context, dc DeviceCode) (token string, interval int, err error)
	IssueComment(ctx context.Context, repo Repo, number int, pull bool, body string) (string, error)
	JobLog(ctx context.Context, repo Repo, jobID int64) (string, error)
	PostReview(ctx context.Context, repo Repo, number int, event, body string, comments []ReviewDraft) (string, error)
	Viewer(ctx context.Context) (string, error)
	Issue(ctx context.Context, repo Repo, number int) (IssueDetail, error)
	ByNumber(ctx context.Context, repo Repo, number int, pull bool) (Numbered, error)
	File(ctx context.Context, repo Repo, path, ref string) (text string, ok bool, err error)
	PRFiles(ctx context.Context, repo Repo, number int) ([]PRFile, error)
	MergedPRs(ctx context.Context, repo Repo, branches []string) (map[string]MergedPR, error)
	RecentlyMerged(ctx context.Context, repo Repo, since time.Time) ([]PR, error)
	ListPRs(ctx context.Context, repo Repo) (info RepoInfo, prs []PR, viewer string, err error)
	PRDetail(ctx context.Context, repo Repo, number int) (Detail, error)
	ReviewComment(ctx context.Context, prID, reviewID, path string, line, startLine int, side, body string) (threadID string, err error)
	Reply(ctx context.Context, threadID, reviewID, body string) (commentID string, err error)
	Resolve(ctx context.Context, threadID string, resolved bool) error
	StartReview(ctx context.Context, prID string) (string, error)
	SubmitReview(ctx context.Context, prID, reviewID, event, body string) error
	Comment(ctx context.Context, prID, body string) (commentID string, err error)
	Merge(ctx context.Context, prID, method string, text CommitText, head string) error
	EnableAutoMerge(ctx context.Context, prID, method string, text CommitText, head string) error
	DisableAutoMerge(ctx context.Context, prID string) error
	UpdateBranch(ctx context.Context, prID, head string) error
	ReadyForReview(ctx context.Context, prID string) error
	ConvertToDraft(ctx context.Context, prID string) error
	CreatePR(ctx context.Context, repoID, base, head, headRepoID, title, body string, draft bool) (int, string, error)
	RequestReviewers(ctx context.Context, repo Repo, number int, logins []string) error
	Collaborators(ctx context.Context, repo Repo) ([]string, error)
	MergeStackUpTo(ctx context.Context, repo Repo, number int, method string) (uuid string, done bool, err error)
	MergeStatus(ctx context.Context, repo Repo, number int, uuid string) (status, message string, err error)
	CreateStack(ctx context.Context, repo Repo, prs []int) (int, error)
	AddToStack(ctx context.Context, repo Repo, stack int, prs []int) error
	Unstack(ctx context.Context, repo Repo, stack int) error
	Repository(ctx context.Context, repo Repo) (RepoFacts, error)
	Rules(ctx context.Context, repo Repo, branch string, admin bool) (BranchRules, error)
	FilesViewed(ctx context.Context, repo Repo, number int) (string, map[string]ViewedState, error)
	MarkFileViewed(ctx context.Context, prID, path string, on bool) error
	Private(ctx context.Context, fullName string) (bool, error)
	PrivateRepos(ctx context.Context) (map[string]int, error)

	ClosePR(ctx context.Context, prID string) error
	ReopenPR(ctx context.Context, prID string) error
	EditPR(ctx context.Context, prID string, e PREdit) error
	Compare(ctx context.Context, repo Repo, base, head string) (Comparison, error)

	Issues(ctx context.Context, repo Repo, state IssueState) (IssueList, error)
	CreateIssue(ctx context.Context, repo Repo, n NewIssue) (number int, url string, err error)
	SearchIssues(ctx context.Context, repo Repo, words string, n int) (IssueSearch, error)
	CloseIssue(ctx context.Context, repo Repo, number int, reason CloseReason, duplicateOf int) error
	ReopenIssue(ctx context.Context, repo Repo, number int) error
	EditIssue(ctx context.Context, repo Repo, number int, title, body *string) error
	SetMilestone(ctx context.Context, repo Repo, number, milestone int) error
	AddLabels(ctx context.Context, repo Repo, number int, labels []string) error
	RemoveLabels(ctx context.Context, repo Repo, number int, labels []string) error
	AddAssignees(ctx context.Context, repo Repo, number int, logins []string) error
	RemoveAssignees(ctx context.Context, repo Repo, number int, logins []string) error
	Choices(ctx context.Context, repo Repo) (RepoChoices, error)

	RerunFailedJobs(ctx context.Context, repo Repo, runID int64) error
	RerunRun(ctx context.Context, repo Repo, runID int64) error
	RerunJob(ctx context.Context, repo Repo, jobID int64) error
	CancelRun(ctx context.Context, repo Repo, runID int64) error
	DispatchWorkflows(ctx context.Context, repo Repo, ref string) ([]Workflow, error)
	DispatchWorkflow(ctx context.Context, repo Repo, workflow, ref string, inputs map[string]string) error
	RunOf(ctx context.Context, repo Repo, runID int64) (Run, error)
	JobOf(ctx context.Context, repo Repo, jobID int64) (Job, error)
	DispatchedRun(ctx context.Context, repo Repo, workflow, ref string, after time.Time) (Run, bool, error)
	WorkflowURL(repo Repo, workflow string) string

	TokenScopes(ctx context.Context) (scopes []string, known bool, err error)
}
