package gitlab

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) PRFiles(ctx context.Context, repo forge.Repo, number int) ([]forge.PRFile, error) {
	project := repo.String()
	diffs, err := c.diffs(ctx, project, number)
	if err != nil {
		return nil, err
	}
	var res struct {
		Project *struct {
			MergeRequest *struct {
				DiffStats []struct {
					Path      string `json:"path"`
					Additions int    `json:"additions"`
					Deletions int    `json:"deletions"`
				} `json:"diffStats"`
			} `json:"mergeRequest"`
		} `json:"project"`
	}
	const query = `query glDiffStats($path:ID!,$iid:String!){project(fullPath:$path){mergeRequest(iid:$iid){diffStats{path additions deletions}}}}`
	if err := c.graphQL(ctx, query, map[string]any{"path": project, "iid": iidStrings([]int{number})[0]}, &res); err != nil {
		return nil, err
	}
	type count struct{ add, del int }
	counts := map[string]count{}
	if res.Project != nil && res.Project.MergeRequest != nil {
		for _, s := range res.Project.MergeRequest.DiffStats {
			counts[s.Path] = count{s.Additions, s.Deletions}
		}
	}
	out := make([]forge.PRFile, 0, len(diffs))
	for _, d := range diffs {
		f := forge.PRFile{Path: d.NewPath, Status: fileStatus(d)}
		if d.RenamedFile {
			f.Previous = d.OldPath
		}
		if !d.TooLarge {
			f.Patch = d.Diff
		}
		n, ok := counts[d.NewPath]
		if !ok {
			n = counts[d.OldPath]
		}
		f.Additions, f.Deletions = n.add, n.del
		out = append(out, f)
	}
	return out, nil
}

func fileStatus(d fileDiff) string {
	switch {
	case d.NewFile:
		return "added"
	case d.DeletedFile:
		return "removed"
	case d.RenamedFile:
		return "renamed"
	}
	return "modified"
}
