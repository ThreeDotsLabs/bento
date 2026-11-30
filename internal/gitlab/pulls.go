package gitlab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type projectREST struct {
	ID                     int64  `json:"id"`
	PathWithNamespace      string `json:"path_with_namespace"`
	WebURL                 string `json:"web_url"`
	DefaultBranch          string `json:"default_branch"`
	Visibility             string `json:"visibility"`
	MergeMethod            string `json:"merge_method"`
	SquashOption           string `json:"squash_option"`
	RemoveSourceBranch     bool   `json:"remove_source_branch_after_merge"`
	PipelinesMustSucceed   bool   `json:"only_allow_merge_if_pipeline_succeeds"`
	DiscussionsMustResolve bool   `json:"only_allow_merge_if_all_discussions_are_resolved"`
	MergeTrains            bool   `json:"merge_trains_enabled"`
	Archived               bool   `json:"archived"`
	IssuesEnabled          *bool  `json:"issues_enabled"`
	Permissions            struct {
		Project *struct {
			Level int `json:"access_level"`
		} `json:"project_access"`
		Group *struct {
			Level int `json:"access_level"`
		} `json:"group_access"`
	} `json:"permissions"`
	Namespace struct {
		FullPath string `json:"full_path"`
	} `json:"namespace"`
	ForkedFrom *struct {
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"forked_from_project"`
}

func (c *Client) project(ctx context.Context, fullPath string) (projectREST, error) {
	var p projectREST
	if _, err := c.rest(ctx, http.MethodGet, projectPath(fullPath), nil, &p); err != nil {
		return projectREST{}, err
	}
	return p, nil
}

func (c *Client) projectByID(ctx context.Context, id int64) (projectREST, error) {
	var p projectREST
	_, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("/projects/%d", id), nil, &p)
	return p, err
}

const mrFields = `iid title state draft sourceBranch targetBranch diffHeadSha updatedAt webUrl detailedMergeStatus conflicts approvalsLeft approvalsRequired resolvableDiscussionsCount userNotesCount author{username bot} sourceProject{fullPath} diffStatsSummary{additions deletions fileCount} headPipeline{status} reviewers{nodes{username mergeRequestInteraction{reviewState approvedAt updatedAt}}} approvedBy{nodes{username}}`

type mrNode struct {
	IID                 string    `json:"iid"`
	Title               string    `json:"title"`
	State               string    `json:"state"`
	Draft               bool      `json:"draft"`
	SourceBranch        string    `json:"sourceBranch"`
	TargetBranch        string    `json:"targetBranch"`
	DiffHeadSha         string    `json:"diffHeadSha"`
	UpdatedAt           time.Time `json:"updatedAt"`
	WebURL              string    `json:"webUrl"`
	DetailedMergeStatus string    `json:"detailedMergeStatus"`
	Conflicts           bool      `json:"conflicts"`
	ApprovalsLeft       *int      `json:"approvalsLeft"`
	ApprovalsRequired   *int      `json:"approvalsRequired"`
	Threads             *int      `json:"resolvableDiscussionsCount"`
	Notes               *int      `json:"userNotesCount"`
	Author              *struct {
		Username string `json:"username"`
		Bot      bool   `json:"bot"`
	} `json:"author"`
	SourceProject *struct {
		FullPath    string `json:"fullPath"`
		Permissions *struct {
			PushCode bool `json:"pushCode"`
		} `json:"userPermissions"`
	} `json:"sourceProject"`
	DiffStats *struct {
		Additions int `json:"additions"`
		Deletions int `json:"deletions"`
		FileCount int `json:"fileCount"`
	} `json:"diffStatsSummary"`
	HeadPipeline *pipelineNode `json:"headPipeline"`
	Reviewers    struct {
		Nodes []reviewerNode `json:"nodes"`
	} `json:"reviewers"`
	ApprovedBy struct {
		Nodes []struct {
			Username string `json:"username"`
		} `json:"nodes"`
	} `json:"approvedBy"`
}

func (n mrNode) approvers() []string {
	var out []string
	for _, a := range n.ApprovedBy.Nodes {
		out = append(out, a.Username)
	}
	return out
}

func (n mrNode) toPR(project, viewer string) (forge.PR, error) {
	iid, err := strconv.Atoi(n.IID)
	if err != nil {
		return forge.PR{}, fmt.Errorf("GitLab's merge request iid %q: %w", n.IID, err)
	}
	state, err := stateOf(n.State)
	if err != nil {
		return forge.PR{}, err
	}
	id := prID(project, iid)
	pr := forge.PR{ID: id, Number: iid, Title: titleOf(n.Title, n.Draft), State: state, Draft: n.Draft, HeadRef: n.SourceBranch, BaseRef: n.TargetBranch,
		HeadOID: n.DiffHeadSha, Updated: n.UpdatedAt, URL: n.WebURL, Threads: deref(n.Threads), Comments: deref(n.Notes)}
	if n.Author != nil {
		pr.Author, pr.AuthorBot = n.Author.Username, n.Author.Bot
	}
	if n.SourceProject != nil {
		pr.HeadOwner = namespaceOf(n.SourceProject.FullPath)
	}
	if s := n.DiffStats; s != nil {
		pr.Additions, pr.Deletions, pr.ChangedFiles = s.Additions, s.Deletions, s.FileCount
	}
	failed := false
	if n.HeadPipeline != nil {
		pr.Checks = rollupOf(n.HeadPipeline.Status)
		failed = n.HeadPipeline.Status == "FAILED"
	}
	m := mergeabilityOf(n.DetailedMergeStatus, n.Conflicts, failed)
	pr.Mergeable, pr.MergeState, pr.Blocked = m.Mergeable, m.MergeState, m.Blocked
	rv := reviewsOf(id, n.approvers(), n.Reviewers.Nodes, n.ApprovalsRequired, n.ApprovalsLeft, n.DetailedMergeStatus)
	pr.ReviewDecision = rv.Decision
	pr.ViewerReviewReq = viewer != "" && slices.Contains(rv.Asked, viewer)
	return pr, nil
}

func namespaceOf(fullPath string) string {
	if at := strings.LastIndexByte(fullPath, '/'); at > 0 {
		return fullPath[:at]
	}
	return ""
}

const listPages = 10

const listQuery = `query glList($path:ID!,$after:String,$head:Boolean!,$default:String!){
  currentUser{username commitEmail}
  project(fullPath:$path){
    userPermissions{pushCode adminProject}
    repository @include(if:$head){commit(ref:$default){sha title committedDate author{username}
      latestPipeline{id status source jobs(first:100,retried:false){count pageInfo{hasNextPage endCursor} nodes{` + jobFields + `}}}}}
    lastMerged: mergeRequests(state:merged,targetBranches:[$default],sort:MERGED_AT_DESC,first:1) @include(if:$head){nodes{mergeCommitSha diffHeadSha}}
    mergeRequests(state:opened,sort:UPDATED_DESC,first:20,after:$after){
      pageInfo{hasNextPage endCursor}
      nodes{` + mrFields + `}
    }
  }
}`

func (c *Client) ListPRs(ctx context.Context, repo forge.Repo) (forge.RepoInfo, []forge.PR, string, error) {
	p, err := c.project(ctx, repo.String())
	if err != nil {
		return forge.RepoInfo{}, nil, "", err
	}
	methods, def, err := methodsOf(p.MergeMethod, p.SquashOption)
	if err != nil {
		return forge.RepoInfo{}, nil, "", err
	}
	info := forge.RepoInfo{ID: cmp.Or(p.PathWithNamespace, repo.String()), DefaultBranch: p.DefaultBranch, DeleteBranchOnMerge: p.RemoveSourceBranch,
		DefaultMergeMethod: def, MergeAllowed: slices.Contains(methods, forge.MethodMerge),
		SquashAllowed: slices.Contains(methods, forge.MethodSquash), RebaseAllowed: slices.Contains(methods, forge.MethodRebase)}
	var prs []forge.PR
	viewer := ""
	var after any
	for page := 0; page < listPages; page++ {
		var out struct {
			CurrentUser *struct {
				Username    string `json:"username"`
				CommitEmail string `json:"commitEmail"`
			} `json:"currentUser"`
			Project *struct {
				Permissions struct {
					PushCode     bool `json:"pushCode"`
					AdminProject bool `json:"adminProject"`
				} `json:"userPermissions"`
				Repository *struct {
					Commit *headCommit `json:"commit"`
				} `json:"repository"`
				LastMerged *struct {
					Nodes []struct {
						MergeCommitSha string `json:"mergeCommitSha"`
						DiffHeadSha    string `json:"diffHeadSha"`
					} `json:"nodes"`
				} `json:"lastMerged"`
				MergeRequests struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []mrNode `json:"nodes"`
				} `json:"mergeRequests"`
			} `json:"project"`
		}
		head := page == 0 && p.DefaultBranch != ""
		vars := map[string]any{"path": repo.String(), "after": after, "head": head, "default": p.DefaultBranch}
		if err := c.graphQL(ctx, listQuery, vars, &out); err != nil {
			return forge.RepoInfo{}, nil, "", err
		}
		if out.Project == nil {
			return forge.RepoInfo{}, nil, "", noProject(repo)
		}
		if out.CurrentUser != nil {
			viewer = out.CurrentUser.Username
			info.CommitEmail = out.CurrentUser.CommitEmail
		}
		info.ViewerPermission = permissionOf(out.Project.Permissions.PushCode, out.Project.Permissions.AdminProject)
		if head && out.Project.Repository != nil && out.Project.Repository.Commit != nil {
			var merged []string
			if lm := out.Project.LastMerged; lm != nil {
				for _, n := range lm.Nodes {
					merged = append(merged, n.MergeCommitSha, n.DiffHeadSha)
				}
			}
			info.DefaultHead = c.branchHead(*out.Project.Repository.Commit, merged)
		}
		for _, n := range out.Project.MergeRequests.Nodes {
			pr, err := n.toPR(repo.String(), viewer)
			if err != nil {
				return forge.RepoInfo{}, nil, "", err
			}
			prs = append(prs, pr)
		}
		mr := out.Project.MergeRequests
		if !mr.PageInfo.HasNextPage {
			break
		}
		after = mr.PageInfo.EndCursor
	}
	return info, prs, viewer, nil
}

type headCommit struct {
	SHA           string     `json:"sha"`
	Title         string     `json:"title"`
	CommittedDate *time.Time `json:"committedDate"`
	Author        *struct {
		Username string `json:"username"`
	} `json:"author"`
	LatestPipeline *pipelineNode `json:"latestPipeline"`
}

func (c *Client) branchHead(h headCommit, merged []string) forge.BranchHead {
	b := forge.BranchHead{OID: h.SHA, Headline: h.Title, FromPR: h.SHA != "" && slices.Contains(merged, h.SHA)}
	if h.CommittedDate != nil {
		b.Committed = *h.CommittedDate
	}
	if h.Author != nil {
		b.By = h.Author.Username
	}
	if p := h.LatestPipeline; p != nil && p.Jobs != nil {
		for _, j := range p.Jobs.Nodes {
			b.Checks = append(b.Checks, c.checkOf(j, *p, false))
		}
	}
	return b
}

func detailQuery(stack bool) string {
	s := ""
	if stack {
		s = ` stack{iid title state draft sourceBranch targetBranch detailedMergeStatus}`
	}
	return `query glDetail($path:ID!,$iid:String!){
  currentUser{username}
  project(fullPath:$path){
    onlyAllowMergeIfPipelineSucceeds mergeRequestsFfOnlyEnabled
    mergeRequest(iid:$iid){` + mrFields + `
      description shouldBeRebased allowCollaboration autoMergeEnabled squashOnMerge
      defaultMergeCommitMessage defaultSquashCommitMessage mergeUser{username}
      sourceProjectId targetProjectId sourceProject{fullPath userPermissions{pushCode}}
      userPermissions{updateMergeRequest canMerge pushToSourceBranch} availableAutoMergeStrategies
      assignees{nodes{username}} labels{nodes{title}} milestone{title}
      headPipeline{id status source failureReason jobs(first:100,retried:false){count pageInfo{hasNextPage endCursor} nodes{` + jobFields + `}}}
      commits(first:100){nodes{sha shortId title committedDate authorName author{username}}}
      notes(filter:ONLY_ACTIVITY,first:100){nodes{id body createdAt author{username} systemNoteMetadata{action}}}
      resourceLabelEvents(first:100){nodes{action createdAt user{username} label{title}}}` + s + `
    }
  }
}`
}

type stackEntry struct {
	IID                 string `json:"iid"`
	Title               string `json:"title"`
	State               string `json:"state"`
	Draft               bool   `json:"draft"`
	SourceBranch        string `json:"sourceBranch"`
	TargetBranch        string `json:"targetBranch"`
	DetailedMergeStatus string `json:"detailedMergeStatus"`
}

type detailNode struct {
	mrNode
	Description        string `json:"description"`
	ShouldBeRebased    bool   `json:"shouldBeRebased"`
	AllowCollaboration bool   `json:"allowCollaboration"`
	AutoMergeEnabled   bool   `json:"autoMergeEnabled"`
	SquashOnMerge      bool   `json:"squashOnMerge"`
	MergeMessage       string `json:"defaultMergeCommitMessage"`
	SquashMessage      string `json:"defaultSquashCommitMessage"`
	MergeUser          *user  `json:"mergeUser"`
	SourceProjectID    *int64 `json:"sourceProjectId"`
	TargetProjectID    int64  `json:"targetProjectId"`
	Permissions        struct {
		Update   bool `json:"updateMergeRequest"`
		CanMerge bool `json:"canMerge"`
		Push     bool `json:"pushToSourceBranch"`
	} `json:"userPermissions"`
	AutoMergeStrategies []string `json:"availableAutoMergeStrategies"`
	Assignees           struct {
		Nodes []user `json:"nodes"`
	} `json:"assignees"`
	Labels struct {
		Nodes []struct {
			Title string `json:"title"`
		} `json:"nodes"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	Commits struct {
		Nodes []struct {
			SHA           string     `json:"sha"`
			ShortID       string     `json:"shortId"`
			Title         string     `json:"title"`
			CommittedDate *time.Time `json:"committedDate"`
			AuthorName    string     `json:"authorName"`
			Author        *user      `json:"author"`
		} `json:"nodes"`
	} `json:"commits"`
	Notes struct {
		Nodes []systemNote `json:"nodes"`
	} `json:"notes"`
	LabelEvents struct {
		Nodes []labelEvent `json:"nodes"`
	} `json:"resourceLabelEvents"`
	Stack []stackEntry `json:"stack"`
}

type user struct {
	Username string `json:"username"`
}

func (u *user) name() string {
	if u == nil {
		return ""
	}
	return u.Username
}

type mrREST struct {
	ID              int64      `json:"id"`
	IID             int        `json:"iid"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	State           string     `json:"state"`
	WebURL          string     `json:"web_url"`
	SHA             string     `json:"sha"`
	MergeCommitSHA  string     `json:"merge_commit_sha"`
	SquashCommitSHA string     `json:"squash_commit_sha"`
	SourceBranch    string     `json:"source_branch"`
	TargetBranch    string     `json:"target_branch"`
	SourceProjectID int64      `json:"source_project_id"`
	TargetProjectID int64      `json:"target_project_id"`
	MergedAt        *time.Time `json:"merged_at"`
	MergeUser       *restUser  `json:"merge_user"`
	MergedBy        *restUser  `json:"merged_by"`
	ClosedBy        *restUser  `json:"closed_by"`
	Diverged        *int       `json:"diverged_commits_count"`
	DiffRefs        *diffRefs  `json:"diff_refs"`
}

type diffRefs struct {
	BaseSHA  string `json:"base_sha"`
	StartSHA string `json:"start_sha"`
	HeadSHA  string `json:"head_sha"`
}

type restUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

func (u *restUser) name() string {
	if u == nil {
		return ""
	}
	return u.Username
}

func (m mrREST) mergedOID() string {
	return cmp.Or(m.MergeCommitSHA, m.SquashCommitSHA, m.SHA)
}

func (c *Client) mergeRequest(ctx context.Context, project string, iid int, diverged bool) (mrREST, error) {
	path := mrPath(project, iid)
	if diverged {
		path += "?include_diverged_commits_count=true"
	}
	var m mrREST
	_, err := c.rest(ctx, http.MethodGet, path, nil, &m)
	return m, err
}

func (c *Client) PRDetail(ctx context.Context, repo forge.Repo, number int) (forge.Detail, error) {
	project := repo.String()
	var out struct {
		CurrentUser *user `json:"currentUser"`
		Project     *struct {
			MustSucceed *bool       `json:"onlyAllowMergeIfPipelineSucceeds"`
			FFOnly      *bool       `json:"mergeRequestsFfOnlyEnabled"`
			MR          *detailNode `json:"mergeRequest"`
		} `json:"project"`
	}
	vars := map[string]any{"path": project, "iid": strconv.Itoa(number)}
	err := c.graphQL(ctx, detailQuery(true), vars, &out)
	if e := (*forge.Error)(nil); errors.As(err, &e) && strings.Contains(e.Message, "'stack'") {
		out.Project = nil
		err = c.graphQL(ctx, detailQuery(false), vars, &out)
	}
	if err != nil {
		return forge.Detail{}, err
	}
	if out.Project == nil {
		return forge.Detail{}, noProject(repo)
	}
	n := out.Project.MR
	if n == nil {
		return forge.Detail{}, &forge.Error{Host: "GitLab", Status: 404, Message: fmt.Sprintf("no merge request !%d in %s", number, project)}
	}
	ffOnly := out.Project.FFOnly != nil && *out.Project.FFOnly
	d, err := detailOf(n, project, out.CurrentUser.name(), ffOnly)
	if err != nil {
		return forge.Detail{}, err
	}
	if p := n.HeadPipeline; p != nil {
		must := out.Project.MustSucceed != nil && *out.Project.MustSucceed
		if d.Checks, err = c.checksOf(ctx, project, p, must); err != nil {
			return forge.Detail{}, err
		}
		if p.Jobs != nil {
			d.ChecksTotal = max(p.Jobs.Count, len(d.Checks))
		}
		forge.GradeChecks(&d.PR, d.Checks)
	}
	if err := c.readRest(ctx, project, number, &d); err != nil {
		return forge.Detail{}, err
	}
	slices.SortStableFunc(d.Events, func(a, b forge.Event) int { return a.At.Compare(b.At) })
	return d, nil
}

func detailOf(n *detailNode, project, viewer string, ffOnly bool) (forge.Detail, error) {
	pr, err := n.toPR(project, viewer)
	if err != nil {
		return forge.Detail{}, err
	}
	d := forge.Detail{PR: pr, Body: n.Description, Viewer: viewer, ApprovalsRequired: deref(n.ApprovalsRequired),
		StrictChecks: ffOnly || n.ShouldBeRebased, CanUpdate: n.Permissions.Update, CanUpdateBranch: n.Permissions.Push,
		CanAutoMerge: n.Permissions.CanMerge && len(n.AutoMergeStrategies) > 0, MaintainerCanModify: n.AllowCollaboration,
		SquashText: commitText(n.SquashMessage), MergeText: commitText(n.MergeMessage)}
	if sp := n.SourceProject; sp != nil {
		d.HeadRepo, d.HeadRepoID, d.HeadOwner = sp.FullPath, sp.FullPath, namespaceOf(sp.FullPath)
		d.HeadPermission = permissionOf(sp.Permissions != nil && sp.Permissions.PushCode, false)
	}
	d.CrossRepo = n.SourceProjectID != nil && *n.SourceProjectID != n.TargetProjectID
	if n.AutoMergeEnabled {
		method := forge.MethodMerge
		switch {
		case n.SquashOnMerge:
			method = forge.MethodSquash
		case ffOnly:
			method = forge.MethodRebase
		}
		d.AutoMerge = &forge.AutoMerge{Method: method, By: n.MergeUser.name()}
	}
	rv := reviewsOf(pr.ID, n.approvers(), n.Reviewers.Nodes, n.ApprovalsRequired, n.ApprovalsLeft, n.DetailedMergeStatus)
	d.Opinions, d.Reviews, d.Reviewers = rv.Opinions, rv.Reviews, rv.Asked
	for _, a := range n.Assignees.Nodes {
		d.Assignees = append(d.Assignees, a.Username)
	}
	for _, l := range n.Labels.Nodes {
		d.Labels = append(d.Labels, l.Title)
	}
	if n.Milestone != nil {
		d.Milestone = n.Milestone.Title
	}
	for i := len(n.Commits.Nodes) - 1; i >= 0; i-- {
		cm := n.Commits.Nodes[i]
		fc := forge.Commit{OID: cm.SHA, Short: cm.ShortID, Headline: cm.Title, Author: cmp.Or(cm.Author.name(), cm.AuthorName)}
		if cm.CommittedDate != nil {
			fc.Date = *cm.CommittedDate
		}
		d.Commits = append(d.Commits, fc)
	}
	for _, sn := range n.Notes.Nodes {
		d.Events = append(d.Events, eventsOfNote(sn)...)
	}
	for _, le := range n.LabelEvents.Nodes {
		if e, ok := eventOfLabel(le); ok {
			d.Events = append(d.Events, e)
		}
	}
	if len(n.Stack) > 1 {
		d.Stack, d.PR.Stack = stackOf(n.Stack, pr.Number)
	}
	return d, nil
}

func (c *Client) readRest(ctx context.Context, project string, number int, d *forge.Detail) error {
	rest, err := c.mergeRequest(ctx, project, number, d.PR.Open())
	if err != nil {
		return err
	}
	if d.PR.Open() && rest.Diverged != nil {
		d.Behind, d.BehindKnown = *rest.Diverged, true
	}
	if d.PR.State == forge.StateMerged {
		d.MergeOID = rest.mergedOID()
		read, err := c.mergeChecks(ctx, project, map[int]commitOn{number: {sha: d.MergeOID, ref: d.PR.BaseRef}})
		if err != nil {
			return err
		}
		d.MergeChecks = read[number]
	}
	var head string
	if rest.DiffRefs != nil {
		head = rest.DiffRefs.HeadSHA
	}
	if err := c.readThreads(ctx, project, number, d.PR.URL, head, d); err != nil {
		return err
	}
	if err := c.readPending(ctx, project, number, d); err != nil {
		return err
	}
	states, err := c.stateEvents(ctx, project, number)
	if err != nil {
		return err
	}
	d.Events = append(d.Events, states...)
	d.Closes, err = c.closesIssues(ctx, project, number)
	return err
}

func commitText(msg string) forge.CommitText {
	head, body, _ := strings.Cut(strings.TrimSpace(msg), "\n")
	return forge.CommitText{Headline: strings.TrimSpace(head), Body: strings.TrimSpace(body)}
}

func stackOf(entries []stackEntry, number int) (*forge.Stack, *forge.StackRef) {
	sources := map[string]bool{}
	for _, e := range entries {
		sources[e.SourceBranch] = true
	}
	var ordered []stackEntry
	used := map[int]bool{}
	next := ""
	for range entries {
		found := false
		for i, e := range entries {
			if used[i] || (next == "" && sources[e.TargetBranch]) || (next != "" && e.TargetBranch != next) {
				continue
			}
			ordered, used[i], next, found = append(ordered, e), true, e.SourceBranch, true
			break
		}
		if !found {
			break
		}
	}
	if len(ordered) != len(entries) {
		ordered = entries
	}
	st := &forge.Stack{Base: ordered[0].TargetBranch}
	st.Number, _ = strconv.Atoi(ordered[0].IID)
	ref := &forge.StackRef{Number: st.Number, Size: len(ordered), Base: st.Base}
	for i, e := range ordered {
		iid, _ := strconv.Atoi(e.IID)
		state, err := stateOf(e.State)
		if err != nil {
			state = ""
		}
		st.Entries = append(st.Entries, forge.StackEntry{Position: i + 1, Number: iid, Title: titleOf(e.Title, e.Draft), State: state, Draft: e.Draft,
			HeadRef: e.SourceBranch, BaseRef: e.TargetBranch, MergeState: mergeabilityOf(e.DetailedMergeStatus, false, false).MergeState})
		if iid == number {
			ref.Position = i + 1
		}
	}
	return st, ref
}

func (c *Client) stateEvents(ctx context.Context, project string, iid int) ([]forge.Event, error) {
	var out []forge.Event
	for page := 1; page <= restPages; page++ {
		var got []stateEvent
		if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/resource_state_events?per_page=100&page=%d", mrPath(project, iid), page), nil, &got); err != nil {
			return nil, err
		}
		for _, s := range got {
			if e, ok := eventOfState(s); ok {
				out = append(out, e)
			}
		}
		if len(got) < 100 {
			break
		}
	}
	return out, nil
}

const restPages = 10

func (c *Client) closesIssues(ctx context.Context, project string, iid int) ([]forge.Issue, error) {
	var got []struct {
		IID    int    `json:"iid"`
		Title  string `json:"title"`
		WebURL string `json:"web_url"`
	}
	if _, err := c.rest(ctx, http.MethodGet, mrPath(project, iid)+"/closes_issues?per_page=100", nil, &got); err != nil {
		return nil, err
	}
	var out []forge.Issue
	for _, is := range got {
		out = append(out, forge.Issue{Number: is.IID, Title: is.Title, URL: is.WebURL})
	}
	return out, nil
}

func (c *Client) PRBody(ctx context.Context, repo forge.Repo, number int) (string, error) {
	m, err := c.mergeRequest(ctx, repo.String(), number, false)
	return m.Description, err
}
