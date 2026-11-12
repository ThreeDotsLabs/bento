package github

import (
	"context"
	"fmt"
)

type ViewedState string

const (
	Viewed    ViewedState = "VIEWED"
	Unviewed  ViewedState = "UNVIEWED"
	Dismissed ViewedState = "DISMISSED"
)

const viewedPages = 30

func (c *Client) FilesViewed(ctx context.Context, repo Repo, number int) (string, map[string]ViewedState, error) {
	const query = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$number){id files(first:100,after:$after){nodes{path viewerViewedState} pageInfo{hasNextPage endCursor}}}}}`
	states := map[string]ViewedState{}
	id := ""
	var after any
	for range viewedPages {
		var out struct {
			Repository struct {
				PullRequest *struct {
					ID    string `json:"id"`
					Files struct {
						Nodes []struct {
							Path  string      `json:"path"`
							State ViewedState `json:"viewerViewedState"`
						} `json:"nodes"`
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
					} `json:"files"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		err := c.GraphQL(ctx, query, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number, "after": after}, &out)
		if err != nil {
			return "", nil, err
		}
		pr := out.Repository.PullRequest
		if pr == nil {
			return "", nil, fmt.Errorf("GitHub has no pull request #%d in %s", number, repo)
		}
		id = pr.ID
		for _, n := range pr.Files.Nodes {
			states[n.Path] = n.State
		}
		if !pr.Files.PageInfo.HasNextPage {
			break
		}
		after = pr.Files.PageInfo.EndCursor
	}
	return id, states, nil
}

func (c *Client) MarkFileViewed(ctx context.Context, prID, path string, on bool) error {
	mutation := `mutation($id:ID!,$path:String!){unmarkFileAsViewed(input:{pullRequestId:$id,path:$path}){clientMutationId}}`
	if on {
		mutation = `mutation($id:ID!,$path:String!){markFileAsViewed(input:{pullRequestId:$id,path:$path}){clientMutationId}}`
	}
	return c.GraphQL(ctx, mutation, map[string]any{"id": prID, "path": path}, nil)
}
