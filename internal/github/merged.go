package github

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type MergedPR struct {
	Number   int
	Title    string
	HeadOID  string
	BaseRef  string
	MergedAt time.Time
	MergedBy string
	URL      string
	Commits  []string
}

const mergedBatch = 50

func (c *Client) MergedPRs(ctx context.Context, repo Repo, branches []string) (map[string]MergedPR, error) {
	out := map[string]MergedPR{}
	for i := 0; i < len(branches); i += mergedBatch {
		batch := branches[i:min(i+mergedBatch, len(branches))]
		if err := c.mergedPage(ctx, repo, batch, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *Client) mergedPage(ctx context.Context, repo Repo, branches []string, into map[string]MergedPR) error {
	decl := []string{"$owner:String!", "$name:String!"}
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	var body strings.Builder
	for i, b := range branches {
		decl = append(decl, fmt.Sprintf("$h%d:String!", i))
		vars[fmt.Sprintf("h%d", i)] = b
		fmt.Fprintf(&body, `b%d:pullRequests(states:MERGED,headRefName:$h%d,first:1,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{number title headRefOid baseRefName mergedAt mergedBy{login} url commits(last:100){nodes{commit{oid}}}}}
`, i, i)
	}
	query := "query(" + strings.Join(decl, ",") + "){repository(owner:$owner,name:$name){" + body.String() + "}}"
	var out struct {
		Repository map[string]*struct {
			Nodes []struct {
				Number     int       `json:"number"`
				Title      string    `json:"title"`
				HeadRefOid string    `json:"headRefOid"`
				BaseRef    string    `json:"baseRefName"`
				MergedAt   time.Time `json:"mergedAt"`
				MergedBy   *struct {
					Login string `json:"login"`
				} `json:"mergedBy"`
				URL     string `json:"url"`
				Commits struct {
					Nodes []struct {
						Commit struct {
							OID string `json:"oid"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"commits"`
			} `json:"nodes"`
		} `json:"repository"`
	}
	if err := c.GraphQL(ctx, query, vars, &out); err != nil {
		return err
	}
	for i, b := range branches {
		conn := out.Repository[fmt.Sprintf("b%d", i)]
		if conn == nil || len(conn.Nodes) == 0 {
			continue
		}
		n := conn.Nodes[0]
		m := MergedPR{Number: n.Number, Title: n.Title, HeadOID: n.HeadRefOid, BaseRef: n.BaseRef, MergedAt: n.MergedAt, URL: n.URL}
		if n.MergedBy != nil {
			m.MergedBy = n.MergedBy.Login
		}
		for _, c := range n.Commits.Nodes {
			m.Commits = append(m.Commits, c.Commit.OID)
		}
		into[b] = m
	}
	return nil
}
