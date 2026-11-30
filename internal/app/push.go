package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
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
			e.err = err.Error()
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
		out, err := gitdiff.ReadOutgoingList(ctx, r, target)
		if err == nil {
			list := out
			a.post(func() { listed(list) })
			out, err = gitdiff.CountOutgoing(ctx, r, list)
		}
		plan := gitdiff.ReadPushPlan(a.Files, ctx, r, target.Remote)
		a.post(func() {
			if !landed(out, err, plan, time.Time{}, fetch) || !fetch {
				return
			}
			a.background(func() {
				_ = gitdiff.FetchBranch(ctx, r, target)
				fetched := a.now()
				again, err := out, err
				if err != nil || out.Moved(ctx, r) {
					again, err = gitdiff.ReadOutgoing(ctx, r, target)
				}
				a.post(func() { landed(again, err, plan, fetched, false) })
			})
		})
	})
}

type pushElsewhere string

func (e pushElsewhere) Error() string { return string(e) }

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
}

func (a *App) runPush(now time.Time, wtID core.ID, opts pushOptions, then, failed func(now time.Time)) {
	refused := func(why pushElsewhere) {
		if opts.ended != nil {
			opts.ended(now, gitdiff.PushResult{Err: why}, nil, opts.sha)
		}
	}
	_, wt, ok := a.worktreeOf(wtID)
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
	if opts.pullFirst {
		upstream := out.Upstream
		if upstream == "" {
			upstream = target.String()
		}
		cmd := "git rebase " + shellQuoteApp(upstream)
		a.openTaskOr(now, wtID, cmd, cmd, func(now time.Time) {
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
	a.pushes.mu.Lock()
	plan, planned := e.plan, e.planned
	facts.host, facts.ssh = plan.Host, plan.SSH
	steps := plannedPushSteps(plan, facts, wtID, opts.force, now)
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
		res := gitdiff.RunPush(ctx, r, gitdiff.Push{Sha: sha, Target: target, Force: opts.force, Lease: opts.lease}, gitdiff.PushWatch{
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
		var incoming []gitdiff.OutCommit
		if res.Rejected {
			_ = gitdiff.FetchBranch(rd, r, target)
			incoming, _ = gitdiff.Incoming(rd, r, sha, target.Ref())
		}
		if res.Err == nil {
			_ = gitdiff.SetUpstream(rd, r, branch, target)
		}
		entry := pushLogEntry(logName, len(out.Commits), res)
		entry.Reuse = reuse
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
			a.pushEnded(now, wtID, opts, res, incoming, what)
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

func (a *App) pushEnded(now time.Time, wtID core.ID, opts pushOptions, res gitdiff.PushResult, incoming []gitdiff.OutCommit, what gitdiff.AheadInfo) {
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
	retry := core.ConfirmPush{WorktreeID: wtID, Force: opts.force}
	switch {
	case res.Err == nil:
		pushed := pushedNotice(branch, what, now)
		done.Title, done.Body, done.Info, done.Until = pushed.Title, pushed.Body, true, pushed.Until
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
		if a.worktreeHasAgent(wtID) {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Send to " + a.worktreeAgentName(wtID), Plain: true,
				Cmd: core.SendToAgent{WorktreeID: wtID, Text: rejectedPrompt(branch, opts.target.String(), res.Output)}})
		}
		done.Actions = append(done.Actions,
			core.NoticeAction{Label: "Pull and Retry", Cmd: core.ConfirmPush{WorktreeID: wtID, PullFirst: true}},
			core.NoticeAction{Label: forcePushLabel, Cmd: askForcePush(wtID, opts.target.String(), incoming), InDots: true},
		)
	case res.Stopped == gitdiff.PushHook:
		done.Title, done.Body = "Push stopped by pre-push", "Nothing was sent."
		if a.worktreeHasAgent(wtID) {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Send to " + a.worktreeAgentName(wtID), Cmd: core.SendToAgent{WorktreeID: wtID, Text: hookPrompt(branch, res.Output)}})
		}
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Run in Terminal", Cmd: core.PushInTerminal{WorktreeID: wtID, Force: opts.force}, Plain: len(done.Actions) > 0})
		done.Retry = retry
		done.Progress.Opened = true
	default:
		done.Title = "Could not push to " + opts.target.Remote
		if res.Stopped == gitdiff.PushRemote {
			done.Title = opts.target.Remote + " refused the push"
		}
		done.Body = pushFailure(res.Output)
		done.Retry = retry
		done.Progress.Opened = true
	}
	a.apply(now, core.UpdateNotice{Notice: done})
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
	return lastGitLine(output)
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

func pushFailure(output string) string {
	for _, l := range strings.Split(output, "\n") {
		if msg, ok := strings.CutPrefix(strings.TrimSpace(l), "remote: "); ok && strings.HasPrefix(msg, "error:") {
			return msg
		}
	}
	return lastGitLine(output)
}

func lastGitLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "hint:") {
			return l
		}
	}
	return ""
}

func (a *App) cancelPush(wtID core.ID) {
	a.pushes.mu.Lock()
	cancel := a.pushes.get(wtID).cancel
	a.pushes.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
