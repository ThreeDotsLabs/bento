package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type startRead struct {
	link                    github.Link
	url                     string
	found                   findOut
	remotes                 map[string]string
	commands                map[string]string
	bases                   map[string]string
	issue                   github.IssueDetail
	issueErr                error
	guard, guardRef, unread string
}

func (a *App) handleStartWork(now time.Time, e core.Event) {
	switch ev := e.(type) {
	case core.StartWorkRequested:
		a.readStartWork(ev.Link, false, "")
	case core.StartWorkRecheckRequested:
		if card, ok := a.State.Card(ev.CardID); ok {
			a.recheckStart(card)
		}
	}
}

func (a *App) recheckStart(card core.ApprovalCard) {
	if use, ok := card.UseRow(); ok {
		a.recheckPicked(card, use.Ref)
		return
	}
	for _, it := range card.Items {
		if it.Kind == core.KindCreateWorktree && it.Param(core.ParamChecked) != "" {
			a.recheckRow(card, it)
		}
	}
}

func (a *App) readStartWork(link string, again bool, note string) {
	l, err := github.ParseLink(link)
	if err == nil && l.Number == 0 {
		err = errors.New("the link names a repository, not an issue or a pull request")
	}
	if err == nil && !l.Supported() {
		err = errors.New(l.Repo.Host + " isn't supported yet: bento starts work from github.com links")
	}
	if err != nil {
		a.apply(a.now(), core.StartWorkStaged{Link: link, Err: err.Error(), Again: again, At: a.now()})
		return
	}
	seen := a.intakeSnapshot()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		r := a.startRead(ctx, seen, l, link)
		a.post(func() {
			now := a.now()
			items := a.startRows(r)
			if note != "" {
				items[len(items)-1].Params[core.ParamSignedIn] = note
			}
			a.apply(now, core.StartWorkStaged{Link: link, Items: items, Again: again, At: now})
			if card, ok := a.State.ProposalOf(core.CallerStart); ok && card.Open() {
				a.recheckStart(card)
			}
		})
	})
}

func (a *App) startRead(ctx context.Context, seen intakeSeen, l github.Link, link string) startRead {
	r := startRead{link: l, url: strings.TrimSpace(link), remotes: map[string]string{}, commands: map[string]string{}, bases: map[string]string{}}
	r.found = a.matchRepository(ctx, seen, l.Repo)
	dirs := map[string]string{}
	for _, s := range seen.spaces {
		dirs["space:"+string(s.id)] = s.dir
		r.bases["space:"+string(s.id)] = cmp.Or(a.defaultBranchOf(s.dir), s.listed, s.main)
	}
	for _, c := range r.found.Candidates {
		dir, ok := dirs[c.Pick]
		if !ok {
			dir = expandPath(a.Files, c.Path)
			r.bases[c.Pick] = a.defaultBranchOf(dir)
		}
		if cfg, err := filedConfig(a.Files, dir); err == nil {
			r.commands[c.Pick] = strings.TrimSpace(cfg.Agent.Command)
		}
		for _, rem := range a.remotesOf(dir) {
			if sameRepo(rem.repo, l.Repo) {
				r.remotes[c.Pick] = rem.Name
				break
			}
		}
	}
	if seen.token == "" {
		r.unread = "not signed in to GitHub"
		return r
	}
	c := a.client(seen.token)
	r.issue, r.issueErr = c.Issue(ctx, l.Repo, l.Number)
	r.guardRef = r.found.DefaultBranch
	text, ok, err := c.File(ctx, l.Repo, spacefile.Project.Rel(), r.guardRef)
	switch {
	case err != nil:
		r.unread = "GitHub didn't answer: " + err.Error()
	case ok:
		if cfg, perr := spacefile.Parse(spacefile.Project.Rel(), []byte(text)); perr != nil {
			r.unread = "its " + spacefile.Project.Rel() + " doesn't read: " + perr.Error()
		} else if cmd := strings.TrimSpace(cfg.Agent.Command); cmd != "" && cmd != spaceconfig.DefaultCommand {
			r.guard = cmd
		}
	}
	return r
}

func (a *App) startRows(r startRead) []core.ApprovalItem {
	repo := r.link.Repo.String()
	var options []core.UseOption
	same := 0
	for _, c := range r.found.Candidates {
		o := core.UseOption{Pick: c.Pick, Label: candidateLabel(c), Reason: c.Reason, Path: c.Path, Match: c.Match,
			Command: cmp.Or(r.commands[c.Pick], spaceconfig.DefaultCommand), Base: r.bases[c.Pick]}
		o.Agent = core.AgentKindOf(o.Command).Name()
		options = append(options, o)
		if c.Kind == "space" && c.Match == "same" {
			same++
		}
	}
	clone := core.UseOption{Pick: "clone", Label: "Clone to " + r.found.Clone.Path, Reason: r.found.Clone.Reason, Path: r.found.Clone.Path,
		Command: cmp.Or(r.guard, spaceconfig.DefaultCommand), Base: r.found.DefaultBranch}
	clone.Agent = core.AgentKindOf(clone.Command).Name()
	options = append(options, clone)
	pick := ""
	switch {
	case same == 1:
		i := slices.IndexFunc(r.found.Candidates, func(c candidateOut) bool { return c.Kind == "space" && c.Match == "same" })
		pick = r.found.Candidates[i].Pick
	case len(r.found.Candidates) == 0:
		pick = "clone"
	}
	list, _ := json.Marshal(options)
	up := map[string]string{core.UseParamRepo: repo, core.UseParamPick: pick, core.UseParamOptions: string(list),
		core.UseParamPath: r.found.Clone.Path, core.UseParamURL: a.cloneURL(r.link.Repo, r.found.ssh)}
	up[useParamFirst], up[core.UseParamFirstPath] = pick, r.found.Clone.Path
	if o, ok := pickedOf(options, pick); ok {
		up[core.UseParamReason] = o.Reason
	}
	if r.guard != "" {
		up[core.UseParamGuard], up[core.UseParamGuardRef] = r.guard, r.guardRef
		up[core.UseParamGuardFiles] = strings.Join(core.CommandFiles(r.guard), ",")
	} else if r.unread != "" {
		up[core.UseParamGuardUnread] = r.unread
	}
	use, err := a.useRow(up)
	if err != nil {
		use.Problem = err.Error()
	}

	n := r.link.Number
	kind := "issue"
	if r.link.Pull || r.issue.IsPull {
		kind = "pull request"
	}
	wp := map[string]string{core.ParamLink: r.url, core.ParamSpaceRepo: repo, "prompt": "", "mode": "default", core.ParamIssueKind: kind, core.ParamRead: repo}
	o, _ := pickedOf(options, pick)
	wp[core.ParamAgentName] = cmp.Or(o.Agent, string(core.AgentClaude))
	title := r.issue.Title
	if kind == "pull request" {
		wp["pull_request"], wp["repo"] = strconv.Itoa(n), repo
		wp["remote"] = cmp.Or(r.remotes[pick], "origin")
		wp["branch"] = strings.Replace(core.StartBranch(n, title), "fix-", "pr-", 1)
		wp["title"] = "PR #" + strconv.Itoa(n)
		if _, wt, ok := a.State.CameFrom(r.link.String(), true); ok {
			wp[core.ParamCameFrom] = string(wt.ID)
		}
	} else {
		wp["issue"] = r.link.String()
		wp["branch"] = core.StartBranch(n, title)
		wp["title"] = "Fix #" + strconv.Itoa(n)
		if _, wt, ok := a.State.CameFrom(r.link.String(), false); ok {
			wp[core.ParamCameFrom] = string(wt.ID)
		}
	}
	if title != "" {
		wp["title"] += ": " + title
		wp[core.ParamIssueTitle] = title
	}
	if r.issueErr == nil && r.issue.Author != "" {
		wp[core.ParamIssueAuthor] = r.issue.Author
		wp[core.ParamIssueStanding] = github.AssociationWords(r.issue.Association)
		wp[core.ParamIssueState] = r.issue.State
		if !r.issue.Trusted() {
			wp[core.ParamIssueTheirs] = "true"
		}
		if body := strings.TrimSpace(r.issue.Body); body != "" {
			wp[core.ParamIssueQuote] = body
		}
	}
	row := core.ApprovalItem{Kind: core.KindCreateWorktree, Params: wp, Needs: []core.RowNeed{{Ref: use.Ref}},
		Editable: worktreeEditable(wp)}
	_, name, _ := strings.Cut(repo, "/")
	row.Title = name + " / " + wp["branch"]
	row.Detail = "From " + r.link.String()
	return []core.ApprovalItem{use, row}
}

func pickedOf(options []core.UseOption, pick string) (core.UseOption, bool) {
	i := slices.IndexFunc(options, func(o core.UseOption) bool { return o.Pick == pick })
	if i < 0 {
		return core.UseOption{}, false
	}
	return options[i], true
}

func (a *App) startSignedIn(login string) {
	note := "Signed in as " + login + ": the issue is read."
	if card, ok := a.State.ProposalOf(core.CallerStart); ok && card.Open() {
		if row, ok := card.StartRow(); ok {
			a.readStartWork(row.Param(core.ParamLink), true, note)
		}
	}
	if card, ok := a.State.ProposalOf(core.CallerConcierge); ok && card.Open() {
		if row, ok := card.StartRow(); ok {
			a.apply(a.now(), core.SetRowFacts{CardID: card.ID, ItemID: row.ID, Facts: row.Facts, Params: map[string]string{core.ParamSignedIn: note}})
			card, _ = a.State.Card(card.ID)
			a.recheckStart(card)
		}
	}
}

func startPrompt(p map[string]string) string {
	q := make(map[string]string, len(p))
	for k, v := range p {
		if k != core.ParamFacts {
			q[k] = v
		}
	}
	return core.FirstMessageText(q)
}

func (a *App) freshFacts(sp core.Space, p map[string]string, then func(map[string]string)) {
	token := a.currentToken()
	a.pulls.mu.Lock()
	viewer := a.pulls.auth.Login
	a.pulls.mu.Unlock()
	pr, _ := strconv.Atoi(p["pull_request"])
	s := preflightSeen{dir: expandPath(a.Files, sp.Path), branch: p["branch"], issue: p["issue"], pr: pr, prRepo: p["repo"], agent: p[core.ParamAgentName], readGiven: true}
	for _, r := range strings.Split(p[core.ParamRead], ",") {
		if r = strings.TrimSpace(r); r != "" {
			s.read = append(s.read, r)
		}
	}
	if repo, ok := linkRepo(p[core.ParamSpaceRepo]); ok {
		s.repo = repo
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		r := a.preflight(ctx, token, viewer, s)
		base := p["base"]
		if base == "" && pr == 0 {
			base = a.defaultBranchOf(s.dir)
		}
		cancel()
		a.post(func() {
			out := make(map[string]string, len(p))
			for k, v := range p {
				out[k] = v
			}
			out[core.ParamFacts] = r.params[core.ParamFacts]
			if base != "" {
				out["base"] = base
			}
			then(out)
		})
	})
}

func (a *App) recheckRow(card core.ApprovalCard, it core.ApprovalItem) {
	sp, ok := a.State.Space(core.ID(it.Param("space")))
	if !ok {
		return
	}
	cardID, itemID := card.ID, it.ID
	token := a.currentToken()
	a.pulls.mu.Lock()
	viewer := a.pulls.auth.Login
	a.pulls.mu.Unlock()
	pr, _ := strconv.Atoi(it.Param("pull_request"))
	s := preflightSeen{dir: expandPath(a.Files, sp.Path), branch: it.Param("branch"), issue: it.Param("issue"), pr: pr, prRepo: it.Param("repo"), agent: it.Param(core.ParamAgentName), readGiven: true}
	s.added = a.addedRemotes(a.scopeOf(card.Caller), func(r core.ApprovalItem) bool { return r.Param("space") == string(sp.ID) })
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		r := a.preflight(ctx, token, viewer, s)
		a.post(func() {
			if c, ok := a.State.Card(cardID); ok && c.Open() {
				a.apply(a.now(), core.SetRowFacts{CardID: cardID, ItemID: itemID, Facts: r.facts, Params: r.params})
			}
		})
	})
}

func (a *App) startWorkTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Link        string `json:"link"`
		Instruction string `json:"instruction"`
		Space       string `json:"space"`
		Branch      string `json:"branch"`
		Mode        string `json:"mode"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	l, err := github.ParseLink(args.Link)
	if err != nil || l.Number == 0 {
		return nil, errors.New("link is a GitHub issue or pull request link: https://github.com/owner/name/issues/N or …/pull/N")
	}
	if !l.Supported() {
		return nil, fmt.Errorf("%s isn't supported yet: bento starts work from github.com links", l.Repo.Host)
	}
	if args.Mode != "" && args.Mode != "default" && args.Mode != "plan" {
		return nil, fmt.Errorf("unknown mode %q", args.Mode)
	}
	var seen intakeSeen
	if err := a.onLoop(ctx, func() {
		if err = a.notAnAgentTab(caller); err == nil {
			seen = a.intakeSnapshot()
		}
	}); err != nil {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	r := a.startRead(ctx, seen, l, args.Link)
	var out any
	if lerr := a.onLoop(ctx, func() {
		items := a.startRows(r)
		use, row := &items[0], &items[1]
		sc := a.scopeOf(caller.ID)
		if pick := strings.TrimSpace(args.Space); pick != "" {
			if pick == "clone" {
				use.Params[core.UseParamPick] = "clone"
			} else {
				sp, ferr := a.findSpace(sc, pick)
				if ferr != nil {
					err = ferr
					return
				}
				use.Params[core.UseParamPick] = "space:" + string(sp.ID)
			}
		}
		if p, _ := core.ParseUsePick(use.Params[core.UseParamPick]); p.Space != "" {
			sp, _ := a.State.Space(p.Space)
			if err = a.noWriteUp(sc, a.spaceRank(sp), sp.Name+"'s agents"); err != nil {
				return
			}
			if sc.space != "" && sp.ID != sc.space {
				err = errors.New("refused: your sandbox keeps you to your own space; the user starts work elsewhere")
				return
			}
		} else if sc.space != "" && use.Params[core.UseParamPick] != "" {
			err = errors.New("refused: your sandbox keeps you to your own space, so you can't clone or add one; the user can")
			return
		}
		again, uerr := a.useRow(use.Params)
		if uerr != nil {
			err = uerr
			return
		}
		*use = again
		if o, ok := use.PickedOption(); ok && o.Agent != "" {
			row.Params[core.ParamAgentName] = o.Agent
		}
		if b := strings.TrimSpace(args.Branch); b != "" {
			row.Params["branch"] = b
			_, name, _ := strings.Cut(l.Repo.String(), "/")
			row.Title = name + " / " + b
		}
		if quote := row.Params[core.ParamIssueQuote]; quote != "" && row.Params[core.ParamIssueTheirs] == "true" && core.QuotesIssue(args.Instruction, quote) {
			err = fmt.Errorf("the instruction has the issue's text, and its author %s is not the repository's (%s): write only your instruction; bento attaches the issue after it, quoted, as theirs", row.Params[core.ParamIssueAuthor], row.Params[core.ParamIssueStanding])
			return
		}
		row.Params["prompt"] = strings.TrimSpace(args.Instruction)
		if args.Mode != "" {
			row.Params["mode"] = args.Mode
		}
		out, err = a.stageBuilt(a.now(), caller, t, items)
		if err != nil {
			return
		}
		if card, ok := a.State.ProposalOf(caller.ID); ok && card.Open() {
			if card.Revising() {
				card.Items = card.Next
			}
			a.recheckStart(card)
		}
	}); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	if text, ok := out.(string); ok {
		out = text + "\nbento reads where the work can go now and again when it starts; the card shows it. Call request_approval."
	}
	return out, nil
}
