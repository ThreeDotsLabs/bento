package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type askItem struct {
	item map[string]any
	name string
}

var askedParams = []string{core.ParamAskedFor, core.ParamAskedHidden, core.ParamAskedBy, core.ParamByHand, core.ParamByHandWhy,
	core.ParamInWorktree, core.ParamKept}

const byHandAnswer = "on the user's card, for them to start"

func (a *App) sortAsks(caller core.ID, items []map[string]any) (keep []map[string]any, hidden []askItem, byHand []askItem, repos []askItem, answers []string) {
	sc := a.scopeOf(caller)
	_, wt, _, isPane := a.State.Pane(caller)
	home, _, _ := a.worktreeOf(wt.ID)
	for i, m := range items {
		for _, k := range askedParams {
			delete(m, k)
		}
		ref := strings.TrimSpace(arg(m, "space"))
		if _, ok := a.stagedUse(sc, cmp.Or(arg(m, core.ParamSpaceRepo), ref)); ok || ref == "" || !isPane {
			keep = append(keep, m)
			continue
		}
		if sp, err := a.findSpace(sc, ref); err == nil {
			if a.spaceRank(sp) < sc.rank {
				byHand = append(byHand, askItem{item: m, name: ref})
				answers = append(answers, fmt.Sprintf("item %d: %s", i+1, byHandAnswer))
				continue
			}
			if sp.ID != home.ID {
				m[core.ParamAskedBy] = string(caller)
			}
			keep = append(keep, m)
			continue
		}
		if sc.space == "" {
			if _, ok := ownerName(ref); ok {
				repos = append(repos, askItem{item: m, name: ref})
				continue
			}
			keep = append(keep, m)
			continue
		}
		if sp, err := a.findKnownSpace(sc, ref); err == nil {
			if a.spaceRank(sp) < sc.rank {
				byHand = append(byHand, askItem{item: m, name: ref})
				answers = append(answers, fmt.Sprintf("item %d: %s", i+1, byHandAnswer))
				continue
			}
			m[core.ParamAskedBy] = string(caller)
			keep = append(keep, m)
			continue
		}
		answers = append(answers, fmt.Sprintf("item %d: %s", i+1, core.AskedAnswer))
		if a.askWaits(caller, ref) {
			continue
		}
		hidden = append(hidden, askItem{item: m, name: ref})
	}
	return keep, hidden, byHand, repos, answers
}

func (a *App) askWaits(caller core.ID, ref string) bool {
	card, ok := a.State.AskCardOf(caller)
	if !ok {
		return false
	}
	want := askKey(ref)
	sp, named := core.Space{}, false
	if s, err := findSpaceIn(a.State.Spaces, ref); err == nil {
		sp, named = s, true
	}
	for _, it := range card.Items {
		if it.Kind != core.KindCreateWorktree || it.Result != core.ResultPending {
			continue
		}
		if askKey(it.Param(core.ParamAskedFor)) == want || askKey(it.Param(core.ParamSpaceRepo)) == want ||
			named && it.Param("space") == string(sp.ID) {
			return true
		}
	}
	return false
}

func askKey(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if r, ok := ownerName(name); ok {
		return strings.ToLower(r.String())
	}
	return name
}

func ownerName(s string) (forge.Repo, bool) {
	s = strings.TrimSpace(s)
	owner, name, ok := strings.Cut(s, "/")
	if !ok || !githubOwner.MatchString(owner) || !githubName.MatchString(strings.TrimSuffix(name, ".git")) {
		return forge.Repo{}, false
	}
	name = strings.TrimSuffix(name, ".git")
	if name == "." || name == ".." {
		return forge.Repo{}, false
	}
	return forge.Repo{Host: "github.com", Owner: owner, Name: name}, true
}

var (
	githubOwner = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	githubName  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

func (a *App) looserWords(home, sp core.Space) string {
	return fmt.Sprintf("%s's agents run %s, looser than %s's %s, so an agent in %s can't start one in %s.", sp.Name, core.RunsWords(sp.Sandbox), home.Name, home.Sandbox.Type.Name(), home.Name, sp.Name)
}

func (a *App) stageByHand(now time.Time, caller core.ID, items []askItem) {
	sc := a.scopeOf(caller)
	_, wt, _, _ := a.State.Pane(caller)
	home, _, _ := a.worktreeOf(wt.ID)
	var rows []core.ApprovalItem
	for _, x := range items {
		sp, err := a.findKnownSpace(sc, x.name)
		if err != nil {
			if sp, err = a.findSpace(sc, x.name); err != nil {
				continue
			}
		}
		row, err := a.askedRow(sp, x)
		if err != nil {
			continue
		}
		a.byHand(&row, home, sp)
		row.Params[core.ParamAskedHidden] = boolWord(!sc.knows(sp.ID))
		rows = append(rows, row)
	}
	a.stageAsk(now, caller, rows)
}

func boolWord(b bool) string {
	if b {
		return "true"
	}
	return ""
}

func (a *App) byHand(row *core.ApprovalItem, home, sp core.Space) {
	why := a.looserWords(home, sp)
	row.Params[core.ParamByHand], row.Params[core.ParamByHandWhy] = "true", why
	row.TickWhy = why
}

func (a *App) askedRow(sp core.Space, x askItem) (core.ApprovalItem, error) {
	m := maps.Clone(x.item)
	m["space"] = string(sp.ID)
	m[core.ParamAskedFor] = x.name
	row, err := a.stageRow(allSpaces, core.KindCreateWorktree, m)
	if err != nil {
		return row, err
	}
	row.Kind = core.KindCreateWorktree
	row.Params[core.ParamAskedFor] = x.name
	return row, nil
}

func (a *App) stageAsk(now time.Time, caller core.ID, rows []core.ApprovalItem) {
	if len(rows) == 0 {
		return
	}
	for i := range rows {
		rows[i].Params[core.ParamAskedBy] = string(caller)
	}
	var wt core.ID
	if _, w, _, ok := a.State.Pane(caller); ok {
		wt = w.ID
	}
	a.apply(now, core.StageAsk{Caller: caller, CallerName: a.callerName(caller), WorktreeID: wt, Items: rows, At: now})
}

func (a *App) lookForAsked(caller core.ID, items []askItem) {
	if len(items) == 0 {
		return
	}
	spaces := slices.Clone(a.State.Spaces)
	seen := a.intakeSnapshot()
	callerRank := a.rankOf(caller)
	a.background(func() {
		type found struct {
			x     askItem
			space core.ID
			repo  *findOut
			link  forge.Repo
		}
		var out []found
		for _, x := range items {
			if sp, err := findSpaceIn(spaces, x.name); err == nil {
				out = append(out, found{x: x, space: sp.ID})
				continue
			}
			repo, ok := ownerName(x.name)
			if !ok {
				continue
			}
			l := forge.Link{Repo: repo}
			f := a.matchRepository(context.Background(), seen, l.Repo)
			var same []candidateOut
			for _, c := range f.Candidates {
				if c.Match == "same" && c.Kind == "space" {
					same = append(same, c)
				}
			}
			if len(same) == 1 {
				out = append(out, found{x: x, space: core.ID(strings.TrimPrefix(same[0].Pick, "space:"))})
				continue
			}
			if len(f.Candidates) == 0 && f.SignedIn && f.DefaultBranch == "" {
				continue
			}
			out = append(out, found{x: x, repo: &f, link: l.Repo})
		}
		a.post(func() {
			now := a.now()
			_, wt, _, ok := a.State.Pane(caller)
			if !ok {
				return
			}
			home, _, _ := a.worktreeOf(wt.ID)
			var rows []core.ApprovalItem
			for _, f := range out {
				if f.repo != nil {
					clone := a.cloneRows(*f.repo, f.link, f.x)
					a.newSpaceByHand(clone, home, callerRank)
					rows = append(rows, clone...)
					continue
				}
				sp, ok := a.State.Space(f.space)
				if !ok {
					continue
				}
				row, err := a.askedRow(sp, f.x)
				if err != nil {
					continue
				}
				row.Params[core.ParamAskedHidden] = "true"
				if a.spaceRank(sp) < callerRank {
					a.byHand(&row, home, sp)
				}
				rows = append(rows, row)
			}
			for i := range rows {
				if rows[i].Kind == core.KindCreateWorktree {
					rows[i].Params[core.ParamAskedHidden] = "true"
				}
			}
			a.stageAsk(now, caller, rows)
		})
	})
}

func (a *App) cloneRows(f findOut, repo forge.Repo, x askItem) []core.ApprovalItem {
	var options []core.UseOption
	same := 0
	for _, c := range f.Candidates {
		options = append(options, core.UseOption{Pick: c.Pick, Label: candidateLabel(c), Reason: c.Reason, Path: c.Path, Match: c.Match})
		if c.Match == "same" {
			same++
		}
	}
	options = append(options, core.UseOption{Pick: "clone", Label: "Clone " + repo.String() + " to " + f.Clone.Path, Reason: f.Clone.Reason, Path: f.Clone.Path})
	pick := ""
	switch {
	case same == 1:
		i := slices.IndexFunc(f.Candidates, func(c candidateOut) bool { return c.Match == "same" })
		pick = f.Candidates[i].Pick
	case len(f.Candidates) == 0:
		pick = "clone"
	}
	list, _ := json.Marshal(options)
	up := map[string]string{core.UseParamRepo: repo.String(), core.UseParamPick: pick, core.UseParamOptions: string(list),
		core.UseParamPath: f.Clone.Path, core.UseParamURL: a.cloneURL(repo, f.ssh)}
	up[useParamFirst], up[core.UseParamFirstPath] = pick, f.Clone.Path
	if o, ok := pickedOf(options, pick); ok {
		up[core.UseParamReason] = o.Reason
	}
	use, err := a.useRow(up)
	if err != nil {
		use.Problem = errLine(err)
	}
	p := map[string]string{}
	for k := range x.item {
		p[k] = arg(x.item, k)
	}
	p[core.ParamAskedFor] = x.name
	row := core.ApprovalItem{Kind: core.KindCreateWorktree, Params: p}
	row, err = a.stagedWorktreeRow(row, p, use)
	if err != nil {
		return nil
	}
	row.Kind = core.KindCreateWorktree
	row.Params[core.ParamAskedFor] = x.name
	return []core.ApprovalItem{use, row}
}

func (a *App) newSpaceByHand(rows []core.ApprovalItem, home core.Space, callerRank int) {
	def := core.Sandbox{Type: a.State.Sandboxing.DefaultType}
	if sandbox.Rank(def) >= callerRank {
		return
	}
	for i := range rows {
		if rows[i].Kind != core.KindCreateWorktree {
			continue
		}
		name := rows[i].Params[core.ParamAskedFor]
		why := fmt.Sprintf("%s will be a new space whose agents run %s (your default for a new space) until you choose its sandbox, looser than %s's %s, so an agent in %s can't start one in it. Approve clones it and adds the space; then Open New Worktree… starts its agent with this prompt.",
			name, core.RunsWords(def), home.Name, home.Sandbox.Type.Name(), home.Name)
		rows[i].Params[core.ParamByHand], rows[i].Params[core.ParamByHandWhy] = "true", why
		rows[i].TickWhy = why
	}
}

func (a *App) stageRepoClones(ctx context.Context, caller concierge.Caller, repos []askItem) ([]map[string]any, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	var seen intakeSeen
	if err := a.onLoop(ctx, func() { seen = a.intakeSnapshot() }); err != nil {
		return nil, err
	}
	var items []map[string]any
	var uses []core.ApprovalItem
	for _, x := range repos {
		repo, _ := ownerName(x.name)
		l := forge.Link{Repo: repo}
		f := a.matchRepository(ctx, seen, l.Repo)
		rows := a.cloneRowsOffLoop(ctx, f, l.Repo, x)
		if rows == nil {
			continue
		}
		uses = append(uses, rows...)
		m := maps.Clone(x.item)
		m[core.ParamSpaceRepo] = l.Repo.String()
		m["space"] = l.Repo.String()
		items = append(items, m)
	}
	if len(uses) == 0 {
		return nil, nil
	}
	var refused error
	if err := a.onLoop(ctx, func() {
		t, _ := concierge.Lookup("choose_space")
		_, refused = a.stageBuilt(a.now(), caller, t, uses)
	}); err != nil {
		return nil, err
	}
	return items, refused
}

func (a *App) cloneRowsOffLoop(ctx context.Context, f findOut, repo forge.Repo, x askItem) []core.ApprovalItem {
	var rows []core.ApprovalItem
	_ = a.onLoop(ctx, func() {
		all := a.cloneRows(f, repo, x)
		if len(all) > 0 {
			rows = all[:1]
		}
	})
	return rows
}

func (a *App) askedTurnEnded(now time.Time, ev core.AgentStatusChanged) {
	ended := ev.From == core.Working && (ev.To == core.Done || ev.To == core.Idle || ev.To == core.Blocked)
	if !ended {
		return
	}
	ag, ok := a.State.Agent(ev.AgentID)
	if !ok {
		return
	}
	_, wt, ok := a.worktreeOf(ag.WorktreeID)
	if !ok || wt.AskedBy == "" {
		return
	}
	how := core.AskedHow{WorktreeID: wt.ID, PRWords: coreWords(a.Host(wt.ID).Words)}
	if pr, ok := a.PRForBranch(wt.ID); ok && pr.Number > 0 {
		how.PR, how.URL = pr.Number, pr.URL
	}
	a.apply(now, how)
}
