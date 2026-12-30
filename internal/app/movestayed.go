package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

func (a *App) commitsNotThere(ctx context.Context, r, there git.Repo) (int, error) {
	if err := a.lookFailed("commits"); err != nil {
		return 0, err
	}
	h, err := r.Head(ctx)
	if err != nil {
		return 0, err
	}
	th, err := there.Head(ctx)
	if err != nil {
		return 0, err
	}
	if h.Oid == "" || h.Oid == th.Oid {
		return 0, nil
	}
	mine, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{h.Oid}, Limit: core.StayedCommitsCap + 1})
	if err != nil {
		return 0, err
	}
	for i, c := range mine {
		in, err := there.IsAncestor(ctx, c.Oid, th.Oid)
		switch {
		case errors.Is(err, git.ErrNotFound):
			in = false
		case err != nil:
			return 0, err
		}
		if in {
			return i, nil
		}
	}
	return len(mine), nil
}

func (a *App) stayedCommitsRead(ctx context.Context, dir, there, branch string, tell moveReadTell) (core.MoveFacts, error) {
	r, t := a.gitAt(dir), a.gitAt(there)
	tell(1, 2, "counting the commits only the old folder has", 0, 0, "")
	n, err := a.commitsNotThere(ctx, r, t)
	f := core.MoveFacts{StayedCommits: n, StayedRead: true}
	if err != nil || n == 0 {
		return f, err
	}
	tell(2, 2, "looking whether "+branch+" there can take them as they are", 0, 0, "")
	f.StayedStay = a.stayedTakeLook(ctx, r, t, there, branch)
	f.StayedTakes = f.StayedStay.Kind == ""
	return f, nil
}

func (a *App) stayedTakeLook(ctx context.Context, r, t git.Repo, there, branch string) core.StayedStay {
	h, err := r.Head(ctx)
	if err != nil {
		return core.StayedStay{Kind: core.StayUnread}
	}
	if stay := stayedOnBranch(h, branch); stay.Kind != "" {
		return stay
	}
	th, err := t.Head(ctx)
	if err != nil {
		return core.StayedStay{Kind: core.StayUnread}
	}
	if op := th.Open.Name(); op != "" {
		return core.StayedStay{Kind: core.StayOpen, Op: op}
	}
	in, err := r.IsAncestor(ctx, th.Oid, h.Oid)
	switch {
	case errors.Is(err, git.ErrNotFound):
		return core.StayedStay{Kind: core.StayOwnCommits}
	case err != nil:
		return core.StayedStay{Kind: core.StayUnread}
	case !in:
		return core.StayedStay{Kind: core.StayOwnCommits}
	}
	dirty, err := a.dirtyPaths(ctx, there)
	if err != nil {
		return core.StayedStay{Kind: core.StayUnread}
	}
	touched, err := dirtyTouched(ctx, r, string(th.Oid), string(h.Oid), dirty)
	if err != nil {
		return core.StayedStay{Kind: core.StayUnread}
	}
	if len(touched) > 0 {
		return core.StayedStay{Kind: core.StayDirty, Files: touched}
	}
	return core.StayedStay{}
}

func stayedOnBranch(h git.Head, branch string) core.StayedStay {
	switch {
	case h.Branch == "":
		return core.StayedStay{Kind: core.StayNoBranch}
	case branch != "" && h.Branch != branch:
		return core.StayedStay{Kind: core.StayOtherBranch, Branch: h.Branch}
	}
	return core.StayedStay{}
}

func (a *App) joinStayedRow(row core.ApprovalItem, ag core.Agent, remEnv core.ID, now bool, p map[string]string) (core.ApprovalItem, bool, error) {
	st, stayed := a.State.Stayed(ag.PaneID)
	if !stayed || st.ToRemEnv != remEnv {
		return row, false, nil
	}
	_, own, _, _ := a.State.Pane(ag.PaneID)
	if b := strings.TrimSpace(p["branch"]); b != "" && b != own.Branch {
		return row, false, nil
	}
	if why := a.State.StayedJoinWhy(ag.PaneID, a.now()); why != "" {
		return row, true, errors.New(why)
	}
	remove := p["remove_there"] != "false"
	p["keep_if_ignored"] = strconv.FormatBool(remove && p["remove_there"] == "")
	p["agent"], p["place"], p["branch"], p["join"] = string(ag.ID), string(remEnv), own.Branch, "true"
	p["remove_there"] = strconv.FormatBool(remove)
	p["when"] = map[bool]string{true: "now", false: "turn_end"}[now]
	row.Title = "Move " + cmp.Or(ag.Name, string(core.AgentClaude)) + " to " + st.To + " with " + st.Name
	row.Detail = MoveWhenWords(now) + " · into " + st.Name + " on " + st.To + ", where " + st.Name + " already is, with its conversation and the uncommitted files missing from that folder; files git ignores stay on " + st.From
	line, keeps := stayedFactsOf(p).StayedCommitsLine(st, own.Branch)
	stays := stayedIgnoredOf(p)
	for _, k := range stayedParams {
		delete(p, k)
	}
	if line != "" && !keeps {
		row.Detail += " · " + line
	}
	switch {
	case keeps:
		row.Detail += " · " + line + core.IgnoredStayToo(stays) + ": the folder on " + st.From + " stays"
	case remove:
		row.Detail += " · then the folder on " + st.From + " is set aside once the last agent in it moved"
		if p["keep_if_ignored"] == "true" {
			row.Detail += "; if files git ignores stay in it, it stays where it is"
		}
	}
	return row, true, nil
}

func (a *App) executeJoinStayed(it core.ApprovalItem, ag core.Agent, done rowDone) {
	cmd := core.JoinStayed{PaneID: ag.PaneID, Now: it.Param("when") == "now", RemoveThere: it.Param("remove_there") == "true",
		KeepIfIgnored: it.Param("keep_if_ignored") == "true"}
	if err := a.Dispatch(a.now(), cmd); err != nil {
		done.onErr(err)
		return
	}
	note := "it moves into its worktree once its turn ends: its tab says how it goes"
	if cmd.Now {
		note = "it moves into its worktree now, a turn under way stopped: its tab says how it goes"
	}
	if st, ok := a.State.Stayed(ag.PaneID); ok {
		_, own, _, _ := a.State.Pane(ag.PaneID)
		if line, _ := a.MoveFacts(ag.PaneID, st.ToRemEnv).StayedCommitsLine(st, own.Branch); line != "" {
			note += "; " + line
		}
	}
	done(rowResult{Note: note})
}

const (
	stayedCommitsParam = "_stayed_commits"
	stayedErrParam     = "_stayed_err"
	stayedIgnoredParam = "_stayed_ignored"
	stayedTakesParam   = "_stayed_takes"
	stayedWhyParam     = "_stayed_why"
)

var stayedParams = []string{stayedCommitsParam, stayedErrParam, stayedIgnoredParam, stayedTakesParam, stayedWhyParam}

func (a *App) readStayedItems(ctx context.Context, caller core.ID, raw json.RawMessage) (json.RawMessage, error) {
	items, err := writeItems(raw)
	if err != nil {
		return raw, nil
	}
	type read struct {
		dir, there, branch string
		taken              []string
	}
	reads := make([]read, len(items))
	if err := a.onLoop(ctx, func() {
		sc := a.scopeOf(caller)
		for i, m := range items {
			for _, k := range stayedParams {
				delete(m, k)
			}
			if arg(m, "worktree") != "" {
				continue
			}
			ag, err := a.restartTarget(sc, arg(m, "agent"))
			if err != nil {
				continue
			}
			st, ok := a.State.Stayed(ag.PaneID)
			if !ok {
				continue
			}
			_, own, _, _ := a.State.Pane(ag.PaneID)
			if _, sw, ok := a.worktreeOf(st.Worktree); ok {
				reads[i] = read{expandHome(a.Files, own.Path), expandHome(a.Files, sw.Path), own.Branch, slices.Clone(st.Mark.Ignored)}
			}
		}
	}); err != nil {
		return nil, err
	}
	for i, r := range reads {
		if r.dir == "" {
			continue
		}
		sf, err := a.stayedCommitsRead(ctx, r.dir, r.there, r.branch, noTell)
		if err != nil {
			items[i][stayedErrParam] = gitSaid("", err)
			continue
		}
		n := sf.StayedCommits
		items[i][stayedCommitsParam] = strconv.Itoa(n)
		if sf.StayedTakes {
			items[i][stayedTakesParam] = "true"
		}
		if sf.StayedStay.Kind != "" {
			if b, err := json.Marshal(sf.StayedStay); err == nil {
				items[i][stayedWhyParam] = string(b)
			}
		}
		if n > 0 && !sf.StayedTakes {
			if stays, err := a.ignoredStayed(ctx, r.dir, r.taken); err == nil && len(stays) > 0 {
				items[i][stayedIgnoredParam] = strings.Join(stays, "\n")
			}
		}
	}
	return json.Marshal(map[string]any{"items": items})
}

func stayedIgnoredOf(p map[string]string) []string {
	if p[stayedIgnoredParam] == "" {
		return nil
	}
	return strings.Split(p[stayedIgnoredParam], "\n")
}

func stayedFactsOf(p map[string]string) core.MoveFacts {
	var f core.MoveFacts
	if why := p[stayedErrParam]; why != "" {
		f.StayedErr, f.StayedRead = why, true
	} else if n, err := strconv.Atoi(p[stayedCommitsParam]); err == nil {
		f.StayedCommits, f.StayedRead = n, true
		f.StayedTakes = p[stayedTakesParam] == "true"
		if w := p[stayedWhyParam]; w != "" {
			_ = json.Unmarshal([]byte(w), &f.StayedStay)
		}
	}
	return f
}
