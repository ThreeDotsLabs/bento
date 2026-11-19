package github

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

type RepoInfo struct {
	ID                                                   string
	DefaultBranch                                        string
	MergeAllowed                                         bool
	SquashAllowed                                        bool
	RebaseAllowed                                        bool
	DeleteBranchOnMerge                                  bool
	DefaultMergeMethod                                   string
	ViewerPermission                                     string
	SquashTitle, SquashMessage, MergeTitle, MergeMessage string
	CommitEmail                                          string
	DefaultHead                                          BranchHead
}

type BranchHead struct {
	OID       string
	Headline  string
	Committed time.Time
	By        string
	FromPR    bool
	Checks    []Check
}

func (h BranchHead) Failed() (names []string, pending bool) {
	return failedOf(h.Checks)
}

type PR struct {
	ID                 string
	Number             int
	Title              string
	State              string
	Draft              bool
	HeadRef            string
	BaseRef            string
	HeadOID            string
	HeadOwner          string
	Author             string
	ReviewDecision     string
	Updated            time.Time
	Mergeable          string
	MergeState         string
	Checks             string
	ChecksSummary      ChecksSummary
	Failed, FailedWeak []string
	Threads            int
	Comments           int
	Additions          int
	Deletions          int
	ChangedFiles       int
	URL                string
	Stack              *StackRef
	ViewerReviewReq    bool
	AuthorBot          bool
	ClosesIssuesBy     []string
	MergedAt           time.Time
	MergedBy           string
}

func (p PR) Open() bool { return p.State != "MERGED" && p.State != "CLOSED" }

func (p PR) HasToSend() bool {
	return p.Open() && (len(p.Failed) > 0 || len(p.FailedWeak) > 0 || p.Mergeable == "CONFLICTING" || p.MergeState == "DIRTY")
}

func (p PR) WaitFailed() (failed []string, unread string) {
	s := p.ChecksSummary
	switch {
	case s.Known && !s.Blocking():
		return nil, ""
	case s.Known && len(p.Failed) > 0:
		return p.Failed, ""
	case s.Known, p.Checks == "FAILURE", p.Checks == "ERROR":
		return []string{""}, s.Unread
	}
	return nil, ""
}

func (p PR) WaitWeak() []string {
	if !p.ChecksSummary.Known {
		return nil
	}
	return p.FailedWeak
}

func (p PR) OwnedBy(viewer string) bool {
	if viewer == "" {
		return false
	}
	return p.Author == viewer || (p.AuthorBot && slices.Contains(p.ClosesIssuesBy, viewer))
}

type StackRef struct {
	Number   int
	Size     int
	Base     string
	Position int
}

const listQuery = `query($owner:String!,$name:String!,$n:Int!,$after:String){
  repository(owner:$owner,name:$name){
    id viewerDefaultMergeMethod mergeCommitAllowed squashMergeAllowed rebaseMergeAllowed deleteBranchOnMerge
    squashMergeCommitTitle squashMergeCommitMessage mergeCommitTitle mergeCommitMessage viewerDefaultCommitEmail
    defaultBranchRef{name target{... on Commit{oid messageHeadline committedDate
      author{user{login}} committer{user{login}} associatedPullRequests(first:5){nodes{state}}
      statusCheckRollup{contexts(first:100){nodes{__typename
        ... on CheckRun{name status conclusion detailsUrl}
        ... on StatusContext{context state targetUrl}}}}}}} viewerPermission
    pullRequests(states:OPEN, first:$n, after:$after, orderBy:{field:UPDATED_AT,direction:DESC}){
      pageInfo{hasNextPage endCursor}
      nodes{
        id number title state isDraft headRefName baseRefName headRefOid headRepositoryOwner{login}
        author{__typename login} reviewDecision updatedAt mergeable mergeStateStatus
        statusCheckRollup{state}
        reviewThreads{totalCount} totalCommentsCount additions deletions changedFiles url
        stack{number size baseRefName} stackEntry{position}
        reviewRequests(first:20){nodes{requestedReviewer{__typename ... on User{login}}}}
        closingIssuesReferences(first:5){nodes{author{login}}}
      }
    }
  }
  viewer{login}
}`

func (c *Client) ListPRs(ctx context.Context, repo Repo) (info RepoInfo, prs []PR, viewer string, err error) {
	var after any
	for page := 0; page < 5; page++ {
		var out struct {
			Repository struct {
				ID                       string `json:"id"`
				ViewerDefaultMergeMethod string `json:"viewerDefaultMergeMethod"`
				MergeCommitAllowed       bool   `json:"mergeCommitAllowed"`
				SquashMergeAllowed       bool   `json:"squashMergeAllowed"`
				RebaseMergeAllowed       bool   `json:"rebaseMergeAllowed"`
				DeleteBranchOnMerge      bool   `json:"deleteBranchOnMerge"`
				SquashTitle              string `json:"squashMergeCommitTitle"`
				SquashMessage            string `json:"squashMergeCommitMessage"`
				MergeTitle               string `json:"mergeCommitTitle"`
				MergeMessage             string `json:"mergeCommitMessage"`
				CommitEmail              string `json:"viewerDefaultCommitEmail"`
				DefaultBranchRef         struct {
					Name   string      `json:"name"`
					Target *headCommit `json:"target"`
				} `json:"defaultBranchRef"`
				ViewerPermission string `json:"viewerPermission"`
				PullRequests     struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []prNode `json:"nodes"`
				} `json:"pullRequests"`
			} `json:"repository"`
			Viewer struct {
				Login string `json:"login"`
			} `json:"viewer"`
		}
		if err := c.GraphQL(ctx, listQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "n": 100, "after": after}, &out); err != nil {
			return RepoInfo{}, nil, "", err
		}
		r := out.Repository
		viewer = out.Viewer.Login
		info = RepoInfo{ID: r.ID, DefaultBranch: r.DefaultBranchRef.Name, MergeAllowed: r.MergeCommitAllowed, SquashAllowed: r.SquashMergeAllowed, RebaseAllowed: r.RebaseMergeAllowed, DeleteBranchOnMerge: r.DeleteBranchOnMerge, DefaultMergeMethod: r.ViewerDefaultMergeMethod, ViewerPermission: r.ViewerPermission,
			SquashTitle: r.SquashTitle, SquashMessage: r.SquashMessage, MergeTitle: r.MergeTitle, MergeMessage: r.MergeMessage, CommitEmail: r.CommitEmail,
			DefaultHead: r.DefaultBranchRef.Target.toHead()}
		for _, n := range r.PullRequests.Nodes {
			prs = append(prs, n.toPR(out.Viewer.Login))
		}
		if !r.PullRequests.PageInfo.HasNextPage {
			break
		}
		after = r.PullRequests.PageInfo.EndCursor
	}
	return info, prs, viewer, nil
}

type headCommit struct {
	OID       string    `json:"oid"`
	Headline  string    `json:"messageHeadline"`
	Committed time.Time `json:"committedDate"`
	Author    *gitActor `json:"author"`
	Committer *gitActor `json:"committer"`
	PRs       struct {
		Nodes []struct {
			State string `json:"state"`
		} `json:"nodes"`
	} `json:"associatedPullRequests"`
	Rollup *struct {
		Contexts struct {
			Nodes []contextNode `json:"nodes"`
		} `json:"contexts"`
	} `json:"statusCheckRollup"`
}

type gitActor struct {
	User *struct {
		Login string `json:"login"`
	} `json:"user"`
}

func (a *gitActor) login() string {
	if a == nil || a.User == nil {
		return ""
	}
	return a.User.Login
}

func (c *headCommit) toHead() BranchHead {
	if c == nil {
		return BranchHead{}
	}
	h := BranchHead{OID: c.OID, Headline: c.Headline, Committed: c.Committed, By: cmp.Or(c.Committer.login(), c.Author.login())}
	for _, pr := range c.PRs.Nodes {
		h.FromPR = h.FromPR || pr.State == "MERGED"
	}
	if c.Rollup != nil {
		for _, n := range c.Rollup.Contexts.Nodes {
			h.Checks = append(h.Checks, n.toCheck())
		}
	}
	return h
}

type prNode struct {
	ID          string `json:"id"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	State       string `json:"state"`
	IsDraft     bool   `json:"isDraft"`
	HeadRefName string `json:"headRefName"`
	BaseRefName string `json:"baseRefName"`
	HeadRefOid  string `json:"headRefOid"`
	HeadOwner   *struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
	Author struct {
		Typename string `json:"__typename"`
		Login    string `json:"login"`
	} `json:"author"`
	ReviewDecision string    `json:"reviewDecision"`
	UpdatedAt      time.Time `json:"updatedAt"`
	Mergeable      string    `json:"mergeable"`
	MergeState     string    `json:"mergeStateStatus"`
	Rollup         *struct {
		State string `json:"state"`
	} `json:"statusCheckRollup"`
	ReviewThreads struct {
		TotalCount int `json:"totalCount"`
	} `json:"reviewThreads"`
	TotalComments int    `json:"totalCommentsCount"`
	Additions     int    `json:"additions"`
	Deletions     int    `json:"deletions"`
	ChangedFiles  int    `json:"changedFiles"`
	URL           string `json:"url"`
	Stack         *struct {
		Number int    `json:"number"`
		Size   int    `json:"size"`
		Base   string `json:"baseRefName"`
	} `json:"stack"`
	StackEntry *struct {
		Position int `json:"position"`
	} `json:"stackEntry"`
	ReviewRequests struct {
		Nodes []struct {
			RequestedReviewer struct {
				Login string `json:"login"`
			} `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"reviewRequests"`
	ClosingIssues struct {
		Nodes []struct {
			Author *actor `json:"author"`
		} `json:"nodes"`
	} `json:"closingIssuesReferences"`
}

func (n prNode) toPR(viewer string) PR {
	pr := PR{ID: n.ID, Number: n.Number, Title: n.Title, State: n.State, Draft: n.IsDraft, HeadRef: n.HeadRefName, BaseRef: n.BaseRefName, HeadOID: n.HeadRefOid, Author: n.Author.Login, AuthorBot: n.Author.Typename == "Bot", ReviewDecision: n.ReviewDecision, Updated: n.UpdatedAt, Mergeable: n.Mergeable, MergeState: n.MergeState, Threads: n.ReviewThreads.TotalCount, Comments: n.TotalComments, Additions: n.Additions, Deletions: n.Deletions, ChangedFiles: n.ChangedFiles, URL: n.URL}
	if n.Rollup != nil {
		pr.Checks = n.Rollup.State
	}
	if n.HeadOwner != nil {
		pr.HeadOwner = n.HeadOwner.Login
	}
	if n.Stack != nil {
		pr.Stack = &StackRef{Number: n.Stack.Number, Size: n.Stack.Size, Base: n.Stack.Base}
		if n.StackEntry != nil {
			pr.Stack.Position = n.StackEntry.Position
		}
	}
	for _, rr := range n.ReviewRequests.Nodes {
		if rr.RequestedReviewer.Login == viewer {
			pr.ViewerReviewReq = true
		}
	}
	for _, is := range n.ClosingIssues.Nodes {
		if is.Author != nil {
			pr.ClosesIssuesBy = append(pr.ClosesIssuesBy, is.Author.Login)
		}
	}
	return pr
}

type Detail struct {
	PR            PR
	Body          string
	Commits       []Commit
	Reviews       []Review
	Threads       []Thread
	Events        []Event
	Checks        []Check
	Reviewers     []string
	MergeOID      string
	MergeChecks   []Check
	PendingReview string
	CanUpdate     bool
	Stack         *Stack
	Viewer        string

	ApprovalsRequired                               int
	StrictChecks                                    bool
	Behind                                          int
	BehindKnown                                     bool
	Opinions                                        []Opinion
	Assignees                                       []string
	Labels                                          []string
	Closes                                          []Issue
	Milestone                                       string
	AutoMerge                                       *AutoMerge
	CanAutoMerge                                    bool
	CanUpdateBranch                                 bool
	CanMergeAsAdmin                                 bool
	HeadRepo, HeadRepoID, HeadOwner, HeadPermission string
	CrossRepo, MaintainerCanModify                  bool
	ChecksTotal                                     int
	SquashText, MergeText                           CommitText
}

type CommitText struct {
	Headline string
	Body     string
}

func (d Detail) CommitTextFor(method string) (CommitText, bool) {
	switch method {
	case "SQUASH":
		return d.SquashText, true
	case "MERGE":
		return d.MergeText, true
	}
	return CommitText{}, false
}

type Opinion struct {
	Login string
	State string
}

type Issue struct {
	Number int
	Title  string
	URL    string
}

type AutoMerge struct {
	Method string
	By     string
	At     time.Time
}

func (d Detail) LastReviewCommit() string {
	commit := ""
	var at time.Time
	for _, r := range d.Reviews {
		if r.Author == d.Viewer && r.Commit != "" && r.State != "PENDING" && !r.Submitted.Before(at) {
			commit, at = r.Commit, r.Submitted
		}
	}
	return commit
}

type Commit struct {
	OID      string
	Short    string
	Headline string
	Author   string
	Date     time.Time
	Checks   string
}

type Review struct {
	ID        string
	Author    string
	State     string
	Body      string
	Submitted time.Time
	Commit    string
}

type Thread struct {
	ID        string
	Path      string
	Line      int
	StartLine int
	Side      string
	Resolved  bool
	Outdated  bool
	Comments  []ThreadComment
	URL       string
	DiffHunk  string
}

type ThreadComment struct {
	ID      string
	Author  string
	Body    string
	Created time.Time
	Pending bool
	URL     string
	Sent    bool
}

type Event struct {
	Kind   string
	ID     string
	Actor  string
	At     time.Time
	Detail string
	Body   string
	Sent   bool
}

type Check struct {
	ID           string
	Name         string
	Status       string
	Conclusion   string
	URL          string
	Required     bool
	Workflow     string
	Event        string
	Started      time.Time
	Completed    time.Time
	Why          string
	App          string
	RunID, JobID int64
	Seq          int64
}

const detailQuery = `query($owner:String!,$name:String!,$number:Int!){
  repository(owner:$owner,name:$name){
    pullRequest(number:$number){
      id number title state isDraft headRefName baseRefName headRefOid author{login} reviewDecision updatedAt
      mergeable mergeStateStatus statusCheckRollup{state contexts(first:100){totalCount nodes{__typename
        ... on CheckRun{id databaseId name status conclusion detailsUrl startedAt completedAt isRequired(pullRequestNumber:$number) checkSuite{app{slug} workflowRun{databaseId event workflow{name}}}}
        ... on StatusContext{context state targetUrl isRequired(pullRequestNumber:$number)}}}}
      baseRef{branchProtectionRule{requiredApprovingReviewCount requiresApprovingReviews requiresStrictStatusChecks}}
      viewerCanEnableAutoMerge viewerCanUpdateBranch viewerCanMergeAsAdmin autoMergeRequest{mergeMethod enabledAt enabledBy{login}}
      isCrossRepository maintainerCanModify headRepository{id nameWithOwner owner{login} viewerPermission}
      latestOpinionatedReviews(first:50){nodes{author{login} state}}
      assignees(first:20){nodes{login}} labels(first:30){nodes{name}} milestone{title}
      closingIssuesReferences(first:10){nodes{number title url}}
      reviewThreads(first:100){totalCount nodes{id isResolved isOutdated path line startLine originalLine originalStartLine diffSide
        comments(first:100){nodes{id author{login} body createdAt url state}} hunk: comments(first:1){nodes{diffHunk}}}}
      totalCommentsCount additions deletions changedFiles url viewerCanUpdate
      squashHeadline: viewerMergeHeadlineText(mergeType:SQUASH) squashBody: viewerMergeBodyText(mergeType:SQUASH)
      mergeHeadline: viewerMergeHeadlineText(mergeType:MERGE) mergeBody: viewerMergeBodyText(mergeType:MERGE)
      mergeCommit{oid statusCheckRollup{contexts(first:100){nodes{__typename
        ... on CheckRun{id name status conclusion detailsUrl startedAt completedAt checkSuite{workflowRun{event workflow{name}}}}
        ... on StatusContext{context state targetUrl}}}}}
      stack{number size baseRefName entries(first:50){nodes{position pullRequest{number title state isDraft headRefName baseRefName mergeStateStatus}}}} stackEntry{position}
      body
      commits(first:100){nodes{commit{oid abbreviatedOid messageHeadline committedDate author{name user{login}} statusCheckRollup{state}}}}
      reviews(first:100){nodes{id author{login} state body submittedAt commit{oid}}}
      reviewRequests(first:50){nodes{requestedReviewer{__typename ... on User{login} ... on Team{slug}}}}
      timelineItems(first:100, itemTypes:[REVIEW_REQUESTED_EVENT, MERGED_EVENT, HEAD_REF_FORCE_PUSHED_EVENT, READY_FOR_REVIEW_EVENT, CONVERT_TO_DRAFT_EVENT, LABELED_EVENT, CLOSED_EVENT, REOPENED_EVENT, BASE_REF_CHANGED_EVENT, RENAMED_TITLE_EVENT, ISSUE_COMMENT, ADDED_TO_STACK_EVENT, REMOVED_FROM_STACK_EVENT]){nodes{__typename
        ... on ReviewRequestedEvent{actor{login} createdAt requestedReviewer{... on User{login} ... on Team{name}}}
        ... on MergedEvent{actor{login} createdAt mergeRefName}
        ... on HeadRefForcePushedEvent{actor{login} createdAt}
        ... on ReadyForReviewEvent{actor{login} createdAt}
        ... on ConvertToDraftEvent{actor{login} createdAt}
        ... on LabeledEvent{actor{login} createdAt label{name}}
        ... on ClosedEvent{actor{login} createdAt}
        ... on ReopenedEvent{actor{login} createdAt}
        ... on BaseRefChangedEvent{actor{login} createdAt previousRefName currentRefName}
        ... on RenamedTitleEvent{actor{login} createdAt previousTitle currentTitle}
        ... on IssueComment{id author{login} body createdAt}}}
    }
  }
  viewer{login}
}`

type Stack struct {
	Number  int
	Base    string
	Entries []StackEntry
}

type StackEntry struct {
	Position   int
	Number     int
	Title      string
	State      string
	Draft      bool
	HeadRef    string
	BaseRef    string
	MergeState string
}

func (c *Client) PRDetail(ctx context.Context, repo Repo, number int) (Detail, error) {
	var out struct {
		Repository struct {
			PullRequest struct {
				prNode
				Rollup *struct {
					State    string `json:"state"`
					Contexts struct {
						TotalCount int           `json:"totalCount"`
						Nodes      []contextNode `json:"nodes"`
					} `json:"contexts"`
				} `json:"statusCheckRollup"`
				BaseRef *struct {
					Rule *struct {
						Count    int  `json:"requiredApprovingReviewCount"`
						Requires bool `json:"requiresApprovingReviews"`
						Strict   bool `json:"requiresStrictStatusChecks"`
					} `json:"branchProtectionRule"`
				} `json:"baseRef"`
				CanAutoMerge    bool `json:"viewerCanEnableAutoMerge"`
				CanUpdateBranch bool `json:"viewerCanUpdateBranch"`
				CanMergeAsAdmin bool `json:"viewerCanMergeAsAdmin"`
				CrossRepo       bool `json:"isCrossRepository"`
				MaintainerCan   bool `json:"maintainerCanModify"`
				HeadRepo        *struct {
					ID         string `json:"id"`
					Name       string `json:"nameWithOwner"`
					Permission string `json:"viewerPermission"`
					Owner      struct {
						Login string `json:"login"`
					} `json:"owner"`
				} `json:"headRepository"`
				AutoMerge *struct {
					Method    string    `json:"mergeMethod"`
					EnabledAt time.Time `json:"enabledAt"`
					EnabledBy struct {
						Login string `json:"login"`
					} `json:"enabledBy"`
				} `json:"autoMergeRequest"`
				Opinions struct {
					Nodes []struct {
						Author struct {
							Login string `json:"login"`
						} `json:"author"`
						State string `json:"state"`
					} `json:"nodes"`
				} `json:"latestOpinionatedReviews"`
				Assignees struct {
					Nodes []struct {
						Login string `json:"login"`
					} `json:"nodes"`
				} `json:"assignees"`
				Labels struct {
					Nodes []struct {
						Name string `json:"name"`
					} `json:"nodes"`
				} `json:"labels"`
				Milestone *struct {
					Title string `json:"title"`
				} `json:"milestone"`
				Closes struct {
					Nodes []Issue `json:"nodes"`
				} `json:"closingIssuesReferences"`
				MergeCommit *struct {
					OID    string `json:"oid"`
					Rollup *struct {
						Contexts struct {
							Nodes []contextNode `json:"nodes"`
						} `json:"contexts"`
					} `json:"statusCheckRollup"`
				} `json:"mergeCommit"`
				ReviewThreads struct {
					Nodes []struct {
						ID                string `json:"id"`
						IsResolved        bool   `json:"isResolved"`
						IsOutdated        bool   `json:"isOutdated"`
						Path              string `json:"path"`
						Line              *int   `json:"line"`
						StartLine         *int   `json:"startLine"`
						OriginalLine      *int   `json:"originalLine"`
						OriginalStartLine *int   `json:"originalStartLine"`
						DiffSide          string `json:"diffSide"`
						Comments          struct {
							Nodes []struct {
								ID     string `json:"id"`
								Author struct {
									Login string `json:"login"`
								} `json:"author"`
								Body      string    `json:"body"`
								CreatedAt time.Time `json:"createdAt"`
								URL       string    `json:"url"`
								State     string    `json:"state"`
							} `json:"nodes"`
						} `json:"comments"`
						Hunk struct {
							Nodes []struct {
								DiffHunk string `json:"diffHunk"`
							} `json:"nodes"`
						} `json:"hunk"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
				ViewerCanUpdate bool   `json:"viewerCanUpdate"`
				SquashHeadline  string `json:"squashHeadline"`
				SquashBody      string `json:"squashBody"`
				MergeHeadline   string `json:"mergeHeadline"`
				MergeBody       string `json:"mergeBody"`
				StackFull       *struct {
					Number  int    `json:"number"`
					Size    int    `json:"size"`
					Base    string `json:"baseRefName"`
					Entries struct {
						Nodes []struct {
							Position    int `json:"position"`
							PullRequest struct {
								Number     int    `json:"number"`
								Title      string `json:"title"`
								State      string `json:"state"`
								IsDraft    bool   `json:"isDraft"`
								HeadRef    string `json:"headRefName"`
								BaseRef    string `json:"baseRefName"`
								MergeState string `json:"mergeStateStatus"`
							} `json:"pullRequest"`
						} `json:"nodes"`
					} `json:"entries"`
				} `json:"stack"`
				Body    string `json:"body"`
				Commits struct {
					Nodes []struct {
						Commit struct {
							OID           string    `json:"oid"`
							Short         string    `json:"abbreviatedOid"`
							Headline      string    `json:"messageHeadline"`
							CommittedDate time.Time `json:"committedDate"`
							Author        struct {
								Name string `json:"name"`
								User *struct {
									Login string `json:"login"`
								} `json:"user"`
							} `json:"author"`
							Rollup *struct {
								State string `json:"state"`
							} `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"commits"`
				Reviews struct {
					Nodes []struct {
						ID     string `json:"id"`
						Author struct {
							Login string `json:"login"`
						} `json:"author"`
						State       string    `json:"state"`
						Body        string    `json:"body"`
						SubmittedAt time.Time `json:"submittedAt"`
						Commit      *struct {
							OID string `json:"oid"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"reviews"`
				ReviewRequests struct {
					Nodes []struct {
						RequestedReviewer struct {
							Login string `json:"login"`
							Slug  string `json:"slug"`
						} `json:"requestedReviewer"`
					} `json:"nodes"`
				} `json:"reviewRequests"`
				Timeline struct {
					Nodes []map[string]any `json:"nodes"`
				} `json:"timelineItems"`
			} `json:"pullRequest"`
		} `json:"repository"`
		Viewer struct {
			Login string `json:"login"`
		} `json:"viewer"`
	}
	if err := c.GraphQL(ctx, detailQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}, &out); err != nil {
		return Detail{}, err
	}
	p := out.Repository.PullRequest
	d := Detail{PR: p.prNode.toPR(out.Viewer.Login), Body: p.Body, CanUpdate: p.ViewerCanUpdate,
		SquashText: CommitText{Headline: p.SquashHeadline, Body: p.SquashBody},
		MergeText:  CommitText{Headline: p.MergeHeadline, Body: p.MergeBody}}
	if p.Rollup != nil {
		d.PR.Checks = p.Rollup.State
		for _, n := range p.Rollup.Contexts.Nodes {
			d.Checks = append(d.Checks, n.toCheck())
		}
		read := len(d.Checks)
		d.Checks = Latest(d.Checks)
		d.ChecksTotal = max(p.Rollup.Contexts.TotalCount, read) - (read - len(d.Checks))
		GradeChecks(&d.PR, d.Checks)
	}
	if p.BaseRef != nil && p.BaseRef.Rule != nil {
		if p.BaseRef.Rule.Requires {
			d.ApprovalsRequired = p.BaseRef.Rule.Count
		}
		d.StrictChecks = p.BaseRef.Rule.Strict
	}
	d.CanAutoMerge, d.CanUpdateBranch, d.CanMergeAsAdmin = p.CanAutoMerge, p.CanUpdateBranch, p.CanMergeAsAdmin
	d.CrossRepo, d.MaintainerCanModify = p.CrossRepo, p.MaintainerCan
	if h := p.HeadRepo; h != nil {
		d.HeadRepo, d.HeadRepoID, d.HeadOwner, d.HeadPermission = h.Name, h.ID, h.Owner.Login, h.Permission
	}
	if am := p.AutoMerge; am != nil {
		d.AutoMerge = &AutoMerge{Method: am.Method, By: am.EnabledBy.Login, At: am.EnabledAt}
	}
	for _, o := range p.Opinions.Nodes {
		d.Opinions = append(d.Opinions, Opinion{Login: o.Author.Login, State: o.State})
	}
	for _, a := range p.Assignees.Nodes {
		d.Assignees = append(d.Assignees, a.Login)
	}
	for _, l := range p.Labels.Nodes {
		d.Labels = append(d.Labels, l.Name)
	}
	if p.Milestone != nil {
		d.Milestone = p.Milestone.Title
	}
	d.Closes = p.Closes.Nodes
	if d.PR.Open() {
		d.Behind, d.BehindKnown = c.behind(ctx, repo, d.PR.BaseRef, d.PR.HeadRef)
	}
	if mc := p.MergeCommit; mc != nil {
		d.MergeOID = mc.OID
		if mc.Rollup != nil {
			for _, n := range mc.Rollup.Contexts.Nodes {
				d.MergeChecks = append(d.MergeChecks, n.toCheck())
			}
		}
	}
	c.explainFailures(ctx, &d)
	for _, t := range p.ReviewThreads.Nodes {
		th := Thread{ID: t.ID, Path: t.Path, Resolved: t.IsResolved, Outdated: t.IsOutdated, Side: t.DiffSide}
		th.Line = intOr(t.Line, t.OriginalLine)
		th.StartLine = intOr(t.StartLine, t.OriginalStartLine)
		if len(t.Hunk.Nodes) > 0 {
			th.DiffHunk = t.Hunk.Nodes[0].DiffHunk
		}
		for _, cm := range t.Comments.Nodes {
			th.Comments = append(th.Comments, ThreadComment{ID: cm.ID, Author: cm.Author.Login, Body: cm.Body, Created: cm.CreatedAt, URL: cm.URL, Pending: cm.State == "PENDING"})
			if th.URL == "" {
				th.URL = cm.URL
			}
		}
		d.Threads = append(d.Threads, th)
	}
	for _, n := range p.Commits.Nodes {
		cm := Commit{OID: n.Commit.OID, Short: n.Commit.Short, Headline: n.Commit.Headline, Date: n.Commit.CommittedDate, Author: n.Commit.Author.Name}
		if n.Commit.Author.User != nil {
			cm.Author = n.Commit.Author.User.Login
		}
		if n.Commit.Rollup != nil {
			cm.Checks = n.Commit.Rollup.State
		}
		d.Commits = append(d.Commits, cm)
	}
	d.Viewer = out.Viewer.Login
	for _, r := range p.Reviews.Nodes {
		rv := Review{ID: r.ID, Author: r.Author.Login, State: r.State, Body: r.Body, Submitted: r.SubmittedAt}
		if r.Commit != nil {
			rv.Commit = r.Commit.OID
		}
		if rv.State == "PENDING" && rv.Author == out.Viewer.Login {
			d.PendingReview = rv.ID
			continue
		}
		d.Reviews = append(d.Reviews, rv)
	}
	for _, rr := range p.ReviewRequests.Nodes {
		if rr.RequestedReviewer.Login != "" {
			d.Reviewers = append(d.Reviewers, rr.RequestedReviewer.Login)
		} else if rr.RequestedReviewer.Slug != "" {
			d.Reviewers = append(d.Reviewers, rr.RequestedReviewer.Slug)
		}
	}
	for _, n := range p.Timeline.Nodes {
		d.Events = append(d.Events, eventOf(n))
	}
	if p.StackFull != nil {
		st := &Stack{Number: p.StackFull.Number, Base: p.StackFull.Base}
		for _, e := range p.StackFull.Entries.Nodes {
			st.Entries = append(st.Entries, StackEntry{Position: e.Position, Number: e.PullRequest.Number, Title: e.PullRequest.Title, State: e.PullRequest.State, Draft: e.PullRequest.IsDraft, HeadRef: e.PullRequest.HeadRef, BaseRef: e.PullRequest.BaseRef, MergeState: e.PullRequest.MergeState})
		}
		sort.Slice(st.Entries, func(i, j int) bool { return st.Entries[i].Position < st.Entries[j].Position })
		d.Stack = st
	}
	return d, nil
}

func (c *Client) behind(ctx context.Context, repo Repo, base, head string) (int, bool) {
	var out struct {
		Repository struct {
			Ref *struct {
				Compare *struct {
					BehindBy int `json:"behindBy"`
				} `json:"compare"`
			} `json:"ref"`
		} `json:"repository"`
	}
	const query = `query($owner:String!,$name:String!,$base:String!,$head:String!){repository(owner:$owner,name:$name){ref(qualifiedName:$base){compare(headRef:$head){behindBy}}}}`
	err := c.GraphQL(ctx, query, map[string]any{"owner": repo.Owner, "name": repo.Name, "base": "refs/heads/" + base, "head": head}, &out)
	if err != nil || out.Repository.Ref == nil || out.Repository.Ref.Compare == nil {
		return 0, false
	}
	return out.Repository.Ref.Compare.BehindBy, true
}

func intOr(p *int, fallback *int) int {
	if p != nil {
		return *p
	}
	if fallback != nil {
		return *fallback
	}
	return 0
}

func eventOf(n map[string]any) Event {
	kind, _ := n["__typename"].(string)
	e := Event{Kind: kind}
	actor := func(key string) string {
		if m, ok := n[key].(map[string]any); ok {
			if s, ok := m["login"].(string); ok {
				return s
			}
		}
		return ""
	}
	e.Actor = actor("actor")
	if e.Actor == "" {
		e.Actor = actor("author")
	}
	if s, ok := n["createdAt"].(string); ok {
		e.At, _ = time.Parse(time.RFC3339, s)
	}
	switch kind {
	case "ReviewRequestedEvent":
		if m, ok := n["requestedReviewer"].(map[string]any); ok {
			e.Detail, _ = m["login"].(string)
			if e.Detail == "" {
				e.Detail, _ = m["name"].(string)
			}
		}
	case "LabeledEvent":
		if m, ok := n["label"].(map[string]any); ok {
			e.Detail, _ = m["name"].(string)
		}
	case "BaseRefChangedEvent":
		prev, _ := n["previousRefName"].(string)
		cur, _ := n["currentRefName"].(string)
		e.Detail = prev + " → " + cur
	case "RenamedTitleEvent":
		prev, _ := n["previousTitle"].(string)
		cur, _ := n["currentTitle"].(string)
		e.Detail = prev + " → " + cur
	case "IssueComment":
		e.Body, _ = n["body"].(string)
		e.ID, _ = n["id"].(string)
	}
	return e
}

func (c *Client) ReviewComment(ctx context.Context, prID, reviewID, path string, line, startLine int, side, body string) (threadID string, err error) {
	vars := map[string]any{"body": body, "path": path, "line": line, "side": side, "subjectType": "LINE"}
	if startLine > 0 && startLine < line {
		vars["startLine"] = startLine
		vars["startSide"] = side
	}
	if reviewID != "" {
		vars["reviewId"] = reviewID
	} else {
		vars["prId"] = prID
	}
	var out struct {
		Add struct {
			Thread struct {
				ID string `json:"id"`
			} `json:"thread"`
		} `json:"addPullRequestReviewThread"`
	}
	err = c.GraphQL(ctx, `mutation($body:String!,$path:String,$line:Int,$side:DiffSide,$startLine:Int,$startSide:DiffSide,$subjectType:PullRequestReviewThreadSubjectType,$prId:ID,$reviewId:ID){
  addPullRequestReviewThread(input:{body:$body,path:$path,line:$line,side:$side,startLine:$startLine,startSide:$startSide,subjectType:$subjectType,pullRequestId:$prId,pullRequestReviewId:$reviewId}){thread{id}}
}`, vars, &out)
	return out.Add.Thread.ID, err
}

func (c *Client) Reply(ctx context.Context, threadID, reviewID, body string) (commentID string, err error) {
	vars := map[string]any{"threadId": threadID, "body": body}
	if reviewID != "" {
		vars["reviewId"] = reviewID
	}
	var out struct {
		Add struct {
			Comment struct {
				ID string `json:"id"`
			} `json:"comment"`
		} `json:"addPullRequestReviewThreadReply"`
	}
	err = c.GraphQL(ctx, `mutation($threadId:ID!,$body:String!,$reviewId:ID){
  addPullRequestReviewThreadReply(input:{pullRequestReviewThreadId:$threadId,body:$body,pullRequestReviewId:$reviewId}){comment{id}}
}`, vars, &out)
	return out.Add.Comment.ID, err
}

func (c *Client) Resolve(ctx context.Context, threadID string, resolved bool) error {
	if resolved {
		return c.GraphQL(ctx, `mutation($id:ID!){ resolveReviewThread(input:{threadId:$id}){thread{id}} }`, map[string]any{"id": threadID}, nil)
	}
	return c.GraphQL(ctx, `mutation($id:ID!){ unresolveReviewThread(input:{threadId:$id}){thread{id}} }`, map[string]any{"id": threadID}, nil)
}

func (c *Client) StartReview(ctx context.Context, prID string) (string, error) {
	var out struct {
		Add struct {
			Review struct {
				ID string `json:"id"`
			} `json:"pullRequestReview"`
		} `json:"addPullRequestReview"`
	}
	err := c.GraphQL(ctx, `mutation($id:ID!){ addPullRequestReview(input:{pullRequestId:$id}){pullRequestReview{id}} }`, map[string]any{"id": prID}, &out)
	return out.Add.Review.ID, err
}

func (c *Client) SubmitReview(ctx context.Context, prID, reviewID, event, body string) error {
	if reviewID == "" {
		return c.GraphQL(ctx, `mutation($event:PullRequestReviewEvent!,$body:String,$prId:ID!){
  addPullRequestReview(input:{pullRequestId:$prId,event:$event,body:$body}){pullRequestReview{id}}
}`, map[string]any{"event": event, "body": body, "prId": prID}, nil)
	}
	return c.GraphQL(ctx, `mutation($event:PullRequestReviewEvent!,$body:String,$reviewId:ID!){
  submitPullRequestReview(input:{event:$event,body:$body,pullRequestReviewId:$reviewId}){pullRequestReview{id}}
}`, map[string]any{"event": event, "body": body, "reviewId": reviewID}, nil)
}

func (c *Client) Comment(ctx context.Context, prID, body string) (commentID string, err error) {
	var out struct {
		Add struct {
			Edge struct {
				Node struct {
					ID string `json:"id"`
				} `json:"node"`
			} `json:"commentEdge"`
		} `json:"addComment"`
	}
	err = c.GraphQL(ctx, `mutation($id:ID!,$body:String!){ addComment(input:{subjectId:$id,body:$body}){commentEdge{node{id}}} }`, map[string]any{"id": prID, "body": body}, &out)
	return out.Add.Edge.Node.ID, err
}

func (c *Client) Merge(ctx context.Context, prID, method string, text CommitText, head string) error {
	return c.GraphQL(ctx, `mutation($input:MergePullRequestInput!){ mergePullRequest(input:$input){pullRequest{merged}} }`, map[string]any{"input": mergeInput(prID, method, text, head)}, nil)
}

func (c *Client) EnableAutoMerge(ctx context.Context, prID, method string, text CommitText, head string) error {
	return c.GraphQL(ctx, `mutation($input:EnablePullRequestAutoMergeInput!){ enablePullRequestAutoMerge(input:$input){pullRequest{id}} }`, map[string]any{"input": mergeInput(prID, method, text, head)}, nil)
}

func mergeInput(prID, method string, text CommitText, head string) map[string]any {
	in := map[string]any{"pullRequestId": prID, "mergeMethod": method}
	if text.Headline != "" {
		in["commitHeadline"], in["commitBody"] = text.Headline, text.Body
	}
	if head != "" {
		in["expectedHeadOid"] = head
	}
	return in
}

func (c *Client) DisableAutoMerge(ctx context.Context, prID string) error {
	return c.GraphQL(ctx, `mutation($id:ID!){ disablePullRequestAutoMerge(input:{pullRequestId:$id}){pullRequest{id}} }`, map[string]any{"id": prID}, nil)
}

func (c *Client) UpdateBranch(ctx context.Context, prID, head string) error {
	return c.GraphQL(ctx, `mutation($id:ID!,$head:GitObjectID){ updatePullRequestBranch(input:{pullRequestId:$id,expectedHeadOid:$head}){pullRequest{id}} }`, map[string]any{"id": prID, "head": head}, nil)
}

func (c *Client) ReadyForReview(ctx context.Context, prID string) error {
	return c.GraphQL(ctx, `mutation($id:ID!){ markPullRequestReadyForReview(input:{pullRequestId:$id}){pullRequest{isDraft}} }`, map[string]any{"id": prID}, nil)
}

func (c *Client) ConvertToDraft(ctx context.Context, prID string) error {
	return c.GraphQL(ctx, `mutation($id:ID!){ convertPullRequestToDraft(input:{pullRequestId:$id}){pullRequest{isDraft}} }`, map[string]any{"id": prID}, nil)
}

func (c *Client) CreatePR(ctx context.Context, repoID, base, head, headRepoID, title, body string, draft bool) (int, string, error) {
	var out struct {
		Create struct {
			PR struct {
				Number int    `json:"number"`
				URL    string `json:"url"`
				ID     string `json:"id"`
			} `json:"pullRequest"`
		} `json:"createPullRequest"`
	}
	vars := map[string]any{"repo": repoID, "base": base, "head": head, "title": title, "body": body, "draft": draft}
	query := `mutation($repo:ID!,$base:String!,$head:String!,$title:String!,$body:String,$draft:Boolean){
  createPullRequest(input:{repositoryId:$repo,baseRefName:$base,headRefName:$head,title:$title,body:$body,draft:$draft}){pullRequest{id number url}}
}`
	if headRepoID != "" && headRepoID != repoID {
		vars["headRepo"] = headRepoID
		query = `mutation($repo:ID!,$base:String!,$head:String!,$headRepo:ID,$title:String!,$body:String,$draft:Boolean){
  createPullRequest(input:{repositoryId:$repo,baseRefName:$base,headRefName:$head,headRepositoryId:$headRepo,title:$title,body:$body,draft:$draft}){pullRequest{id number url}}
}`
	}
	err := c.GraphQL(ctx, query, vars, &out)
	return out.Create.PR.Number, out.Create.PR.URL, err
}

func (c *Client) RequestReviewers(ctx context.Context, repo Repo, number int, logins []string) error {
	if len(logins) == 0 {
		return nil
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/pulls/%d/requested_reviewers", repo.Owner, repo.Name, number), map[string]any{"reviewers": logins}, nil)
	return err
}

func (c *Client) Collaborators(ctx context.Context, repo Repo) ([]string, error) {
	var out []struct {
		Login string `json:"login"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/collaborators?affiliation=all&per_page=100", repo.Owner, repo.Name), nil, &out); err != nil {
		return nil, err
	}
	logins := make([]string, 0, len(out))
	for _, u := range out {
		logins = append(logins, u.Login)
	}
	sort.Strings(logins)
	return logins, nil
}

func (c *Client) MergeStackUpTo(ctx context.Context, repo Repo, number int, method string) (uuid string, done bool, err error) {
	var out struct {
		Status  string `json:"status"`
		Details struct {
			UUID    string `json:"uuid"`
			Message string `json:"message"`
		} `json:"details"`
	}
	status, err := c.REST(ctx, http.MethodPut, fmt.Sprintf("/repos/%s/%s/pulls/%d/merge-async", repo.Owner, repo.Name, number), map[string]any{"merge_method": strings.ToLower(method)}, &out)
	if err != nil {
		return "", false, err
	}
	if status == http.StatusOK || out.Status == "merged" {
		return "", true, nil
	}
	return out.Details.UUID, false, nil
}

func (c *Client) MergeStatus(ctx context.Context, repo Repo, number int, uuid string) (status, message string, err error) {
	var out struct {
		Status  string `json:"status"`
		Details struct {
			Message string `json:"message"`
		} `json:"details"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d/merge-async/%s", repo.Owner, repo.Name, number, uuid), nil, &out); err != nil {
		return "", "", err
	}
	return out.Status, out.Details.Message, nil
}

func (c *Client) CreateStack(ctx context.Context, repo Repo, prs []int) (int, error) {
	var out struct {
		Number int `json:"number"`
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/stacks", repo.Owner, repo.Name), map[string]any{"pull_requests": prs}, &out)
	return out.Number, err
}

func (c *Client) AddToStack(ctx context.Context, repo Repo, stack int, prs []int) error {
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/stacks/%d/add", repo.Owner, repo.Name, stack), map[string]any{"pull_requests": prs}, nil)
	return err
}

func (c *Client) Unstack(ctx context.Context, repo Repo, stack int) error {
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/stacks/%d/unstack", repo.Owner, repo.Name, stack), nil, nil)
	return err
}

func (c *Client) PrivateRepos(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for page := 1; page <= 10; page++ {
		var got []struct {
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		}
		path := fmt.Sprintf("/user/repos?visibility=private&affiliation=owner,collaborator,organization_member&per_page=100&page=%d", page)
		status, err := c.REST(ctx, http.MethodGet, path, nil, &got)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("GitHub answered %d for your private repositories", status)
		}
		for _, r := range got {
			out[r.Owner.Login]++
		}
		if len(got) < 100 {
			break
		}
	}
	return out, nil
}

func (c *Client) Private(ctx context.Context, fullName string) (bool, error) {
	var got struct {
		Private bool `json:"private"`
	}
	status, err := c.REST(ctx, http.MethodGet, "/repos/"+fullName, nil, &got)
	if err != nil {
		return false, err
	}
	if status != http.StatusOK {
		return false, fmt.Errorf("GitHub answered %d for %s", status, fullName)
	}
	return got.Private, nil
}
