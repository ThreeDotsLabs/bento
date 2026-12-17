package github

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const prFilesPages = 30

func (c *Client) PRFiles(ctx context.Context, repo forge.Repo, number int) ([]forge.PRFile, error) {
	if err := c.checkRepo(repo); err != nil {
		return nil, err
	}
	var out []forge.PRFile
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
			out = append(out, forge.PRFile{Path: f.Filename, Previous: f.Previous, Status: f.Status, Additions: f.Additions, Deletions: f.Deletions, Patch: f.Patch})
		}
		if len(got) < 100 {
			break
		}
	}
	return out, nil
}
