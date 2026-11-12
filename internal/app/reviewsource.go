package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const repoFilesTTL = time.Minute

type repoFiles struct {
	tracked    []string
	attributes []review.Pattern
	loaded     bool
	loading    bool
	readAt     time.Time
	counts     map[string]review.Matches
	pending    []string
	counting   bool
	files      map[string]review.MatchedFiles
	listing    map[string]bool
}

type repoCache struct {
	mu     sync.Mutex
	byRoot map[string]*repoFiles
}

func (c *repoCache) get(root string) *repoFiles {
	if c.byRoot == nil {
		c.byRoot = map[string]*repoFiles{}
	}
	r, ok := c.byRoot[root]
	if !ok {
		r = &repoFiles{counts: map[string]review.Matches{}, files: map[string]review.MatchedFiles{}, listing: map[string]bool{}}
		c.byRoot[root] = r
	}
	return r
}

func (a *App) repo(root string) (repoFiles, bool) {
	dir := expandPath(a.Files, root)
	a.repos.mu.Lock()
	r := a.repos.get(dir)
	start := !r.loading && (!r.loaded || a.now().Sub(r.readAt) > repoFilesTTL)
	if start {
		r.loading = true
	}
	snapshot := *r
	a.repos.mu.Unlock()
	if start {
		a.background(func() {
			var tracked []string
			if worktree.GitAt(a.Files, dir) {
				tracked, _ = gitdiff.TrackedFiles(context.Background(), a.gitAt(dir))
			}
			attrs := loadGitattributes(a.Files, context.Background(), a.gitAt(dir), dir)
			a.post(func() {
				a.repos.mu.Lock()
				defer a.repos.mu.Unlock()
				r := a.repos.get(dir)
				r.tracked, r.attributes, r.loaded, r.loading, r.readAt = tracked, attrs, true, false, a.now()
				r.counts = map[string]review.Matches{}
				r.files = map[string]review.MatchedFiles{}
			})
		})
	}
	return snapshot, snapshot.loaded
}

func (a *App) RepoPatterns(root string) ([]review.Pattern, bool) {
	r, ok := a.repo(root)
	return r.attributes, ok
}

func (a *App) PatternMatches(root, glob string) (review.Matches, bool) {
	r, ok := a.repo(root)
	if !ok {
		return review.Matches{}, false
	}
	if m, ok := r.counts[glob]; ok {
		return m, true
	}
	dir := expandPath(a.Files, root)
	a.repos.mu.Lock()
	cur := a.repos.get(dir)
	if slices.Contains(cur.pending, glob) {
		a.repos.mu.Unlock()
		return review.Matches{}, false
	}
	cur.pending = append(cur.pending, glob)
	start := !cur.counting
	cur.counting = true
	tracked := cur.tracked
	a.repos.mu.Unlock()
	if start {
		a.countPatterns(dir, tracked)
	}
	return review.Matches{}, false
}

func (a *App) countPatterns(dir string, tracked []string) {
	a.background(func() {
		for {
			a.repos.mu.Lock()
			r := a.repos.get(dir)
			if len(r.pending) == 0 {
				r.counting = false
				a.repos.mu.Unlock()
				return
			}
			glob := r.pending[0]
			r.pending = r.pending[1:]
			a.repos.mu.Unlock()
			var m review.Matches
			if g, err := review.ParseGlob(glob); err == nil {
				m = review.CountMatches(g, tracked, 3)
			}
			a.post(func() {
				a.repos.mu.Lock()
				defer a.repos.mu.Unlock()
				a.repos.get(dir).counts[glob] = m
			})
		}
	})
}

func (a *App) MatchedFiles(root, glob string) (review.MatchedFiles, bool) {
	r, ok := a.repo(root)
	if !ok {
		return review.MatchedFiles{}, false
	}
	if m, ok := r.files[glob]; ok {
		return m, true
	}
	dir := expandPath(a.Files, root)
	a.repos.mu.Lock()
	cur := a.repos.get(dir)
	if cur.listing[glob] {
		a.repos.mu.Unlock()
		return review.MatchedFiles{}, false
	}
	cur.listing[glob] = true
	tracked, readAt := cur.tracked, cur.readAt
	a.repos.mu.Unlock()
	a.background(func() {
		var m review.MatchedFiles
		if g, err := review.ParseGlob(glob); err == nil {
			m.Paths = review.MatchAll(g, tracked)
			for _, p := range m.Paths[:min(len(m.Paths), review.HeaderCap)] {
				if h := review.GeneratedHeader(a.Files, filepath.Join(dir, filepath.FromSlash(p))); h != "" {
					if m.Headers == nil {
						m.Headers = map[string]string{}
					}
					m.Headers[p] = h
				}
			}
		}
		a.post(func() {
			a.repos.mu.Lock()
			defer a.repos.mu.Unlock()
			r := a.repos.get(dir)
			delete(r.listing, glob)
			if r.readAt.Equal(readAt) {
				r.files[glob] = m
			}
		})
	})
	return review.MatchedFiles{}, false
}

func (a *App) PathFacts(root, path string) (header string, symlink bool) {
	file := filepath.Join(expandPath(a.Files, root), filepath.FromSlash(path))
	if fi, err := a.Files.Lstat(file); err == nil {
		symlink = fi.Mode()&os.ModeSymlink != 0
	}
	return review.GeneratedHeader(a.Files, file), symlink
}

func (a *App) ExplainPath(root, path string) review.Verdict {
	r, _ := a.repo(root)
	setup := a.reviewRules().withSpace(a.Files, root)
	header, symlink := a.PathFacts(root, path)
	return review.Explain(setup.patterns(r.attributes), setup.cfg, path, header, symlink)
}

func (a *App) editSpaceReviews(ev core.SpaceReviewEditsRequested) error {
	for _, e := range ev.Edits {
		if err := a.editSpaceReview(core.SpaceReviewEditRequested{Path: ev.Path, Edit: e}); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) editSpaceReview(ev core.SpaceReviewEditRequested) error {
	return spacesettings.WriteReview(a.Files, expandPath(a.Files, ev.Path), ev.Edit)
}
