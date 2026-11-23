package gitlab

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const (
	mergedBatch = 50
	mergedPages = 10
)

func (c *Client) MergedPRs(ctx context.Context, repo forge.Repo, branches []string) (map[string]forge.MergedPR, error) {
	out := map[string]forge.MergedPR{}
	const query = `query glMerged($path:ID!,$branches:[String!],$after:String){project(fullPath:$path){mergeRequests(state:merged,sourceBranches:$branches,sort:MERGED_AT_DESC,first:20,after:$after){
  pageInfo{hasNextPage endCursor}
  nodes{iid title sourceBranch targetBranch diffHeadSha mergedAt mergeUser{username} webUrl commits(first:100){nodes{sha}}}}}}`
	for i := 0; i < len(branches); i += mergedBatch {
		batch := branches[i:min(i+mergedBatch, len(branches))]
		var after any
		for page := 0; page < mergedPages; page++ {
			var res struct {
				Project *struct {
					MergeRequests struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []struct {
							IID          string     `json:"iid"`
							Title        string     `json:"title"`
							SourceBranch string     `json:"sourceBranch"`
							TargetBranch string     `json:"targetBranch"`
							DiffHeadSha  string     `json:"diffHeadSha"`
							MergedAt     *time.Time `json:"mergedAt"`
							MergeUser    *user      `json:"mergeUser"`
							WebURL       string     `json:"webUrl"`
							Commits      struct {
								Nodes []struct {
									SHA string `json:"sha"`
								} `json:"nodes"`
							} `json:"commits"`
						} `json:"nodes"`
					} `json:"mergeRequests"`
				} `json:"project"`
			}
			if err := c.graphQL(ctx, query, map[string]any{"path": repo.String(), "branches": batch, "after": after}, &res); err != nil {
				return nil, err
			}
			if res.Project == nil {
				return nil, noProject(repo)
			}
			conn := res.Project.MergeRequests
			for _, n := range conn.Nodes {
				if _, seen := out[n.SourceBranch]; seen || !slices.Contains(batch, n.SourceBranch) {
					continue
				}
				iid, err := strconv.Atoi(n.IID)
				if err != nil {
					return nil, err
				}
				m := forge.MergedPR{Number: iid, Title: n.Title, HeadOID: n.DiffHeadSha, BaseRef: n.TargetBranch, MergedBy: n.MergeUser.name(), URL: n.WebURL}
				if n.MergedAt != nil {
					m.MergedAt = *n.MergedAt
				}
				for j := len(n.Commits.Nodes) - 1; j >= 0; j-- {
					m.Commits = append(m.Commits, n.Commits.Nodes[j].SHA)
				}
				out[n.SourceBranch] = m
			}
			if !conn.PageInfo.HasNextPage || allFound(out, batch) {
				break
			}
			after = conn.PageInfo.EndCursor
		}
	}
	return out, nil
}

func allFound(found map[string]forge.MergedPR, branches []string) bool {
	for _, b := range branches {
		if _, ok := found[b]; !ok {
			return false
		}
	}
	return true
}

const recentPages = 5

func (c *Client) RecentlyMerged(ctx context.Context, repo forge.Repo, since time.Time) ([]forge.PR, error) {
	const query = `query glRecentlyMerged($path:ID!,$since:Time,$after:String){project(fullPath:$path){mergeRequests(state:merged,mergedAfter:$since,sort:MERGED_AT_DESC,first:20,after:$after){
  pageInfo{hasNextPage endCursor}
  nodes{iid title sourceBranch targetBranch author{username bot} updatedAt webUrl mergedAt mergeUser{username}}}}}`
	var out []forge.PR
	var after any
	for page := 0; page < recentPages; page++ {
		var res struct {
			Project *struct {
				MergeRequests struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						IID          string `json:"iid"`
						Title        string `json:"title"`
						SourceBranch string `json:"sourceBranch"`
						TargetBranch string `json:"targetBranch"`
						Author       *struct {
							Username string `json:"username"`
							Bot      bool   `json:"bot"`
						} `json:"author"`
						UpdatedAt time.Time  `json:"updatedAt"`
						WebURL    string     `json:"webUrl"`
						MergedAt  *time.Time `json:"mergedAt"`
						MergeUser *user      `json:"mergeUser"`
					} `json:"nodes"`
				} `json:"mergeRequests"`
			} `json:"project"`
		}
		vars := map[string]any{"path": repo.String(), "since": since.UTC().Format(time.RFC3339), "after": after}
		if err := c.graphQL(ctx, query, vars, &res); err != nil {
			return nil, err
		}
		if res.Project == nil {
			return nil, noProject(repo)
		}
		conn := res.Project.MergeRequests
		for _, n := range conn.Nodes {
			iid, err := strconv.Atoi(n.IID)
			if err != nil {
				return nil, err
			}
			pr := forge.PR{ID: prID(repo.String(), iid), Number: iid, Title: n.Title, State: forge.StateMerged, HeadRef: n.SourceBranch,
				BaseRef: n.TargetBranch, Updated: n.UpdatedAt, URL: n.WebURL, MergedBy: n.MergeUser.name()}
			if n.Author != nil {
				pr.Author, pr.AuthorBot = n.Author.Username, n.Author.Bot
			}
			if n.MergedAt != nil {
				pr.MergedAt = *n.MergedAt
			}
			out = append(out, pr)
		}
		if !conn.PageInfo.HasNextPage {
			break
		}
		after = conn.PageInfo.EndCursor
	}
	slices.SortStableFunc(out, func(a, b forge.PR) int { return b.MergedAt.Compare(a.MergedAt) })
	return out, nil
}
