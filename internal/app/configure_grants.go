package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type standingGrant struct {
	id      string
	space   core.Space
	words   core.PermWords
	grant   *core.GrantRef
	shell   *core.ShellGrant
	folder  *core.FolderRead
	sandbox *core.RevokeSandboxGrant
	remEnv  *core.RemEnvGrant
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
	Yours bool   `json:"yours,omitempty"`
}

func grantID(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return fmt.Sprintf("g-%08x", h.Sum32())
}

func refKey(r core.GrantRef) string {
	k := strings.Join([]string{string(r.Scope), string(r.Caller), string(r.WorktreeID), string(r.SpaceID), r.Server, r.Tool, string(r.Kind)}, "\x00")
	if r.Show {
		k += "\x00show"
	}
	if r.Read != nil {
		k += "\x00" + strings.ToLower(r.Read.Repo) + "\x00" + string(r.Read.Area) + "\x00" + strconv.Itoa(r.Read.Number)
	}
	if r.Change != nil {
		k += "\x00change\x00" + string(r.Change.Class) + "\x00" + strings.ToLower(r.Change.Repo) + "\x00" + string(r.Change.Area)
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
	for _, sp := range a.State.Spaces {
		for _, g := range sandbox.RunGrants(sp, a.State.Sandboxing) {
			revoke := core.RevokeSandboxGrant{Kind: g.Kind, SpaceID: sp.ID, Value: g.Value}
			id := grantID("sandbox\x00" + string(sp.ID) + "\x00" + string(g.Kind) + "\x00" + g.Value)
			out = append(out, standingGrant{id: id, space: sp, words: runGrantWords(sp, g), sandbox: &revoke})
		}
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
	for _, h := range a.State.Settings.RemEnvs {
		for _, which := range []string{core.RemEnvGrantTools, core.RemEnvGrantMCP} {
			if (which == core.RemEnvGrantTools && !h.Tools) || (which == core.RemEnvGrantMCP && !h.MCP) {
				continue
			}
			g := core.RemEnvGrant{RemEnv: h.ID, Which: which}
			out = append(out, standingGrant{id: grantID("remote-environment\x00" + string(h.ID) + "\x00" + which), words: remEnvGrantWords(h, which), remEnv: &g})
		}
	}
	for _, r := range a.State.FolderReadsStanding(a.expand) {
		r := r
		out = append(out, standingGrant{id: grantID("folder\x00" + r.Path + "\x00" + r.Session), words: folderReadWords(r, a.State.ConciergeKind().Display()), folder: &r})
	}
	return out
}

func remEnvGrantWords(h core.RemEnv, which string) core.PermWords {
	w := core.PermWords{Who: "every agent on " + h.Name + ", now and later", Where: "on " + h.Name + ", through this Mac",
		Until: "until you remove it on " + h.Name + "'s page, Settings › Remote Environments › " + h.Name, SetBy: "you, with Allow… on " + h.Name + "'s page or at its step 4"}
	if which == core.RemEnvGrantMCP {
		w.What = "uses your own MCP servers (those of your ~/.claude.json), what a server marks as reading without asking"
		w.Not = "a write waits on your card; their keys stay on this Mac"
		return w
	}
	w.What = "calls bento's tools, their repository's MCP servers you allowed, and GitHub"
	w.Not = "nothing they stage changes before you approve their card"
	return w
}

func folderReadWords(r core.FolderRead, program string) core.PermWords {
	shown := cmp.Or(r.Shown, r.Path)
	return core.PermWords{Who: "the Concierge (" + program + " on this Mac)", What: "reads, lists and searches the text files of " + shown + ", .env files too",
		Where: core.FolderReadWhere(shown), Until: "until " + core.FolderReadUntil(shown, filepath.Base(r.Path)),
		Not: "can't change or run anything; can't read outside this folder, or files there that look like keys or sign-ins", SetBy: "you, on its read card"}
}

func runGrantWords(sp core.Space, g sandbox.RunGrant) core.PermWords {
	w := core.PermWords{Who: sp.Name + "'s sandbox", Where: "for every agent in " + sp.Name,
		Until: "until its text changes, or you revoke it in " + core.RunsOnMacPage(sp.Name),
		SetBy: "you, with Allow on This Mac, " + g.At.Local().Format("2 Jan")}
	if g.Kind == core.GrantMount {
		w.What = "mounts " + g.Text + ", of your Mac for its agents"
		w.Not = "only this folder at this path and mode: another asks again"
		return w
	}
	w.What = "runs " + g.Text + " on your Mac, as you, outside it, for " + g.For
	w.Not = "only this exact text: a changed one asks again; it allows nothing the command runs next"
	return w
}

func (a *App) holdsFor(pane core.ID, g standingGrant) bool {
	sp, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return false
	}
	if g.shell != nil {
		ag, ok := a.State.AgentForPane(pane)
		return ok && g.shell.AgentID == ag.ID
	}
	if g.sandbox != nil {
		return g.sandbox.SpaceID == sp.ID
	}
	if g.folder != nil {
		return false
	}
	if g.remEnv != nil {
		return wt.RemEnv == g.remEnv.RemEnv
	}
	r := g.grant
	switch r.Scope {
	case core.ScopeOnce, core.ScopeSession:
		return r.Caller == pane
	case core.ScopeTask:
		return r.WorktreeID == wt.ID
	case core.ScopeSpace:
		return r.SpaceID == sp.ID
	case core.ScopeEverywhere:
		return true
	}
	return false
}

func (a *App) ownGrant(pane core.ID, g standingGrant) error {
	if !a.holdsFor(pane, g) {
		return fmt.Errorf("grant %q doesn't hold for you: list_grants lists yours. Another's is the user's to take back, with Revoke in its agent's Get Info › Allowed or Settings › Permissions", g.id)
	}
	if g.remEnv != nil {
		return errors.New("a grant for every agent in a remote environment is out of your reach: only the user removes it, on its page in Settings › Remote Environments. Say so")
	}
	if g.grant != nil && g.grant.Scope == core.ScopeEverywhere {
		return errors.New("a grant for every agent in every space is out of your reach: only the user revokes it, in Settings › Permissions. Say so")
	}
	return nil
}

func (a *App) listGrants(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space string `json:"space"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sc := a.scopeOf(caller.ID)
	var only core.ID
	if strings.TrimSpace(args.Space) != "" {
		sp, err := a.findKnownSpace(sc, args.Space)
		if err == nil && !sc.sees(sp.ID) {
			err = cantSee(sp)
		}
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
		yours := caller.Agent() && a.holdsFor(caller.ID, g)
		if g.space.ID != "" && !sc.sees(g.space.ID) && !yours {
			continue
		}
		w := g.words
		out = append(out, grantOut{ID: g.id, Who: w.Who, What: w.What, Where: w.Where, Space: g.space.Name, Until: w.Until, Not: w.Not, SetBy: w.SetBy, Yours: yours})
	}
	next := "to take one back: revoke_grant(id, why); it holds from the holder's next call, and the user has Undo"
	if caller.Agent() {
		next = "to take back one marked yours: revoke_grant(id, why); it holds from your next call, and the user has Undo. The others are their holders' and the user's"
	}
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
	if caller.Agent() {
		if err := a.ownGrant(caller.ID, g); err != nil {
			return nil, err
		}
	}
	w := g.words
	took := w.Who + " may no longer " + infinitive(w.What)
	if g.folder != nil {
		a.apply(now, core.RevokeFolderRead{Path: g.folder.Path})
		return fmt.Sprintf("took back at once: %s may no longer read %s. Tell the user; nothing else to call.", w.Who, cmp.Or(g.folder.Shown, g.folder.Path)), nil
	}
	if caller.Agent() || a.State.Settings.Concierge.AskFirst() {
		because := "Settings › Concierge says Ask first"
		if caller.Agent() {
			because = "an agent's change waits for the user's approval"
		}
		row := core.TakeBackRow(g.grant, g.shell, w, why)
		if g.sandbox != nil {
			row = core.TakeBackSandboxRow(*g.sandbox, w, why)
		}
		if g.remEnv != nil {
			row = core.TakeBackRemEnvRow(*g.remEnv, w, why)
		}
		if _, err := a.stageBuilt(now, caller, t, []core.ApprovalItem{row}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("%s staged: %s (%s); when everything for this request is staged, call request_approval with every row, in the order they run",
			a.stagedRef(caller.ID, row.Ref), took, because), nil
	}
	var cmd core.Command
	switch {
	case g.grant != nil:
		cmd = core.RevokeGrant{Grant: *g.grant, AtOnce: true, Why: why, At: now}
	case g.sandbox != nil:
		cmd = *g.sandbox
	case g.remEnv != nil:
		cmd = g.remEnv.Command()
	default:
		cmd = core.RevokeShellGrant{AgentID: g.shell.AgentID, PaneID: g.shell.PaneID, Seq: g.shell.Seq, AtOnce: true, Why: why}
	}
	restore := a.actAs(changeBy{by: core.SetByConciergeAtOnce, why: why})
	err := a.Dispatch(now, cmd)
	restore()
	if err != nil {
		return nil, err
	}
	if g.remEnv != nil {
		h, _ := a.State.RemEnv(g.remEnv.RemEnv)
		return fmt.Sprintf("took back at once: %s (it held %s, %s). Agents there start without it from their next start; one running now keeps it until then. "+
			"Giving it back is the user's, with Allow… on %s's page: tell them what you took back; nothing else to call.", took, w.Where, w.Until, h.Name), nil
	}
	if g.sandbox != nil {
		return fmt.Sprintf("took back at once: %s (it held %s, %s). From now it asks the user again where it would run or be reached. "+
			"It is in Settings › History; giving it back is the user's, with Allow on This Mac on %s's Sandbox page: tell them what you took back; nothing else to call.", took, w.Where, w.Until, g.space.Name), nil
	}
	return fmt.Sprintf("took back at once: %s (it held %s, %s). From its next call it asks the user again; a call running now finishes. "+
		"The user has Undo on the balloon and Undo This in Settings › History: tell them what you took back; nothing else to call.", took, w.Where, w.Until), nil
}

func infinitive(what string) string {
	for _, v := range []string{"calls ", "reads ", "runs ", "mounts ", "uses ", "shows "} {
		if strings.HasPrefix(what, v) {
			return strings.TrimSuffix(v, "s ") + " " + strings.TrimPrefix(what, v)
		}
	}
	return what
}
