package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const OutgoingFetchFor = time.Minute

func pushTarget(wt core.Worktree, branch string) gitdiff.Target {
	if wt.Push.Remote == "" {
		return gitdiff.Origin(branch)
	}
	t := wt.PushTo()
	return gitdiff.Target{Remote: t.Remote, Branch: t.Branch}
}

type pushCache struct {
	mu   sync.Mutex
	byWT map[core.ID]*pushEntry
}

type pushEntry struct {
	out        gitdiff.Outgoing
	err        string
	loaded     bool
	loading    bool
	fetchedAt  time.Time
	checking   bool
	gen        int
	listed     bool
	files      map[string][]gitdiff.File
	reading    map[string]bool
	cancel     context.CancelFunc
	notice     core.ID
	posted     bool
	line       string
	percent    int
	output     strings.Builder
	plan       gitdiff.PushPlan
	planned    bool
	steps      []core.ProgressStep
	started    time.Time
	facts      pushFacts
	wt         core.ID
	force      bool
	toTerminal bool
	check      *core.PullCheck
	checkKey   string
	dirty      []string
	bringing   core.StepWait
	bringRate  core.CountRate
	stepRate   core.CountRate
}

func (c *pushCache) get(wt core.ID) *pushEntry {
	if c.byWT == nil {
		c.byWT = map[core.ID]*pushEntry{}
	}
	e, ok := c.byWT[wt]
	if !ok {
		e = &pushEntry{files: map[string][]gitdiff.File{}, reading: map[string]bool{}}
		c.byWT[wt] = e
	}
	return e
}

func (a *App) Outgoing(wt core.ID) (gitdiff.Outgoing, bool) {
	a.pushes.mu.Lock()
	e := a.pushes.get(wt)
	out, loaded, loading := e.out, e.loaded, e.loading && !e.listed
	a.pushes.mu.Unlock()
	if loading {
		return gitdiff.Outgoing{}, false
	}
	if !loaded {
		a.readOutgoing(wt)
	}
	return out, loaded
}

func (a *App) OutgoingError(wt core.ID) string {
	a.pushes.mu.Lock()
	defer a.pushes.mu.Unlock()
	return a.pushes.get(wt).err
}

func (a *App) OutgoingFetchedAt(wt core.ID) time.Time {
	a.pushes.mu.Lock()
	defer a.pushes.mu.Unlock()
	return a.pushes.get(wt).fetchedAt
}

func (a *App) CommitFiles(wt core.ID, oid string) ([]gitdiff.File, bool) {
	a.pushes.mu.Lock()
	e := a.pushes.get(wt)
	files, ok := e.files[oid]
	start := !ok && !e.reading[oid]
	if start {
		e.reading[oid] = true
	}
	a.pushes.mu.Unlock()
	if !start {
		return files, ok
	}
	_, w, found := a.worktreeOf(wt)
	if !found {
		return nil, false
	}
	dir := expandHome(a.Files, w.Path)
	if w.RemEnv != "" {
		dir = expandHome(a.Files, macDirOf(a.State, wt))
	}
	a.background(func() {
		list, _ := gitdiff.CommitFiles(context.Background(), a.gitAt(dir), oid)
		a.post(func() {
			a.pushes.mu.Lock()
			e := a.pushes.get(wt)
			e.files[oid] = list
			delete(e.reading, oid)
			a.pushes.mu.Unlock()
		})
	})
	return nil, false
}

func (a *App) OutgoingWait(wt core.ID) (core.StepWait, bool) {
	a.pushes.mu.Lock()
	defer a.pushes.mu.Unlock()
	w := a.pushes.get(wt).bringing
	return w, w.What != ""
}

func (a *App) OutgoingChecking(wt core.ID) bool {
	a.pushes.mu.Lock()
	defer a.pushes.mu.Unlock()
	return a.pushes.get(wt).checking
}

func (a *App) readOutgoing(wtID core.ID) {
	if a.noGitAt(wtID) {
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	a.pushes.mu.Lock()
	e := a.pushes.get(wtID)
	if e.loading {
		a.pushes.mu.Unlock()
		return
	}
	e.loading, e.listed = true, false
	e.gen++
	gen := e.gen
	fetch := !a.State.Settings.PushNoCheck && a.now().Sub(e.fetchedAt) >= OutgoingFetchFor
	e.checking = fetch
	a.pushes.mu.Unlock()
	dir, target := expandHome(a.Files, wt.Path), pushTarget(wt, wt.Branch)
	macDir, checkDir := "", dir
	from := a.remoteOf(wt)
	if wt.RemEnv != "" {
		macDir = expandHome(a.Files, macDirOf(a.State, wtID))
		checkDir = macDir
		a.pushes.mu.Lock()
		e.bringRate = core.CountRate{}
		e.bringing = core.StepWait{What: "Bringing what would go out from " + from.Name, Since: a.now(),
			Unit: core.WaitBytes, Who: "ssh", Typical: a.usual().Typical(string(from.ID), usualBring), Forecast: a.usual().Forecast(string(from.ID), usualBring, a.now())}
		a.pushes.mu.Unlock()
	}
	landed := func(out gitdiff.Outgoing, err error, plan gitdiff.PushPlan, fetched time.Time, checking bool) bool {
		a.pushes.mu.Lock()
		defer a.pushes.mu.Unlock()
		e := a.pushes.get(wtID)
		if e.gen != gen {
			return false
		}
		e.loading, e.listed, e.loaded, e.out, e.err = false, false, true, out, ""
		e.plan, e.planned = plan, true
		e.checking = checking
		if err != nil {
			e.err = upperFirst(gitWhy("", err))
		}
		if !fetched.IsZero() {
			e.fetchedAt = fetched
		}
		return true
	}
	listed := func(list gitdiff.Outgoing) {
		a.pushes.mu.Lock()
		defer a.pushes.mu.Unlock()
		e := a.pushes.get(wtID)
		if e.gen != gen || !e.loading {
			return
		}
		e.listed, e.loaded, e.out, e.err = true, true, list, ""
	}
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		var out gitdiff.Outgoing
		var err error
		at := ""
		var stopped gitdiff.Stopped
		if macDir != "" {
			stopped, _ = gitdiff.ReadStopped(ctx, r)
			began := a.now()
			at, err = a.bringToMac(ctx, dir, macDir, "HEAD", func(b bringSeen) {
				a.pushes.mu.Lock()
				if e := a.pushes.get(wtID); e.gen == gen {
					e.bringing = dialogBring(e.bringing, &e.bringRate, b, from.Name, a.now())
				}
				a.pushes.mu.Unlock()
			})
			a.pushes.mu.Lock()
			if e := a.pushes.get(wtID); e.gen == gen {
				e.bringing = core.StepWait{}
			}
			a.pushes.mu.Unlock()
			if err == nil {
				a.usual().Add(string(from.ID), usualBring, a.now().Sub(began), a.now())
				r = a.gitAt(macDir)
				out, err = gitdiff.ReadOutgoingAt(ctx, r, target, at)
				out.Stopped = stopped
			}
		} else if out, err = gitdiff.ReadOutgoingList(ctx, r, target); err == nil {
			list := out
			a.post(func() { listed(list) })
			out, err = gitdiff.CountOutgoing(ctx, r, list)
		}
		plan := gitdiff.ReadPushPlan(a.Files, ctx, r, target.Remote)
		a.post(func() {
			if !landed(out, err, plan, time.Time{}, fetch) {
				return
			}
			if !fetch {
				a.checkOutgoing(wtID, out, dir, checkDir)
				return
			}
			a.background(func() {
				_ = gitdiff.FetchBranch(ctx, r, target)
				fetched := a.now()
				again, err := out, err
				switch {
				case at != "":
					again, err = gitdiff.ReadOutgoingAt(ctx, r, target, at)
					again.Stopped = stopped
				case err != nil || out.Moved(ctx, r):
					again, err = gitdiff.ReadOutgoing(ctx, r, target)
				}
				a.post(func() {
					if landed(again, err, plan, fetched, false) {
						a.checkOutgoing(wtID, again, dir, checkDir)
					}
				})
			})
		})
	})
}

type pushElsewhere string

func (e pushElsewhere) Error() string { return string(e) }

type pushStoppedError struct {
	why string
}

func (a *App) pushStoppedNotice(e pushStoppedError, n *core.Notice, wtID core.ID) {
	n.Body = e.why
}

func (e pushStoppedError) Error() string { return e.why }

func stoppedIn(ctx context.Context, r git.Facts, branch string) error {
	s, err := gitdiff.ReadStopped(ctx, r)
	if err != nil || !s.Stops() {
		return nil
	}
	return pushStoppedError{why: s.Refusal(branch)}
}

const (
	errPushRunning    pushElsewhere = "another push is running in this worktree: Retry From Here once it ends"
	errPushInTerminal pushElsewhere = "the push moved to a terminal: its task tab has the result"
	errPushGone       pushElsewhere = "the worktree is gone"
	errPullFailed     pushElsewhere = "the pull did not go through: its task tab says why"
)

type pushOptions struct {
	pullFirst, force bool
	forPR            bool
	sha              string
	target           gitdiff.Target
	lease            string
	by               string
	ended            func(now time.Time, res gitdiff.PushResult, incoming []gitdiff.OutCommit, sha string)
	checked          bool
}

func (a *App) runPush(now time.Time, wtID core.ID, opts pushOptions, then, failed func(now time.Time)) {
	refused := func(why pushElsewhere) {
		if opts.ended != nil {
			opts.ended(now, gitdiff.PushResult{Err: why}, nil, opts.sha)
		}
	}
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		refused(errPushGone)
		return
	}
	if then == nil {
		then = func(time.Time) {}
	}
	if failed == nil {
		failed = func(time.Time) {}
	}
	if _, running := a.State.RunningPush(wtID); running {
		refused(errPushRunning)
		return
	}
	actor := a.actor
	a.pushes.mu.Lock()
	e := a.pushes.get(wtID)
	out := e.out
	a.pushes.mu.Unlock()
	dir, branch := expandHome(a.Files, wt.Path), wt.Branch
	macDir := ""
	if wt.RemEnv != "" {
		macDir = expandHome(a.Files, macDirOf(a.State, wtID))
	}
	target := opts.target
	if target.Remote == "" {
		target = pushTarget(wt, branch)
	}
	sha := opts.sha
	if sha == "" && out.Branch == branch && out.Target == target {
		sha = out.Head
	}
	if sha == "" {
		sha = "HEAD"
	}
	opts.target = target
	if opts.pullFirst && !opts.checked {
		a.background(func() {
			stopped := stoppedIn(context.Background(), a.gitAt(dir), branch)
			a.post(func() {
				now := a.now()
				if stopped == nil {
					opts.checked = true
					a.runPush(now, wtID, opts, then, failed)
					return
				}
				defer a.acting(actor)()
				if opts.ended != nil {
					opts.ended(now, gitdiff.PushResult{Err: stopped, Output: stopped.Error()}, nil, sha)
				} else {
					n := core.Notice{Kind: core.PushKind, WorktreeID: wtID, Title: "Could not push to " + target.Remote}
					var ps pushStoppedError
					if errors.As(stopped, &ps) {
						a.pushStoppedNotice(ps, &n, wtID)
					} else {
						n.Body = errSentence(stopped)
					}
					a.apply(now, core.AddNotice{Notice: n})
				}
				failed(now)
			})
		})
		return
	}
	if opts.pullFirst && macDir == "" {
		a.pullThenPush(now, wtID, opts, then, failed)
		return
	}
	if opts.pullFirst {
		upstream := out.Upstream
		if upstream == "" {
			upstream = target.String()
		}
		u := typedUpdate{dir: dir, how: git.Rebase, ref: upstream}
		a.lookThenType(u, func(now time.Time, title, cmd string) {
			a.pullFirstTyped(now, wtID, title, cmd, opts, sha, actor, then, failed)
		}, func(now time.Time, err error) {
			defer a.acting(actor)()
			why := errors.New(a.typedRefusedRow(wtID, u, err).Err.Error())
			if opts.ended != nil {
				opts.ended(now, gitdiff.PushResult{Err: why, Output: why.Error()}, nil, sha)
			} else {
				a.apply(now, core.AddNotice{Notice: a.typedRefusedNotice(wtID, u, err)})
			}
			failed(now)
		})
		return
	}
	title := "Pushing new branch " + target.Branch + " to " + target.Remote
	if out.Upstream != "" {
		title = fmt.Sprintf("Pushing %s to %s", plural(len(out.Commits), "commit", "commits"), out.Upstream)
	}
	facts := pushFacts{what: "the branch", upstream: target.String(), remote: target.Remote}
	if n := len(out.Commits); n > 0 {
		facts.what = plural(n, "commit", "commits")
	}
	from := a.remoteOf(wt)
	facts.from = from.Name
	a.pushes.mu.Lock()
	plan, planned := e.plan, e.planned
	facts.host, facts.ssh = plan.Host, plan.SSH
	steps := plannedPushSteps(plan, facts, wtID, opts.force, now)
	if from.ID != "" {
		steps[0].Typical = a.usual().Typical(string(from.ID), usualBring)
		steps[0].Forecast = a.usual().Forecast(string(from.ID), usualBring, now)
	}
	a.pushes.mu.Unlock()
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: title, Info: true, Kind: core.PushKind, WorktreeID: wtID,
		Progress: &core.NoticeProgress{
			Line: "Starting git push", Running: true, Cancel: core.CancelPush{WorktreeID: wtID},
			Steps: slices.Clone(steps), Started: now, Opened: a.State.Settings.PushShowOutput,
		},
	}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	startedAt := now
	ctx, cancel := context.WithCancel(context.Background())
	a.pushes.mu.Lock()
	e.cancel, e.notice, e.posted, e.line, e.percent = cancel, noticeID, false, "", 0
	e.steps, e.started, e.facts, e.toTerminal = steps, now, facts, false
	e.wt, e.force = wtID, opts.force
	e.output.Reset()
	a.pushes.mu.Unlock()
	finish := a.startBusy(core.ConfirmPush{WorktreeID: wtID})
	what := gitdiff.AheadInfo{Upstream: out.Upstream}
	for _, c := range out.Commits {
		what.Subjects = append(what.Subjects, c.Subject)
	}
	changed := func(change func()) {
		a.pushes.mu.Lock()
		change()
		post := !e.posted
		e.posted = true
		a.pushes.mu.Unlock()
		if post {
			a.post(func() { a.pushProgress(wtID) })
		}
	}
	logName := a.pushLogName(wtID)
	reuse := a.ReuseDir != "" && !a.State.Settings.PushNoReuse
	a.background(func() {
		r, rd := a.gitAt(dir), context.WithoutCancel(ctx)
		if !planned {
			plan := gitdiff.ReadPushPlan(a.Files, rd, r, target.Remote)
			changed(func() {
				e.plan, e.planned = plan, true
				e.facts.host, e.facts.ssh = plan.Host, plan.SSH
				e.replan()
			})
		}
		if sha == "HEAD" || opts.by != "" && (out.Head != sha || out.Target != target) {
			if o, err := gitdiff.ReadOutgoingAt(rd, r, target, sha); err == nil {
				out, sha = o, o.Head
			}
		}
		pushFrom, brought := git.Remotes(r), stoppedIn(rd, r, branch)
		pushDir, pushRepo := dir, r
		var bringTook time.Duration
		if brought == nil && macDir != "" {
			var oid string
			began := a.now()
			if oid, brought = a.bringToMac(ctx, dir, macDir, sha, func(b bringSeen) {
				at := a.now()
				changed(func() { e.bringMoved(b, at) })
			}); brought == nil {
				pushDir, pushRepo = macDir, a.gitAt(macDir)
				pushFrom, sha = pushRepo, oid
				a.usual().Add(string(from.ID), usualBring, a.now().Sub(began), a.now())
			}
			at := a.now()
			bringTook = at.Sub(began)
			changed(func() { e.bringEnded(at, brought) })
		}
		res := gitdiff.PushResult{Err: brought}
		if brought != nil {
			res.Output = brought.Error()
			res.Cancelled = ctx.Err() != nil
		} else {
			hooks := gitHooks(rd, sp, pushRepo, pushDir)
			res = gitdiff.RunPush(ctx, pushFrom, gitdiff.Push{Sha: sha, Target: target, Force: opts.force, Lease: opts.lease, HooksPath: hooks}, gitdiff.PushWatch{
				Line: func(line string) {
					at := a.now()
					changed(func() {
						e.line = line
						if p, ok := gitdiff.ParsePushProgress(line); ok {
							e.percent = p.Percent
						}
						e.output.WriteString(line)
						e.output.WriteByte('\n')
						e.lineArrived(line, at)
					})
				},
				Step: func(step gitdiff.PushStep, at time.Time) {
					changed(func() { e.stepBegan(string(step), at) })
				},
			})
		}
		var incoming []gitdiff.OutCommit
		var check *core.PullCheck
		if res.Rejected {
			_ = gitdiff.FetchBranch(rd, r, target)
			incoming, _ = gitdiff.Incoming(rd, r, sha, target.Ref())
			check = a.rejectedCheck(rd, dir, r, sha, target, incoming)
		}
		if res.Err == nil {
			_ = gitdiff.SetUpstream(rd, r, branch, target)
		}
		entry := pushLogEntry(logName, len(out.Commits), res)
		entry.Reuse = reuse
		if bringTook > 0 {
			entry.Steps[core.PushStepBring] = float64(bringTook.Round(10*time.Millisecond)) / float64(time.Second)
		}
		a.PushLog.Record(entry)
		a.post(func() {
			defer a.acting(actor)()
			cancel()
			a.pushes.mu.Lock()
			e.cancel = nil
			e.fetchedAt = a.now()
			toTerminal := e.toTerminal
			e.toTerminal = false
			a.pushes.mu.Unlock()
			now := a.now()
			finish(res.Err != nil)
			if toTerminal {
				_ = a.Dispatch(now, core.DismissNotice{ID: noticeID})
				if opts.ended != nil {
					opts.ended(now, gitdiff.PushResult{Err: errPushInTerminal}, nil, sha)
				}
				return
			}
			if res.Err == nil {
				a.count(func(u *reportpb.Usage) { u.Shipping.Pushed++ })
				a.apply(now, core.SetPushTarget{WorktreeID: wtID, Target: core.PushTarget{Remote: target.Remote, Branch: target.Branch}})
				if opts.by != "" {
					a.notePush(now, wtID, pendingPush{by: opts.by})
				}
			} else if opts.ended == nil && !res.Cancelled {
				a.Analytics.Error(a.actorCtx(), counted(res.Err, pushFailed(res)))
			}
			a.pushEnded(now, wtID, opts, res, incoming, check, what)
			if opts.ended != nil {
				opts.ended(now, res, incoming, sha)
			}
			if res.Err == nil && !opts.forPR && opts.by == "" {
				a.apply(now, core.ShowPushed{WorktreeID: wtID, Pushed: pushedOf(branch, target, out, startedAt, pushEndedAt(res, now))})
			}
			a.readOutgoing(wtID)
			if res.Err != nil {
				failed(now)
				return
			}
			a.refreshChanges(wtID)
			a.readFreshness(wtID)
			if sp, ok := a.State.SpaceOfWorktree(wtID); ok {
				a.firstPushed(sp.ID)
			}
			then(now)
		})
	})
}

func pushedOf(branch string, target gitdiff.Target, out gitdiff.Outgoing, started, ended time.Time) core.Pushed {
	p := core.Pushed{Branch: branch, Upstream: out.Upstream, Uncounted: out.Uncounted, At: ended, Took: ended.Sub(started)}
	if p.Upstream == "" {
		p.Upstream = target.String()
	}
	for _, c := range out.Commits {
		p.Commits = append(p.Commits, core.PushedCommit{OID: c.OID, Short: c.Short, Subject: c.Subject, Files: c.Files, Added: c.Added, Deleted: c.Deleted})
	}
	return p
}

func pushEndedAt(res gitdiff.PushResult, now time.Time) time.Time {
	if k := len(res.Steps); k > 0 {
		return res.Steps[k-1].End
	}
	return now
}

func (a *App) pushProgress(wtID core.ID) {
	a.pushes.mu.Lock()
	e := a.pushes.get(wtID)
	e.posted = false
	id, line, percent, output := e.notice, e.line, e.percent, e.output.String()
	steps, started := slices.Clone(e.steps), e.started
	a.pushes.mu.Unlock()
	n, ok := a.notice(id)
	if !ok || n.Progress == nil || !n.Progress.Running {
		return
	}
	n.Progress = &core.NoticeProgress{
		Line: line, Percent: percent, Output: output, Running: true, Cancel: n.Progress.Cancel, Opened: n.Progress.Opened,
		Steps: steps, Started: started,
	}
	a.apply(a.now(), core.UpdateNotice{Notice: n})
}

func (a *App) pushEnded(now time.Time, wtID core.ID, opts pushOptions, res gitdiff.PushResult, incoming []gitdiff.OutCommit, check *core.PullCheck, what gitdiff.AheadInfo) {
	a.pushes.mu.Lock()
	e := a.pushes.get(wtID)
	id, started, facts := e.notice, e.started, e.facts
	steps := endedPushSteps(e.steps, res, facts)
	a.pushes.mu.Unlock()
	n, ok := a.notice(id)
	if !ok {
		return
	}
	branch := ""
	if _, wt, ok := a.worktreeOf(wtID); ok {
		branch = wt.Branch
	}
	ended := now
	if k := len(res.Steps); k > 0 {
		ended = res.Steps[k-1].End
	}
	done := core.Notice{ID: n.ID, Kind: core.PushKind, WorktreeID: wtID, Progress: &core.NoticeProgress{
		Output: res.Output, Percent: 100, Steps: steps, Started: started, Ended: ended,
	}}
	var retry core.Command = core.ConfirmPush{WorktreeID: wtID, Force: opts.force}
	if card, row, ok := a.State.NoticeRow(n); ok && opts.by != "" && res.Err != nil {
		done.Row, retry = row.ID, core.RetryCardFrom{CardID: card.ID, ItemID: row.ID, At: now}
	}
	switch {
	case res.Err == nil && opts.by != "":
		_ = a.Dispatch(now, core.DismissNotice{ID: n.ID})
		return
	case res.Err == nil:
		pushed := pushedNotice(branch, what, now)
		done.Title, done.Body, done.BodyList, done.Info, done.Until = pushed.Title, pushed.Body, pushed.BodyList, true, pushed.Until
		if !opts.forPR && opts.by == "" {
			a.offerPRAfterPush(now, wtID, what, &done)
			if label, url := a.pushWebLink(wtID); url != "" {
				done.Actions = append(done.Actions, core.NoticeAction{Label: label, Cmd: core.OpenURL{URL: url}, Quiet: true})
			}
		}
	case res.Cancelled:
		done.Title, done.Body = "Push cancelled", facts.upstream+" did not move."
		if res.Stopped == gitdiff.PushRemote {
			done.Body = "Whatever git had written to origin stays there."
		}
		done.Retry = retry
	case res.Rejected:
		behind := len(incoming)
		done.Title = rejectedTitle(opts.target, branch, behind)
		done.Reason, done.ReasonBy = rejectedLine(res.Output), "git"
		conflicts := check != nil && check.Verdict == core.PullConflicts
		if conflicts {
			done.Actions = append(done.Actions, a.pushFixConflicts(wtID, opts.target.String()))
		}
		if a.worktreeHasAgent(wtID) {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Send to " + a.worktreeAgentName(wtID), Plain: true,
				Cmd: core.SendToAgent{WorktreeID: wtID, Text: rejectedPrompt(branch, opts.target.String(), res.Output)}})
		}
		done.Actions = append(done.Actions,
			core.NoticeAction{Label: "Pull and Retry", Cmd: core.ConfirmPush{WorktreeID: wtID, PullFirst: true}, Plain: conflicts},
			core.NoticeAction{Label: forcePushLabel, Cmd: askForcePush(wtID, opts.target.String(), incoming), InDots: true},
		)

	case errors.As(res.Err, new(pushStoppedError)):
		var ps pushStoppedError
		errors.As(res.Err, &ps)
		done.Title, done.Retry = "Could not push to "+opts.target.Remote, retry
		a.pushStoppedNotice(ps, &done, wtID)
	case res.Stopped == gitdiff.PushHook:
		done.Title, done.Body = "Your pre-push hook stopped the push", "Nothing was sent."
		if a.worktreeHasAgent(wtID) {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Send to " + a.worktreeAgentName(wtID), Cmd: core.SendToAgent{WorktreeID: wtID, Text: hookPrompt(branch, res.Output)}})
		}
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Run in Terminal", Cmd: core.PushInTerminal{WorktreeID: wtID, Force: opts.force}, Plain: len(done.Actions) > 0})
		done.Retry = retry
		done.Progress.Opened = true
	default:
		title := "Could not push to " + opts.target.Remote
		if res.Stopped == gitdiff.PushRemote {
			title = opts.target.Remote + " refused the push"
		}
		gitFailed(&done, title, res.Output, res.Err)
		done.Retry = retry
		a.signInWays(&done, wtID, opts, gitText(res.Output, res.Err))
		if why := refusedAgain(res, opts.target); why != "" {
			done.Retry, done.Body = nil, why
		}
		done.Progress.Opened = true
	}
	a.apply(now, core.UpdateNotice{Notice: done})
}

func (a *App) signInWays(n *core.Notice, wtID core.ID, opts pushOptions, out string) {
	signedIn := a.currentToken() != ""
	next := pushSignInNext(out, signedIn)
	if next == "" {
		return
	}
	n.Body = next
	switch pushSignInWay(out) {
	case core.StopWaySignIn:
		if !signedIn {
			n.Actions = append(n.Actions, core.NoticeAction{Label: core.GitHubSignInLabel, Cmd: core.GitHubLogin{}})
		}
	case core.StopWayTerminal:
		n.Actions = append(n.Actions, core.NoticeAction{Label: "Run in Terminal", Cmd: core.PushInTerminal{WorktreeID: wtID, Force: opts.force}})
	}
}

func refusedAgain(res gitdiff.PushResult, target gitdiff.Target) string {
	var rej *git.RejectedError
	switch {
	case res.ProtectedBranch:
		return target.String() + " is a protected branch: pushing again is refused the same way until its rules allow this push."
	case errors.As(res.Err, &rej) && rej.Why == git.RemoteHook:
		return "Pushing again is refused the same way until what " + target.Remote + " said is fixed."
	}
	return ""
}

const forcePushLabel = "Force Push…"

func rejectedTitle(target gitdiff.Target, branch string, behind int) string {
	why := target.Remote + " has commits that " + branch + " doesn't"
	if behind > 0 {
		why = fmt.Sprintf("%s has %s that %s doesn't", target.Remote, plural(behind, "commit", "commits"), branch)
	}
	return "The push to " + target.String() + " was refused: " + why
}

func rejectedLine(output string) string {
	for _, l := range strings.Split(output, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "! [rejected]") {
			return strings.Join(strings.Fields(t), " ")
		}
	}
	return said.Why(output)
}

func rejectedPrompt(branch, target, output string) string {
	return fmt.Sprintf("My push of %s to %s was refused: it has commits %s doesn't. Bring them in (pull with a rebase, or merge), keep what both sides did, then push again. git said:\n\n%s", branch, target, branch, rejectedLine(output))
}

func askForcePush(wtID core.ID, upstream string, incoming []gitdiff.OutCommit) core.AskForcePush {
	ask := core.AskForcePush{WorktreeID: wtID, Upstream: upstream}
	for _, c := range incoming {
		ask.Commits = append(ask.Commits, core.OriginCommit{Short: c.Short, Subject: c.Subject, Author: c.Author, When: c.When})
	}
	return ask
}

func (a *App) notice(id core.ID) (core.Notice, bool) {
	for _, n := range a.State.Notices {
		if n.ID == id {
			return n, true
		}
	}
	return core.Notice{}, false
}

func (a *App) cancelPush(wtID core.ID) {
	a.pushes.mu.Lock()
	cancel := a.pushes.get(wtID).cancel
	a.pushes.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) pullFirstTyped(now time.Time, wtID core.ID, title, cmd string, opts pushOptions, sha string, actor analytics.Actor, then, failed func(time.Time)) {
	a.openTaskOr(now, wtID, title, cmd, func(now time.Time) {
		defer a.acting(actor)()
		a.readOutgoing(wtID)
		next := pushOptions{forPR: opts.forPR, target: opts.target, by: opts.by, ended: opts.ended}
		if opts.sha != "" {
			next.sha = "HEAD"
		}
		a.runPush(now, wtID, next, then, failed)
	}, func(now time.Time) {
		defer a.acting(actor)()
		a.readOutgoing(wtID)
		if opts.ended != nil {
			opts.ended(now, gitdiff.PushResult{Err: errPullFailed}, nil, sha)
		}
		failed(now)
	})
}
