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

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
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
	FindToken         func(host string) (string, github.TokenSource)
	Keychain          github.Keychain
	RepoOf            func(dir string) (github.Repo, error)
	RemoteRepo        func(dir, remote string) (github.Repo, error)
	CloneURL          func(repo github.Repo) string
	OpenURL           func(url string) error
	HTTP              *http.Client
	Client            func(token string) github.API
	MergePoll         time.Duration
	LoginPoll         time.Duration
}

type (
	AuthState    = github.AuthState
	PRList       = github.PRList
	CreatePRInfo = github.CreatePRInfo
)

type prEntry struct {
	detail      github.Detail
	read        github.Detail
	sent        []github.Sent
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
	diffs       map[string]gitdiff.FileDiff
	reading     map[string]bool
	insights    review.Insights
	insightsOK  bool
	rank        *rankInput
	rankedGen   int
}

type spacePulls struct {
	list                                      PRList
	loaded                                    bool
	loading                                   bool
	again                                     bool
	byNumber                                  map[int]*prEntry
	hot                                       bool
	reviewers                                 []string
	reviewersK                                bool
	defaults                                  map[core.ID]*prDefaults
	merged                                    []github.PR
	mergedErr                                 string
	mergedWanted, mergedLoaded, mergedLoading bool
}

type prDefaults struct {
	info    CreatePRInfo
	readAt  time.Time
	loaded  bool
	loading bool
}

const CreatePRDefaultsFor = 10 * time.Second

type pullsCache struct {
	mu       sync.Mutex
	bySpace  map[core.ID]*spacePulls
	auth     AuthState
	token    string
	checking bool
	loginGen int
	creating map[core.ID]*prCreateRun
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

func (a *App) client(token string) github.API {
	if a.GitHub.Client != nil {
		return a.GitHub.Client(token)
	}
	return &github.Client{Token: token, API: a.GitHub.API, Web: a.GitHub.Web, Uploads: a.GitHub.Uploads, HTTP: a.GitHub.HTTP}
}

func (a *App) repoOf(dir string) (github.Repo, error) {
	if a.GitHub.RepoOf != nil {
		return a.GitHub.RepoOf(dir)
	}
	if !worktree.GitAt(a.Files, dir) {
		return github.Repo{}, errors.New(dir + " has no git")
	}
	u, err := a.remoteURLOf(dir, "origin")
	if err != nil {
		return github.Repo{}, fmt.Errorf("no origin remote in %s", dir)
	}
	return github.ParseRemote(u)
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

func (a *App) checkToken() {
	find := a.GitHub.FindToken
	if find == nil {
		find = func(host string) (string, github.TokenSource) { return github.FindToken(a.Files, host) }
	}
	a.background(func() {
		tok, src := find("github.com")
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
			case err != nil && errors.Is(err, github.ErrUnauthorized):
				st.Err = "The " + string(src) + " token was rejected. Sign in again."
				tok = ""
			case err != nil:
				st.LoggedIn = true
				st.Err = err.Error()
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
				} else {
					a.pulls.auth.Device = &dc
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

func (a *App) pollLogin(gen int, c github.API, dc github.DeviceCode) {
	deadline := a.now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	interval := dc.Interval
	for a.now().Before(deadline) {
		every := github.Interval(interval)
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
		if errors.Is(err, github.ErrPending) {
			continue
		}
		var login string
		if err == nil {
			if serr := a.GitHub.Keychain.Set("github.com", tok); serr != nil {
				err = fmt.Errorf("signed in, but the token could not be saved: %w", serr)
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
			a.pulls.auth.Device = nil
			if err != nil && tok == "" {
				a.pulls.auth.Err = loginError(err)
				a.pulls.mu.Unlock()
				return
			}
			a.pulls.auth = AuthState{Checked: true, LoggedIn: true, Login: login, Source: github.SourceKeychain}
			if err != nil {
				a.pulls.auth.Err = err.Error()
			}
			a.pulls.token = tok
			a.pulls.mu.Unlock()
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed in to GitHub", Body: "as " + login, Info: true}})
			a.refreshAllPulls()
			a.readAllMerged()
			a.startSignedIn(login)
		})
		return
	}
	a.post(func() {
		a.pulls.mu.Lock()
		if gen == a.pulls.loginGen {
			a.pulls.auth.Device = nil
			a.pulls.auth.Err = loginError(github.ErrExpired)
		}
		a.pulls.mu.Unlock()
	})
}

func loginError(err error) string {
	switch {
	case errors.Is(err, github.ErrDenied):
		return "The login was cancelled on GitHub."
	case errors.Is(err, github.ErrExpired):
		return "The code expired. Start the login again."
	}
	return "Login failed: " + err.Error()
}

func (a *App) CancelLogin() {
	a.pulls.mu.Lock()
	a.pulls.loginGen++
	a.pulls.auth.Device = nil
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
	_ = a.GitHub.Keychain.Delete("github.com")
	switch src {
	case github.SourceGH:
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Signed out here", Body: "The token came from gh; run `gh auth logout` to forget it there. The app will use it again after a restart."}})
	case github.SourceEnv:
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
	start := !s.loaded && !s.loading && a.pulls.token != ""
	a.pulls.mu.Unlock()
	if start {
		a.refreshPulls(sp.ID)
	}
	return list, loaded
}

func (a *App) PRForBranch(wt core.ID) (github.PR, bool) {
	sp, w, ok := a.spaceOfWorktree(wt)
	if !ok {
		return github.PR{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[sp.ID]
	if !ok {
		return github.PR{}, false
	}
	for _, pr := range s.list.PRs {
		if pr.HeadRef == w.Branch {
			return pr, true
		}
	}
	return github.PR{}, false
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
	if token == "" {
		a.pulls.mu.Unlock()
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
			list.Repo = repo
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			list.Info, list.PRs, list.Viewer, err = a.client(token).ListPRs(ctx, repo)
			if err == nil {
				gradeChecks(ctx, a.client(token), repo, list.PRs)
				news = readPRNews(ctx, a.client(token), repo, mem, list)
			}
			cancel()
		}
		if err != nil {
			list.Err = err.Error()
			var ge *github.Error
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

func readPRNews(ctx context.Context, c github.API, repo github.Repo, mem core.PRSpaceMemory, list PRList) *prRead {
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

func gradeChecks(ctx context.Context, c github.API, repo github.Repo, prs []github.PR) {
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
				prs[i].ChecksSummary.Unread = err.Error()
			}
		}
		return
	}
	for i := range prs {
		if cs, ok := graded[prs[i].Number]; ok {
			github.GradeChecks(&prs[i], cs)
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
	}
	unauthorized := errors.Is(err, github.ErrUnauthorized)
	if unauthorized {
		a.pulls.token = ""
		a.pulls.auth = AuthState{Checked: true, Err: "GitHub rejected the token. Sign in again."}
	}
	branches := map[string]bool{}
	if sp, ok := a.State.Space(spaceID); ok {
		for _, w := range sp.Worktrees {
			branches[w.Branch] = true
		}
	}
	a.pulls.mu.Unlock()
	if err == nil {
		a.setPRWaits(spaceID, list.PRs)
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

func (a *App) MergedPRs(wt core.ID) (prs []github.PR, errText string, loaded bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return nil, "", false
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	s.mergedWanted = true
	prs, errText, loaded = s.merged, s.mergedErr, s.mergedLoaded
	start := !s.mergedLoaded && !s.mergedLoading && a.pulls.token != ""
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
	token := a.pulls.token
	if s.mergedLoading || token == "" {
		a.pulls.mu.Unlock()
		return
	}
	s.mergedLoading = true
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, sp.Path)
	since := a.now().Add(-github.MergedFor)
	a.background(func() {
		var prs []github.PR
		repo, err := a.repoOf(dir)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			prs, err = a.client(token).RecentlyMerged(ctx, repo, since)
			cancel()
		}
		a.post(func() {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			s := a.pulls.space(spaceID)
			s.mergedLoading, s.mergedLoaded = false, true
			if err != nil {
				s.mergedErr = err.Error()
				return
			}
			s.merged, s.mergedErr = prs, ""
		})
	})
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

func (a *App) setPRWaits(spaceID core.ID, prs []github.PR) {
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
			waits[w.ID] = prWaitOf(pr)
			break
		}
	}
	a.apply(a.now(), core.SetPRWaits{SpaceID: spaceID, Waits: waits})
}

func prWaitOf(pr github.PR) core.PRWait {
	w := core.PRWait{Number: pr.Number, Title: pr.Title, Head: pr.HeadOID}
	w.Failed, w.ChecksUnread = pr.WaitFailed()
	w.Weak = pr.WaitWeak()
	return w
}

func (a *App) prWaitFromDetail(spaceID core.ID, d github.Detail) {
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
			was, changed = prWaitOf(d.PR), true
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

func (a *App) PRDetail(wt core.ID, number int) (github.Detail, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok || number <= 0 {
		return github.Detail{}, false
	}
	a.pulls.mu.Lock()
	e := a.pulls.space(sp.ID).entry(number)
	d, loaded := e.detail, e.loaded
	start := !e.loaded && !e.loading && e.err == "" && a.pulls.token != ""
	a.pulls.mu.Unlock()
	if start {
		a.refreshPRDetail(wt, number)
	}
	return d, loaded
}

func (a *App) PRDetailRead(wt core.ID, number int) github.DetailRead {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return github.DetailRead{}
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(sp.ID).entry(number)
	return github.DetailRead{At: e.readAt, Reading: e.loading, Err: e.err}
}

func detailPollOf(d github.Detail) time.Duration {
	if github.StandingOf(d).Unsettled {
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
	token := a.pulls.token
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
		var d github.Detail
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			d, err = a.client(token).PRDetail(ctx, repo, number)
			cancel()
		}
		a.post(func() {
			a.pulls.mu.Lock()
			e := a.pulls.space(sp.ID).entry(number)
			e.loading = false
			again := e.again
			e.again = false
			if err != nil {
				e.err = err.Error()
			} else {
				e.err = ""
				e.read, e.loaded, e.readAt = d, true, a.now()
				e.detail, e.sent = github.Overlay(d, e.sent)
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
			if stale {
				a.readPRChanges(wt, number, d.PR.BaseRef, d.PR.HeadOID)
			}
			if again {
				a.refreshPRDetail(wt, number)
			}
		})
	})
}

func (a *App) prSent(spaceID core.ID, number int, s github.Sent) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(spaceID).entry(number)
	if !e.loaded {
		return
	}
	e.detail, e.sent = github.Overlay(e.read, append(e.sent, s))
}

func (a *App) prSubmitted(spaceID core.ID, number int) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	e := a.pulls.space(spaceID).entry(number)
	if !e.loaded || len(e.sent) == 0 {
		return
	}
	e.detail, e.sent = github.Overlay(e.read, github.Submitted(e.sent))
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
	if e.changesBusy {
		a.pulls.mu.Unlock()
		return
	}
	e.changesBusy = true
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, sp.Path)
	rules, gen := a.reviewRules(), a.rankGen
	a.background(func() {
		setup := rules.withSpace(a.Files, sp.Path)
		ctx, r := context.Background(), a.gitAt(dir)
		baseRef, headRef, err := gitdiff.FetchPR(ctx, r, number, base, headOID)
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
			a.pulls.mu.Lock()
			e := a.pulls.space(sp.ID).entry(number)
			e.changesBusy = false
			if err != nil {
				e.err = "Could not read the pull request's diff: " + err.Error()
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
	if a.pulls.token == "" || len(sp.Worktrees) == 0 {
		return false
	}
	s := a.pulls.space(sp.ID)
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
	if a.pulls.token == "" {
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
	sp, wt, ok := a.spaceOfWorktree(act.WorktreeID)
	if !ok {
		finish(fmt.Errorf("worktree %s not found", act.WorktreeID))
		return
	}
	if act.Kind == core.PRRebaseStack {
		a.rebaseStackThen(now, sp, wt, act.Number, then)
		return
	}
	a.pulls.mu.Lock()
	token := a.pulls.token
	s := a.pulls.space(sp.ID)
	repo := s.list.Repo
	e := s.entry(act.Number)
	d := e.detail
	info := s.list.Info
	a.pulls.mu.Unlock()
	if token == "" {
		a.refuse(act, "not signed in to GitHub")
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not signed in to GitHub", Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}})
		finish(errors.New("not signed in to GitHub"))
		return
	}
	if d.PR.ID == "" && act.Kind != core.PRStackWith {
		a.refuse(act, "the pull request is still loading")
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "The pull request is still loading", Body: "Try again in a moment."}})
		finish(fmt.Errorf("pull request #%d is still loading; read it first", act.Number))
		return
	}
	c := a.client(token)
	busy := a.startBusy(act)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var err error
		done := ""
		side := "RIGHT"
		if act.Side == core.SideOld {
			side = "LEFT"
		}
		body := act.Body
		if len(act.Files) > 0 {
			body, err = uploadPosted(a, c, repo, act.Body, act.Files)
		}
		reviewID := ""
		if err == nil && act.Pending {
			reviewID = d.PendingReview
			if reviewID == "" {
				reviewID, err = c.StartReview(ctx, d.PR.ID)
			}
		}
		var sent *github.Sent
		if err == nil {
			switch act.Kind {
			case core.PRComment:
				sent = &github.Sent{Body: body}
				if act.Path == "" {
					sent.ID, err = c.Comment(ctx, d.PR.ID, body)
				} else {
					sent.Path, sent.Line, sent.StartLine, sent.Side = act.Path, act.Line, act.StartLine, side
					sent.ID, err = c.ReviewComment(ctx, d.PR.ID, reviewID, act.Path, act.Line, act.StartLine, side, body)
				}
			case core.PRReply:
				sent = &github.Sent{Body: body, ThreadID: act.ThreadID}
				sent.ID, err = c.Reply(ctx, act.ThreadID, reviewID, body)
			case core.PRResolve:
				err = c.Resolve(ctx, act.ThreadID, act.Resolved)
			case core.PRStartReview:
				_, err = c.StartReview(ctx, d.PR.ID)
			case core.PRApprove:
				err = c.SubmitReview(ctx, d.PR.ID, d.PendingReview, "APPROVE", body)
				done = fmt.Sprintf("Approved #%d", act.Number)
			case core.PRRequestChanges:
				err = c.SubmitReview(ctx, d.PR.ID, d.PendingReview, "REQUEST_CHANGES", body)
				done = fmt.Sprintf("Requested changes on #%d", act.Number)
			case core.PRSubmitComment:
				err = c.SubmitReview(ctx, d.PR.ID, d.PendingReview, "COMMENT", body)
				done = fmt.Sprintf("Review submitted on #%d", act.Number)
			case core.PRReady:
				err = c.ReadyForReview(ctx, d.PR.ID)
				done = fmt.Sprintf("#%d is ready for review", act.Number)
			case core.PRToDraft:
				err = c.ConvertToDraft(ctx, d.PR.ID)
				done = fmt.Sprintf("#%d is a draft again", act.Number)
			case core.PRMerge:
				done, err = a.mergePR(ctx, c, repo, d, act, info)
			case core.PRAutoMerge:
				err = c.EnableAutoMerge(ctx, d.PR.ID, act.Method, mergeText(act), act.Head)
				done = fmt.Sprintf("#%d merges by itself once it can", act.Number)
			case core.PRAutoMergeOff:
				err = c.DisableAutoMerge(ctx, d.PR.ID)
				done = fmt.Sprintf("Auto-merge is disabled for #%d", act.Number)
			case core.PRUpdateBranch:
				err = c.UpdateBranch(ctx, d.PR.ID, d.PR.HeadOID)
				done = fmt.Sprintf("Updated the branch of #%d", act.Number)
			case core.PRStackWith:
				a.pulls.mu.Lock()
				list := a.pulls.space(sp.ID).list
				a.pulls.mu.Unlock()
				err = stackOn(ctx, c, list, act.Parent, act.Number)
				done = fmt.Sprintf("#%d is stacked on #%d", act.Number, act.Parent)
			case core.PRRequestReview:
				err = c.RequestReviewers(ctx, repo, act.Number, act.Reviewers)
				done = fmt.Sprintf("Asked %s to review #%d again", core.AndList(act.Reviewers), act.Number)
			case core.PRUnstack:
				if d.Stack == nil {
					err = fmt.Errorf("#%d is not in a stack", act.Number)
				} else {
					err = c.Unstack(ctx, repo, d.Stack.Number)
					done = "Unstacked"
				}
			}
		}
		a.post(func() {
			busy(err != nil)
			now := a.now()
			switch {
			case err != nil:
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
				title := "GitHub refused the action"
				var ge *github.Error
				if errors.As(err, &ge) && ge.SAML {
					title = "Single sign-on required"
				}
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: err.Error(), Retry: act}})
			} else if done != "" {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: done, Info: true}})
			}
			finish(err)
			a.refreshPRDetail(wt.ID, act.Number)
			if act.Kind == core.PRMerge || act.Kind == core.PRReady || act.Kind == core.PRToDraft || act.Kind == core.PRApprove || act.Kind == core.PRRequestChanges || act.Kind == core.PRStackWith || act.Kind == core.PRUnstack || act.Kind == core.PRRequestReview {
				a.refreshPulls(sp.ID)
			}
		})
	})
}

func (a *App) mergePR(ctx context.Context, c github.API, repo github.Repo, d github.Detail, act core.PRAction, info github.RepoInfo) (string, error) {
	method := act.Method
	if d.Stack == nil || len(d.Stack.Entries) < 2 {
		if err := c.Merge(ctx, d.PR.ID, method, mergeText(act), act.Head); err != nil {
			return "", err
		}
		return fmt.Sprintf("Merged #%d", d.PR.Number), nil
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
	msg := fmt.Sprintf("Merged #%d", d.PR.Number)
	if below > 0 {
		msg = fmt.Sprintf("Merged the stack up to #%d (%d pull requests)", d.PR.Number, below+1)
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
			return "", fmt.Errorf("the merge is still running on GitHub; check the pull request")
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
				message = "GitHub could not merge the stack"
			}
			return "", errors.New(message)
		}
	}
}

func mergeText(act core.PRAction) github.CommitText {
	return github.CommitText{Headline: act.Title, Body: act.Body}
}

func positionOf(st *github.Stack, number int) int {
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
	token := a.pulls.token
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
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			logins, _ := a.client(token).Collaborators(ctx, repo)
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
	for _, pr := range list.PRs {
		if pr.HeadRef == branch {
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

func (a *App) prHead(ctx context.Context, c github.API, dir string, repo github.Repo, target gitdiff.Target) (string, string, error) {
	there, err := a.remoteRepo(dir, target.Remote)
	if err != nil || sameRepo(there, repo) {
		return target.Branch, "", nil
	}
	facts, err := c.Repository(ctx, there)
	if err != nil {
		return "", "", fmt.Errorf("GitHub did not answer about %s, where the branch is pushed: %w", there, err)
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
	fail := func(reason string) {
		a.createEnd(wt.ID)
		a.refuse(req, reason)
		finish(true)
		if then != nil {
			then(0, "", "", errors.New(reason))
		}
	}
	run := func(now time.Time) {
		if req.Push {
			a.createStep(now, wt.ID, CreateStepPush, core.StepDone, "Pushed")
		}
		if a.createCancelled(wt.ID) {
			fail(core.PRCreateCancelled)
			return
		}
		a.pulls.mu.Lock()
		token := a.pulls.token
		list := a.pulls.space(sp.ID).list
		a.pulls.mu.Unlock()
		if token == "" {
			fail("not signed in to GitHub")
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not signed in to GitHub", Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}})
			return
		}
		dir := expandHome(a.Files, sp.Path)
		wtDir := expandHome(a.Files, wt.Path)
		target := pushTarget(wt, wt.Branch)
		c := a.client(token)
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			repo, info := list.Repo, list.Info
			var err error
			if info.ID == "" || (repo.Name == "" && len(req.Attachments) > 0) || req.Head == "" {
				if repo.Name == "" {
					repo, err = a.repoOf(dir)
				}
				if err == nil && info.ID == "" {
					info, _, _, err = c.ListPRs(ctx, repo)
				}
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
					body, missing, missErr = uploadAttachments(a.Files, upCtx, c, repo, wtDir, body, req.Attachments, func(i int, name string) {
						a.createStep(a.now(), wt.ID, CreateStepUpload, core.StepNow, uploadingName(name, i, n))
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
			var revErr, stackErr error
			if err == nil {
				revErr = c.RequestReviewers(ctx, repo, number, req.Reviewers)
			}
			if err == nil && req.StackOn > 0 {
				stacked := list
				stacked.Repo = repo
				stackErr = stackOn(ctx, c, stacked, req.StackOn, number)
			}
			a.post(func() {
				now := a.now()
				if stopped {
					fail(core.PRCreateCancelled)
					return
				}
				if err != nil {
					fail(err.Error())
					if then == nil {
						a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create the pull request", Body: err.Error(), Retry: core.CreatePR{WorktreeID: req.WorktreeID, Base: req.Base, Title: req.Title, Body: req.Body, Draft: req.Draft, Reviewers: req.Reviewers, Attachments: req.Attachments}}})
					}
					return
				}
				a.createEnd(wt.ID)
				finish(false)
				a.apply(now, core.DropPRDraft{WorktreeID: wt.ID})
				if then != nil {
					if len(missing) > 0 {
						a.apply(now, missingAttachmentsNotice(wt.ID, number, req.Title, missing, missErr))
					}
					a.refreshPulls(sp.ID)
					then(number, url, prLeft(req, revErr, stackErr, missing), nil)
					return
				}
				body := url
				if revErr != nil {
					body = "Reviewers were not requested: " + revErr.Error()
				}
				if stackErr != nil {
					a.apply(now, core.AddNotice{Notice: core.Notice{
						Title: fmt.Sprintf("Created #%d, but GitHub refused the stack", number), Body: stackErr.Error(),
						Retry: core.PRAction{WorktreeID: wt.ID, Number: number, Kind: core.PRStackWith, Parent: req.StackOn},
					}})
				} else if len(missing) > 0 {
					a.apply(now, missingAttachmentsNotice(wt.ID, number, req.Title, missing, missErr))
				} else {
					a.apply(now, core.AddNotice{Notice: core.Notice{
						Title: fmt.Sprintf("Created pull request #%d", number), Body: body, Info: true,
						Open: core.OpenPR{WorktreeID: wt.ID, Number: number, Title: req.Title}, OpenLabel: "Open",
					}})
				}
				a.refreshPulls(sp.ID)
			})
		})
	}
	if req.Push {
		a.runPush(now, wt.ID, pushOptions{forPR: true}, run, func(time.Time) {
			if a.createCancelled(wt.ID) {
				fail(core.PRCreateCancelled)
				return
			}
			fail("the push did not go through")
		})
		return
	}
	run(now)
}

func (a *App) OpenURL(url string) {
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
	if d.Stack == nil || len(d.Stack.Entries) < 2 {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not a stack", Body: fmt.Sprintf("#%d is not part of a stack.", number)}})
		then(fmt.Errorf("#%d is not part of a stack", number))
		return
	}
	var branches []string
	for _, e := range d.Stack.Entries {
		if e.State == "OPEN" {
			branches = append(branches, e.HeadRef)
		}
	}
	if len(branches) == 0 {
		then(fmt.Errorf("no pull request of #%d's stack is open", number))
		return
	}
	checkedOut := map[string]string{}
	for _, w := range sp.Worktrees {
		for _, b := range branches {
			if w.Branch == b {
				checkedOut[b] = expandHome(a.Files, w.Path)
			}
		}
	}
	script := gitdiff.RebaseStackScript(d.Stack.Base, branches, checkedOut)
	cmd := "sh -c " + shellQuoteApp(script)
	a.openTaskOr(now, wt.ID, "Rebase stack", cmd, func(now time.Time) {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Stack rebased", Body: fmt.Sprintf("%d branches on %s, pushed.", len(branches), d.Stack.Base), Info: true}})
		for _, w := range sp.Worktrees {
			a.refreshIfLoaded(w.ID)
		}
		a.refreshPulls(sp.ID)
		then(nil)
	}, func(time.Time) { then(errors.New("the rebase of the stack stopped: its task tab says why")) })
}

func shellQuoteApp(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func prLeft(req core.CreatePR, revErr, stackErr error, missing []string) string {
	var left []string
	if len(missing) > 0 {
		left = append(left, "GitHub did not take "+strings.Join(missing, ", ")+": they wait on a notice with Try Again")
	}
	if revErr != nil {
		left = append(left, "couldn't request review from "+strings.Join(req.Reviewers, ", ")+": "+revErr.Error())
	}
	if stackErr != nil {
		left = append(left, fmt.Sprintf("couldn't stack it on #%d: %s", req.StackOn, stackErr))
	}
	return strings.Join(left, "; ")
}

func missingAttachmentsNotice(wtID core.ID, number int, title string, missing []string, why error) core.AddNotice {
	return core.AddNotice{Notice: core.Notice{
		Title: fmt.Sprintf("Pull request #%d created, %s missing", number, plural(len(missing), "attachment", "attachments")),
		Body:  why.Error(),
		Retry: core.AttachToPR{WorktreeID: wtID, Number: number, Paths: missing},
		Open:  core.OpenPR{WorktreeID: wtID, Number: number, Title: title}, OpenLabel: "Open",
	}}
}

func stackOn(ctx context.Context, c github.API, list PRList, parent, child int) error {
	var p *github.PR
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

func uploadAttachments(fsys files.FS, parent context.Context, c github.API, repo github.Repo, dir, body string, paths []string, progress func(i int, name string)) (string, []string, error) {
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
		u, err := "", insideWorktree(fsys, dir, filepath.FromSlash(p))
		if err == nil {
			u, err = up.UploadAttachment(fsys, ctx, id, filepath.Join(dir, filepath.FromSlash(p)))
		}
		if err != nil {
			missing = append(missing, p)
			if first == nil {
				first = fmt.Errorf("GitHub did not take %s: %w", filepath.Base(p), err)
			}
			continue
		}
		urls[p] = u
	}
	return github.PlaceAttachments(body, paths, urls), missing, first
}

func (a *App) attachToPR(now time.Time, req core.AttachToPR) {
	sp, wt, ok := a.spaceOfWorktree(req.WorktreeID)
	if !ok {
		return
	}
	a.pulls.mu.Lock()
	token := a.pulls.token
	repo := a.pulls.space(sp.ID).list.Repo
	a.pulls.mu.Unlock()
	if token == "" {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not signed in to GitHub", Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}})
		return
	}
	dir, wtDir := expandHome(a.Files, sp.Path), expandHome(a.Files, wt.Path)
	c := a.client(token)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var err error
		if repo.Name == "" {
			repo, err = a.repoOf(dir)
		}
		var body string
		if err == nil {
			body, err = c.PRBody(ctx, repo, req.Number)
		}
		var missing []string
		if err == nil {
			var missErr error
			body, missing, missErr = uploadAttachments(a.Files, context.Background(), c, repo, wtDir, body, req.Paths, nil)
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
					Title: fmt.Sprintf("#%d: %s still missing", req.Number, plural(len(missing), "attachment", "attachments")), Body: err.Error(),
					Retry: core.AttachToPR{WorktreeID: req.WorktreeID, Number: req.Number, Paths: missing},
				}})
				return
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{
				Title: fmt.Sprintf("#%d has its %s now", req.Number, plural(len(req.Paths), "attachment", "attachments")), Info: true,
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
	token := a.currentToken()
	if token == "" {
		done.onErr(errors.New("not signed in to GitHub"))
		return
	}
	n, _ := strconv.Atoi(p["number"])
	logins := core.ReviewersOf(it)
	c := a.client(token)
	space := core.ID(p["space"])
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var err error
		if !known {
			if repo, err = a.remoteRepo(expandHome(a.Files, sp.Path), "origin"); err != nil {
				err = fmt.Errorf("%s has no GitHub repository bento can tell: %w", sp.Name, err)
			}
		}
		if err == nil {
			err = c.RequestReviewers(ctx, repo, n, logins)
		}
		a.post(func() {
			a.postedOn(space, n)
			if err != nil {
				done.onErr(err)
				return
			}
			done(rowResult{})
		})
	})
}
