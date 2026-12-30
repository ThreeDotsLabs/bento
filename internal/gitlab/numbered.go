package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) ByNumber(ctx context.Context, repo forge.Repo, number int, pull bool) (forge.Numbered, error) {
	path := fmt.Sprintf("%s/issues/%d", projectPath(repo.String()), number)
	if pull {
		path = fmt.Sprintf("%s/merge_requests/%d", projectPath(repo.String()), number)
	}
	var out struct {
		IID      int        `json:"iid"`
		Title    string     `json:"title"`
		State    string     `json:"state"`
		WebURL   string     `json:"web_url"`
		Draft    bool       `json:"draft"`
		ClosedAt *time.Time `json:"closed_at"`
		MergedAt *time.Time `json:"merged_at"`
		Source   string     `json:"source_branch"`
		From     int64      `json:"source_project_id"`
		Into     int64      `json:"target_project_id"`
	}
	if _, err := c.rest(ctx, http.MethodGet, path, nil, &out); err != nil {
		var said *forge.Error
		if errors.As(err, &said) && said.Status == http.StatusNotFound && !strings.Contains(strings.ToLower(said.Message), "project") {
			return forge.Numbered{}, forge.ErrNoNumber
		}
		return forge.Numbered{}, err
	}
	n := forge.Numbered{Number: out.IID, Pull: pull, Title: titleOf(out.Title, out.Draft), URL: out.WebURL, Draft: out.Draft, Head: out.Source}
	if out.Source != "" && out.From == out.Into {
		n.HeadRepo = repo.String()
	}
	switch out.State {
	case "opened", "locked":
		n.State = forge.StateOpen
	case "closed":
		n.State = forge.StateClosed
	case "merged":
		n.State = forge.StateMerged
	default:
		return forge.Numbered{}, fmt.Errorf("GitLab's state %q is new to bento", out.State)
	}
	for _, at := range []*time.Time{out.ClosedAt, out.MergedAt} {
		if at != nil {
			n.Closed = *at
		}
	}
	return n, nil
}
