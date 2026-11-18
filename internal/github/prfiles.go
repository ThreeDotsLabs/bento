package github

import (
	"context"
	"fmt"
)

type PRFile struct {
	Path, Previous       string
	Status               string
	Additions, Deletions int
	Patch                string
}

const prFilesPages = 30

func (c *Client) PRFiles(ctx context.Context, repo Repo, number int) ([]PRFile, error) {
	var out []PRFile
	for page := 1; page <= prFilesPages; page++ {
		var got []struct {
			Filename  string `json:"filename"`
			Previous  string `json:"previous_filename"`
			Status    string `json:"status"`
			Additions int    `json:"additions"`
			Deletions int    `json:"deletions"`
			Patch     string `json:"patch"`
		}
		if _, err := c.REST(ctx, "GET", fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=100&page=%d", repo.Owner, repo.Name, number, page), nil, &got); err != nil {
			return out, err
		}
		for _, f := range got {
			out = append(out, PRFile{Path: f.Filename, Previous: f.Previous, Status: f.Status, Additions: f.Additions, Deletions: f.Deletions, Patch: f.Patch})
		}
		if len(got) < 100 {
			break
		}
	}
	return out, nil
}
