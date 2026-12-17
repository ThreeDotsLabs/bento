package github

import (
	"context"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const recentMergedQuery = `query($owner:String!,$name:String!,$after:String){
  repository(owner:$owner,name:$name){
    recentlyMerged: pullRequests(states:MERGED, first:50, after:$after, orderBy:{field:UPDATED_AT,direction:DESC}){
      pageInfo{hasNextPage endCursor}
      nodes{id number title state headRefName baseRefName author{__typename login} updatedAt url mergedAt mergedBy{login}}
    }
  }
}`

func (c *Client) RecentlyMerged(ctx context.Context, repo forge.Repo, since time.Time) ([]forge.PR, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	var out []forge.PR
	var after any
	for page := 0; page < 4; page++ {
		var res struct {
			Repository struct {
				RecentlyMerged struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						ID          string    `json:"id"`
						Number      int       `json:"number"`
						Title       string    `json:"title"`
						State       string    `json:"state"`
						HeadRefName string    `json:"headRefName"`
						BaseRefName string    `json:"baseRefName"`
						Author      actor     `json:"author"`
						UpdatedAt   time.Time `json:"updatedAt"`
						URL         string    `json:"url"`
						MergedAt    time.Time `json:"mergedAt"`
						MergedBy    *actor    `json:"mergedBy"`
					} `json:"nodes"`
				} `json:"recentlyMerged"`
			} `json:"repository"`
		}
		if err := c.GraphQL(ctx, recentMergedQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "after": after}, &res); err != nil {
			return nil, err
		}
		page := res.Repository.RecentlyMerged
		older := false
		for _, n := range page.Nodes {
			if n.UpdatedAt.Before(since) {
				older = true
				break
			}
			if n.MergedAt.Before(since) {
				continue
			}
			pr := forge.PR{ID: n.ID, Number: n.Number, Title: n.Title, State: n.State, HeadRef: n.HeadRefName, BaseRef: n.BaseRefName,
				Author: n.Author.Login, Updated: n.UpdatedAt, URL: n.URL, MergedAt: n.MergedAt}
			if n.MergedBy != nil {
				pr.MergedBy = n.MergedBy.Login
			}
			out = append(out, pr)
		}
		if older || !page.PageInfo.HasNextPage {
			break
		}
		after = page.PageInfo.EndCursor
	}
	slices.SortStableFunc(out, func(a, b forge.PR) int { return b.MergedAt.Compare(a.MergedAt) })
	return out, nil
}
