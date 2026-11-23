package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const activityBatch = 20

type activityNote struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	Author    *struct {
		Username string `json:"username"`
		Bot      bool   `json:"bot"`
	} `json:"author"`
	Meta *struct {
		Action string `json:"action"`
	} `json:"systemNoteMetadata"`
	Position *struct {
		FilePath string `json:"filePath"`
		NewLine  *int   `json:"newLine"`
		OldLine  *int   `json:"oldLine"`
	} `json:"position"`
	Discussion *struct {
		ID string `json:"id"`
	} `json:"discussion"`
}

func (n activityNote) who() (string, bool) {
	if n.Author == nil {
		return "ghost", false
	}
	return n.Author.Username, n.Author.Bot
}

func verdictOf(action string) (string, bool) {
	switch action {
	case "approved":
		return forge.ReviewApproved, true
	case "unapproved":
		return forge.ReviewDismissed, true
	case "requested_changes":
		return forge.ReviewChangesRequested, true
	case "reviewed":
		return forge.ReviewCommented, true
	}
	return "", false
}

func (c *Client) ActivityOf(ctx context.Context, repo forge.Repo, numbers []int) (map[int]forge.Activity, error) {
	out := map[int]forge.Activity{}
	const query = `query glActivity($path:ID!,$iids:[String!]){project(fullPath:$path){mergeRequests(iids:$iids){nodes{iid approvalsRequired approvedBy{nodes{username}}
  comments: notes(filter:ONLY_COMMENTS,last:30){nodes{id body createdAt author{username bot} position{filePath newLine oldLine} discussion{id}}}
  activity: notes(filter:ONLY_ACTIVITY,last:30){nodes{id createdAt author{username bot} systemNoteMetadata{action}}}}}}}`
	for _, batch := range batches(numbers, activityBatch) {
		var res struct {
			Project *struct {
				MergeRequests struct {
					Nodes []struct {
						IID               string `json:"iid"`
						ApprovalsRequired *int   `json:"approvalsRequired"`
						ApprovedBy        struct {
							Nodes []user `json:"nodes"`
						} `json:"approvedBy"`
						Comments struct {
							Nodes []activityNote `json:"nodes"`
						} `json:"comments"`
						Activity struct {
							Nodes []activityNote `json:"nodes"`
						} `json:"activity"`
					} `json:"nodes"`
				} `json:"mergeRequests"`
			} `json:"project"`
		}
		if err := c.graphQL(ctx, query, map[string]any{"path": repo.String(), "iids": iidStrings(batch)}, &res); err != nil {
			return nil, err
		}
		if res.Project == nil {
			return nil, noProject(repo)
		}
		for _, mr := range res.Project.MergeRequests.Nodes {
			n, err := strconv.Atoi(mr.IID)
			if err != nil {
				return nil, fmt.Errorf("GitLab's merge request iid %q: %w", mr.IID, err)
			}
			pr := prID(repo.String(), n)
			a := forge.Activity{Approvals: len(mr.ApprovedBy.Nodes), Needed: -1}
			if mr.ApprovalsRequired != nil && *mr.ApprovalsRequired > 0 {
				a.Needed = *mr.ApprovalsRequired
			}
			for _, cm := range mr.Comments.Nodes {
				it := forge.ActivityItem{ID: noteID(gidNumber(cm.ID)), At: cm.CreatedAt, Body: cm.Body}
				it.Author, it.Bot = cm.who()
				if p := cm.Position; p != nil {
					it.Path = p.FilePath
					if p.NewLine != nil {
						it.Line = *p.NewLine
					} else if p.OldLine != nil {
						it.Line = *p.OldLine
					}
					if cm.Discussion != nil {
						it.ThreadID = threadID(pr, discussionOf(cm.Discussion.ID))
					}
				}
				a.Items = append(a.Items, it)
			}
			for _, sn := range mr.Activity.Nodes {
				if sn.Meta == nil {
					continue
				}
				state, ok := verdictOf(sn.Meta.Action)
				if !ok {
					continue
				}
				it := forge.ActivityItem{ID: noteID(gidNumber(sn.ID)), Review: true, State: state, At: sn.CreatedAt}
				it.Author, it.Bot = sn.who()
				a.Items = append(a.Items, it)
			}
			slices.SortStableFunc(a.Items, func(x, y forge.ActivityItem) int { return x.At.Compare(y.At) })
			out[n] = a
		}
	}
	return out, nil
}

func discussionOf(gid string) string {
	return gid[strings.LastIndexByte(gid, '/')+1:]
}

func (c *Client) OutcomesOf(ctx context.Context, repo forge.Repo, numbers []int) (map[int]forge.Outcome, error) {
	res := map[int]forge.Outcome{}
	for _, batch := range batches(numbers, 100) {
		q := url.Values{"per_page": {"100"}, "state": {"all"}}
		for _, n := range batch {
			q.Add("iids[]", strconv.Itoa(n))
		}
		var got []mrREST
		if _, err := c.rest(ctx, http.MethodGet, projectPath(repo.String())+"/merge_requests?"+q.Encode(), nil, &got); err != nil {
			return nil, err
		}
		commits := map[int]commitOn{}
		for _, m := range got {
			state, err := stateOf(m.State)
			if err != nil {
				return nil, err
			}
			o := forge.Outcome{Number: m.IID, Title: m.Title, State: state, BaseRef: m.TargetBranch,
				MergedBy: m.MergeUser.name(), ClosedBy: m.ClosedBy.name()}
			if o.MergedBy == "" {
				o.MergedBy = m.MergedBy.name()
			}
			if m.MergedAt != nil {
				o.MergedAt = *m.MergedAt
			}
			if state == forge.StateMerged {
				o.MergeOID = m.mergedOID()
				commits[m.IID] = commitOn{sha: o.MergeOID, ref: m.TargetBranch}
			}
			res[m.IID] = o
		}
		checks, err := c.mergeChecks(ctx, repo.String(), commits)
		if err != nil {
			return nil, err
		}
		for n, cs := range checks {
			o := res[n]
			o.Checks = cs
			res[n] = o
		}
	}
	return res, nil
}

type commitOn struct{ sha, ref string }

const mergeBatch = 5

func (c *Client) mergeChecks(ctx context.Context, project string, commits map[int]commitOn) (map[int][]forge.Check, error) {
	numbers := make([]int, 0, len(commits))
	for n, cm := range commits {
		if cm.sha != "" {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	out := map[int][]forge.Check{}
	for _, batch := range batches(numbers, mergeBatch) {
		decl := []string{"$path:ID!"}
		vars := map[string]any{"path": project}
		var body strings.Builder
		for _, n := range batch {
			decl = append(decl, fmt.Sprintf("$s%d:String", n), fmt.Sprintf("$r%d:String", n))
			vars[fmt.Sprintf("s%d", n)], vars[fmt.Sprintf("r%d", n)] = commits[n].sha, commits[n].ref
			fmt.Fprintf(&body, `p%d:pipelines(sha:$s%d,ref:$r%d,first:1){nodes{id status source jobs(first:100,retried:false){count pageInfo{hasNextPage endCursor} nodes{%s}}}} `, n, n, n, jobFields)
		}
		query := "query glMergeChecks(" + strings.Join(decl, ",") + "){project(fullPath:$path){" + body.String() + "}}"
		var res struct {
			Project map[string]*struct {
				Nodes []pipelineNode `json:"nodes"`
			} `json:"project"`
		}
		if err := c.graphQL(ctx, query, vars, &res); err != nil {
			return nil, err
		}
		for _, n := range batch {
			conn := res.Project[fmt.Sprintf("p%d", n)]
			if conn == nil || len(conn.Nodes) == 0 {
				continue
			}
			p := conn.Nodes[0]
			if p.Jobs == nil {
				continue
			}
			for _, j := range p.Jobs.Nodes {
				out[n] = append(out[n], c.checkOf(j, p, false))
			}
		}
	}
	return out, nil
}
