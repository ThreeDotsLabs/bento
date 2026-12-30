package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type turnStart struct {
	wt             core.ID
	at             time.Time
	before         gitdiff.CountResult
	read, known    bool
	readAt, toolAt time.Time
	prior          *gitdiff.CountResult
	ended          func()
	own, others    map[string]bool
}

const toolNewsLag = time.Second

func (st *turnStart) from() (c gitdiff.CountResult, known bool) {
	if st.known && (st.toolAt.IsZero() || st.readAt.Add(toolNewsLag).Before(st.toolAt)) {
		return st.before, true
	}
	if st.prior != nil {
		return *st.prior, true
	}
	return gitdiff.CountResult{}, false
}

func (a *App) turnWorkFollows(ev core.AgentStatusChanged) {
	was, is := ev.From == core.Working || ev.From == core.Blocked, ev.To == core.Working || ev.To == core.Blocked
	if was == is {
		return
	}
	ag, ok := a.State.Agent(ev.AgentID)
	if !ok || ag.WorktreeID == "" || a.noGitAt(ag.WorktreeID) {
		delete(a.turnStarts, ev.AgentID)
		return
	}
	if is {
		a.turnStarted(ag)
		return
	}
	st := a.turnStarts[ag.ID]
	delete(a.turnStarts, ag.ID)
	if st == nil || st.wt != ag.WorktreeID {
		st = &turnStart{wt: ag.WorktreeID, at: ag.TurnAt, read: true}
	}
	end := func() { a.turnEnded(ag, st) }
	if !st.read {
		st.ended = end
		return
	}
	end()
}

func (a *App) turnStarted(ag core.Agent) {
	st := &turnStart{wt: ag.WorktreeID, at: a.now(), prior: a.uncommitted.lastCount(ag.WorktreeID), own: map[string]bool{}, others: map[string]bool{}}
	if a.turnStarts == nil {
		a.turnStarts = map[core.ID]*turnStart{}
	}
	a.turnStarts[ag.ID] = st
	dir, ok := a.worktreeDir(ag.WorktreeID)
	if !ok {
		st.read = true
		return
	}
	a.background(func() {
		c, err := gitdiff.Count(a.Files, context.Background(), a.gitAt(dir), dir, nil)
		readAt := a.now()
		a.post(func() {
			st.before, st.read, st.known, st.readAt = c, true, err == nil, readAt
			if st.ended != nil {
				st.ended()
			}
		})
	})
}

func (a *App) turnTool(agentID core.ID, at time.Time) {
	if st := a.turnStarts[agentID]; st != nil && st.toolAt.IsZero() {
		st.toolAt = at
	}
}

func (a *App) turnEdited(wt, by core.ID, path string) {
	for id, st := range a.turnStarts {
		switch {
		case id == by:
			st.own[path] = true
		case st.wt == wt:
			st.others[path] = true
		}
	}
}

func (a *App) turnEnded(ag core.Agent, st *turnStart) {
	dir, ok := a.worktreeDir(st.wt)
	if !ok {
		return
	}
	if sp, _, ok := a.worktreeOf(st.wt); ok {
		a.refreshPulls(sp.ID)
	}
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		after, err := gitdiff.Count(a.Files, ctx, r, dir, nil)
		if err != nil {
			return
		}
		work := core.TurnWork{Files: turnFiles(st, after), Head: after.Head}
		if head, ok := st.head(ctx, r); ok && after.Head != head && after.Head != "" {
			work.Commits = commitsToPush(ctx, r, after.Head, []string{head})[head]
			work.Committed = committedToStay(ctx, r, head, after.Head)
		}
		a.post(func() {
			a.uncommitted.keepCount(st.wt, after)
			a.apply(a.now(), core.SetTurnWork{AgentID: ag.ID, Work: work})
		})
	})
}

func (st *turnStart) head(ctx context.Context, r git.Repo) (head string, ok bool) {
	if c, known := st.from(); known {
		return c.Head, true
	}
	if !st.known {
		return "", false
	}
	log, err := r.Reflog(ctx, "HEAD", 100)
	if err != nil || len(log) == 0 {
		return st.before.Head, true
	}
	start := st.at.Truncate(time.Second)
	for _, e := range log {
		if e.At.Before(start) {
			return string(e.Oid), true
		}
	}
	return string(log[len(log)-1].Oid), true
}

func turnFiles(st *turnStart, after gitdiff.CountResult) []string {
	var out []string
	from, known := st.from()
	for p, now := range after.Stamps {
		before, was := from.Stamps[p]
		changed := !was || !before.Same(now)
		if !known && !st.known {
			changed = !now.At.IsZero() && !now.At.Before(st.at)
		}
		if st.own[p] || changed && !st.others[p] {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func commitsToPush(ctx context.Context, r git.Repo, head string, olds []string) map[string]int {
	if url, err := gitdiff.RemoteURL(ctx, r, "origin"); err != nil || url == "" {
		return nil
	}
	since := map[string]int{}
	for _, old := range olds {
		if n, err := gitdiff.CountLog(ctx, r, head, old); err == nil {
			since[old] = n
		}
	}
	return since
}

func committedToStay(ctx context.Context, r git.Repo, head, after string) *core.TurnCommitted {
	if _, err := gitdiff.RemoteURL(ctx, r, "origin"); !errors.Is(err, git.ErrNotFound) {
		return nil
	}
	c, ok, err := gitdiff.CommittedFrom(ctx, r, head, after)
	if err != nil || !ok || c.Files == 0 {
		return nil
	}
	return &core.TurnCommitted{Files: c.Files, OID: c.Newest.OID, Short: c.Newest.Short, Subject: c.Newest.Subject}
}

func (a *App) turnHeads(wt core.ID) []string {
	var heads []string
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt && ag.TurnWork != nil && ag.TurnWork.Head != "" && !ag.InTurn() && !slices.Contains(heads, ag.TurnWork.Head) {
			heads = append(heads, ag.TurnWork.Head)
		}
	}
	return heads
}

func (a *App) hasTurnWork(wt core.ID) bool {
	return slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.WorktreeID == wt && ag.TurnWork != nil })
}
