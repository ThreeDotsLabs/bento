package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type removals struct {
	bySpace    map[core.ID]*removeRun
	waiting    map[core.ID]func(error)
	kept       map[core.ID]*keptRemoval
	recreating map[core.ID]bool
}

type removeRun struct {
	space     core.ID
	words     forge.Words
	name      string
	main      string
	notice    core.ID
	started   time.Time
	items     []*removeItem
	cancelled bool
	cancel    context.CancelFunc
	mu        sync.Mutex
	posted    bool
}

type removeItem struct {
	wt                   core.ID
	name, branch, path   string
	force, deleteBranch  bool
	noHooks, foreground  bool
	settings             worktree.Settings
	state                core.StepState
	steps                []core.ProgressStep
	start, end           time.Time
	tabs                 int
	closed               string
	dirty                []string
	res                  worktree.RemoveResult
	stop                 worktree.RemoveStop
	checked              bool
	removing, toTerminal bool
	output               strings.Builder
	undoable             bool
	base                 string
	merged, confirmed    bool
	asked                string
	by                   string
	actor                analytics.Actor
	orClose              core.ID
	agent                string
}

const DoneRemovalFor = DoneNoticeFor

func (a *App) requestRemoval(now time.Time, ev core.WorktreeRemoveRequested) {
	sp, wt, ok := a.worktreeOf(ev.ID)
	if !ok {
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnRemove)
	if ev.NoHooks || ev.Force {
		sc.Text = ""
	}
	actor := a.actor
	a.withScript(now, sp, sc, "Removing "+wt.DisplayName(), wt.ID, func(now time.Time, run bool) {
		defer a.acting(actor)()
		a.removalWith(now, ev, run, sc.Text)
	})
}

func (a *App) removalWith(now time.Time, ev core.WorktreeRemoveRequested, runScript bool, asked string) {
	sp, wt, ok := a.worktreeOf(ev.ID)
	if !ok {
		return
	}
	settings, err := a.worktreeSettings(sp)
	if err == nil && runScript && scriptMoved(settings.OnRemove, asked) {
		a.requestRemoval(now, ev)
		return
	}
	settings.RunScript = runScript && settings.OnRemove == asked
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not remove worktree " + wt.DisplayName(), Body: err.Error(), SpacePath: sp.Path}})
		return
	}
	item := &removeItem{settings: settings,
		wt: wt.ID, name: wt.DisplayName(), branch: wt.Branch, path: expandHome(a.Files, wt.Path),
		force: ev.Force, deleteBranch: ev.DeleteBranch, noHooks: ev.NoHooks,
		foreground: a.State.Settings.RemoveForeground,
		undoable:   ev.Undoable, merged: ev.Merged, confirmed: ev.Confirmed, by: ev.By, orClose: ev.OrClose,
		actor: cmp.Or(a.actor, analytics.Bento),
	}
	for _, ag := range a.State.Agents {
		if ev.OrClose != "" && ag.TabID == ev.OrClose {
			item.agent = ag.Name
		}
	}
	if a.removals.bySpace == nil {
		a.removals.bySpace = map[core.ID]*removeRun{}
	}
	run, running := a.removals.bySpace[sp.ID]
	if running {
		run.mu.Lock()
		run.items = append(run.items, item)
		run.mu.Unlock()
		a.removalChanged(run)
		return
	}
	run = &removeRun{space: sp.ID, words: a.spaceWords(sp.ID), name: sp.Name, main: expandHome(a.Files, sp.Worktrees[0].Path), started: now, items: []*removeItem{item}}
	a.removals.bySpace[sp.ID] = run
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.RemoveKind, SpaceID: sp.ID, Info: true, Progress: &core.NoticeProgress{Running: true, Started: now}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
	a.nextRemoval(now, run)
}

func (a *App) nextRemoval(now time.Time, run *removeRun) {
	run.mu.Lock()
	var item *removeItem
	var skipped []*removeItem
	for _, it := range run.items {
		if it.state != core.StepTodo {
			continue
		}
		if run.cancelled {
			it.state, it.stop = core.StepFailed, worktree.StopCancelled
			it.res = worktree.RemoveResult{Err: context.Canceled, Stop: worktree.StopCancelled}
			skipped = append(skipped, it)
			continue
		}
		item = it
		break
	}
	if item != nil {
		item.state, item.start = core.StepNow, now
		tabs, what := a.tabsOf(item.wt)
		item.steps = plannedRemoveSteps(item, tabs, what)
		item.begin(item.steps[0].Kind, now)
	}
	run.mu.Unlock()
	for _, it := range skipped {
		a.giveBack(now, it)
	}
	if item == nil {
		a.removalsEnded(now, run)
		return
	}
	a.removalChanged(run)
	if item.force {
		a.closeRemoved(now, run, item)
		return
	}
	path, main, branch, undoable, merged := item.path, run.main, item.branch, item.undoable, item.merged || item.confirmed
	hook := ""
	if s := item.settings; undoable && s.OnRemove != "" && s.RunScript && !item.noHooks {
		hook = worktree.ScriptName(s.OnRemove)
	}
	a.background(func() {
		a.editor.writes.Wait()
		dirty, err := worktree.Dirty(a.gitAt(path))
		var base string
		var commits []string
		var loose bool
		if undoable && err == nil && !merged {
			base, commits, loose, err = worktree.Unmerged(a.gitAt(main), a.gitAt(path), branch)
		}
		unread := ""
		if err != nil {
			unread = cmp.Or(lastGitLine(err.Error()), "git failed")
		}
		noUndo := undoable && err == nil && !worktree.Keepable(a.Files, a.gitAt(main), path)
		a.post(func() {
			dirty = a.withUnsaved(item.wt, dirty)
			now := a.now()
			switch {
			case run.cancelled:
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: context.Canceled, Stop: worktree.StopCancelled})
			case undoable && item.orClose != "" && (len(dirty) > 0 || len(commits) > 0 || hook != "" || unread != "" || noUndo):
				a.keepEmptyStart(now, run, item)
			case undoable && (len(dirty) > 0 || len(commits) > 0 || hook != "" || unread != "" || noUndo):
				a.askRemoval(now, run, item, core.RemoveAsk{WorktreeID: item.wt, Files: dirty, Commits: commits, Base: base, Hook: hook, NoBranch: loose, Unread: unread, NoUndo: noUndo})
			case unread != "":
				run.mu.Lock()
				item.checked = true
				item.output.WriteString(err.Error() + "\n")
				run.mu.Unlock()
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: err, Stop: worktree.StopUnread})
			case len(dirty) > 0:
				run.mu.Lock()
				item.dirty, item.checked = dirty, true
				item.output.WriteString(strings.Join(dirty, "\n") + "\n")
				run.mu.Unlock()
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: fmt.Errorf("uncommitted files"), Stop: worktree.StopDirty})
			default:
				item.base = base
				a.closeRemoved(now, run, item)
			}
		})
	})
}

func (a *App) closeRemoved(now time.Time, run *removeRun, item *removeItem) {
	if _, _, ok := a.worktreeOf(item.wt); !ok {
		a.removalEnded(now, run, item, worktree.RemoveResult{})
		return
	}
	run.mu.Lock()
	if item.tabs > 0 {
		item.begin(core.RemoveStepClose, now)
	}
	run.mu.Unlock()
	a.apply(now, core.CloseRemovedTabs{ID: item.wt, Keep: item.undoable, By: item.by})
	a.removalChanged(run)
	stops := a.stopsOf(item.path)
	a.background(func() {
		stops.Wait()
		a.post(func() { a.removeCheckout(a.now(), run, item) })
	})
}

func (a *App) removeCheckout(now time.Time, run *removeRun, item *removeItem) {
	if run.cancelled {
		a.removalEnded(now, run, item, worktree.RemoveResult{Err: context.Canceled, Stop: worktree.StopCancelled})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run.mu.Lock()
	run.cancel = cancel
	item.begin(core.RemoveStepRemove, now)
	run.mu.Unlock()
	a.removalChanged(run)
	changed := func(change func(at time.Time)) {
		run.mu.Lock()
		change(a.now())
		post := !run.posted
		run.posted = true
		run.mu.Unlock()
		if post {
			a.post(func() { a.removalChanged(run) })
		}
	}
	tool, dir := a.Worktrees, run.main
	opts := worktree.RemoveOptions{Branch: item.branch, Path: item.path, Force: item.force, DeleteBranch: item.deleteBranch, NoHooks: item.noHooks, Foreground: item.foreground, Keep: item.undoable, Settings: item.settings}
	a.background(func() {
		res := tool.Remove(ctx, dir, opts, worktree.RemoveWatch{
			Line: func(line string) {
				changed(func(at time.Time) {
					item.output.WriteString(line + "\n")
					if i := item.running(); i >= 0 {
						item.steps[i].Line, item.steps[i].Spoke = strings.TrimSpace(line), at
					}
				})
			},
			Hook: func(name string) {
				changed(func(at time.Time) { item.hookBegan(name, at) })
			},
			Removing: func() {
				changed(func(at time.Time) {
					item.removing = true
					item.begin(core.RemoveStepRemove, at)
				})
			},
		})
		if res.Removing {
			a.forgetRepo(opts.Path)
		}
		a.post(func() {
			cancel()
			run.mu.Lock()
			run.cancel = nil
			run.mu.Unlock()
			a.removalEnded(a.now(), run, item, res)
		})
	})
}

func (a *App) removalEnded(now time.Time, run *removeRun, item *removeItem, res worktree.RemoveResult) {
	run.mu.Lock()
	item.res, item.stop, item.end = res, res.Stop, now
	toTerminal := item.toTerminal
	item.finish(now)
	if toTerminal {
		run.items = slices.DeleteFunc(run.items, func(it *removeItem) bool { return it == item })
	}
	run.mu.Unlock()
	if toTerminal {
		a.removeInTask(now, item)
		a.nextRemoval(now, run)
		return
	}
	entry := item.logEntry(run.name)
	log := a.RemoveLog
	a.background(func() { log.Record(entry) })
	a.countRemoval(item)
	a.giveBack(now, item)
	if res.Err == nil && res.Kept != "" {
		a.keepRemoval(run, item)
	}
	a.nextRemoval(now, run)
}

func (a *App) countRemoval(item *removeItem) {
	_, waits := a.removals.waiting[item.wt]
	switch {
	case item.res.Err == nil:
		a.Analytics.CountBy(item.actor, func(u *reportpb.Usage) { u.Worktrees.Removed.Ok++ })
	case item.stop == worktree.StopCancelled, waits:
	default:
		a.endedFor(item.actor, item.failure())
	}
}

func (a *App) giveBack(now time.Time, item *removeItem) {
	if _, _, ok := a.worktreeOf(item.wt); ok {
		a.apply(now, core.FinishRemoval{ID: item.wt, Removed: item.res.Err == nil, Keep: item.res.Kept != ""})
	}
	if done, ok := a.removals.waiting[item.wt]; ok {
		delete(a.removals.waiting, item.wt)
		done(item.failure())
	}
}

func (a *App) removalChanged(run *removeRun) {
	n, ok := a.notice(run.notice)
	if !ok || n.Progress == nil || !n.Progress.Running {
		return
	}
	run.mu.Lock()
	run.posted = false
	fresh := run.runningNotice(n)
	run.mu.Unlock()
	a.apply(a.now(), core.UpdateNotice{Notice: fresh})
}

func (a *App) removalsEnded(now time.Time, run *removeRun) {
	delete(a.removals.bySpace, run.space)
	n, ok := a.notice(run.notice)
	if !ok {
		return
	}
	run.mu.Lock()
	items := len(run.items)
	parts := run.ended()
	done := make([]core.Notice, len(parts))
	for i, part := range parts {
		of := core.Notice{}
		if i == 0 {
			of = n
		}
		done[i] = part.endedNotice(of, now)
	}
	run.mu.Unlock()
	if items == 0 {
		_ = a.Dispatch(now, core.DismissNotice{ID: n.ID})
		return
	}
	a.apply(now, core.UpdateNotice{Notice: done[0]})
	for i, part := range parts[1:] {
		a.apply(now, core.AddNotice{Notice: done[i+1]})
		if k, ok := a.removals.kept[part.items[0].wt]; ok {
			k.notice = a.State.Notices[len(a.State.Notices)-1].ID
		}
	}
}

func (a *App) cancelRemoval(space core.ID) {
	run, ok := a.removals.bySpace[space]
	if !ok {
		return
	}
	run.mu.Lock()
	run.cancelled = true
	cancel := run.cancel
	if cur := run.current(); cur != nil && cur.removing {
		cancel = nil
	}
	run.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.removalChanged(run)
}

func (a *App) removeInTerminal(now time.Time, ev core.RemoveInTerminalRequested) {
	sp, wt, ok := a.worktreeOf(ev.ID)
	if !ok {
		return
	}
	if run, ok := a.removals.bySpace[sp.ID]; ok {
		run.mu.Lock()
		cur := run.current()
		handover := cur != nil && cur.wt == ev.ID && run.cancel != nil && !cur.removing
		if handover {
			cur.toTerminal = true
		}
		cancel := run.cancel
		run.mu.Unlock()
		if handover {
			cancel()
			return
		}
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnRemove)
	a.withScript(now, sp, sc, "Removing "+wt.DisplayName(), wt.ID, func(now time.Time, run bool) {
		sp, wt, ok := a.worktreeOf(ev.ID)
		if !ok {
			return
		}
		settings, err := a.worktreeSettings(sp)
		if err == nil && scriptMoved(settings.OnRemove, sc.Text) {
			a.removeInTerminal(now, ev)
			return
		}
		settings.RunScript = run && settings.OnRemove == sc.Text
		a.removeInTask(now, &removeItem{wt: wt.ID, branch: wt.Branch, path: expandHome(a.Files, wt.Path), force: ev.Force, deleteBranch: ev.DeleteBranch, settings: settings})
	})
}

func (a *App) removeInTask(now time.Time, item *removeItem) {
	sp, wt, ok := a.worktreeOf(item.wt)
	if !ok {
		return
	}
	id := item.wt
	finish := func(removed bool) func(time.Time) {
		return func(now time.Time) {
			if _, _, ok := a.worktreeOf(id); ok {
				a.apply(now, core.FinishRemoval{ID: id, Removed: removed})
			}
		}
	}
	if !wt.Removing {
		finish(false)(now)
		return
	}
	a.apply(now, core.CloseRemovedTabs{ID: id})
	cmd := a.Worktrees.RemoveCommand(expandHome(a.Files, sp.Path), worktree.RemoveOptions{Branch: item.branch, Path: item.path, Force: item.force, DeleteBranch: item.deleteBranch, Settings: item.settings})
	a.openTaskOr(now, sp.Worktrees[0].ID, cmd, cmd, finish(true), finish(false))
}

func (a *App) deleteBranch(ev core.BranchDeleteRequested) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	dir, branch := expandHome(a.Files, sp.Worktrees[0].Path), ev.Branch
	end := a.endKeptOf(sp.ID, branch)
	space := sp.ID
	a.background(func() {
		end()
		err := worktree.DeleteBranch(a.gitAt(dir), branch)
		a.post(func() {
			now := a.now()
			n := core.Notice{Title: "Deleted branch " + branch, Info: true, Until: now.Add(DoneRemovalFor)}
			if err == nil {
				for _, id := range a.State.RemovedOnBranch(space, branch) {
					a.apply(now, core.ForgetRemoved{ID: id})
				}
			}
			if err != nil {
				n = core.Notice{Title: "Could not delete branch " + branch, Body: lastGitLine(err.Error())}
			}
			a.apply(now, core.AddNotice{Notice: n})
		})
	})
}

func (a *App) whenRemoved(wt core.ID, done func(error)) {
	if a.removals.waiting == nil {
		a.removals.waiting = map[core.ID]func(error){}
	}
	a.removals.waiting[wt] = done
}

func (a *App) tabsOf(id core.ID) (tabs int, what string) {
	_, wt, ok := a.worktreeOf(id)
	if !ok {
		return 0, ""
	}
	agents, shells, others := 0, 0, 0
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			switch p.Kind {
			case core.PaneAgent:
				agents++
			case core.PaneShell:
				shells++
			default:
				others++
			}
		}
	}
	tabs = len(wt.Tabs)
	var parts []string
	if agents > 0 {
		parts = append(parts, plural(agents, "agent", "agents"))
	}
	if shells > 0 {
		parts = append(parts, plural(shells, "shell", "shells"))
	}
	if others > 0 || len(parts) == 0 {
		return tabs, plural(tabs, "tab", "tabs")
	}
	return tabs, strings.Join(parts, " and ")
}

func (a *App) stopsOf(path string) *sync.WaitGroup {
	if a.sbx.stops == nil {
		a.sbx.stops = map[string]*sync.WaitGroup{}
	}
	wg, ok := a.sbx.stops[path]
	if !ok {
		wg = &sync.WaitGroup{}
		a.sbx.stops[path] = wg
	}
	return wg
}

func (r *removeRun) current() *removeItem {
	for _, it := range r.items {
		if it.state == core.StepNow {
			return it
		}
	}
	return nil
}

type RemoveLogEntry struct {
	At           time.Time          `json:"at"`
	Worktree     string             `json:"worktree"`
	Tool         string             `json:"tool"`
	Force        bool               `json:"force"`
	DeleteBranch bool               `json:"delete_branch"`
	Background   bool               `json:"background"`
	Tabs         int                `json:"tabs"`
	Steps        map[string]float64 `json:"steps"`
	Total        float64            `json:"total"`
	Outcome      string             `json:"outcome"`
	Branch       string             `json:"branch,omitempty"`
	Deleted      string             `json:"deleted,omitempty"`
}

func (it *removeItem) logEntry(space string) RemoveLogEntry {
	seconds := func(d time.Duration) float64 { return float64(d.Round(10*time.Millisecond)) / float64(time.Second) }
	e := RemoveLogEntry{
		At: it.start, Worktree: space + "/" + it.name, Tool: "git", Force: it.force, DeleteBranch: it.deleteBranch,
		Tabs: it.tabs, Steps: map[string]float64{}, Total: seconds(it.end.Sub(it.start)), Outcome: "removed", Deleted: it.res.Deleted,
	}
	e.Background = it.res.Background
	for _, s := range it.steps {
		if !s.Start.IsZero() && !s.End.IsZero() {
			e.Steps[s.Kind] = seconds(s.End.Sub(s.Start))
		}
	}
	switch {
	case it.res.Err == nil:
		e.Branch = string(it.res.Branch)
	case it.stop == worktree.StopOther:
		e.Outcome = "failed"
	default:
		e.Outcome = string(it.stop)
	}
	return e
}

func DefaultRemoveLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "removals.jsonl")
}
