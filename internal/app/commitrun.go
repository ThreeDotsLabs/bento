package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type commitRun struct {
	mu      sync.Mutex
	steps   []core.ProgressStep
	output  strings.Builder
	started time.Time
	amend   bool
	posted  bool
	cancel  context.CancelFunc
}

func commitStepName(kind string, state core.StepState, files int, amend bool) string {
	switch kind {
	case core.CommitStepStage:
		what := "the ticked files"
		if files > 0 {
			what = plural(files, "file", "files")
		}
		switch state {
		case core.StepDone:
			return "Staged " + what
		case core.StepFailed:
			return "Could not stage " + what
		}
		return "Stage " + what
	case core.CommitStepCommit:
		name, done, failed := "Commit", "Committed", "Commit failed"
		if amend {
			name, done, failed = "Amend the last commit", "Amended the last commit", "Amend failed"
		}
		switch state {
		case core.StepDone:
			return done
		case core.StepFailed:
			return failed
		}
		return name
	}
	if state == core.StepFailed {
		return kind + " failed"
	}
	return kind
}

func (r *commitRun) plan(stage bool, files int, hooks []string) {
	var steps []core.ProgressStep
	add := func(kind string) {
		if i := slices.IndexFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == kind }); i >= 0 {
			steps = append(steps, r.steps[i])
			return
		}
		steps = append(steps, core.ProgressStep{Kind: kind, Name: commitStepName(kind, core.StepTodo, files, r.amend)})
	}
	if stage {
		add(core.CommitStepStage)
	}
	for _, h := range hooks {
		if h != gitdiff.PostCommit {
			add(h)
		}
	}
	add(core.CommitStepCommit)
	if slices.Contains(hooks, gitdiff.PostCommit) {
		add(gitdiff.PostCommit)
	}
	r.steps = steps
}

func (r *commitRun) index(kind string) int {
	return slices.IndexFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == kind })
}

func (r *commitRun) begin(kind string, files int, at time.Time) {
	i := r.index(kind)
	if i < 0 {
		i = r.index(core.CommitStepCommit)
		if kind == gitdiff.PostCommit || i < 0 {
			i = len(r.steps)
		}
		r.steps = slices.Insert(r.steps, i, core.ProgressStep{Kind: kind})
	}
	for k := range r.steps[:i] {
		r.done(k, files, at)
	}
	for k := i + 1; k < len(r.steps); k++ {
		if later := &r.steps[k]; later.State == core.StepNow {
			later.State, later.Start, later.Line = core.StepTodo, time.Time{}, ""
			later.Name = commitStepName(later.Kind, core.StepTodo, files, r.amend)
		}
	}
	s := &r.steps[i]
	s.State, s.Start, s.End = core.StepNow, at, time.Time{}
	s.Name = commitStepName(kind, core.StepNow, files, r.amend)
}

func (r *commitRun) done(i, files int, at time.Time) {
	s := &r.steps[i]
	if s.State == core.StepDone || s.State == core.StepFailed {
		return
	}
	if s.Start.IsZero() {
		s.Start = at
	}
	s.State, s.End, s.Line = core.StepDone, at, ""
	s.Name = commitStepName(s.Kind, core.StepDone, files, r.amend)
}

func (r *commitRun) end(kind string, failed bool, sub string, files int, at time.Time) {
	i := r.index(kind)
	if i < 0 {
		return
	}
	if failed {
		s := &r.steps[i]
		s.State, s.End, s.Sub, s.Line = core.StepFailed, at, sub, ""
		s.Name = commitStepName(kind, core.StepFailed, files, r.amend)
		return
	}
	r.done(i, files, at)
	if i+1 < len(r.steps) && r.steps[i+1].State == core.StepTodo {
		r.begin(r.steps[i+1].Kind, files, at)
	}
}

func (r *commitRun) line(text string, at time.Time) {
	r.output.WriteString(text)
	r.output.WriteByte('\n')
	for i := range r.steps {
		if r.steps[i].State == core.StepNow {
			r.steps[i].Line, r.steps[i].Spoke = text, at
		}
	}
}

func (r *commitRun) stopped(files int, at time.Time) {
	for i := range r.steps {
		if s := &r.steps[i]; s.State == core.StepNow {
			s.State, s.End, s.Line = core.StepFailed, at, ""
			s.Name = commitStepName(s.Kind, core.StepFailed, files, r.amend)
		}
	}
	r.steps = slices.DeleteFunc(r.steps, func(s core.ProgressStep) bool { return s.State == core.StepTodo })
}

func (r *commitRun) progress(running bool, wt core.ID) *core.NoticeProgress {
	p := &core.NoticeProgress{Running: running, Output: r.output.String(), Steps: slices.Clone(r.steps), Started: r.started}
	if running {
		p.Cancel = core.CancelCommit{WorktreeID: wt}
		return p
	}
	p.Opened = true
	for _, s := range r.steps {
		if s.End.After(p.Ended) {
			p.Ended = s.End
		}
	}
	return p
}

func (a *App) tickedFiles(wt core.Worktree) int {
	if wt.Changes.Pinned != nil {
		return len(pinnedSelection(wt.Changes))
	}
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	n := 0
	for _, f := range a.changes.get(wt.ID).changes.Files {
		if review.Ticked(wt.Changes, f) {
			n++
		}
	}
	return n
}

func (a *App) shelfAfter(wt core.Worktree) []string {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	var shelf []string
	for _, f := range a.changes.get(wt.ID).changes.Files {
		if f.Kind != gitdiff.Untracked {
			continue
		}
		why := review.LeftOut(wt.Changes, f)
		if why == review.LeftByYou || (why == "" && !review.Ticked(wt.Changes, f)) {
			shelf = append(shelf, f.Path)
		}
	}
	return shelf
}

func (a *App) commitEnv() []string {
	env := a.userShellEnv()
	if env == nil {
		env = a.Files.Environ()
	}
	return append(slices.Clone(env), a.ExtraEnv...)
}

func (a *App) commit(now time.Time, ev core.CommitRequested) {
	if _, waiting := a.commitsAfterSaves[ev.WorktreeID]; waiting || a.savingIn(ev.WorktreeID) {
		if a.commitsAfterSaves == nil {
			a.commitsAfterSaves = map[core.ID]core.CommitRequested{}
		}
		a.commitsAfterSaves[ev.WorktreeID] = ev
		return
	}
	a.commitThen(now, ev, nil)
}

func (a *App) commitAfterSaves(wt core.ID) {
	if _, waiting := a.commitsAfterSaves[wt]; !waiting || a.savingIn(wt) {
		return
	}
	a.refreshThen(wt, func() {
		ev, waiting := a.commitsAfterSaves[wt]
		if !waiting || a.savingIn(wt) {
			return
		}
		delete(a.commitsAfterSaves, wt)
		defer a.acting(analytics.You)()
		a.commitThen(a.now(), ev, nil)
	})
}

func (a *App) commitThen(now time.Time, ev core.CommitRequested, then func(oid string, err error), prepare ...func(dir string) error) {
	a.commitWith(now, ev, nil, then, prepare...)
}

func (a *App) commitWith(now time.Time, ev core.CommitRequested, step gitdiff.Selection, then func(oid string, err error), prepare ...func(dir string) error) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		if then != nil {
			then("", errors.New("the worktree is gone"))
		}
		return
	}
	if then == nil {
		then = func(string, error) {}
	}
	actor := a.actor
	dir := expandHome(a.Files, wt.Path)
	asIs := step != nil && len(step) == 0
	stage := (!a.State.Settings.ChangesStaged || wt.Changes.Pinned != nil || step != nil) && !asIs
	finish := a.startBusy(core.RequestCommit{WorktreeID: wt.ID})
	ctx, cancel := context.WithCancel(context.Background())
	run := &commitRun{started: now, amend: ev.Amend, cancel: cancel}
	files := 0
	shelf := wt.Changes.LeftOut
	switch {
	case step != nil:
		files = len(step)
	case stage:
		files = a.tickedFiles(wt)
		shelf = a.shelfAfter(wt)
	}
	run.plan(stage, files, nil)
	run.begin(run.steps[0].Kind, files, now)
	if a.commitRuns == nil {
		a.commitRuns = map[core.ID]*commitRun{}
	}
	a.commitRuns[wt.ID] = run
	a.apply(now, core.SetCommitRun{WorktreeID: wt.ID, Run: run.progress(true, wt.ID)})
	changed := func(change func()) {
		run.mu.Lock()
		change()
		post := !run.posted
		run.posted = true
		run.mu.Unlock()
		if post {
			a.post(func() { a.commitProgress(wt.ID, run) })
		}
	}
	a.background(func() {
		rd, r := context.WithoutCancel(ctx), a.gitAt(dir)
		hooks := gitdiff.CommitHooks(a.Files, rd, r)
		changed(func() { run.plan(stage, files, hooks) })
		var failure core.Notice
		why := func(u *reportpb.Usage) { u.Shipping.CommitFailed.Other++ }
		for _, p := range prepare {
			if err := p(dir); err != nil {
				failure = core.Notice{Title: "Could not commit", Body: err.Error()}
				if f, ok := analytics.FailureOf(err); ok {
					why = f.Count
				}
				break
			}
		}
		var kept *gitdiff.KeptIndex
		var sel gitdiff.Selection
		if stage && failure.Title == "" {
			sel = a.selectionOf(wt)
			if step != nil {
				sel = step
			}
			var open gitdiff.OpenError
			if len(sel) == 0 {
				failure = core.Notice{Title: "Nothing to commit", Body: "Tick at least one file or hunk."}
			} else {
				kept, _ = gitdiff.KeepIndex(a.Files, rd, r)
				if err := gitdiff.Stage(rd, r, sel); errors.As(err, &open) {
					failure, kept = openNotice(open.What), nil
				} else if err != nil {
					failure = core.Notice{Title: "Could not stage the changes", Body: err.Error()}
				} else if kept != nil && kept.Staged(rd) != nil {
					kept = nil
				}
			}
		}
		var res gitdiff.CommitResult
		var before map[string]string
		var staged []string
		if failure.Title == "" && len(sel) > 0 {
			before, _ = gitdiff.DiskBlobs(a.Files, rd, r, dir, slices.Collect(maps.Keys(sel)))
		}
		if failure.Title == "" {
			staged = stagedPaths(rd, r)
			files = len(staged)
			if stage {
				changed(func() { run.end(core.CommitStepStage, false, "", files, a.now()) })
			}
			{
				res = gitdiff.RunCommit(ctx, r, ev.Message, ev.Amend, a.commitEnv(), gitdiff.CommitWatch{
					Line: func(line string) {
						at := a.now()
						changed(func() { run.line(line, at) })
					},
					HookStart: func(hook string, at time.Time) {
						changed(func() { run.begin(hook, files, at) })
					},
					HookEnd: func(hook string, code int, at time.Time) {
						changed(func() { run.end(hook, code != 0, fmt.Sprintf("exit %d", code), files, at) })
					},
				})
			}
		}
		var notBack error
		if kept != nil && !res.Committed {
			_, notBack = kept.PutBack(rd)
		}
		var rewrote []string
		if !res.Committed && res.Hook != "" {
			rewrote = hookRewrote(a.Files, rd, r, dir, before)
		}
		a.post(func() {
			defer a.acting(actor)()
			cancel()
			if a.commitRuns[wt.ID] == run {
				delete(a.commitRuns, wt.ID)
			}
			now := a.now()
			defer a.refreshChanges(wt.ID)
			if notBack != nil {
				defer a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not put the index back", Body: "What was staged before this commit is no longer staged: " + notBack.Error()}})
			}
			switch {
			case failure.Title != "":
				finish(true)
				a.apply(now, core.SetCommitRun{WorktreeID: wt.ID})
				a.apply(now, core.AddNotice{Notice: failure})
				err := counted(errors.New(strings.TrimSuffix(failure.Title+": "+failure.Body, ": ")), why)
				if step == nil {
					a.Analytics.Error(a.actorCtx(), err)
				}
				then("", err)
			case res.Committed:
				finish(false)
				a.apply(now, core.SetCommitRun{WorktreeID: wt.ID})
				oid := res.OID
				a.Analytics.Committed(staged)
				if step == nil {
					a.count(committedBy(ev))
					a.committed(now, wt.ID, ev, files, shelf, oid)
				}
				then(oid, nil)
			case res.Cancelled:
				finish(true)
				a.apply(now, core.SetCommitRun{WorktreeID: wt.ID})
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Commit cancelled", Body: "Nothing was committed.", Info: true, Until: now.Add(DoneNoticeFor)}})
				then("", errors.New("the commit was cancelled"))
			default:
				finish(true)
				run.mu.Lock()
				run.stopped(files, now)
				failed := run.progress(false, wt.ID)
				run.mu.Unlock()
				a.apply(now, core.SetCommitRun{WorktreeID: wt.ID, Run: failed})
				err := commitFailure(res, dir, rewrote...)
				if step == nil {
					a.Analytics.Error(a.actorCtx(), err)
				}
				then("", err)
			}
		})
	})
}

func commitFailure(res gitdiff.CommitResult, dir string, rewrote ...string) error {
	last := lastGitLine(res.Output)
	failed := func(err error) error {
		return stepError{err: analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Shipping.CommitFailed.Other++ }), output: res.Output}
	}
	var signing *git.SigningError
	switch {
	case errors.Is(res.Err, git.ErrDiskFull):
		left := "nothing"
		if free, ok := freeSpace(dir); ok {
			left = byteWords(free)
		}
		return failed(fmt.Errorf("the disk is full (%s left where the worktree is): %s", left, last))
	case errors.As(res.Err, &signing):
		why := fmt.Errorf("signing the commit failed: %s", signingWords(res.Output))
		return stepError{err: analytics.WrapFailure(why, func(u *reportpb.Usage) { u.Shipping.CommitFailed.SigningFailed++ }), output: res.Output}
	case res.Hook != "":
		why := fmt.Errorf("the %s hook failed (exit %d)", res.Hook, res.HookCode)
		if last != "" {
			why = fmt.Errorf("the %s hook failed (exit %d): %s", res.Hook, res.HookCode, last)
		}
		e := stepError{err: analytics.WrapFailure(why, func(u *reportpb.Usage) { u.Shipping.CommitFailed.HookRefused++ }), output: res.Output, noRetry: true, retryWhy: "the hook runs on the same files and fails the same way",
			stageAgain: "fix what the hook says in your worktree, then the commit with the files as they are now, and the steps after it"}
		if len(rewrote) > 0 {
			e.facts = "the hook changed " + strings.Join(rewrote, ", ") + " on disk while it ran: the content the commit step pinned is older than the disk now"
		}
		return e
	case res.Err != nil && last != "":
		return failed(fmt.Errorf("git commit failed: %s", last))
	case res.Err != nil:
		return failed(res.Err)
	}
	return analytics.NewFailure("the commit did not go through", func(u *reportpb.Usage) { u.Shipping.CommitFailed.Other++ })
}

func hookRewrote(fsys files.FS, ctx context.Context, r git.Changes, dir string, before map[string]string) []string {
	if len(before) == 0 {
		return nil
	}
	after, err := gitdiff.DiskBlobs(fsys, ctx, r, dir, slices.Collect(maps.Keys(before)))
	if err != nil {
		return nil
	}
	var out []string
	for p, b := range before {
		if after[p] != b {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func signingWords(output string) string {
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "error: ") {
			return strings.TrimPrefix(l, "error: ")
		}
	}
	return lastGitLine(output)
}

var freeSpace = func(dir string) (uint64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, false
	}
	return uint64(st.Bavail) * uint64(st.Bsize), true
}

func byteWords(n uint64) string {
	switch {
	case n < 1000:
		return plural(int(n), "byte", "bytes")
	case n < 1000*1000:
		return fmt.Sprintf("%d KB", n/1000)
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

func openNotice(what gitdiff.Unfinished) core.Notice {
	return core.Notice{
		Title: fmt.Sprintf("A %s is open in this worktree", what),
		Body:  fmt.Sprintf("Nothing was committed. In a terminal, git %[1]s --continue finishes it and git %[1]s --abort takes it back.", what),
	}
}

func (a *App) commitProgress(wtID core.ID, run *commitRun) {
	run.mu.Lock()
	run.posted = false
	p := run.progress(true, wtID)
	run.mu.Unlock()
	if a.commitRuns[wtID] != run {
		return
	}
	a.apply(a.now(), core.SetCommitRun{WorktreeID: wtID, Run: p})
}

func (a *App) committed(now time.Time, wtID core.ID, ev core.CommitRequested, files int, shelf []string, oid string) {
	a.apply(now, core.ClearCommitDraft{WorktreeID: wtID, LeftOut: shelf})
	if ev.Push {
		a.apply(now, core.RequestPush{WorktreeID: wtID})
		return
	}
	title := "Committed " + plural(files, "file", "files")
	if ev.Amend {
		title = "Amended the last commit"
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: subject(ev.Message), Info: true, Until: now.Add(DoneNoticeFor)}})
}

func (a *App) cancelCommit(wtID core.ID) {
	if run, ok := a.commitRuns[wtID]; ok {
		run.cancel()
	}
}

func (a *App) openCommitOutput(now time.Time, ev core.CommitOutputRequested) {
	f, err := a.Files.CreateTemp("", "bento-commit-output-*.txt")
	if err == nil {
		_, err = f.WriteString(ev.Output)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not open the commit's output", Body: err.Error()}})
		return
	}
	name := f.Name()
	a.openTaskTab(now, core.NewTab{WorktreeID: ev.WorktreeID, Kind: core.PaneTask, Title: "git commit", Command: "cat " + shellQuoteApp(name) + "; rm -f " + shellQuoteApp(name)},
		func(time.Time, func()) {}, nil)
}
