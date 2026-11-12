package app

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type keptRemoval struct {
	wt, space        core.ID
	name             string
	branch           string
	dir, path, trash string
	notice           core.ID
	busy             bool
	deleteBranch     bool
}

func (a *App) askRemoval(now time.Time, run *removeRun, item *removeItem, ask core.RemoveAsk) {
	run.mu.Lock()
	run.items = slices.DeleteFunc(run.items, func(it *removeItem) bool { return it == item })
	run.mu.Unlock()
	item.res = worktree.RemoveResult{Err: errors.New("the removal waits for an answer"), Stop: worktree.StopDirty, Dirty: ask.Files}
	item.asked = askWords(ask)
	a.giveBack(now, item)
	a.apply(now, core.AskRemove{Ask: ask})
	a.nextRemoval(now, run)
}

func (a *App) keepEmptyStart(now time.Time, run *removeRun, item *removeItem) {
	run.mu.Lock()
	run.items = slices.DeleteFunc(run.items, func(it *removeItem) bool { return it == item })
	run.mu.Unlock()
	item.res = worktree.RemoveResult{Err: errors.New("the worktree has work in it: only its tab closed"), Stop: worktree.StopDirty}
	a.giveBack(now, item)
	_ = a.Dispatch(now, core.CloseTab{ID: item.orClose, KeepWorktree: true})
	a.nextRemoval(now, run)
}

func (a *App) keepRemoval(run *removeRun, item *removeItem) {
	if a.removals.kept == nil {
		a.removals.kept = map[core.ID]*keptRemoval{}
	}
	a.removals.kept[item.wt] = &keptRemoval{
		wt: item.wt, space: run.space, name: item.name, branch: item.branch,
		dir: run.main, path: item.path, trash: item.res.Kept, notice: run.notice,
		deleteBranch: item.deleteBranch,
	}
}

func (a *App) tickKept(now time.Time) {
	for id, k := range a.removals.kept {
		if k.busy {
			continue
		}
		if run, ok := a.removals.bySpace[k.space]; ok && run.notice == k.notice {
			continue
		}
		if n, ok := a.notice(k.notice); ok && undoOf(n) == id {
			continue
		}
		end := a.endKept(now, k, false)
		a.background(end)
	}
	for _, id := range a.State.ExpiredRemovals(now) {
		a.apply(now, core.ForgetRemoved{ID: id})
	}
}

func undoOf(n core.Notice) core.ID {
	for _, act := range n.Actions {
		if u, ok := act.Cmd.(core.UndoRemove); ok {
			return u.ID
		}
	}
	return ""
}

func (a *App) endKept(now time.Time, k *keptRemoval, forget bool) func() {
	delete(a.removals.kept, k.wt)
	if forget {
		a.apply(now, core.ForgetRemoved{ID: k.wt})
	} else {
		a.apply(now, core.KeepRemovedBranch{ID: k.wt})
	}
	tool, dir, trash, path := a.Worktrees, k.dir, k.trash, k.path
	if forget || !k.deleteBranch || k.branch == "" || k.branch == "HEAD" {
		return func() { tool.Discard(dir, trash, path) }
	}
	id, branch := k.wt, k.branch
	return func() {
		tool.Discard(dir, trash, path)
		r := a.gitAt(dir)
		if !worktree.Integrated(r, branch) || worktree.DeleteBranch(r, branch) != nil {
			return
		}
		a.post(func() { a.apply(a.now(), core.ForgetRemoved{ID: id}) })
	}
}

func (a *App) endKeptOf(space core.ID, branch string) func() {
	for _, k := range a.removals.kept {
		if k.space == space && k.branch == branch && !k.busy {
			return a.endKept(a.now(), k, true)
		}
	}
	return func() {}
}

func (a *App) closeKept() {
	for _, k := range a.removals.kept {
		a.Worktrees.Discard(k.dir, k.trash, k.path)
	}
	a.removals.kept = nil
}

func (a *App) sweepKept() {
	tool := a.Worktrees
	for _, sp := range a.State.Spaces {
		if sp.Path == "" || sp.NoGit {
			continue
		}
		space, dir := sp.ID, expandHome(a.Files, sp.Path)
		a.background(func() {
			left := tool.LeftKept(dir)
			if len(left) == 0 {
				return
			}
			a.post(func() {
				if _, removing := a.removals.bySpace[space]; removing {
					return
				}
				for _, k := range a.removals.kept {
					if k.space == space {
						return
					}
				}
				a.background(func() { tool.ForgetKept(dir, left) })
			})
		})
	}
}

func (a *App) restoreRemoved(now time.Time, ev core.WorktreeRestoreRequested) {
	k, ok := a.removals.kept[ev.ID]
	if !ok {
		a.recreateRemoved(now, ev)
		return
	}
	if k.busy {
		return
	}
	k.busy = true
	tool, trash, path := a.Worktrees, k.trash, k.path
	a.background(func() {
		err := tool.Restore(trash, path)
		a.post(func() {
			now := a.now()
			delete(a.removals.kept, k.wt)
			if err == nil {
				err = a.Dispatch(now, core.RestoreWorktree{ID: k.wt})
			}
			if err != nil {
				a.apply(now, core.ForgetRemoved{ID: k.wt})
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not bring back worktree " + k.name, Body: restoreFailure(err, k)}})
				return
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title: "Restored worktree " + k.name,
				Body:  "Its tabs are back as after a restart: agents resume their sessions, shells start fresh.",
				Info:  true, Until: now.Add(DoneRemovalFor),
			}})
		})
	})
}

func restoreFailure(err error, k *keptRemoval) string {
	if errors.Is(err, worktree.ErrForgotten) {
		return "Git no longer knows it: its worktrees were pruned meanwhile. The files wait in " + k.trash + " for a day; New Worktree checks the branch out again."
	}
	return sentenceCase(err.Error())
}

func (a *App) resumeRestored(now time.Time, id core.ID) {
	if _, wt, ok := a.worktreeOf(id); ok {
		a.resumePanes(now, wt)
	}
}

func askWords(ask core.RemoveAsk) string {
	var parts []string
	if n := len(ask.Files); n > 0 {
		parts = append(parts, plural(n, "uncommitted file", "uncommitted files"))
	}
	if n := len(ask.Commits); n > 0 {
		parts = append(parts, plural(n, "commit", "commits")+" not in "+cmp.Or(ask.Base, "the default branch"))
	}
	if ask.Hook != "" {
		parts = append(parts, "its on-remove script "+ask.Hook)
	}
	if ask.Unread != "" {
		parts = append(parts, "a checkout git could not read")
	}
	if ask.NoUndo {
		parts = append(parts, "no Undo for this checkout")
	}
	return strings.Join(parts, ", ")
}

func (a *App) recreateRemoved(now time.Time, ev core.WorktreeRestoreRequested) {
	r, ok := a.State.RemovedWorktree(ev.ID)
	if !ok || !r.Lasting || a.removals.recreating[ev.ID] {
		return
	}
	sp, ok := a.State.Space(r.SpaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnCreate)
	a.withScript(now, sp, sc, "Bringing back "+r.Worktree.DisplayName(), "", func(now time.Time, run bool) {
		a.recreateWith(now, ev, run, sc.Text)
	})
}

func (a *App) recreateWith(now time.Time, ev core.WorktreeRestoreRequested, runScript bool, asked string) {
	r, ok := a.State.RemovedWorktree(ev.ID)
	if !ok || !r.Lasting || a.removals.recreating[ev.ID] {
		return
	}
	sp, ok := a.State.Space(r.SpaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	name := r.Worktree.DisplayName()
	failed := func(now time.Time, body string) {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not bring back worktree " + name, Body: body, SpacePath: sp.Path}})
	}
	settings, err := a.worktreeSettings(sp)
	if err != nil {
		failed(now, err.Error())
		return
	}
	if scriptMoved(settings.OnCreate, asked) {
		a.recreateRemoved(now, ev)
		return
	}
	settings.RunScript = runScript && settings.OnCreate == asked
	if a.removals.recreating == nil {
		a.removals.recreating = map[core.ID]bool{}
	}
	a.removals.recreating[ev.ID] = true
	tool, dir := a.Worktrees, expandHome(a.Files, sp.Worktrees[0].Path)
	opts := worktree.CreateOptions{Branch: r.Worktree.Branch, Existing: true, Path: expandHome(a.Files, r.Worktree.Path), Settings: settings}
	a.background(func() {
		res := tool.Create(context.Background(), dir, opts, worktree.CreateWatch{})
		a.post(func() {
			now := a.now()
			delete(a.removals.recreating, ev.ID)
			if res.Err != nil && res.Path == "" {
				failed(now, sentenceCase(cmp.Or(lastGitLine(res.Output), res.Err.Error())))
				return
			}
			if err := a.Dispatch(now, core.RestoreWorktree{ID: ev.ID}); err != nil {
				failed(now, sentenceCase(err.Error()))
				a.dropUnlisted(sp.ID, dir, res.Path, r.Worktree.Branch)
				return
			}
			body := "Made again from its branch " + r.Worktree.Branch + ": its tabs are back as after a restart, agents resume their sessions, shells start fresh. Files git ignores did not come back."
			if res.Err != nil {
				body = "Made again from its branch " + r.Worktree.Branch + ", but " + cmp.Or(res.Hook, "its on-create script") + " failed: " + lastGitLine(res.Output)
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Brought back worktree " + name, Body: body, Info: res.Err == nil, Until: now.Add(DoneRemovalFor)}})
		})
	})
}

func (a *App) dropUnlisted(spaceID core.ID, dir, path, branch string) {
	if path == "" {
		return
	}
	if sp, ok := a.State.Space(spaceID); ok {
		for _, w := range sp.Worktrees {
			if samePath(a.Files, expandHome(a.Files, w.Path), path) {
				return
			}
		}
	}
	tool := a.Worktrees
	a.background(func() {
		_ = tool.Remove(context.Background(), dir, worktree.RemoveOptions{Branch: branch, Path: path, Force: true, NoHooks: true, Foreground: true}, worktree.RemoveWatch{})
	})
}

func samePath(fsys files.FS, a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := fsys.EvalSymlinks(a)
	rb, errB := fsys.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
