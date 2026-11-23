package gitlab

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const jobFields = `id name status allowFailure stage{name} webPath startedAt finishedAt failureMessage`

type jobNode struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	AllowFailure bool   `json:"allowFailure"`
	Stage        *struct {
		Name string `json:"name"`
	} `json:"stage"`
	WebPath        string     `json:"webPath"`
	StartedAt      *time.Time `json:"startedAt"`
	FinishedAt     *time.Time `json:"finishedAt"`
	FailureMessage string     `json:"failureMessage"`
}

type jobPage struct {
	Count    int `json:"count"`
	PageInfo struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
	Nodes []jobNode `json:"nodes"`
}

type pipelineNode struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Source        string   `json:"source"`
	Jobs          *jobPage `json:"jobs"`
	FailureReason string   `json:"failureReason"`
}

func (c *Client) checkOf(j jobNode, p pipelineNode, pipelinesMustSucceed bool) forge.Check {
	status, conclusion := jobStatusOf(j.Status, j.AllowFailure)
	id := gidNumber(j.ID)
	ch := forge.Check{
		Name:       j.Name,
		Status:     status,
		Conclusion: conclusion,
		Required:   pipelinesMustSucceed && !j.AllowFailure,
		Event:      p.Source,
		RunID:      gidNumber(p.ID),
		JobID:      id,
		Seq:        id,
		Manual:     j.Status == "MANUAL",
	}
	if id != 0 {
		ch.ID = strconv.FormatInt(id, 10)
	}
	if j.Stage != nil {
		ch.Workflow = j.Stage.Name
	}
	if j.WebPath != "" {
		ch.URL = c.origin() + j.WebPath
	}
	if j.StartedAt != nil {
		ch.Started = *j.StartedAt
	}
	if j.FinishedAt != nil {
		ch.Completed = *j.FinishedAt
	}
	if conclusion == forge.ConclusionFailure {
		ch.Why = j.FailureMessage
	}
	return ch
}

func (c *Client) checksOf(ctx context.Context, project string, p *pipelineNode, pipelinesMustSucceed bool) ([]forge.Check, error) {
	if p == nil || p.Jobs == nil {
		return nil, nil
	}
	var out []forge.Check
	page := *p.Jobs
	for n := 1; ; n++ {
		for _, j := range page.Nodes {
			out = append(out, c.checkOf(j, *p, pipelinesMustSucceed))
		}
		if !page.PageInfo.HasNextPage || n >= jobPages {
			break
		}
		next, err := c.jobsAfter(ctx, project, p.ID, page.PageInfo.EndCursor)
		if err != nil {
			return nil, err
		}
		page = next
	}
	if len(out) == 0 && p.Status == "FAILED" {
		out = append(out, forge.Check{Name: "pipeline", Status: forge.CheckCompleted, Conclusion: forge.ConclusionFailure,
			Required: pipelinesMustSucceed, Why: p.FailureReason, URL: c.pipelinePage(project, p.ID), Event: p.Source, RunID: gidNumber(p.ID)})
	}
	return forge.Latest(out), nil
}

func (c *Client) pipelinePage(project, pipeline string) string {
	return fmt.Sprintf("%s/%s/-/pipelines/%d", c.base(), project, gidNumber(pipeline))
}

const jobPages = 10

func (c *Client) jobsAfter(ctx context.Context, project, pipeline, after string) (jobPage, error) {
	var out struct {
		Project *struct {
			Pipeline *struct {
				Jobs jobPage `json:"jobs"`
			} `json:"pipeline"`
		} `json:"project"`
	}
	query := `query glJobs($path:ID!,$id:CiPipelineID!,$after:String){project(fullPath:$path){pipeline(id:$id){jobs(first:100,after:$after,retried:false){count pageInfo{hasNextPage endCursor} nodes{` + jobFields + `}}}}}`
	if err := c.graphQL(ctx, query, map[string]any{"path": project, "id": pipeline, "after": after}, &out); err != nil {
		return jobPage{}, err
	}
	if out.Project == nil || out.Project.Pipeline == nil {
		return jobPage{}, &forge.Error{Host: "GitLab", Status: 404, Message: fmt.Sprintf("no pipeline %s in %s", pipeline, project)}
	}
	return out.Project.Pipeline.Jobs, nil
}

const checksBatch = 20

func (c *Client) ChecksOf(ctx context.Context, repo forge.Repo, numbers []int) (map[int]forge.ChecksSummary, error) {
	read, err := c.ChecksListOf(ctx, repo, numbers)
	if err != nil {
		return nil, err
	}
	out := make(map[int]forge.ChecksSummary, len(read))
	for n, cs := range read {
		out[n] = forge.SummariseChecks(cs)
	}
	return out, nil
}

func (c *Client) ChecksListOf(ctx context.Context, repo forge.Repo, numbers []int) (map[int][]forge.Check, error) {
	out := map[int][]forge.Check{}
	for _, batch := range batches(numbers, checksBatch) {
		var res struct {
			Project *struct {
				MustSucceed   *bool `json:"onlyAllowMergeIfPipelineSucceeds"`
				MergeRequests struct {
					Nodes []struct {
						IID          string        `json:"iid"`
						HeadPipeline *pipelineNode `json:"headPipeline"`
					} `json:"nodes"`
				} `json:"mergeRequests"`
			} `json:"project"`
		}
		query := `query glChecks($path:ID!,$iids:[String!]){project(fullPath:$path){onlyAllowMergeIfPipelineSucceeds mergeRequests(iids:$iids){nodes{iid headPipeline{id status source failureReason jobs(first:100,retried:false){count pageInfo{hasNextPage endCursor} nodes{` + jobFields + `}}}}}}}`
		if err := c.graphQL(ctx, query, map[string]any{"path": repo.String(), "iids": iidStrings(batch)}, &res); err != nil {
			return nil, err
		}
		if res.Project == nil {
			return nil, noProject(repo)
		}
		must := res.Project.MustSucceed != nil && *res.Project.MustSucceed
		for _, mr := range res.Project.MergeRequests.Nodes {
			n, err := strconv.Atoi(mr.IID)
			if err != nil {
				return nil, fmt.Errorf("GitLab's merge request iid %q: %w", mr.IID, err)
			}
			cs, err := c.checksOf(ctx, repo.String(), mr.HeadPipeline, must)
			if err != nil {
				return nil, err
			}
			out[n] = cs
		}
	}
	return out, nil
}

func noProject(repo forge.Repo) error {
	return &forge.Error{Host: "GitLab", Status: 404, Message: fmt.Sprintf("no project %s on %s, or the token can't see it", repo, repo.Host)}
}

func iidStrings(ns []int) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = strconv.Itoa(n)
	}
	return out
}

func batches(ns []int, size int) [][]int {
	var out [][]int
	for i := 0; i < len(ns); i += size {
		out = append(out, ns[i:min(i+size, len(ns))])
	}
	return out
}
