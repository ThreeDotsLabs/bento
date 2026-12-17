package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) Issues(ctx context.Context, repo forge.Repo, state forge.IssueState) (forge.IssueList, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.IssueList{}, err
	}
	var out struct {
		Repository *struct {
			Enabled bool `json:"hasIssuesEnabled"`
			Issues  struct {
				Total int `json:"totalCount"`
				Nodes []struct {
					Number      int       `json:"number"`
					Title       string    `json:"title"`
					URL         string    `json:"url"`
					State       string    `json:"state"`
					StateReason string    `json:"stateReason"`
					Created     time.Time `json:"createdAt"`
					Updated     time.Time `json:"updatedAt"`
					Author      *struct {
						Login string `json:"login"`
					} `json:"author"`
					Labels struct {
						Nodes []struct {
							Name  string `json:"name"`
							Color string `json:"color"`
						} `json:"nodes"`
					} `json:"labels"`
					Assignees struct {
						Nodes []struct {
							Login string `json:"login"`
						} `json:"nodes"`
					} `json:"assignees"`
					Milestone *struct {
						Title string `json:"title"`
					} `json:"milestone"`
				} `json:"nodes"`
			} `json:"issues"`
		} `json:"repository"`
	}
	err := c.GraphQL(ctx, `query($owner:String!,$name:String!,$states:[IssueState!]){
  repository(owner:$owner,name:$name){hasIssuesEnabled
    issues(first:100,states:$states,orderBy:{field:UPDATED_AT,direction:DESC}){totalCount
      nodes{number title url state stateReason createdAt updatedAt author{login}
        labels(first:10){nodes{name color}} assignees(first:10){nodes{login}} milestone{title}}}}
}`, map[string]any{"owner": repo.Owner, "name": repo.Name, "states": []string{string(state)}}, &out)
	if err != nil {
		return forge.IssueList{}, err
	}
	if out.Repository == nil {
		return forge.IssueList{}, &forge.Error{Status: 404, Message: "no repository " + repo.String()}
	}
	r := out.Repository
	list := forge.IssueList{Total: r.Issues.Total, Enabled: r.Enabled}
	for _, n := range r.Issues.Nodes {
		s := forge.IssueSummary{Number: n.Number, Title: n.Title, URL: n.URL, State: n.State, StateReason: n.StateReason, Created: n.Created, Updated: n.Updated}
		if n.Author != nil {
			s.Author = n.Author.Login
		}
		for _, l := range n.Labels.Nodes {
			s.Labels = append(s.Labels, forge.Label{Name: l.Name, Color: l.Color})
		}
		for _, a := range n.Assignees.Nodes {
			s.Assignees = append(s.Assignees, a.Login)
		}
		if n.Milestone != nil {
			s.Milestone = n.Milestone.Title
		}
		list.Issues = append(list.Issues, s)
	}
	return list, nil
}

func (c *Client) CreateIssue(ctx context.Context, repo forge.Repo, n forge.NewIssue) (int, string, error) {
	if err := c.checkRepo(repo); err != nil {
		return 0, "", err
	}
	in := map[string]any{"title": n.Title}
	if n.Body != "" {
		in["body"] = n.Body
	}
	if len(n.Labels) > 0 {
		in["labels"] = n.Labels
	}
	if len(n.Assignees) > 0 {
		in["assignees"] = n.Assignees
	}
	if n.Milestone > 0 {
		in["milestone"] = n.Milestone
	}
	var out struct {
		Number int    `json:"number"`
		URL    string `json:"html_url"`
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues", repo.Owner, repo.Name), in, &out)
	return out.Number, out.URL, err
}

func (c *Client) SearchIssues(ctx context.Context, repo forge.Repo, words string, n int) (forge.IssueSearch, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.IssueSearch{}, err
	}
	expr := forge.IssueSearchQuery(words)
	if expr == "" {
		return forge.IssueSearch{}, nil
	}
	q := expr + " repo:" + repo.Owner + "/" + repo.Name + " is:issue is:open in:title"
	var out struct {
		Total int `json:"total_count"`
		Items []struct {
			Number   int       `json:"number"`
			Title    string    `json:"title"`
			URL      string    `json:"html_url"`
			State    string    `json:"state"`
			Comments int       `json:"comments"`
			Created  time.Time `json:"created_at"`
			Updated  time.Time `json:"updated_at"`
			User     *struct {
				Login string `json:"login"`
			} `json:"user"`
		} `json:"items"`
	}
	path := "/search/issues?q=" + url.QueryEscape(q) + "&per_page=" + strconv.Itoa(max(n, 1))
	if _, err := c.REST(ctx, http.MethodGet, path, nil, &out); err != nil {
		return forge.IssueSearch{}, err
	}
	found := forge.IssueSearch{Total: out.Total}
	for _, it := range out.Items {
		if len(found.Issues) == n {
			break
		}
		s := forge.IssueSummary{Number: it.Number, Title: it.Title, URL: it.URL, State: strings.ToUpper(it.State), Comments: it.Comments, Created: it.Created, Updated: it.Updated}
		if it.User != nil {
			s.Author = it.User.Login
		}
		found.Issues = append(found.Issues, s)
	}
	return found, nil
}

func (c *Client) CloseIssue(ctx context.Context, repo forge.Repo, number int, reason forge.CloseReason, duplicateOf int) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	if reason == "" {
		reason = forge.ClosedCompleted
	}
	if reason == forge.ClosedDuplicate && (duplicateOf <= 0 || duplicateOf == number) {
		return fmt.Errorf("a duplicate names another issue of %s", repo)
	}
	var ids struct {
		Repository *struct {
			Issue *struct {
				ID string `json:"id"`
			} `json:"issue"`
			Dup *struct {
				ID string `json:"id"`
			} `json:"dup"`
		} `json:"repository"`
	}
	dup := duplicateOf
	if reason != forge.ClosedDuplicate {
		dup = number
	}
	if err := c.GraphQL(ctx, `query($owner:String!,$name:String!,$number:Int!,$dup:Int!){
  repository(owner:$owner,name:$name){issue(number:$number){id} dup:issue(number:$dup){id}}
}`, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number, "dup": dup}, &ids); err != nil {
		return err
	}
	if ids.Repository == nil || ids.Repository.Issue == nil {
		return &forge.Error{Status: 404, Message: fmt.Sprintf("no issue #%d in %s", number, repo)}
	}
	in := map[string]any{"issueId": ids.Repository.Issue.ID, "stateReason": string(reason)}
	if reason == forge.ClosedDuplicate {
		if ids.Repository.Dup == nil {
			return &forge.Error{Status: 404, Message: fmt.Sprintf("no issue #%d in %s", duplicateOf, repo)}
		}
		in["duplicateIssueId"] = ids.Repository.Dup.ID
	}
	return c.GraphQL(ctx, `mutation($in:CloseIssueInput!){ closeIssue(input:$in){issue{state}} }`, map[string]any{"in": in}, nil)
}

func (c *Client) ReopenIssue(ctx context.Context, repo forge.Repo, number int) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	return c.patchIssue(ctx, repo, number, map[string]any{"state": "open"})
}

func (c *Client) EditIssue(ctx context.Context, repo forge.Repo, number int, title, body *string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	in := map[string]any{}
	if title != nil {
		in["title"] = *title
	}
	if body != nil {
		in["body"] = *body
	}
	if len(in) == 0 {
		return nil
	}
	return c.patchIssue(ctx, repo, number, in)
}

func (c *Client) SetMilestone(ctx context.Context, repo forge.Repo, number, milestone int) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	var m any
	if milestone > 0 {
		m = milestone
	}
	return c.patchIssue(ctx, repo, number, map[string]any{"milestone": m})
}

func (c *Client) patchIssue(ctx context.Context, repo forge.Repo, number int, in map[string]any) error {
	_, err := c.REST(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/%s/issues/%d", repo.Owner, repo.Name, number), in, nil)
	return err
}

func (c *Client) AddLabels(ctx context.Context, repo forge.Repo, number int, labels []string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	if len(labels) == 0 {
		return nil
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/labels", repo.Owner, repo.Name, number), map[string]any{"labels": labels}, nil)
	return err
}

func (c *Client) RemoveLabels(ctx context.Context, repo forge.Repo, number int, labels []string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	for _, l := range labels {
		code, err := c.REST(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/%s/issues/%d/labels/%s", repo.Owner, repo.Name, number, url.PathEscape(l)), nil, nil)
		if err != nil && code != http.StatusNotFound {
			return err
		}
	}
	return nil
}

func (c *Client) AddAssignees(ctx context.Context, repo forge.Repo, number int, logins []string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	if len(logins) == 0 {
		return nil
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/assignees", repo.Owner, repo.Name, number), map[string]any{"assignees": logins}, nil)
	return err
}

func (c *Client) RemoveAssignees(ctx context.Context, repo forge.Repo, number int, logins []string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	if len(logins) == 0 {
		return nil
	}
	_, err := c.REST(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/%s/issues/%d/assignees", repo.Owner, repo.Name, number), map[string]any{"assignees": logins}, nil)
	return err
}

func (c *Client) Labels(ctx context.Context, repo forge.Repo) ([]forge.Label, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	var out []struct {
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/labels?per_page=100", repo.Owner, repo.Name), nil, &out); err != nil {
		return nil, err
	}
	labels := make([]forge.Label, 0, len(out))
	for _, l := range out {
		labels = append(labels, forge.Label{Name: l.Name, Color: l.Color, Description: l.Description})
	}
	return labels, nil
}

func (c *Client) Assignable(ctx context.Context, repo forge.Repo) ([]string, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	var out []struct {
		Login string `json:"login"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/assignees?per_page=100", repo.Owner, repo.Name), nil, &out); err != nil {
		return nil, err
	}
	logins := make([]string, 0, len(out))
	for _, u := range out {
		logins = append(logins, u.Login)
	}
	return logins, nil
}

func (c *Client) Milestones(ctx context.Context, repo forge.Repo) ([]forge.Milestone, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	var out []struct {
		Number int        `json:"number"`
		Title  string     `json:"title"`
		Due    *time.Time `json:"due_on"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/milestones?state=open&per_page=100", repo.Owner, repo.Name), nil, &out); err != nil {
		return nil, err
	}
	ms := make([]forge.Milestone, 0, len(out))
	for _, m := range out {
		x := forge.Milestone{Number: m.Number, Title: m.Title}
		if m.Due != nil {
			x.Due = *m.Due
		}
		ms = append(ms, x)
	}
	return ms, nil
}

func (c *Client) Choices(ctx context.Context, repo forge.Repo) (forge.RepoChoices, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.RepoChoices{}, err
	}
	var ch forge.RepoChoices
	var err error
	if ch.Labels, err = c.Labels(ctx, repo); err != nil {
		return ch, err
	}
	if ch.People, err = c.Assignable(ctx, repo); err != nil {
		return ch, err
	}
	ch.Milestones, err = c.Milestones(ctx, repo)
	return ch, err
}
