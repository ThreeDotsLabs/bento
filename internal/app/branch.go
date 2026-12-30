package app

import (
	"context"
	"errors"
	"strings"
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
	tally        *gitdiff.Tally
	insights     review.Insights
	rank         *rankInput
	rankedGen    int
	bases        []string
	diffs        map[string]gitdiff.FileDiff
	reading      map[string]bool
	failed       map[string]*failedRead
	baseFiles    map[string]baseFile
	readingBase  map[string]bool
	checking     bool
	noBase       bool
	head, remote string
	all          allList
	disk         diskList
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
	st := a.diskStatusOf(wt)
	a.branches.mu.Lock()
	e := a.branches.get(wt)
	info, loaded, start := e.info, e.loaded, !e.loaded && !e.busy
	e.tellDisk(st, &info)
	a.branches.mu.Unlock()
	if start {
		a.readBranch(wt)
	}
	return info, loaded
}

func (a *App) BranchChanges(wt core.ID, list core.BranchList) (gitdiff.Changes, bool) {
	if list.OnDisk() {
		l, ok := a.branchOnDisk(wt, list)
		return l.changes, ok
	}
	a.branches.mu.Lock()
	defer a.branches.mu.Unlock()
	e := a.branches.get(wt)
	return e.changes, e.loaded && e.info.Err == ""
}

func (a *App) BranchInsights(wt core.ID, list core.BranchList) (review.Insights, bool) {
	if list.OnDisk() {
		l, ok := a.branchOnDisk(wt, list)
		return l.insights, ok
	}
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

func (a *App) BranchDiff(wt core.ID, list core.BranchList, path string) (gitdiff.FileDiff, bool) {
	if list.OnDisk() {
		return a.branchDiskDiff(wt, list, path)
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return gitdiff.FileDiff{}, false
	}
	a.branches.mu.Lock()
	e := a.branches.get(wt)
	d, have := e.diffs[path]
	last := e.failed[path]
	start := !have && !e.reading[path] && e.loaded && e.info.Err == "" && e.info.Point.Ref != "" && !a.stillFailed(last, e.key, dir)
	if start {
		e.reading[path] = true
	}
	key, point := e.key, e.info.Point
	a.branches.mu.Unlock()
	if start {
		read := a.startViewRead(key, dir, last)
		a.background(func() {
			d, err := gitdiff.RangeDiff(context.Background(), a.gitAt(dir), point.MergeBase, point.Head, path)
			a.post(func() {
				failed := a.viewReadFailed(read, err)
				a.branches.mu.Lock()
				defer a.branches.mu.Unlock()
				e := a.branches.get(wt)
				delete(e.reading, path)
				switch {
				case e.key != key:
				case err == nil:
					e.diffs[path] = d
					delete(e.failed, path)
				default:
					if e.failed == nil {
						e.failed = map[string]*failedRead{}
					}
					e.failed[path] = failed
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
	return a.forkFile(wt, path, false)
}

func (a *App) BranchForkText(wt core.ID, path string) (text string, missing, ok bool) {
	return a.forkFile(wt, path, true)
}

func (a *App) forkFile(wt core.ID, path string, onBase bool) (text string, missing, ok bool) {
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
	if e.info.Err != "" || e.info.IsBase && !onBase {
		a.branches.mu.Unlock()
		return "", false, false
	}
	if e.info.Point.Ref == "" {
		a.branches.mu.Unlock()
		text, ok := a.HeadText(wt, path)
		return text, false, ok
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
	chosen, local := wt.PR.Branch.Base, wt.PR.Branch.BaseLocal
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
		info.IsBase = wt.Branch != "" && wt.Branch == strings.TrimPrefix(base, "origin/")
		info.Local = local && !info.IsBase
		info.HasLocal, info.HasOrigin = gitdiff.Copies(ctx, r, def)
		p, err := branchPoint(ctx, r, info)
		noBase := errors.As(err, new(gitdiff.NoBaseError))
		switch {
		case err != nil && !info.IsBase:
			info.Err = upperFirst(gitWhy("", err))
		case p.Ref == "":
		default:
			info.Point = p
			info.Commits, _ = gitdiff.CommitsAhead(ctx, r, p.MergeBase, p.Head)
			ch, err = gitdiff.RangeChanges(ctx, r, p.MergeBase, p.Head)
			if err != nil {
				info.Err = upperFirst(gitWhy("", err))
				break
			}
			t := ch.Tally()
			info.Files, info.Added, info.Deleted = t.Files, t.Added, t.Deleted
			info.OnRemote, info.Pushed = remote != "", remote != "" && remote == p.Head
			in = rankRange(a.Files, ctx, r, dir, ch, p.MergeBase, p.Head)
			ins = in.rank(setup)
		}
		key := info.Base + "\x00" + info.Point.Ref + "\x00" + info.Point.MergeBase + "\x00" + info.Point.Head + "\x00" + info.Err
		a.post(func() {
			a.branches.mu.Lock()
			e := a.branches.get(wtID)
			e.busy = false
			if e.key != key {
				e.diffs = map[string]gitdiff.FileDiff{}
				e.reading = map[string]bool{}
				e.failed = nil
				e.baseFiles = map[string]baseFile{}
				e.readingBase = map[string]bool{}
			}
			if e.loaded && (e.info.Base != info.Base || e.info.Point.Ref != info.Point.Ref) {
				e.dropAll()
			}
			t := ch.Tally()
			e.key, e.info, e.loaded, e.changes, e.tally, e.insights, e.bases = key, info, true, ch, &t, ins, bases
			e.rank, e.head, e.remote, e.rankedGen = in, head, remote, gen
			e.noBase = noBase
			e.all.recount.wanted++
			e.disk.recount.wanted++
			again := e.again
			e.again = false
			a.branches.mu.Unlock()
			if again {
				a.readBranch(wtID)
			} else {
				a.readBranchDisk(wtID)
			}
			if gen < a.rankGen {
				a.rerank(root)
			}
		})
	})
}

func branchPoint(ctx context.Context, r git.Facts, info gitdiff.BranchInfo) (gitdiff.BranchPoint, error) {
	switch {
	case info.IsBase:
		return gitdiff.OriginPoint(ctx, r, strings.TrimPrefix(info.Base, "origin/"))
	case info.Local:
		return gitdiff.LocalPoint(ctx, r, info.Base)
	}
	return gitdiff.BranchBase(ctx, r, info.Base)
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
	info, noBase, lastHead, lastRemote := e.info, e.noBase, e.head, e.remote
	a.branches.mu.Unlock()
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		moved := false
		if head, err := gitdiff.Head(ctx, r); err == nil && head != lastHead {
			moved = true
		}
		p, err := branchPoint(ctx, r, info)
		switch {
		case err == nil && (noBase || p.Ref != info.Point.Ref || p.MergeBase != info.Point.MergeBase):
			moved = true
		case errors.As(err, new(gitdiff.NoBaseError)) && !noBase:
			moved = true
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
