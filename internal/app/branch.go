package app

import (
	"context"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type branchEntry struct {
	key          string
	info         gitdiff.BranchInfo
	loaded       bool
	busy         bool
	again        bool
	changes      gitdiff.Changes
	insights     review.Insights
	rank         *rankInput
	rankedGen    int
	bases        []string
	diffs        map[string]gitdiff.FileDiff
	reading      map[string]bool
	baseFiles    map[string]baseFile
	readingBase  map[string]bool
	checking     bool
	head, remote string
}

type branchCache struct {
	mu   sync.Mutex
	byWT map[core.ID]*branchEntry
}

func (c *branchCache) get(wt core.ID) *branchEntry {
	if c.byWT == nil {
		c.byWT = map[core.ID]*branchEntry{}
	}
	e, ok := c.byWT[wt]
	if !ok {
		e = &branchEntry{diffs: map[string]gitdiff.FileDiff{}, reading: map[string]bool{}, baseFiles: map[string]baseFile{}, readingBase: map[string]bool{}}
		c.byWT[wt] = e
	}
	return e
}

func (a *App) BranchInfo(wt core.ID) (gitdiff.BranchInfo, bool) {
	if a.noGitAt(wt) {
		return gitdiff.BranchInfo{}, false
	}
	a.branches.mu.Lock()
	e := a.branches.get(wt)
	info, loaded, start := e.info, e.loaded, !e.loaded && !e.busy
	a.branches.mu.Unlock()
	if start {
		a.readBranch(wt)
	}
	return info, loaded
}

func (a *App) BranchChanges(wt core.ID) (gitdiff.Changes, bool) {
	a.branches.mu.Lock()
	defer a.branches.mu.Unlock()
	e := a.branches.get(wt)
	return e.changes, e.loaded && e.info.Err == "" && !e.info.IsBase
}

func (a *App) BranchInsights(wt core.ID) (review.Insights, bool) {
	a.branches.mu.Lock()
	defer a.branches.mu.Unlock()
	e := a.branches.get(wt)
	return e.insights, e.loaded
}

func (a *App) BranchBases(wt core.ID) []string {
	a.branches.mu.Lock()
	defer a.branches.mu.Unlock()
	return a.branches.get(wt).bases
}

func (a *App) BranchDiff(wt core.ID, path string) (gitdiff.FileDiff, bool) {
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return gitdiff.FileDiff{}, false
	}
	a.branches.mu.Lock()
	e := a.branches.get(wt)
	d, have := e.diffs[path]
	start := !have && !e.reading[path] && e.loaded && e.info.Err == "" && !e.info.IsBase
	if start {
		e.reading[path] = true
	}
	key, point := e.key, e.info.Point
	a.branches.mu.Unlock()
	if start {
		a.background(func() {
			d, err := gitdiff.RangeDiff(context.Background(), a.gitAt(dir), point.MergeBase, point.Head, path)
			a.post(func() {
				a.branches.mu.Lock()
				defer a.branches.mu.Unlock()
				e := a.branches.get(wt)
				delete(e.reading, path)
				if err == nil && e.key == key {
					e.diffs[path] = d
				}
			})
		})
	}
	return d, have
}

type baseFile struct {
	text    string
	missing bool
	skip    bool
}

const maxBaseFile = 4 << 20

func (a *App) BranchBaseFile(wt core.ID, path string) (text string, missing, ok bool) {
	if a.noGitAt(wt) {
		return "", false, false
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return "", false, false
	}
	a.branches.mu.Lock()
	e := a.branches.get(wt)
	if !e.loaded {
		start := !e.busy
		a.branches.mu.Unlock()
		if start {
			a.readBranch(wt)
		}
		return "", false, false
	}
	if e.info.Err != "" || e.info.IsBase {
		a.branches.mu.Unlock()
		return "", false, false
	}
	f, have := e.baseFiles[path]
	start := !have && !e.readingBase[path]
	if start {
		e.readingBase[path] = true
	}
	key, point := e.key, e.info.Point
	old := path
	for _, cf := range e.changes.Files {
		if cf.Path == path && cf.OldPath != "" {
			old = cf.OldPath
		}
	}
	a.branches.mu.Unlock()
	if start {
		a.background(func() {
			b, missing, err := gitdiff.ShowBytes(a.Files, context.Background(), a.gitAt(dir), dir, point.MergeBase, old)
			a.post(func() {
				a.branches.mu.Lock()
				defer a.branches.mu.Unlock()
				e := a.branches.get(wt)
				delete(e.readingBase, path)
				if e.key == key {
					e.baseFiles[path] = baseFile{text: string(b), missing: missing, skip: err != nil || len(b) > maxBaseFile}
				}
			})
		})
	}
	return f.text, f.missing, have && !f.skip
}

func (a *App) readBranch(wtID core.ID) {
	if a.noGitAt(wtID) {
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	a.branches.mu.Lock()
	e := a.branches.get(wtID)
	if e.busy {
		e.again = true
		a.branches.mu.Unlock()
		return
	}
	e.busy = true
	a.branches.mu.Unlock()
	dir := expandHome(a.Files, wt.Path)
	chosen := wt.PR.Branch.Base
	root := ""
	if sp, _, ok := a.worktreeOf(wtID); ok {
		root = sp.Path
	}
	rules, gen := a.reviewRules(), a.rankGen
	a.background(func() {
		setup := rules.withSpace(a.Files, root)
		def := worktree.DefaultBranch(a.gitAt(dir))
		base := chosen
		if base == "" {
			base = def
		}
		info := gitdiff.BranchInfo{Branch: wt.Branch, Base: base, Default: def}
		var ch gitdiff.Changes
		var ins review.Insights
		var in *rankInput
		bases := a.Worktrees.Branches(dir)
		ctx, r := context.Background(), a.gitAt(dir)
		head, _ := gitdiff.Head(ctx, r)
		remote := gitdiff.RemoteHead(ctx, r, pushTarget(wt, wt.Branch))
		switch {
		case wt.Branch == base:
			info.IsBase = true
		default:
			p, err := gitdiff.BranchBase(ctx, r, base)
			if err != nil {
				info.Err = upperFirst(gitWhy("", err))
				break
			}
			info.Point = p
			info.Commits, _ = gitdiff.CommitsAhead(ctx, r, p.MergeBase, p.Head)
			ch, err = gitdiff.RangeChanges(ctx, r, p.MergeBase, p.Head)
			if err != nil {
				info.Err = upperFirst(gitWhy("", err))
				break
			}
			info.Files = len(ch.Files)
			for _, f := range ch.Files {
				if f.Added > 0 {
					info.Added += f.Added
				}
				if f.Deleted > 0 {
					info.Deleted += f.Deleted
				}
			}
			info.OnRemote, info.Pushed = remote != "", remote != "" && remote == p.Head
			in = rankRange(a.Files, ctx, r, dir, ch, p.MergeBase, p.Head)
			ins = in.rank(setup)
		}
		key := info.Base + "\x00" + info.Point.MergeBase + "\x00" + info.Point.Head + "\x00" + info.Err
		a.post(func() {
			a.branches.mu.Lock()
			e := a.branches.get(wtID)
			e.busy = false
			if e.key != key {
				e.diffs = map[string]gitdiff.FileDiff{}
				e.reading = map[string]bool{}
				e.baseFiles = map[string]baseFile{}
				e.readingBase = map[string]bool{}
			}
			e.key, e.info, e.loaded, e.changes, e.insights, e.bases = key, info, true, ch, ins, bases
			e.rank, e.head, e.remote, e.rankedGen = in, head, remote, gen
			again := e.again
			e.again = false
			a.branches.mu.Unlock()
			if again {
				a.readBranch(wtID)
			}
			if gen < a.rankGen {
				a.rerank(root)
			}
		})
	})
}

func rankRange(fsys files.FS, ctx context.Context, r git.Repo, dir string, ch gitdiff.Changes, base, head string) *rankInput {
	hist, err := gitdiff.History(ctx, r, time.Now().AddDate(-1, 0, 0))
	if err != nil {
		hist = map[string]gitdiff.PathHistory{}
	}
	return rangeInput(fsys, ctx, r, dir, ch, base, head, hist)
}

func (a *App) checkBranch(wtID core.ID) {
	if a.noGitAt(wtID) {
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	a.branches.mu.Lock()
	e, seen := a.branches.byWT[wtID]
	if !seen || !e.loaded || e.busy || e.checking {
		a.branches.mu.Unlock()
		return
	}
	e.checking = true
	info, lastHead, lastRemote := e.info, e.head, e.remote
	a.branches.mu.Unlock()
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		moved := false
		if head, err := gitdiff.Head(ctx, r); err == nil && head != lastHead {
			moved = true
		}
		if !info.IsBase && info.Err == "" {
			if p, err := gitdiff.BranchBase(ctx, r, info.Base); err == nil && p.MergeBase != info.Point.MergeBase {
				moved = true
			}
		}
		if gitdiff.RemoteHead(ctx, r, pushTarget(wt, wt.Branch)) != lastRemote {
			moved = true
		}
		a.post(func() {
			a.branches.mu.Lock()
			a.branches.get(wtID).checking = false
			a.branches.mu.Unlock()
			if moved {
				a.readBranch(wtID)
			}
		})
	})
}
