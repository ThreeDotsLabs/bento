package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) ClosePR(ctx context.Context, prID string) error {
	return c.GraphQL(ctx, `mutation($id:ID!){ closePullRequest(input:{pullRequestId:$id}){pullRequest{state}} }`, map[string]any{"id": prID}, nil)
}

func (c *Client) ReopenPR(ctx context.Context, prID string) error {
	return c.GraphQL(ctx, `mutation($id:ID!){ reopenPullRequest(input:{pullRequestId:$id}){pullRequest{state}} }`, map[string]any{"id": prID}, nil)
}

func (c *Client) EditPR(ctx context.Context, prID string, e forge.PREdit) error {
	if e.Empty() {
		return nil
	}
	in := map[string]any{"pullRequestId": prID}
	if e.Title != nil {
		in["title"] = *e.Title
	}
	if e.Body != nil {
		in["body"] = *e.Body
	}
	if e.Base != nil {
		in["baseRefName"] = *e.Base
	}
	return c.GraphQL(ctx, `mutation($in:UpdatePullRequestInput!){ updatePullRequest(input:$in){pullRequest{id}} }`, map[string]any{"in": in}, nil)
}

func (c *Client) Compare(ctx context.Context, repo forge.Repo, base, head string) (forge.Comparison, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.Comparison{}, err
	}
	var out struct {
		Ahead  int `json:"ahead_by"`
		Behind int `json:"behind_by"`
	}
	path := fmt.Sprintf("/repos/%s/%s/compare/%s...%s?per_page=1", repo.Owner, repo.Name, refPath(base), refPath(head))
	_, err := c.REST(ctx, http.MethodGet, path, nil, &out)
	return forge.Comparison{Ahead: out.Ahead, Behind: out.Behind}, err
}

func refPath(ref string) string {
	return strings.ReplaceAll(url.PathEscape(ref), "%2F", "/")
}
