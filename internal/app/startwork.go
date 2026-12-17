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
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/prsend"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type startRead struct {
	link                    forge.Link
	url                     string
	found                   findOut
	remotes                 map[string]string
	commands                map[string]string
	bases                   map[string]string
	issue                   forge.IssueDetail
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
	l, err := a.parseLink(link)
	if err == nil && !l.Repo.Kind.Known() && l.Repo.Host != "" {
		a.probeHost(l.Repo.Host)
	}
	if err == nil && l.Number == 0 {
		err = errors.New("the link names a repository, not an issue or a pull request")
	}
	if err == nil && !a.forgeFor(l.Repo).Supported() {
		err = errors.New(l.Repo.Host + " isn't supported yet: bento starts work from GitHub and GitLab links")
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
			a.startNeeds(r, items)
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

func (a *App) startRead(ctx context.Context, seen intakeSeen, l forge.Link, link string) startRead {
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
	f := a.forgeFor(l.Repo)
	token := f.TokenOr(seen.token)
	if token == "" {
		r.unread = f.NotSignedIn()
		return r
	}
	c, cerr := f.ClientWithToken(token)
	if cerr != nil {
		r.unread = cerr.Error()
		return r
	}
	r.issue, r.issueErr = c.Issue(ctx, l.Repo, l.Number)
	r.guardRef = r.found.DefaultBranch
	text, ok, err := c.File(ctx, l.Repo, spacefile.Project.Rel(), r.guardRef)
	switch {
	case err != nil:
		r.unread = hostRefused("the read", err).Error()
	case ok:
		if cfg, perr := spacefile.Parse(spacefile.Project.Rel(), []byte(text)); perr != nil {
			r.unread = spacefile.ProblemOf(perr).Detail()
		} else if cmd := strings.TrimSpace(cfg.Agent.Command); cmd != "" && !core.BuiltInAgentWord(cmd) {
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
		Command: cmp.Or(r.guard, a.newSpaceAgentCommand()), Base: r.found.DefaultBranch}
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
	putWords(up, a.repoWords(r.link.Repo))
	if r.guard != "" {
		up[core.UseParamGuard], up[core.UseParamGuardRef] = r.guard, r.guardRef
		up[core.UseParamGuardFiles] = strings.Join(core.CommandFiles(r.guard), ",")
		up[core.UseParamGuardAt] = a.forgeFor(r.link.Repo).FilesURL(r.link.Repo, cmp.Or(r.guardRef, "HEAD"))
	} else if r.unread != "" {
		up[core.UseParamGuardUnread] = r.unread
	}
	use, err := a.useRow(up)
	if err != nil {
		use.Problem = errLine(err)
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
		w := a.repoWords(r.link.Repo)
		wp["title"] = w.Short + " " + w.Ref(n)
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
		wp[core.ParamIssueStanding] = forge.AssociationWords(r.issue.Association)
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

func (a *App) startNeeds(r startRead, items []core.ApprovalItem) {
	if !r.link.Pull && !r.issue.IsPull {
		return
	}
	i := slices.IndexFunc(items, func(it core.ApprovalItem) bool { return it.Kind == core.KindCreateWorktree })
	if i < 0 {
		return
	}
	row := &items[i]
	sp, pr, ok := a.listedPR(r.link.Repo, r.link.Number)
	if !ok {
		return
	}
	for _, w := range sp.Worktrees {
		if w.Branch == pr.HeadRef {
			return
		}
	}
	wait := prWaitOf(pr, a.spaceWords(sp.ID))
	if _, needs := a.State.PRNeedOfKey(core.PRKey{SpaceID: sp.ID, Number: pr.Number}, wait); !needs {
		return
	}
	row.Params[core.ParamPRNeedsIn] = string(sp.ID)
	row.Editable = append(row.Editable, core.ParamPRNeeds)
	if pr.HeadRef != "" && (pr.HeadOwner == "" || strings.EqualFold(pr.HeadOwner, r.link.Repo.Owner)) {
		row.Params["branch"], row.Params[core.ParamPRHead] = pr.HeadRef, pr.HeadRef
		_, name, _ := strings.Cut(r.link.Repo.String(), "/")
		row.Title = name + " / " + pr.HeadRef
	}
}

func (a *App) startToolRows(r startRead) []core.ApprovalItem {
	items := a.startRows(r)
	a.startNeeds(r, items)
	row := &items[1]
	sp, ok := a.State.Space(core.ID(row.Param(core.ParamPRNeedsIn)))
	if !ok || len(sp.Worktrees) == 0 {
		return items
	}
	_, pr, ok := a.listedPR(r.link.Repo, r.link.Number)
	if !ok {
		return items
	}
	k := core.PRKey{SpaceID: sp.ID, Number: pr.Number}
	w := prWaitOf(pr, a.spaceWords(sp.ID))
	need, _ := a.State.PRNeedOfKey(k, w)
	since := time.Time{}
	if news, ok := a.State.NewsOf(k); ok {
		since = news.From
	}
	d, read := a.PRDetail(sp.Worktrees[0].ID, pr.Number)
	n := prsend.Need{Number: pr.Number, Failed: need.Failed, Weak: pr.FailedWeak, Unread: need.ChecksUnread, News: need.News}
	row.Params[core.ParamPRNeeds] = prsend.Text(prsend.FactsOf(d, read, n, since))
	return items
}

func (a *App) listedPR(repo forge.Repo, number int) (core.Space, forge.PR, bool) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	for _, sp := range a.State.Spaces {
		s, ok := a.pulls.bySpace[sp.ID]
		if !ok || !sameRepo(s.list.Repo, repo) {
			continue
		}
		for _, pr := range s.list.PRs {
			if pr.Number == number && pr.Open() && pr.OwnedBy(s.list.Viewer) {
				return sp, pr, true
			}
		}
	}
	return core.Space{}, forge.PR{}, false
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
	if repo, ok := a.linkRepo(p[core.ParamSpaceRepo]); ok {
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

var errNotYourRepository = errors.New("start_work starts work in your own space's repository only. For work in another repository, call create_worktrees with its owner/name as space and the link in the prompt: the user gets the request on your card")

func (a *App) hasRemoteOf(sp core.Space, repo forge.Repo) bool {
	if sp.NoGit || sp.Path == "" {
		return false
	}
	for _, r := range a.remotesOf(expandPath(a.Files, sp.Path)) {
		if sameRepo(r.repo, repo) {
			return true
		}
	}
	return false
}

func (a *App) startWorkTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Link        string `json:"link"`
		Instruction string `json:"instruction"`
		Space       string `json:"space"`
		Branch      string `json:"branch"`
		Mode        string `json:"mode"`
		Model       string `json:"model"`
		Effort      string `json:"effort"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	l, err := a.parseLink(args.Link)
	if err == nil && !l.Repo.Kind.Known() && l.Repo.Host != "" {
		a.probeHost(l.Repo.Host)
	}
	if err != nil || l.Number == 0 {
		return nil, errors.New("link is an issue, pull request or merge request link: https://github.com/owner/name/issues/N or …/pull/N on GitHub, https://gitlab.com/group/project/-/issues/N or …/-/merge_requests/N on a GitLab")
	}
	if !a.forgeFor(l.Repo).Supported() {
		return nil, fmt.Errorf("%s isn't supported yet: bento starts work from GitHub and GitLab links", l.Repo.Host)
	}
	if args.Mode != "" && args.Mode != "default" && args.Mode != "plan" {
		return nil, fmt.Errorf("unknown mode %q", args.Mode)
	}
	args.Model = strings.TrimSpace(args.Model)
	if args.Model != "" {
		if err := core.CheckModel(args.Model); err != nil {
			return nil, err
		}
	}
	if err := core.CheckEffort(args.Effort); err != nil {
		return nil, err
	}
	var seen intakeSeen
	var own core.Space
	contained := false
	if err := a.onLoop(ctx, func() {
		if err = a.notAnAgentTab(caller); err != nil {
			return
		}
		seen = a.intakeSnapshot()
		if sc := a.scopeOf(caller.ID); sc.space != "" {
			contained = true
			own, _ = a.State.Space(sc.space)
			seen.spaces, seen.ownOnly = a.intakeSpaces([]core.Space{own}), true
		}
	}); err != nil {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if contained && !a.hasRemoteOf(own, l.Repo) {
		return nil, errNotYourRepository
	}
	r := a.startRead(ctx, seen, l, args.Link)
	var out any
	if lerr := a.onLoop(ctx, func() {
		items := a.startToolRows(r)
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
			err = errOwnSpaceOnly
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
		if args.Model != "" {
			row.Params["model"] = args.Model
		}
		if args.Effort != "" {
			row.Params["effort"] = args.Effort
		}
		if args.Mode != "" {
			row.Params["mode"] = args.Mode
		}
		if p, _ := core.ParseUsePick(use.Params[core.UseParamPick]); p.Space != "" {
			if w := a.fileWaits(p.Space); w != nil {
				err = toolWaits{w}
				return
			}
		}
		out, err = a.stageBuilt(a.now(), caller, t, items)
		if err != nil {
			return
		}
		if text, ok := out.(string); ok && use.Params[core.UseParamPick] == "clone" && use.Params[core.UseParamGuardUnread] != "" {
			out = text + "\n" + core.GuardUnreadWords(use.Params[core.UseParamGuardUnread]) + " " + oswords.Say(core.GuardUnreadAsks)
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
