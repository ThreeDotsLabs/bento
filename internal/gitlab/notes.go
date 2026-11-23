package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) StartReview(_ context.Context, pr string) (string, error) {
	if _, _, err := parsePRID(pr); err != nil {
		return "", err
	}
	return pr, nil
}

func (c *Client) ReviewComment(ctx context.Context, pr, reviewID, path string, line, startLine int, side, body string) (string, error) {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return "", err
	}
	view, err := c.diffView(ctx, project, iid)
	if err != nil {
		return "", err
	}
	pos, err := view.position(path, line, startLine, side)
	if err != nil {
		return "", err
	}
	if reviewID != "" {
		var out draftNote
		if _, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/draft_notes", map[string]any{"note": body, "position": pos}, &out); err != nil {
			return "", err
		}
		return threadID(pr, draftID(out.ID)), nil
	}
	var out discussionREST
	if _, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/discussions", map[string]any{"body": body, "position": pos}, &out); err != nil {
		return "", err
	}
	return threadID(pr, out.ID), nil
}

var errDraftThread = errors.New("this thread is a draft of your pending review on GitLab: publish the review first")

func (c *Client) Reply(ctx context.Context, thread, reviewID, body string) (string, error) {
	project, iid, discussion, err := parseThreadID(thread)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(discussion, draftPrefix) {
		return "", errDraftThread
	}
	if reviewID != "" {
		var out draftNote
		in := map[string]any{"note": body, "in_reply_to_discussion_id": discussion}
		if _, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/draft_notes", in, &out); err != nil {
			return "", err
		}
		return draftID(out.ID), nil
	}
	var out noteREST
	if _, err := c.rest(ctx, http.MethodPost, fmt.Sprintf("%s/discussions/%s/notes", mrPath(project, iid), discussion), map[string]any{"body": body}, &out); err != nil {
		return "", err
	}
	return noteID(out.ID), nil
}

func (c *Client) Resolve(ctx context.Context, thread string, resolved bool) error {
	project, iid, discussion, err := parseThreadID(thread)
	if err != nil {
		return err
	}
	if strings.HasPrefix(discussion, draftPrefix) {
		return errDraftThread
	}
	_, err = c.rest(ctx, http.MethodPut, fmt.Sprintf("%s/discussions/%s", mrPath(project, iid), discussion), map[string]any{"resolved": resolved}, nil)
	return err
}

func reviewerState(event string) (string, error) {
	switch event {
	case forge.VerdictApprove:
		return "", nil
	case forge.VerdictRequestChanges:
		return "requested_changes", nil
	case forge.VerdictComment:
		return "reviewed", nil
	}
	return "", fmt.Errorf("a review's verdict is APPROVE, REQUEST_CHANGES or COMMENT, not %q", event)
}

func (c *Client) SubmitReview(ctx context.Context, pr, reviewID, event, body string) error {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return err
	}
	state, err := reviewerState(event)
	if err != nil {
		return err
	}
	if event == forge.VerdictApprove {
		if _, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/approve", map[string]any{}, nil); err != nil {
			return err
		}
		if reviewID == "" && body == "" {
			return nil
		}
	}
	return c.publish(ctx, project, iid, state, body)
}

func (c *Client) publish(ctx context.Context, project string, iid int, state, body string) error {
	in := map[string]any{}
	if body != "" {
		in["note"] = body
	}
	if state != "" {
		in["reviewer_state"] = state
	}
	_, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/draft_notes/bulk_publish", in, nil)
	return err
}

func (c *Client) PostReview(ctx context.Context, repo forge.Repo, number int, event, body string, comments []forge.ReviewDraft) (string, error) {
	project := repo.String()
	state, err := reviewerState(event)
	if err != nil {
		return "", err
	}
	pending, err := c.draftNotes(ctx, project, number)
	if err != nil {
		return "", err
	}
	if len(pending) > 0 {
		return "", &forge.Error{Host: "GitLab", Message: fmt.Sprintf("you have a review in progress on !%d in GitLab (%d draft comments): submit or discard it there first, as GitLab would publish it with this one", number, len(pending))}
	}
	m, err := c.mergeRequest(ctx, project, number, false)
	if err != nil {
		return "", err
	}
	if len(comments) > 0 {
		view, err := c.diffViewOf(ctx, project, m)
		if err != nil {
			return "", err
		}
		var made []int64
		for _, d := range comments {
			id, err := c.draftOnLines(ctx, project, number, view, d)
			if err != nil {
				c.dropDrafts(ctx, project, number, made)
				return "", err
			}
			made = append(made, id)
		}
	}
	if event == forge.VerdictApprove {
		if _, err := c.rest(ctx, http.MethodPost, mrPath(project, number)+"/approve", map[string]any{"sha": m.SHA}, nil); err != nil {
			c.dropAll(ctx, project, number)
			return "", err
		}
		if len(comments) == 0 && body == "" {
			return m.WebURL, nil
		}
	}
	if err := c.publish(ctx, project, number, state, body); err != nil {
		c.dropAll(ctx, project, number)
		return "", err
	}
	return m.WebURL, nil
}

func (c *Client) draftOnLines(ctx context.Context, project string, iid int, view diffView, d forge.ReviewDraft) (int64, error) {
	pos, err := view.position(d.Path, d.Line, d.StartLine, d.Side)
	if err != nil {
		return 0, err
	}
	var out draftNote
	if _, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/draft_notes", map[string]any{"note": d.Body, "position": pos}, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

func (c *Client) dropDrafts(ctx context.Context, project string, iid int, ids []int64) {
	for _, id := range ids {
		if id != 0 {
			_, _ = c.rest(ctx, http.MethodDelete, fmt.Sprintf("%s/draft_notes/%d", mrPath(project, iid), id), nil, nil)
		}
	}
}

func (c *Client) dropAll(ctx context.Context, project string, iid int) {
	drafts, err := c.draftNotes(ctx, project, iid)
	if err != nil {
		return
	}
	ids := make([]int64, 0, len(drafts))
	for _, d := range drafts {
		ids = append(ids, d.ID)
	}
	c.dropDrafts(ctx, project, iid, ids)
}

func (c *Client) Comment(ctx context.Context, pr, body string) (string, error) {
	project, iid, err := parsePRID(pr)
	if err != nil {
		return "", err
	}
	var out noteREST
	if _, err := c.rest(ctx, http.MethodPost, mrPath(project, iid)+"/notes", map[string]any{"body": body}, &out); err != nil {
		return "", err
	}
	return noteID(out.ID), nil
}

func (c *Client) IssueComment(ctx context.Context, repo forge.Repo, number int, pull bool, body string) (string, error) {
	project := repo.String()
	path := fmt.Sprintf("%s/issues/%d", projectPath(project), number)
	if pull {
		path = mrPath(project, number)
	}
	page, found, err := c.exists(ctx, path)
	if err != nil {
		return "", err
	}
	if !found {
		what := fmt.Sprintf("issue #%d", number)
		if pull {
			what = fmt.Sprintf("merge request !%d", number)
		}
		return "", &forge.Error{Host: "GitLab", Status: 404, Message: fmt.Sprintf("no %s in %s", what, project)}
	}
	var out noteREST
	if _, err := c.rest(ctx, http.MethodPost, path+"/notes", map[string]any{"body": body}, &out); err != nil {
		return "", err
	}
	return noteURL(page, out.ID), nil
}

func (c *Client) JobLog(ctx context.Context, repo forge.Repo, jobID int64) (string, error) {
	_, raw, err := c.restRaw(ctx, fmt.Sprintf("%s/jobs/%d/trace", projectPath(repo.String()), jobID))
	if err != nil {
		return "", err
	}
	return plainTrace(string(raw)), nil
}

func (c *Client) exists(ctx context.Context, path string) (string, bool, error) {
	var out struct {
		WebURL string `json:"web_url"`
	}
	status, err := c.rest(ctx, http.MethodGet, path, nil, &out)
	if status == http.StatusNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return out.WebURL, true, nil
}
