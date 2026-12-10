package app

import (
	"cmp"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const lookAgainEvery = 30 * time.Second

type removalSeen struct {
	r                        core.RemovedWorktree
	atPlace, inTrash, silent bool
	ours                     bool
	unregistered             bool
	found                    string
}

func (a *App) lookAtRemovals() {
	if a.removals.looking {
		return
	}
	var records []core.RemovedWorktree
	for _, r := range a.State.Removed {
		if !r.Gone || r.Trash != "" {
			records = append(records, r)
		}
	}
	if len(records) == 0 {
		return
	}
	a.removals.looking = true
	fsys := a.Files
	paths := make([]string, len(records))
	repos := make([]string, len(records))
	for i, r := range records {
		paths[i] = expandHome(fsys, r.Worktree.Path)
		repos[i] = r.Repo
		if repos[i] == "" {
			if sp, ok := a.State.Space(r.SpaceID); ok && len(sp.Worktrees) > 0 && r.Worktree.RemEnv == sp.Worktrees[0].RemEnv {
				repos[i] = sp.Worktrees[0].Path
			}
		}
		if repos[i] != "" {
			repos[i] = expandHome(fsys, repos[i])
		}
	}
	tool := a.Worktrees
	held := map[string]bool{}
	for _, r := range a.State.Removed {
		if r.Trash != "" {
			held[filepath.Clean(expandHome(fsys, r.Trash))] = true
		}
	}
	a.background(func() {
		seen := make([]removalSeen, len(records))
		for i, r := range records {
			seen[i] = removalSeen{r: r}
			if repos[i] != "" {
				if _, err := fsys.Lstat(filepath.Join(repos[i], ".git")); err != nil {
					seen[i].silent = true
					continue
				}
			}
			_, err := fsys.Lstat(paths[i])
			seen[i].atPlace = err == nil
			silent := err != nil && !errors.Is(err, fs.ErrNotExist)
			if err != nil && !silent {
				fi, perr := fsys.Lstat(filepath.Dir(paths[i]))
				if perr != nil && !errors.Is(perr, remenv.ErrOutside) || perr == nil && !fi.IsDir() {
					silent = true
				}
			}
			if r.Trash != "" {
				_, terr := fsys.Lstat(r.Trash)
				seen[i].inTrash = terr == nil
				silent = silent || terr != nil && !errors.Is(terr, fs.ErrNotExist)
			}
			var rerr error
			if seen[i].inTrash && r.Gone && !r.Unregistered {
				var registered bool
				registered, rerr = tool.Registered(r.Trash, paths[i])
				seen[i].unregistered = rerr == nil && !registered
			}
			if !silent && rerr == nil && r.Gone && r.Trash != "" && !seen[i].inTrash {
				seen[i].found, _, rerr = tool.FindKept(filepath.Dir(r.Trash), paths[i], func(p string) bool { return held[filepath.Clean(p)] })
			}
			switch {
			case rerr != nil:
			case seen[i].atPlace && r.Gone && r.Trash != "":
				seen[i].ours, rerr = tool.KeptCheckoutAt(paths[i], r.Trash)
			case seen[i].atPlace && !r.Gone:
				seen[i].ours, rerr = tool.CutCheckoutAt(paths[i])
			}
			seen[i].silent = silent || rerr != nil
		}
		a.post(func() { a.settleSeen(seen) })
	})
}

func (a *App) settleSeen(seen []removalSeen) {
	a.removals.looking = false
	now := a.now()
	for _, s := range seen {
		id := s.r.Worktree.ID
		if s.silent {
			a.removals.lookAgain = now.Add(lookAgainEvery)
			continue
		}
		if a.removals.kept[id] != nil || a.removals.discarding[id] {
			continue
		}
		k := a.keptOfRecord(s.r)
		if s.unregistered {
			a.apply(now, core.KeptUnregistered{ID: id})
		}
		switch {
		case !s.r.Gone && s.atPlace && s.inTrash:
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:    k.name + " on " + k.place + " was being removed when bento quit: there is a folder both at its place and in bento's trash",
				Body:     "bento moved neither: " + k.path + " and " + k.trash + ". Move the one at its place away, then Try Again brings back the one in the trash.",
				Actions:  []core.NoticeAction{{Label: "Try Again", Cmd: core.PutBackCutShort{ID: id}}},
				NoNotNow: true,
			}})
			a.logRemoval(RemoveLogEntry{At: now, Kind: "cut short", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Who: "bento, at its start", Outcome: "both at its place and in the trash: " + k.trash})
		case !s.r.Gone && s.atPlace && !s.ours:
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:    k.name + " on " + k.place + " was being removed when bento quit: the folder at its place isn't its checkout",
				Body:     "bento moved nothing: " + k.path + " isn't the checkout it was removing, and " + k.trash + " isn't in bento's trash.",
				NoNotNow: true,
			}})
			a.logRemoval(RemoveLogEntry{At: now, Kind: "cut short", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Who: "bento, at its start", Outcome: "another folder at its place; not in the trash: " + k.trash})
		case !s.r.Gone && s.atPlace:
			a.undoCutAside(k, s.r.Head)
		case !s.r.Gone && s.inTrash:
			a.putBackCutShort(k)
		case !s.r.Gone:
			_ = a.Dispatch(now, core.SettleCutShort{ID: id})
			body := "Its tabs are in Recent Tabs."
			if !s.r.KeptUntil.IsZero() {
				body = "Its files weren't in bento's trash on " + k.place + " either. " + body
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:    k.name + " on " + k.place + " was being removed when bento quit: its folder is gone",
				Body:     body,
				NoNotNow: true,
			}})
			a.logRemoval(RemoveLogEntry{At: now, Kind: "cut short", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Who: "bento, at its start", Outcome: "gone"})
		case !s.inTrash && s.atPlace && !s.ours:
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:    k.name + " on " + k.place + " was being brought back when bento quit: the folder at its place isn't its checkout",
				Body:     "bento moved nothing: " + k.path + " is another worktree's, and " + k.trash + " isn't in bento's trash.",
				NoNotNow: true,
			}})
			a.logRemoval(RemoveLogEntry{At: now, Kind: "cut short", Worktree: k.name, Tool: "git", ID: id, Place: k.place, Path: k.path, Who: "bento, at its start", Outcome: "another folder at its place; not in the trash: " + k.trash})
		case !s.inTrash && s.atPlace:
			tool, path, branch := a.Worktrees, k.path, k.putsOn()
			a.background(func() {
				a.changeCheckout([]string{path}, func() {
					if _, err := tool.Unkeep(path, k.trash, branch); err == nil {
						_ = a.lockBack(k, path)
					}
				})
				a.post(func() { _ = a.Dispatch(a.now(), core.RestoreWorktree{ID: id}) })
			})
		case !s.inTrash && s.found != "":
			_ = a.Dispatch(now, core.KeepRemovalAt{ID: id, Trash: s.found, Repo: s.r.Repo, Until: s.r.KeptUntil})
			a.logRemoval(RemoveLogEntry{At: now, Kind: "kept", Worktree: k.name, Tool: "bento", ID: id, Place: k.place, Path: k.path, Who: "bento, at its start", Outcome: "its kept folder found as " + s.found})
		case !s.inTrash && !s.r.Missing:
			a.apply(now, core.KeptMissing{ID: id})
		case !s.inTrash:
		case s.r.KeptUntil.IsZero():
			a.background(a.endKept(now, k, false))
		}
	}
	a.endExpiredKept(now)
}

func (a *App) putBackCutShort(k *keptRemoval) {
	tool, trash, path, id, branch := a.Worktrees, k.trash, k.path, k.wt, k.putsOn()
	a.background(func() {
		var err error
		a.changeCheckout([]string{path, trash}, func() { _, err = tool.Restore(trash, path, branch) })
		if err == nil {
			_ = a.lockBack(k, path)
		}
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title:    "Couldn't bring back " + k.name + ": " + restoreWhy(err),
					Body:     "bento quit while it was being removed. Its record and its files stay: they wait in " + trash + " on " + k.place + ".",
					Actions:  []core.NoticeAction{{Label: "Try Again", Cmd: core.PutBackCutShort{ID: id}}},
					NoNotNow: true,
				}})
				return
			}
			_ = a.Dispatch(now, core.SettleCutShort{ID: id, Back: true})
		})
	})
}

func (a *App) putBackCutShortOf(id core.ID) {
	for _, r := range a.State.CutShortRemovals() {
		if r.Worktree.ID == id && r.Trash != "" {
			a.putBackCutShort(a.keptOfRecord(r))
			return
		}
	}
}

func (a *App) lookAgainIfDue(now time.Time) {
	if a.removals.lookAgain.IsZero() || now.Before(a.removals.lookAgain) {
		return
	}
	a.removals.lookAgain = time.Time{}
	a.lookAtRemovals()
}

func (a *App) undoCutAside(k *keptRemoval, head core.KeptHead) {
	tool, path, id := a.Worktrees, k.path, k.wt
	h := worktree.KeptHead{Branch: head.Branch, At: git.Oid(head.At), HeldBy: head.HeldBy}
	a.background(func() {
		var back worktree.Restored
		var err error
		a.changeCheckout([]string{path}, func() { back, err = tool.UndoCutAside(path, h) })
		_ = a.lockBack(k, path)
		a.post(func() {
			now := a.now()
			_ = a.Dispatch(now, core.SettleCutShort{ID: id, Back: true})
			if !h.Detaches() || err == nil && back.Branch != "" {
				name := k.name + " on " + k.place
				act := core.AskRemoveWorktree{WorktreeID: id, Called: name}
				if wt, ok := a.State.Worktree(id); ok {
					act = a.State.AskRemove(wt)
				}
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title:    "bento quit before it removed " + name + ": it is as it was, its tabs are back.",
					Actions:  []core.NoticeAction{{Label: "Remove Worktree…", Cmd: act}},
					NoNotNow: true,
				}})
				return
			}
			short := func(o git.Oid) string { return string(o[:min(7, len(o))]) }
			why := ""
			switch {
			case err != nil:
				why = "bento couldn't read it: " + said.Of(err)
			case back.In != "":
				why = h.Branch + " is now checked out in " + a.worktreeNamed(back.In)
			case back.Moved != "":
				why = h.Branch + " is now at " + short(back.Moved)
			default:
				why = h.Branch + " is now elsewhere"
			}
			at := cmp.Or(back.At, h.At)
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:     k.name + " on " + k.place + " is on no branch at " + short(at) + ": its removal was cut before it began. " + why + ".",
				Open:      core.OpenWorktree{ID: id},
				OpenLabel: "Show Worktree",
				NoNotNow:  true,
			}})
		})
	})
}

func (a *App) worktreeNamed(path string) string {
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if samePath(a.Files, expandHome(a.Files, w.Path), path) {
				return w.DisplayName()
			}
		}
	}
	return filepath.Base(path)
}
