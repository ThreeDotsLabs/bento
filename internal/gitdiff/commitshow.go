package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

const MinCommitHash = 7

type UnknownCommitError struct{ Hash string }

func (e UnknownCommitError) Error() string {
	return e.Hash + " is not a commit of this repository"
}

type AmbiguousCommitError struct {
	Hash    string
	Matches []Commit
}

func (e AmbiguousCommitError) Error() string {
	return e.Hash + " names more than one commit: " + e.MatchWords()
}

func (e AmbiguousCommitError) MatchWords() string {
	words := make([]string, 0, len(e.Matches))
	for _, m := range e.Matches {
		words = append(words, strings.TrimSpace(m.Short+" "+m.Subject))
	}
	return strings.Join(words, ", ")
}

type NotAHashError struct{ Hash string }

func (e NotAHashError) Error() string {
	return fmt.Sprintf("%q is not a commit hash: it takes %d hex digits or more", e.Hash, MinCommitHash)
}

func IsCommitHash(s string) bool {
	if len(s) < MinCommitHash || len(s) > 64 {
		return false
	}
	return strings.Trim(strings.ToLower(s), "0123456789abcdef") == ""
}

func FindCommit(ctx context.Context, r git.Repo, hash string) (Commit, error) {
	hash = strings.TrimSpace(hash)
	if !IsCommitHash(hash) {
		return Commit{}, NotAHashError{hash}
	}
	ids, err := r.CommitsByPrefix(ctx, hash)
	if err != nil {
		return Commit{}, err
	}
	switch len(ids) {
	case 0:
		return Commit{}, UnknownCommitError{hash}
	case 1:
		c, err := commitOf(ctx, r, ids[0])
		if err != nil {
			return Commit{}, err
		}
		return c, nil
	}
	amb := AmbiguousCommitError{Hash: hash}
	for _, id := range ids {
		c, err := commitOf(ctx, r, id)
		if err != nil {
			return Commit{}, err
		}
		amb.Matches = append(amb.Matches, c)
	}
	slices.SortFunc(amb.Matches, func(a, b Commit) int {
		if c := b.When.Compare(a.When); c != 0 {
			return c
		}
		return strings.Compare(a.OID, b.OID)
	})
	return Commit{}, amb
}

func commitOf(ctx context.Context, r git.History, oid git.Oid) (Commit, error) {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{oid}, Limit: 1})
	if err != nil {
		return Commit{}, err
	}
	if len(log) == 0 {
		return Commit{}, fmt.Errorf("no commit %s: %w", shortOID(string(oid)), git.ErrNotFound)
	}
	c := log[0]
	return Commit{OID: string(c.Oid), Short: c.Short, Subject: c.Subject, Author: c.Author.Name, When: c.Committer.When}, nil
}

type CommitShown struct {
	OID, Short  string
	Subject     string
	Message     string
	Author      string
	AuthorEmail string
	When        time.Time
	Parents     []string
	InBranch    bool
	Changes     Changes
	Remerged    bool
}

func (c CommitShown) Merge() bool { return len(c.Parents) > 1 }

func (c CommitShown) Root() bool { return len(c.Parents) == 0 }

func ReadCommit(ctx context.Context, r git.Real, oid, base, head string) (CommitShown, error) {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(oid)}, Limit: 1})
	if err != nil {
		return CommitShown{}, err
	}
	if len(log) == 0 {
		return CommitShown{}, UnknownCommitError{oid}
	}
	c := log[0]
	shown := CommitShown{
		OID: string(c.Oid), Short: c.Short, Subject: c.Subject,
		Message: strings.TrimRight(c.Message, "\n"),
		Author:  c.Author.Name, AuthorEmail: c.Author.Email, When: c.Author.When,
	}
	for _, p := range c.Parents {
		shown.Parents = append(shown.Parents, string(p))
	}
	if shown.Message == "" {
		shown.Message = strings.TrimSpace(c.Subject + "\n\n" + c.Body)
	}
	if base != "" && head != "" {
		shown.InBranch = IsAncestor(ctx, r, oid, head) && !IsAncestor(ctx, r, oid, base)
	}
	shown.Changes, shown.Remerged, err = commitChanges(ctx, r, shown)
	if err != nil {
		return CommitShown{}, err
	}
	return shown, nil
}

func commitChanges(ctx context.Context, r git.Real, c CommitShown) (Changes, bool, error) {
	if c.Merge() {
		ch, err := RemergeChanges(ctx, r, c.OID)
		if err == nil {
			return ch, true, nil
		}
		if !errors.Is(err, git.ErrNoRemerge) {
			return Changes{}, false, err
		}
	}
	files, err := r.Files(ctx, git.Commit(commitFrom(c)), git.Commit(git.Oid(c.OID)), git.DiffOptions{Renames: true})
	if err != nil {
		return Changes{}, false, err
	}
	return rangeChanges(files), false, nil
}

func CommitBase(c CommitShown) string { return string(commitFrom(c)) }

func commitFrom(c CommitShown) git.Oid {
	if c.Root() {
		return emptyTree
	}
	return git.Oid(c.Parents[0])
}

func CommitDiff(ctx context.Context, r git.Real, c CommitShown, path string) (FileDiff, error) {
	if c.Merge() && c.Remerged {
		return RemergeDiff(ctx, r, c.OID, path)
	}
	d, err := r.FileDiff(ctx, git.Commit(commitFrom(c)), git.Commit(git.Oid(c.OID)), path, git.DiffOptions{Renames: true})
	if err != nil {
		return FileDiff{}, err
	}
	return fileDiffOf(d), nil
}
