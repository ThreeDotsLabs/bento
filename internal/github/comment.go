package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) IssueComment(ctx context.Context, repo forge.Repo, number int, _ bool, body string) (string, error) {
	if err := c.checkRepo(repo); err != nil {
		return "", err
	}
	var out struct {
		URL string `json:"html_url"`
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/comments", repo.Owner, repo.Name, number), map[string]any{"body": body}, &out)
	return out.URL, err
}

func (c *Client) PostReview(ctx context.Context, repo forge.Repo, number int, event, body string, comments []forge.ReviewDraft) (string, error) {
	if err := c.checkRepo(repo); err != nil {
		return "", err
	}
	in := map[string]any{"event": event}
	if body != "" {
		in["body"] = body
	}
	var list []map[string]any
	for _, d := range comments {
		side := d.Side
		if side == "" {
			side = "RIGHT"
		}
		m := map[string]any{"path": d.Path, "line": d.Line, "side": side, "body": d.Body}
		if d.StartLine > 0 && d.StartLine < d.Line {
			m["start_line"], m["start_side"] = d.StartLine, side
		}
		list = append(list, m)
	}
	if len(list) > 0 {
		in["comments"] = list
	}
	var out struct {
		URL string `json:"html_url"`
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", repo.Owner, repo.Name, number), in, &out)
	return out.URL, err
}

func (c *Client) JobLog(ctx context.Context, repo forge.Repo, jobID int64) (string, error) {
	return "", fmt.Errorf("agents read GitHub Actions' logs with GitHub's get_job_logs: %w", forge.ErrUnsupported)
}
