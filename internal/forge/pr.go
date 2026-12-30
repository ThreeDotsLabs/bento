package forge

import (
	"slices"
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
	Blocked            string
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

func (p PR) HeadIs(branch, owner string) bool {
	return p.Open() && p.HeadRef == branch && (owner == "" || p.HeadOwner == "" || strings.EqualFold(p.HeadOwner, owner))
}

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
	HeadGone      bool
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
	Manual       bool
	Log          string
}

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

func ReopenGoneWhy(d Detail, ref string) string {
	if !d.HeadGone {
		return ""
	}
	return ref + "'s branch " + d.PR.HeadRef + " is gone; push it again first"
}
