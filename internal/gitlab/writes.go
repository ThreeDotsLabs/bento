package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) ClosePR(ctx context.Context, pr string) error {
	return c.mrState(ctx, pr, "close")
}

func (c *Client) ReopenPR(ctx context.Context, pr string) error {
	return c.mrState(ctx, pr, "reopen")
}

func (c *Client) mrState(ctx context.Context, pr, event string) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	_, err = c.rest(ctx, http.MethodPut, mrPath(project, iid), map[string]any{"state_event": event}, nil)
	return err
}

func (c *Client) EditPR(ctx context.Context, pr string, e forge.PREdit) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	in := map[string]any{}
	if e.Title != nil {
		in["title"] = *e.Title
	}
	if e.Body != nil {
		in["description"] = *e.Body
	}
	if e.Base != nil {
		in["target_branch"] = *e.Base
	}
	if len(in) == 0 {
		return nil
	}
	_, err = c.rest(ctx, http.MethodPut, mrPath(project, iid), in, nil)
	return err
}

func (c *Client) Compare(ctx context.Context, repo forge.Repo, base, head string) (forge.Comparison, error) {
	count := func(from, to string) (int, error) {
		var out struct {
			Commits []struct {
				ID string `json:"id"`
			} `json:"commits"`
		}
		p := fmt.Sprintf("%s/repository/compare?from=%s&to=%s", projectPath(repo.String()), url.QueryEscape(from), url.QueryEscape(to))
		_, err := c.rest(ctx, http.MethodGet, p, nil, &out)
		return len(out.Commits), err
	}
	ahead, err := count(base, head)
	if err != nil {
		return forge.Comparison{}, err
	}
	behind, err := count(head, base)
	return forge.Comparison{Ahead: ahead, Behind: behind}, err
}

type issueREST struct {
	IID       int        `json:"iid"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	WebURL    string     `json:"web_url"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	Labels    []string   `json:"labels"`
	Author    *restUser  `json:"author"`
	Assignees []restUser `json:"assignees"`
	Milestone *struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	} `json:"milestone"`
}

func issueState(s string) string {
	if s == "closed" {
		return forge.StateClosed
	}
	return forge.StateOpen
}

func (c *Client) Issues(ctx context.Context, repo forge.Repo, state forge.IssueState) (forge.IssueList, error) {
	project := repo.String()
	var p struct {
		IssuesEnabled *bool `json:"issues_enabled"`
	}
	if _, err := c.rest(ctx, http.MethodGet, projectPath(project), nil, &p); err != nil {
		return forge.IssueList{}, err
	}
	list := forge.IssueList{Enabled: p.IssuesEnabled == nil || *p.IssuesEnabled}
	if !list.Enabled {
		return list, nil
	}
	s := "opened"
	if state == forge.IssuesClosed {
		s = "closed"
	}
	var out []issueREST
	if _, err := c.rest(ctx, http.MethodGet, projectPath(project)+"/issues?state="+s+"&order_by=updated_at&sort=desc&per_page=100&with_labels_details=false", nil, &out); err != nil {
		return forge.IssueList{}, err
	}
	colors, err := c.labelColors(ctx, project)
	if err != nil {
		return forge.IssueList{}, err
	}
	for _, is := range out {
		sum := forge.IssueSummary{Number: is.IID, Title: is.Title, URL: is.WebURL, State: issueState(is.State), Created: is.CreatedAt, Updated: is.UpdatedAt}
		sum.Author = is.Author.name()
		for _, l := range is.Labels {
			sum.Labels = append(sum.Labels, forge.Label{Name: l, Color: colors[l]})
		}
		for _, a := range is.Assignees {
			sum.Assignees = append(sum.Assignees, a.Username)
		}
		if is.Milestone != nil {
			sum.Milestone = is.Milestone.Title
		}
		list.Issues = append(list.Issues, sum)
	}
	list.Total = len(list.Issues)
	return list, nil
}

func (c *Client) labelColors(ctx context.Context, project string) (map[string]string, error) {
	ls, err := c.labels(ctx, project)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, l := range ls {
		out[l.Name] = l.Color
	}
	return out, nil
}

func (c *Client) labels(ctx context.Context, project string) ([]forge.Label, error) {
	var out []struct {
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	if _, err := c.rest(ctx, http.MethodGet, projectPath(project)+"/labels?per_page=100", nil, &out); err != nil {
		return nil, err
	}
	ls := make([]forge.Label, 0, len(out))
	for _, l := range out {
		ls = append(ls, forge.Label{Name: l.Name, Color: strings.TrimPrefix(l.Color, "#"), Description: l.Description})
	}
	return ls, nil
}

func (c *Client) userIDs(ctx context.Context, logins []string) ([]int64, error) {
	var ids []int64
	for _, l := range logins {
		var out []restUser
		if _, err := c.rest(ctx, http.MethodGet, "/users?username="+url.QueryEscape(strings.TrimPrefix(l, "@")), nil, &out); err != nil {
			return nil, err
		}
		if len(out) == 0 {
			return nil, &forge.Error{Host: "GitLab", Message: "GitLab has no user " + l}
		}
		ids = append(ids, out[0].ID)
	}
	return ids, nil
}

func (c *Client) CreateIssue(ctx context.Context, repo forge.Repo, n forge.NewIssue) (int, string, error) {
	in := map[string]any{"title": n.Title}
	if n.Body != "" {
		in["description"] = n.Body
	}
	if len(n.Labels) > 0 {
		in["labels"] = strings.Join(n.Labels, ",")
	}
	if len(n.Assignees) > 0 {
		ids, err := c.userIDs(ctx, n.Assignees)
		if err != nil {
			return 0, "", err
		}
		in["assignee_ids"] = ids
	}
	if n.Milestone > 0 {
		in["milestone_id"] = n.Milestone
	}
	var out issueREST
	if _, err := c.rest(ctx, http.MethodPost, projectPath(repo.String())+"/issues", in, &out); err != nil {
		return 0, "", err
	}
	return out.IID, out.WebURL, nil
}

func issuePath(repo forge.Repo, number int) string {
	return fmt.Sprintf("%s/issues/%d", projectPath(repo.String()), number)
}

func (c *Client) putIssue(ctx context.Context, repo forge.Repo, number int, in map[string]any) error {
	_, err := c.rest(ctx, http.MethodPut, issuePath(repo, number), in, nil)
	return err
}

func (c *Client) CloseIssue(ctx context.Context, repo forge.Repo, number int, reason forge.CloseReason, duplicateOf int) error {
	if reason == forge.ClosedDuplicate && duplicateOf > 0 {
		_, err := c.rest(ctx, http.MethodPost, issuePath(repo, number)+"/notes", map[string]any{"body": fmt.Sprintf("/duplicate #%d", duplicateOf)}, nil)
		return err
	}
	return c.putIssue(ctx, repo, number, map[string]any{"state_event": "close"})
}

func (c *Client) ReopenIssue(ctx context.Context, repo forge.Repo, number int) error {
	return c.putIssue(ctx, repo, number, map[string]any{"state_event": "reopen"})
}

func (c *Client) EditIssue(ctx context.Context, repo forge.Repo, number int, title, body *string) error {
	in := map[string]any{}
	if title != nil {
		in["title"] = *title
	}
	if body != nil {
		in["description"] = *body
	}
	if len(in) == 0 {
		return nil
	}
	return c.putIssue(ctx, repo, number, in)
}

func (c *Client) SetMilestone(ctx context.Context, repo forge.Repo, number, milestone int) error {
	return c.putIssue(ctx, repo, number, map[string]any{"milestone_id": milestone})
}

func (c *Client) AddLabels(ctx context.Context, repo forge.Repo, number int, labels []string) error {
	return c.putIssue(ctx, repo, number, map[string]any{"add_labels": strings.Join(labels, ",")})
}

func (c *Client) RemoveLabels(ctx context.Context, repo forge.Repo, number int, labels []string) error {
	return c.putIssue(ctx, repo, number, map[string]any{"remove_labels": strings.Join(labels, ",")})
}

func (c *Client) AddAssignees(ctx context.Context, repo forge.Repo, number int, logins []string) error {
	return c.changeAssignees(ctx, repo, number, logins, true)
}

func (c *Client) RemoveAssignees(ctx context.Context, repo forge.Repo, number int, logins []string) error {
	return c.changeAssignees(ctx, repo, number, logins, false)
}

func (c *Client) changeAssignees(ctx context.Context, repo forge.Repo, number int, logins []string, add bool) error {
	var is issueREST
	if _, err := c.rest(ctx, http.MethodGet, issuePath(repo, number), nil, &is); err != nil {
		return err
	}
	named := map[string]bool{}
	for _, l := range logins {
		named[strings.ToLower(strings.TrimPrefix(l, "@"))] = true
	}
	ids := []int64{}
	for _, a := range is.Assignees {
		if add || !named[strings.ToLower(a.Username)] {
			ids = append(ids, a.ID)
		}
		delete(named, strings.ToLower(a.Username))
	}
	if add && len(named) > 0 {
		var more []string
		for l := range named {
			more = append(more, l)
		}
		sort.Strings(more)
		extra, err := c.userIDs(ctx, more)
		if err != nil {
			return err
		}
		ids = append(ids, extra...)
	}
	return c.putIssue(ctx, repo, number, map[string]any{"assignee_ids": ids})
}

func (c *Client) Choices(ctx context.Context, repo forge.Repo) (forge.RepoChoices, error) {
	project := repo.String()
	var ch forge.RepoChoices
	var err error
	if ch.Labels, err = c.labels(ctx, project); err != nil {
		return ch, err
	}
	var members []struct {
		Username string `json:"username"`
		State    string `json:"state"`
		Access   int    `json:"access_level"`
	}
	if _, err := c.rest(ctx, http.MethodGet, projectPath(project)+"/members/all?per_page=100", nil, &members); err != nil {
		return ch, err
	}
	for _, m := range members {
		if m.State != "blocked" && m.Access >= 20 {
			ch.People = append(ch.People, m.Username)
		}
	}
	var ms []struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
		Due   string `json:"due_date"`
	}
	if _, err := c.rest(ctx, http.MethodGet, projectPath(project)+"/milestones?state=active&per_page=100", nil, &ms); err != nil {
		return ch, err
	}
	for _, m := range ms {
		x := forge.Milestone{Number: m.ID, Title: m.Title}
		if d, err := time.Parse("2006-01-02", m.Due); err == nil {
			x.Due = d
		}
		ch.Milestones = append(ch.Milestones, x)
	}
	return ch, nil
}

func (c *Client) RerunFailedJobs(ctx context.Context, repo forge.Repo, runID int64) error {
	_, err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/pipelines/%d/retry", projectPath(repo.String()), runID), nil, nil)
	return err
}

func (c *Client) RerunRun(ctx context.Context, repo forge.Repo, runID int64) error {
	run, err := c.RunOf(ctx, repo, runID)
	if err != nil {
		return err
	}
	return c.DispatchWorkflow(ctx, repo, pipelineWorkflow, run.Branch, nil)
}

func (c *Client) RerunJob(ctx context.Context, repo forge.Repo, jobID int64) error {
	_, err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/jobs/%d/retry", projectPath(repo.String()), jobID), nil, nil)
	return err
}

func (c *Client) CancelRun(ctx context.Context, repo forge.Repo, runID int64) error {
	_, err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/pipelines/%d/cancel", projectPath(repo.String()), runID), nil, nil)
	return err
}

const pipelineWorkflow = "pipeline"

func (c *Client) DispatchWorkflows(ctx context.Context, repo forge.Repo, ref string) ([]forge.Workflow, error) {
	_, ok, err := c.File(ctx, repo, ".gitlab-ci.yml", ref)
	if err != nil || !ok {
		return nil, err
	}
	return []forge.Workflow{{Name: pipelineWorkflow, Path: ".gitlab-ci.yml"}}, nil
}

func (c *Client) DispatchWorkflow(ctx context.Context, repo forge.Repo, _, ref string, inputs map[string]string) error {
	in := map[string]any{"ref": ref}
	if len(inputs) > 0 {
		keys := make([]string, 0, len(inputs))
		for k := range inputs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var vars []map[string]string
		for _, k := range keys {
			vars = append(vars, map[string]string{"key": k, "value": inputs[k]})
		}
		in["variables"] = vars
	}
	_, err := c.rest(ctx, http.MethodPost, projectPath(repo.String())+"/pipeline", in, nil)
	return err
}

type pipelineREST struct {
	ID        int64     `json:"id"`
	Ref       string    `json:"ref"`
	Source    string    `json:"source"`
	Status    string    `json:"status"`
	WebURL    string    `json:"web_url"`
	CreatedAt time.Time `json:"created_at"`
	SHA       string    `json:"sha"`
}

func runStatus(s string) (status, conclusion string) {
	switch s {
	case "created", "waiting_for_resource", "preparing", "pending", "scheduled", "waiting_for_callback":
		return "queued", ""
	case "running":
		return "in_progress", ""
	case "success":
		return "completed", "success"
	case "failed":
		return "completed", "failure"
	case "canceled", "canceling":
		return "completed", "cancelled"
	case "skipped":
		return "completed", "skipped"
	case "manual":
		return "completed", "action_required"
	}
	return "completed", s
}

func (p pipelineREST) run() forge.Run {
	r := forge.Run{ID: p.ID, Name: pipelineWorkflow, Branch: p.Ref, Event: p.Source, URL: p.WebURL, Created: p.CreatedAt, HeadSHA: p.SHA}
	r.Status, r.Conclusion = runStatus(p.Status)
	return r
}

func (c *Client) RunOf(ctx context.Context, repo forge.Repo, runID int64) (forge.Run, error) {
	var p pipelineREST
	if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/pipelines/%d", projectPath(repo.String()), runID), nil, &p); err != nil {
		return forge.Run{}, err
	}
	return p.run(), nil
}

func (c *Client) JobOf(ctx context.Context, repo forge.Repo, jobID int64) (forge.Job, error) {
	var j struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Status   string `json:"status"`
		WebURL   string `json:"web_url"`
		Pipeline struct {
			ID int64 `json:"id"`
		} `json:"pipeline"`
	}
	if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/jobs/%d", projectPath(repo.String()), jobID), nil, &j); err != nil {
		return forge.Job{}, err
	}
	job := forge.Job{ID: j.ID, RunID: j.Pipeline.ID, Name: j.Name, URL: j.WebURL}
	job.Status, job.Conclusion = runStatus(j.Status)
	return job, nil
}

func (c *Client) DispatchedRun(ctx context.Context, repo forge.Repo, _, ref string, after time.Time) (forge.Run, bool, error) {
	var ps []pipelineREST
	p := fmt.Sprintf("%s/pipelines?ref=%s&source=api&order_by=id&sort=desc&per_page=5", projectPath(repo.String()), url.QueryEscape(ref))
	if _, err := c.rest(ctx, http.MethodGet, p, nil, &ps); err != nil {
		return forge.Run{}, false, err
	}
	for _, x := range ps {
		if !x.CreatedAt.Before(after) {
			return x.run(), true, nil
		}
	}
	return forge.Run{}, false, nil
}

func (c *Client) WorkflowURL(repo forge.Repo, _ string) string {
	return c.base() + "/" + repo.String() + "/-/pipelines"
}

func (p projectREST) role() string {
	level := 0
	if p.Permissions.Project != nil {
		level = p.Permissions.Project.Level
	}
	if p.Permissions.Group != nil {
		level = max(level, p.Permissions.Group.Level)
	}
	switch {
	case level >= 50:
		return "Owner"
	case level >= 40:
		return "Maintainer"
	case level >= 30:
		return "Developer"
	case level >= 20:
		return "Reporter"
	case level >= 15:
		return "Planner"
	case level >= 10:
		return "Guest"
	}
	return ""
}

func (c *Client) TokenScopes(ctx context.Context) ([]string, bool, error) {
	var pat struct {
		Scopes []string `json:"scopes"`
	}
	if _, err := c.rest(ctx, http.MethodGet, "/personal_access_tokens/self", nil, &pat); err == nil && pat.Scopes != nil {
		return pat.Scopes, true, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/oauth/token/info", nil)
	if err != nil {
		return nil, false, err
	}
	_, raw, err := c.send(req)
	if err != nil {
		return nil, false, nil
	}
	var oauth struct {
		Scope  []string `json:"scope"`
		Scopes []string `json:"scopes"`
	}
	if json.Unmarshal(raw, &oauth) != nil {
		return nil, false, nil
	}
	scopes := oauth.Scopes
	if scopes == nil {
		scopes = oauth.Scope
	}
	return scopes, scopes != nil, nil
}

func (c *Client) SearchIssues(ctx context.Context, repo forge.Repo, words string, n int) (forge.IssueSearch, error) {
	return forge.IssueSearch{}, forge.ErrUnsupported
}
