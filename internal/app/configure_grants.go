package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type standingGrant struct {
	id    string
	space core.Space
	words core.PermWords
	grant *core.GrantRef
	shell *core.ShellGrant
}

type grantOut struct {
	ID    string `json:"id"`
	Who   string `json:"who"`
	What  string `json:"what"`
	Where string `json:"where"`
	Space string `json:"space,omitempty"`
	Until string `json:"until"`
	Not   string `json:"not,omitempty"`
	SetBy string `json:"set_by,omitempty"`
}

func grantID(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return fmt.Sprintf("g-%08x", h.Sum32())
}

func refKey(r core.GrantRef) string {
	k := strings.Join([]string{string(r.Scope), string(r.Caller), string(r.WorktreeID), string(r.SpaceID), r.Server, r.Tool, string(r.Kind)}, "\x00")
	if r.Read != nil {
		k += "\x00" + strings.ToLower(r.Read.Repo) + "\x00" + string(r.Read.Area) + "\x00" + strconv.Itoa(r.Read.Number)
	}
	return k
}

func (a *App) standingGrants() []standingGrant {
	var out []standingGrant
	seen := map[string]bool{}
	add := func(sp core.Space, x core.Standing) {
		ref := x.Ref
		id := grantID(refKey(ref))
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, standingGrant{id: id, space: sp, words: x.Words, grant: &ref})
	}
	for _, sp := range a.State.Spaces {
		for _, x := range a.State.StandingIn(sp.ID) {
			add(sp, x)
		}
	}
	for _, x := range a.State.StandingEverywhere() {
		add(core.Space{}, x)
	}
	for _, g := range a.State.ShellGrants {
		g := g
		sp, wt, _, ok := a.State.Pane(g.PaneID)
		if !ok {
			continue
		}
		who := "the agent"
		if ag, ok := a.State.Agent(g.AgentID); ok && ag.Name != "" {
			who = ag.Name
		}
		w := core.PermWords{Who: who + " in " + wt.DisplayName(), What: "reads the output of " + g.Line + " (ended " + g.End.Local().Format("15:04") + "), read-only",
			Where: "in " + wt.DisplayName(), Until: "until you close the shell's tab", Not: "it can't type into the shell or read its other commands"}
		id := grantID("shell\x00" + string(g.AgentID) + "\x00" + string(g.PaneID) + "\x00" + strconv.Itoa(g.Seq))
		out = append(out, standingGrant{id: id, space: sp, words: w, shell: &g})
	}
	return out
}

func (a *App) listGrants(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space string `json:"space"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	var only core.ID
	if strings.TrimSpace(args.Space) != "" {
		sp, err := a.findSpace(a.scopeOf(caller.ID), args.Space)
		if err != nil {
			return nil, fmt.Errorf("%w; a grant's who names its worktree: omit space for every grant", err)
		}
		only = sp.ID
	}
	out := []grantOut{}
	for _, g := range a.standingGrants() {
		if only != "" && g.space.ID != "" && g.space.ID != only {
			continue
		}
		w := g.words
		out = append(out, grantOut{ID: g.id, Who: w.Who, What: w.What, Where: w.Where, Space: g.space.Name, Until: w.Until, Not: w.Not, SetBy: w.SetBy})
	}
	next := "to take one back: revoke_grant(id, why); it holds from the holder's next call, and the user has Undo"
	if len(out) == 0 {
		next = "no grant stands: every call that asks still asks the user; nothing to take back"
	}
	return map[string]any{"grants": out, "next": next}, nil
}

func (a *App) revokeGrantTool(now time.Time, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		ID  string `json:"id"`
		Why string `json:"why"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	id, why := strings.TrimSpace(args.ID), strings.TrimSpace(args.Why)
	if why == "" {
		return nil, errors.New("why is empty: say the user's words or the fact that led to it; the user reads it on the balloon")
	}
	var g standingGrant
	found := false
	for _, x := range a.standingGrants() {
		if x.id == id {
			g, found = x, true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("no grant %q stands now: it was taken back, or ended with its tab, its worktree or bento's quit; call list_grants for the ids that stand", id)
	}
	w := g.words
	took := w.Who + " may no longer " + infinitive(w.What)
	if a.State.Settings.Concierge.AskFirst {
		row := core.TakeBackRow(g.grant, g.shell, w, why)
		if _, err := a.stageBuilt(now, caller, t, []core.ApprovalItem{row}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("%s staged: %s (Settings › Concierge says Ask first); when everything for this request is staged, call request_approval with every row, in the order they run",
			a.stagedRef(caller.ID, row.Ref), took), nil
	}
	var cmd core.Command
	if g.grant != nil {
		cmd = core.RevokeGrant{Grant: *g.grant, AtOnce: true, Why: why, At: now}
	} else {
		cmd = core.RevokeShellGrant{AgentID: g.shell.AgentID, PaneID: g.shell.PaneID, Seq: g.shell.Seq, AtOnce: true, Why: why}
	}
	restore := a.actAs(changeBy{by: core.SetByConciergeAtOnce, why: why})
	err := a.Dispatch(now, cmd)
	restore()
	if err != nil {
		return nil, err
	}
	return fmt.Sprintf("took back at once: %s (it held %s, %s). From its next call it asks the user again; a call running now finishes. "+
		"The user has Undo on the balloon and Undo This in Settings › History: tell them what you took back; nothing else to call.", took, w.Where, w.Until), nil
}

func infinitive(what string) string {
	for _, v := range []string{"calls ", "reads ", "runs "} {
		if strings.HasPrefix(what, v) {
			return strings.TrimSuffix(v, "s ") + " " + strings.TrimPrefix(what, v)
		}
	}
	return what
}
