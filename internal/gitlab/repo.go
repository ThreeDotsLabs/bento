package gitlab

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) Repository(ctx context.Context, repo forge.Repo) (forge.RepoFacts, error) {
	p, err := c.project(ctx, repo.String())
	if err != nil {
		return forge.RepoFacts{}, err
	}
	methods, _, err := methodsOf(p.MergeMethod, p.SquashOption)
	if err != nil {
		return forge.RepoFacts{}, err
	}
	var out struct {
		CurrentUser *user `json:"currentUser"`
		Project     *struct {
			Permissions struct {
				PushCode     bool `json:"pushCode"`
				AdminProject bool `json:"adminProject"`
			} `json:"userPermissions"`
		} `json:"project"`
	}
	if err := c.graphQL(ctx, `query glPermissions($path:ID!){currentUser{username} project(fullPath:$path){userPermissions{pushCode adminProject}}}`, map[string]any{"path": repo.String()}, &out); err != nil {
		return forge.RepoFacts{}, err
	}
	if out.Project == nil {
		return forge.RepoFacts{}, noProject(repo)
	}
	name := cmp.Or(p.PathWithNamespace, repo.String())
	f := forge.RepoFacts{ID: name, Name: name, Owner: cmp.Or(p.Namespace.FullPath, namespaceOf(name)), Viewer: out.CurrentUser.name(),
		CanPush: out.Project.Permissions.PushCode, CanAdmin: out.Project.Permissions.AdminProject,
		AutoMerge: true, Methods: methods, DefaultBranch: p.DefaultBranch, Archived: p.Archived,
		Role: p.role(), IssuesOff: p.IssuesEnabled != nil && !*p.IssuesEnabled}
	if p.ForkedFrom != nil {
		f.IsFork, f.Parent = true, p.ForkedFrom.PathWithNamespace
	}
	return f, nil
}

func (c *Client) Rules(ctx context.Context, repo forge.Repo, branch string, _ bool) (forge.BranchRules, error) {
	p, err := c.project(ctx, repo.String())
	if err != nil {
		return forge.BranchRules{}, err
	}
	var r forge.BranchRules
	r.Queue = p.MergeTrains
	var protected []struct {
		Name       string `json:"name"`
		CodeOwners bool   `json:"code_owner_approval_required"`
	}
	status, err := c.rest(ctx, http.MethodGet, projectPath(repo.String())+"/protected_branches?per_page=100", nil, &protected)
	if err != nil && status != http.StatusForbidden {
		return forge.BranchRules{}, err
	}
	isProtected := false
	for _, b := range protected {
		if branchMatches(b.Name, branch) {
			isProtected = true
			if b.CodeOwners {
				r.Required = append(r.Required, "code owners' approval")
			}
		}
	}
	var rules []struct {
		Name              string `json:"name"`
		RuleType          string `json:"rule_type"`
		ApprovalsRequired int    `json:"approvals_required"`
		AllProtected      bool   `json:"applies_to_all_protected_branches"`
		Branches          []struct {
			Name string `json:"name"`
		} `json:"protected_branches"`
	}
	status, err = c.rest(ctx, http.MethodGet, projectPath(repo.String())+"/approval_rules?per_page=100", nil, &rules)
	if err != nil && status != http.StatusForbidden && status != http.StatusNotFound {
		return forge.BranchRules{}, err
	}
	for _, rule := range rules {
		if rule.ApprovalsRequired == 0 || !ruleApplies(rule.AllProtected, isProtected, branch, rule.Branches) {
			continue
		}
		if rule.RuleType == "any_approver" {
			r.Required = append(r.Required, approvals(rule.ApprovalsRequired))
			continue
		}
		r.Required = append(r.Required, fmt.Sprintf("%s from %s", approvals(rule.ApprovalsRequired), rule.Name))
	}
	if p.PipelinesMustSucceed {
		r.Required = append(r.Required, "a passing pipeline")
	}
	if p.DiscussionsMustResolve {
		r.Required = append(r.Required, "every thread resolved")
	}
	return r, nil
}

func ruleApplies(allProtected, isProtected bool, branch string, names []struct {
	Name string `json:"name"`
}) bool {
	if allProtected {
		return isProtected
	}
	if len(names) == 0 {
		return true
	}
	for _, b := range names {
		if branchMatches(b.Name, branch) {
			return true
		}
	}
	return false
}

func branchMatches(pattern, branch string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == branch
	}
	re := "^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + "$"
	ok, _ := regexp.MatchString(re, branch)
	return ok
}

func approvals(n int) string {
	if n == 1 {
		return "1 approval"
	}
	return fmt.Sprintf("%d approvals", n)
}

func (c *Client) Private(ctx context.Context, fullName string) (bool, error) {
	p, err := c.project(ctx, fullName)
	if err != nil {
		return false, err
	}
	switch p.Visibility {
	case "public":
		return false, nil
	case "private", "internal":
		return true, nil
	}
	return true, nil
}

func (c *Client) PrivateRepos(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for _, visibility := range []string{"private", "internal"} {
		for page := 1; page <= restPages; page++ {
			var got []struct {
				PathWithNamespace string `json:"path_with_namespace"`
			}
			q := url.Values{"membership": {"true"}, "simple": {"true"}, "visibility": {visibility}, "per_page": {"100"}, "page": {fmt.Sprint(page)}}
			if _, err := c.rest(ctx, http.MethodGet, "/projects?"+q.Encode(), nil, &got); err != nil {
				return nil, err
			}
			for _, p := range got {
				out[namespaceOf(p.PathWithNamespace)]++
			}
			if len(got) < 100 {
				break
			}
		}
	}
	return out, nil
}

func (c *Client) RepoID(ctx context.Context, repo forge.Repo) (int64, error) {
	p, err := c.project(ctx, repo.String())
	if err != nil {
		return 0, err
	}
	if p.ID == 0 {
		return 0, &forge.Error{Host: "GitLab", Message: "no id for " + repo.String()}
	}
	return p.ID, nil
}

func (c *Client) File(ctx context.Context, repo forge.Repo, path, ref string) (string, bool, error) {
	p := fmt.Sprintf("%s/repository/files/%s/raw", projectPath(repo.String()), url.PathEscape(strings.TrimPrefix(path, "/")))
	if ref != "" {
		p += "?ref=" + url.QueryEscape(ref)
	}
	status, raw, err := c.restRaw(ctx, p)
	if status == http.StatusNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(raw), true, nil
}
