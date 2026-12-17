package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const RevertUndoFor = 10 * time.Second

type rollbackSnap struct {
	wt      core.ID
	back    gitdiff.RolledBack
	trashed []core.TrashedFile
	at      time.Time
	title   string
	path    string
}

type reverts struct {
	seq   int
	snaps map[string]rollbackSnap
}

func (r *reverts) keep(s rollbackSnap) string {
	if r.snaps == nil {
		r.snaps = map[string]rollbackSnap{}
	}
	for _, old := range r.snaps {
		if old.wt != s.wt {
			continue
		}
		earlier := old.back.Files
		for i := range earlier {
			for _, f := range s.back.Files {
				earlier[i].Then(f)
			}
		}
	}
	r.seq++
	tok := fmt.Sprintf("revert-%d", r.seq)
	r.snaps[tok] = s
	return tok
}

func rollbackKind(tok string) string { return "rollback:" + tok }

func (r *reverts) prune(notices []core.Notice, now time.Time) {
	if len(r.snaps) == 0 {
		return
	}
	offered := map[string]bool{}
	for _, n := range notices {
		for _, act := range n.Actions {
			if undo, ok := act.Cmd.(core.UndoRevert); ok {
				offered[undo.Token] = true
			}
		}
	}
	var kept []string
	for tok, s := range r.snaps {
		switch {
		case offered[tok]:
		case now.Sub(s.at) < RestoreFor:
			kept = append(kept, tok)
		default:
			delete(r.snaps, tok)
		}
	}
	if len(kept) <= restoreKept {
		return
	}
	slices.SortFunc(kept, func(x, y string) int { return r.snaps[y].at.Compare(r.snaps[x].at) })
	for _, tok := range kept[restoreKept:] {
		delete(r.snaps, tok)
	}
}

func (a *App) revert(ev core.RevertRequested) { a.revertThen(ev, nil) }

func (a *App) revertThen(ev core.RevertRequested, then func(error)) {
	if then == nil {
		then = func(error) {}
	}
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		then(errors.New("the worktree is gone"))
		return
	}
	dir := expandHome(a.Files, wt.Path)
	finish := a.startBusy(core.RevertChanges{WorktreeID: ev.WorktreeID, Path: ev.Path})
	blocks := make([]gitdiff.Block, len(ev.Blocks))
	for i, b := range ev.Blocks {
		blocks[i] = gitdiff.Block{HunkID: b.HunkID, From: b.From, To: b.To}
	}
	a.background(func() {
		snap := gitdiff.SnapBefore(a.Files, dir, ev.Path)
		err := gitdiff.Revert(a.Files, context.Background(), a.gitAt(dir), dir, ev.Path, blocks)
		snap.SnapAfter(a.Files, dir)
		a.post(func() {
			now := a.now()
			finish(err != nil)
			defer a.refreshChanges(wt.ID)
			name := path.Base(ev.Path)
			switch {
			case errors.Is(err, gitdiff.ErrStale):
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: name + " changed; nothing rolled back", Body: "The change moved on before the rollback ran. Look again and retry."}})
				then(fmt.Errorf("%s changed since: nothing was rolled back", ev.Path))
				return
			case err != nil:
				n := core.Notice{}
				gitFailed(&n, "Rollback failed", "", err)
				a.apply(now, core.AddNotice{Notice: n})
				then(err)
				return
			}
			a.apply(now, core.ShipRolledBack{WorktreeID: wt.ID, Paths: []string{ev.Path}, Changes: len(ev.Blocks)})
			title := fmt.Sprintf("Rolled back %s in %s", plural(len(ev.Blocks), "change", "changes"), name)
			tok := a.reverts.keep(rollbackSnap{wt: wt.ID, back: gitdiff.RolledBack{Files: []gitdiff.FileSnap{snap}}, at: now, title: title, path: ev.Path})
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:      title,
				Body:       ev.Path,
				Info:       true,
				Until:      now.Add(RevertUndoFor),
				Kind:       rollbackKind(tok),
				WorktreeID: wt.ID,
				Actions:    []core.NoticeAction{{Label: "Undo", Cmd: core.UndoRevert{WorktreeID: wt.ID, Path: ev.Path, Token: tok}}},
			}})
			then(nil)
		})
	})
}

func (a *App) rollback(ev core.ChangesActionRequested) { a.rollbackThen(ev, nil) }

func (a *App) rollbackThen(ev core.ChangesActionRequested, then func(error)) {
	hand := then == nil
	if then == nil {
		then = func(error) {}
	}
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		then(errors.New("the worktree is gone"))
		return
	}
	dir := expandHome(a.Files, wt.Path)
	finish := a.startBusy(core.ChangesAction{WorktreeID: ev.WorktreeID, Paths: ev.Paths})
	tr := a.trasher()
	actor := a.actor
	a.background(func() {
		for _, p := range ev.Paths {
			a.waitForSaves(ev.WorktreeID, p, renameSaveWait)
		}
		back, err := gitdiff.Rollback(a.Files, context.Background(), a.gitAt(dir), dir, ev.Paths)
		var trashed []core.TrashedFile
		if err == nil && ev.DeleteUntracked && len(back.Left) > 0 {
			var r files.Root
			if r, err = treeRoot(a.Files, dir); err == nil {
				for _, p := range back.Left {
					var to, full string
					if full, err = git.JoinInside(dir, p); err != nil {
						break
					}
					rel, _ := filepath.Rel(dir, full)
					if to, err = trashHeld(tr, r, dir, rel); err != nil {
						err = fmt.Errorf("%s: %w", p, err)
						break
					}
					trashed = append(trashed, core.TrashedFile{Path: p, Trashed: to})
				}
				r.Close()
			}
		}
		a.post(func() {
			defer a.acting(actor)()
			now := a.now()
			finish(err != nil)
			defer a.refreshChanges(wt.ID)
			if len(trashed) > 0 {
				defer a.refreshFileList(wt.ID)
			}
			if err != nil {
				n := core.Notice{}
				gitFailed(&n, "Rollback failed", "", err)
				a.apply(now, core.AddNotice{Notice: n})
				err = counted(err, func(u *reportpb.Usage) { u.Shipping.ChangesRolledBack.Failed++ })
				if hand {
					a.Analytics.Error(a.actorCtx(), err)
				}
			} else {
				a.count(func(u *reportpb.Usage) { u.Shipping.ChangesRolledBack.Ok++ })
			}
			defer then(err)
			n := len(back.Files) + len(trashed)
			if n == 0 {
				return
			}
			var paths []string
			for _, f := range back.Files {
				paths = append(paths, f.Path)
			}
			for _, f := range trashed {
				paths = append(paths, f.Path)
			}
			a.apply(now, core.ShipRolledBack{WorktreeID: wt.ID, Paths: paths})
			first := ev.Paths[0]
			title, body := "Rolled back "+path.Base(first), first
			if len(ev.Paths) > 1 {
				title, body = "Rolled back "+plural(n, "file", "files"), rolledBackBody(len(back.Files), len(trashed))
			}
			tok := a.reverts.keep(rollbackSnap{wt: wt.ID, back: back, trashed: trashed, at: now, title: title, path: first})
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title:      title,
				Body:       body,
				Info:       true,
				Until:      now.Add(RevertUndoFor),
				Kind:       rollbackKind(tok),
				WorktreeID: wt.ID,
				Actions:    []core.NoticeAction{{Label: "Undo", Cmd: core.UndoRevert{WorktreeID: wt.ID, Path: first, Token: tok}}},
			}})
		})
	})
}

func rolledBackBody(restored, trashed int) string {
	var parts []string
	if restored > 0 {
		parts = append(parts, fmt.Sprintf("%d back at HEAD", restored))
	}
	if trashed > 0 {
		parts = append(parts, plural(trashed, "new file", "new files")+" in the Trash")
	}
	return strings.Join(parts, " · ")
}

func (a *App) undoRevert(ev core.UndoRevertRequested) {
	snap, ok := a.reverts.snaps[ev.Token]
	_, wt, wtOK := a.worktreeOf(ev.WorktreeID)
	name := path.Base(ev.Path)
	if !ok || !wtOK {
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Nothing to undo", Body: "The rollback of " + name + " is too old to undo."}})
		return
	}
	delete(a.reverts.snaps, ev.Token)
	dir := expandHome(a.Files, wt.Path)
	total := len(snap.back.Files) + len(snap.trashed)
	what := name
	if total > 1 {
		what = plural(total, "file", "files")
	}
	finish := a.startBusy(core.UndoRevert{WorktreeID: ev.WorktreeID, Path: ev.Path})
	a.background(func() {
		var errs []error
		taken := 0
		for _, f := range snap.trashed {
			to, err := git.JoinInside(dir, f.Path)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if _, err := a.Files.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
				taken++
				continue
			}
			if err := a.Files.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				errs = append(errs, err)
				continue
			}
			if err := a.placeTrasher().Restore(f.Trashed, to); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", f.Path, err))
			}
		}
		kept, err := gitdiff.UndoRollback(a.Files, context.Background(), a.gitAt(dir), dir, snap.back)
		if err != nil {
			errs = append(errs, err)
		}
		err = errors.Join(errs...)
		left := len(kept) + taken
		a.post(func() {
			now := a.now()
			finish(err != nil || left > 0)
			defer a.refreshChanges(wt.ID)
			if len(snap.trashed) > 0 {
				defer a.refreshFileList(wt.ID)
			}
			switch {
			case err != nil:
				n := core.Notice{}
				gitFailed(&n, "Undo failed", "", err)
				a.apply(now, core.AddNotice{Notice: n})
			case left == total:
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: what + " changed since the rollback", Body: "Nothing restored, so the newer edit is kept."}})
			case left > 0:
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title: fmt.Sprintf("Restored %d of %s", total-left, what),
					Body:  plural(left, "file", "files") + " changed since the rollback and stayed as they are.",
					Info:  true, Until: now.Add(DoneNoticeFor),
				}})
			default:
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Restored " + what, Body: "The rolled back changes are back.", Info: true, Until: now.Add(DoneNoticeFor)}})
			}
		})
	})
}
