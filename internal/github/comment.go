package github

import (
	"context"
	"fmt"
	"net/http"
)

func (c *Client) IssueComment(ctx context.Context, repo Repo, number int, body string) (string, error) {
	var out struct {
		URL string `json:"html_url"`
	}
	_, err := c.REST(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/comments", repo.Owner, repo.Name, number), map[string]any{"body": body}, &out)
	return out.URL, err
}

type ReviewDraft struct {
	Path      string
	Line      int
	StartLine int
	Side      string
	Body      string
}

func (c *Client) PostReview(ctx context.Context, repo Repo, number int, event, body string, comments []ReviewDraft) (string, error) {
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
