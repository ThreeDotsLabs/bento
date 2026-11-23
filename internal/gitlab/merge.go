package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func mergeBody(method string, text forge.CommitText, head string) (map[string]any, error) {
	in := map[string]any{}
	switch method {
	case forge.MethodSquash:
		in["squash"] = true
	case forge.MethodMerge, forge.MethodRebase:
		in["squash"] = false
	default:
		return nil, fmt.Errorf("a merge method is MERGE, SQUASH or REBASE, not %q", method)
	}
	if head != "" {
		in["sha"] = head
	}
	if text.Headline != "" {
		msg := text.Headline
		if text.Body != "" {
			msg += "\n\n" + text.Body
		}
		switch method {
		case forge.MethodSquash:
			in["squash_commit_message"] = msg
		case forge.MethodMerge:
			in["merge_commit_message"] = msg
		}
	}
	return in, nil
}

func (c *Client) Merge(ctx context.Context, pr, method string, text forge.CommitText, head string) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	in, err := mergeBody(method, text, head)
	if err != nil {
		return err
	}
	_, err = c.rest(ctx, http.MethodPut, mrPath(project, iid)+"/merge", in, nil)
	var refused *forge.Error
	if errors.As(err, &refused) && (refused.Status == http.StatusMethodNotAllowed || refused.Status == http.StatusNotAcceptable || refused.Status == http.StatusUnprocessableEntity) {
		var mr struct {
			Status string `json:"detailed_merge_status"`
		}
		if _, rerr := c.rest(ctx, http.MethodGet, mrPath(project, iid), nil, &mr); rerr == nil && mr.Status != "" {
			return &forge.Error{Host: "GitLab", Status: refused.Status, Message: fmt.Sprintf("won't merge !%d: %s", iid, mergeRefusal(mr.Status))}
		}
	}
	return err
}

func mergeRefusal(status string) string {
	switch status {
	case "ci_must_pass":
		return "its pipeline must pass first"
	case "ci_still_running":
		return "its pipeline is still running"
	case "not_approved":
		return "it needs approvals first"
	case "requested_changes":
		return "a reviewer requested changes"
	case "discussions_not_resolved":
		return "all threads must be resolved first"
	case "draft_status":
		return "it is a draft"
	case "need_rebase":
		return "it must be rebased onto its target first"
	case "conflict":
		return "it conflicts with its target"
	case "not_open":
		return "it is not open"
	case "checking", "unchecked", "preparing", "approvals_syncing":
		return "GitLab is still checking whether it can merge"
	case "title_regex":
		return "the title must match the project's pattern"
	case "jira_association_missing":
		return "the title or description must name a Jira issue"
	case "merge_request_blocked", "blocked_status":
		return "a merge request it depends on is not merged"
	case "status_checks_must_pass", "external_status_checks":
		return "external status checks must pass"
	}
	if why := mergeabilityOf(strings.ToUpper(status), false, false).Blocked; why != "" && why != strings.ToUpper(status) {
		return why
	}
	return status
}

func (c *Client) EnableAutoMerge(ctx context.Context, pr, method string, text forge.CommitText, head string) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	in, err := mergeBody(method, text, head)
	if err != nil {
		return err
	}
	in["auto_merge"] = true
	in["merge_when_pipeline_succeeds"] = true
	_, err = c.rest(ctx, http.MethodPut, mrPath(project, iid)+"/merge", in, nil)
	return err
}

func (c *Client) DisableAutoMerge(ctx context.Context, pr string) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	status, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/cancel_auto_merge", nil, nil)
	if status == http.StatusNotFound {
		_, err = c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/cancel_merge_when_pipeline_succeeds", nil, nil)
	}
	return err
}

func (c *Client) UpdateBranch(ctx context.Context, pr, head string) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	if head != "" {
		m, err := c.mergeRequest(ctx, project, iid, false)
		if err != nil {
			return err
		}
		if m.SHA != head {
			return &forge.Error{Host: "GitLab", Status: http.StatusConflict, Message: fmt.Sprintf("the branch of !%d moved since: GitLab has it at %s, not %s", iid, short(m.SHA), short(head))}
		}
	}
	_, err = c.rest(ctx, http.MethodPut, mrPath(project, iid)+"/rebase", nil, nil)
	return err
}

func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func (c *Client) ReadyForReview(ctx context.Context, pr string) error {
	return c.setDraft(ctx, pr, false)
}

func (c *Client) ConvertToDraft(ctx context.Context, pr string) error {
	return c.setDraft(ctx, pr, true)
}

func (c *Client) setDraft(ctx context.Context, pr string, draft bool) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	var out struct {
		Set *struct {
			Errors []string `json:"errors"`
		} `json:"mergeRequestSetDraft"`
	}
	const mutation = `mutation glSetDraft($path:ID!,$iid:String!,$draft:Boolean!){mergeRequestSetDraft(input:{projectPath:$path,iid:$iid,draft:$draft}){errors}}`
	if err := c.graphQL(ctx, mutation, map[string]any{"path": project, "iid": fmt.Sprint(iid), "draft": draft}, &out); err != nil {
		return err
	}
	if out.Set == nil {
		return &forge.Error{Host: "GitLab", Message: "GitLab answered the draft change without a result"}
	}
	return mutationErrors("GitLab refused the draft change", out.Set.Errors)
}

func draftTitle(title string, draft bool) string {
	if !draft || strings.HasPrefix(strings.ToLower(title), "draft:") {
		return title
	}
	return "Draft: " + title
}

func (c *Client) CreatePR(ctx context.Context, repoID, base, head, headRepoID, title, body string, draft bool) (int, string, error) {
	in := map[string]any{"source_branch": head, "target_branch": base, "title": draftTitle(title, draft), "description": body}
	from := repoID
	if headRepoID != "" && headRepoID != repoID {
		target, err := c.project(ctx, repoID)
		if err != nil {
			return 0, "", err
		}
		in["target_project_id"] = target.ID
		from = headRepoID
	}
	var out struct {
		IID    int    `json:"iid"`
		WebURL string `json:"web_url"`
	}
	if _, err := c.rest(ctx, http.MethodPost, projectPath(from)+"/merge_requests", in, &out); err != nil {
		return 0, "", err
	}
	return out.IID, out.WebURL, nil
}

func (c *Client) RequestReviewers(ctx context.Context, repo forge.Repo, number int, logins []string) error {
	if len(logins) == 0 {
		return nil
	}
	var out struct {
		Set *struct {
			Errors []string `json:"errors"`
		} `json:"mergeRequestSetReviewers"`
	}
	const mutation = `mutation glSetReviewers($path:ID!,$iid:String!,$names:[String!]!){mergeRequestSetReviewers(input:{projectPath:$path,iid:$iid,reviewerUsernames:$names,operationMode:APPEND}){errors}}`
	if err := c.graphQL(ctx, mutation, map[string]any{"path": repo.String(), "iid": fmt.Sprint(number), "names": logins}, &out); err != nil {
		return err
	}
	if out.Set == nil {
		return &forge.Error{Host: "GitLab", Message: "GitLab answered the review request without a result"}
	}
	return mutationErrors("GitLab refused the review request", out.Set.Errors)
}

func (c *Client) Collaborators(ctx context.Context, repo forge.Repo) ([]string, error) {
	var logins []string
	for page := 1; page <= restPages; page++ {
		var got []struct {
			Username string `json:"username"`
			State    string `json:"state"`
			Access   int    `json:"access_level"`
		}
		if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/members/all?per_page=100&page=%d", projectPath(repo.String()), page), nil, &got); err != nil {
			return nil, err
		}
		for _, m := range got {
			if m.Access >= developer && m.State == "active" && !slices.Contains(logins, m.Username) {
				logins = append(logins, m.Username)
			}
		}
		if len(got) < 100 {
			break
		}
	}
	slices.Sort(logins)
	return logins, nil
}

func (c *Client) UpdatePRBody(ctx context.Context, repo forge.Repo, number int, body string) error {
	_, err := c.rest(ctx, http.MethodPut, mrPath(repo.String(), number), map[string]any{"description": body}, nil)
	return err
}

func (c *Client) CreateStack(context.Context, forge.Repo, []int) (int, error) {
	return 0, fmt.Errorf("GitLab makes a stack when a merge request targets another's branch, and has no way to make one: %w", forge.ErrUnsupported)
}

func (c *Client) AddToStack(context.Context, forge.Repo, int, []int) error {
	return fmt.Errorf("GitLab grows a stack when a merge request targets its top's branch, and has no way to add to one: %w", forge.ErrUnsupported)
}

func (c *Client) Unstack(context.Context, forge.Repo, int) error {
	return fmt.Errorf("GitLab has no way to break up a stack but retargeting its merge requests: %w", forge.ErrUnsupported)
}

func (c *Client) MergeStackUpTo(context.Context, forge.Repo, int, string) (string, bool, error) {
	return "", false, fmt.Errorf("GitLab merges a stack one merge request at a time and has no way to merge it up to one: %w", forge.ErrUnsupported)
}

func (c *Client) MergeStatus(context.Context, forge.Repo, int, string) (string, string, error) {
	return "", "", fmt.Errorf("GitLab has no merges of a stack to follow: %w", forge.ErrUnsupported)
}

func (c *Client) FilesViewed(context.Context, forge.Repo, int) (string, map[string]forge.ViewedState, error) {
	return "", nil, fmt.Errorf("GitLab keeps Viewed in your browser only: %w", forge.ErrUnsupported)
}

func (c *Client) MarkFileViewed(context.Context, string, string, bool) error {
	return fmt.Errorf("GitLab keeps Viewed in your browser only: %w", forge.ErrUnsupported)
}
