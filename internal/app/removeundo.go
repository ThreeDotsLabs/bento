package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type keptRemoval struct {
	wt, space        core.ID
	name             string
	branch           string
	dir, path, trash string
	notice           core.ID
	until            time.Time
	busy             bool
	deleteBranch     bool
	days             bool
	place            string
	head             core.KeptHead
	lock             *core.WorktreeLock
}

func (a *App) askRemoval(now time.Time, run *removeRun, item *removeItem, ask core.RemoveAsk) {
	run.mu.Lock()
	run.items = slices.DeleteFunc(run.items, func(it *removeItem) bool { return it == item })
	run.mu.Unlock()
	item.res = worktree.RemoveResult{Err: errors.New("the removal waits for an answer"), Stop: worktree.StopDirty, Dirty: ask.Files}
	if ask.LastTry == "" {
		ask.LastTry = a.removals.lastTry[item.wt]
	}
	item.asked = askWords(ask)
	a.giveBack(now, item)
	run.asks = append(run.asks, ask)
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
	days := false
	if r, ok := a.State.RemovedWorktree(item.wt); ok {
		days = !r.KeptUntil.IsZero()
	}
	a.removals.kept[item.wt] = &keptRemoval{
		wt: item.wt, space: run.space, name: item.name, branch: item.branch,
		dir: item.repo, path: item.path, trash: item.res.Kept, notice: run.notice,
		until: a.now().Add(DoneRemovalFor), deleteBranch: item.deleteBranch,
		days: days, place: item.place,
		head: core.KeptHead{Branch: item.head.Branch, At: string(item.head.At), HeldBy: item.head.HeldBy},
		lock: item.found.Lock,
	}
}

func (a *App) keptOfRecord(r core.RemovedWorktree) *keptRemoval {
	return &keptRemoval{
		wt: r.Worktree.ID, space: r.SpaceID, name: r.Worktree.DisplayName(), branch: r.Worktree.Branch,
		dir: r.Repo, path: expandHome(a.Files, r.Worktree.Path), trash: r.Trash,
		days: !r.KeptUntil.IsZero(), place: a.State.PlaceName(r.Worktree.RemEnv),
		head: r.Head, lock: r.Lock,
	}
}

func (k *keptRemoval) userLock() worktree.Lock {
	if k.lock == nil {
		return worktree.Lock{}
	}
	return worktree.Lock{On: true, Reason: k.lock.Reason}
}

func (a *App) lockBack(k *keptRemoval, path string) string {
	if k.lock == nil {
		return ""
	}
	if err := a.Worktrees.PutLockBack(path, k.userLock()); err != nil {
		return "Its lock (" + k.lock.LockWords() + ") couldn't be put back: " + gitSaid("", err) + " "
	}
	return ""
}

func (a *App) tickKept(now time.Time) {
	for id, k := range a.removals.kept {
		if k.busy {
			continue
		}
		if a.State.SpaceClosed(k.space) {
			k.notice, k.until = "", now.Add(DoneRemovalFor)
			continue
		}
		if run, ok := a.removals.bySpace[k.space]; ok && run.notice == k.notice {
			continue
		}
		if n, ok := a.notice(k.notice); ok && undoOf(n) == id {
			continue
		}
		if k.notice == "" && now.Before(k.until) {
			continue
		}
		if k.days {
			delete(a.removals.kept, id)
			continue
		}
		end := a.endKept(now, k, false)
		a.background(end)
	}
	a.endExpiredKept(now)
	a.lookAgainIfDue(now)
	for _, id := range a.State.ExpiredRemovals(now) {
		a.apply(now, core.ForgetRemoved{ID: id})
	}
	for _, id := range a.State.ExpiredSetAside(now) {
		a.apply(now, core.ForgetSetAside{ID: id})
	}
}

func (a *App) endExpiredKept(now time.Time) {
	for _, r := range a.State.KeptCheckouts() {
		id := r.Worktree.ID
		if !r.Gone || r.KeptUntil.IsZero() || now.Before(r.KeptUntil) || a.removals.kept[id] != nil || a.removals.discarding[id] {
			continue
		}
		if a.State.WorktreePlace(r.Worktree).GoneWhy() != "" || a.removals.endRefused[id] {
			continue
		}
		k := a.keptOfRecord(r)
		a.discardRecord(now, r, "bento, its 7 days over", nil, func(err error) {
			a.refuseEnd(id)
			a.saidEndStopped(k, err, true)
		})
	}
}

func (a *App) refuseEnd(id core.ID) {
	if a.removals.endRefused == nil {
		a.removals.endRefused = map[core.ID]bool{}
	}
	a.removals.endRefused[id] = true
}

func (a *App) deleteKeptNow(now time.Time, ev core.KeptDeleteRequested) {
	r, ok := a.State.RemovedWorktree(ev.ID)
	if !ok || r.Trash == "" || r.KeptUntil.IsZero() || a.removals.discarding[ev.ID] {
		return
	}
	place := a.State.PlaceName(r.Worktree.RemEnv)
	if why := a.State.WorktreePlace(r.Worktree).GoneWhy(); why != "" {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: r.Worktree.DisplayName() + "'s files on " + place + " weren't deleted", Body: why + "."}})
		return
	}
	if k := a.removals.kept[ev.ID]; k != nil {
		if k.busy {
			return
		}
		delete(a.removals.kept, ev.ID)
	}
	for _, n := range slices.Clone(a.State.Notices) {
		if undoOf(n) == ev.ID {
			a.apply(now, core.DismissNotice{ID: n.ID})
		}
	}
	k := a.keptOfRecord(r)
	held := a.quitHold(core.ID("delete:" + string(ev.ID)))
	a.discardRecord(now, r, "you, Delete Now", held, func(err error) {
		a.refuseEnd(ev.ID)
		a.saidEndStopped(k, err, true)
	})
}

func (a *App) discardRecord(now time.Time, r core.RemovedWorktree, who string, held *quitHeld, failed func(error)) {
	id := r.Worktree.ID
	if a.removals.discarding == nil {
		a.removals.discarding = map[core.ID]bool{}
	}
	a.removals.discarding[id] = true
	k := a.keptOfRecord(r)
	a.logRemoval(RemoveLogEntry{At: now, Kind: "discard", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Deleted: k.trash, Who: who, Outcome: "discarded"})
	tool := a.Worktrees
	n := max(len(r.Look.Commits), r.Held.Commits)
	hold := deleteHold(k.name)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		ref, err := a.discardKept(tool, k)
		held.leave(holdFailedWords(err))
		var stop *worktree.EndStopped
		if err != nil && !errors.As(err, &stop) {
			a.trashDeleted(&removeItem{wt: id, name: k.name, place: k.place, path: k.path})(k.trash, err)
		}
		a.post(func() {
			delete(a.removals.discarding, id)
			if err != nil {
				if failed != nil {
					failed(err)
				}
				return
			}
			a.apply(a.now(), core.ForgetRemoved{ID: id})
			a.saidKeptRef(k, ref, n)
		})
	})
}

func (a *App) saidKeptRef(k *keptRemoval, refs []worktree.KeptRef, n int) {
	if len(refs) == 0 {
		return
	}
	repo := filepath.Base(k.dir)
	var lines, names []string
	for _, r := range refs {
		a.logRemoval(RemoveLogEntry{At: a.now(), Kind: "discard", Worktree: k.name, Tool: "git", ID: k.wt, Place: k.place, Path: k.path, Who: "bento", Outcome: "kept at " + string(r.Ref)})
		names = append(names, string(r.Ref))
		if r.What == "autostash" {
			lines = append(lines, "The work "+strings.ToLower(core.Article(r.By))+" "+r.By+" stashed away is kept as "+string(r.Ref)+" in "+repo+"'s git.")
			continue
		}
		lines = append(lines, core.StayGoneWords(keptBranch(k), n, string(r.Ref), repo))
	}
	label := "Copy Ref Name"
	if len(names) > 1 {
		label = "Copy Ref Names"
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Title:   "Deleted " + k.name + "'s files on " + k.place,
		Body:    strings.Join(lines, " "),
		Info:    true,
		Actions: []core.NoticeAction{{Label: label, Cmd: core.CopyText{Text: strings.Join(names, "\n")}, Plain: true}},
	}})
}

func keptBranch(k *keptRemoval) string {
	if b := cmp.Or(k.head.Branch, k.branch); b != "HEAD" {
		return b
	}
	return ""
}

func (a *App) saidEndStopped(k *keptRemoval, err error, deleteNow bool) {
	why := said.Of(err)
	var stop *worktree.EndStopped
	if errors.As(err, &stop) {
		line, _ := gitLine("", stop.Err)
		if line == "" {
			line = said.Of(stop.Err)
		}
		why = "bento couldn't " + stop.What + " (" + strings.TrimSuffix(line, ".") + ")"
	}
	next := " It tries again at its next start."
	if deleteNow {
		next = " It tries again at its next start; Delete Now asks again."
	}
	if !strings.HasPrefix(why, "bento") {
		why = sentenceCase(why)
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: k.name + "'s files on " + k.place + " weren't deleted", Body: why + "." + next}})
}

func (a *App) discardKept(tool worktree.Tool, k *keptRemoval) (ref []worktree.KeptRef, err error) {
	if _, err := a.Files.Lstat(filepath.Dir(k.trash)); err != nil {
		return nil, err
	}
	a.changeCheckout([]string{k.trash, k.path}, func() { ref, err = tool.Discard(k.dir, k.trash, k.path) })
	return ref, err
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
	entry := RemoveLogEntry{At: now, Kind: "discard", Worktree: k.name, Tool: "git", DeleteBranch: k.deleteBranch,
		ID: k.wt, Path: k.path, Deleted: k.trash, Who: "bento", Outcome: "discarded"}
	if r, ok := a.State.RemovedWorktree(k.wt); ok {
		entry.Place = a.State.PlaceName(r.Worktree.RemEnv)
	}
	a.logRemoval(entry)
	tool, dir, trash, path := a.Worktrees, k.dir, k.trash, k.path
	id, branch := k.wt, k.branch
	k2 := *k
	return func() {
		var refs []worktree.KeptRef
		var err error
		a.changeCheckout([]string{trash, path}, func() { refs, err = tool.Discard(dir, trash, path) })
		if err != nil {
			var stop *worktree.EndStopped
			if !errors.As(err, &stop) {
				a.trashDeleted(&removeItem{wt: k2.wt, name: k2.name, place: k2.place, path: k2.path})(trash, err)
			}
			a.post(func() { a.saidEndStopped(&k2, err, false) })
			return
		}
		gone := false
		if !forget && branch != "" && branch != "HEAD" {
			head := git.Ref("refs/heads/" + branch)
			if got, err := a.gitAt(dir).Resolve(context.Background(), head); err == nil && got[head] == "" {
				gone = true
			}
		}
		a.post(func() {
			r, _ := a.State.RemovedWorktree(id)
			if forget || gone && r.BranchAt == "" {
				a.apply(a.now(), core.ForgetRemoved{ID: id})
			} else {
				a.apply(a.now(), core.KeepRemovedBranch{ID: id})
			}
			a.saidKeptRef(&k2, refs, 0)
		})
	}
}

func (a *App) keptOf(id, space core.ID, branch, dir string) *keptRemoval {
	if id != "" {
		if k := a.removals.kept[id]; k != nil && !k.busy {
			return k
		}
		return nil
	}
	for _, k := range a.removals.kept {
		if k.space == space && k.branch == branch && k.dir == dir && !k.busy {
			return k
		}
	}
	return nil
}

func (a *App) closeKept() {
	for _, k := range a.removals.kept {
		a.RemoveLog.Record(RemoveLogEntry{At: a.now(), Kind: "left at quit", Worktree: k.name, Tool: "git", ID: k.wt, Place: k.place, Path: k.path,
			Deleted: k.trash, Who: "bento, quitting", Outcome: "kept", Steps: map[string]float64{}})
	}
	a.removals.kept = nil
}

func (a *App) sweepKept() {
	tool := a.Worktrees
	for _, sp := range a.State.Spaces {
		if sp.Path == "" || sp.NoGit || len(sp.Worktrees) == 0 {
			continue
		}
		var places [][]string
		seen := map[core.ID]bool{}
		for _, w := range sp.Worktrees {
			if !seen[w.RemEnv] && a.State.WorktreePlace(w).SetsAsideWhy() == "" {
				places = append(places, a.checkoutsOf(sp, w))
			}
			seen[w.RemEnv] = true
		}
		space := sp.ID
		var held []string
		for _, r := range a.State.Removed {
			if r.Trash != "" || !r.Gone {
				held = append(held, expandHome(a.Files, r.Worktree.Path))
				if r.Trash != "" {
					held = append(held, expandHome(a.Files, r.Trash))
				}
			}
		}
		for _, other := range a.State.Spaces {
			for _, w := range other.Worktrees {
				held = append(held, expandHome(a.Files, w.Path))
			}
		}
		fsys := a.Files
		a.background(func() {
			left := map[string][]string{}
			for _, checkouts := range places {
				dir, err := a.repositoryOf(context.Background(), checkouts)
				if err != nil {
					continue
				}
				l := slices.DeleteFunc(tool.LeftKept(dir), func(p string) bool {
					return slices.ContainsFunc(held, func(h string) bool { return sameGonePath(fsys, p, h) })
				})
				if len(l) > 0 {
					left[dir] = l
				}
			}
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
				for _, paths := range left {
					for _, p := range paths {
						a.logRemoval(RemoveLogEntry{Kind: "forget kept", Tool: "git", Path: p, Outcome: "forgotten", Who: "bento's start",
							Look: "kept by a removal no record holds"})
					}
				}
				a.background(func() {
					for dir, paths := range left {
						var stays []string
						a.changeCheckout(paths, func() { stays = tool.ForgetKept(dir, paths) })
						for _, stayed := range stays {
							a.RemoveLog.Record(RemoveLogEntry{At: time.Now(), Kind: "forget kept", Tool: "bento", Path: stayed, Outcome: "left", Who: "bento's start",
								Steps: map[string]float64{}})
						}
					}
				})
			})
		})
	}
}

func (a *App) logSweep(path string) {
	a.RemoveLog.Record(RemoveLogEntry{At: time.Now(), Kind: "sweep", Tool: "bento", Path: path, Outcome: "deleted", Who: "the trash's sweep",
		Steps: map[string]float64{}})
}

func (a *App) restoreRemoved(now time.Time, ev core.WorktreeRestoreRequested) {
	if waiting, running := a.leftDrops[ev.ID]; running {
		a.leftDrops[ev.ID] = append(waiting, func() { a.restoreRemoved(a.now(), ev) })
		return
	}
	k, ok := a.removals.kept[ev.ID]
	if !ok {
		r, rok := a.State.RemovedWorktree(ev.ID)
		if !rok || r.Trash == "" || a.removals.discarding[ev.ID] {
			a.recreateRemoved(now, ev)
			return
		}
		if r.Missing {
			k := a.keptOfRecord(r)
			branch := cmp.Or(r.Head.Branch, r.Worktree.Branch)
			a.apply(now, core.KeepRemovedBranch{ID: ev.ID})
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:   "Couldn't bring back " + k.name + " with its files",
				Body:    core.MissingWords(k.name, k.place, branch),
				Actions: []core.NoticeAction{{Label: "Restore from " + branch, Cmd: core.UndoRemove{ID: ev.ID}}},
			}})
			a.logRemoval(RemoveLogEntry{At: now, Kind: "undo", Worktree: k.name, Tool: "bento", ID: ev.ID, Place: k.place, Path: k.path, Who: "you", Outcome: "its kept folder isn't in the trash: offered from its branch"})
			return
		}
		k = a.keptOfRecord(r)
	}
	if k.busy {
		return
	}
	k.busy = true
	if a.removals.kept == nil {
		a.removals.kept = map[core.ID]*keptRemoval{}
	}
	a.removals.kept[k.wt] = k
	tool, trash, path, branch := a.Worktrees, k.trash, k.path, k.putsOn()
	a.background(func() {
		var back worktree.Restored
		var err error
		a.changeCheckout([]string{path, trash}, func() { back, err = tool.Restore(trash, path, branch) })
		lockSaid := ""
		if err == nil {
			lockSaid = a.lockBack(k, path)
		}
		a.post(func() {
			now := a.now()
			delete(a.removals.kept, k.wt)
			if err == nil {
				err = a.Dispatch(now, core.RestoreWorktree{ID: k.wt, PlaceProved: true})
			}
			if err != nil {
				a.undoFailed(now, k, err)
				return
			}
			title, body := restoredWords(k, branch, back)
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title: title,
				Body:  body + lockSaid + "Its tabs are back as after a restart: agents resume their sessions, shells start fresh.",
				Info:  true, Until: now.Add(DoneRemovalFor),
			}})
		})
	})
}

func (k *keptRemoval) putsOn() string {
	if k.head.HeldBy != "" {
		return ""
	}
	return k.head.Branch
}

func restoredWords(k *keptRemoval, branch string, back worktree.Restored) (title, body string) {
	short := func(o git.Oid) string { return string(o[:min(7, len(o))]) }
	switch {
	case branch == "" || back.Branch != "" && !back.Remade:
		return "Restored worktree " + k.name, ""
	case back.Remade:
		return "Restored worktree " + k.name, back.Branch + " is back at " + short(back.At) + ". "
	case back.Moved != "":
		return fmt.Sprintf("Restored %s on %s at %s, on no branch: %s is now at %s.", k.name, k.place, short(back.At), branch, short(back.Moved)), ""
	case back.In != "":
		return fmt.Sprintf("Restored %s on %s at %s, on no branch: %s is checked out in %s.", k.name, k.place, short(back.At), branch, back.In), ""
	}
	return "Restored worktree " + k.name, ""
}

func (a *App) undoFailed(now time.Time, k *keptRemoval, err error) {
	if _, ok := a.State.RemovedWorktree(k.wt); !ok {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't bring back " + k.name + ": " + restoreWhy(err)}})
		return
	}
	id, trash := k.wt, k.trash
	if errors.Is(err, worktree.ErrForgotten) {
		a.apply(now, core.KeptUnregistered{ID: id})
		r, _ := a.State.RemovedWorktree(id)
		shown := a.State.WorktreePlace(r.Worktree).FolderThere(trash)
		a.apply(now, core.AddNotice{Notice: core.UnregisteredNotice(k.name, shown, trash, a.State.OnRemEnvWhy(trash) != "")})
		a.logRemoval(RemoveLogEntry{At: now, Kind: "undo", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Deleted: trash, Who: "you", Outcome: "failed", Error: err.Error()})
		return
	}
	_ = a.Dispatch(now, core.KeepRemovalAt{ID: id, Trash: trash, Repo: k.dir, Until: now.Add(core.KeptFor)})
	r, _ := a.State.RemovedWorktree(id)
	shown := a.State.WorktreePlace(r.Worktree).FolderThere(trash)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:   "Couldn't bring back " + k.name + ": " + restoreWhy(err),
		Body:    "Its files wait in " + shown + " on " + k.place + ".",
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.UndoRemove{ID: id}}},
	}})
	a.logRemoval(RemoveLogEntry{At: now, Kind: "undo", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Deleted: trash, Who: "you", Outcome: "failed", Error: err.Error()})
}

func restoreWhy(err error) string {
	var pe *fs.PathError
	switch {
	case errors.Is(err, worktree.ErrForgotten):
		return "git no longer knows it"
	case errors.As(err, &pe):
		return said.Of(pe.Err)
	}
	return strings.TrimSuffix(err.Error(), ".")
}

func restoreFailure(err error, k *keptRemoval) string {
	if errors.Is(err, worktree.ErrForgotten) {
		return "Git no longer knows it: its worktrees were pruned meanwhile. The files wait in " + k.trash + " for a day; New Worktree checks the branch out again."
	}
	var pe *fs.PathError
	switch {
	case errors.As(err, &pe) && errors.Is(err, fs.ErrNotExist) && pe.Op == "stat":
		return "The checkout is no longer in the Trash."
	case errors.As(err, &pe):
		return "The checkout couldn't be moved back from the Trash (" + said.Of(pe.Err) + ")."
	}
	return errWords(err)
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
	if ask.NoUndo != "" {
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
		n := core.Notice{Title: "Couldn't bring back " + name, Body: body, SpacePath: sp.Path}
		if _, ok := a.State.RemovedWorktree(ev.ID); ok {
			n.Actions = []core.NoticeAction{{Label: "Try Again", Cmd: core.UndoRemove{ID: ev.ID}}}
		}
		a.apply(now, core.AddNotice{Notice: n})
	}
	settings, err := a.worktreeSettings(sp)
	if err != nil {
		failed(now, settingsUnread(err))
		return
	}
	if scriptMoved(settings.OnCreate, asked) {
		a.askAgain(now, sp, "Couldn't bring back "+name, "on-create", func() { a.recreateRemoved(now, ev) })
		return
	}
	settings.RunScript = runScript && settings.OnCreate == asked
	if a.removals.recreating == nil {
		a.removals.recreating = map[core.ID]bool{}
	}
	a.removals.recreating[ev.ID] = true
	tool, dir := a.Worktrees, expandHome(a.Files, sp.Worktrees[0].Path)
	if why := a.State.WorktreePlace(r.Worktree).GoneWhy(); why != "" {
		delete(a.removals.recreating, ev.ID)
		failed(now, strings.ToUpper(why[:1])+why[1:]+".")
		return
	}
	if h, ok := a.State.RemEnv(r.Worktree.RemEnv); ok {
		dir = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, remEnvCloneDir(h, expandHome(a.Files, sp.Path))))
	}
	opts := worktree.CreateOptions{Branch: r.Worktree.Branch, Existing: true, Path: expandHome(a.Files, r.Worktree.Path), Settings: settings}
	branchAt := r.BranchAt
	a.background(func() {
		if branchAt != "" && !worktree.BranchExists(a.gitAt(dir), opts.Branch) {
			opts.Existing, opts.Base = false, branchAt
		}
		var res worktree.CreateResult
		a.changeCheckout([]string{opts.Path}, func() { res = tool.Create(context.Background(), dir, opts, worktree.CreateWatch{}) })
		a.post(func() {
			now := a.now()
			delete(a.removals.recreating, ev.ID)
			if res.Err != nil && res.Path == "" {
				failed(now, gitSaid(res.Output, res.Err))
				return
			}
			if err := a.Dispatch(now, core.RestoreWorktree{ID: ev.ID}); err != nil {
				failed(now, sentenceCase(err.Error()))
				a.dropUnlisted(sp.ID, dir, res.Path, r.Worktree.Branch, a.State.PlaceName(r.Worktree.RemEnv))
				return
			}
			body := "Made again from its branch " + r.Worktree.Branch + ": its tabs are back as after a restart, agents resume their sessions, shells start fresh. Files git ignores did not come back."
			if res.Err != nil {
				body = "Made again from its branch " + r.Worktree.Branch + ", but " + scriptFailed("its on-create script", res.Err, res.Output)
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Brought back worktree " + name, Body: body, Info: res.Err == nil, Until: now.Add(DoneRemovalFor)}})
		})
	})
}

func (a *App) dropUnlisted(spaceID core.ID, dir, path, branch, place string) {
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
	a.dropAsMade(dir, path, branch, false, place, nil)
}

func sameGonePath(fsys files.FS, a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	return filepath.Base(a) == filepath.Base(b) && samePath(fsys, filepath.Dir(a), filepath.Dir(b))
}

func samePath(fsys files.FS, a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := fsys.EvalSymlinks(a)
	rb, errB := fsys.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

type heldTrash struct {
	mu    sync.Mutex
	paths []string
}

func (h *heldTrash) has(path string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.paths, path)
}

func (a *App) noteHeldTrash() {
	var paths []string
	for _, r := range a.State.Removed {
		if r.Trash != "" {
			paths = append(paths, expandHome(a.Files, r.Trash))
		}
	}
	h := &a.removals.held
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Equal(h.paths, paths) {
		h.paths = paths
	}
}

func (a *App) readKeptStay(id core.ID) {
	r, ok := a.State.RemovedWorktree(id)
	if !ok || !strings.HasPrefix(r.Look.Stay, "on ") {
		return
	}
	k := a.keptOfRecord(r)
	g, at := a.gitAt(k.dir), git.Oid(r.Head.At)
	head := git.Ref("refs/heads/" + strings.TrimPrefix(r.Look.Stay, "on "))
	a.background(func() {
		ctx := context.Background()
		got, err := g.Resolve(ctx, head)
		if err != nil {
			return
		}
		gone := got[head] == ""
		if !gone && at != "" && got[head] != at {
			held, err := g.IsAncestor(ctx, at, got[head])
			if err != nil {
				return
			}
			gone = !held
		}
		a.post(func() { a.apply(a.now(), core.KeptStayRead{ID: id, Gone: gone}) })
	})
}
