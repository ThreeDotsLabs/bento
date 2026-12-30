package app

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type ownedRepo struct {
	Name, Ref, Remote string
	Canon             string
}

type ownRepos struct {
	mu      sync.Mutex
	bySpace map[core.ID][]ownedRepo
	reading map[core.ID]bool
}

func (o *ownRepos) of(space core.ID) []string {
	var out []string
	for _, r := range o.entries(space) {
		out = append(out, r.Name)
	}
	return out
}

func (o *ownRepos) entries(space core.ID) []ownedRepo {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.bySpace[space]
}

func (o *ownRepos) startRead(space core.ID) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, ok := o.bySpace[space]; ok || o.reading[space] {
		return false
	}
	if o.reading == nil {
		o.reading = map[core.ID]bool{}
	}
	o.reading[space] = true
	return true
}

func (o *ownRepos) set(space core.ID, repos []ownedRepo) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.bySpace == nil {
		o.bySpace = map[core.ID][]ownedRepo{}
	}
	if repos == nil {
		repos = []ownedRepo{}
	}
	o.bySpace[space] = repos
	delete(o.reading, space)
}

func (a *App) ownedOf(dir string) []ownedRepo {
	var out []ownedRepo
	for _, r := range a.remotesOf(dir) {
		out = append(out, ownedRepo{Name: r.Repo, Ref: core.RepoRef(r.repo.Host, r.repo.Owner, r.repo.Name), Remote: r.Name,
			Canon: core.CanonRepo(cmp.Or(r.repo.Host, core.DefaultCodeHost), r.Repo)})
	}
	return out
}

func (a *App) readOwnReposLater(sp core.Space) {
	if sp.Path == "" || sp.NoGit || !a.owned.startRead(sp.ID) {
		return
	}
	dir, id := expandHome(a.Files, sp.Path), sp.ID
	a.background(func() {
		repos := a.ownedOf(dir)
		a.post(func() {
			a.owned.set(id, repos)
			a.syncChangeWords()
		})
	})
}

func (a *App) recordKnownRepos(sp core.Space) {
	if sp.Path == "" || sp.NoGit || sp.KnownReposRead {
		return
	}
	dir, id := expandHome(a.Files, sp.Path), sp.ID
	a.background(func() {
		var names []string
		for _, r := range a.ownedOf(dir) {
			names = append(names, r.Canon)
		}
		a.post(func() { a.apply(a.now(), core.RecordSpaceRepos{SpaceID: id, Repos: names}) })
	})
}

func writesTool(t concierge.Tool) bool {
	return core.StepPolicy(t.Kind).Class == core.ClassGitHubWrite || t.Kind == core.KindCreateWorktree
}

func (a *App) readOwnRepos(ctx context.Context, caller core.ID) {
	var space core.ID
	var dir string
	if err := a.onLoop(ctx, func() {
		if sp, _, _, ok := a.State.Pane(caller); ok && sp.Path != "" && !sp.NoGit {
			space, dir = sp.ID, expandHome(a.Files, sp.Path)
		}
	}); err != nil || space == "" {
		return
	}
	a.owned.set(space, a.ownedOf(dir))
}

func (a *App) readEveryOwnRepos(ctx context.Context) {
	type place struct {
		id  core.ID
		dir string
	}
	var places []place
	if err := a.onLoop(ctx, func() {
		for i := range a.State.Spaces {
			sp := &a.State.Spaces[i]
			if sp.Path != "" && !sp.NoGit {
				places = append(places, place{sp.ID, expandHome(a.Files, sp.Path)})
			}
		}
	}); err != nil {
		return
	}
	for _, p := range places {
		a.owned.set(p.id, a.ownedOf(p.dir))
	}
}

func (a *App) ownsRepo(space core.ID, repo string) bool {
	return repo != "" && slices.ContainsFunc(a.owned.of(space), func(r string) bool { return strings.EqualFold(r, repo) })
}

func (a *App) visibilityOf(repo string) core.Visibility {
	r := a.mcpRT()
	r.mu.Lock()
	private, known := r.private[repo]
	r.mu.Unlock()
	switch {
	case !known:
		return core.VisibilityUnknown
	case private:
		return core.VisibilityPrivate
	}
	return core.VisibilityPublic
}

func (a *App) stepAnswerOf(caller core.ID, kind core.ApprovalKind, rows []core.ApprovalItem, repo string) core.StepAnswer {
	if len(rows) == 0 {
		return core.StepAnswer{Verdict: core.StepCard}
	}
	var out core.StepAnswer
	for i, row := range rows {
		if row.Kind == "" {
			row.Kind = kind
		}
		facts := a.stepFactsOf(caller, row, repo)
		rows[i].Track = nil
		if g, ok := a.State.ChangeTrack(caller, facts); ok {
			rows[i].Track = &g
		}
		ans := a.State.ChangeAnswer(caller, facts)
		if ans.RunsAtOnce() && (row.Problem != "" || row.TickWhy != "") {
			ans = core.StepAnswer{Verdict: core.StepCard, Class: ans.Class}
		}
		switch {
		case ans.Verdict == core.StepRefused:
			return ans
		case i == 0:
			out = ans
		case ans.Verdict == core.StepCard:
			out = ans
		}
	}
	return out
}

func (a *App) stepFactsOf(caller core.ID, row core.ApprovalItem, repo string) core.StepFacts {
	f := core.StepFacts{Kind: row.Kind}
	sp, wt, _, ok := a.State.Pane(caller)
	if !ok {
		return f
	}
	inOwn := func(space core.ID) bool { return space != "" && space == sp.ID }
	switch row.Kind {
	case core.KindCreateWorktree:
		f.OwnSpace = inOwn(core.ID(row.Param("space")))
		f.SameSandbox = a.startsBeside(caller, sp, wt, row)
	case core.KindOpenTab:
		f.OwnSpace, f.SameSandbox = a.openTabFacts(caller, sp, wt, row)
	case core.KindSendPrompt, core.KindInterrupt:
		id := row.Param("agent")
		if row.Kind == core.KindInterrupt {
			id = row.Param(core.InterruptParamAgent)
		}
		if ag, ok := a.State.Agent(core.ID(id)); ok {
			f.OwnSpace = inOwn(ag.SpaceID)
			f.SameSandbox = a.sameSandbox(caller, ag.PaneID)
			f.OwnTab = ag.PaneID == caller || a.openedBy(ag.PaneID) == caller
		}
	case core.KindRename:
		if tab := row.Param("tab"); tab != "" {
			if tsp, _, t, ok := a.tabWhere(toolScope{}, core.ID(tab)); ok {
				f.OwnSpace = inOwn(tsp.ID)
				f.OwnTab = slices.ContainsFunc(t.Panes, func(x core.Pane) bool { return x.ID == caller || x.OpenedBy == caller })
			}
		}
	case core.KindCloseTab:
		if tsp, _, t, ok := a.tabWhere(toolScope{}, core.ID(row.Param("tab"))); ok {
			f.OwnSpace = inOwn(tsp.ID)
			f.OwnTab = slices.ContainsFunc(t.Panes, func(x core.Pane) bool { return x.ID == caller || x.OpenedBy == caller })
		}
	case core.KindSetSetting, core.KindChangeSetting:
		if ch, ok := core.SettingChangeOf(row); ok {
			f.OwnSpace = inOwn(ch.SpaceID)
			f.LoosensNothing = loosensNothing(ch) && row.Param(changeParamTeamAllow) != "true"
		}
	}
	if core.StepPolicy(row.Kind).Class != core.ClassGitHubWrite {
		return f
	}
	f.Area = writeArea(row)
	f.PRAction, f.IssueAction = actionOf(row)
	switch {
	case row.Step != nil:
		f.OwnSpace = row.Step.Worktree == wt.ID
	case row.Param("space") != "":
		f.OwnSpace = inOwn(core.ID(row.Param("space")))
	}
	var canon string
	f.Repo, canon, f.OwnRepo = a.writeRepo(sp.ID, row, repo)
	f.OwnRepo = f.OwnRepo && f.OwnSpace
	if row.Step != nil {
		f.Forced = row.Step.Force || row.Danger || row.Param("force_with_lease") != ""
		if row.Kind == core.KindPush || row.Kind == core.KindPull {
			f.ToBase = !a.pushesOwnBranch(sp, wt, row)
		}
	}
	f.Visibility = a.visibilityOf(f.Repo)
	f.Bypasses = row.Bypasses() || row.Param("bypass") == "true"
	f.OwnPullRequest = wt.OpenedHere(canon, prNumberOf(row))
	if row.Kind == core.KindRunCI {
		f.CIAction = core.CIActionKind(row.Param(core.GitParamAction))
		f.OwnRun = ownRuns(wt, canon, row)
	}
	return f
}

func prNumberOf(row core.ApprovalItem) int {
	switch {
	case row.Kind == core.KindMergeOn && row.Step != nil:
		return row.Step.Existing
	case row.Kind == core.KindShipReply:
		return row.ShipReplyNumber()
	}
	n, _ := strconv.Atoi(row.Param("number"))
	return n
}

func ownRuns(wt core.Worktree, repo string, row core.ApprovalItem) bool {
	split := func(v string) []string {
		var out []string
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
		return out
	}
	heads, prs := split(row.Param(core.CIParamRunHeads)), split(row.Param(core.CIParamRunPRs))
	for _, n := range prs {
		if v, _ := strconv.Atoi(n); wt.OpenedHere(repo, v) {
			return true
		}
	}
	if len(heads) == 0 || wt.Pushed == nil || repo == "" || !wt.PushedHere(repo, wt.Pushed.Branch, wt.Pushed.Sha) {
		return false
	}
	return !slices.ContainsFunc(heads, func(h string) bool { return h != wt.Pushed.Sha })
}

func (a *App) writeRepo(space core.ID, row core.ApprovalItem, repo string) (name, canon string, own bool) {
	owned := a.owned.entries(space)
	if ref := strings.TrimSpace(row.Param(core.ParamRepo)); ref != "" {
		for _, r := range owned {
			if strings.EqualFold(r.Ref, ref) {
				return r.Name, r.Canon, true
			}
		}
		if name := core.RepoRefName(ref); strings.Count(name, "/") == 1 && !strings.HasPrefix(ref, "https://") {
			return name, "", false
		}
		return "", "", false
	}
	if row.Step != nil {
		name, canon = cmp0(row.Step.BaseRepo, repo), row.Step.BaseRef
		if row.Kind == core.KindPush || row.Kind == core.KindPull {
			name, canon = row.Step.HeadRepo, row.Step.HeadRef
		}
		if name == "" {
			return "", "", false
		}
		i := slices.IndexFunc(owned, func(r ownedRepo) bool { return strings.EqualFold(r.Name, name) })
		if i < 0 {
			return name, "", false
		}
		if canon == "" {
			canon = owned[i].Canon
		}
		return name, canon, canon == owned[i].Canon
	}
	if row.Param("space") == "" {
		return "", "", false
	}
	for _, r := range owned {
		if r.Remote == "origin" {
			return r.Name, r.Canon, true
		}
	}
	return "", "", false
}

func actionOf(row core.ApprovalItem) (core.PRActionKind, core.IssueActionKind) {
	switch row.Kind {
	case core.KindUpdatePR:
		k := prWords[row.Param(core.GitParamAction)]
		if k == core.PREdit {
			if _, ok := row.Params[core.GitParamBase]; ok {
				k = core.PRRetarget
			}
		}
		return k, ""
	case core.KindReview:
		switch strings.ToUpper(row.Param(core.ReviewParamEvent)) {
		case "APPROVE":
			return core.PRApprove, ""
		case "REQUEST_CHANGES":
			return core.PRRequestChanges, ""
		case "COMMENT":
			return core.PRSubmitComment, ""
		}
	case core.KindUpdateIssue:
		return "", core.IssueActionKind(row.Param(core.GitParamAction))
	}
	return "", ""
}

func (a *App) pushesOwnBranch(sp core.Space, wt core.Worktree, row core.ApprovalItem) bool {
	branch := cmp0(row.Param("branch"), row.Step.Target.Branch)
	switch {
	case branch == "" || wt.OwnBranch == "" || branch != wt.OwnBranch || wt.Branch != wt.OwnBranch:
		return false
	case strings.ContainsAny(branch, ":+^~ \\") || strings.HasPrefix(branch, "refs/") || strings.HasPrefix(branch, "-"):
		return false
	case branch == "main" || branch == "master":
		return false
	case wt.PR.Branch.Base != "" && wt.PR.Branch.BaseBranch() == branch:
		return false
	case !row.Step.RemoteAsked:
		return false
	case row.Step.ResolvedRepo == "" || row.Step.ResolvedRepo != row.Step.HeadRef || !sp.KnowsCanon(row.Step.ResolvedRepo):
		return false
	case row.Step.RemoteTip != "" && !wt.PushedHere(row.Step.HeadRef, branch, row.Step.RemoteTip):
		return false
	}
	def := a.defaultBranchRead(sp.ID)
	return def != "" && def != branch
}

func loosensNothing(ch core.SettingChange) bool {
	switch {
	case ch.Looser(), ch.Secret, ch.Side == core.SideTeam, ch.Side == core.SideMac:
		return false
	}
	if r, ok := spacesettings.Find(ch.Key); ok && !ch.ThisMac() && strings.HasPrefix(r.Key, "mcp.") {
		return false
	}
	if r, ok := appsettings.Find(ch.Key); ok && ch.ThisMac() && r.AlwaysAsks {
		return false
	}
	return true
}

func (a *App) runsIn(pane core.ID) (core.SandboxType, core.ID) {
	_, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return core.SandboxNone, ""
	}
	if !a.State.WorktreePlace(wt).SandboxIsAContainer() && !a.State.RunsSandboxed(pane) {
		return core.SandboxNone, wt.RemEnv
	}
	return a.State.StartSandbox(pane), wt.RemEnv
}

func (a *App) sameSandbox(x, y core.ID) bool {
	tx, px := a.runsIn(x)
	ty, py := a.runsIn(y)
	return tx == ty && px == py
}

func (a *App) openedBy(pane core.ID) core.ID {
	if _, _, p, ok := a.State.Pane(pane); ok {
		return p.OpenedBy
	}
	return ""
}

func (a *App) startsBeside(caller core.ID, sp core.Space, wt core.Worktree, row core.ApprovalItem) bool {
	if core.Continues(row) || row.Param(core.ParamWho) != "" || row.Param(core.ParamFiles) != "" ||
		row.Param(core.ParamExisting) != "" || row.Param(core.ParamInWorktree) != "" {
		return false
	}
	if !a.sameHarness(caller, sp, row) {
		return false
	}
	t, place := a.runsIn(caller)
	if remEnv, err := a.placeOf(row.Param("place")); err != nil || remEnv != place && row.Param("place") != "" {
		return false
	}
	if place != "" && row.Param("place") == "" && wt.RemEnv != sp.NewWorktreesOn {
		return false
	}
	if place == "" && sp.NewWorktreesOn != "" && row.Param("place") == "" {
		return false
	}
	if key := row.Param("sandbox"); key != "" && key != t.Key() {
		return false
	}
	if row.Param("budget") != "" {
		return false
	}
	if name := row.Param("account"); name != "" {
		acc, ok := a.State.PaneAccount(caller)
		if !ok || acc.Name != name {
			return false
		}
	}
	return !a.bringsOtherReads(sp.ID, row)
}

func (a *App) sameHarness(caller core.ID, sp core.Space, row core.ApprovalItem) bool {
	if row.Param(core.ParamStart) == core.StartNone {
		return true
	}
	_, _, p, ok := a.State.Pane(caller)
	ag, isAgent := a.State.AgentForPane(caller)
	if !ok || !isAgent {
		return false
	}
	mine := cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name))
	pick := row.Param("agent")
	if pick == "" {
		cfg, _ := a.agentConfig(sp)
		pick = a.State.AgentTypeOf(cfg.Command).Name()
	}
	return pick != "" && pick == mine.Name()
}

func (a *App) bringsOtherReads(space core.ID, row core.ApprovalItem) bool {
	own := a.owned.entries(space)
	isOwn := func(ref string) bool {
		return slices.ContainsFunc(own, func(r ownedRepo) bool { return strings.EqualFold(r.Name, ref) || strings.EqualFold(r.Ref, ref) })
	}
	var refs []string
	for _, r := range strings.Split(strings.Trim(row.Param(core.ParamRead), "[] "), ",") {
		if r = strings.Trim(r, ` "`); r != "" {
			refs = append(refs, r)
		}
	}
	if r := strings.TrimSpace(row.Param("repo")); r != "" {
		refs = append(refs, r)
	}
	for _, key := range []string{"issue", core.ParamLink} {
		raw := strings.TrimSpace(row.Param(key))
		if raw == "" {
			continue
		}
		l, err := a.parseLink(raw)
		if err != nil || l.Repo.Name == "" {
			return true
		}
		refs = append(refs, core.RepoRef(l.Repo.Host, l.Repo.Owner, l.Repo.Name))
	}
	return slices.ContainsFunc(refs, func(r string) bool { return !isOwn(r) })
}

func (a *App) openTabFacts(caller core.ID, sp core.Space, wt core.Worktree, row core.ApprovalItem) (own, same bool) {
	switch row.Param(core.TabParamWhat) {
	case core.TabCommit, core.TabShow, core.TabWhatsNew:
		tw := core.ID(row.Param(core.TabParamWorktree))
		if tsp, _, ok := a.worktreeOf(tw); ok {
			return tsp.ID == sp.ID, true
		}
		return core.ID(row.Param(core.TabParamSpace)) == sp.ID, true
	case core.TabShell, core.TabAgent:
	default:
		return false, false
	}
	tsp, twt, ok := a.worktreeOf(core.ID(row.Param(core.TabParamWorktree)))
	if !ok {
		return false, false
	}
	own = tsp.ID == sp.ID
	t, place := a.runsIn(caller)
	if twt.RemEnv != place {
		return own, false
	}
	if row.Param(core.TabParamWhat) == core.TabShell {
		in := row.Param(core.TabParamInSandbox) == "true"
		return own, t == core.SandboxNone && !in || t != core.SandboxNone && in && tsp.Sandbox.On() && t == tsp.Sandbox.Type
	}
	want := tsp.Sandbox.Type
	if !tsp.Sandbox.On() {
		want = core.SandboxNone
	}
	if key := row.Param(core.TabParamSandbox); key != "" {
		want, _ = core.SandboxTypeByKey(key)
	}
	if fork := core.ID(row.Param(core.TabParamFork)); fork != "" {
		return own, a.sameSandbox(caller, fork)
	}
	return own, want == t
}

func (a *App) markingOpener(sc toolScope, it core.ApprovalItem, done rowDone) rowDone {
	by := sc.pane
	if by == "" || by == core.CallerConcierge || (it.Kind != core.KindOpenTab && it.Kind != core.KindCreateWorktree) {
		return done
	}
	if _, _, _, ok := a.State.Pane(by); !ok {
		return done
	}
	existed := false
	if it.Kind == core.KindCreateWorktree {
		if sp, ok := a.State.Space(core.ID(it.Param("space"))); ok {
			existed = slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.Branch == it.Param("branch") })
		}
	}
	return func(r rowResult) {
		switch {
		case r.Err != nil:
		case it.Kind == core.KindOpenTab && r.Out["tab"] != "":
			a.apply(a.now(), core.MarkOpenedBy{TabID: core.ID(r.Out["tab"]), By: by})
		case it.Kind == core.KindCreateWorktree && !existed && r.Out["worktree"] != "":
			a.apply(a.now(), core.MarkOpenedBy{WorktreeID: core.ID(r.Out["worktree"]), By: by})
		}
		done(r)
	}
}

func (a *App) defaultBranchRead(space core.ID) string {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	if s, ok := a.pulls.bySpace[space]; ok {
		return s.list.Info.DefaultBranch
	}
	return ""
}

func cmp0(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func writeArea(row core.ApprovalItem) core.GitHubArea {
	if row.Kind == core.KindComment && core.PostContextOf(row.Param).OnIssue {
		return core.AreaIssues
	}
	return ""
}

func (a *App) resolvedRepo(dir, push, fetch string) string {
	canon := func(u string) string {
		if a.GitHub.URLRepo != nil {
			r, err := a.GitHub.URLRepo(dir, u)
			if err != nil || r.Name == "" {
				return ""
			}
			return core.CanonRepo(r.Host, r.String())
		}
		host, path, ok := strictRepoURL(u)
		if !ok {
			return ""
		}
		return core.CanonRepo(host, path)
	}
	p, f := canon(push), canon(fetch)
	if p == "" || p != f {
		return ""
	}
	return p
}

func strictRepoURL(u string) (host, path string, ok bool) {
	u = strings.TrimSpace(u)
	switch {
	case strings.HasPrefix(u, "https://"), strings.HasPrefix(u, "ssh://"):
		pu, err := url.Parse(u)
		if err != nil || pu.Port() != "" || pu.RawQuery != "" || pu.Fragment != "" {
			return "", "", false
		}
		if pu.User != nil {
			if _, hasPass := pu.User.Password(); pu.Scheme != "ssh" || pu.User.Username() != "git" || hasPass {
				return "", "", false
			}
		}
		host, path = pu.Hostname(), pu.Path
	case !strings.Contains(u, "://") && strings.HasPrefix(u, "git@"):
		rest := strings.TrimPrefix(u, "git@")
		h, p, found := strings.Cut(rest, ":")
		if !found || strings.ContainsAny(h, "/@") {
			return "", "", false
		}
		host, path = h, p
	default:
		return "", "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	segs := strings.Split(path, "/")
	if host == "" || len(segs) < 2 || slices.Contains(segs, "") || !validHost(host) {
		return "", "", false
	}
	if strings.EqualFold(host, core.DefaultCodeHost) && len(segs) != 2 {
		return "", "", false
	}
	return strings.ToLower(host), path, true
}

func validHost(h string) bool {
	for _, c := range h {
		if !(c == '.' || c == '-' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return h != "" && !strings.HasPrefix(h, ".") && !strings.HasSuffix(h, ".")
}
