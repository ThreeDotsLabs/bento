package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type remoteFact struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
	Host string `json:"host,omitempty"`
	repo forge.Repo
}

func (a *App) remotesOf(dir string) []remoteFact {
	c, err := a.gitAt(dir).Config(context.Background())
	if err != nil {
		return nil
	}
	var list []remoteFact
	for _, rm := range c.Remotes {
		name := rm.Name
		r, err := a.remoteRepo(dir, name)
		if err != nil {
			continue
		}
		f := remoteFact{Name: name, Repo: r.String(), repo: r}
		if !a.forgeFor(r).Supported() {
			f.Host = r.Host
		}
		list = append(list, f)
	}
	slices.SortStableFunc(list, func(x, y remoteFact) int {
		return boolRank(x.Name != "origin") - boolRank(y.Name != "origin")
	})
	return list
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a *App) defaultBranchOf(dir string) string {
	refs, err := a.gitAt(dir).Refs(context.Background(), "refs/remotes/origin/HEAD")
	if err != nil {
		return ""
	}
	for _, r := range refs {
		if r.Name == "refs/remotes/origin/HEAD" {
			return strings.TrimPrefix(string(r.Symref), "refs/remotes/origin/")
		}
	}
	return ""
}

func sameRepo(a, b forge.Repo) bool {
	return strings.EqualFold(a.Host, b.Host) && strings.EqualFold(a.Owner, b.Owner) && strings.EqualFold(a.Name, b.Name)
}

type intakeSpace struct {
	id            core.ID
	name, path    string
	dir           string
	listed, main  string
	worktrees     int
	noGit         bool
	youCan        string
	runs, account string
	fetchFailed   string
}

func (a *App) intakeSpaces(spaces []core.Space) []intakeSpace {
	out := make([]intakeSpace, 0, len(spaces))
	for _, sp := range spaces {
		s := intakeSpace{id: sp.ID, name: sp.Name, path: sp.Path, dir: expandPath(a.Files, sp.Path), worktrees: len(sp.Worktrees), noGit: sp.NoGit,
			runs: runsWord(sp.Sandbox.Type), account: a.spaceAccountWords(sp), fetchFailed: a.fetchFailedIn(sp.ID)}
		if len(sp.Worktrees) > 0 {
			s.main = sp.Worktrees[0].Branch
			if list, ok := a.PullRequests(sp.Worktrees[0].ID); ok {
				s.listed = list.Info.DefaultBranch
			}
		}
		out = append(out, s)
	}
	return out
}

func reachWords(r core.Reach, mounted bool, path string) string {
	parts := []string{"know it exists"}
	if r.See {
		parts = append(parts, "see what is in progress there (list_agents, list_worktrees, get_changes)")
	}
	switch {
	case r.Read && mounted:
		parts = append(parts, "read its files at "+path+" and its worktrees' paths, read-only")
	case r.Read:
		parts = append(parts, "read its files at "+path+" and its worktrees' paths, read-only, after your next restart")
	}
	if r.See {
		return strings.Join(parts, "; ") + "; a change of its code: create_worktrees with this space; of its settings: propose_settings with this space, on your card, marked outside your space"
	}
	return strings.Join(parts, "; ") + "; a change there: create_worktrees with this space"
}

func (a *App) listSpaces(ctx context.Context, caller concierge.Caller) (any, error) {
	var spaces []intakeSpace
	if err := a.onLoop(ctx, func() {
		sc := a.scopeOf(caller.ID)
		spaces = a.intakeSpaces(a.knownSpaces(sc))
		for i := range spaces {
			if sc.allows(spaces[i].id) {
				continue
			}
			r := sc.reach[spaces[i].id]
			spaces[i].youCan = reachWords(r, sc.mounted[spaces[i].id], spaces[i].path)
			if !r.See {
				spaces[i].worktrees, spaces[i].fetchFailed = 0, ""
			}
		}
	}); err != nil {
		return nil, err
	}
	out := []spaceOut{}
	for _, s := range spaces {
		o := spaceOut{ID: s.id, Name: s.name, Path: s.path, Git: !s.noGit, Runs: s.runs, Account: s.account, Worktrees: s.worktrees, Remotes: []remoteFact{}, YouCan: s.youCan, FetchFailed: s.fetchFailed}
		if !s.noGit {
			o.DefaultBranch = cmp.Or(a.defaultBranchOf(s.dir), s.listed, s.main)
			o.Remotes = append(o.Remotes, a.remotesOf(s.dir)...)
		}
		out = append(out, o)
	}
	return out, nil
}

type issueOut struct {
	Repo        string            `json:"repo"`
	Number      int               `json:"number"`
	Title       string            `json:"title"`
	State       string            `json:"state"`
	URL         string            `json:"url"`
	Author      string            `json:"author"`
	Association string            `json:"author_association"`
	Standing    string            `json:"author_standing"`
	Trusted     bool              `json:"author_is_the_repositorys"`
	Labels      []string          `json:"labels,omitempty"`
	Body        string            `json:"body"`
	Linked      []linkedPROut     `json:"linked_pull_requests"`
	Comments    []conversationOut `json:"comments"`
}

type conversationOut struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Body   string `json:"body"`
}

type linkedPROut struct {
	Number   int    `json:"number"`
	Title    string `json:"title"`
	State    string `json:"state"`
	URL      string `json:"url"`
	Repo     string `json:"repo"`
	Head     string `json:"head"`
	HeadRepo string `json:"head_repo,omitempty"`
	Closes   bool   `json:"closes_the_issue"`
}

type githubOff struct {
	SignedIn  bool   `json:"signed_in"`
	Supported bool   `json:"host_supported"`
	Fact      string `json:"fact"`
}

func (a *App) signedOutOff(host, what string) githubOff {
	f := a.forgeForHost(host)
	if f.isOther() {
		return githubOff{Supported: true, Fact: upperFirst(f.NotSignedIn()) + ": bento can't read " + what + ". The user signs in in Settings › " + f.Words().Site + "; meanwhile work from what they wrote."}
	}
	return githubOff{Supported: true, Fact: "Not signed in to GitHub: bento can't read " + what + ". The user signs in with " + core.GitHubSignInLabel + " on the card or in Settings › GitHub; meanwhile work from what they wrote."}
}

func notSupported(host string) githubOff {
	return githubOff{SignedIn: true, Fact: host + " isn't supported yet: bento reads issues and opens pull requests on GitHub and GitLab only. Agents can still commit and push there."}
}

func (a *App) linkArg(link, repo string, number int) (forge.Link, error) {
	raw := cmp.Or(strings.TrimSpace(link), strings.TrimSpace(repo))
	if raw == "" {
		return forge.Link{}, errors.New("pass the link, or repo (owner/name) and number")
	}
	l, err := a.parseLink(raw)
	if err != nil {
		return l, err
	}
	if number > 0 {
		l.Number = number
	}
	return l, nil
}

var errOwnSpaceOnly = errors.New("refused: your sandbox keeps you to your own space, so you can't clone or add one; the user can")

var errNotYourIssue = errors.New("get_issue reads issues of the repositories of the spaces you see: yours, and those Your other spaces lets you see")

func (a *App) containedIn(caller concierge.Caller) (core.Space, bool, error) {
	sc := a.scopeOf(caller.ID)
	if sc.space == "" {
		return core.Space{}, false, nil
	}
	own, _ := a.State.Space(sc.space)
	return own, true, nil
}

func (a *App) containedOffLoop(ctx context.Context, caller concierge.Caller) (own core.Space, contained bool, err error) {
	if lerr := a.onLoop(ctx, func() { own, contained, err = a.containedIn(caller) }); lerr != nil {
		return core.Space{}, false, lerr
	}
	return own, contained, err
}

func (a *App) getIssue(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Issue  string `json:"issue"`
		Repo   string `json:"repo"`
		Number int    `json:"number"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	l, err := a.linkArg(args.Issue, args.Repo, args.Number)
	if err != nil {
		return nil, err
	}
	if l.Number == 0 {
		return nil, errors.New("which issue? pass its link or number")
	}
	_, contained, err := a.containedOffLoop(ctx, caller)
	if err != nil {
		return nil, err
	}
	if contained {
		var seen []core.Space
		if err := a.onLoop(ctx, func() { seen = a.seenSpaces(a.scopeOf(caller.ID)) }); err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(seen, func(sp core.Space) bool { return a.hasRemoteOf(sp, l.Repo) }) {
			return nil, errNotYourIssue
		}
	}
	f := a.forgeFor(l.Repo)
	if !f.Supported() {
		return notSupported(l.Repo.Host), nil
	}
	tok := f.Token()
	if tok == "" {
		return a.signedOutOff(l.Repo.Host, "the issue"), nil
	}
	c, err := f.ClientWithToken(tok)
	if err != nil {
		return nil, err
	}
	d, err := c.Issue(ctx, l.Repo, l.Number)
	if err != nil {
		return nil, err
	}
	if d.IsPull {
		w := a.repoWords(l.Repo)
		return nil, fmt.Errorf("%s of %s is a %s: read it with get_pull_request", w.Ref(l.Number), l.Repo, w.PR)
	}
	out := issueOut{Repo: l.Repo.String(), Number: d.Number, Title: d.Title, State: d.State, URL: d.URL, Author: d.Author,
		Association: d.Association, Standing: forge.AssociationWords(d.Association), Trusted: d.Trusted(), Labels: d.Labels, Body: d.Body, Linked: []linkedPROut{}}
	for _, p := range d.Linked {
		out.Linked = append(out.Linked, linkedPROut{Number: p.Number, Title: p.Title, State: p.State, URL: p.URL, Repo: p.Repo, Head: p.Head, HeadRepo: p.HeadRepo, Closes: p.Closes})
	}
	out.Comments = []conversationOut{}
	for _, c := range d.Comments {
		out.Comments = append(out.Comments, conversationOut{ID: c.ID, Author: c.Author, Body: c.Body})
	}
	return out, nil
}

func (a *App) getPullRequestOf(ctx context.Context, caller concierge.Caller, repo string, number int) (any, error) {
	l, err := a.linkArg(repo, "", number)
	if err != nil {
		return nil, err
	}
	if l.Number == 0 {
		return nil, errors.New("number is required")
	}
	f := a.forgeFor(l.Repo)
	if !f.Supported() {
		return notSupported(l.Repo.Host), nil
	}
	if caller.Agent() && f.isOther() {
		own, err := a.callerOwnRepo(ctx, caller.ID, l.Repo)
		if err != nil {
			return nil, err
		}
		if !own {
			return nil, fmt.Errorf("your task may read the merge requests of its own space's GitLab projects only; %s isn't one of them", l.Repo)
		}
	} else if caller.Agent() {
		ok, err := a.githubReadAllowed(ctx, caller.ID, mcp.GitHubCall{Repo: l.Repo.String(), Area: core.AreaPullRequests, Number: l.Number})
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("your task may not read the pull requests of %s: read them with the github tools, which ask the user", l.Repo)
		}
	}
	tok := f.Token()
	if tok == "" {
		return a.signedOutOff(l.Repo.Host, "the "+f.Words().PR), nil
	}
	c, err := f.ClientWithToken(tok)
	if err != nil {
		return nil, err
	}
	d, err := c.PRDetail(ctx, l.Repo, l.Number)
	if err != nil {
		return nil, err
	}
	perm := ""
	if f, err := c.Repository(ctx, l.Repo); err == nil && f.CanPush {
		perm = "WRITE"
	}
	return prDetailOf(d, perm, nil, ""), nil
}

type candidateOut struct {
	Pick   string `json:"pick"`
	Kind   string `json:"kind"`
	Space  string `json:"space,omitempty"`
	Path   string `json:"path"`
	Match  string `json:"match"`
	Reason string `json:"reason"`
}

type findOut struct {
	Repo          string         `json:"repo"`
	Host          string         `json:"host"`
	Site          string         `json:"site"`
	Supported     bool           `json:"host_supported"`
	SignedIn      bool           `json:"signed_in"`
	Viewer        string         `json:"you,omitempty"`
	IsFork        bool           `json:"is_fork,omitempty"`
	Parent        string         `json:"parent,omitempty"`
	DefaultBranch string         `json:"default_branch,omitempty"`
	YouCanPush    bool           `json:"you_can_push"`
	Facts         []string       `json:"facts,omitempty"`
	Candidates    []candidateOut `json:"candidates"`
	Clone         candidateOut   `json:"clone"`
	ssh           string
}

type intakeSeen struct {
	spaces  []intakeSpace
	token   string
	viewer  string
	clone   core.CloneSettings
	ownOnly bool
}

func (a *App) intakeSnapshot() intakeSeen {
	a.pulls.mu.Lock()
	viewer := a.pulls.auth.Login
	a.pulls.mu.Unlock()
	return intakeSeen{spaces: a.intakeSpaces(a.State.Spaces), token: a.currentToken(), viewer: viewer, clone: a.State.Settings.Clone}
}

type repoFacts struct {
	c     forge.API
	seen  map[string]forge.RepoFacts
	errs  map[string]error
	reads func(host string) bool
}

func (f *repoFacts) of(ctx context.Context, r forge.Repo) (forge.RepoFacts, error) {
	if f.c == nil || !f.reads(r.Host) {
		return forge.RepoFacts{}, errors.New("not read")
	}
	key := strings.ToLower(r.String())
	if v, ok := f.seen[key]; ok {
		return v, f.errs[key]
	}
	v, err := f.c.Repository(ctx, r)
	if f.seen == nil {
		f.seen, f.errs = map[string]forge.RepoFacts{}, map[string]error{}
	}
	f.seen[key], f.errs[key] = v, err
	return v, err
}

func (f *repoFacts) relation(ctx context.Context, target forge.Repo, targetParent string, remote remoteFact, viewer string) (string, string) {
	if sameRepo(remote.repo, target) {
		return "same", ""
	}
	if remote.repo.Host != target.Host {
		return "", ""
	}
	if targetParent != "" && strings.EqualFold(targetParent, remote.Repo) {
		return "fork", remote.Repo + ", which " + target.String() + " is a fork of"
	}
	if !strings.EqualFold(remote.repo.Name, target.Name) {
		return "", ""
	}
	facts, err := f.of(ctx, remote.repo)
	if err != nil || !strings.EqualFold(facts.Parent, target.String()) {
		return "", ""
	}
	whose := "a fork"
	if viewer != "" && strings.EqualFold(facts.Owner, viewer) {
		whose = "your fork"
	}
	return "fork", remote.Repo + ", " + whose + " of " + target.String()
}

func (a *App) findRepository(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Repo string `json:"repo"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	l, err := a.linkArg(args.Repo, "", 0)
	if err != nil {
		return nil, err
	}
	var seen intakeSeen
	var refused error
	if err := a.onLoop(ctx, func() {
		_, contained, err := a.containedIn(caller)
		if err != nil {
			refused = err
			return
		}
		seen = a.intakeSnapshot()
		if contained {
			seen.spaces, seen.ownOnly = a.intakeSpaces(a.knownSpaces(a.scopeOf(caller.ID))), true
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return a.matchRepository(ctx, seen, l.Repo), nil
}

func (a *App) matchRepository(ctx context.Context, seen intakeSeen, target forge.Repo) findOut {
	rf := a.forgeFor(target)
	tok := rf.TokenOr(seen.token)
	out := findOut{Repo: target.String(), Host: target.Host, Site: rf.Words().Site, Supported: rf.Supported(), SignedIn: tok != "", Viewer: seen.viewer, Candidates: []candidateOut{}}
	facts := &repoFacts{reads: func(host string) bool { return a.forgeForHost(host).Supported() }}
	if out.Supported && tok != "" {
		facts.c, _ = rf.ClientWithToken(tok)
	}
	if !out.Supported {
		out.Facts = append(out.Facts, notSupported(target.Host).Fact)
	} else if tok == "" {
		out.Facts = append(out.Facts, "Not signed in to "+rf.Words().Site+": forks of the repository can't be told apart from other repositories, and the issue can't be read.")
	}
	if f, err := facts.of(ctx, target); err == nil {
		out.IsFork, out.Parent, out.DefaultBranch, out.YouCanPush = f.IsFork, f.Parent, f.DefaultBranch, f.CanPush
	} else if facts.c != nil {
		out.Facts = append(out.Facts, hostSentence("Could not read "+target.String()+" on "+a.repoWords(target).Site, err))
	}
	var same, forks, alike []candidateOut
	match := func(dir string, c candidateOut, prefix, suffix string) bool {
		for _, r := range a.remotesOf(dir) {
			if u, err := a.remoteURLOf(dir, r.Name); err == nil && isSSH(u) && r.repo.Host == target.Host && out.ssh == "" {
				out.ssh = u
			}
			switch rel, words := facts.relation(ctx, target, out.Parent, r, seen.viewer); rel {
			case "same":
				c.Match, c.Reason = "same", prefix+r.Name+" is "+target.String()+suffix
				same = append(same, c)
				return true
			case "fork":
				c.Match, c.Reason = "fork", prefix+r.Name+" is "+words+suffix
				forks = append(forks, c)
				return true
			}
		}
		return false
	}
	taken := map[string]bool{}
	for _, s := range seen.spaces {
		taken[filepath.Clean(s.dir)] = true
		if s.noGit {
			continue
		}
		match(s.dir, candidateOut{Pick: "space:" + string(s.id), Kind: "space", Space: s.name, Path: s.path}, "its remote ", "")
	}
	for _, dir := range cloneFolders(a.Files, expandPath(a.Files, seen.clone.FolderOrDefault())) {
		if seen.ownOnly {
			break
		}
		if taken[filepath.Clean(dir)] {
			continue
		}
		shown := tildePath(a.Files, dir)
		c := candidateOut{Pick: "folder:" + shown, Kind: "folder", Path: shown}
		if !match(dir, c, "", " · not a space yet") && looksAlike(filepath.Base(dir), target.Name) {
			c.Match, c.Reason = "name", "another repository; only its name looks alike"
			alike = append(alike, c)
		}
	}
	out.Candidates = append(append(append(out.Candidates, same...), forks...), alike...)
	out.Clone = cloneCandidate(a.Files, seen.clone, target)
	if len(same) == 0 && len(forks) == 0 {
		out.Facts = append(out.Facts, "No space or folder in "+seen.clone.FolderOrDefault()+" has "+target.String()+" or a fork of it as a remote.")
	}
	return out
}

func looksAlike(folder, name string) bool {
	words := strings.FieldsFunc(folder, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	return slices.ContainsFunc(words, func(w string) bool { return strings.EqualFold(w, name) })
}

func (a *App) remoteURLOf(dir, name string) (string, error) {
	return remoteURLIn(context.Background(), a.gitAt(dir), name)
}

func remoteURLIn(ctx context.Context, r git.Facts, name string) (string, error) {
	c, err := r.Config(ctx)
	if err != nil {
		return "", err
	}
	for _, rm := range c.Remotes {
		if rm.Name == name {
			return rm.FetchURL, nil
		}
	}
	return "", fmt.Errorf("no remote %s: %w", name, git.ErrNotFound)
}

func isSSH(u string) bool {
	return strings.HasPrefix(u, "ssh://") || !strings.Contains(u, "://") && strings.Contains(u, "@") && strings.Contains(u, ":")
}

func cloneFolders(fsys files.FS, root string) []string {
	var out []string
	isRepo := func(dir string) bool {
		_, err := fsys.Stat(filepath.Join(dir, ".git"))
		return err == nil
	}
	entries, err := fsys.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if isRepo(dir) {
			out = append(out, dir)
			continue
		}
		subs, err := fsys.ReadDir(dir)
		if err != nil || len(subs) > 200 {
			continue
		}
		for _, s := range subs {
			if s.IsDir() && isRepo(filepath.Join(dir, s.Name())) {
				out = append(out, filepath.Join(dir, s.Name()))
			}
		}
		if len(out) > 500 {
			break
		}
	}
	return out
}

func tildePath(fsys files.FS, p string) string {
	home, err := fsys.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return p
}

func cloneCandidate(fsys files.FS, st core.CloneSettings, target forge.Repo) candidateOut {
	p := st.PathFor(st.Name, target.Owner, target.Name)
	c := candidateOut{Pick: "clone", Kind: "clone", Match: "new", Path: p, Reason: "a new clone in " + st.FolderOrDefault()}
	if _, err := fsys.Stat(expandPath(fsys, p)); err == nil {
		alt := st.PathFor(core.CloneOwnerRepo, target.Owner, target.Name)
		if _, err := fsys.Stat(expandPath(fsys, alt)); err != nil && alt != p {
			c.Path, c.Reason = alt, p+" is taken, so the default adds the owner"
		} else {
			c.Reason = p + " is taken: choose another folder"
		}
	}
	return c
}

func (a *App) cloneURL(r forge.Repo, like string) string {
	if a.GitHub.CloneURL != nil {
		return a.GitHub.CloneURL(r)
	}
	if !isSSH(like) {
		return r.URL() + ".git"
	}
	if s, ok := forge.SSHRemoteOf(like); ok && a.sshHostKnown(s) == strings.ToLower(r.Host) {
		return s.URL(r)
	}
	return "git@" + r.Host + ":" + r.String() + ".git"
}
