package github

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
	"go.yaml.in/yaml/v3"
)

func (c *Client) RerunFailedJobs(ctx context.Context, repo forge.Repo, runID int64) error {
	return c.actionsPost(ctx, repo, fmt.Sprintf("runs/%d/rerun-failed-jobs", runID), nil)
}

func (c *Client) RerunRun(ctx context.Context, repo forge.Repo, runID int64) error {
	return c.actionsPost(ctx, repo, fmt.Sprintf("runs/%d/rerun", runID), nil)
}

func (c *Client) RerunJob(ctx context.Context, repo forge.Repo, jobID int64) error {
	return c.actionsPost(ctx, repo, fmt.Sprintf("jobs/%d/rerun", jobID), nil)
}

func (c *Client) CancelRun(ctx context.Context, repo forge.Repo, runID int64) error {
	return c.actionsPost(ctx, repo, fmt.Sprintf("runs/%d/cancel", runID), nil)
}

func (c *Client) actionsPost(ctx context.Context, repo forge.Repo, what string, body any) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/actions/%s", repo.Owner, repo.Name, what), body, nil)
	return err
}

func (c *Client) DispatchWorkflows(ctx context.Context, repo forge.Repo, ref string) ([]forge.Workflow, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	var out struct {
		Workflows []struct {
			ID    int64  `json:"id"`
			Name  string `json:"name"`
			Path  string `json:"path"`
			State string `json:"state"`
		} `json:"workflows"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/workflows?per_page=100", repo.Owner, repo.Name), nil, &out); err != nil {
		return nil, err
	}
	var flows []forge.Workflow
	for _, w := range out.Workflows {
		if w.State != "active" || !strings.HasPrefix(w.Path, ".github/workflows/") {
			continue
		}
		text, err := c.FileAt(ctx, repo, w.Path, ref)
		if err != nil {
			continue
		}
		inputs, ok := DispatchInputs(text)
		if !ok {
			continue
		}
		flows = append(flows, forge.Workflow{ID: w.ID, Name: w.Name, Path: w.Path, Inputs: inputs})
	}
	return flows, nil
}

func (c *Client) FileAt(ctx context.Context, repo forge.Repo, path, ref string) (string, error) {
	if err := c.checkRepo(repo); err != nil {
		return "", err
	}
	p := fmt.Sprintf("/repos/%s/%s/contents/%s", repo.Owner, repo.Name, refPath(path))
	if ref != "" {
		p += "?ref=" + url.QueryEscape(ref)
	}
	var out struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if _, err := c.REST(ctx, http.MethodGet, p, nil, &out); err != nil {
		return "", err
	}
	if out.Encoding != "base64" {
		return out.Content, nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("GitHub: %s: %w", path, err)
	}
	return string(b), nil
}

func DispatchInputs(text string) ([]forge.WorkflowInput, bool) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil || len(doc.Content) == 0 {
		return nil, false
	}
	on := mapValue(doc.Content[0], "on")
	if on == nil {
		on = mapValue(doc.Content[0], "true")
	}
	if on == nil {
		return nil, false
	}
	switch on.Kind {
	case yaml.ScalarNode:
		return nil, on.Value == "workflow_dispatch"
	case yaml.SequenceNode:
		for _, n := range on.Content {
			if n.Value == "workflow_dispatch" {
				return nil, true
			}
		}
		return nil, false
	case yaml.MappingNode:
	default:
		return nil, false
	}
	found := false
	var wd *yaml.Node
	for i := 0; i+1 < len(on.Content); i += 2 {
		if on.Content[i].Value == "workflow_dispatch" {
			found, wd = true, on.Content[i+1]
		}
	}
	if !found {
		return nil, false
	}
	ins := mapValue(wd, "inputs")
	if ins == nil || ins.Kind != yaml.MappingNode {
		return nil, true
	}
	var inputs []forge.WorkflowInput
	for i := 0; i+1 < len(ins.Content); i += 2 {
		def := ins.Content[i+1]
		in := forge.WorkflowInput{Name: ins.Content[i].Value, Type: "string"}
		if v := mapValue(def, "description"); v != nil {
			in.Description = v.Value
		}
		if v := mapValue(def, "type"); v != nil && v.Value != "" {
			in.Type = v.Value
		}
		if v := mapValue(def, "required"); v != nil {
			in.Required = v.Value == "true"
		}
		if v := mapValue(def, "default"); v != nil {
			in.Default = v.Value
		}
		if v := mapValue(def, "options"); v != nil {
			for _, o := range v.Content {
				in.Options = append(in.Options, o.Value)
			}
		}
		inputs = append(inputs, in)
	}
	return inputs, true
}

func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func (c *Client) DispatchWorkflow(ctx context.Context, repo forge.Repo, workflow, ref string, inputs map[string]string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	in := map[string]any{"ref": ref}
	if len(inputs) > 0 {
		in["inputs"] = inputs
	}
	return c.actionsPost(ctx, repo, "workflows/"+url.PathEscape(workflow)+"/dispatches", in)
}

type restRun struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Branch     string    `json:"head_branch"`
	Event      string    `json:"event"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	URL        string    `json:"html_url"`
	Created    time.Time `json:"created_at"`
	HeadSHA    string    `json:"head_sha"`
	PRs        []struct {
		Number int `json:"number"`
	} `json:"pull_requests"`
}

func (r restRun) run() forge.Run {
	out := forge.Run{ID: r.ID, Name: r.Name, Branch: r.Branch, Event: r.Event, Status: r.Status, Conclusion: r.Conclusion, URL: r.URL, Created: r.Created, HeadSHA: r.HeadSHA}
	for _, p := range r.PRs {
		out.PRs = append(out.PRs, p.Number)
	}
	return out
}

func (c *Client) RunOf(ctx context.Context, repo forge.Repo, runID int64) (forge.Run, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.Run{}, err
	}
	var out restRun
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/runs/%d", repo.Owner, repo.Name, runID), nil, &out); err != nil {
		return forge.Run{}, err
	}
	return out.run(), nil
}

func (c *Client) JobOf(ctx context.Context, repo forge.Repo, jobID int64) (forge.Job, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.Job{}, err
	}
	var out struct {
		ID         int64  `json:"id"`
		RunID      int64  `json:"run_id"`
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		URL        string `json:"html_url"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/jobs/%d", repo.Owner, repo.Name, jobID), nil, &out); err != nil {
		return forge.Job{}, err
	}
	return forge.Job{ID: out.ID, RunID: out.RunID, Name: out.Name, Status: out.Status, Conclusion: out.Conclusion, URL: out.URL}, nil
}

func (c *Client) DispatchedRun(ctx context.Context, repo forge.Repo, workflow, ref string, after time.Time) (forge.Run, bool, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.Run{}, false, err
	}
	q := url.Values{"event": {"workflow_dispatch"}, "per_page": {"5"}}
	if ref != "" {
		q.Set("branch", ref)
	}
	var out struct {
		Runs []restRun `json:"workflow_runs"`
	}
	p := fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/runs?%s", repo.Owner, repo.Name, url.PathEscape(workflow), q.Encode())
	if _, err := c.REST(ctx, http.MethodGet, p, nil, &out); err != nil {
		return forge.Run{}, false, err
	}
	for _, r := range out.Runs {
		if !r.Created.Before(after) {
			return r.run(), true, nil
		}
	}
	return forge.Run{}, false, nil
}

func (c *Client) WorkflowURL(repo forge.Repo, workflow string) string {
	web := strings.TrimSuffix(c.Web, "/")
	if web == "" {
		web = "https://github.com"
	}
	return fmt.Sprintf("%s/%s/%s/actions/workflows/%s", web, repo.Owner, repo.Name, url.PathEscape(workflow))
}
