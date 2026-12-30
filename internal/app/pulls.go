package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitlab"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const (
	PRPoll          = 2 * time.Minute
	PRDetailPoll    = time.Minute
	PRDetailHotPoll = 15 * time.Second
)

type GitHubConfig struct {
	API, Web, Uploads string
	FindToken         func(host string) (string, forge.TokenSource)
	Keychain          github.Keychain
	RepoOf            func(dir string) (forge.Repo, error)
	RemoteRepo        func(dir, remote string) (forge.Repo, error)
	URLRepo           func(dir, url string) (forge.Repo, error)
	CloneURL          func(repo forge.Repo) string
	OpenURL           func(url string) error
	HTTP              *http.Client
	Client            func(token string) forge.API
	MergePoll         time.Duration
	LoginPoll         time.Duration
}

type (
	AuthState    = forge.AuthState
	PRList       = forge.PRList
	CreatePRInfo = forge.CreatePRInfo
)

type prEntry struct {
	detail      forge.Detail
	read        forge.Detail
	sent        []forge.Sent
	loaded      bool
	loading     bool
	again       bool
	readAt      time.Time
	err         string
	base, head  string
	changes     gitdiff.Changes
	changesOK   bool
	changesBusy bool
	changesFor  string
	changesErr  string
	diffs       map[string]gitdiff.FileDiff
	reading     map[string]bool
	insights    review.Insights
	insightsOK  bool
	rank        *rankInput
	rankedGen   int
	compares    map[string]*baseCompare
}

type baseCompare struct {
	cmp  forge.Comparison
	err  string
	busy bool
}

type spacePulls struct {
	list                                      PRList
	loaded                                    bool
	loading                                   bool
	again                                     bool
	byNumber                                  map[int]*prEntry
	host                                      string
	nowhere                                   bool
	hot                                       bool
	reviewers                                 []string
	reviewersK                                bool
	defaults                                  map[core.ID]*prDefaults
	merged                                    []forge.PR
	mergedErr                                 string
	mergedWanted, mergedLoaded, mergedLoading bool
	dispatch                                  map[string]*dispatchRead
	issues                                    map[forge.IssueState]*issuesRead
	numbered                                  map[numberKey]forge.NumberRead
}

type dispatchRead struct {
	flows []forge.Workflow
	err   string
	busy  bool
	at    time.Time
}

type prDefaults struct {
	info    CreatePRInfo
	readAt  time.Time
	loaded  bool
	loading bool
}

const CreatePRDefaultsFor = 10 * time.Second

type pullsCache struct {
	mu                      sync.Mutex
	bySpace                 map[core.ID]*spacePulls
	auth                    AuthState
	token                   string
	checking                bool
	loginGen                int
	loginShown, loginOpened bool
	hosts                   map[string]*hostSignIn
	creating                map[core.ID]*prCreateRun
}

func (c *pullsCache) space(id core.ID) *spacePulls {
	if c.bySpace == nil {
		c.bySpace = map[core.ID]*spacePulls{}
	}
	s, ok := c.bySpace[id]
	if !ok {
		s = &spacePulls{byNumber: map[int]*prEntry{}}
		c.bySpace[id] = s
	}
	return s
}

func (s *spacePulls) entry(n int) *prEntry {
	e, ok := s.byNumber[n]
	if !ok {
		e = &prEntry{diffs: map[string]gitdiff.FileDiff{}, reading: map[string]bool{}}
		s.byNumber[n] = e
	}
	return e
}

func (a *App) client(token string) forge.API {
	if a.GitHub.Client != nil {
		return a.GitHub.Client(token)
	}
	return &github.Client{Token: token, API: a.GitHub.API, Web: a.GitHub.Web, Uploads: a.GitHub.Uploads, HTTP: a.GitHub.HTTP, Machine: oswords.Say("this Mac")}
}

func (a *App) repoOf(dir string) (forge.Repo, error) {
	if a.GitHub.RepoOf != nil {
		return a.GitHub.RepoOf(dir)
	}
	if !worktree.GitAt(a.Files, dir) {
		return forge.Repo{}, errors.New(dir + " has no git")
	}
	u, err := a.remoteURLOf(dir, "origin")
	if err != nil {
		return forge.Repo{}, fmt.Errorf("no origin remote in %s", dir)
	}
	return a.parseRemoteIn(dir, u)
}

func (a *App) GitHubAuth() AuthState {
	a.pulls.mu.Lock()
	st := a.pulls.auth
	start := !st.Checked && !a.pulls.checking
	if start {
		a.pulls.checking = true
	}
	a.pulls.mu.Unlock()
	if start {
		a.checkToken()
	}
	return st
}

func (a *App) recheckGitHub() {
	a.pulls.mu.Lock()
	start := a.pulls.token != "" && !a.pulls.checking
	if start {
		a.pulls.checking = true
	}
	a.pulls.mu.Unlock()
	if start {
		a.checkToken()
	}
}

func (a *App) checkToken() {
	find := a.GitHub.FindToken
	if find == nil {
		find = func(host string) (string, forge.TokenSource) { return github.FindToken(a.Files, host) }
	}
	kc := a.githubKeychain()
	a.background(func() {
		tok, src := find("github.com")
		if tok == "" {
			if t, kerr := kc.Get("github.com"); kerr == nil && t != "" {
				tok, src = t, forge.SourceKeychain
			}
		}
		login := ""
		var err error
		if tok != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			login, err = a.client(tok).Viewer(ctx)
			cancel()
		}
		a.post(func() {
			a.pulls.mu.Lock()
			a.pulls.checking = false
			st := AuthState{Checked: true, Source: src, Login: login}
			switch {
			case tok == "":
			case err != nil && errors.Is(err, forge.ErrUnauthorized):
				st.Err = "The " + string(src) + " token was rejected. Sign in again."
				tok = ""
			case err != nil:
				st.LoggedIn = true
				st.Err = hostSentence("Could not check the sign-in to GitHub", err)
			default:
				st.LoggedIn = true
			}
			a.pulls.auth, a.pulls.token = st, tok
			a.pulls.mu.Unlock()
			if st.LoggedIn {
				a.refreshAllPulls()
				a.readAllMerged()
			}
		})
	})
}

const gitHubRejected = "GitHub rejected the token. Sign in again."

func (p *pullsCache) githubRejected() {
	p.token, p.auth = "", AuthState{Checked: true, Err: gitHubRejected}
}

func (h *hostSignIn) tokenRejected(host string) bool {
	if h.auth.Source == gitlab.SourceGlab && !h.relooked {
		h.token, h.auth, h.relooked = "", AuthState{}, true
		return true
	}
	h.token, h.auth = "", AuthState{Checked: true, Err: host + " rejected the token."}
	return false
}

func (a *App) hostSignInEnded(it core.ApprovalItem, r *rowResult) {
	var fe *forge.Error
	if r.Err != nil && errors.As(r.Err, &fe) && fe.SAML {
		r.Way = core.StopWaySSO
		return
	}
	var none signedOut
	if errors.As(r.Err, &none) {
		r.Way = core.StopWaySignIn
		return
	}
	if r.Err == nil || r.Cancelled || !errors.Is(r.Err, forge.ErrUnauthorized) {
		return
	}
	sp, ok := a.spaceOfRow(it)
	if !ok {
		return
	}
	f := a.forgeForSpace(sp)
	r.Way = core.StopWaySignIn
	words, host := gitHubRejected, "GitHub"
	if f.isOther() {
		words, host = f.Host+" rejected the token.", f.Host
	}
	r.Err = hostRefusal{words: words, title: words, host: host, err: r.Err}
	a.forgetSignIn(f)
}

func (a *App) forgetSignIn(f resolvedForge) {
	if !f.isOther() {
		a.pulls.mu.Lock()
		a.pulls.githubRejected()
		a.pulls.mu.Unlock()
		return
	}
	a.pulls.mu.Lock()
	relook := a.pulls.host(f.Host).tokenRejected(f.Host)
	a.pulls.mu.Unlock()
	if relook {
		_ = a.forgeForHost(f.Host).Token()
	}
}

func (a *App) spaceOfRow(it core.ApprovalItem) (core.ID, bool) {
	id := core.ID(it.Param("worktree"))
	if it.Step != nil && it.Step.Worktree != "" {
		id = it.Step.Worktree
	}
	sp, _, ok := a.worktreeOf(id)
	return sp.ID, ok
}

const signInLookFor = 30 * time.Second

func (a *App) tokenOnceLooked(ctx context.Context, f resolvedForge) string {
	ctx, cancel := context.WithTimeout(ctx, signInLookFor)
	defer cancel()
	for {
		looked := f.Auth().Checked
		if token := f.Token(); token != "" || looked {
			return token
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (a *App) currentToken() string {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	return a.pulls.token
}

func (a *App) login(now time.Time) {
	a.pulls.mu.Lock()
	a.pulls.loginGen++
	gen := a.pulls.loginGen
	a.pulls.auth.Err = ""
	a.pulls.mu.Unlock()
	c := a.client("")
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		dc, err := c.StartDeviceFlow(ctx)
		cancel()
		a.post(func() {
			a.pulls.mu.Lock()
			if gen == a.pulls.loginGen {
				if err != nil {
					a.pulls.auth.Err = "Could not start the login: " + err.Error()
					a.signInFailed(err)
				} else {
					a.pulls.auth.Device = &dc
					a.pulls.auth.Expires = a.now().Add(time.Duration(dc.ExpiresIn) * time.Second)
					a.pulls.loginOpened = false
				}
			}
			a.pulls.mu.Unlock()
		})
		if err != nil {
			return
		}
		crash.Go("waiting for the GitHub sign-in", func() { a.pollLogin(gen, c, dc) })
	})
}

func (a *App) pollLogin(gen int, c forge.API, dc forge.DeviceCode) {
	deadline := a.now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	interval := dc.Interval
	for a.now().Before(deadline) {
		every := forge.Interval(interval)
		if a.GitHub.LoginPoll > 0 {
			every = a.GitHub.LoginPoll
		}
		time.Sleep(every)
		a.pulls.mu.Lock()
		stale := gen != a.pulls.loginGen
		a.pulls.mu.Unlock()
		if stale {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		tok, iv, err := c.PollDeviceFlow(ctx, dc)
		cancel()
		interval = iv
		if errors.Is(err, forge.ErrPending) {
			continue
		}
		var login string
		if err == nil {
			if serr := a.githubKeychain().Set("github.com", tok); serr != nil {
				err = gitHubTokenNotSaved(serr)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			login, _ = a.client(tok).Viewer(ctx)
			cancel()
		}
		a.post(func() {
			a.pulls.mu.Lock()
			if gen != a.pulls.loginGen {
				a.pulls.mu.Unlock()
				return
			}
			a.pulls.auth.Device, a.pulls.auth.Expires = nil, time.Time{}
			if err != nil && tok == "" {
				a.pulls.auth.Err = loginError(err)
				a.pulls.mu.Unlock()
				a.loginFailed(err)
				return
			}
			a.pulls.auth = AuthState{Checked: true, LoggedIn: true, Login: login, Source: forge.SourceKeychain}
			if err != nil {
				a.pulls.auth.Err = err.Error()
			}
			a.pulls.token = tok
			a.pulls.mu.Unlock()
			a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.CodeHostSignIn.SignedIn.Github++ })
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed in to GitHub", Body: "as " + login, Info: true, Row: a.signedInRow("github.com")}})
			a.refreshAllPulls()
			a.readAllMerged()
			a.startSignedIn(login)
		})
		return
	}
	a.post(func() {
		a.pulls.mu.Lock()
		expired := gen == a.pulls.loginGen
		if expired {
			a.pulls.auth.Device, a.pulls.auth.Expires = nil, time.Time{}
			a.pulls.auth.Err = loginError(forge.ErrExpired)
		}
		a.pulls.mu.Unlock()
		if expired {
			a.loginFailed(forge.ErrExpired)
		}
	})
}

func (a *App) loginFailed(err error) {
	if !errors.Is(err, forge.ErrExpired) {
		a.signInFailed(err)
		return
	}
	a.pulls.mu.Lock()
	shown, opened := a.pulls.loginShown, a.pulls.loginOpened
	a.pulls.mu.Unlock()
	a.signInFailed(analytics.WrapFailure(err, func(u *reportpb.Usage) {
		u.CodeHostSignIn.SignInFailed.CodeExpired++
		if !opened {
			u.CodeHostSignIn.SignInFailed.CodeExpiredPageUnopened++
		}
		if !shown {
			u.CodeHostSignIn.SignInFailed.CodeExpiredWindowClosed++
		}
	}))
	if shown {
		return
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Title:   "The GitHub sign-in code ran out",
		Body:    "It wasn't entered on GitHub in time. Sign In Again shows a new code.",
		Actions: []core.NoticeAction{{Label: "Sign In Again", Cmd: core.GitHubLogin{}}},
	}})
}

func (a *App) LoginShown(open bool) {
	a.pulls.mu.Lock()
	a.pulls.loginShown = open
	a.pulls.mu.Unlock()
}

func loginError(err error) string {
	switch {
	case errors.Is(err, forge.ErrDenied):
		return "The login was cancelled on GitHub."
	case errors.Is(err, forge.ErrExpired):
		return "The code expired. Start the login again."
	}
	return "Login failed: " + err.Error()
}

func (a *App) CancelLogin() {
	a.pulls.mu.Lock()
	a.pulls.loginGen++
	a.pulls.auth.Device, a.pulls.auth.Expires = nil, time.Time{}
	a.pulls.mu.Unlock()
}

func (a *App) logout(now time.Time) {
	a.pulls.mu.Lock()
	src := a.pulls.auth.Source
	a.pulls.loginGen++
	a.pulls.auth = AuthState{Checked: true}
	a.pulls.token = ""
	a.pulls.bySpace = nil
	a.pulls.mu.Unlock()
	a.apply(now, core.SetPRWaits{})
	_ = a.githubKeychain().Delete("github.com")
	switch src {
	case forge.SourceGH:
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Signed out here", Body: "The token came from gh; run `gh auth logout` to forget it there. The app will use it again after a restart."}})
	case forge.SourceEnv:
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Signed out here", Body: "The token came from GH_TOKEN or GITHUB_TOKEN; unset it to stay signed out after a restart."}})
	}
}

func (a *App) spaceOfWorktree(wt core.ID) (core.Space, core.Worktree, bool) {
	return a.worktreeOf(wt)
}

func (a *App) PullRequests(wt core.ID) (PRList, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return PRList{}, false
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	list, loaded := s.list, s.loaded
	host := s.host
	start := !s.loaded && !s.loading && a.mayReadLocked(host)
	a.pulls.mu.Unlock()
	if start {
		a.refreshPulls(sp.ID)
	} else if !loaded && host != "" && !a.resolveHost(host).Kind.Known() {
		a.probeHost(host)
	}
	return list, loaded
}

func (a *App) KnownPullRequests(wt core.ID) (PRList, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return PRList{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[sp.ID]
	if !ok {
		return PRList{}, false
	}
	return s.list, s.loaded
}

func (a *App) PRForBranch(wt core.ID) (forge.PR, bool) {
	sp, w, ok := a.spaceOfWorktree(wt)
	if !ok {
		return forge.PR{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[sp.ID]
	if !ok {
		return forge.PR{}, false
	}
	for _, pr := range s.list.PRs {
		if pr.HeadRef == w.Branch {
			return pr, true
		}
	}
	return forge.PR{}, false
}

func (a *App) refreshAllPulls() {
	for _, sp := range a.State.Spaces {
		a.refreshPulls(sp.ID)
	}
}

func (a *App) refreshPulls(spaceID core.ID) {
	if a.noGitIn(spaceID) {
		return
	}
	sp, ok := a.State.Space(spaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(spaceID)
	if s.loading {
		s.again = true
		a.pulls.mu.Unlock()
		return
	}
	token := a.pulls.token
	if !a.mayReadLocked(s.host) {
		host := s.host
		a.pulls.mu.Unlock()
		if host != "" && !a.resolveHost(host).Kind.Known() {
			a.probeHost(host)
		}
		return
	}
	a.PerfEvent(a.now(), "PR list refreshed", sp.Name)
	s.loading = true
	s.list.Loading = true
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, sp.Path)
	mem := a.State.PRMemoryOf(spaceID)
	a.background(func() {
		list := PRList{ReadAt: a.now()}
		var news *prRead
		repo, err := a.repoOf(dir)
		if err == nil {
			f := a.forgeFor(repo)
			if token = f.TokenOr(token); token == "" {
				a.post(func() { a.pullsUnread(spaceID, repo) })
				return
			}
			list.Repo = repo
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			var c forge.API
			if c, err = f.ClientWithToken(token); err == nil {
				list.Info, list.PRs, list.Viewer, err = c.ListPRs(ctx, repo)
				if err == nil {
					list.WasRead = true
					gradeChecks(ctx, c, repo, list.PRs)
					news = readPRNews(ctx, c, repo, mem, list)
				}
			}
			cancel()
		}
		if err != nil {
			list.Err = a.pullsReadFailed("the "+a.repoWords(repo).PRs, repo, err)
			var ge *forge.Error
			if errors.As(err, &ge) && ge.SAML {
				list.SAML = true
				list.SSOURL = ge.SSOURL
				if list.SSOURL == "" && repo.Owner != "" {
					list.SSOURL = "https://github.com/orgs/" + repo.Owner + "/sso"
				}
			}
		}
		a.post(func() { a.pullsRead(spaceID, list, err, news) })
	})
}

func readPRNews(ctx context.Context, c forge.API, repo forge.Repo, mem core.PRSpaceMemory, list PRList) *prRead {
	r := &prRead{now: list.ReadAt, viewer: list.Viewer, open: list.PRs, head: list.Info.DefaultHead, branch: list.Info.DefaultBranch, repoURL: repo.URL()}
	activity, outcomes := prPlan(mem, list.PRs, list.Viewer)
	if len(activity) > 0 {
		r.activity, _ = c.ActivityOf(ctx, repo, activity)
	}
	if len(outcomes) > 0 {
		r.outcomes, _ = c.OutcomesOf(ctx, repo, outcomes)
	}
	return r
}

func gradeChecks(ctx context.Context, c forge.API, repo forge.Repo, prs []forge.PR) {
	var failing []int
	for _, pr := range prs {
		if pr.Checks == "FAILURE" || pr.Checks == "ERROR" {
			failing = append(failing, pr.Number)
		}
	}
	if len(failing) == 0 {
		return
	}
	graded, err := c.ChecksListOf(ctx, repo, failing)
	if err != nil {
		for i := range prs {
			if slices.Contains(failing, prs[i].Number) {
				prs[i].ChecksSummary.Unread = hostSaid(err)
			}
		}
		return
	}
	for i := range prs {
		if cs, ok := graded[prs[i].Number]; ok {
			forge.GradeChecks(&prs[i], cs)
		}
	}
}

func (a *App) pullsRead(spaceID core.ID, list PRList, err error, news *prRead) {
	a.pulls.mu.Lock()
	s := a.pulls.space(spaceID)
	s.loading = false
	again := s.again
	s.again = false
	wasOpen := map[string]bool{}
	for _, pr := range s.list.PRs {
		wasOpen[pr.HeadRef] = true
	}
	if err != nil && s.loaded {
		s.list.Err, s.list.SAML, s.list.SSOURL, s.list.Loading = list.Err, list.SAML, list.SSOURL, false
		s.list.ReadAt = list.ReadAt
	} else {
		s.list, s.loaded = list, true
		if err == nil {
			s.list.ListedAt = list.ReadAt
		}
	}
	if list.Repo.Host != "" {
		s.host = list.Repo.Host
	}
	s.nowhere = err != nil && list.Repo.Host == ""
	unauthorized := errors.Is(err, forge.ErrUnauthorized)
	relook := ""
	other := a.forgeFor(list.Repo).isOther()
	switch {
	case unauthorized && other:
		if a.pulls.host(list.Repo.Host).tokenRejected(list.Repo.Host) {
			relook = list.Repo.Host
		}
	case err == nil && other:
		a.pulls.host(list.Repo.Host).relooked = false
	case unauthorized:
		a.pulls.githubRejected()
	}
	branches := map[string]bool{}
	if sp, ok := a.State.Space(spaceID); ok {
		for _, w := range sp.Worktrees {
			branches[w.Branch] = true
		}
	}
	a.pulls.mu.Unlock()
	if list.Repo.Host != "" {
		if k := a.forgeFor(list.Repo).Kind; k.Known() {
			a.apply(a.now(), core.SetSpaceForge{SpaceID: spaceID, Kind: coreForgeKindOf(k), Host: list.Repo.Host})
		}
	}
	if relook != "" {
		_ = a.forgeForHost(relook).Token()
	}
	if err == nil {
		a.readMergesUnread(a.now(), spaceID)
		a.setPRWaits(spaceID, list.PRs)
		a.sawPRs(spaceID, list)
		open := map[string]int{}
		for _, pr := range list.PRs {
			open[pr.HeadRef] = pr.Number
		}
		a.watchMergedPRs(spaceID, open)
		for _, pr := range list.PRs {
			delete(wasOpen, pr.HeadRef)
		}
		for head := range wasOpen {
			if branches[head] {
				a.fetchMain(spaceID, false)
				break
			}
		}
		a.prSettled(spaceID, wasOpen, a.now())
		if news != nil {
			hot := a.prNews(a.now(), spaceID, *news)
			a.pulls.mu.Lock()
			a.pulls.space(spaceID).hot = hot
			a.pulls.mu.Unlock()
		}
		if a.windowFocused {
			for _, wt := range a.openPRWorktrees(spaceID) {
				a.refreshPRDetail(wt.ID, wt.PR.Number)
			}
		}
	}
	if again {
		a.refreshPulls(spaceID)
	}
	a.pulls.mu.Lock()
	wanted := a.pulls.space(spaceID).mergedWanted
	a.pulls.mu.Unlock()
	if wanted && err == nil {
		a.readMerged(spaceID)
	}
}

func (a *App) MergedPRs(wt core.ID) (prs []forge.PR, errText string, loaded bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return nil, "", false
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	s.mergedWanted = true
	prs, errText, loaded = s.merged, s.mergedErr, s.mergedLoaded
	start := !s.mergedLoaded && !s.mergedLoading && a.tokenLocked(s.host) != ""
	a.pulls.mu.Unlock()
	if start {
		a.readMerged(sp.ID)
	}
	return prs, errText, loaded
}

func (a *App) readMerged(spaceID core.ID) {
	if a.noGitIn(spaceID) {
		return
	}
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(spaceID)
	token := a.tokenLocked(s.host)
	if s.mergedLoading || token == "" {
		a.pulls.mu.Unlock()
		return
	}
	s.mergedLoading = true
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, sp.Path)
	since := a.now().Add(-forge.MergedFor)
	a.background(func() {
		var prs []forge.PR
		repo, err := a.repoOf(dir)
		if err == nil {
			if !repo.Kind.Known() && repo.Host != "" {
				a.probeHost(repo.Host)
			}
			f := a.forgeFor(repo)
			var c forge.API
			if c, err = f.ClientWithToken(f.TokenOr(token)); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				prs, err = c.RecentlyMerged(ctx, repo, since)
				cancel()
			}
		}
		a.post(func() {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			s := a.pulls.space(spaceID)
			s.mergedLoading, s.mergedLoaded = false, true
			if err != nil {
				s.mergedErr = a.pullsReadFailed("the merged "+a.repoWords(repo).PRs, repo, err)
				return
			}
			s.merged, s.mergedErr = prs, ""
		})
	})
}

func (a *App) sawPRs(spaceID core.ID, list PRList) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if _, open := list.OfWork(w.Branch, w.PushTo().Here()); open && w.PR.Had != w.Branch {
			a.apply(a.now(), core.SawPR{WorktreeID: w.ID})
		}
	}
}

func (a *App) prSettled(spaceID core.ID, heads map[string]bool, now time.Time) {
	if len(heads) == 0 {
		return
	}
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	for _, w := range sp.Worktrees {
		if heads[w.Branch] {
			a.apply(now, core.PRSettled{WorktreeID: w.ID, At: now})
		}
	}
}

func (a *App) setPRWaits(spaceID core.ID, prs []forge.PR) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	waits := map[core.ID]core.PRWait{}
	for _, w := range sp.Worktrees {
		for _, pr := range prs {
			if pr.HeadRef != w.Branch || !pr.Open() {
				continue
			}
			waits[w.ID] = prWaitOf(pr, a.spaceWords(spaceID))
			break
		}
	}
	a.apply(a.now(), core.SetPRWaits{SpaceID: spaceID, Waits: waits})
}

func prWaitOf(pr forge.PR, words forge.Words) core.PRWait {
	w := core.PRWait{Number: pr.Number, Title: pr.Title, Head: pr.HeadOID, PRWords: coreWords(words)}
	w.Failed, w.ChecksUnread = pr.WaitFailed()
	w.Weak = pr.WaitWeak()
	return w
}

func (a *App) prWaitFromDetail(spaceID core.ID, d forge.Detail) {
	sp, ok := a.State.Space(spaceID)
	if !ok || !d.PR.Open() {
		return
	}
	waits := map[core.ID]core.PRWait{}
	changed := false
	for _, w := range sp.Worktrees {
		was, had := a.State.PRWaits[w.ID]
		if !had {
			continue
		}
		if w.Branch == d.PR.HeadRef && was.Number == d.PR.Number {
			was, changed = prWaitOf(d.PR, a.spaceWords(spaceID)), true
		}
		waits[w.ID] = was
	}
	if changed {
		a.apply(a.now(), core.SetPRWaits{SpaceID: spaceID, Waits: waits})
	}
}

func (a *App) openPRWorktrees(spaceID core.ID) []core.Worktree {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return nil
	}
	var out []core.Worktree
	for _, w := range sp.Worktrees {
		if w.PR.Number > 0 {
			out = append(out, w)
		}
	}
	return out
}

func (a *App) PRDetail(wt core.ID, number int) (forge.Detail, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok || number <= 0 {
		return forge.Detail{}, false
	}
	a.pulls.mu.Lock()
	e := a.pulls.space(sp.ID).entry(number)
	d, loaded := e.detail, e.loaded
	start := !e.loaded && !e.loading && e.err == "" && a.tokenLocked(a.pulls.space(sp.ID).host) != ""
	a.pulls.mu.Unlock()
	if start {
		a.refreshPRDetail(wt, number)
	}
	return d, loaded
}

func (a *App) PRDetailRead(wt core.ID, number int) forge.DetailRead {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return forge.DetailRead{}
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(sp.ID).entry(number)
	return forge.DetailRead{At: e.readAt, Reading: e.loading, Err: e.err}
}

func detailPollOf(d forge.Detail) time.Duration {
	if forge.StandingOf(d).Unsettled {
		return PRDetailHotPoll
	}
	return PRDetailPoll
}

func (a *App) readOpenPRIfOld(now time.Time) {
	wt, ok := a.State.ActiveWorktree()
	if !ok || wt.PR.Number <= 0 {
		return
	}
	sp, _, ok := a.spaceOfWorktree(wt.ID)
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	e := a.pulls.space(sp.ID).entry(wt.PR.Number)
	old := e.loaded && !e.loading && now.Sub(e.readAt) >= PRDetailHotPoll
	a.pulls.mu.Unlock()
	if old {
		a.refreshPRDetail(wt.ID, wt.PR.Number)
	}
}

func (a *App) pullsReadFailed(what string, repo forge.Repo, err error) string {
	if repo.Name == "" {
		return hostSentence("Could not read "+what, err)
	}
	return hostSentence("Could not read "+what+" of "+repo.String()+" on "+a.siteOf(repo), err)
}

func (a *App) PRDetailError(wt core.ID, number int) string {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return ""
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	return a.pulls.space(sp.ID).entry(number).err
}

func (a *App) refreshPRDetail(wt core.ID, number int) {
	if a.noGitAt(wt) {
		return
	}
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	e := s.entry(number)
	token := a.tokenLocked(s.host)
	if token == "" {
		a.pulls.mu.Unlock()
		return
	}
	if e.loading {
		e.again = true
		a.pulls.mu.Unlock()
		return
	}
	e.loading = true
	repo := s.list.Repo
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, sp.Path)
	a.background(func() {
		var err error
		if repo.Name == "" {
			repo, err = a.repoOf(dir)
		}
		var d forge.Detail
		if err == nil {
			f := a.forgeFor(repo)
			var c forge.API
			if c, err = f.ClientWithToken(f.TokenOr(token)); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				d, err = c.PRDetail(ctx, repo, number)
				if err == nil && f.isOther() {
					failedLogs(ctx, c, repo, d.Checks)
				}
				cancel()
			}
		}
		a.post(func() {
			a.pulls.mu.Lock()
			e := a.pulls.space(sp.ID).entry(number)
			e.loading = false
			again := e.again
			e.again = false
			if err != nil {
				e.err = hostSentence("Could not read "+a.repoWords(repo).Ref(number), err)
				if repo.Name != "" {
					e.err = hostSentence("Could not read "+a.repoWords(repo).Ref(number)+" on "+a.siteOf(repo), err)
				}
			} else {
				e.err = ""
				e.read, e.loaded, e.readAt = d, true, a.now()
				e.detail, e.sent = forge.Overlay(d, e.sent)
			}
			stale := err == nil && e.changesFor != d.PR.HeadOID
			a.pulls.mu.Unlock()
			if err == nil {
				a.prWaitFromDetail(sp.ID, d)
			}
			a.prDetailRead(sp.ID, number, err)
			if err == nil {
				a.checkShipMergeHead(sp.ID, number, d)
			}
			if err == nil && d.Stack != nil && len(d.Stack.Entries) >= 2 {
				a.probeStackFor(wt)
			}
			if stale {
				a.readPRChanges(wt, number, d.PR.BaseRef, d.PR.HeadOID)
			}
			if again {
				a.refreshPRDetail(wt, number)
			}
		})
	})
}

func (a *App) prSent(spaceID core.ID, number int, s forge.Sent) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(spaceID).entry(number)
	if !e.loaded {
		return
	}
	e.detail, e.sent = forge.Overlay(e.read, append(e.sent, s))
}

func (a *App) prSubmitted(spaceID core.ID, number int) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(spaceID).entry(number)
	if !e.loaded || len(e.sent) == 0 {
		return
	}
	e.detail, e.sent = forge.Overlay(e.read, forge.Submitted(e.sent))
}

func (a *App) PRChanges(wt core.ID, number int) (gitdiff.Changes, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return gitdiff.Changes{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(sp.ID).entry(number)
	return e.changes, e.changesOK
}

func (a *App) PRChangesError(wt core.ID, number int) string {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return ""
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	return a.pulls.space(sp.ID).entry(number).changesErr
}

func (a *App) PRInsights(wt core.ID, number int) (review.Insights, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return review.Insights{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(sp.ID).entry(number)
	return e.insights, e.insightsOK
}

func (a *App) readPRChanges(wt core.ID, number int, base, headOID string) {
	if a.noGitAt(wt) {
		return
	}
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	e := a.pulls.space(sp.ID).entry(number)
	repo := a.pulls.space(sp.ID).list.Repo
	if e.changesBusy {
		a.pulls.mu.Unlock()
		return
	}
	e.changesBusy, e.changesErr = true, ""
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, sp.Path)
	rules, gen := a.reviewRules(), a.rankGen
	a.background(func() {
		setup := rules.withSpace(a.Files, sp.Path)
		ctx, r := context.Background(), a.gitAt(dir)
		baseRef, headRef, err := gitdiff.FetchPR(ctx, r, number, a.headRef(repo, number), base, headOID)
		var ch gitdiff.Changes
		var ins review.Insights
		var in *rankInput
		if err == nil {
			ch, err = gitdiff.RangeChanges(ctx, r, baseRef, headRef)
		}
		if err == nil {
			in = rankRange(a.Files, ctx, r, dir, ch, baseRef, headRef)
			ins = in.rank(setup)
		}
		a.post(func() {
			pr := a.spaceWords(sp.ID).PR
			a.pulls.mu.Lock()
			e := a.pulls.space(sp.ID).entry(number)
			e.changesBusy = false
			if err != nil {
				e.err = hostSentence("Could not read the "+pr+"'s diff", err)
				e.changesErr = err.Error()
			} else {
				e.base, e.head = baseRef, headRef
				e.changes, e.changesOK, e.changesFor = ch, true, headOID
				e.insights, e.insightsOK, e.rank, e.rankedGen = ins, true, in, gen
				e.diffs = map[string]gitdiff.FileDiff{}
				e.reading = map[string]bool{}
			}
			a.pulls.mu.Unlock()
			if err == nil && gen < a.rankGen {
				a.rerank(sp.Path)
			}
		})
	})
}

func (a *App) PRDiff(wt core.ID, number int, path string) (gitdiff.FileDiff, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return gitdiff.FileDiff{}, false
	}
	a.pulls.mu.Lock()
	e := a.pulls.space(sp.ID).entry(number)
	d, have := e.diffs[path]
	start := !have && !e.reading[path] && e.changesOK
	if start {
		e.reading[path] = true
	}
	base, head := e.base, e.head
	a.pulls.mu.Unlock()
	if start {
		dir := expandHome(a.Files, sp.Path)
		a.background(func() {
			d, err := gitdiff.RangeDiff(context.Background(), a.gitAt(dir), base, head, path)
			a.post(func() {
				a.pulls.mu.Lock()
				e := a.pulls.space(sp.ID).entry(number)
				delete(e.reading, path)
				if err == nil && e.base == base && e.head == head {
					e.diffs[path] = d
				}
				a.pulls.mu.Unlock()
			})
		})
	}
	return d, have
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 120 {
		s = s[:117] + "…"
	}
	return s
}

func (a *App) readsInBackground() bool { return !a.State.Settings.PRNotifyOff }

func (a *App) tickPulls(now time.Time) {
	if !a.windowFocused && !a.readsInBackground() {
		return
	}
	var due []core.ID
	a.pulls.mu.Lock()
	for _, sp := range a.State.Spaces {
		if sp.NoGit {
			continue
		}
		if a.listDue(sp, now) {
			due = append(due, sp.ID)
		}
	}
	a.pulls.mu.Unlock()
	for _, id := range due {
		a.refreshPulls(id)
	}
	if a.windowFocused {
		a.readMergeRows(now)
	}
	sp, ok := a.activeSpace()
	if !ok || slices.Contains(due, sp.ID) || !a.windowFocused {
		return
	}
	wt, hasWT := a.State.ActiveWorktree()
	shipped := a.shippedPRInFront()
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	detailDue, shippedDue := false, false
	if hasWT && wt.PR.Number > 0 {
		e := s.entry(wt.PR.Number)
		detailDue = e.loaded && !e.loading && now.Sub(e.readAt) >= detailPollOf(e.detail)
	}
	if shipped > 0 && shipped != wt.PR.Number {
		e := s.entry(shipped)
		shippedDue = e.loaded && !e.loading && now.Sub(e.readAt) >= detailPollOf(e.detail)
	}
	a.pulls.mu.Unlock()
	if detailDue {
		a.refreshPRDetail(wt.ID, wt.PR.Number)
	}
	if shippedDue {
		a.refreshPRDetail(wt.ID, shipped)
	}
}

type mergeRowPR struct {
	wt core.ID
	n  int
}

func (a *App) mergeRowPRs() []mergeRowPR {
	var out []mergeRowPR
	for _, card := range a.State.Approvals {
		if !card.Open() {
			continue
		}
		for _, it := range card.Items {
			if it.Kind != core.KindMergePR {
				continue
			}
			sp, ok := a.State.Space(core.ID(it.Param("space")))
			n, _ := strconv.Atoi(it.Param("number"))
			if ok && len(sp.Worktrees) > 0 && n > 0 {
				out = append(out, mergeRowPR{wt: sp.Worktrees[0].ID, n: n})
			}
		}
	}
	return out
}

func (a *App) readMergeRows(now time.Time) {
	for _, m := range a.mergeRowPRs() {
		sp, _, ok := a.spaceOfWorktree(m.wt)
		if !ok {
			continue
		}
		a.pulls.mu.Lock()
		e := a.pulls.space(sp.ID).entry(m.n)
		due := e.loaded && !e.loading && now.Sub(e.readAt) >= detailPollOf(e.detail)
		a.pulls.mu.Unlock()
		if due {
			a.refreshPRDetail(m.wt, m.n)
		}
	}
}

func (a *App) shippedPRInFront() int {
	tab, ok := a.State.ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return 0
	}
	wt, ok := a.State.ActiveWorktree()
	if !ok {
		return 0
	}
	card, ok := a.State.ShipShown(wt.ID)
	if !ok {
		return 0
	}
	return card.ShipPR()
}

func (a *App) listDue(sp core.Space, now time.Time) bool {
	s := a.pulls.space(sp.ID)
	if !a.mayReadLocked(s.host) || len(sp.Worktrees) == 0 {
		return false
	}
	return !s.loading && (!s.loaded || now.Sub(s.list.ReadAt) >= a.pollOf(s))
}

func (a *App) pollOf(s *spacePulls) time.Duration {
	if s.hot && a.readsInBackground() {
		return PRHotPoll
	}
	return PRPoll
}

func (a *App) nextPullsPoll() (time.Time, bool) {
	if !a.windowFocused && !a.readsInBackground() {
		return time.Time{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	if !a.anyTokenLocked() {
		return time.Time{}, false
	}
	var t time.Time
	ok := false
	if wt, has := a.State.ActiveWorktree(); has && a.windowFocused {
		if sp, found := a.activeSpace(); found {
			for _, n := range []int{wt.PR.Number, a.shippedPRInFront()} {
				if n <= 0 {
					continue
				}
				if e, seen := a.pulls.space(sp.ID).byNumber[n]; seen && e.loaded && !e.loading {
					if w := e.readAt.Add(detailPollOf(e.detail)); !ok || w.Before(t) {
						t, ok = w, true
					}
				}
			}
		}
	}
	if a.windowFocused {
		for _, m := range a.mergeRowPRs() {
			sp, _, found := a.spaceOfWorktree(m.wt)
			if !found {
				continue
			}
			if e, seen := a.pulls.space(sp.ID).byNumber[m.n]; seen && e.loaded && !e.loading {
				if w := e.readAt.Add(detailPollOf(e.detail)); !ok || w.Before(t) {
					t, ok = w, true
				}
			}
		}
	}
	for _, sp := range a.State.Spaces {
		if sp.NoGit {
			continue
		}
		s, seen := a.pulls.bySpace[sp.ID]
		if len(sp.Worktrees) == 0 || !seen || !s.loaded || s.loading {
			continue
		}
		if w := s.list.ReadAt.Add(a.pollOf(s)); !ok || w.Before(t) {
			t, ok = w, true
		}
	}
	return t, ok
}

func (a *App) prAction(now time.Time, act core.PRAction) {
	a.prActionThen(now, act, nil)
}

func (a *App) prActionThen(now time.Time, act core.PRAction, then func(error)) {
	finish := func(err error) {
		if then != nil {
			then(err)
		}
	}
	actor, hand := a.actor, then == nil
	wrote, failed := prWrite(act.Kind)
	sp, wt, ok := a.spaceOfWorktree(act.WorktreeID)
	outside := !ok && act.WorktreeID == "" && act.Repo != ""
	if !ok && !outside {
		finish(fmt.Errorf("worktree %s not found", act.WorktreeID))
		return
	}
	var token string
	var repo forge.Repo
	var d forge.Detail
	var info forge.RepoInfo
	if outside {
		l, err := a.parseLink(act.Repo)
		if err != nil {
			finish(err)
			return
		}
		repo = l.Repo
		token = a.tokenOfRepo(repo)
		switch act.Kind {
		case core.PRRebaseStack, core.PRStackWith, core.PRUnstack:
			err := errors.New("a stack is changed from a space with the repository's clone: add " + repo.String() + " as a space first")
			a.refuse(act, err.Error())
			finish(err)
			return
		}
	} else {
		if act.Kind == core.PRRebaseStack {
			a.rebaseStackThen(now, sp, wt, act.Number, then)
			return
		}
		a.pulls.mu.Lock()
		s := a.pulls.space(sp.ID)
		token = a.tokenLocked(s.host)
		repo = s.list.Repo
		d = s.entry(act.Number).detail
		info = s.list.Info
		a.pulls.mu.Unlock()
	}
	w := a.repoWords(repo)
	if token == "" {
		a.refuse(act, a.notSignedIn(repo.Host))
		a.apply(now, core.AddNotice{Notice: a.signInNotice(repo.Host)})
		var err error = signedOut(a.notSignedIn(repo.Host))
		if failed != nil {
			err = counted(err, hostFailed(failed, hostWhy(err)))
			if hand {
				a.Analytics.Error(a.actorCtx(), err)
			}
		}
		finish(err)
		return
	}
	if !outside && d.PR.ID == "" && act.Kind != core.PRStackWith {
		a.refuse(act, "the "+w.PR+" is still loading")
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "The " + w.PR + " is still loading", Body: "Try again in a moment."}})
		finish(fmt.Errorf("%s %s is still loading; read it first", w.PR, w.Ref(act.Number)))
		return
	}
	c, err := a.forgeFor(repo).ClientWithToken(token)
	if err != nil {
		finish(err)
		return
	}
	busy := a.startBusy(act)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var err error
		if outside {
			d, err = c.PRDetail(ctx, repo, act.Number)
		}
		done := ""
		side := "RIGHT"
		if act.Side == core.SideOld {
			side = "LEFT"
		}
		body := act.Body
		if err == nil && len(act.Files) > 0 {
			body, err = uploadPosted(a, c, repo, act.Body, act.Files)
		}
		reviewID := ""
		if err == nil && act.Pending {
			reviewID = d.PendingReview
			if reviewID == "" {
				reviewID, err = c.StartReview(ctx, d.PR.ID)
			}
		}
		var sent *forge.Sent
		if err == nil {
			switch act.Kind {
			case core.PRComment:
				sent = &forge.Sent{Body: body}
				if act.Path == "" {
					sent.ID, err = c.Comment(ctx, d.PR.ID, body)
				} else {
					sent.Path, sent.Line, sent.StartLine, sent.Side = act.Path, act.Line, act.StartLine, side
					sent.ID, err = c.ReviewComment(ctx, d.PR.ID, reviewID, act.Path, act.Line, act.StartLine, side, body)
				}
			case core.PRReply:
				sent = &forge.Sent{Body: body, ThreadID: act.ThreadID}
				sent.ID, err = c.Reply(ctx, act.ThreadID, reviewID, body)
			case core.PRResolve:
				err = c.Resolve(ctx, act.ThreadID, act.Resolved)
			case core.PRStartReview:
				_, err = c.StartReview(ctx, d.PR.ID)
			case core.PRApprove:
				err = c.SubmitReview(ctx, d.PR.ID, d.PendingReview, "APPROVE", body)
				done = "Approved " + w.Ref(act.Number)
			case core.PRRequestChanges:
				err = c.SubmitReview(ctx, d.PR.ID, d.PendingReview, "REQUEST_CHANGES", body)
				done = "Requested changes on " + w.Ref(act.Number)
			case core.PRSubmitComment:
				err = c.SubmitReview(ctx, d.PR.ID, d.PendingReview, "COMMENT", body)
				done = "Review submitted on " + w.Ref(act.Number)
			case core.PRReady:
				err = c.ReadyForReview(ctx, d.PR.ID)
				done = w.Ref(act.Number) + " is ready for review"
			case core.PRToDraft:
				err = c.ConvertToDraft(ctx, d.PR.ID)
				done = w.Ref(act.Number) + " is a draft again"
			case core.PRMerge:
				done, err = a.mergePR(ctx, c, repo, d, act, info)
				if err == nil {
					a.post(func() { a.workLanded(a.now()) })
				}
			case core.PRAutoMerge:
				err = c.EnableAutoMerge(ctx, d.PR.ID, act.Method, mergeText(act), act.Head)
				done = w.Ref(act.Number) + " merges by itself once it can"
			case core.PRAutoMergeOff:
				err = c.DisableAutoMerge(ctx, d.PR.ID)
				done = "Auto-merge is disabled for " + w.Ref(act.Number)
			case core.PRUpdateBranch:
				err = c.UpdateBranch(ctx, d.PR.ID, d.PR.HeadOID)
				done = "Updated the branch of " + w.Ref(act.Number)
			case core.PRStackWith:
				a.pulls.mu.Lock()
				list := a.pulls.space(sp.ID).list
				a.pulls.mu.Unlock()
				err = stackOn(ctx, c, list, act.Parent, act.Number)
				done = w.Ref(act.Number) + " is stacked on " + w.Ref(act.Parent)
			case core.PRRequestReview:
				err = c.RequestReviewers(ctx, repo, act.Number, act.Reviewers)
				done = "Asked " + core.AndList(act.Reviewers) + " to review " + w.Ref(act.Number) + " again"
			case core.PRClose:
				if strings.TrimSpace(body) != "" {
					sent = &forge.Sent{Body: body}
					sent.ID, err = c.Comment(ctx, d.PR.ID, body)
				}
				if err == nil {
					err = c.ClosePR(ctx, d.PR.ID)
					done = "Closed " + w.Ref(act.Number)
				}
			case core.PRReopen:
				err = c.ReopenPR(ctx, d.PR.ID)
				done = "Reopened " + w.Ref(act.Number)
			case core.PREdit:
				err = c.EditPR(ctx, d.PR.ID, forge.PREdit{Title: act.Change.Title, Body: act.Change.Body, Base: act.Change.Base})
				done = editedWords(w.Ref(act.Number), act.Change)
			case core.PRUnstack:
				if d.Stack == nil {
					err = fmt.Errorf("%s is not in a stack", w.Ref(act.Number))
				} else {
					err = c.Unstack(ctx, repo, d.Stack.Number)
					done = "Unstacked"
				}
			}
		}
		why := hostWhy(err)
		err = hostRefused(prActionWhat(act.Kind, w.Ref(act.Number)), a.whyRefused(ctx, c, repo, err))
		if err != nil && failed != nil {
			err = counted(err, hostFailed(failed, why))
		}
		a.post(func() {
			defer a.acting(actor)()
			busy(err != nil)
			now := a.now()
			switch {
			case err != nil:
				if hand {
					a.Analytics.Error(a.actorCtx(), err)
				}
			case wrote != nil:
				a.count(wrote)
			}
			switch {
			case err != nil:
			case outside:
			case sent != nil:
				sent.Author, sent.At = d.Viewer, now
				if act.Pending {
					sent.Pending, sent.Review = true, reviewID
				}
				a.prSent(sp.ID, act.Number, *sent)
			case act.Kind == core.PRApprove || act.Kind == core.PRRequestChanges || act.Kind == core.PRSubmitComment:
				a.prSubmitted(sp.ID, act.Number)
			}
			if err != nil {
				a.refuse(act, err.Error())
				title := w.Site + " refused the action"
				var ge *forge.Error
				if errors.As(err, &ge) && ge.SAML {
					title = "Single sign-on required"
				}
				n := core.Notice{Retry: act}
				hostFailedNotice(&n, title, err)
				a.apply(now, core.AddNotice{Notice: n})
			} else if act.Kind == core.PRClose {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: done, Body: "Its branch " + d.PR.HeadRef + " stays.", Info: true, Until: now.Add(core.PRCloseUndoFor),
					Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.PRAction{WorktreeID: act.WorktreeID, Repo: act.Repo, Number: act.Number, Kind: core.PRReopen}}}}})
			} else if done != "" {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: done, Info: true}})
			}
			finish(err)
			list := act.Kind == core.PRMerge || act.Kind == core.PRReady || act.Kind == core.PRToDraft || act.Kind == core.PRApprove || act.Kind == core.PRRequestChanges || act.Kind == core.PRStackWith || act.Kind == core.PRUnstack || act.Kind == core.PRRequestReview || act.Kind == core.PRClose || act.Kind == core.PRReopen || act.Kind == core.PREdit
			a.settle(now, "pr:"+repo.String()+"#"+strconv.Itoa(act.Number), func() {
				a.rereadPages(repo, act.Number)
				if outside {
					return
				}
				a.refreshPRDetail(wt.ID, act.Number)
				if list {
					a.refreshPulls(sp.ID)
				}
			})
		})
	})
}

func prActionWhat(k core.PRActionKind, ref string) string {
	switch k {
	case core.PRMerge:
		return "the merge of " + ref
	case core.PRAutoMerge:
		return "auto-merge of " + ref
	case core.PRAutoMergeOff:
		return "turning off auto-merge of " + ref
	case core.PRClose:
		return "closing " + ref
	case core.PRReopen:
		return "reopening " + ref
	case core.PRReady:
		return "marking " + ref + " ready for review"
	case core.PRToDraft:
		return "turning " + ref + " into a draft"
	case core.PRUpdateBranch:
		return "the update of " + ref + "'s branch"
	case core.PRRequestReview:
		return "the review request on " + ref
	case core.PRComment, core.PRReply:
		return "the comment on " + ref
	case core.PRApprove, core.PRRequestChanges, core.PRSubmitComment, core.PRStartReview:
		return "the review of " + ref
	case core.PRStackWith, core.PRUnstack, core.PRRebaseStack:
		return "the change to " + ref + "'s stack"
	}
	return "the change to " + ref
}

func (a *App) mergePR(ctx context.Context, c forge.API, repo forge.Repo, d forge.Detail, act core.PRAction, info forge.RepoInfo) (string, error) {
	method := act.Method
	w := a.repoWords(repo)
	if d.Stack == nil || len(d.Stack.Entries) < 2 {
		if err := c.Merge(ctx, d.PR.ID, method, mergeText(act), act.Head); err != nil {
			return "", err
		}
		return "Merged " + w.Ref(d.PR.Number), nil
	}
	uuid, done, err := c.MergeStackUpTo(ctx, repo, d.PR.Number, method)
	if err != nil {
		return "", err
	}
	below := 0
	for _, e := range d.Stack.Entries {
		if e.Number != d.PR.Number && e.State == "OPEN" && e.Position < positionOf(d.Stack, d.PR.Number) {
			below++
		}
	}
	msg := "Merged " + w.Ref(d.PR.Number)
	if below > 0 {
		msg = fmt.Sprintf("Merged the stack up to %s (%d %s)", w.Ref(d.PR.Number), below+1, w.PRs)
	}
	if done {
		return msg, nil
	}
	poll := a.GitHub.MergePoll
	if poll == 0 {
		poll = 2 * time.Second
	}
	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("the merge is still running on %s; check the %s", w.Site, w.PR)
		case <-time.After(poll):
		}
		status, message, err := c.MergeStatus(ctx, repo, d.PR.Number, uuid)
		if err != nil {
			return "", err
		}
		switch status {
		case "merged":
			return msg, nil
		case "failed", "error":
			if message == "" {
				message = w.Site + " could not merge the stack"
			}
			return "", errors.New(message)
		}
	}
}

func mergeText(act core.PRAction) forge.CommitText {
	return forge.CommitText{Headline: act.Title, Body: act.Body}
}

func positionOf(st *forge.Stack, number int) int {
	for _, e := range st.Entries {
		if e.Number == number {
			return e.Position
		}
	}
	return 0
}

func (a *App) CreatePRDefaults(wt core.ID) (CreatePRInfo, bool) {
	sp, w, ok := a.spaceOfWorktree(wt)
	if !ok {
		return CreatePRInfo{}, false
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	list := s.list
	reviewers, haveReviewers := s.reviewers, s.reviewersK
	token := a.tokenLocked(s.host)
	readReviewers := !haveReviewers && token != "" && list.Repo.Name != ""
	if readReviewers {
		s.reviewersK = true
	}
	if s.defaults == nil {
		s.defaults = map[core.ID]*prDefaults{}
	}
	e, ok := s.defaults[wt]
	if !ok {
		e = &prDefaults{}
		s.defaults[wt] = e
	}
	info, loaded := e.info, e.loaded
	readDefaults := !e.loading && (!loaded || a.now().Sub(e.readAt) >= CreatePRDefaultsFor)
	if readDefaults {
		e.loading = true
	}
	a.pulls.mu.Unlock()
	if readReviewers {
		repo := list.Repo
		a.background(func() {
			f := a.forgeFor(repo)
			c, err := f.ClientWithToken(f.TokenOr(token))
			if err != nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			logins, _ := c.Collaborators(ctx, repo)
			cancel()
			a.post(func() {
				a.pulls.mu.Lock()
				a.pulls.space(sp.ID).reviewers = logins
				a.pulls.mu.Unlock()
			})
		})
	}
	if readDefaults {
		dir := expandHome(a.Files, w.Path)
		branch, target := w.Branch, pushTarget(w, w.Branch)
		a.background(func() {
			info := readPRDefaults(context.Background(), a.gitAt(dir), branch, target, list)
			a.post(func() {
				a.pulls.mu.Lock()
				defer a.pulls.mu.Unlock()
				e.info, e.loaded, e.loading, e.readAt = info, true, false, a.now()
			})
		})
	}
	info.Reviewers = reviewers
	return info, loaded
}

func readPRDefaults(ctx context.Context, r git.Repo, branch string, target gitdiff.Target, list PRList) CreatePRInfo {
	info := CreatePRInfo{Base: list.Info.DefaultBranch}
	if info.Base == "" {
		info.Base = "main"
	}
	owner := ""
	if (core.PushTarget{Remote: target.Remote}).Here() {
		owner = list.Repo.Owner
	}
	for _, pr := range list.PRs {
		if pr.HeadIs(branch, owner) {
			info.Existing = pr.Number
		}
	}
	var heads []string
	for _, pr := range list.PRs {
		if pr.HeadRef != branch && pr.HeadRef != "" {
			heads = append(heads, pr.HeadRef)
		}
	}
	if near, ok := gitdiff.Stacked(ctx, r, heads); ok {
		info.Base = near
	}
	info.Pushed = gitdiff.OnRemote(ctx, r, target)
	subjects, _ := gitdiff.CommitSubjects(ctx, r, "refs/remotes/origin/"+info.Base, "HEAD")
	info.Commits = subjects
	switch len(subjects) {
	case 0:
		info.Title = strings.ReplaceAll(branch, "-", " ")
	case 1:
		info.Title = subjects[0]
	default:
		info.Title = strings.ReplaceAll(branch, "-", " ")
		var b strings.Builder
		for _, s := range subjects {
			b.WriteString("- " + s + "\n")
		}
		info.Body = b.String()
	}
	return info
}

func (a *App) prHead(ctx context.Context, c forge.API, dir string, repo forge.Repo, target gitdiff.Target) (string, string, error) {
	there, err := a.remoteRepo(dir, target.Remote)
	if err != nil || sameRepo(there, repo) {
		return target.Branch, "", nil
	}
	facts, err := c.Repository(ctx, there)
	if err != nil {
		return "", "", fmt.Errorf("%s did not answer about %s, where the branch is pushed: %w", a.repoWords(repo).Site, there, err)
	}
	return target.Branch, facts.ID, nil
}

func (a *App) createPR(now time.Time, req core.CreatePR) {
	a.createPRThen(now, req, nil)
}

func (a *App) createPRThen(now time.Time, req core.CreatePR, then func(number int, url, left string, err error)) {
	sp, wt, ok := a.spaceOfWorktree(req.WorktreeID)
	if !ok {
		if then != nil {
			then(0, "", "", errors.New("the worktree is gone"))
		}
		return
	}
	finish := a.startBusy(req)
	a.createBegin(now, wt, req)
	actor := a.actor
	fail := func(why error) {
		a.createEnd(wt.ID)
		a.refuse(req, why.Error())
		finish(true)
		if then != nil {
			then(0, "", "", why)
		}
	}
	failed := func(err error) error {
		err = counted(err, hostFailed(func(u *reportpb.Usage) { u.CodeHost.PullRequests.Created.Failed++ }, hostWhy(err)))
		if then == nil {
			a.Analytics.Error(a.actorCtx(), err)
		}
		return err
	}
	var run func(now time.Time, looked bool)
	run = func(now time.Time, looked bool) {
		if req.Push && !looked {
			a.createStep(now, wt.ID, CreateStepPush, core.StepDone, "Pushed")
		}
		if a.createCancelled(wt.ID) {
			fail(errors.New(core.PRCreateCancelled))
			return
		}
		a.pulls.mu.Lock()
		ghToken := a.pulls.token
		list := a.pulls.space(sp.ID).list
		a.pulls.mu.Unlock()
		token := ghToken
		if list.Repo.Host != "" || list.Repo.Kind.Known() {
			token = a.forgeFor(list.Repo).TokenOr(ghToken)
		}
		if f := a.forgeForHost(cmp.Or(list.Repo.Host, "github.com")); token == "" && !f.Auth().Checked {
			if looked {
				fail(failed(signedOut("bento is still looking for the " + f.Words().Site + " sign-in on " + oswords.Say("this Mac") + ". Try again in a moment, or sign in here.")))
				return
			}
			a.background(func() {
				a.tokenOnceLooked(context.Background(), f)
				a.post(func() { run(a.now(), true) })
			})
			return
		}
		if token == "" {
			fail(failed(signedOut(a.notSignedIn(list.Repo.Host))))
			if then == nil {
				a.apply(now, core.AddNotice{Notice: a.signInNotice(list.Repo.Host)})
			}
			return
		}
		dir := expandHome(a.Files, sp.Path)
		wtDir := expandHome(a.Files, wt.Path)
		target := pushTarget(wt, wt.Branch)
		w := a.spaceWords(sp.ID)
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			repo, info := list.Repo, list.Info
			var err error
			if repo.Name == "" {
				repo, err = a.repoOf(dir)
			}
			var c forge.API
			if err == nil {
				f := a.forgeFor(repo)
				c, err = f.ClientWithToken(f.TokenOr(ghToken))
			}
			if err == nil && info.ID == "" {
				info, _, _, err = c.ListPRs(ctx, repo)
			}
			if err == nil && req.Head == "" {
				req.Head, req.HeadRepoID, err = a.prHead(ctx, c, wtDir, repo, target)
			}
			body := req.Body
			var missing []string
			var missErr error
			stopped := false
			if err == nil && len(req.Attachments) > 0 {
				upCtx, stop := context.WithCancel(context.Background())
				if a.createStoppable(wt.ID, stop) {
					n := len(req.Attachments)
					body, missing, missErr = a.uploadAttachments(upCtx, c, repo, wtDir, body, req.Attachments, func(i int, name string) {
						a.createStep(a.now(), wt.ID, CreateStepUpload, core.StepNow, uploadingName(name, w.Site, i, n))
						a.redraw()
					})
					a.createStep(a.now(), wt.ID, CreateStepUpload, core.StepDone, "Uploaded "+plural(n-len(missing), "file", "files"))
				}
				stop()
			}
			var number int
			var url string
			if err == nil {
				if a.createSending(a.now(), wt.ID) {
					a.redraw()
					number, url, err = c.CreatePR(ctx, info.ID, req.Base, cmp.Or(req.Head, wt.Branch), req.HeadRepoID, req.Title, body, req.Draft)
				} else {
					stopped = true
				}
			}
			err = hostRefused("the "+w.PR, err)
			var revErr, stackErr error
			if err == nil {
				revErr = hostRefused("the review request from "+strings.Join(req.Reviewers, ", "), c.RequestReviewers(ctx, repo, number, req.Reviewers))
			}
			if err == nil && req.StackOn > 0 {
				stacked := list
				stacked.Repo = repo
				stackErr = hostRefused("the stack on "+w.Ref(req.StackOn), stackOn(ctx, c, stacked, req.StackOn, number))
			}
			a.post(func() {
				defer a.acting(actor)()
				now := a.now()
				if stopped {
					fail(errors.New(core.PRCreateCancelled))
					return
				}
				if err != nil {
					fail(failed(err))
					if then == nil {
						n := core.Notice{Retry: core.CreatePR{WorktreeID: req.WorktreeID, Base: req.Base, Title: req.Title, Body: req.Body, Draft: req.Draft, Reviewers: req.Reviewers, Attachments: req.Attachments}}
						hostFailedNotice(&n, "Could not create the "+w.PR, err)
						a.apply(now, core.AddNotice{Notice: n})
					}
					return
				}
				a.createEnd(wt.ID)
				finish(false)
				if req.Head == "" || req.Head == wt.Branch {
					a.apply(now, core.SawPR{WorktreeID: wt.ID})
				}
				a.count(func(u *reportpb.Usage) { u.CodeHost.PullRequests.Created.Ok++ })
				a.Analytics.PullRequestOpened()
				a.apply(now, core.DropPRDraft{WorktreeID: wt.ID})
				if then != nil {
					if len(missing) > 0 {
						a.apply(now, missingAttachmentsNotice(w, wt.ID, number, req.Title, missing, missErr))
					}
					a.refreshPulls(sp.ID)
					then(number, url, prLeft(w, req, revErr, stackErr, missing), nil)
					return
				}
				body := url
				if revErr != nil {
					body = "Reviewers were not requested. " + hostSaid(revErr)
				}
				if stackErr != nil {
					a.apply(now, core.AddNotice{Notice: core.Notice{
						Title: "Created " + w.Ref(number) + ", but " + w.Site + " refused the stack", Body: hostSaid(stackErr),
						Retry: core.PRAction{WorktreeID: wt.ID, Number: number, Kind: core.PRStackWith, Parent: req.StackOn},
					}})
				} else if len(missing) > 0 {
					a.apply(now, missingAttachmentsNotice(w, wt.ID, number, req.Title, missing, missErr))
				} else {
					a.apply(now, core.AddNotice{Notice: core.Notice{
						Title: "Created " + w.PR + " " + w.Ref(number), Body: body, Info: true,
						Open: core.OpenPR{WorktreeID: wt.ID, Number: number, Title: req.Title}, OpenLabel: "Open",
					}})
				}
				a.refreshPulls(sp.ID)
			})
		})
	}
	if req.Push {
		a.runPush(now, wt.ID, pushOptions{forPR: true}, func(now time.Time) { run(now, false) }, func(time.Time) {
			if a.createCancelled(wt.ID) {
				fail(errors.New(core.PRCreateCancelled))
				return
			}
			fail(errors.New("the push did not go through"))
		})
		return
	}
	run(now, false)
}

func (a *App) OpenURL(url string) {
	a.pulls.mu.Lock()
	if d := a.pulls.auth.Device; d != nil && url == d.VerificationURI {
		a.pulls.loginOpened = true
	}
	a.pulls.mu.Unlock()
	if l, err := a.parseLink(url); err == nil && l.Pull {
		a.Analytics.CountBy(cmp.Or(a.actor, analytics.You), func(u *reportpb.Usage) { u.CodeHost.PullRequests.OpenedOnWeb++ })
	}
	if a.GitHub.OpenURL != nil && url != "" {
		_ = a.GitHub.OpenURL(url)
	}
}

func (a *App) refreshDuePulls() {
	sp, ok := a.activeSpace()
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	due := s.loaded && !s.loading && a.now().Sub(s.list.ReadAt) >= PRPoll
	a.pulls.mu.Unlock()
	if due {
		a.refreshPulls(sp.ID)
	}
}

func (a *App) activeSpace() (core.Space, bool) {
	return a.State.Space(a.State.ActiveSpaceID)
}

func (a *App) rebaseStack(now time.Time, sp core.Space, wt core.Worktree, number int) {
	a.rebaseStackThen(now, sp, wt, number, nil)
}

func (a *App) rebaseStackThen(now time.Time, sp core.Space, wt core.Worktree, number int, then func(error)) {
	if then == nil {
		then = func(error) {}
	}
	a.pulls.mu.Lock()
	d := a.pulls.space(sp.ID).entry(number).detail
	a.pulls.mu.Unlock()
	w := a.spaceWords(sp.ID)
	if d.Stack == nil || len(d.Stack.Entries) < 2 {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not a stack", Body: w.Ref(number) + " is not part of a stack."}})
		then(fmt.Errorf("%s is not part of a stack", w.Ref(number)))
		return
	}
	var branches []string
	for _, e := range d.Stack.Entries {
		if e.State == "OPEN" {
			branches = append(branches, e.HeadRef)
		}
	}
	if len(branches) == 0 {
		then(fmt.Errorf("no %s of %s's stack is open", w.PR, w.Ref(number)))
		return
	}
	checkedOut := map[string]string{}
	for _, w := range sp.Worktrees {
		for _, b := range branches {
			if w.Branch == b {
				checkedOut[b] = hostPaths(wt.RemEnv, expandHome(a.Files, w.Path))
			}
		}
	}
	cmd := gitdiff.RebaseStackLine(a.State.MachineName(wt.RemEnv), d.Stack.Base, branches, checkedOut)
	at := a.State.WorktreePlace(wt)
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		a.finishStacks(context.Background(), sp.ID, wt, at, dir)
		a.post(func() { a.runRebaseStack(a.now(), sp, wt, cmd, d.Stack.Base, branches, then) })
	})
}

func (a *App) runRebaseStack(now time.Time, sp core.Space, wt core.Worktree, cmd, base string, branches []string, then func(error)) {
	dir := expandHome(a.Files, wt.Path)
	a.openTaskOr(now, wt.ID, "Rebase stack", cmd, func(time.Time) {
		a.background(func() {
			pushed, gone := gitdiff.StackGoneOnOrigin(context.Background(), a.realAt(dir), branches)
			a.post(func() {
				now := a.now()
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Stack rebased", Body: gitdiff.StackRebasedWords(base, pushed, gone), Info: true}})
				for _, w := range sp.Worktrees {
					a.refreshIfLoaded(w.ID)
				}
				a.refreshPulls(sp.ID)
				then(nil)
			})
		})
	}, func(time.Time) {
		then(errors.New("the rebase of the stack stopped: its task tab says why"))
	})
}

const stackReplayProbe = "git replay -h >/dev/null 2>&1 || [ $? -eq 129 ] || { git version; exit 3; }"

const stackNoReplay = 3

func (a *App) stackReplayWhy(ctx context.Context, dir string, at core.Place) string {
	if !at.FoldersOnThisMac() || a.TaskShell == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, stackProbeFor)
	defer cancel()
	out, err := a.TaskShell(ctx, spawn.Cmd{Path: a.loginShell(), Args: []string{"-lc", stackReplayProbe}, Dir: dir, Env: append(a.Files.Environ(), a.ExtraEnv...)})
	if code, ok := spawn.ExitCodeOf(err); !ok || code != stackNoReplay {
		return ""
	}
	version := ""
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "git version "); ok {
			version = v
		}
	}
	if version == "" {
		return ""
	}
	return core.RebaseStackNeedsGit(at.Name, version)
}

type stackProbes struct {
	mu sync.Mutex
	m  map[string]*stackProbe
}

type stackProbe struct {
	done chan struct{}
	why  string
}

func (a *App) stackProbeKey(place string) string {
	path := ""
	for _, kv := range a.ExtraEnv {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	return place + "\x00" + a.loginShell() + "\x00" + path
}

func (a *App) stackReplayWhyOnce(ctx context.Context, dir string, at core.Place) string {
	key := a.stackProbeKey(at.Name)
	a.stackProbes.mu.Lock()
	p, asked := a.stackProbes.m[key]
	if !asked {
		if a.stackProbes.m == nil {
			a.stackProbes.m = map[string]*stackProbe{}
		}
		p = &stackProbe{done: make(chan struct{})}
		a.stackProbes.m[key] = p
	}
	a.stackProbes.mu.Unlock()
	if asked {
		select {
		case <-p.done:
			return p.why
		case <-ctx.Done():
			return ""
		}
	}
	p.why = a.stackReplayWhy(ctx, dir, at)
	close(p.done)
	return p.why
}

func (a *App) stackWhyKnown(place string) string {
	a.stackProbes.mu.Lock()
	p := a.stackProbes.m[a.stackProbeKey(place)]
	a.stackProbes.mu.Unlock()
	if p == nil {
		return ""
	}
	select {
	case <-p.done:
		return p.why
	default:
		return ""
	}
}

func (a *App) probeStackFor(wtID core.ID) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	at := a.State.WorktreePlace(wt)
	a.stackProbes.mu.Lock()
	_, asked := a.stackProbes.m[a.stackProbeKey(at.Name)]
	a.stackProbes.mu.Unlock()
	if asked {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		if why := a.stackReplayWhyOnce(context.Background(), dir, at); why != "" {
			a.post(func() { a.readFreshness(wtID) })
		}
	})
}

func MacTaskShell(ctx context.Context, c spawn.Cmd) ([]byte, error) {
	out, _, err := c.OutputContext(ctx)
	return out, err
}

const stackProbeFor = 20 * time.Second

func shellQuoteApp(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func prLeft(w forge.Words, req core.CreatePR, revErr, stackErr error, missing []string) string {
	var left []string
	if len(missing) > 0 {
		left = append(left, w.Site+" did not take "+strings.Join(missing, ", ")+": they wait on a notice with Try Again")
	}
	var refused hostRefusal
	if revErr != nil {
		if errors.As(revErr, &refused) {
			left = append(left, revErr.Error())
		} else {
			left = append(left, "couldn't request review from "+strings.Join(req.Reviewers, ", ")+": "+revErr.Error())
		}
	}
	if stackErr != nil {
		if errors.As(stackErr, &refused) {
			left = append(left, stackErr.Error())
		} else {
			left = append(left, fmt.Sprintf("couldn't stack it on %s: %s", w.Ref(req.StackOn), stackErr))
		}
	}
	return strings.Join(left, "; ")
}

func missingAttachmentsNotice(w forge.Words, wtID core.ID, number int, title string, missing []string, why error) core.AddNotice {
	return core.AddNotice{Notice: core.Notice{
		Title: fmt.Sprintf("%s %s created, %s missing", upperFirst(w.PR), w.Ref(number), plural(len(missing), "attachment", "attachments")),
		Body:  errSentence(why),
		Retry: core.AttachToPR{WorktreeID: wtID, Number: number, Paths: missing},
		Open:  core.OpenPR{WorktreeID: wtID, Number: number, Title: title}, OpenLabel: "Open",
	}}
}

func stackOn(ctx context.Context, c forge.API, list PRList, parent, child int) error {
	var p *forge.PR
	for i := range list.PRs {
		if list.PRs[i].Number == parent {
			p = &list.PRs[i]
		}
	}
	switch {
	case p == nil:
		return fmt.Errorf("#%d is not an open pull request", parent)
	case p.Stack == nil:
		_, err := c.CreateStack(ctx, list.Repo, []int{parent, child})
		return err
	case p.Stack.Position != p.Stack.Size:
		return fmt.Errorf("#%d is not the top of its stack", parent)
	}
	return c.AddToStack(ctx, list.Repo, p.Stack.Number, []int{child})
}

func (a *App) uploadAttachments(parent context.Context, c forge.API, repo forge.Repo, dir, body string, paths []string, progress func(i int, name string)) (string, []string, error) {
	fsys := a.Files
	site := a.forgeFor(repo).Words().Site
	up := c
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	var missing []string
	var first error
	id, err := up.RepoID(ctx, repo)
	if err != nil {
		return body, paths, err
	}
	urls := map[string]string{}
	for i, p := range paths {
		if progress != nil {
			progress(i+1, filepath.Base(p))
		}
		u, err := up.UploadAttachment(worktreeFiles{fsys, dir}, ctx, id, filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			missing = append(missing, p)
			if first == nil {
				first = hostRefused(filepath.Base(p), err)
				var r hostRefusal
				if !errors.As(first, &r) {
					first = fmt.Errorf("%s did not take %s: %w", site, filepath.Base(p), err)
				}
			}
			continue
		}
		urls[p] = u
	}
	return forge.PlaceAttachments(body, paths, urls), missing, first
}

func (a *App) attachToPR(now time.Time, req core.AttachToPR) {
	sp, wt, ok := a.spaceOfWorktree(req.WorktreeID)
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	repo := a.pulls.space(sp.ID).list.Repo
	token := a.tokenLocked(repo.Host)
	a.pulls.mu.Unlock()
	if token == "" {
		a.apply(now, core.AddNotice{Notice: a.signInNotice(repo.Host)})
		return
	}
	dir, wtDir := expandHome(a.Files, sp.Path), expandHome(a.Files, wt.Path)
	w := a.spaceWords(sp.ID)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var err error
		if repo.Name == "" {
			repo, err = a.repoOf(dir)
		}
		var c forge.API
		if err == nil {
			f := a.forgeFor(repo)
			c, err = f.ClientWithToken(f.TokenOr(token))
		}
		var body string
		if err == nil {
			body, err = c.PRBody(ctx, repo, req.Number)
		}
		var missing []string
		if err == nil {
			var missErr error
			body, missing, missErr = a.uploadAttachments(context.Background(), c, repo, wtDir, body, req.Paths, nil)
			if len(missing) < len(req.Paths) {
				err = c.UpdatePRBody(ctx, repo, req.Number, body)
			}
			if err == nil {
				err = missErr
			}
		}
		a.post(func() {
			now := a.now()
			if err != nil {
				if len(missing) == 0 {
					missing = req.Paths
				}
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title: fmt.Sprintf("%s: %s still missing", w.Ref(req.Number), plural(len(missing), "attachment", "attachments")), Body: sentenceCase(hostWords("the upload", err)),
					Retry: core.AttachToPR{WorktreeID: req.WorktreeID, Number: req.Number, Paths: missing},
				}})
				return
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title: fmt.Sprintf("%s has its %s now", w.Ref(req.Number), plural(len(req.Paths), "attachment", "attachments")), Info: true,
				Until: now.Add(DoneNoticeFor), Open: core.OpenPR{WorktreeID: wt.ID, Number: req.Number}, OpenLabel: "Open",
			}})
			a.refreshPRDetail(wt.ID, req.Number)
		})
	})
}

func (a *App) executeRequestReview(it core.ApprovalItem, done rowDone) {
	p := it.Params
	repo, known := a.repoParam(p)
	sp, ok := a.State.Space(core.ID(p["space"]))
	if !known && !ok {
		done.onErr(errors.New("the space is gone"))
		return
	}
	rerequested := func(u *reportpb.Usage) { u.CodeHost.PullRequests.ReviewRerequested.Failed++ }
	token := ""
	if known {
		if token = a.tokenOfRepo(repo); token == "" {
			done.onErr(a.notSignedInTo(repo.Host, rerequested))
			return
		}
	}
	n, _ := strconv.Atoi(p["number"])
	logins := core.ReviewersOf(it)
	space := core.ID(p["space"])
	actor := a.actor
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var err error
		if !known {
			if repo, err = a.remoteRepo(expandHome(a.Files, sp.Path), "origin"); err != nil {
				err = fmt.Errorf("%s has no %s repository bento can tell: %w", sp.Name, a.spaceWords(sp.ID).Site, err)
			} else if token = a.tokenOfRepo(repo); token == "" {
				err = a.notSignedInTo(repo.Host, rerequested)
			}
		}
		var c forge.API
		if err == nil {
			f := a.forgeFor(repo)
			c, err = f.ClientWithToken(f.TokenOr(token))
		}
		if err == nil {
			why := func(*reportpb.Usage) {}
			if err = c.RequestReviewers(ctx, repo, n, logins); err != nil {
				why = hostWhy(err)
			}
			if err = hostRefused("the review request", a.whyRefused(ctx, c, repo, err)); err != nil {
				err = counted(err, hostFailed(rerequested, why))
			}
		}
		a.post(func() {
			defer a.acting(actor)()
			a.postedOn(space, repo, n)
			if err != nil {
				done.onErr(err)
				return
			}
			a.count(func(u *reportpb.Usage) { u.CodeHost.PullRequests.ReviewRerequested.Ok++ })
			done(rowResult{Out: map[string]string{"url": a.forgeFor(repo).PRURL(repo, n)}})
		})
	})
}

func editedWords(ref string, ch core.PRChange) string {
	var parts []string
	if ch.Title != nil {
		parts = append(parts, "title")
	}
	if ch.Body != nil {
		parts = append(parts, "description")
	}
	if ch.Base != nil {
		if len(parts) == 0 {
			return ref + " now merges into " + *ch.Base
		}
		parts = append(parts, "base ("+*ch.Base+")")
	}
	return "Changed the " + core.AndList(parts) + " of " + ref
}

func (a *App) BaseCompare(wt core.ID, number int, base string) (forge.Comparison, string) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok || strings.TrimSpace(base) == "" {
		return forge.Comparison{}, "no such branch"
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	e := s.entry(number)
	d, repo := e.detail, s.list.Repo
	token := a.tokenLocked(repo.Host)
	key := base + "@" + d.PR.HeadOID
	if e.compares == nil {
		e.compares = map[string]*baseCompare{}
	}
	if c, ok := e.compares[key]; ok {
		a.pulls.mu.Unlock()
		if c.busy {
			return forge.Comparison{}, "reading"
		}
		return c.cmp, c.err
	}
	if token == "" || d.PR.ID == "" {
		a.pulls.mu.Unlock()
		return forge.Comparison{}, a.notSignedIn(repo.Host)
	}
	e.compares[key] = &baseCompare{busy: true}
	a.pulls.mu.Unlock()
	head := cmp.Or(d.PR.HeadOID, d.PR.HeadRef)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c, err := a.forgeFor(repo).ClientWithToken(token)
		var got forge.Comparison
		if err == nil {
			got, err = c.Compare(ctx, repo, base, head)
		}
		a.post(func() {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			c := &baseCompare{cmp: got}
			if err != nil {
				w := a.repoWords(repo)
				c.err = w.Site + " can't compare " + base + " with this " + w.PR + ": is it a branch of " + repo.String() + "?"
			}
			a.pulls.space(sp.ID).entry(number).compares[key] = c
		})
	})
	return forge.Comparison{}, "reading"
}
