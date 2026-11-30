package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/gitlab"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

type ForgeConfig struct {
	Providers     forge.Providers
	Client        func(host, token string) forge.API
	FindToken     func(host string) (string, forge.TokenSource)
	GlabHosts     func() []string
	GlabInstalled func() bool
	GlabLogin     func(ctx context.Context, host string) error
}

type hostSignIn struct {
	auth        AuthState
	token       string
	checking    bool
	glabCancel  context.CancelFunc
	glabStopped bool
	relooked    bool
}

func (c *pullsCache) host(name string) *hostSignIn {
	if c.hosts == nil {
		c.hosts = map[string]*hostSignIn{}
	}
	h, ok := c.hosts[name]
	if !ok {
		h = &hostSignIn{}
		c.hosts[name] = h
	}
	return h
}

func (a *App) githubProvider() github.Provider {
	return github.Provider{API: a.GitHub.API, Web: a.GitHub.Web, Uploads: a.GitHub.Uploads}
}

func (a *App) forges() forge.Providers {
	if a.Forges.Providers != nil {
		return a.Forges.Providers
	}
	if p := a.gitlabForges.Load(); p != nil {
		return *p
	}
	return forge.Providers{gitlab.Provider{}}
}

func (a *App) publishForges() {
	ps := forge.Providers{gitlab.Provider{Hosts: a.gitlabHosts()}}
	a.gitlabForges.Store(&ps)
}

func (a *App) gitlabHosts() []string {
	out := slices.Clone(a.State.Settings.GitLabHosts)
	for _, h := range a.glabHosts {
		if h != "gitlab.com" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

func (a *App) readGlabHosts() {
	read := a.Forges.GlabHosts
	if read == nil {
		fsys := a.Files
		read = func() []string { return gitlab.GlabHosts(fsys) }
	}
	installed := a.Forges.GlabInstalled
	if installed == nil {
		fsys := a.Files
		installed = func() bool { _, err := agent.LookPath(fsys, "glab"); return err == nil }
	}
	a.background(func() {
		hosts, has := read(), installed()
		a.post(func() {
			a.glabInstalled = has
			if slices.Equal(hosts, a.glabHosts) {
				return
			}
			before := a.gitlabHosts()
			a.glabHosts = hosts
			a.publishForges()
			for _, h := range a.gitlabHosts() {
				if !slices.Contains(before, h) {
					a.tokenFor(h)
				}
			}
		})
	})
}

func (a *App) providerFor(host string) forge.Provider {
	if p, ok := a.forges().For(host); ok {
		return p
	}
	return a.githubProvider()
}

func (a *App) otherHost(host string) bool {
	_, ok := a.forges().For(host)
	return ok
}

func (a *App) mayReadLocked(host string) bool {
	switch {
	case host == "":
		return a.pulls.token != "" || len(a.forges()) > 0
	case a.otherHost(host):
		return a.pulls.host(host).token != ""
	}
	return a.pulls.token != ""
}

func (a *App) readsPulls(host string) bool {
	return host == "github.com" || a.otherHost(host)
}

func (a *App) hostClient(repo forge.Repo, token string) forge.API {
	if !a.otherHost(repo.Host) {
		return a.client(token)
	}
	return a.connect(repo.Host, a.tokenFor(repo.Host))
}

func (a *App) connect(host, token string) forge.API {
	if a.Forges.Client != nil {
		return a.Forges.Client(host, token)
	}
	return a.providerFor(host).Connect(forge.Connection{Host: host, Token: token,
		Renew: func(context.Context) string { return a.renewHostToken(host, token) }})
}

func (a *App) renewHostToken(host, old string) string {
	a.renewMu.Lock()
	defer a.renewMu.Unlock()
	a.pulls.mu.Lock()
	now := a.pulls.host(host).token
	a.pulls.mu.Unlock()
	if now != "" && now != old {
		return now
	}
	tok, src := a.findHostToken(host)
	if tok == "" || tok == old {
		return ""
	}
	a.pulls.mu.Lock()
	h := a.pulls.host(host)
	h.token, h.auth.Source = tok, src
	a.pulls.mu.Unlock()
	return tok
}

func (a *App) findHostToken(host string) (string, forge.TokenSource) {
	find := a.Forges.FindToken
	if find == nil {
		p := a.providerFor(host)
		find = func(host string) (string, forge.TokenSource) { return p.FindToken(a.Files, host) }
	}
	if tok, src := find(host); tok != "" {
		return tok, src
	}
	if t, err := a.gitlabKeychain().Get(host); err == nil && t != "" {
		return t, forge.SourceKeychain
	}
	return "", forge.SourceNone
}

func (a *App) tokenFor(host string) string {
	if !a.otherHost(host) {
		return a.currentToken()
	}
	a.pulls.mu.Lock()
	h := a.pulls.host(host)
	tok := h.token
	start := !h.auth.Checked && !h.checking
	if start {
		h.checking = true
	}
	a.pulls.mu.Unlock()
	if start {
		a.checkHostToken(host)
	}
	return tok
}

func (a *App) lookAgainForSignIns() {
	a.readGlabHosts()
	var hosts []string
	a.pulls.mu.Lock()
	for name, h := range a.pulls.hosts {
		if h.auth.Checked && !h.auth.LoggedIn && !h.checking {
			h.checking = true
			hosts = append(hosts, name)
		}
	}
	a.pulls.mu.Unlock()
	for _, host := range hosts {
		a.checkHostToken(host)
	}
}

func (a *App) HostAuth(host string) AuthState {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	return a.pulls.host(host).auth
}

func (a *App) checkHostToken(host string) {
	find := a.Forges.FindToken
	if find == nil {
		p := a.providerFor(host)
		find = func(host string) (string, forge.TokenSource) { return p.FindToken(a.Files, host) }
	}
	kc := a.gitlabKeychain()
	a.background(func() {
		tok, src := find(host)
		if tok == "" {
			if t, err := kc.Get(host); err == nil && t != "" {
				tok, src = t, forge.SourceKeychain
			}
		}
		viewer := func(tok string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return a.connect(host, tok).Viewer(ctx)
		}
		login := ""
		var err error
		if tok != "" {
			login, err = viewer(tok)
		}
		if errors.Is(err, forge.ErrUnauthorized) && src != forge.SourceKeychain {
			if t, kerr := kc.Get(host); kerr == nil && t != "" {
				tok, src = t, forge.SourceKeychain
				login, err = viewer(tok)
			}
		}
		a.post(func() {
			a.pulls.mu.Lock()
			h := a.pulls.host(host)
			h.checking = false
			st := AuthState{Checked: true, Source: src, Login: login}
			switch {
			case tok == "":
			case errors.Is(err, forge.ErrUnauthorized):
				st.Err = "The " + string(src) + " token for " + host + " was rejected."
				tok = ""
			case err != nil:
				st.LoggedIn = true
				st.Err = err.Error()
			default:
				st.LoggedIn = true
			}
			h.auth, h.token = st, tok
			a.pulls.mu.Unlock()
			if st.LoggedIn {
				a.refreshPullsOn(host)
			}
		})
	})
}

func (a *App) refreshPullsOn(host string) {
	for _, sp := range a.State.Spaces {
		a.pulls.mu.Lock()
		on := a.pulls.space(sp.ID).host == host
		a.pulls.mu.Unlock()
		if on {
			a.refreshPulls(sp.ID)
		}
	}
}

func (a *App) parseRemote(url string) (forge.Repo, error) {
	host, _ := gitdiff.RemoteHost(strings.TrimSpace(url))
	return a.providerFor(strings.ToLower(host)).ParseRemote(url)
}

func (a *App) parseLink(raw string) (forge.Link, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		if l, ok := a.spaceLink(raw); ok {
			return l, nil
		}
		return github.ParseLink(raw)
	}
	host, _ := gitdiff.RemoteHost(raw)
	return a.providerFor(strings.ToLower(strings.TrimPrefix(host, "www."))).ParseLink(raw)
}

func (a *App) headRef(repo forge.Repo, number int) string {
	return a.providerFor(repo.Host).HeadRef(number)
}

func (a *App) tokenOr(host, github string) string {
	if a.otherHost(host) {
		return a.tokenFor(host)
	}
	return github
}

func (a *App) pullsUnread(spaceID core.ID, repo forge.Repo) {
	a.pulls.mu.Lock()
	s := a.pulls.space(spaceID)
	s.loading, s.again = false, false
	s.list.Loading = false
	s.host = repo.Host
	a.pulls.mu.Unlock()
	if a.otherHost(repo.Host) && a.tokenFor(repo.Host) != "" {
		a.refreshPulls(spaceID)
	}
}

func (a *App) headRefAt(dir, remote string, number int) string {
	repo, _ := a.remoteRepo(dir, remote)
	return a.headRef(repo, number)
}

func (a *App) tokenLocked(host string) string {
	if a.otherHost(host) {
		return a.pulls.host(host).token
	}
	return a.pulls.token
}

func (a *App) anyTokenLocked() bool {
	if a.pulls.token != "" {
		return true
	}
	for _, h := range a.pulls.hosts {
		if h.token != "" {
			return true
		}
	}
	return false
}

func (a *App) tokenOfRepo(repo forge.Repo) string {
	return a.tokenOr(repo.Host, a.currentToken())
}

func (a *App) notSignedIn(host string) string {
	if !a.otherHost(host) {
		return "not signed in to GitHub"
	}
	site := a.providerFor(host).View().Words.Site
	if host == "gitlab.com" {
		return "not signed in to " + site
	}
	return "not signed in to " + site + " (" + host + ")"
}

func (a *App) signInNotice(host string) core.Notice {
	if !a.otherHost(host) {
		return core.Notice{Title: "Not signed in to GitHub", Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}
	}
	title := a.notSignedIn(host)
	return core.Notice{Title: strings.ToUpper(title[:1]) + title[1:], Open: core.OpenGitLabSettings{}, OpenLabel: core.GitLabSignInLabel}
}

func (a *App) spaceLink(raw string) (forge.Link, bool) {
	path, num, _ := strings.Cut(raw, "#")
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if path == "" {
		return forge.Link{}, false
	}
	a.pulls.mu.Lock()
	var repo forge.Repo
	for _, s := range a.pulls.bySpace {
		if r := s.list.Repo; r.Name != "" && strings.EqualFold(r.String(), path) {
			repo = r
			break
		}
	}
	a.pulls.mu.Unlock()
	if repo.Name == "" {
		return forge.Link{}, false
	}
	l := forge.Link{Repo: repo}
	if num != "" {
		n, err := strconv.Atoi(num)
		if err != nil || n <= 0 {
			return forge.Link{}, false
		}
		l.Number = n
	}
	return l, true
}

func (a *App) spaceSignedIn(spaceID core.ID) (bool, string) {
	a.pulls.mu.Lock()
	host := a.pulls.space(spaceID).host
	ok := a.mayReadLocked(host)
	a.pulls.mu.Unlock()
	if ok {
		return true, ""
	}
	return false, a.signInWhy(host)
}

func (a *App) signInWhy(host string) string {
	if a.otherHost(host) {
		return a.notSignedIn(host) + "; ask the user to sign in (Settings › GitLab)"
	}
	return "not signed in to GitHub; ask the user to sign in (Sign In to GitHub… in Settings › GitHub or the Pull Requests window)"
}

func (a *App) spaceWords(spaceID core.ID) forge.Words {
	return a.spaceView(spaceID).Words
}

func (a *App) spaceView(spaceID core.ID) forge.HostView {
	host := ""
	a.pulls.mu.Lock()
	if s, ok := a.pulls.bySpace[spaceID]; ok {
		host = s.host
	}
	a.pulls.mu.Unlock()
	return a.providerFor(host).View()
}

func (a *App) repoWords(repo forge.Repo) forge.Words {
	return a.providerFor(repo.Host).View().Words
}

func coreWords(w forge.Words) core.PRWords {
	return core.PRWords{Site: w.Site, Noun: w.PR, Mark: w.RefMark}
}

func putWords(params map[string]string, w forge.Words) {
	coreWords(w).Put(params)
}

const (
	failedLogsMax  = 3
	failedLogLines = 40
)

func failedLogs(ctx context.Context, c forge.API, repo forge.Repo, checks []forge.Check) {
	read := 0
	for i := range checks {
		ch := &checks[i]
		if read == failedLogsMax || ch.JobID == 0 || forge.CheckOutcome(*ch) != forge.RollupFailure {
			continue
		}
		read++
		log, err := c.JobLog(ctx, repo, ch.JobID)
		if err != nil {
			continue
		}
		ch.Log = logTail(log, failedLogLines)
	}
}

func logTail(log string, n int) string {
	lines := strings.Split(strings.TrimRight(log, "\n "), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func (a *App) callerOwnRepo(ctx context.Context, caller core.ID, repo forge.Repo) (bool, error) {
	var main string
	var spaceID core.ID
	err := a.onLoop(ctx, func() {
		if sp, _, _, ok := a.State.Pane(caller); ok {
			main, spaceID = expandPath(a.Files, sp.Path), sp.ID
		}
	})
	if err != nil || main == "" {
		return false, err
	}
	a.pulls.mu.Lock()
	read := a.pulls.space(spaceID).list.Repo
	a.pulls.mu.Unlock()
	same := func(r forge.Repo) bool {
		return strings.EqualFold(r.Host, repo.Host) && strings.EqualFold(r.String(), repo.String())
	}
	if read.Name != "" && same(read) {
		return true, nil
	}
	for _, r := range a.remotesOf(main) {
		if same(r.repo) {
			return true, nil
		}
	}
	return false, nil
}
