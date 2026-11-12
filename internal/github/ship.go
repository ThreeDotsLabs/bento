package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

type RepoFacts struct {
	ID            string
	Name          string
	Owner         string
	IsFork        bool
	Parent        string
	Viewer        string
	CanPush       bool
	CanAdmin      bool
	AutoMerge     bool
	Methods       []string
	DefaultBranch string
}

func Permission(p string) (push, admin bool) {
	switch p {
	case "ADMIN":
		return true, true
	case "MAINTAIN", "WRITE":
		return true, false
	}
	return false, false
}

func (c *Client) Repository(ctx context.Context, repo Repo) (RepoFacts, error) {
	var out struct {
		Repository struct {
			ID         string `json:"id"`
			Name       string `json:"nameWithOwner"`
			IsFork     bool   `json:"isFork"`
			Permission string `json:"viewerPermission"`
			AutoMerge  bool   `json:"autoMergeAllowed"`
			Merge      bool   `json:"mergeCommitAllowed"`
			Squash     bool   `json:"squashMergeAllowed"`
			Rebase     bool   `json:"rebaseMergeAllowed"`
			Owner      struct {
				Login string `json:"login"`
			} `json:"owner"`
			Parent *struct {
				Name string `json:"nameWithOwner"`
			} `json:"parent"`
			Default *struct {
				Name string `json:"name"`
			} `json:"defaultBranchRef"`
		} `json:"repository"`
		Viewer struct {
			Login string `json:"login"`
		} `json:"viewer"`
	}
	err := c.GraphQL(ctx, `query($owner:String!,$name:String!){
  repository(owner:$owner,name:$name){id nameWithOwner isFork viewerPermission autoMergeAllowed mergeCommitAllowed squashMergeAllowed rebaseMergeAllowed owner{login} parent{nameWithOwner} defaultBranchRef{name}}
  viewer{login}
}`, map[string]any{"owner": repo.Owner, "name": repo.Name}, &out)
	if err != nil {
		return RepoFacts{}, err
	}
	r := out.Repository
	f := RepoFacts{ID: r.ID, Name: r.Name, Owner: r.Owner.Login, IsFork: r.IsFork, Viewer: out.Viewer.Login, AutoMerge: r.AutoMerge}
	f.CanPush, f.CanAdmin = Permission(r.Permission)
	if r.Parent != nil {
		f.Parent = r.Parent.Name
	}
	if r.Default != nil {
		f.DefaultBranch = r.Default.Name
	}
	for _, m := range []struct {
		on   bool
		name string
	}{{r.Squash, "SQUASH"}, {r.Merge, "MERGE"}, {r.Rebase, "REBASE"}} {
		if m.on {
			f.Methods = append(f.Methods, m.name)
		}
	}
	return f, nil
}

type BranchRules struct {
	Required []string
	Queue    bool
	Bypass   bool
}

func (c *Client) Rules(ctx context.Context, repo Repo, branch string, admin bool) (BranchRules, error) {
	var out struct {
		Repository struct {
			Ref *struct {
				Rule *struct {
					Reviews      bool     `json:"requiresApprovingReviews"`
					Count        int      `json:"requiredApprovingReviewCount"`
					Checks       bool     `json:"requiresStatusChecks"`
					Contexts     []string `json:"requiredStatusCheckContexts"`
					AdminEnforce bool     `json:"isAdminEnforced"`
				} `json:"branchProtectionRule"`
			} `json:"ref"`
		} `json:"repository"`
	}
	err := c.GraphQL(ctx, `query($owner:String!,$name:String!,$ref:String!){
  repository(owner:$owner,name:$name){ref(qualifiedName:$ref){branchProtectionRule{requiresApprovingReviews requiredApprovingReviewCount requiresStatusChecks requiredStatusCheckContexts isAdminEnforced}}}
}`, map[string]any{"owner": repo.Owner, "name": repo.Name, "ref": "refs/heads/" + branch}, &out)
	if err != nil {
		return BranchRules{}, err
	}
	var r BranchRules
	bypass := true
	if ref := out.Repository.Ref; ref != nil && ref.Rule != nil {
		rule := ref.Rule
		if rule.Reviews {
			r.Required = append(r.Required, reviews(rule.Count))
		}
		if rule.Checks {
			r.Required = append(r.Required, checks(rule.Contexts))
		}
		if len(r.Required) > 0 && (!admin || rule.AdminEnforce) {
			bypass = false
		}
	}
	var active []struct {
		Type     string `json:"type"`
		Ruleset  int    `json:"ruleset_id"`
		Settings struct {
			Reviews int `json:"required_approving_review_count"`
			Checks  []struct {
				Context string `json:"context"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	}
	path := fmt.Sprintf("/repos/%s/%s/rules/branches/%s", repo.Owner, repo.Name, url.PathEscape(branch))
	if _, err := c.REST(ctx, http.MethodGet, path, nil, &active); err != nil {
		return BranchRules{}, err
	}
	var rulesets []int
	for _, a := range active {
		switch a.Type {
		case "pull_request":
			r.Required = append(r.Required, reviews(a.Settings.Reviews))
		case "required_status_checks":
			var names []string
			for _, ch := range a.Settings.Checks {
				names = append(names, ch.Context)
			}
			r.Required = append(r.Required, checks(names))
		case "merge_queue":
			r.Queue = true
		default:
			continue
		}
		if !slices.Contains(rulesets, a.Ruleset) {
			rulesets = append(rulesets, a.Ruleset)
		}
	}
	for _, id := range rulesets {
		var set struct {
			Bypass string `json:"current_user_can_bypass"`
		}
		if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/rulesets/%d", repo.Owner, repo.Name, id), nil, &set); err != nil {
			return BranchRules{}, err
		}
		switch set.Bypass {
		case "always", "pull_requests_only", "exempt":
		default:
			bypass = false
		}
	}
	r.Required = slices.Compact(r.Required)
	r.Bypass = bypass && len(r.Required) > 0
	return r, nil
}

func reviews(n int) string {
	switch n {
	case 0:
		return "a review"
	case 1:
		return "1 approving review"
	}
	return fmt.Sprintf("%d approving reviews", n)
}

func checks(names []string) string {
	if len(names) == 0 {
		return "passing checks"
	}
	return "checks: " + strings.Join(names, ", ")
}
