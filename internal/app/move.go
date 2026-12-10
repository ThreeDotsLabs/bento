package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type moves struct {
	running map[core.ID]*moveRun
	done    map[core.ID]*moveRun
	keptOf  map[core.ID]string
}

type moveRun struct {
	doneAt   time.Time
	req      core.MoveChanges
	space    core.ID
	src      core.ID
	srcName  string
	srcPath  string
	main     string
	settings worktree.Settings
	dst      core.ID
	dstName  string
	dstPath  string
	created  bool

	notice    core.ID
	started   time.Time
	cancelled bool
	cancel    context.CancelFunc
	taking    bool
	taken     bool
	move      gitdiff.Move
	kept      keptWork
	keys      []string
	keysTo    core.Place
	keysFrom  string
	report    func(error)
	actor     analytics.Actor
	held      *quitHeld
	place     string

	mu     sync.Mutex
	posted bool
	steps  []core.ProgressStep
	output strings.Builder
}

const DoneMoveFor = DoneNoticeFor

func (r *moveRun) stepName(kind string, state core.StepState) string {
	files := plural(len(r.req.Paths), "file", "files")
	switch kind {
	case core.MoveStepCreate:
		switch state {
		case core.StepNow:
			return "Creating worktree " + r.dstName
		case core.StepDone:
			return "Created worktree " + r.dstName
		case core.StepFailed:
			return "Could not create worktree " + r.dstName
		}
		return "Create worktree " + r.dstName
	case core.MoveStepCopy:
		switch state {
		case core.StepNow:
			return "Copying the changes of " + files
		case core.StepDone:
			return "Copied the changes of " + files
		case core.StepFailed:
			return "Could not copy the changes"
		}
		return "Copy the changes of " + files
	case core.MoveStepTake:
		switch state {
		case core.StepNow:
			return "Taking them out of " + r.srcName
		case core.StepDone:
			return "Took them out of " + r.srcName
		case core.StepFailed:
			return "Could not take them out of " + r.srcName
		}
		return "Take them out of " + r.srcName
	}
	return kind
}

func (r *moveRun) begin(kind string, at time.Time) {
	for i := range r.steps {
		s := &r.steps[i]
		switch {
		case s.State == core.StepNow:
			s.State, s.End, s.Name = core.StepDone, at, r.stepName(s.Kind, core.StepDone)
		case s.Kind == kind && s.State == core.StepTodo:
			s.State, s.Start, s.Name = core.StepNow, at, r.stepName(kind, core.StepNow)
		}
	}
}

func (r *moveRun) end(at time.Time, failed bool, name string) {
	for i := range r.steps {
		s := &r.steps[i]
		if s.State != core.StepNow {
			continue
		}
		s.End = at
		if !failed {
			s.State, s.Name = core.StepDone, r.stepName(s.Kind, core.StepDone)
			return
		}
		s.State, s.Name = core.StepFailed, r.stepName(s.Kind, core.StepFailed)
		if name != "" {
			s.Name = name
		}
		r.steps = r.steps[:i+1]
		return
	}
}

func (a *App) requestMove(now time.Time, ev core.MoveRequested) {
	a.moveWith(now, ev, false, false)
}

func (a *App) moveWith(now time.Time, ev core.MoveRequested, allowed, asked bool) {
	a.moveWithText(now, ev, allowed, asked, "")
}

func (a *App) moveWithText(now time.Time, ev core.MoveRequested, allowed, asked bool, text string) {
	sp, src, ok := a.worktreeOf(ev.Move.WorktreeID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	run := &moveRun{
		req: ev.Move, space: sp.ID, src: src.ID, srcName: src.DisplayName(), srcPath: expandHome(a.Files, src.Path),
		main: expandHome(a.Files, sp.Worktrees[0].Path), dstName: ev.Move.Branch, started: now, actor: cmp.Or(a.actor, analytics.Bento),
	}
	if ev.Move.Into == "" && !asked {
		sc := worktreeScript(a.Files, sp, core.ScriptOnCreate)
		actor := a.actor
		a.withScript(now, sp, sc, "Creating "+ev.Move.Branch, "", func(now time.Time, run bool) {
			defer a.acting(actor)()
			a.moveWithText(now, ev, run, true, sc.Text)
		})
		return
	}
	if ev.Move.Into == "" {
		settings, err := a.worktreeSettings(sp)
		if err == nil && scriptMoved(settings.OnCreate, text) {
			a.askAgain(now, sp, "Could not create worktree "+ev.Move.Branch, "on-create", func() { a.moveWith(now, ev, false, false) })
			return
		}
		settings.RunScript = allowed && settings.OnCreate == text
		if err != nil {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + ev.Move.Branch, Body: settingsUnread(err), SpacePath: sp.Path}})
			return
		}
		run.settings = settings
	}
	kinds := []string{core.MoveStepCreate, core.MoveStepCopy, core.MoveStepTake}
	if ev.Move.Into != "" {
		_, dst, ok := a.worktreeOf(ev.Move.Into)
		if !ok {
			return
		}
		run.dst, run.dstName, run.dstPath = dst.ID, dst.DisplayName(), expandHome(a.Files, dst.Path)
		kinds = kinds[1:]
	}
	for _, k := range kinds {
		s := core.ProgressStep{Kind: k, Name: run.stepName(k, core.StepTodo)}
		if k == core.MoveStepCreate {
			s.QuietAfter = core.PushHookQuiet
			s.QuietText = "Nothing printed for 30 s. A hook that asks a question needs a terminal: cancel, and create the worktree with New Worktree…, which offers one."
		}
		run.steps = append(run.steps, s)
	}
	if a.moves.running == nil {
		a.moves.running, a.moves.done = map[core.ID]*moveRun{}, map[core.ID]*moveRun{}
	}
	a.forgetMoves()
	a.moves.running[src.ID] = run
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.MoveKind, WorktreeID: src.ID, SpaceID: sp.ID, Info: true, Progress: &core.NoticeProgress{Running: true, Started: now}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
	run.held, run.place = a.quitHold(core.ID("changes:"+string(src.ID))), a.State.PlaceName(src.RemEnv)
	defer run.held.panics()
	run.held.joinNow(changesHold(run.srcName, run.dstName))
	if run.dst != "" {
		a.moveCopy(run)
		return
	}
	a.moveCreate(run)
}

func (a *App) forgetMoves() {
	for id, run := range a.moves.done {
		if _, ok := a.notice(id); !ok && a.now().Sub(run.doneAt) >= RestoreFor {
			delete(a.moves.done, id)
		}
	}
}

func (a *App) moveTold(run *moveRun, change func(at time.Time)) {
	run.mu.Lock()
	change(a.now())
	post := !run.posted
	run.posted = true
	run.mu.Unlock()
	if post {
		a.post(func() { a.moveChanged(run) })
	}
}

func (a *App) moveCreate(run *moveRun) {
	ctx, cancel := context.WithCancel(context.Background())
	run.cancel = cancel
	run.mu.Lock()
	run.begin(core.MoveStepCreate, a.now())
	run.mu.Unlock()
	a.moveChanged(run)
	tool, dir, src := a.Worktrees, run.main, run.srcPath
	opts := worktree.CreateOptions{Branch: run.req.Branch, Base: run.req.Base, NoHooks: run.req.NoHooks, Settings: run.settings}
	held, hook := run.held, hookHold(run.dstName, "on-create", run.place)
	a.background(func() {
		defer held.panics()
		var res worktree.CreateResult
		if opts.Base == "" {
			head, err := gitdiff.Head(ctx, a.gitAt(src))
			if err != nil {
				res = worktree.CreateResult{Err: err, Stop: worktree.StopOther, Output: keptOutput(err)}
			}
			opts.Base = head
		}
		if res.Err == nil {
			a.changeCheckout([]string{opts.Path}, func() {
				res = tool.Create(ctx, dir, opts, worktree.CreateWatch{
					Line: func(line string) {
						a.moveTold(run, func(at time.Time) {
							run.output.WriteString(line + "\n")
							if len(run.steps) > 0 && run.steps[0].State == core.StepNow {
								run.steps[0].Line, run.steps[0].Spoke = strings.TrimSpace(line), at
							}
						})
					},
					Hook: func(kind, name string) {
						held.join(hook)
						a.moveTold(run, func(at time.Time) {
							if len(run.steps) > 0 && run.steps[0].State == core.StepNow {
								run.steps[0].Sub, run.steps[0].Spoke = kind+" · "+name, at
							}
						})
					},
				})
			})
		}
		a.post(func() {
			cancel()
			run.cancel = nil
			a.moveCreated(a.now(), run, res)
		})
	})
}

func (a *App) moveCreated(now time.Time, run *moveRun, res worktree.CreateResult) {
	if res.Path != "" {
		run.created = true
		run.dstPath = res.Path
		run.dst = a.adoptWorktree(now, run.space, run.req.Branch, res.Path, "")
	}
	switch {
	case run.cancelled || res.Stop == worktree.StopCancelled:
		a.moveCancelled(now, run)
	case res.Err != nil:
		a.moveEnded(now, run, run.createFailed(res))
	case run.dst == "":
		a.moveEnded(now, run, run.createFailed(worktree.CreateResult{Err: errors.New("the worktree was not found"), Stop: worktree.StopOther}))
	default:
		a.moveCopy(run)
	}
}

func (a *App) adoptWorktree(now time.Time, space core.ID, branch, path, base string) core.ID {
	sp, ok := a.State.Space(space)
	if !ok {
		return ""
	}
	found := make([]core.WorktreeInfo, 0, len(sp.Worktrees)+1)
	for i, wt := range sp.Worktrees {
		if wt.Path != path {
			found = append(found, core.WorktreeInfo{Branch: wt.Branch, Path: wt.Path, Main: i == 0, RemEnv: wt.RemEnv})
		}
	}
	host, _, _ := remenv.SplitRemEnvPath(path)
	found = append(found, core.WorktreeInfo{Branch: branch, Path: path, Base: base, RemEnv: core.ID(host)})
	a.apply(now, core.ImportWorktrees{SpaceID: space, Found: found})
	sp, _ = a.State.Space(space)
	for _, wt := range sp.Worktrees {
		if wt.Path == path {
			return wt.ID
		}
	}
	return ""
}

func (a *App) moveCopy(run *moveRun) {
	run.held.joinNow(changesHold(run.srcName, run.dstName))
	run.mu.Lock()
	run.begin(core.MoveStepCopy, a.now())
	run.mu.Unlock()
	a.moveChanged(run)
	src, dst, paths, main := run.srcPath, run.dstPath, slices.Clone(run.req.Paths), run.main
	fromSource, threeWay := run.req.FromSource, run.req.Conflicts
	clashCheck := run.req.Into != "" && !threeWay
	keepOwn, dstName, srcName := run.req.KeepOwn, run.dstName, run.srcName
	at := a.now()
	if _, from, ok := a.worktreeOf(run.src); ok {
		if _, to, ok := a.worktreeOf(run.dst); ok {
			run.keysTo, run.keysFrom = a.keysOff(from, to), a.State.PlaceName(from.RemEnv)
		}
	}
	keysTo := run.keysTo
	held := run.held
	a.background(func() {
		defer held.panics()
		var m gitdiff.Move
		var ask *ownWork
		var kept keptWork
		err := error(nil)
		ctx, srcRepo, dstRepo := context.Background(), a.realAt(src), a.realAt(dst)
		if clashCheck {
			var dirty []string
			if dirty, err = a.dirtyPaths(ctx, dst); err == nil && fromSource {
				dirty, err = untrackedOf(ctx, dstRepo)
			}
			if err == nil {
				err = moveClash(run.dstName, paths, dirty)
			}
		}
		switch {
		case err != nil || !fromSource:
		case keepOwn:
			kept, err = a.keepAndStart(ctx, dstRepo, srcRepo, dst, main, dstName, srcName, at)
		default:
			var w ownWork
			if w, err = a.ownWorkOf(ctx, dstRepo, srcRepo, dst, main, dstName); err == nil && w.asks() {
				ask = &w
			} else if err == nil {
				err = gitdiff.StartFrom(ctx, a.Files, dst, dstRepo, srcRepo)
			}
		}
		var keys []string
		if err == nil && ask == nil && keysTo.TakesNoKeys() {
			if keys, err = a.untrackedKeys(ctx, src, paths); err == nil {
				paths = slices.DeleteFunc(paths, func(p string) bool { return slices.Contains(keys, p) })
			}
		}
		if err == nil && ask == nil && len(paths) == 0 {
		} else if err == nil && ask == nil {
			if err = a.lookFailed("apply"); err != nil {
				err = gitdiff.ApplyError{Output: "error: patch failed: " + paths[0] + ":1"}
			} else {
				m, err = gitdiff.CopyChanges(a.Files, ctx, srcRepo, dstRepo, src, dst, paths, threeWay)
			}
		}
		a.post(func() {
			now := a.now()
			run.move, run.kept = m, kept
			run.mu.Lock()
			run.keys = keys
			run.mu.Unlock()
			if ask != nil {
				run.held.leaveNow("")
				delete(a.moves.running, run.src)
				_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
				a.apply(now, core.AskStartFrom{Ask: run.startFromAsk(*ask)})
				return
			}
			a.refreshChanges(run.dst)
			var apply gitdiff.ApplyError
			var clash clashError
			switch {
			case errors.As(err, &clash):
				a.moveEnded(now, run, run.clashed(clash))
			case isStartFromStop(err):
				a.moveEnded(now, run, run.startFromStopped(err))
			case run.cancelled && err == nil:
				a.background(func() {
					defer held.panics()
					_, _ = m.Discard(context.Background())
					a.post(func() { a.moveCancelled(a.now(), run) })
				})
			case run.cancelled:
				a.moveCancelled(now, run)
			case errors.As(err, &apply):
				a.moveEnded(now, run, run.doesNotApply(apply))
			case err != nil:
				a.moveEnded(now, run, run.copyFailed(err))
			default:
				a.moveTake(run)
			}
		})
	})
}

func (a *App) moveTake(run *moveRun) {
	run.mu.Lock()
	run.taking = true
	run.begin(core.MoveStepTake, a.now())
	run.mu.Unlock()
	a.moveChanged(run)
	m, src, held := run.move, run.srcPath, run.held
	a.background(func() {
		defer held.panics()
		kept, err := []string(nil), a.lookFailed("take out")
		if err == nil {
			kept, err = m.TakeOut(context.Background())
		}
		left := -1
		if ch, serr := gitdiff.Status(context.Background(), a.gitAt(src)); serr == nil {
			left = len(ch.Files)
		}
		a.post(func() {
			now := a.now()
			a.refreshChanges(run.src)
			a.refreshChanges(run.dst)
			a.readDirty(run.src)
			a.readDirty(run.dst)
			if err != nil {
				a.moveEnded(now, run, run.takeFailed(err))
				return
			}
			run.taken = true
			moved := slices.DeleteFunc(slices.Clone(run.req.Paths), func(p string) bool { return slices.Contains(kept, p) })
			if _, _, ok := a.worktreeOf(run.dst); ok {
				a.apply(now, core.FinishMove{From: run.src, To: run.dst, Paths: moved, Select: !run.req.Stay, OpenAgent: run.req.OpenAgent})
				if run.req.Into != "" && !run.created {
					a.tellMoved(now, run.dst, run.srcName, moved)
				}
			}
			a.moveEnded(now, run, run.moved(now, kept, left))
		})
	})
}

func (a *App) moveChanged(run *moveRun) {
	n, ok := a.notice(run.notice)
	if !ok || n.Progress == nil || !n.Progress.Running {
		return
	}
	run.mu.Lock()
	run.posted = false
	n.Title = fmt.Sprintf("Moving %s to %s", plural(len(run.req.Paths), "file", "files"), run.dstName)
	p := &core.NoticeProgress{Running: true, Started: run.started, Opened: n.Progress.Opened, Output: run.output.String(), Steps: slices.Clone(run.steps)}
	for _, s := range run.steps {
		if s.State == core.StepNow {
			p.Line = s.Name
		}
	}
	if !run.taking && !run.cancelled {
		p.Cancel = core.CancelMove{WorktreeID: run.src}
	}
	run.mu.Unlock()
	n.Progress = p
	a.apply(a.now(), core.UpdateNotice{Notice: n})
}

func (a *App) moveEnded(now time.Time, run *moveRun, done core.Notice) {
	delete(a.moves.running, run.src)
	run.mu.Lock()
	if done.Progress == nil {
		done.Progress = &core.NoticeProgress{}
	}
	done.Progress.Output, done.Progress.Steps = run.output.String(), slices.Clone(run.steps)
	done.Progress.Started, done.Progress.Ended = run.started, now
	run.mu.Unlock()
	failed := done.Progress.Failed()
	switch {
	case failed && !run.cancelled:
		run.held.leaveNow(cmp.Or(done.Title, "it failed"))
	default:
		run.held.leaveNow("")
	}
	var err error
	if failed {
		err = errors.New(strings.TrimSpace(done.Title + ". " + done.Body))
		if !run.cancelled {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.ChangesMoved.Failed++ })
		}
	}
	switch report := run.report; {
	case report != nil:
		run.report = nil
		if run.kept.ref != "" {
			if a.moves.keptOf == nil {
				a.moves.keptOf = map[core.ID]string{}
			}
			a.moves.keptOf[run.src] = string(run.kept.ref)
		}
		defer report(err)
	case failed && !run.cancelled:
		a.endedFor(run.actor, err)
	}
	if !failed {
		a.Analytics.CountBy(run.actor, func(u *reportpb.Usage) { u.Worktrees.ChangesMoved.Ok++ })
	}
	done = run.kept.say(done, run.dstName, run.srcName)
	if run.kept.ref != "" && done.Retry != nil {
		done.Retry = run.req
	}
	if _, ok := a.notice(run.notice); !ok {
		if run.kept.ref != "" {
			done.Kind, done.WorktreeID, done.SpaceID = core.MoveKind, run.src, run.space
			a.apply(now, core.AddNotice{Notice: done})
		}
		return
	}
	done.ID, done.Kind, done.WorktreeID, done.SpaceID = run.notice, core.MoveKind, run.src, run.space
	if slices.ContainsFunc(done.Actions, func(act core.NoticeAction) bool { _, back := act.Cmd.(core.MoveBack); return back }) {
		run.doneAt = now
		a.moves.done[run.notice] = run
	}
	a.apply(now, core.UpdateNotice{Notice: done})
}

func (a *App) whenMoved(src core.ID, done func(error)) bool {
	run, ok := a.moves.running[src]
	if !ok {
		return false
	}
	run.report = done
	return true
}

func (a *App) cancelMove(wt core.ID) {
	run, ok := a.moves.running[wt]
	if !ok || run.taking {
		return
	}
	run.cancelled = true
	if run.cancel != nil {
		run.cancel()
	}
	a.moveChanged(run)
}

func (a *App) moveCancelled(now time.Time, run *moveRun) {
	run.mu.Lock()
	run.end(now, true, "Cancelled")
	run.mu.Unlock()
	body := "Nothing was moved."
	if run.created {
		place := core.ThisMac
		if _, wt, ok := a.worktreeOf(run.dst); ok {
			place = a.State.PlaceName(wt.RemEnv)
		}
		body += " The worktree " + run.dstName + " on " + place + " is removed again unless something new is in it."
		a.dropCreated(now, run)
	}
	again := run.req
	again.Into, again.FromSource, again.Conflicts = "", false, false
	a.moveEnded(now, run, core.Notice{Title: "Move cancelled", Body: body, Retry: again})
}

func (a *App) dropCreated(now time.Time, run *moveRun) {
	place := core.ThisMac
	if run.dst != "" {
		if _, wt, ok := a.worktreeOf(run.dst); ok {
			place = a.State.PlaceName(wt.RemEnv)
			if len(wt.Tabs) > 0 {
				a.leftAsIs(run.dstPath, run.req.Branch, place, "a tab is open in it")
				return
			}
		}
	}
	dst := run.dst
	a.dropAsMade(run.main, run.dstPath, run.req.Branch, true, place, func(removed bool) {
		if !removed || dst == "" {
			return
		}
		if _, _, ok := a.worktreeOf(dst); ok {
			a.apply(a.now(), core.FinishRemoval{ID: dst, Removed: true})
		}
	})
}

func (a *App) moveBack(id core.ID) {
	run, ok := a.moves.done[id]
	if !ok {
		return
	}
	delete(a.moves.done, id)
	m, taken := run.move, run.taken
	a.background(func() {
		var err error
		var kept []string
		if taken {
			err = m.Back(context.Background())
		} else {
			kept, err = m.Discard(context.Background())
		}
		a.post(func() {
			now := a.now()
			a.refreshChanges(run.src)
			a.refreshChanges(run.dst)
			a.readDirty(run.src)
			a.readDirty(run.dst)
			n := core.Notice{ID: id, Kind: core.MoveKind, WorktreeID: run.src, SpaceID: run.space}
			var changed gitdiff.ChangedError
			switch {
			case errors.As(err, &changed):
				where, wt := run.srcName, run.src
				if filepath.Clean(changed.Dir) == filepath.Clean(run.dstPath) {
					where, wt = run.dstName, run.dst
				}
				n.Title = "Could not move the changes back"
				n.Body = fmt.Sprintf("%s changed in %s since the move, so one of the two versions would be lost. The changes stay in %s.", changed.Path, where, run.dstName)
				n.Actions = []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: wt}}}
			case err != nil:
				gitFailed(&n, "Could not move the changes back", "", err)
			case len(kept) > 0:
				n.Title = "Could not move every change back"
				n.Body = fmt.Sprintf("%s changed in %s since the move, so it stays in both worktrees: taking it back would lose that version. The rest are only in %s again.", strings.Join(kept, ", "), run.dstName, run.srcName)
				n.Actions = []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: run.dst}}}
			default:
				if taken {
					if _, _, ok := a.worktreeOf(run.src); ok {
						a.apply(now, core.FinishMove{From: run.dst, To: run.src, Paths: run.req.Paths, Select: true})
					}
				}
				n.Title = fmt.Sprintf("Moved %s back to %s", plural(len(run.req.Paths), "file", "files"), run.srcName)
				n.Body = "The worktree " + run.dstName + " stays, without them."
				n.Info, n.Until = true, now.Add(DoneMoveFor)
			}
			if _, ok := a.notice(id); ok {
				a.apply(now, core.UpdateNotice{Notice: n})
				return
			}
			a.apply(now, core.AddNotice{Notice: n})
		})
	})
}

func (r *moveRun) into() core.MoveChanges {
	again := r.req
	again.Into, again.FromSource, again.Conflicts = r.dst, false, false
	return again
}

func (r *moveRun) removeTarget(quiet bool) core.NoticeAction {
	label := "Remove the Worktree"
	if quiet {
		label = "Remove It"
	}
	return core.NoticeAction{Label: label, Cmd: core.AskRemoveWorktree{WorktreeID: r.dst, Called: r.dstName}, Plain: !quiet, Quiet: quiet}
}

func (r *moveRun) createFailed(res worktree.CreateResult) core.Notice {
	r.mu.Lock()
	name := ""
	switch res.Stop {
	case worktree.StopHook:
		name = "A hook failed"
	}
	r.end(time.Now(), true, name)
	if res.Output == "" && res.Err != nil {
		r.output.WriteString(res.Err.Error() + "\n")
	}
	r.mu.Unlock()
	again := r.req
	n := core.Notice{Title: "Could not create worktree " + r.dstName, Body: "Nothing was moved.", Progress: &core.NoticeProgress{Opened: true}}
	switch {
	case r.dst != "":
		n.Body = fmt.Sprintf("Nothing was moved. The worktree %s exists, without the changes.", r.dstName)
		n.Actions = []core.NoticeAction{{Label: "Move Anyway", Cmd: r.into()}, r.removeTarget(false)}
	default:
		n.Retry = again
	}
	return n
}

func firstGitError(output string) string {
	for _, l := range strings.Split(output, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "error:") {
			return t
		}
	}
	return ""
}

func (r *moveRun) doesNotApply(e gitdiff.ApplyError) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, "The changes do not apply")
	r.output.WriteString(e.Output + "\n")
	r.mu.Unlock()
	base := r.req.Base
	if base == "" {
		base = r.dstName
	}
	n := core.Notice{
		Title:    "The changes don't apply to " + base + ": nothing was moved",
		Reason:   firstGitError(e.Output),
		Progress: &core.NoticeProgress{},
	}
	if n.Reason != "" {
		n.ReasonBy = "git"
	} else {
		n.Body = fmt.Sprintf("%s is as it was and %s has none of the changes.", r.srcName, r.dstName)
	}
	if r.created || r.req.Into != "" && !r.req.FromSource {
		from := r.into()
		from.FromSource = true
		n.Actions = append(n.Actions, core.NoticeAction{Label: "Start from " + r.srcName, Cmd: from})
	}
	conflicts := r.into()
	conflicts.Conflicts = true
	n.Actions = append(n.Actions, core.NoticeAction{Label: "Move with Conflicts", Cmd: conflicts, Plain: len(n.Actions) > 0})
	if r.created {
		n.Actions = append(n.Actions, r.removeTarget(true))
	}
	return n
}

func (r *moveRun) clashed(e clashError) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, "")
	r.mu.Unlock()
	conflicts := r.into()
	conflicts.Conflicts = true
	return core.Notice{
		Title: "Moved nothing into " + r.dstName,
		Body: fmt.Sprintf("%s has uncommitted changes in %s already. Move with Conflicts merges the two, with git's conflict markers where both changed the same lines.",
			r.dstName, strings.Join(e.paths, ", ")),
		Progress: &core.NoticeProgress{},
		Actions:  []core.NoticeAction{{Label: "Move with Conflicts", Cmd: conflicts}},
	}
}

func (r *moveRun) copyFailed(err error) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, "")
	r.output.WriteString(err.Error() + "\n")
	r.mu.Unlock()
	n := core.Notice{Title: "Could not copy the changes to " + r.dstName, Body: "Nothing was moved.", Progress: &core.NoticeProgress{Opened: true}, Retry: r.into()}
	if r.created {
		n.Actions = []core.NoticeAction{r.removeTarget(false)}
	}
	return n
}

func (r *moveRun) takeFailed(err error) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, "")
	r.output.WriteString(err.Error() + "\n")
	r.mu.Unlock()
	return core.Notice{
		Title:    "Could not take the changes out of " + r.srcName,
		Body:     "The changes are in both worktrees. Nothing is lost.",
		Progress: &core.NoticeProgress{Opened: true},
		Actions:  []core.NoticeAction{{Label: "Move Back", Cmd: core.MoveBack{NoticeID: r.notice}}},
	}
}

func (r *moveRun) moved(now time.Time, kept []string, left int) core.Notice {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := len(r.req.Paths)
	if len(kept) > 0 {
		name := kept[0] + " changed during the move"
		if len(kept) > 1 {
			name = plural(len(kept), "file", "files") + " changed during the move"
		}
		r.end(now, true, name)
		it := "It is"
		if len(kept) > 1 {
			r.output.WriteString(strings.Join(kept, "\n") + "\n")
			it = "They are"
		}
		return core.Notice{
			Title:    fmt.Sprintf("Moved %d of %s to %s", total-len(kept), plural(total, "file", "files"), r.dstName),
			Body:     fmt.Sprintf("%s in both worktrees now: as copied in %s, with the later change in %s.", it, r.dstName, r.srcName),
			Progress: &core.NoticeProgress{Opened: len(kept) > 1},
			Actions:  []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: r.src}}},
		}
	}
	r.end(now, false, "")
	n := core.Notice{Title: fmt.Sprintf("Moved %s to %s", plural(total-len(r.keys), "file", "files"), r.dstName), Info: true}
	switch {
	case left == 0:
		n.Body = r.srcName + " has no uncommitted changes now."
	case left > 0:
		n.Body = fmt.Sprintf("%s keeps %s.", r.srcName, plural(left, "changed file", "changed files"))
	}
	if len(r.keys) > 0 {
		n.Body = core.KeysStayedWords(r.keys, r.keysFrom, r.keysTo.Name) + ". " + n.Body
		n.Info = false
	}
	if c := r.move.Conflicts; len(c) > 0 {
		n.Title += ", " + plural(len(c), "file", "files") + " with conflicts"
		n.Body = "Conflict markers are in " + strings.Join(c, ", ") + ". " + n.Body
		n.Actions = []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: r.dst}}}
		return n
	}
	n.Until = now.Add(DoneMoveFor)
	n.Actions = []core.NoticeAction{{Label: "Move Back", Cmd: core.MoveBack{NoticeID: r.notice}, Plain: true}}
	return n
}

func (r *moveRun) startFromStopped(err error) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, "")
	r.mu.Unlock()
	n := core.Notice{Title: "Moved nothing into " + r.dstName, Body: errSentence(err), Progress: &core.NoticeProgress{}}
	var ch changedError
	if errors.As(err, &ch) {
		n.Title = err.Error()
		n.Body = "Start from " + r.srcName + " looks at it again."
		n.Retry = r.req
	}
	return n
}
