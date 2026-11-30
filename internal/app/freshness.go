package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const (
	FreshRead  = time.Minute
	FreshFetch = 10 * time.Minute
)

type freshEntry struct {
	f      core.Freshness
	readAt time.Time
	busy   bool
	space  core.ID
	again  bool
	due    bool
}

type freshSpace struct {
	tried, fetchedAt  time.Time
	fetchErr          string
	local             string
	busy              bool
	again, againFetch bool
	told              core.ID
	thens             []func(fetchOutcome)
	merged            map[string]forge.MergedPR
}

type freshCache struct {
	mu      sync.Mutex
	byWT    map[core.ID]*freshEntry
	bySpace map[core.ID]*freshSpace
}

func (c *freshCache) wt(id core.ID) *freshEntry {
	if c.byWT == nil {
		c.byWT = map[core.ID]*freshEntry{}
	}
	e, ok := c.byWT[id]
	if !ok {
		e = &freshEntry{}
		c.byWT[id] = e
	}
	return e
}

func (c *freshCache) space(id core.ID) *freshSpace {
	if c.bySpace == nil {
		c.bySpace = map[core.ID]*freshSpace{}
	}
	s, ok := c.bySpace[id]
	if !ok {
		s = &freshSpace{}
		c.bySpace[id] = s
	}
	return s
}

func (a *App) Freshness(wt core.ID) (core.Freshness, bool) {
	if a.noGitAt(wt) {
		return core.Freshness{}, false
	}
	a.fresh.mu.Lock()
	e := a.fresh.wt(wt)
	f, start := e.f, !e.f.Known && !e.busy
	if e.space != "" {
		f.Local = a.fresh.space(e.space).local
	}
	a.fresh.mu.Unlock()
	if start {
		a.readFreshness(wt)
	}
	return f, f.Known
}

func (a *App) readFreshness(wtID core.ID) {
	if a.noGitAt(wtID) {
		return
	}
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	a.fresh.mu.Lock()
	e := a.fresh.wt(wtID)
	if e.busy {
		e.again = true
		a.fresh.mu.Unlock()
		return
	}
	e.busy, e.due, e.space = true, false, sp.ID
	s := a.fresh.space(sp.ID)
	merged := s.merged
	fetchedAt, fetchErr := s.fetchedAt, s.fetchErr
	a.fresh.mu.Unlock()
	dir := expandHome(a.Files, wt.Path)
	chosen := wt.PR.Branch.Base
	a.background(func() {
		base := chosen
		if base == "" {
			base = worktree.DefaultBranch(a.gitAt(dir))
			a.defaults.keep(sp.ID, base)
		}
		ctx, r := context.Background(), a.gitAt(dir)
		branch := wt.Branch
		h, err := r.Head(ctx)
		if err == nil && h.Branch != "" {
			branch = h.Branch
		}
		pr, hasPR := merged[branch]
		f := core.Freshness{Known: true, Base: base, IsBase: branch == base, FetchedAt: fetchedAt, FetchErr: fetchErr}
		var g gitdiff.Freshness
		if err == nil {
			g, err = gitdiff.ReadFreshness(ctx, r, h.Oid, branch, base, pushTarget(wt, branch))
		}
		if err != nil {
			f.Err = err.Error()
		} else {
			f.Ref = shortRef(g.Main)
			f.Ahead, f.Behind, f.Contained, f.OwnCommits = g.Ahead, g.Behind, g.Contained, g.OwnCommits
			f.Pushed, f.PushedHead, f.PushedAhead, f.PushedAt = g.Pushed, g.PushedHead, g.PushedAhead, g.PushedAt
			if g.Behind > 0 {
				if commits, err := gitdiff.Log(ctx, r, g.Head, g.Main); err == nil && len(commits) > 0 {
					f.OldestMissing = commits[len(commits)-1].When
				}
			}
			if hasPR && !f.IsBase {
				f.PR = &core.MergedPR{Number: pr.Number, Title: pr.Title, MergedAt: pr.MergedAt, By: pr.MergedBy, URL: pr.URL,
					HeadMatches: pr.HeadOID != "" && (g.Head == pr.HeadOID || slices.Contains(pr.Commits, g.Head) || gitdiff.IsAncestor(ctx, r, g.Head, pr.HeadOID))}
			}
		}
		head := g.Head
		a.post(func() {
			a.fresh.mu.Lock()
			e := a.fresh.wt(wtID)
			e.f, e.readAt, e.busy = f, a.now(), false
			again := e.again
			e.again = false
			a.fresh.mu.Unlock()
			if err == nil {
				a.checkShipStale(a.now(), wtID, head, f.PushedHead)
			}
			if f.State() == core.FreshMerged && f.PR != nil && !f.PR.MergedAt.IsZero() {
				a.apply(a.now(), core.PRSettled{WorktreeID: wtID, At: f.PR.MergedAt})
			}
			if f.PR != nil {
				a.mergedRemoval(a.now(), wtID, f)
			}
			if branch != wt.Branch {
				a.apply(a.now(), core.SetWorktreeBranch{ID: wtID, Branch: branch})
				a.fetchMain(sp.ID, false)
			}
			if again {
				a.readFreshness(wtID)
			}
		})
	})
}

func shortRef(ref string) string {
	for _, p := range []string{"refs/remotes/", "refs/heads/"} {
		if len(ref) > len(p) && ref[:len(p)] == p {
			return ref[len(p):]
		}
	}
	return ref
}

func (a *App) readSpaceFreshness(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	active, _ := a.State.ActiveWorktree()
	onScreen := false
	a.fresh.mu.Lock()
	for _, wt := range sp.Worktrees {
		a.fresh.wt(wt.ID).due = true
		onScreen = onScreen || wt.ID == active.ID
	}
	a.fresh.mu.Unlock()
	if onScreen {
		a.readFreshness(active.ID)
	}
}

func (a *App) fetchMain(spaceID core.ID, fetch bool) {
	if a.noGitIn(spaceID) {
		return
	}
	sp, ok := a.State.Space(spaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	a.fresh.mu.Lock()
	s := a.fresh.space(spaceID)
	if s.busy {
		s.again = true
		s.againFetch = s.againFetch || fetch
		a.fresh.mu.Unlock()
		return
	}
	s.busy = true
	if fetch {
		s.tried = a.now()
	}
	a.fresh.mu.Unlock()
	a.pulls.mu.Lock()
	token := a.pulls.token
	a.pulls.mu.Unlock()
	root := expandHome(a.Files, sp.Path)
	var branches []string
	for _, wt := range sp.Worktrees {
		branches = append(branches, wt.Branch)
	}
	a.background(func() {
		var fetchErr, local string
		var got fetchOutcome
		fetched := false
		if fetch {
			ctx, r := context.Background(), a.gitAt(root)
			branch := worktree.DefaultBranch(r)
			a.defaults.keep(spaceID, branch)
			target := gitdiff.Origin(branch)
			got.ref = target.String()
			before, _ := r.Resolve(ctx, git.Ref(target.Ref()))
			if err := gitdiff.FetchBranch(ctx, r, target); err != nil {
				fetchErr, local = err.Error(), originLocal(ctx, r, branch, err)
				got.err = err
			} else {
				fetched = true
				if was := before[git.Ref(target.Ref())]; was != "" {
					if n, err := gitdiff.CommitsAhead(ctx, r, string(was), target.Ref()); err == nil {
						got.incoming, got.counted = n, true
					}
				}
			}
		}
		var merged map[string]forge.MergedPR
		mergedOK := false
		if token != "" {
			if repo, err := a.repoOf(root); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				merged, err = a.hostClient(repo, token).MergedPRs(ctx, repo, branches)
				cancel()
				mergedOK = err == nil
			}
		}
		a.post(func() {
			a.fresh.mu.Lock()
			s := a.fresh.space(spaceID)
			s.busy = false
			if fetch {
				s.fetchErr, s.local = fetchErr, local
				if fetched {
					s.fetchedAt = a.now()
				}
			}
			if mergedOK {
				s.merged = merged
			}
			again, againFetch := s.again, s.againFetch
			s.again, s.againFetch = false, false
			told := core.ID("")
			var thens []func(fetchOutcome)
			if fetch {
				told, s.told = s.told, ""
				thens, s.thens = s.thens, nil
			}
			a.fresh.mu.Unlock()
			if told != "" {
				a.fetchTold(told, spaceID, got)
				if got.err != nil && len(thens) == 0 {
					a.endedFor(analytics.You, analytics.WrapFailure(got.err, mainFetchFailed(got.err)))
				}
			}
			for _, then := range thens {
				then(got)
			}
			if again {
				a.fetchMain(spaceID, againFetch)
				return
			}
			a.readSpaceFreshness(spaceID)
		})
	})
}

type fetchOutcome struct {
	ref      string
	err      error
	incoming int
	counted  bool
}

func (a *App) fetchByHand(now time.Time, spaceID core.ID) {
	a.fetchByHandThen(now, spaceID, nil)
}

func (a *App) fetchByHandThen(now time.Time, spaceID core.ID, then func(fetchOutcome)) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.NoGit || len(sp.Worktrees) == 0 {
		if then != nil {
			then(fetchOutcome{err: errors.New("the space has no git checkout to fetch in")})
		}
		return
	}
	a.withDefaultBranch(spaceID, expandHome(a.Files, sp.Path), func(branch string) {
		a.fetchByHandOf(a.now(), spaceID, "origin/"+branch, then)
	})
}

func (a *App) fetchByHandOf(now time.Time, spaceID core.ID, ref string, then func(fetchOutcome)) {
	if _, ok := a.State.Space(spaceID); !ok {
		if then != nil {
			then(fetchOutcome{err: errors.New("the space is gone")})
		}
		return
	}
	a.fresh.mu.Lock()
	running := a.fresh.space(spaceID).told
	if then != nil {
		a.fresh.space(spaceID).thens = append(a.fresh.space(spaceID).thens, then)
	}
	a.fresh.mu.Unlock()
	if _, shown := a.notice(running); shown {
		return
	}
	for _, n := range a.State.Notices {
		if n.Kind == core.FetchKind && n.SpaceID == spaceID {
			a.apply(now, core.DismissNotice{ID: n.ID})
		}
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: "Fetching " + ref, Info: true, Kind: core.FetchKind, SpaceID: spaceID,
		Progress: &core.NoticeProgress{Running: true, Started: now, Steps: []core.ProgressStep{
			{Kind: string(gitdiff.UpdateFetch), Name: "Fetch " + ref, State: core.StepNow, Start: now},
		}},
	}})
	a.fresh.mu.Lock()
	a.fresh.space(spaceID).told = a.State.Notices[len(a.State.Notices)-1].ID
	a.fresh.mu.Unlock()
	a.fetchMain(spaceID, true)
}

func (a *App) fetchTold(id, spaceID core.ID, got fetchOutcome) {
	running, shown := a.notice(id)
	if !shown || running.Progress == nil {
		return
	}
	now, started := a.now(), running.Progress.Started
	step := core.ProgressStep{Kind: string(gitdiff.UpdateFetch), Name: "Fetch " + got.ref, State: core.StepDone, Start: started, End: now}
	done := core.Notice{ID: id, Kind: core.FetchKind, SpaceID: spaceID}
	switch {
	case got.err != nil:
		step.State = core.StepFailed
		done.Title, done.Body, done.Retry = "Could not fetch "+got.ref, lastGitLine(got.err.Error()), core.FetchMain{SpaceID: spaceID}
		done.Progress = &core.NoticeProgress{Output: got.err.Error()}
	default:
		done.Title, done.Info, done.Until = "Fetched "+got.ref, true, now.Add(DoneNoticeFor)
		done.Progress = &core.NoticeProgress{}
		switch {
		case !got.counted:
		case got.incoming == 0:
			step.Sub = "nothing new"
			done.Title = "Fetched " + got.ref + ": nothing new"
		default:
			step.Sub = plural(got.incoming, "new commit", "new commits")
			done.Title = "Fetched " + got.ref + ": " + step.Sub
		}
	}
	done.Progress.Steps, done.Progress.Started, done.Progress.Ended = []core.ProgressStep{step}, started, now
	a.apply(now, core.UpdateNotice{Notice: done})
}

func (a *App) readAllMerged() {
	for _, sp := range a.State.Spaces {
		a.fetchMain(sp.ID, false)
	}
}

func (a *App) tickFreshness(now time.Time) {
	if !a.windowFocused {
		return
	}
	fetchOn := !a.State.Settings.Freshness.FetchOff
	var fetch, fetchGitHub []core.ID
	var read core.ID
	var oldest time.Time
	stale, reading := false, false
	a.fresh.mu.Lock()
	for _, sp := range a.State.Spaces {
		if sp.NoGit {
			continue
		}
		s := a.fresh.space(sp.ID)
		if !s.busy && now.Sub(s.tried) >= FreshFetch {
			if fetchOn {
				fetch = append(fetch, sp.ID)
			} else {
				s.tried = now
				fetchGitHub = append(fetchGitHub, sp.ID)
			}
		}
		for _, wt := range sp.Worktrees {
			e, ok := a.fresh.byWT[wt.ID]
			if !ok {
				continue
			}
			if e.busy {
				reading = true
				continue
			}
			due := e.due || e.f.Known && now.Sub(e.readAt) >= FreshRead
			if due && (!stale || e.readAt.Before(oldest)) {
				read, oldest, stale = wt.ID, e.readAt, true
			}
		}
	}
	a.fresh.mu.Unlock()
	for _, id := range fetch {
		a.fetchMain(id, true)
	}
	for _, id := range fetchGitHub {
		a.fetchMain(id, false)
	}
	if stale && !reading {
		a.readFreshness(read)
	}
}

func (a *App) nextFreshnessWake() (time.Time, bool) {
	if !a.windowFocused {
		return time.Time{}, false
	}
	var t, read time.Time
	ok, stale, reading := false, false, false
	a.fresh.mu.Lock()
	defer a.fresh.mu.Unlock()
	for _, sp := range a.State.Spaces {
		if sp.NoGit {
			continue
		}
		s, seen := a.fresh.bySpace[sp.ID]
		if !seen {
			continue
		}
		if w := s.tried.Add(FreshFetch); !s.busy && !s.tried.IsZero() && (!ok || w.Before(t)) {
			t, ok = w, true
		}
		for _, wt := range sp.Worktrees {
			e, seen := a.fresh.byWT[wt.ID]
			if !seen {
				continue
			}
			if e.busy {
				reading = true
				continue
			}
			if !e.f.Known {
				continue
			}
			if w := e.readAt.Add(FreshRead); !stale || w.Before(read) {
				read, stale = w, true
			}
		}
	}
	if stale && !reading && (!ok || read.Before(t)) {
		t, ok = read, true
	}
	return t, ok
}

func (a *App) updateFromMain(now time.Time, wtID core.ID, how core.UpdateHow, background bool) {
	if !background {
		a.runUpdate(now, wtID, how)
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	a.fresh.mu.Lock()
	f := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	base := f.Base
	if base == "" {
		base = a.Worktrees.DefaultBranch(expandHome(a.Files, wt.Path))
	}
	ref := f.Ref
	if ref == "" {
		ref = "origin/" + base
	}
	var cmd string
	switch how {
	case core.UpdateRebase:
		cmd = "git rebase " + shellQuoteApp(ref)
	case core.UpdateMerge:
		cmd = "git merge --no-edit " + shellQuoteApp(ref)
	case core.UpdatePull:
		cmd = "git pull --ff-only origin " + shellQuoteApp(base)
	default:
		return
	}
	reread := func(time.Time) { a.readFreshness(wtID) }
	a.openTaskTab(now, core.NewTab{WorktreeID: wtID, Kind: core.PaneTask, Title: cmd, Command: cmd, Background: true}, func(now time.Time, closeTab func()) {
		reread(now)
		closeTab()
	}, reread)
}

func (a *App) freshnessSettingsChanged() {
	if a.State.Settings.Freshness.FetchOff {
		return
	}
	a.fresh.mu.Lock()
	for _, s := range a.fresh.bySpace {
		s.tried = time.Time{}
	}
	a.fresh.mu.Unlock()
}

func (a *App) OriginLocal(spaceID core.ID) string {
	a.fresh.mu.Lock()
	defer a.fresh.mu.Unlock()
	return a.fresh.space(spaceID).local
}

func (a *App) setOriginLocal(spaceID core.ID, local string) {
	a.fresh.mu.Lock()
	defer a.fresh.mu.Unlock()
	a.fresh.space(spaceID).local = local
}
