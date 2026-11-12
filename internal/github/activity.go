package github

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Activity struct {
	Items             []ActivityItem
	Approvals, Needed int
}

type ActivityItem struct {
	ID       string
	Review   bool
	State    string
	Author   string
	Bot      bool
	At       time.Time
	Body     string
	Path     string
	Line     int
	Comments int
	ThreadID string
}

const activityBatch = 10

type actor struct {
	Typename string `json:"__typename"`
	Login    string `json:"login"`
}

func (c *Client) ActivityOf(ctx context.Context, repo Repo, numbers []int) (map[int]Activity, error) {
	out := map[int]Activity{}
	for _, batch := range batches(numbers, activityBatch) {
		if err := c.activityPage(ctx, repo, batch, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *Client) activityPage(ctx context.Context, repo Repo, numbers []int, into map[int]Activity) error {
	var body strings.Builder
	for _, n := range numbers {
		fmt.Fprintf(&body, `p%d:pullRequest(number:%d){
  baseRef{branchProtectionRule{requiredApprovingReviewCount}}
  latestOpinionatedReviews(first:50){nodes{state}}
  comments(last:30){nodes{id createdAt body author{__typename login}}}
  reviews(last:30){nodes{id state submittedAt body author{__typename login} comments{totalCount}}}
  reviewThreads(last:50){nodes{id path line comments(last:20){nodes{createdAt body pullRequestReview{id}}}}}}
`, n, n)
	}
	query := "query($owner:String!,$name:String!){repository(owner:$owner,name:$name){" + body.String() + "}}"
	type node struct {
		BaseRef *struct {
			Rule *struct {
				Count *int `json:"requiredApprovingReviewCount"`
			} `json:"branchProtectionRule"`
		} `json:"baseRef"`
		Opinions struct {
			Nodes []struct {
				State string `json:"state"`
			} `json:"nodes"`
		} `json:"latestOpinionatedReviews"`
		Comments struct {
			Nodes []struct {
				ID        string    `json:"id"`
				CreatedAt time.Time `json:"createdAt"`
				Body      string    `json:"body"`
				Author    *actor    `json:"author"`
			} `json:"nodes"`
		} `json:"comments"`
		Reviews struct {
			Nodes []struct {
				ID          string     `json:"id"`
				State       string     `json:"state"`
				SubmittedAt *time.Time `json:"submittedAt"`
				Body        string     `json:"body"`
				Author      *actor     `json:"author"`
				Comments    struct {
					TotalCount int `json:"totalCount"`
				} `json:"comments"`
			} `json:"nodes"`
		} `json:"reviews"`
		Threads struct {
			Nodes []struct {
				ID       string `json:"id"`
				Path     string `json:"path"`
				Line     *int   `json:"line"`
				Comments struct {
					Nodes []struct {
						CreatedAt time.Time `json:"createdAt"`
						Body      string    `json:"body"`
						Review    *struct {
							ID string `json:"id"`
						} `json:"pullRequestReview"`
					} `json:"nodes"`
				} `json:"comments"`
			} `json:"nodes"`
		} `json:"reviewThreads"`
	}
	var out struct {
		Repository map[string]*node `json:"repository"`
	}
	if err := c.GraphQL(ctx, query, map[string]any{"owner": repo.Owner, "name": repo.Name}, &out); err != nil {
		return err
	}
	for _, n := range numbers {
		pr := out.Repository[fmt.Sprintf("p%d", n)]
		if pr == nil {
			continue
		}
		a := Activity{Needed: -1}
		if pr.BaseRef != nil && pr.BaseRef.Rule != nil && pr.BaseRef.Rule.Count != nil {
			a.Needed = *pr.BaseRef.Rule.Count
		}
		for _, o := range pr.Opinions.Nodes {
			if o.State == "APPROVED" {
				a.Approvals++
			}
		}
		for _, cm := range pr.Comments.Nodes {
			it := ActivityItem{ID: cm.ID, At: cm.CreatedAt, Body: cm.Body}
			it.Author, it.Bot = who(cm.Author)
			a.Items = append(a.Items, it)
		}
		type first struct {
			at             time.Time
			body, path, id string
			line           int
		}
		firsts := map[string]first{}
		for _, th := range pr.Threads.Nodes {
			for _, cm := range th.Comments.Nodes {
				if cm.Review == nil {
					continue
				}
				if f, ok := firsts[cm.Review.ID]; ok && !cm.CreatedAt.Before(f.at) {
					continue
				}
				f := first{at: cm.CreatedAt, body: cm.Body, path: th.Path, id: th.ID}
				if th.Line != nil {
					f.line = *th.Line
				}
				firsts[cm.Review.ID] = f
			}
		}
		for _, rv := range pr.Reviews.Nodes {
			if rv.SubmittedAt == nil || rv.State == "PENDING" {
				continue
			}
			it := ActivityItem{ID: rv.ID, Review: true, State: rv.State, At: *rv.SubmittedAt, Body: rv.Body, Comments: rv.Comments.TotalCount}
			it.Author, it.Bot = who(rv.Author)
			if f, ok := firsts[rv.ID]; ok {
				it.ThreadID = f.id
				if strings.TrimSpace(it.Body) == "" {
					it.Body, it.Path, it.Line = f.body, f.path, f.line
				}
			}
			a.Items = append(a.Items, it)
		}
		sort.SliceStable(a.Items, func(i, j int) bool { return a.Items[i].At.Before(a.Items[j].At) })
		into[n] = a
	}
	return nil
}

func who(a *actor) (login string, bot bool) {
	if a == nil {
		return "ghost", false
	}
	return a.Login, a.Typename == "Bot"
}

type Outcome struct {
	Number   int
	Title    string
	State    string
	BaseRef  string
	MergedBy string
	MergedAt time.Time
	ClosedBy string
	MergeOID string
	Checks   []Check
}

func (o Outcome) Failed() (names []string, pending bool) {
	return failedOf(o.Checks)
}

func failedOf(checks []Check) (names []string, pending bool) {
	for _, c := range checks {
		switch CheckOutcome(c) {
		case "FAILURE":
			names = append(names, c.Name)
		case "PENDING":
			pending = true
		}
	}
	return names, pending
}

func (c *Client) OutcomesOf(ctx context.Context, repo Repo, numbers []int) (map[int]Outcome, error) {
	res := map[int]Outcome{}
	for _, batch := range batches(numbers, checksBatch) {
		var body strings.Builder
		for _, n := range batch {
			fmt.Fprintf(&body, `p%d:pullRequest(number:%d){number title state baseRefName mergedAt mergedBy{login}
  timelineItems(last:1,itemTypes:[CLOSED_EVENT]){nodes{... on ClosedEvent{actor{login}}}}
  mergeCommit{oid statusCheckRollup{contexts(first:%d){nodes{__typename
    ... on CheckRun{name status conclusion detailsUrl}
    ... on StatusContext{context state targetUrl}}}}}}
`, n, n, contextPage)
		}
		query := "query($owner:String!,$name:String!){repository(owner:$owner,name:$name){" + body.String() + "}}"
		var out struct {
			Repository map[string]*struct {
				Number   int        `json:"number"`
				Title    string     `json:"title"`
				State    string     `json:"state"`
				BaseRef  string     `json:"baseRefName"`
				MergedAt *time.Time `json:"mergedAt"`
				MergedBy *actor     `json:"mergedBy"`
				Timeline struct {
					Nodes []struct {
						Actor *actor `json:"actor"`
					} `json:"nodes"`
				} `json:"timelineItems"`
				MergeCommit *struct {
					OID    string `json:"oid"`
					Rollup *struct {
						Contexts struct {
							Nodes []contextNode `json:"nodes"`
						} `json:"contexts"`
					} `json:"statusCheckRollup"`
				} `json:"mergeCommit"`
			} `json:"repository"`
		}
		if err := c.GraphQL(ctx, query, map[string]any{"owner": repo.Owner, "name": repo.Name}, &out); err != nil {
			return nil, err
		}
		for _, n := range batch {
			pr := out.Repository[fmt.Sprintf("p%d", n)]
			if pr == nil {
				continue
			}
			o := Outcome{Number: n, Title: pr.Title, State: pr.State, BaseRef: pr.BaseRef}
			if pr.MergedAt != nil {
				o.MergedAt = *pr.MergedAt
			}
			if pr.MergedBy != nil {
				o.MergedBy = pr.MergedBy.Login
			}
			if len(pr.Timeline.Nodes) > 0 && pr.Timeline.Nodes[0].Actor != nil {
				o.ClosedBy = pr.Timeline.Nodes[0].Actor.Login
			}
			if mc := pr.MergeCommit; mc != nil {
				o.MergeOID = mc.OID
				if mc.Rollup != nil {
					for _, cn := range mc.Rollup.Contexts.Nodes {
						o.Checks = append(o.Checks, cn.toCheck())
					}
				}
			}
			res[n] = o
		}
	}
	return res, nil
}
