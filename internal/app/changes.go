package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

const ChangesPoll = 10 * time.Second

const DoneNoticeFor = 10 * time.Second

type worktreeChanges struct {
	changes        gitdiff.Changes
	loaded         bool
	loading        bool
	again          bool
	then, thenNext []func()
	readAt         time.Time
	failed         bool
	err            error
	diffs          map[string]gitdiff.FileDiff
	reading        map[string]bool
	unread         map[string]*failedRead
	last           map[string]gitdiff.FileDiff
	head           string
	commit         string
	missed         map[string]bool
	place          commitPlace
	insights       Insights
	insightsOK     bool
	insightsBusy   bool
	insightsAgain  bool
	repo           *insightsCache
	rank           *rankInput
	rankedGen      int
	stale, asked   bool
}

type changesCache struct {
	mu      sync.Mutex
	byWT    map[core.ID]*worktreeChanges
	results chan func()
	pacing  core.ID
}

func (c *changesCache) get(wt core.ID) *worktreeChanges {
	if c.byWT == nil {
		c.byWT = map[core.ID]*worktreeChanges{}
	}
	w, ok := c.byWT[wt]
	if !ok {
		w = &worktreeChanges{diffs: map[string]gitdiff.FileDiff{}, reading: map[string]bool{}}
		c.byWT[wt] = w
	}
	return w
}

func (a *App) Changes(wt core.ID) (gitdiff.Changes, bool) {
	if a.noGitAt(wt) {
		return gitdiff.Changes{}, false
	}
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	ch, loaded, start := w.changes, w.loaded, !w.loaded && !w.loading && !w.failed
	w.asked = w.asked || w.stale
	if start {
		w.loading = true
	}
	a.changes.mu.Unlock()
	if start {
		a.readChanges(wt)
	}
	return ch, loaded
}

func (a *App) Diff(wt core.ID, path string) (gitdiff.FileDiff, bool) {
	if a.noGitAt(wt) {
		return gitdiff.FileDiff{}, false
	}
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	d, ok := w.diffs[path]
	last := w.unread[path]
	start := !ok && !w.reading[path] && (last == nil || !a.stillFailed(last, "", a.viewDir(wt, 0)))
	if start {
		w.reading[path] = true
	}
	if !ok {
		d, ok = w.last[path]
	}
	a.changes.mu.Unlock()
	if start {
		a.readDiff(wt, path, last)
	}
	return d, ok
}

func (a *App) HeadMessage(wt core.ID) string {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	return a.changes.get(wt).head
}

func (a *App) refreshChanges(wt core.ID) {
	if a.noGitAt(wt) {
		return
	}
	a.checkBranch(wt)
	a.staleHeads(wt)
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	if w.loading {
		w.again = true
		a.changes.mu.Unlock()
		return
	}
	w.loading = true
	a.changes.mu.Unlock()
	a.readChanges(wt)
}

func (a *App) refreshThen(wt core.ID, fn func()) {
	if a.noGitAt(wt) {
		fn()
		return
	}
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	if w.loading {
		w.thenNext = append(w.thenNext, fn)
	} else {
		w.then = append(w.then, fn)
	}
	a.changes.mu.Unlock()
	a.refreshChanges(wt)
}

func (a *App) changesFresh(wt core.ID) bool {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	w := a.changes.get(wt)
	return w.loaded && !w.loading && !w.stale
}

func (a *App) worktreeDir(wt core.ID) (string, bool) {
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == wt {
				return expandHome(a.Files, w.Path), true
			}
		}
	}
	return "", false
}

func (a *App) readChanges(wt core.ID) {
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	w.stale, w.asked = false, false
	a.changes.mu.Unlock()
	sp, _, _ := a.worktreeOf(wt)
	dir, ok := a.worktreeDir(wt)
	if !ok || a.noGitAt(wt) {
		a.changes.mu.Lock()
		w := a.changes.get(wt)
		w.loading = false
		done := append(w.then, w.thenNext...)
		w.then, w.thenNext = nil, nil
		a.changes.mu.Unlock()
		for _, fn := range done {
			fn()
		}
		return
	}
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		ch, err := gitdiff.Status(ctx, r)
		commit := ch.Head
		var head, parent string
		if commit != "" {
			head, parent, _ = gitdiff.LastCommit(ctx, r)
		}
		a.changes.mu.Lock()
		before := a.changes.get(wt).commit
		a.changes.mu.Unlock()
		committed := before != "" && commit != before && parent == before
		place := a.commitWhere(sp, dir)
		gone := err != nil && a.folderGone(dir)
		a.post(func() {
			if now, ok := a.worktreeDir(wt); ok && now != dir {
				a.readChanges(wt)
				return
			}
			_, cur, known := a.worktreeOf(wt)
			going := !known || cur.Removing || gone && a.isSetAside(cur)
			a.changes.mu.Lock()
			w := a.changes.get(wt)
			w.loading = false
			say := err != nil && !w.failed && !going
			w.failed, w.err, w.readAt = err != nil, err, a.now()
			if err == nil {
				candidates := w.missed
				switch {
				case committed:
					candidates = untrackedPaths(w.changes)
				case commit != w.commit:
					candidates = nil
				}
				w.missed = notCommitted(cur.Changes, candidates, ch)
				w.changes, w.loaded, w.head, w.place, w.commit = ch, true, head, place, commit
				last := make(map[string]gitdiff.FileDiff, len(w.diffs))
				for _, f := range ch.Files {
					if d, ok := w.diffs[f.Path]; ok {
						last[f.Path] = d
					} else if d, ok := w.last[f.Path]; ok {
						last[f.Path] = d
					}
				}
				w.last = last
				w.diffs = map[string]gitdiff.FileDiff{}
				w.reading = map[string]bool{}
				w.unread = nil
			}
			again := w.again
			w.again = false
			done := w.then
			w.then, w.thenNext = w.thenNext, nil
			a.changes.mu.Unlock()
			if say {
				a.apply(a.now(), core.AddNotice{Notice: a.unreadNotice(sp, cur, gone, err)})
			}
			if err == nil {
				a.dirtyFromChanges(wt, ch)
				a.readInsights(wt, ch)
				a.readDiskBlobs(wt)
				a.readIdentities()
				a.checkShipDisk(wt, ch)
				a.forgetUserEdits(wt, ch)
			}
			for _, fn := range done {
				fn()
			}
			if again {
				a.refreshChanges(wt)
			}
		})
	})
}

func (a *App) unreadNotice(sp core.Space, w core.Worktree, gone bool, err error) core.Notice {
	title := "Could not read changes of " + w.DisplayName() + " in " + sp.Name
	if gone {
		return core.Notice{Title: title, Body: "Its folder isn't there: " + tildePath(a.Files, w.Path)}
	}
	n := core.Notice{}
	gitFailed(&n, title, "", err)
	return n
}

func (a *App) folderGone(dir string) bool {
	_, err := a.Files.Lstat(dir)
	return errors.Is(err, fs.ErrNotExist)
}

func (a *App) isSetAside(wt core.Worktree) bool {
	return slices.ContainsFunc(a.State.SetAside, func(f core.SetAsideFolder) bool { return f.RemEnv == wt.RemEnv && f.Path == wt.Path })
}

func (a *App) forgetUserEdits(wtID core.ID, ch gitdiff.Changes) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok || len(wt.UserEdited) == 0 {
		return
	}
	var gone []string
	for _, p := range wt.UserEdited {
		if !slices.ContainsFunc(ch.Files, func(f gitdiff.File) bool { return f.Path == p }) {
			gone = append(gone, p)
		}
	}
	if len(gone) > 0 {
		a.apply(a.now(), core.ForgetUserEdits{WorktreeID: wtID, Paths: gone})
	}
}

func (a *App) readDiff(wt core.ID, path string, last *failedRead) {
	if a.noGitAt(wt) {
		return
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return
	}
	side := gitdiff.AgainstHead
	if a.State.Settings.ChangesStaged {
		side = gitdiff.Unstaged
	}
	read := a.startViewRead("", dir, last)
	a.background(func() {
		d, err := gitdiff.Diff(context.Background(), a.gitAt(dir), path, side)
		a.post(func() {
			failed := a.viewReadFailed(read, err)
			a.changes.mu.Lock()
			w := a.changes.get(wt)
			delete(w.reading, path)
			if err == nil {
				w.diffs[path] = d
				delete(w.unread, path)
			} else {
				if w.unread == nil {
					w.unread = map[string]*failedRead{}
				}
				w.unread[path] = failed
			}
			a.changes.mu.Unlock()
		})
	})
}

func (a *App) NotInLastCommit(wt core.ID) map[string]bool {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	return a.changes.get(wt).missed
}

func untrackedPaths(ch gitdiff.Changes) map[string]bool {
	out := map[string]bool{}
	for _, f := range ch.Files {
		if f.Kind == gitdiff.Untracked {
			out[f.Path] = true
		}
	}
	return out
}

func notCommitted(c core.Changes, candidates map[string]bool, after gitdiff.Changes) map[string]bool {
	var out map[string]bool
	for _, f := range after.Files {
		if f.Kind != gitdiff.Untracked || !candidates[f.Path] || !review.Ticked(c, f) {
			continue
		}
		if out == nil {
			out = map[string]bool{}
		}
		out[f.Path] = true
	}
	return out
}

func (a *App) ChangesLoading(wt core.ID) bool {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	return a.changes.get(wt).loading
}

func (a *App) background(f func()) {
	if a.Background != nil {
		a.Background(f)
		return
	}
	crash.Go("working in the background", f)
}

func (a *App) post(f func()) {
	a.changes.results <- f
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) postIfRoom(f func()) bool {
	select {
	case a.changes.results <- f:
		if a.OnOutput != nil {
			a.OnOutput()
		}
		return true
	default:
		return false
	}
}

func (a *App) tickChanges(now time.Time) {
	a.reverts.prune(a.State.Notices, now)
	for {
		select {
		case f := <-a.changes.results:
			f()
			continue
		default:
		}
		break
	}
	a.tickStaleChanges()
	wt, ok := a.State.ActiveWorktree()
	if !ok {
		return
	}
	a.changes.mu.Lock()
	w := a.changes.get(wt.ID)
	due := (w.loaded || w.failed) && !w.loading && now.Sub(w.readAt) >= ChangesPoll
	a.changes.mu.Unlock()
	if due {
		a.refreshChanges(wt.ID)
	}
}

func (a *App) nextChangesPoll() (time.Time, bool) {
	wt, ok := a.State.ActiveWorktree()
	if !ok {
		return time.Time{}, false
	}
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	w := a.changes.get(wt.ID)
	if !w.loaded && !w.failed || w.loading {
		return time.Time{}, false
	}
	return w.readAt.Add(ChangesPoll), true
}

func (a *App) selectionOf(wt core.Worktree) gitdiff.Selection {
	if wt.Changes.Pinned != nil {
		sel := pinnedSelection(wt.Changes)
		live := a.liveSelection(wt)
		for p, fs := range sel {
			if fs.All {
				if l, ok := live[p]; ok {
					sel[p] = l
				}
			}
		}
		return sel
	}
	return a.liveSelection(wt)
}

func (a *App) liveSelection(wt core.Worktree) gitdiff.Selection {
	a.changes.mu.Lock()
	ch := a.changes.get(wt.ID).changes
	a.changes.mu.Unlock()
	sel := gitdiff.Selection{}
	for _, f := range ch.Files {
		if !review.Ticked(wt.Changes, f) {
			continue
		}
		fs := gitdiff.FileSelection{All: true}
		if off := wt.Changes.UntickedHunks[f.Path]; len(off) > 0 {
			d, ok := a.changes.get(wt.ID).diffs[f.Path]
			if !ok {
				d, _ = gitdiff.Diff(context.Background(), a.gitAt(expandHome(a.Files, wt.Path)), f.Path, gitdiff.AgainstHead)
			}
			fs = gitdiff.FileSelection{Hunks: map[string]bool{}}
			unticked := map[string]bool{}
			for _, id := range off {
				unticked[id] = true
			}
			for _, h := range d.Hunks {
				if !unticked[h.ID] {
					fs.Hunks[h.ID] = true
				}
			}
			if len(fs.Hunks) == 0 {
				continue
			}
		}
		sel[f.Path] = fs
		if fs.All && f.OldPath != "" {
			sel[f.OldPath] = gitdiff.FileSelection{All: true}
		}
	}
	return sel
}

func pinnedSelection(c core.Changes) gitdiff.Selection {
	sel := gitdiff.Selection{}
	for _, p := range c.Pinned {
		if slices.Contains(c.Unticked, p.Path) {
			continue
		}
		switch {
		case p.Blob != "" || p.Gone:
			sel[p.Path] = gitdiff.FileSelection{Blob: p.Blob, Mode: p.Mode, Gone: p.Gone}
		default:
			sel[p.Path] = gitdiff.FileSelection{All: true}
		}
	}
	return sel
}

func commitMessageFile(fsys files.FS, message string) (string, error) {
	f, err := fsys.CreateTemp("", "bento-commit-*.txt")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(message)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return f.Name(), err
}

func stagedPaths(ctx context.Context, r git.Changes) []string {
	ch, err := r.Status(ctx, git.StatusOptions{})
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range ch.Files {
		if f.Staged {
			out = append(out, f.Path)
		}
	}
	return out
}

func pushedNotice(branch string, what gitdiff.AheadInfo, now time.Time) core.Notice {
	title := "Pushed new branch " + branch + " to origin"
	if what.Upstream != "" {
		title = fmt.Sprintf("Pushed %s to %s", plural(len(what.Subjects), "commit", "commits"), what.Upstream)
	}
	if len(what.Subjects) == 0 {
		return core.Notice{Title: title, Body: "Everything was up to date.", Info: true, Until: now.Add(DoneNoticeFor)}
	}
	rows := what.Subjects
	if len(rows) > 3 {
		rows = append(rows[:3:3], "and "+plural(len(what.Subjects)-3, "more commit", "more commits"))
	}
	return core.Notice{Title: title, Body: strings.Join(rows, "\n"), BodyList: len(rows), Info: true, Until: now.Add(DoneNoticeFor)}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func subject(message string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	return first
}

func (a *App) worktreeOf(id core.ID) (core.Space, core.Worktree, bool) {
	w, ok := a.State.Worktree(id)
	if !ok {
		return core.Space{}, core.Worktree{}, false
	}
	sp, ok := a.State.SpaceOfWorktree(id)
	return sp, w, ok
}

func (a *App) changesAction(now time.Time, ev core.ChangesActionRequested) {
	a.changesActionThen(ev, nil)
}

func (a *App) changesActionThen(ev core.ChangesActionRequested, then func(error)) {
	if ev.Action == core.ActionRollback {
		a.rollbackThen(ev, then)
		return
	}
	if then == nil {
		then = func(error) {}
	}
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		then(errors.New("the worktree is gone"))
		return
	}
	dir := expandHome(a.Files, wt.Path)
	finish := a.startBusy(core.ChangesAction{WorktreeID: ev.WorktreeID, Paths: ev.Paths})
	actor := a.actor
	a.background(func() {
		err := runChangesAction(a.Files, context.Background(), a.gitAt(dir), ev)
		a.post(func() {
			defer a.acting(actor)()
			finish(err != nil)
			if err != nil {
				n := core.Notice{}
				gitFailed(&n, changesActionName(ev.Action)+" failed", "", err)
				a.apply(a.now(), core.AddNotice{Notice: n})
			} else {
				a.count(filesAction(ev.Action))
			}
			a.refreshChanges(wt.ID)
			then(err)
		})
	})
}

func changesActionName(k core.ChangesActionKind) string {
	switch k {
	case core.ActionTrack:
		return "Add to Git"
	case core.ActionUntrack:
		return "Keep on Disk"
	case core.ActionIgnore:
		return "Add to .gitignore"
	case core.ActionExclude:
		return "Ignore for Me"
	}
	return "Rollback"
}

func runChangesAction(fsys files.FS, ctx context.Context, r git.Repo, ev core.ChangesActionRequested) error {
	switch ev.Action {
	case core.ActionTrack:
		return gitdiff.Track(ctx, r, ev.Paths)
	case core.ActionUntrack:
		return gitdiff.Untrack(ctx, r, ev.Paths)
	case core.ActionIgnore:
		for _, p := range ev.Paths {
			if err := gitdiff.Ignore(fsys, ctx, r, p); err != nil {
				return err
			}
		}
	case core.ActionExclude:
		for _, p := range ev.Paths {
			if err := gitdiff.Exclude(fsys, ctx, r, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *App) refreshIfLoaded(wt core.ID) {
	a.changes.mu.Lock()
	loaded := a.changes.get(wt).loaded
	a.changes.mu.Unlock()
	if loaded {
		a.refreshChanges(wt)
	}
}

func (a *App) staleIfLoaded(wt core.ID) {
	if active, ok := a.State.ActiveWorktree(); ok && active.ID == wt {
		a.refreshIfLoaded(wt)
		return
	}
	a.changes.mu.Lock()
	if w, ok := a.changes.byWT[wt]; ok && w.loaded {
		w.stale, w.asked = true, false
	}
	a.changes.mu.Unlock()
}

func (a *App) refreshLoadedChanges() {
	active, hasActive := a.State.ActiveWorktree()
	now := false
	a.changes.mu.Lock()
	for id, w := range a.changes.byWT {
		switch {
		case !w.loaded:
		case hasActive && id == active.ID:
			now = true
		default:
			w.stale, w.asked = true, false
		}
	}
	a.changes.mu.Unlock()
	if now {
		a.refreshChanges(active.ID)
	}
}

func (a *App) tickStaleChanges() {
	if !a.windowFocused {
		return
	}
	a.changes.mu.Lock()
	id, ok := a.nextStaleChanges()
	if ok {
		w := a.changes.byWT[id]
		w.stale, w.asked = false, false
		a.changes.pacing = id
	}
	a.changes.mu.Unlock()
	if ok {
		a.refreshChanges(id)
	}
}

func (a *App) nextStaleChanges() (core.ID, bool) {
	if w, ok := a.changes.byWT[a.changes.pacing]; ok && w.loading {
		return "", false
	}
	var id core.ID
	var oldest time.Time
	found := false
	for wid, w := range a.changes.byWT {
		if !w.stale || !w.asked || w.loading {
			continue
		}
		if !found || w.readAt.Before(oldest) {
			id, oldest, found = wid, w.readAt, true
		}
	}
	return id, found
}

func (a *App) nextStaleWake() (time.Time, bool) {
	if !a.windowFocused {
		return time.Time{}, false
	}
	a.changes.mu.Lock()
	_, ok := a.nextStaleChanges()
	a.changes.mu.Unlock()
	if !ok {
		return time.Time{}, false
	}
	return a.now(), true
}

type Insights = review.Insights

type insightsCache struct {
	head       string
	history    map[string]gitdiff.PathHistory
	paths      map[string]struct{}
	attributes []review.Pattern
	loadedAt   time.Time
}

const insightsCacheAge = 10 * time.Minute

func newInsightsCache(head string, walk map[string]gitdiff.PathHistory, attributes []review.Pattern, changed []gitdiff.File, now time.Time) *insightsCache {
	c := &insightsCache{head: head, history: map[string]gitdiff.PathHistory{}, paths: make(map[string]struct{}, len(changed)), attributes: attributes, loadedAt: now}
	for _, f := range changed {
		c.paths[f.Path] = struct{}{}
		if h, ok := walk[f.Path]; ok {
			c.history[f.Path] = h
		}
	}
	return c
}

func (c *insightsCache) covers(head string, changed []gitdiff.File, now time.Time) bool {
	if c == nil || c.head != head || now.Sub(c.loadedAt) > insightsCacheAge {
		return false
	}
	for _, f := range changed {
		if _, ok := c.paths[f.Path]; !ok {
			return false
		}
	}
	return true
}

func (a *App) Insights(wt core.ID) (Insights, bool) {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	w := a.changes.get(wt)
	return w.insights, w.insightsOK
}

func (a *App) readInsights(wt core.ID, ch gitdiff.Changes) {
	if a.noGitAt(wt) {
		return
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return
	}
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	if w.insightsBusy {
		w.insightsAgain = true
		a.changes.mu.Unlock()
		return
	}
	w.insightsBusy = true
	cache := w.repo
	a.changes.mu.Unlock()
	root := ""
	if sp, _, ok := a.worktreeOf(wt); ok {
		root = sp.Path
	}
	rules, gen := a.reviewRules(), a.rankGen
	a.background(func() {
		setup := rules.withSpace(a.Files, root)
		ctx, r := context.Background(), a.gitAt(dir)
		head := ch.Head
		if now := a.now(); !cache.covers(head, ch.Files, now) {
			hist, err := gitdiff.HistoryAt(ctx, r, head, now.AddDate(-1, 0, 0))
			if err != nil {
				hist = map[string]gitdiff.PathHistory{}
			}
			attrs := []review.Pattern(nil)
			if cache != nil && cache.head == head && now.Sub(cache.loadedAt) <= insightsCacheAge {
				attrs = cache.attributes
			} else {
				attrs = loadGitattributes(a.Files, ctx, r, dir)
			}
			cache = newInsightsCache(head, hist, attrs, ch.Files, now)
		}
		in := worktreeInput(a.Files, ctx, r, dir, ch, cache)
		ins := in.rank(setup)
		a.post(func() {
			a.changes.mu.Lock()
			w := a.changes.get(wt)
			w.insights, w.insightsOK, w.insightsBusy = ins, true, false
			w.repo, w.rank, w.rankedGen = cache, in, gen
			again := w.insightsAgain
			w.insightsAgain = false
			cur := w.changes
			a.changes.mu.Unlock()
			if again {
				a.readInsights(wt, cur)
			} else {
				a.readBranchDisk(wt)
			}
			if gen < a.rankGen {
				a.rerank(root)
			}
		})
	})
}
