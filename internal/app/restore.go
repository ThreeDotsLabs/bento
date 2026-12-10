package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	RestoreFor  = time.Hour
	restoreKept = 10
)

type doneUpdate struct {
	at    time.Time
	title string
	undo  core.UndoUpdate
}

func (a *App) keepUpdate(now time.Time, title string, undo core.UndoUpdate) {
	a.updatesDone = append(a.updatesDone, doneUpdate{at: now, title: title, undo: undo})
	a.updatesDone = slices.DeleteFunc(a.updatesDone, func(u doneUpdate) bool { return now.Sub(u.at) >= RestoreFor })
	if n := len(a.updatesDone); n > restoreKept {
		a.updatesDone = a.updatesDone[n-restoreKept:]
	}
}

type restorable struct {
	item, what, then string
	space            core.ID
	at               time.Time
	cmd              core.Command
	move             core.ID
}

func (a *App) restorables(sc toolScope) []restorable {
	now := a.now()
	var out []restorable
	place := func(wt core.ID) (core.ID, string) {
		sp, w, ok := a.worktreeOf(wt)
		if !ok {
			return "", ""
		}
		return sp.ID, sp.Name + " / " + w.DisplayName()
	}
	for _, r := range a.State.Recent {
		if !r.Closed || core.PlaceByContent(r.Kind) {
			continue
		}
		sp, where := place(r.WorktreeID)
		if sp == "" {
			continue
		}
		then := "a new shell where it was"
		if r.Kind == core.PaneAgent {
			then = "its agent resumes its conversation"
		}
		out = append(out, restorable{item: "tab:" + string(r.TabID), what: "the tab “" + r.Title + "” in " + where, then: then, space: sp, at: r.At, cmd: core.ReopenTab{ID: r.TabID}})
	}
	for _, c := range a.State.ClosedSpaces {
		then := "its agents start again, each resuming its conversation"
		if !c.Final {
			then = "as its balloon's Undo: everything as it was"
		}
		out = append(out, restorable{item: "space:" + string(c.Space.ID), what: "the space " + c.Space.Name, then: then, space: c.Space.ID, at: c.Until, cmd: core.UndoCloseSpace{ID: c.Space.ID}})
	}
	for _, r := range a.State.Removed {
		if !r.Gone || r.RestoreRefused() != "" {
			continue
		}
		sp, ok := a.State.Space(r.SpaceID)
		if !ok {
			continue
		}
		then := "its checkout moves back, with its tabs and agents"
		if r.Lasting {
			then = "made again from its branch, with its tabs and agents"
		}
		if r.Trash != "" && !r.KeptUntil.IsZero() {
			then += "; its files wait in bento's trash on " + a.State.PlaceName(r.Worktree.RemEnv) + ", in " + r.Trash + ", until " + r.KeptUntil.Local().Format("Jan 2 15:04")
		}
		what := "the worktree " + sp.Name + " / " + r.Worktree.DisplayName() + ", removed"
		if r.By != "" {
			what += " " + r.By
		}
		out = append(out, restorable{item: "worktree:" + string(r.Worktree.ID), what: what, then: then, space: sp.ID, at: r.At, cmd: core.UndoRemove{ID: r.Worktree.ID}})
	}
	for _, f := range a.State.SetAsideNow(now) {
		if !f.Ended {
			continue
		}
		place := a.State.PlaceName(f.RemEnv)
		then := "its folder is at " + a.State.PlaceIn(f.RemEnv).FolderThere(f.Path) + " again, on " + f.Branch + " where that is free, with no row; " + cmpOr(f.Agent, string(core.AgentClaude)) + " stays on " + a.State.PlaceName(f.To)
		out = append(out, restorable{item: setAsideItem(f.ID), what: f.Branch + "'s old folder on " + place + ", set aside by the move to " + a.State.PlaceName(f.To), then: then, space: f.SpaceID, at: f.At, cmd: core.RestoreSetAside{ID: f.ID}})
	}
	for id, run := range a.moves.done {
		if now.Sub(run.doneAt) >= RestoreFor {
			continue
		}
		out = append(out, restorable{item: "move:" + string(id), what: plural(len(run.req.Paths), "file", "files") + " moved from " + run.srcName + " to " + run.dstName,
			then: "they go back to " + run.srcName + ", unless one changed since", space: run.space, at: run.doneAt, move: id})
	}
	for tok, s := range a.reverts.snaps {
		sp, where := place(s.wt)
		if sp == "" {
			continue
		}
		out = append(out, restorable{item: "rollback:" + tok, what: s.title + " (" + where + ")", then: "what it threw away is written back, unless the file changed since", space: sp, at: s.at,
			cmd: core.UndoRevert{WorktreeID: s.wt, Path: s.path, Token: tok}})
	}
	for i, u := range a.updatesDone {
		sp, where := place(u.undo.WorktreeID)
		if sp == "" {
			continue
		}
		out = append(out, restorable{item: "update:" + strconv.Itoa(i), what: u.title + " (" + where + ")", then: "the branch goes back where it was, unless it moved on since", space: sp, at: u.at, cmd: u.undo})
	}
	out = slices.DeleteFunc(out, func(r restorable) bool { return !sc.allows(r.space) })
	slices.SortStableFunc(out, func(x, y restorable) int { return y.at.Compare(x.at) })
	return out
}

func setAsideItem(id core.ID) string { return "aside:" + string(id) }

type restoreArgs struct {
	Item  string   `json:"item"`
	Why   string   `json:"why"`
	Ref   string   `json:"ref"`
	After []string `json:"after"`
}

func (a *App) restoreTool(sc toolScope, raw json.RawMessage) (core.ApprovalItem, string, error) {
	var args restoreArgs
	if err := decode(raw, &args); err != nil {
		return core.ApprovalItem{}, "", err
	}
	all := a.restorables(sc)
	now := a.now()
	if strings.TrimSpace(args.Item) == "" {
		if len(all) == 0 {
			return core.ApprovalItem{}, "Nothing to restore: no closed tab, closed space, removed worktree, folder a move set aside, move, rollback or update can come back now.", nil
		}
		var b strings.Builder
		b.WriteString("What can come back, newest first (restore with item):\n")
		for _, r := range all {
			fmt.Fprintf(&b, "- %s: %s, %s; %s\n", r.item, r.what, gitAgo(now.Sub(r.at)), r.then)
		}
		return core.ApprovalItem{}, b.String(), nil
	}
	i := slices.IndexFunc(all, func(r restorable) bool { return r.item == strings.TrimSpace(args.Item) })
	if i < 0 {
		return core.ApprovalItem{}, "", fmt.Errorf("nothing to restore as %q: restore without an item lists what can come back", args.Item)
	}
	r := all[i]
	p := map[string]string{core.RestoreParamItem: r.item, core.HandParamWhere: r.then}
	if why := strings.TrimSpace(args.Why); why != "" {
		p[core.HandParamWhy] = why
	}
	row := core.ApprovalItem{Kind: core.KindRestore, Params: p, Replaces: args.Ref, After: args.After, Title: "Restore " + r.what, Verb: "Restore"}
	return row, "", nil
}

func (a *App) executeRestore(sc toolScope, now time.Time, it core.ApprovalItem, done rowDone) {
	item := it.Param(core.RestoreParamItem)
	all := a.restorables(sc)
	i := slices.IndexFunc(all, func(r restorable) bool { return r.item == item })
	if i < 0 {
		done.onErr(errors.New("it can't come back any more: its time is over, or it came back already"))
		return
	}
	r := all[i]
	if r.move != "" {
		a.moveBack(r.move)
		done(rowResult{Note: "moving back: its balloon says how it went"})
		return
	}
	if err := a.Dispatch(now, r.cmd); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Note: "restored: " + r.then})
}
