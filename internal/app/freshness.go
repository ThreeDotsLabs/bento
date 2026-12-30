package app

import (
	"context"
	"errors"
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
	FreshRead       = time.Minute
	FreshFetch      = 10 * time.Minute
	FreshFetchRetry = 30 * time.Second
)

type freshEntry struct {
	f        core.Freshness
	readAt   time.Time
	head     string
	busy     bool
	space    core.ID
	again    bool
	due      bool
	checkKey string
	place    string
	missed   bool
}

type freshSpace struct {
	tried, fetchedAt  time.Time
	fetchErr          string
	fetchLine         string
	local             string
	fetchFails        int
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
	reading int
}

func (c *freshCache) setBusy(e *freshEntry, busy bool) {
	if e.busy != busy {
		if busy {
			c.reading++
		} else {
			c.reading--
		}
	}
	e.busy = busy
}

func (c *freshCache) headOf(id core.ID) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.wt(id).head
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
	f, start := e.f, !e.f.Known && !e.busy && !e.missed
	if start && a.fresh.reading > 0 && wt != a.State.ActiveWorktreeID {
		e.due, start = true, false
	}
	if e.place != "" {
		f.StackWhy = a.stackWhyKnown(e.place)
	}
	if e.space != "" {
		s := a.fresh.space(e.space)
		f.Local = s.local
		if f.Known {
			f.FetchedAt, f.FetchErr, f.FetchLine = s.fetchedAt, s.fetchErr, s.fetchLine
		}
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
	if a.State.RemEnvUnreached(wt) && !a.State.RemEnvGone(wt) {
		a.fresh.mu.Lock()
		e := a.fresh.wt(wtID)
		e.readAt, e.due, e.missed = a.now(), false, true
		a.fresh.mu.Unlock()
		return
	}
	a.fresh.mu.Lock()
	e := a.fresh.wt(wtID)
	if e.busy {
		e.again = true
		a.fresh.mu.Unlock()
		return
	}
	a.fresh.setBusy(e, true)
	e.due, e.space = false, sp.ID
	e.place = a.State.MachineName(wt.RemEnv)
	s := a.fresh.space(sp.ID)
	merged := s.merged
	fetchedAt, fetchErr := s.fetchedAt, s.fetchErr
	keptKey, kept := e.checkKey, e.f.Check
	a.fresh.mu.Unlock()
	at := a.State.WorktreePlace(wt)
	dir := expandHome(a.Files, wt.Path)
	place := a.State.MachineName(wt.RemEnv)
	sync, onRemEnv := a.remEnvMainSyncOf(expandHome(a.Files, sp.Path), wt)
	started := a.now()
	a.background(func() {
		ctx := context.Background()
		if onRemEnv {
			if err := a.syncRemEnvMain(ctx, sync); err != nil {
				a.logHostMain(wt, err)
			}
		}
		a.finishStacks(ctx, sp.ID, wt, at, dir)
		a.offerOwnOpen(ctx, wt, dir)
		a.offerMainCut(ctx, wt, dir)
		st := a.readStanding(ctx, sp.ID, wt, at, dir, wt.PR.Branch.BaseBranch(), merged, fetchedAt, fetchErr)
		a.readUncommitted(ctx, dir, &st)
		st.f.StackWhy = a.stackWhyKnown(place)
		f, err, branch, head := st.f, st.err, st.branch, st.head
		key, checking := "", false
		if err == nil && checkDue(f) {
			key = checkKey(st)
			if key == keptKey && kept != nil && kept.Verdict != core.PullChecking && kept.Verdict != core.PullFailed {
				f.Check = kept
			} else {
				f.Check, checking = &core.PullCheck{Verdict: core.PullChecking}, true
			}
		}
		a.post(func() {
			missed := err != nil && a.rowsMissed(wtID, err)
			a.fresh.mu.Lock()
			e := a.fresh.wt(wtID)
			if missed {
				f = e.f
			}
			f.PushedSeen = e.f.PushedSeen
			pushed := e.f.Known && f.PushedHead != e.f.PushedHead
			if pushed {
				f.PushedSeen = started
			}
			e.f, e.readAt, e.missed = f, a.now(), missed
			if !checking {
				e.checkKey = key
			}
			if !missed {
				e.head = head
			}
			again := false
			if !checking {
				a.fresh.setBusy(e, false)
				again, e.again = e.again, false
			}
			a.fresh.mu.Unlock()
			if pushed && a.hasTurnWork(wtID) {
				a.refreshPulls(sp.ID)
			}
			if err == nil {
				a.checkShipStale(a.now(), wtID, head, f.PushedHead)
				if a.hasTurnWork(wtID) && f.UnpushedKnown() {
					left := core.TurnCommitsLeft{WorktreeID: wtID, Head: head, Unpushed: f.Unpushed()}
					if !f.IsBase && f.State() != core.FreshMerged {
						left.OnOrigin = min(f.PushedAhead, f.Ahead)
					}
					a.apply(a.now(), left)
				}
			}
			if err == nil && f.Landing != nil && f.Landing.Arrive == 0 {
				a.landedAway(a.now(), wtID)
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
		if !checking {
			return
		}
		check := a.checkUpdate(ctx, dir, st)
		a.post(func() {
			a.fresh.mu.Lock()
			e := a.fresh.wt(wtID)
			e.f.Check, e.checkKey = check, key
			a.fresh.setBusy(e, false)
			again := e.again
			e.again = false
			a.fresh.mu.Unlock()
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
	anyTok := a.anyTokenLocked()
	a.pulls.mu.Unlock()
	root := expandHome(a.Files, sp.Path)
	var branches []string
	for _, wt := range sp.Worktrees {
		branches = append(branches, wt.Branch)
	}
	a.background(func() {
		var fetchErr, fetchSaid, local string
		var got fetchOutcome
		fetched := false
		if fetch {
			ctx, r := context.Background(), a.gitAt(root)
			branch := worktree.DefaultBranch(r)
			a.defaults.keep(spaceID, branch)
			target := gitdiff.Origin(branch)
			got.ref = target.String()
			before, _ := r.Resolve(ctx, git.Ref(target.Ref()))
			if err := gitdiff.FetchBranch(ctx, r, target); nothingPushed(ctx, r, err) {
				fetched, local, got.err = true, core.NothingPushed, err
			} else if err != nil {
				fetchErr, local = gitSentence("Could not fetch "+got.ref, "", err), originLocal(ctx, r, branch, err)
				if local != core.NoRemote {
					fetchSaid = fetchLine(err)
				}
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
		if anyTok {
			if repo, err := a.repoOf(root); err == nil {
				f := a.forgeFor(repo)
				if tok := f.TokenOr(token); tok != "" {
					if c, cerr := f.ClientWithToken(tok); cerr == nil {
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						merged, err = c.MergedPRs(ctx, repo, branches)
						cancel()
						mergedOK = err == nil
					}
				}
			}
		}
		a.post(func() {
			a.fresh.mu.Lock()
			s := a.fresh.space(spaceID)
			s.busy = false
			if fetch {
				s.tried = a.now()
				s.fetchErr, s.fetchLine, s.local = fetchErr, fetchSaid, local
				if fetched {
					s.fetchedAt = s.tried
					s.fetchFails = 0
				} else if local == core.NoRemote {
					s.fetchFails = 0
				} else {
					s.fetchFails++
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

func nothingPushed(ctx context.Context, r git.Facts, err error) bool {
	if !errors.Is(err, git.ErrNoRemoteRef) {
		return false
	}
	refs, err := r.Refs(ctx, "refs/remotes/origin/")
	return err == nil && len(refs) == 0
}

func (a *App) firstPushed(spaceID core.ID) {
	a.fresh.mu.Lock()
	first := a.fresh.space(spaceID).local == core.NothingPushed
	a.fresh.mu.Unlock()
	if first {
		a.fetchMain(spaceID, true)
	}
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
		gitFailed(&done, "Could not fetch "+got.ref, "", got.err)
		done.Retry = core.FetchMain{SpaceID: spaceID}
		done.Progress = &core.NoticeProgress{Output: keptOutput(got.err)}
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

func (s *freshSpace) fetchWait(fetchOn bool) time.Duration {
	if !fetchOn || s.fetchFails == 0 || s.local == core.NoRemote {
		return FreshFetch
	}
	return min(FreshFetchRetry<<min(s.fetchFails-1, 5), FreshFetch)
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
		if !s.busy && now.Sub(s.tried) >= s.fetchWait(fetchOn) {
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
	fetchOn := !a.State.Settings.Freshness.FetchOff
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
		if w := s.tried.Add(s.fetchWait(fetchOn)); !s.busy && !s.tried.IsZero() && (!ok || w.Before(t)) {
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
			if !e.f.Known && !e.due {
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
		switch how {
		case core.UpdatePullBranch, core.UpdateMergeIntoBase:
			a.runUpdate(now, wtID, how)
		default:
			a.autoUpdate(now, wtID)
		}
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	a.fresh.mu.Lock()
	f := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	if how == core.UpdateAuto {
		if f.Open != "" || core.UpdateRowOf(core.UpdateRowIn{Fresh: f, Branch: wt.Branch}).Act == core.UpdateActAgent {
			return
		}
		if how = f.UpdateDue(); how == "" || how == core.UpdateRebase && len(f.Uncommitted) > 0 {
			return
		}
	}
	base := f.Base
	if base == "" {
		base = a.Worktrees.DefaultBranch(expandHome(a.Files, wt.Path))
	}
	ref := f.Ref
	if ref == "" {
		ref = "origin/" + base
	}
	u := typedUpdate{dir: expandHome(a.Files, wt.Path), ref: ref, wt: wtID, retry: core.UpdateFromMain{WorktreeID: wtID, How: how, Background: true}}
	origin := gitdiff.Origin(base)
	switch how {
	case core.UpdateRebase:
		u.how = git.Rebase
		if f.IsBase {
			u.ref, u.fetch, u.forkPoint = origin.String(), &origin, true
		}
	case core.UpdateMerge:
		u.how = git.MergeCommit
	case core.UpdateFastForward:
		u.how = git.MergeFastForward
	case core.UpdatePull:
		u.how, u.ref, u.fetch = git.MergeFastForward, origin.String(), &origin
	default:
		return
	}
	reread := func(time.Time) { a.readFreshness(wtID) }
	a.lookThenType(u, func(now time.Time, title, cmd string) {
		a.openTaskTab(now, core.NewTab{WorktreeID: wtID, Kind: core.PaneTask, Title: title, Command: cmd, Background: true}, func(now time.Time, closeTab func()) {
			reread(now)
			closeTab()
		}, reread)
	}, func(now time.Time, err error) {
		a.apply(now, core.AddNotice{Notice: a.typedRefusedNotice(wtID, u, err)})
		reread(now)
	})
}

func (a *App) freshnessSettingsChanged() {
	if a.State.Settings.Freshness.FetchOff {
		return
	}
	a.fresh.mu.Lock()
	for _, s := range a.fresh.bySpace {
		s.tried = time.Time{}
		s.fetchFails = 0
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
