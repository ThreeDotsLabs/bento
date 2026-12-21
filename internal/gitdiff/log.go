package gitdiff

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Commit struct {
	OID, Short string
	Subject    string
	Author     string
	When       time.Time
	Paths      []string
	Merge      bool
}

func Log(ctx context.Context, r git.Repo, base, head string) ([]Commit, error) {
	return logOf(ctx, r, base, head, false)
}

func LogPaths(ctx context.Context, r git.Repo, base, head string) ([]Commit, error) {
	return logOf(ctx, r, base, head, true)
}

func logOf(ctx context.Context, r git.Repo, base, head string, files bool) ([]Commit, error) {
	ids, err := resolve(ctx, r, base, head)
	if err != nil {
		return nil, err
	}
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{ids[1]}, Exclude: []git.Oid{ids[0]}, Files: files})
	if err != nil {
		return nil, err
	}
	commits := make([]Commit, 0, len(log))
	for _, c := range log {
		cm := Commit{OID: string(c.Oid), Short: c.Short, Author: c.Author.Name, When: c.Committer.When, Subject: c.Subject, Merge: len(c.Parents) > 1}
		for _, f := range c.Files {
			cm.Paths = append(cm.Paths, f.Path)
			if f.OldPath != "" {
				cm.Paths = append(cm.Paths, f.OldPath)
			}
		}
		commits = append(commits, cm)
	}
	return commits, nil
}

func HasMerges(ctx context.Context, r git.Repo, base, head string) (bool, error) {
	ids, err := resolve(ctx, r, base, head)
	if err != nil {
		return false, err
	}
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{ids[1]}, Exclude: []git.Oid{ids[0]}, MergesOnly: true, Limit: 1})
	return len(log) > 0, err
}

func IsAncestor(ctx context.Context, r git.Facts, commit, head string) bool {
	ids, err := resolve(ctx, r, commit, head)
	return err == nil && isAncestor(ctx, r, ids[0], ids[1])
}
