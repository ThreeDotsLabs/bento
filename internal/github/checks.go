package github

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

type ChecksSummary struct {
	Known       bool
	Unread      string
	Required    int
	Other       int
	Cancelled   int
	Pending     int
	Unprotected bool
}

func (s ChecksSummary) Blocking() bool {
	if s.Unprotected {
		return s.Other > 0
	}
	return s.Required > 0
}

func (s ChecksSummary) Weak() bool {
	return !s.Blocking() && s.Required+s.Other+s.Cancelled > 0
}

func (s ChecksSummary) Failed() int { return s.Required + s.Other + s.Cancelled }

func CheckOutcome(c Check) string {
	if c.Status != "" && c.Status != "COMPLETED" {
		return "PENDING"
	}
	switch c.Conclusion {
	case "SUCCESS":
		return "SUCCESS"
	case "FAILURE", "ERROR", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE":
		return "FAILURE"
	case "CANCELLED":
		return "CANCELLED"
	case "PENDING", "EXPECTED":
		return "PENDING"
	}
	return ""
}

func SummariseChecks(cs []Check) ChecksSummary {
	s := ChecksSummary{Known: true, Unprotected: true}
	for _, c := range cs {
		if c.Required {
			s.Unprotected = false
			break
		}
	}
	for _, c := range cs {
		switch CheckOutcome(c) {
		case "FAILURE":
			if c.Required {
				s.Required++
			} else {
				s.Other++
			}
		case "CANCELLED":
			if c.Required {
				s.Required++
			} else {
				s.Cancelled++
			}
		case "PENDING":
			s.Pending++
		}
	}
	return s
}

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

func (n contextNode) toCheck() Check {
	if n.Typename == "StatusContext" {
		return Check{Name: n.Context, Status: "COMPLETED", Conclusion: n.State, URL: n.TargetURL, Required: n.IsRequired}
	}
	c := Check{ID: n.ID, Name: n.Name, Status: n.Status, Conclusion: n.Conclusion, URL: n.DetailsURL, Required: n.IsRequired, Started: n.StartedAt, Completed: n.CompletedAt, Seq: n.DatabaseID}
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

func (c *Client) ChecksOf(ctx context.Context, repo Repo, numbers []int) (map[int]ChecksSummary, error) {
	read, err := c.ChecksListOf(ctx, repo, numbers)
	if err != nil {
		return nil, err
	}
	out := make(map[int]ChecksSummary, len(read))
	for n, cs := range read {
		out[n] = SummariseChecks(cs)
	}
	return out, nil
}

func (c *Client) ChecksListOf(ctx context.Context, repo Repo, numbers []int) (map[int][]Check, error) {
	read := map[int][]Check{}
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
		read[n] = Latest(cs)
	}
	return read, nil
}

func Latest(cs []Check) []Check {
	type key struct{ name, workflow, event, app string }
	newest := map[key]int64{}
	for _, c := range cs {
		k := key{c.Name, c.Workflow, c.Event, c.App}
		newest[k] = max(newest[k], c.Seq)
	}
	out := make([]Check, 0, len(cs))
	for _, c := range cs {
		if c.Seq < newest[key{c.Name, c.Workflow, c.Event, c.App}] {
			continue
		}
		out = append(out, c)
	}
	return out
}

func GradeChecks(pr *PR, cs []Check) {
	cs = Latest(cs)
	pr.ChecksSummary = SummariseChecks(cs)
	pr.Failed, pr.FailedWeak = FailedChecks(cs)
}

func FailedChecks(cs []Check) (blocking, weak []string) {
	protected := false
	for _, c := range cs {
		protected = protected || c.Required
	}
	for _, c := range cs {
		if CheckOutcome(c) != "FAILURE" {
			continue
		}
		if c.Required || !protected {
			blocking = append(blocking, c.Name)
		} else {
			weak = append(weak, c.Name)
		}
	}
	return blocking, weak
}

type checksPage struct {
	checks []Check
	more   string
}

func (c *Client) checksPage(ctx context.Context, repo Repo, numbers []int, cursors map[int]string) (map[int]checksPage, error) {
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
