package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/gitlab"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type HostSource = forge.HostSource

const (
	HostSourceUnknown  = forge.HostSourceUnknown
	HostSourceBuiltin  = forge.HostSourceBuiltin
	HostSourceUser     = forge.HostSourceUser
	HostSourceCLI      = forge.HostSourceCLI
	HostSourceDetected = forge.HostSourceDetected
)

type HostResolution struct {
	Kind   forge.Kind
	Source HostSource
}

type hostTable struct {
	user       map[string]forge.Kind
	glab       []string
	gh         []string
	detected   map[string]forge.Kind
	detectedAt map[string]time.Time
}

type ForgeConfig struct {
	Providers     forge.Providers
	Client        func(host, token string) forge.API
	FindToken     func(host string) (string, forge.TokenSource)
	GlabHosts     func() []string
	GHHosts       func() []string
	Probe         func(ctx context.Context, host string) forge.ProbeResult
	HostKindsFile string
	GlabInstalled func() bool
	GlabLogin     func(ctx context.Context, host string) error
	SSHConfig     string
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

func forgeKindOf(k core.ForgeKind) forge.Kind {
	fk := forge.Kind(k)
	if fk.Valid() {
		return fk
	}
	return forge.KindUnknown
}

func coreForgeKindOf(k forge.Kind) core.ForgeKind {
	ck := core.ForgeKind(k)
	if ck.Valid() {
		return ck
	}
	return core.ForgeUnknown
}

func (a *App) githubProvider() github.Provider {
	return github.Provider{API: a.GitHub.API, Web: a.GitHub.Web, Uploads: a.GitHub.Uploads}
}

func (a *App) publishForges() {
	user := make(map[string]forge.Kind, len(a.State.Settings.HostKinds)+len(a.State.Settings.GitLabHosts))
	for _, raw := range a.State.Settings.GitLabHosts {
		if h := core.GitLabHostOf(raw); h != "" && h != "gitlab.com" && h != "github.com" {
			user[h] = forge.KindGitLab
		}
	}
	for raw, k := range a.State.Settings.HostKinds {
		if h := core.GitLabHostOf(raw); h != "" && h != "gitlab.com" && h != "github.com" {
			if fk := forgeKindOf(k); fk.Known() {
				user[h] = fk
			}
		}
	}
	detected, detectedAt := a.probes.snapshot()
	a.hostTable.Store(&hostTable{
		user:       user,
		glab:       slices.Clone(a.glabHosts),
		gh:         slices.Clone(a.ghHosts),
		detected:   detected,
		detectedAt: detectedAt,
	})
}

func (a *App) settingsChangedForges() {
	var was map[string]forge.Kind
	if t := a.hostTable.Load(); t != nil {
		was = t.user
	}
	from := map[string]forge.Kind{}
	for h := range was {
		from[h] = a.resolveHost(h).Kind
	}
	for raw := range a.State.Settings.HostKinds {
		if h := core.GitLabHostOf(raw); h != "" {
			from[h] = a.resolveHost(h).Kind
		}
	}
	a.publishForges()
	now := a.hostTable.Load().user
	var hosts []string
	for h, k := range was {
		if now[h] != k {
			hosts = append(hosts, h)
		}
	}
	for h := range now {
		if _, ok := was[h]; !ok {
			hosts = append(hosts, h)
		}
	}
	slices.Sort(hosts)
	for _, h := range hosts {
		a.hostKindChanged(h, from[h])
	}
}

func (a *App) hostKindChanged(host string, was forge.Kind) {
	a.invalidateDetectedHost(host)
	res := a.resolveHost(host)
	now := a.now()
	for i := range a.State.Spaces {
		id, forgeHost := a.State.Spaces[i].ID, a.State.Spaces[i].ForgeHost
		a.pulls.mu.Lock()
		s := a.pulls.space(id)
		on := strings.EqualFold(s.host, host)
		if on && was != res.Kind {
			s.list, s.loaded, s.byNumber = PRList{}, false, map[int]*prEntry{}
		}
		a.pulls.mu.Unlock()
		if on || strings.EqualFold(forgeHost, host) {
			a.apply(now, core.SetSpaceForge{SpaceID: id, Kind: coreForgeKindOf(res.Kind), Host: host})
		}
	}
	if res.Kind == forge.KindGitLab {
		a.forgeForHost(host).Token()
	}
	a.refreshPullsOn(host)
	a.rereadPagesOn(host)
	if !res.Kind.Known() {
		a.probeHost(host)
	}
}

func (a *App) gitlabHosts() []string {
	var out []string
	for h, k := range a.State.Settings.HostKinds {
		if k == core.ForgeGitLab && h != "" && h != "gitlab.com" && !slices.Contains(out, h) && !a.sshAlias(h) {
			out = append(out, h)
		}
	}
	for _, h := range a.State.Settings.GitLabHosts {
		if h != "" && h != "gitlab.com" && !slices.Contains(out, h) && !a.sshAlias(h) {
			out = append(out, h)
		}
	}
	slices.Sort(out)
	for _, h := range a.glabHosts {
		if h != "" && h != "gitlab.com" && !slices.Contains(out, h) {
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
					a.forgeForHost(h).Token()
				}
			}
		})
	})
}

func (a *App) readGHHosts() {
	read := a.Forges.GHHosts
	if read == nil {
		fsys := a.Files
		read = func() []string { return github.GHHosts(fsys) }
	}
	a.background(func() {
		hosts := read()
		a.post(func() {
			if slices.Equal(hosts, a.ghHosts) {
				return
			}
			a.ghHosts = hosts
			a.publishForges()
		})
	})
}

func (a *App) resolveHost(host string) HostResolution {
	h := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(host, "www.")))
	if h == "" {
		return HostResolution{Kind: forge.KindUnknown, Source: HostSourceUnknown}
	}
	switch h {
	case "github.com":
		return HostResolution{Kind: forge.KindGitHub, Source: HostSourceBuiltin}
	case "gitlab.com":
		return HostResolution{Kind: forge.KindGitLab, Source: HostSourceBuiltin}
	}
	if t := a.hostTable.Load(); t != nil {
		if k, ok := t.user[h]; ok && k.Known() {
			return HostResolution{Kind: k, Source: HostSourceUser}
		}
		if slices.ContainsFunc(t.glab, func(x string) bool { return strings.EqualFold(x, h) }) {
			return HostResolution{Kind: forge.KindGitLab, Source: HostSourceCLI}
		}
		if slices.ContainsFunc(t.gh, func(x string) bool { return strings.EqualFold(x, h) }) {
			return HostResolution{Kind: forge.KindGitHubEnterprise, Source: HostSourceCLI}
		}
		if k, ok := t.detected[h]; ok && k.Known() {
			if k != forge.KindOther || a.now().Before(t.detectedAt[h].Add(detectedOtherTTL)) {
				return HostResolution{Kind: k, Source: HostSourceDetected}
			}
		}
	}
	if a.Forges.Providers != nil {
		if p, ok := a.Forges.Providers.For(h); ok {
			return HostResolution{Kind: p.Kind(), Source: HostSourceUser}
		}
	}
	return HostResolution{Kind: forge.KindUnknown, Source: HostSourceUnknown}
}

func (a *App) providerForKind(kind forge.Kind, host string) forge.Provider {
	if a.Forges.Providers != nil {
		if p, ok := a.Forges.Providers.For(host); ok {
			return p
		}
	}
	switch kind {
	case forge.KindGitHub:
		return a.githubProvider()
	case forge.KindGitLab:
		return gitlab.Provider{}
	default:
		return nil
	}
}

type resolvedForge struct {
	Kind     forge.Kind
	Host     string
	provider forge.Provider
	app      *App
}

func (a *App) forgeFor(repo forge.Repo) resolvedForge {
	host := strings.ToLower(strings.TrimSpace(repo.Host))
	kind := repo.Kind
	if !kind.Known() && host != "" {
		kind = a.resolveHost(host).Kind
	}
	return resolvedForge{
		Kind:     kind,
		Host:     host,
		provider: a.providerForKind(kind, host),
		app:      a,
	}
}

func (a *App) forgeForHost(host string) resolvedForge {
	h := strings.ToLower(strings.TrimSpace(host))
	res := a.resolveHost(h)
	return resolvedForge{
		Kind:     res.Kind,
		Host:     h,
		provider: a.providerForKind(res.Kind, h),
		app:      a,
	}
}

func (a *App) forgeForSpace(spaceID core.ID) resolvedForge {
	var repo forge.Repo
	a.pulls.mu.Lock()
	if s, ok := a.pulls.bySpace[spaceID]; ok {
		repo = s.list.Repo
		if repo.Host == "" && s.host != "" {
			repo.Host = s.host
		}
	}
	a.pulls.mu.Unlock()
	if repo.Kind.Known() || repo.Host != "" {
		return a.forgeFor(repo)
	}
	return resolvedForge{Kind: forge.KindUnknown, app: a}
}

func (f resolvedForge) isOther() bool {
	if f.provider == nil {
		return false
	}
	if f.Kind == forge.KindGitLab {
		return true
	}
	return f.Host != "" && f.Host != "github.com"
}

func (f resolvedForge) Supported() bool { return f.provider != nil && f.Kind.Supported() }

func (f resolvedForge) IsGitHub() bool { return f.Kind == forge.KindGitHub && !f.isOther() }

func (f resolvedForge) IsGitLab() bool { return f.Kind == forge.KindGitLab }

func (f resolvedForge) Err() error {
	if f.Supported() {
		return nil
	}
	switch f.Kind {
	case forge.KindGitHubEnterprise:
		return fmt.Errorf("%s is GitHub Enterprise, which bento doesn't support yet", f.Host)
	case forge.KindOther:
		return fmt.Errorf("%s isn't GitHub or GitLab", f.Host)
	default:
		if f.Host != "" {
			return fmt.Errorf("bento can't tell whether %s is GitLab or GitHub; ask the user to set it in Settings › GitLab (or propose it with propose_settings).", f.Host)
		}
		return errors.New("bento can't tell which code host this repository is on")
	}
}

func (f resolvedForge) userWhy() string {
	switch f.Kind {
	case forge.KindGitHubEnterprise:
		return f.Host + " is GitHub Enterprise, which Bento doesn't support yet"
	case forge.KindOther:
		return f.Host + " isn't GitHub or GitLab"
	}
	return "Bento can't tell whether " + f.Host + " is GitLab or GitHub"
}

func (f resolvedForge) View() forge.HostView {
	if f.provider != nil {
		v := f.provider.View()
		v.Host = f.Host
		return v
	}
	if f.Kind == forge.KindGitHubEnterprise || f.Kind == forge.KindOther {
		return forge.UnsupportedView(f.Kind, f.Host)
	}
	return forge.UnknownView(f.Host)
}

func (f resolvedForge) Words() forge.Words { return f.View().Words }

func (f resolvedForge) Limits() forge.Limits {
	if f.provider != nil {
		return f.provider.Limits()
	}
	return forge.Limits{}
}

func (f resolvedForge) CheckAttachment(path string, size int64) error {
	if check := f.Limits().CheckAttachment; check != nil {
		return check(path, size)
	}
	if _, _, ok := forge.AttachmentType(path); !ok {
		return fmt.Errorf("%s: bento attaches PNG, JPEG, GIF, WebP, SVG, MP4, MOV and WebM", filepath.Base(path))
	}
	return nil
}

func (f resolvedForge) PRURL(repo forge.Repo, number int) string {
	if f.provider != nil {
		return f.provider.PRURL(repo, number)
	}
	return repo.URL()
}

func (f resolvedForge) IssueURL(repo forge.Repo, number int) string {
	if f.provider != nil {
		return f.provider.IssueURL(repo, number)
	}
	return repo.URL()
}

func (f resolvedForge) FilesURL(repo forge.Repo, ref string) string {
	if f.provider != nil {
		return f.provider.FilesURL(repo, ref)
	}
	return repo.URL()
}

func (f resolvedForge) HeadRef(number int) string {
	if f.provider != nil {
		return f.provider.HeadRef(number)
	}
	return fmt.Sprintf("refs/pull/%d/head", number)
}

func (f resolvedForge) Token() string {
	if !f.Supported() {
		return ""
	}
	if !f.isOther() {
		return f.app.currentToken()
	}
	f.app.pulls.mu.Lock()
	h := f.app.pulls.host(f.Host)
	tok := h.token
	start := !h.auth.Checked && !h.checking
	if start {
		h.checking = true
	}
	f.app.pulls.mu.Unlock()
	if start {
		f.app.checkHostToken(f.Host)
	}
	return tok
}

func (f resolvedForge) TokenLocked() string {
	if !f.Supported() {
		return ""
	}
	if !f.isOther() {
		return f.app.pulls.token
	}
	return f.app.pulls.host(f.Host).token
}

func (f resolvedForge) TokenOr(githubToken string) string {
	if !f.Supported() {
		return ""
	}
	if f.isOther() {
		return f.Token()
	}
	return githubToken
}

func (f resolvedForge) Auth() AuthState {
	if !f.Supported() {
		return AuthState{}
	}
	if !f.isOther() {
		return f.app.GitHubAuth()
	}
	return f.app.HostAuth(f.Host)
}

func (f resolvedForge) ClientWithToken(tok string) (forge.API, error) {
	if !f.Supported() {
		return nil, f.Err()
	}
	if !f.isOther() {
		return f.app.client(tok), nil
	}
	return f.app.connect(f.Host, tok), nil
}

func (f resolvedForge) NotSignedIn() string {
	if !f.Supported() {
		return f.Err().Error()
	}
	if !f.isOther() {
		return "not signed in to GitHub"
	}
	site := f.Words().Site
	if f.Host == "gitlab.com" {
		return "not signed in to " + site
	}
	return "not signed in to " + site + " (" + f.Host + ")"
}

func (f resolvedForge) SignInNotice() core.Notice {
	if !f.Supported() && f.Host != "" {
		return core.Notice{Title: f.userWhy(), Open: core.OpenGitLabSettings{}, OpenLabel: "Open Settings"}
	}
	if !f.isOther() {
		return core.Notice{Title: "Not signed in to GitHub", Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}
	}
	title := f.NotSignedIn()
	return core.Notice{Title: strings.ToUpper(title[:1]) + title[1:], Open: core.OpenGitLabSettings{}, OpenLabel: f.provider.SignInLabel()}
}

func (f resolvedForge) SignInWhy() string {
	if !f.Supported() {
		return f.Err().Error()
	}
	if f.isOther() {
		return f.NotSignedIn() + "; ask the user to sign in (" + f.provider.SettingsPage() + ")"
	}
	return "not signed in to GitHub; ask the user to sign in (Sign In to GitHub… in Settings › GitHub or the Pull Requests window)"
}

func (a *App) mayReadLocked(host string) bool {
	if host == "" {
		return a.pulls.token != "" || a.anyHostConfiguredLocked()
	}
	return a.forgeForHost(host).TokenLocked() != ""
}

func (a *App) anyHostConfiguredLocked() bool {
	if a.Forges.Providers != nil {
		return len(a.Forges.Providers) > 0
	}
	return true
}

func (a *App) connect(host, token string) forge.API {
	if a.Forges.Client != nil {
		return a.Forges.Client(host, token)
	}
	p := a.forgeForHost(host).provider
	if p == nil {
		p = gitlab.Provider{}
	}
	return p.Connect(forge.Connection{
		Host:    host,
		Token:   token,
		Machine: oswords.Say("this Mac"),
		Renew:   func(context.Context) string { return a.renewHostToken(host, token) },
	})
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
		p := a.forgeForHost(host).provider
		if p == nil {
			p = gitlab.Provider{}
		}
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

func (a *App) lookAgainForSignIns() {
	a.readGlabHosts()
	a.readGHHosts()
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
		p := a.forgeForHost(host).provider
		if p == nil {
			p = gitlab.Provider{}
		}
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
				st.Err = hostSentence("The sign-in to "+host+" couldn't be checked", err)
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
	host, _ := a.sshHostOf(url)
	return a.parseRemoteAs(url, host)
}

func (a *App) parseRemoteAs(url, host string) (forge.Repo, error) {
	if host == "" {
		host, _ = gitdiff.RemoteHost(strings.TrimSpace(url))
	}
	host = strings.ToLower(strings.TrimPrefix(host, "www."))
	f := a.forgeForHost(host)
	var r forge.Repo
	var err error
	if f.provider != nil {
		r, err = f.provider.ParseRemote(url)
	} else {
		r, err = forge.ParseRemoteRaw(url)
	}
	if err != nil {
		return r, err
	}
	if host != "" && r.Host != host {
		r.Host, r.Kind = host, forge.KindUnknown
	}
	if !r.Kind.Known() {
		r.Kind = f.Kind
	}
	return r, nil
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
	f := a.forgeForHost(strings.TrimPrefix(host, "www."))
	if f.provider != nil {
		l, err := f.provider.ParseLink(raw)
		if err == nil && !l.Repo.Kind.Known() {
			l.Repo.Kind = f.Kind
		}
		return l, err
	}
	var l forge.Link
	var err error
	if strings.Contains(raw, "/-/") {
		l, err = gitlab.Provider{}.ParseLink(raw)
	} else {
		l, err = github.ParseLink(raw)
	}
	if err == nil {
		l.Repo.Kind = f.Kind
	}
	return l, err
}

func (a *App) headRef(repo forge.Repo, number int) string {
	return a.forgeFor(repo).HeadRef(number)
}

func (a *App) pullsUnread(spaceID core.ID, repo forge.Repo) {
	a.pulls.mu.Lock()
	s := a.pulls.space(spaceID)
	s.loading, s.again = false, false
	s.list.Loading = false
	s.host = repo.Host
	a.pulls.mu.Unlock()
	if !repo.Kind.Known() && repo.Host != "" {
		a.probeHost(repo.Host)
	}
	f := a.forgeFor(repo)
	if f.isOther() && f.Token() != "" {
		a.refreshPulls(spaceID)
	}
}

func (a *App) headRefAt(dir, remote string, number int) string {
	repo, _ := a.remoteRepo(dir, remote)
	return a.headRef(repo, number)
}

func (a *App) tokenLocked(host string) string {
	if host == "" {
		return a.pulls.token
	}
	return a.forgeForHost(host).TokenLocked()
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
	f := a.forgeFor(repo)
	if !f.Supported() {
		return ""
	}
	if f.isOther() {
		return f.Token()
	}
	return a.currentToken()
}

func (a *App) notSignedIn(host string) string {
	if host == "" {
		return "not signed in to GitHub"
	}
	return a.forgeForHost(host).NotSignedIn()
}

func (a *App) signInNotice(host string) core.Notice {
	if host == "" {
		return core.Notice{Title: "Not signed in to GitHub", Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}
	}
	return a.forgeForHost(host).SignInNotice()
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
	host, ok := a.spaceReadable(spaceID)
	if ok {
		return true, ""
	}
	return false, a.signInWhy(host)
}

func (a *App) spaceReadable(spaceID core.ID) (string, bool) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	host := a.pulls.space(spaceID).host
	return host, a.mayReadLocked(host)
}

func (a *App) spaceSignedOut(spaceID core.ID, what string) (githubOff, bool) {
	host, ok := a.spaceReadable(spaceID)
	if ok {
		return githubOff{}, false
	}
	return a.signedOutOff(host, what), true
}

func (a *App) signInWhy(host string) string {
	if host == "" {
		return "not signed in to GitHub; ask the user to sign in (Sign In to GitHub… in Settings › GitHub or the Pull Requests window)"
	}
	return a.forgeForHost(host).SignInWhy()
}

func (a *App) spaceWords(spaceID core.ID) forge.Words {
	return a.spaceView(spaceID).Words
}

func (a *App) spaceView(spaceID core.ID) forge.HostView {
	f := a.forgeForSpace(spaceID)
	if f.Host == "" && !f.Kind.Known() {
		return forge.GitHubView
	}
	return f.View()
}

func (a *App) repoWords(repo forge.Repo) forge.Words {
	return a.forgeFor(repo).Words()
}

func coreWords(w forge.Words) core.PRWords {
	return core.PRWords{Site: w.Site, Noun: w.PR, Mark: w.RefMark}
}

func putWords(params map[string]string, w forge.Words) {
	coreWords(w).Put(params)
}

func putRepoForge(params map[string]string, repo forge.Repo, w forge.Words) {
	core.PutForgeKind(params, coreForgeKindOf(repo.Kind))
	putWords(params, w)
}

func (a *App) inferRowKind(p map[string]string, repo forge.Repo) forge.Kind {
	if k := forgeKindOf(core.ForgeKindIn(p)); k.Known() {
		return k
	}
	if p[core.ParamPRSite] == "GitLab" {
		return forge.KindGitLab
	}
	ref := p[core.CommentParamRepo]
	if ref != "" && !strings.Contains(ref, "://") {
		return forge.KindGitHub
	}
	if repo.Kind.Known() {
		return repo.Kind
	}
	if repo.Host != "" {
		return a.resolveHost(repo.Host).Kind
	}
	return forge.KindUnknown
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
		ch.Log = said.Tail(log, failedLogLines)
	}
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
