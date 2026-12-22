package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const commitStatWait = 3 * time.Second

type commitSeen struct {
	item int
	hash string
	name string
	r    git.Repo
	real git.Real
}

func (a *App) readOpenTabItems(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (json.RawMessage, error) {
	items, err := writeItems(raw)
	if err != nil {
		return raw, nil
	}
	if len(items) > core.OpenTabsMax {
		return nil, fmt.Errorf("%d items: open_tabs opens at most %d at once; pass the ones the user needs first", len(items), core.OpenTabsMax)
	}
	var seen []commitSeen
	for i, m := range items {
		for _, k := range core.CommitParamsOfBento {
			delete(m, k)
		}
		if arg(m, core.TabParamWhat) != core.TabCommit {
			continue
		}
		hash := arg(m, core.TabParamCommit)
		if hash == "" {
			return nil, fmt.Errorf("item %d: commit is required: the commit's hash, %d hex digits or more", i+1, gitdiff.MinCommitHash)
		}
		if !gitdiff.IsCommitHash(hash) {
			return nil, fmt.Errorf("item %d: %w", i+1, gitdiff.NotAHashError{Hash: hash})
		}
		seen = append(seen, commitSeen{item: i, hash: hash})
	}
	if len(seen) == 0 {
		return json.Marshal(map[string]any{"items": items})
	}
	if lerr := a.onLoop(ctx, func() {
		sc := a.scopeOf(caller.ID)
		for j := range seen {
			_, wt, ferr := a.findWorktree(sc, arg(items[seen[j].item], core.TabParamWorktree))
			if ferr != nil {
				continue
			}
			dir, name, _, _, ok := a.commitRepoOf(wt.ID)
			if !ok {
				continue
			}
			seen[j].name, seen[j].r, seen[j].real = name, a.gitAt(dir), a.realAt(dir)
		}
	}); lerr != nil {
		return nil, lerr
	}
	for _, s := range seen {
		if s.r == nil {
			continue
		}
		c, err := findCommitAt(ctx, s.r, s.hash, s.name)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", s.item+1, err)
		}
		m := items[s.item]
		m[core.TabParamCommit] = c.OID
		m[core.CommitParamShort] = cmpShort(c)
		m[core.CommitParamSubject] = c.Subject
		m[core.CommitParamAuthor] = c.Author
		if !c.When.IsZero() {
			m[core.CommitParamWhen] = c.When.Format(time.RFC3339)
		}
		m[core.CommitParamStat] = commitStat(ctx, s.real, c.OID)
	}
	return json.Marshal(map[string]any{"items": items})
}

func commitStat(ctx context.Context, r git.Real, oid string) string {
	ctx, cancel := context.WithTimeout(ctx, commitStatWait)
	defer cancel()
	shown, err := gitdiff.ReadCommit(ctx, r, oid, "", "")
	if err != nil {
		return ""
	}
	return commitStatWords(shown.Changes.Files)
}

func cmpShort(c gitdiff.Commit) string {
	if c.Short != "" {
		return c.Short
	}
	return c.OID[:min(len(c.OID), gitdiff.MinCommitHash)]
}

func commitStatWords(files []gitdiff.File) string {
	added, deleted := 0, 0
	for _, f := range files {
		added += max(f.Added, 0)
		deleted += max(f.Deleted, 0)
	}
	n := strconv.Itoa(len(files)) + " files"
	if len(files) == 1 {
		n = "1 file"
	}
	if added == 0 && deleted == 0 {
		return n
	}
	return "+" + strconv.Itoa(added) + " −" + strconv.Itoa(deleted) + " in " + n
}

var tabOnlyParams = []string{core.TabParamDir, core.TabParamCommand, core.TabParamInSandbox, core.TabParamSandbox, core.TabParamFork, core.TabParamRecent, core.TabParamRemEnv, core.TabParamTerminal, core.TabParamConversation, "model", "effort", "prompt"}

func strayParams(p map[string]string, what string, others ...string) error {
	for _, k := range append(tabOnlyParams, others...) {
		if p[k] != "" {
			return fmt.Errorf("%s is not for what %s", k, what)
		}
	}
	return nil
}

func (a *App) commitTabRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if err := strayParams(p, core.TabCommit, core.TabParamAgent, core.TabParamSpace, core.TabParamPR); err != nil {
		return row, err
	}
	sp, wt, err := a.findWorktree(sc, p[core.TabParamWorktree])
	if err != nil {
		return row, err
	}
	if wt.Removing {
		return row, busyNow(fmt.Errorf("%s is being removed: nothing opens in it", wt.DisplayName()))
	}
	if a.noGitAt(wt.ID) {
		return row, fmt.Errorf("%s has no git repository to find %s in", wt.DisplayName(), p[core.TabParamCommit])
	}
	if p[core.CommitParamShort] == "" {
		return row, fmt.Errorf("bento couldn't read %s in %s: stage it again", p[core.TabParamCommit], wt.DisplayName())
	}
	p[core.TabParamWorktree] = string(wt.ID)
	p[core.TabParamShownName] = wt.DisplayName()
	if sc.pane != "" && sc.pane != core.CallerConcierge {
		p[core.CommitParamBy] = string(sc.pane)
	}
	p[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + a.remEnvTail(wt)
	row.Title, row.Verb = "Show commit "+p[core.CommitParamShort]+" in "+wt.DisplayName(), "Show Commit"
	if p[core.TabParamOpen] == "true" {
		row.Title += " and show it"
	}
	return row, nil
}

func (a *App) remEnvTail(wt core.Worktree) string {
	if h, ok := a.State.RemEnv(wt.RemEnv); ok {
		return " · on " + h.Name
	}
	return ""
}

func (a *App) showRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if err := strayParams(p, core.TabShow, core.TabParamCommit); err != nil {
		return row, err
	}
	pr := 0
	if s := p[core.TabParamPR]; s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return row, fmt.Errorf("pr is a pull request's number, not %q", s)
		}
		pr = n
	}
	switch {
	case p[core.TabParamAgent] != "":
		ag, err := a.findAgent(sc, p[core.TabParamAgent])
		if err != nil {
			return row, err
		}
		sp, wt, _ := a.worktreeOf(ag.WorktreeID)
		name := a.tabTitle(ag.TabID)
		p[core.TabParamAgent], p[core.TabParamShows], p[core.TabParamShownName], p[core.TabParamOpen] = string(ag.ID), core.ShowAgent, name, "true"
		p[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + a.remEnvTail(wt)
		row.Title, row.Verb = "Show "+name+" and go there", "Show Agent"
	case pr > 0:
		sp, wt, err := a.showPlace(sc, p)
		if err != nil {
			return row, err
		}
		w := a.spaceWords(sp.ID)
		p[core.TabParamWorktree], p[core.TabParamShows], p[core.TabParamShownName], p[core.TabParamPR] = string(wt.ID), core.ShowPR, wt.DisplayName(), strconv.Itoa(pr)
		delete(p, core.TabParamSpace)
		p[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + a.remEnvTail(wt)
		if got, ok := a.knownPR(sp.ID, pr); ok {
			p[core.ShowParamPRTitle], p[core.ShowParamPRState] = got.Title, prStateWords(got)
		}
		row.Title, row.Verb = "Show "+w.PR+" "+w.Ref(pr)+" in "+wt.DisplayName(), "Show "+w.PRTitle
		if p[core.TabParamOpen] == "true" {
			row.Title += " and show it"
		}
	case p[core.TabParamWorktree] != "":
		sp, wt, err := a.findWorktree(sc, p[core.TabParamWorktree])
		if err != nil {
			return row, err
		}
		p[core.TabParamWorktree], p[core.TabParamShows], p[core.TabParamShownName], p[core.TabParamOpen] = string(wt.ID), core.ShowWorktree, wt.DisplayName(), "true"
		delete(p, core.TabParamSpace)
		p[core.HandParamWhere] = a.worktreeWhere(sp, wt)
		row.Title, row.Verb = "Show worktree "+wt.DisplayName()+" and go there", "Show Worktree"
	case p[core.TabParamSpace] != "":
		sp, err := a.findSpace(sc, p[core.TabParamSpace])
		if err != nil {
			return row, err
		}
		p[core.TabParamSpace], p[core.TabParamShows], p[core.TabParamShownName], p[core.TabParamOpen] = string(sp.ID), core.ShowSpace, sp.Name, "true"
		p[core.HandParamWhere] = sp.Name
		row.Title, row.Verb = "Show space "+sp.Name+" and go there", "Show Space"
	default:
		return row, errors.New("show takes space, worktree, agent or pr (with worktree or space)")
	}
	return row, nil
}

func (a *App) showPlace(sc toolScope, p map[string]string) (core.Space, core.Worktree, error) {
	if p[core.TabParamWorktree] != "" {
		return a.findWorktree(sc, p[core.TabParamWorktree])
	}
	if p[core.TabParamSpace] == "" {
		return core.Space{}, core.Worktree{}, errors.New("pr takes worktree or space: the pull request's tab opens there")
	}
	sp, err := a.findSpace(sc, p[core.TabParamSpace])
	if err != nil {
		return core.Space{}, core.Worktree{}, err
	}
	if len(sp.Worktrees) == 0 {
		return core.Space{}, core.Worktree{}, fmt.Errorf("%s has no worktree to open a pull request in", sp.Name)
	}
	return sp, sp.Worktrees[0], nil
}

func (a *App) worktreeWhere(sp core.Space, wt core.Worktree) string {
	n := 0
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt.ID {
			n++
		}
	}
	where := sp.Name
	if wt.Branch != "" {
		where += " · branch " + wt.Branch
	}
	switch n {
	case 0:
	case 1:
		where += " · 1 agent"
	default:
		where += " · " + strconv.Itoa(n) + " agents"
	}
	return where + a.remEnvTail(wt)
}

func (a *App) knownPR(space core.ID, n int) (forge.PR, bool) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[space]
	if !ok {
		return forge.PR{}, false
	}
	for _, pr := range s.list.PRs {
		if pr.Number == n {
			return pr, true
		}
	}
	if e, ok := s.byNumber[n]; ok && e.loaded {
		return e.detail.PR, true
	}
	return forge.PR{}, false
}

func prStateWords(pr forge.PR) string {
	var words []string
	switch {
	case pr.State == "MERGED":
		words = append(words, "merged")
	case pr.State == "CLOSED":
		words = append(words, "closed")
	case pr.Draft:
		words = append(words, "draft")
	default:
		words = append(words, "open")
	}
	switch pr.Checks {
	case "SUCCESS":
		words = append(words, "checks passed")
	case "FAILURE", "ERROR":
		words = append(words, "checks failing")
	case "PENDING", "EXPECTED":
		words = append(words, "checks running")
	}
	return strings.Join(words, " · ")
}

func (a *App) showStillThere(sc toolScope, it core.ApprovalItem) error {
	name := it.Param(core.TabParamShownName)
	switch {
	case it.Param(core.TabParamWhat) == core.TabCommit, it.Param(core.TabParamShows) == core.ShowWorktree, it.Param(core.TabParamShows) == core.ShowPR:
		sp, wt, ok := a.worktreeOf(core.ID(it.Param(core.TabParamWorktree)))
		if !ok || !sc.allows(sp.ID) || wt.Gone {
			return fmt.Errorf("%s was removed", name)
		}
		if wt.Removing {
			return fmt.Errorf("%s is being removed", name)
		}
	case it.Param(core.TabParamShows) == core.ShowSpace:
		if sp, ok := a.State.Space(core.ID(it.Param(core.TabParamSpace))); !ok || !sc.allows(sp.ID) {
			return fmt.Errorf("%s was closed", name)
		}
	case it.Param(core.TabParamShows) == core.ShowAgent:
		if ag, ok := a.State.Agent(core.ID(it.Param(core.TabParamAgent))); !ok || !sc.allows(ag.SpaceID) {
			return fmt.Errorf("%s's tab was closed", name)
		}
	}
	return nil
}

func (a *App) executeCommitTab(now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	wtID := core.ID(p[core.TabParamWorktree])
	cmd := core.OpenCommit{WorktreeID: wtID, OID: p[core.TabParamCommit], Short: p[core.CommitParamShort], Subject: p[core.CommitParamSubject], Background: p[core.TabParamOpen] != "true",
		By: core.ID(p[core.CommitParamBy])}
	if err := a.Dispatch(now, cmd); err != nil {
		done.onErr(err)
		return
	}
	_, wt, _ := a.worktreeOf(wtID)
	title := core.CommitTabTitle(cmd.Short, cmd.Subject)
	out := map[string]string{"commit": cmd.OID}
	for _, t := range a.State.CommitTabs(wtID) {
		if len(t.Panes) > 0 && t.Panes[0].Commit == cmd.OID {
			title, out["tab"] = t.Title, string(t.ID)
		}
	}
	note := "opened “" + title + "” in " + wt.DisplayName()
	if cmd.Background {
		note += ", in the background"
	}
	done(rowResult{Out: out, Note: note})
}

func (a *App) executeShow(now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	name := p[core.TabParamShownName]
	var cmds []core.Command
	note := "showing " + name
	switch p[core.TabParamShows] {
	case core.ShowSpace:
		cmds = []core.Command{core.SelectSpace{ID: core.ID(p[core.TabParamSpace])}}
	case core.ShowWorktree:
		cmds = []core.Command{core.OpenWorktree{ID: core.ID(p[core.TabParamWorktree])}}
	case core.ShowAgent:
		cmds = []core.Command{core.FocusAgent{ID: core.ID(p[core.TabParamAgent])}}
	case core.ShowPR:
		wt := core.ID(p[core.TabParamWorktree])
		n, _ := strconv.Atoi(p[core.TabParamPR])
		sp, _, _ := a.worktreeOf(wt)
		w := a.spaceWords(sp.ID)
		if p[core.TabParamOpen] == "true" {
			cmds = []core.Command{core.OpenWorktree{ID: wt}, core.OpenPR{WorktreeID: wt, Number: n, Title: p[core.ShowParamPRTitle]}}
			note = "showing " + w.PR + " " + w.Ref(n) + " in " + name
		} else {
			cmds = []core.Command{core.OpenPR{WorktreeID: wt, Number: n, Title: p[core.ShowParamPRTitle], Background: true}}
			note = "opened " + w.PR + " " + w.Ref(n) + " in " + name + ", in the background"
		}
	default:
		done.onErr(fmt.Errorf("cannot show %q", p[core.TabParamShows]))
		return
	}
	for _, c := range cmds {
		if err := a.Dispatch(now, c); err != nil {
			done.onErr(err)
			return
		}
	}
	done(rowResult{Note: note})
}

func (a *App) showWithGrant(sc toolScope, now time.Time, caller core.ID, rows []core.ApprovalItem) (out, heard string, ran bool) {
	if !a.State.ShowsWithoutAsking(caller) {
		if a.State.ShowRevoked(caller) {
			a.apply(now, core.ShowRevokedTold{PaneID: caller})
			return "", showRevokedWords, false
		}
		return "", "", false
	}
	if why := a.showTooMany(caller, rows); why != "" {
		for i := range rows {
			if core.ShowsCommit(rows[i]) {
				rows[i].Params[core.ShowParamAsks] = why
			}
		}
		return "", "bento: you show commits in the background without asking, but " + why + ": this one waits on the card. Close the ones the user no longer needs, or ask them to.", false
	}
	var lines []string
	for _, row := range rows {
		var note string
		var result error
		done := false
		a.execute(sc, now, row, nil, func(r rowResult) { note, result, done = r.Note, r.Err, true })
		switch {
		case !done:
			lines = append(lines, row.Title+": started")
		case result != nil:
			lines = append(lines, row.Title+": failed: "+result.Error())
		default:
			lines = append(lines, row.Title+": "+cmp.Or(note, "done"))
		}
	}
	return showGrantRanWords + "\n" + strings.Join(lines, "\n"), "", true
}

const showGrantRanWords = "bento: opened in the background, allowed until you close this tab. " +
	"No card: the user allows you to show commits and pull requests in background tabs without asking until they close your tab. " +
	"Tell them in one line what you opened and why; nothing else to call. Ran:"

const showRevokedWords = "bento: the user revoked showing without asking; this one waits on the card."

func (a *App) showTooMany(caller core.ID, rows []core.ApprovalItem) string {
	open := a.State.CommitTabsOpenedBy(caller)
	seen := map[string]bool{}
	for _, it := range rows {
		wt, oid := core.ID(it.Param(core.TabParamWorktree)), it.Param(core.TabParamCommit)
		if !core.ShowsCommit(it) || seen[string(wt)+"\x00"+oid] || a.State.CommitTabOpen(wt, oid) {
			continue
		}
		seen[string(wt)+"\x00"+oid] = true
	}
	if open+len(seen) <= core.OpenTabsMax {
		return ""
	}
	return core.ShowGrantTooMany(open)
}
