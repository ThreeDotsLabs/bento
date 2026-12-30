package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type shownEntry struct {
	shown    gitdiff.CommitShown
	err      error
	diffs    map[string]gitdiff.FileDiff
	insights review.Insights
}

type commitWordsError struct {
	words string
	err   error
}

func (e commitWordsError) Error() string { return e.words }
func (e commitWordsError) Unwrap() error { return e.err }

func commitWords(err error, hash, wt string) error {
	var unknown gitdiff.UnknownCommitError
	var amb gitdiff.AmbiguousCommitError
	switch {
	case errors.As(err, &unknown):
		return commitWordsError{fmt.Sprintf("%s is not in %s's repository; it may need a fetch", hash, wt), err}
	case errors.As(err, &amb):
		return commitWordsError{fmt.Sprintf("%s names more than one commit in %s's repository: %s", hash, wt, amb.MatchWords()), err}
	}
	return err
}

func (a *App) commitRepoOf(wt core.ID) (dir, name, base, head string, ok bool) {
	if a.noGitAt(wt) {
		return "", "", "", "", false
	}
	_, w, ok := a.worktreeOf(wt)
	if !ok {
		return "", "", "", "", false
	}
	dir, ok = a.worktreeDir(wt)
	if !ok {
		return "", "", "", "", false
	}
	a.branches.mu.Lock()
	info := a.branches.get(wt).info
	a.branches.mu.Unlock()
	p := info.Point
	if info.IsBase {
		p = gitdiff.BranchPoint{}
	}
	return dir, w.DisplayName(), p.MergeBase, p.Head, true
}

func findCommitAt(ctx context.Context, r git.Repo, hash, name string) (gitdiff.Commit, error) {
	c, err := gitdiff.FindCommit(ctx, r, hash)
	if err != nil {
		return gitdiff.Commit{}, commitWords(err, hash, name)
	}
	return c, nil
}

func (a *App) FindCommit(wt core.ID, hash string, then func(gitdiff.Commit, error)) {
	dir, name, _, _, ok := a.commitRepoOf(wt)
	if !ok {
		then(gitdiff.Commit{}, fmt.Errorf("worktree %s has no git repository to find %s in", wt, hash))
		return
	}
	r := a.gitAt(dir)
	a.background(func() {
		c, err := findCommitAt(context.Background(), r, hash, name)
		a.post(func() { then(c, err) })
	})
}

func (a *App) ShownCommit(wt core.ID, oid string) (gitdiff.CommitShown, bool, error) {
	dir, _, base, head, ok := a.commitRepoOf(wt)
	if !ok || oid == "" {
		return gitdiff.CommitShown{}, false, nil
	}
	key := shownKey(dir, oid, base, head)
	a.commits.mu.Lock()
	e, have := a.commits.shown[key]
	a.commits.mu.Unlock()
	if have {
		return e.shown, e.err == nil, e.err
	}
	r := a.realAt(dir)
	rules, root := a.reviewRules(), ""
	if sp, _, ok := a.worktreeOf(wt); ok {
		root = sp.Path
	}
	a.readOnce("shown\x00"+key, func() func() {
		ctx := context.Background()
		shown, err := gitdiff.ReadCommit(ctx, r, oid, base, head)
		var ins review.Insights
		if err == nil {
			ins = rangeInput(a.Files, ctx, r, dir, shown.Changes, gitdiff.CommitBase(shown), shown.OID, nil).rank(rules.withSpace(a.Files, root))
		}
		return func() {
			if a.commits.shown == nil || len(a.commits.shown) > 32 {
				a.commits.shown = map[string]*shownEntry{}
			}
			a.commits.shown[key] = &shownEntry{shown: shown, err: err, diffs: map[string]gitdiff.FileDiff{}, insights: ins}
		}
	})
	return gitdiff.CommitShown{}, false, nil
}

func (a *App) CommitInsights(wt core.ID, oid string) (review.Insights, bool) {
	dir, _, base, head, ok := a.commitRepoOf(wt)
	if !ok || oid == "" {
		return review.Insights{}, false
	}
	a.commits.mu.Lock()
	defer a.commits.mu.Unlock()
	e, have := a.commits.shown[shownKey(dir, oid, base, head)]
	if !have || e.err != nil {
		return review.Insights{}, false
	}
	return e.insights, true
}

func (a *App) CommitDiff(wt core.ID, oid, path string) (gitdiff.FileDiff, bool) {
	dir, _, base, head, ok := a.commitRepoOf(wt)
	if !ok || oid == "" {
		return gitdiff.FileDiff{}, false
	}
	key := shownKey(dir, oid, base, head)
	a.commits.mu.Lock()
	e, have := a.commits.shown[key]
	var d gitdiff.FileDiff
	var got bool
	if have {
		d, got = e.diffs[path]
	}
	a.commits.mu.Unlock()
	switch {
	case got:
		return d, true
	case !have:
		a.ShownCommit(wt, oid)
		return gitdiff.FileDiff{}, false
	case e.err != nil:
		return gitdiff.FileDiff{}, false
	}
	shown, r := e.shown, a.realAt(dir)
	a.readOnce("shown-diff\x00"+key+"\x00"+path, func() func() {
		d, err := gitdiff.CommitDiff(context.Background(), r, shown, path)
		return func() {
			if e, ok := a.commits.shown[key]; ok && err == nil {
				e.diffs[path] = d
			}
		}
	})
	return gitdiff.FileDiff{}, false
}

func shownKey(dir, oid, base, head string) string {
	return dir + "\x00" + oid + "\x00" + base + "\x00" + head
}

type namedEntry struct {
	commits []gitdiff.Commit
	at      time.Time
}

const namedMissAge = time.Minute

func (a *App) CommitsNamed(wt core.ID, hash string) (commits []gitdiff.Commit, ready bool) {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if !gitdiff.IsCommitHash(hash) {
		return nil, true
	}
	dir, name, _, _, ok := a.commitRepoOf(wt)
	if !ok {
		return nil, true
	}
	key := dir + "\x00" + hash
	now := a.now()
	a.commits.mu.Lock()
	e, have := a.commits.named[key]
	a.commits.mu.Unlock()
	if have && (len(e.commits) > 0 || now.Sub(e.at) < namedMissAge) {
		return e.commits, true
	}
	r := a.gitAt(dir)
	a.readOnce("named\x00"+key, func() func() {
		c, err := findCommitAt(context.Background(), r, hash, name)
		var found []gitdiff.Commit
		var amb gitdiff.AmbiguousCommitError
		switch {
		case err == nil:
			found = []gitdiff.Commit{c}
		case errors.As(err, &amb):
			found = amb.Matches
		}
		return func() {
			if a.commits.named == nil || len(a.commits.named) > 256 {
				a.commits.named = map[string]namedEntry{}
			}
			a.commits.named[key] = namedEntry{commits: found, at: now}
		}
	})
	if have {
		return e.commits, true
	}
	return nil, false
}
