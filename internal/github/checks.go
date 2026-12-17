package github

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type contextNode struct {
	Typename    string    `json:"__typename"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Context     string    `json:"context"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	State       string    `json:"state"`
	DetailsURL  string    `json:"detailsUrl"`
	TargetURL   string    `json:"targetUrl"`
	IsRequired  bool      `json:"isRequired"`
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	DatabaseID  int64     `json:"databaseId"`
	CheckSuite  *struct {
		App *struct {
			Slug string `json:"slug"`
		} `json:"app"`
		WorkflowRun *struct {
			DatabaseID int64  `json:"databaseId"`
			Event      string `json:"event"`
			Workflow   struct {
				Name string `json:"name"`
			} `json:"workflow"`
		} `json:"workflowRun"`
	} `json:"checkSuite"`
}

func (n contextNode) toCheck() forge.Check {
	if n.Typename == "StatusContext" {
		return forge.Check{Name: n.Context, Status: "COMPLETED", Conclusion: n.State, URL: n.TargetURL, Required: n.IsRequired}
	}
	c := forge.Check{ID: n.ID, Name: n.Name, Status: n.Status, Conclusion: n.Conclusion, URL: n.DetailsURL, Required: n.IsRequired, Started: n.StartedAt, Completed: n.CompletedAt, Seq: n.DatabaseID}
	if n.CheckSuite != nil && n.CheckSuite.App != nil {
		c.App = n.CheckSuite.App.Slug
	}
	if n.CheckSuite != nil && n.CheckSuite.WorkflowRun != nil {
		c.Workflow, c.Event = n.CheckSuite.WorkflowRun.Workflow.Name, n.CheckSuite.WorkflowRun.Event
		c.RunID, c.JobID = n.CheckSuite.WorkflowRun.DatabaseID, n.DatabaseID
	}
	return c
}

const (
	checksBatch = 20
	checksPages = 10
	contextPage = 100
)

func (c *Client) ChecksOf(ctx context.Context, repo forge.Repo, numbers []int) (map[int]forge.ChecksSummary, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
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
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	read := map[int][]forge.Check{}
	todo := map[int]string{}
	for _, n := range numbers {
		todo[n] = ""
	}
	for page := 0; page < checksPages && len(todo) > 0; page++ {
		next := map[int]string{}
		for _, batch := range batches(sortedKeys(todo), checksBatch) {
			pages, err := c.checksPage(ctx, repo, batch, todo)
			if err != nil {
				return nil, err
			}
			for _, n := range batch {
				p := pages[n]
				read[n] = append(read[n], p.checks...)
				if p.more != "" {
					next[n] = p.more
				}
			}
		}
		todo = next
	}
	for n, cs := range read {
		read[n] = forge.Latest(cs)
	}
	return read, nil
}

type checksPage struct {
	checks []forge.Check
	more   string
}

func (c *Client) checksPage(ctx context.Context, repo forge.Repo, numbers []int, cursors map[int]string) (map[int]checksPage, error) {
	decl := []string{"$owner:String!", "$name:String!"}
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	var body strings.Builder
	for _, n := range numbers {
		after := ""
		if cur := cursors[n]; cur != "" {
			decl = append(decl, fmt.Sprintf("$c%d:String", n))
			vars[fmt.Sprintf("c%d", n)] = cur
			after = fmt.Sprintf(",after:$c%d", n)
		}
		fmt.Fprintf(&body, `p%d:pullRequest(number:%d){statusCheckRollup{contexts(first:%d%s){pageInfo{hasNextPage endCursor}nodes{__typename
      ... on CheckRun{databaseId name status conclusion detailsUrl isRequired(pullRequestNumber:%d) checkSuite{app{slug} workflowRun{event workflow{name}}}}
      ... on StatusContext{context state targetUrl isRequired(pullRequestNumber:%d)}}}}}`, n, n, contextPage, after, n, n)
	}
	query := "query(" + strings.Join(decl, ",") + "){repository(owner:$owner,name:$name){" + body.String() + "}}"
	var out struct {
		Repository map[string]*struct {
			Rollup *struct {
				Contexts struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []contextNode `json:"nodes"`
				} `json:"contexts"`
			} `json:"statusCheckRollup"`
		} `json:"repository"`
	}
	if err := c.GraphQL(ctx, query, vars, &out); err != nil {
		return nil, err
	}
	pages := make(map[int]checksPage, len(numbers))
	for _, n := range numbers {
		node := out.Repository[fmt.Sprintf("p%d", n)]
		if node == nil || node.Rollup == nil {
			pages[n] = checksPage{}
			continue
		}
		var p checksPage
		for _, cn := range node.Rollup.Contexts.Nodes {
			p.checks = append(p.checks, cn.toCheck())
		}
		if node.Rollup.Contexts.PageInfo.HasNextPage {
			p.more = node.Rollup.Contexts.PageInfo.EndCursor
		}
		pages[n] = p
	}
	return pages, nil
}

func sortedKeys(m map[int]string) []int {
	out := make([]int, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func batches(ns []int, size int) [][]int {
	var out [][]int
	for i := 0; i < len(ns); i += size {
		end := min(i+size, len(ns))
		out = append(out, ns[i:end])
	}
	return out
}
