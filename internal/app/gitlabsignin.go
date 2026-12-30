package app

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/gitlab"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const (
	githubTokenService = "bento GitHub"
	gitlabTokenService = "bento GitLab"
)

type tokenStore interface {
	Get(host string) (string, error)
	Set(host, token string) error
	Delete(host string) error
}

func (a *App) githubKeychain() tokenStore {
	old := a.GitHub.Keychain
	if old.Files == nil {
		old.Files = a.Files
	}
	if old.Service == "" {
		old.Service = githubTokenService
	}
	if old.Dir != "" {
		return old
	}
	return systemTokens{service: githubTokenService, store: a.secrets(), old: old}
}

func (a *App) gitlabKeychain() tokenStore {
	old := github.Keychain{Files: a.Files, Dir: a.GitHub.Keychain.Dir, Service: gitlabTokenService}
	if a.GitHub.Keychain.Dir != "" {
		return old
	}
	return systemTokens{service: gitlabTokenService, store: a.secrets(), old: old}
}

func (a *App) GitLabTokenStore() string {
	if a.GitHub.Keychain.Dir != "" {
		return filepath.Join(a.GitHub.Keychain.Dir, "gitlab-<host>.token")
	}
	return a.secrets().where()
}

type systemTokens struct {
	service string
	store   secretStore
	old     github.Keychain
}

func (t systemTokens) svc() string {
	return cmp.Or(t.service, gitlabTokenService)
}

func (t systemTokens) Get(host string) (string, error) {
	svc := t.svc()
	v, err := t.store.find(svc, host)
	if err == nil && v != "" {
		return v, nil
	}
	v, oldErr := t.old.Get(host)
	if oldErr != nil || v == "" {
		return "", errNoSecret
	}
	if t.store.add(svc, host, v) == nil && t.store.where() != "Keychain" {
		_ = t.old.Delete(host)
	}
	return v, nil
}

func (t systemTokens) Set(host, token string) error {
	return t.store.add(t.svc(), host, token)
}

func (t systemTokens) Delete(host string) error {
	_ = t.old.Delete(host)
	return t.store.remove(t.svc(), host)
}

func (a *App) Host(worktreeID core.ID) forge.HostView {
	sp, _, ok := a.spaceOfWorktree(worktreeID)
	if !ok {
		return forge.GitHubView
	}
	f := a.forgeForSpace(sp.ID)
	if f.Host == "" && !f.Kind.Known() {
		if sp.ForgeHost == "" {
			return forge.GitHubView
		}
		f = a.forgeForHost(sp.ForgeHost)
	}
	return f.View()
}

func (a *App) GitLabSignIns() []forge.HostSignIn {
	hosts := append([]string{"gitlab.com"}, a.gitlabHosts()...)
	out := make([]forge.HostSignIn, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, a.hostSignIn(h))
	}
	return out
}

func (a *App) hostSignIn(h string) forge.HostSignIn {
	a.forgeForHost(h).Token()
	a.pulls.mu.Lock()
	running := a.pulls.host(h).glabCancel != nil
	a.pulls.mu.Unlock()
	return forge.HostSignIn{Host: h, Auth: a.HostAuth(h), GlabInstalled: a.glabInstalled, GlabRunning: running}
}

func (a *App) GitLabAdd() forge.GitLabAdd { return a.gitlabAdd.add }

type gitlabAddRun struct {
	add forge.GitLabAdd
	gen int
}

func (a *App) SignInWithToken(address, token string) {
	host := cmp.Or(core.GitLabHostOf(address), "gitlab.com")
	token = strings.TrimSpace(token)
	listed := host == "gitlab.com" || a.resolveHost(host).Kind == forge.KindGitLab
	a.gitlabAdd.gen++
	gen := a.gitlabAdd.gen
	if listed {
		a.gitlabAdd.add = forge.GitLabAdd{}
		a.pulls.mu.Lock()
		h := a.pulls.host(host)
		h.checking, h.auth.Err = true, ""
		a.pulls.mu.Unlock()
	} else {
		a.gitlabAdd.add = forge.GitLabAdd{Host: host, Checking: true}
	}
	kc := a.gitlabKeychain()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		login, err := a.connectGitLab(host, token).Viewer(ctx)
		cancel()
		var saveErr error
		if err == nil {
			saveErr = kc.Set(host, token)
		}
		a.post(func() {
			why := ""
			switch {
			case errors.Is(err, forge.ErrUnauthorized):
				why = host + " rejected the token: check it has the api scope and hasn't expired."
			case err != nil:
				why = "Could not reach " + host + ": " + said.Of(err)
			}
			if gen == a.gitlabAdd.gen {
				a.gitlabAdd.add = forge.GitLabAdd{}
				if why != "" && !listed {
					a.gitlabAdd.add = forge.GitLabAdd{Host: host, Err: why}
				}
			}
			if why != "" {
				if listed {
					a.pulls.mu.Lock()
					h := a.pulls.host(host)
					h.checking = false
					h.auth, h.token = AuthState{Checked: true, Err: why}, ""
					a.pulls.mu.Unlock()
				}
				a.signInFailed(err)
				return
			}
			a.pulls.mu.Lock()
			h := a.pulls.host(host)
			h.checking = false
			h.auth = AuthState{Checked: true, LoggedIn: true, Login: login, Source: forge.SourceKeychain}
			h.token = token
			if saveErr != nil {
				h.auth.Err = secretFailed("Signed in, but the token could not be saved in the Keychain", saveErr)
			}
			a.pulls.mu.Unlock()
			a.apply(a.now(), core.SetHostKind{Host: host, Kind: core.ForgeGitLab})
			a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.CodeHostSignIn.SignedIn.Gitlab++ })
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed in to GitLab", Body: "as " + login + " on " + host, Info: true, Row: a.signedInRow(host)}})
			a.refreshPullsOn(host)
		})
	})
}

func (a *App) connectGitLab(host, token string) forge.API {
	if a.Forges.Client != nil {
		return a.Forges.Client(host, token)
	}
	return gitlab.Provider{}.Connect(forge.Connection{Host: host, Token: token, Machine: oswords.Say("this Mac")})
}

const glabTimeout = 10 * time.Minute

func (a *App) SignInWithGlab(host string) {
	host = cmp.Or(core.GitLabHostOf(host), "gitlab.com")
	ctx, cancel := context.WithCancel(context.Background())
	a.pulls.mu.Lock()
	h := a.pulls.host(host)
	if h.glabCancel != nil {
		a.pulls.mu.Unlock()
		cancel()
		return
	}
	h.glabCancel, h.glabStopped, h.auth.Err = cancel, false, ""
	a.pulls.mu.Unlock()
	login := a.Forges.GlabLogin
	if login == nil {
		login = a.glabLogin
	}
	a.background(func() {
		err := login(ctx, host)
		a.post(func() {
			cancel()
			a.pulls.mu.Lock()
			h := a.pulls.host(host)
			h.glabCancel = nil
			stopped := h.glabStopped
			switch {
			case stopped:
			case err != nil:
				h.auth.Err = "glab couldn't sign in to " + host + ": " + err.Error()
			default:
				h.checking = true
			}
			a.pulls.mu.Unlock()
			switch {
			case stopped:
			case err != nil:
				if _, named := analytics.FailureOf(err); !named {
					err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.GlabFailed++ })
				}
				a.signInFailed(err)
			default:
				a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.CodeHostSignIn.SignedIn.Gitlab++ })
				a.checkHostToken(host)
			}
		})
	})
}

func (a *App) StopGlabSignIn(host string) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	h := a.pulls.host(host)
	if h.glabCancel != nil {
		h.glabStopped = true
		h.glabCancel()
	}
}

func (a *App) glabLogin(ctx context.Context, host string) error {
	ctx, cancel := context.WithTimeout(ctx, glabTimeout)
	defer cancel()
	out, err := a.Programs.Command(ctx, "glab", "auth", "login", "--hostname", host, "--web").CombinedOutput()
	if err == nil {
		return nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return analytics.NewFailure("it waited 10 minutes for the browser", func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.TimedOut++ })
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return errors.New(last)
	}
	return err
}

func (a *App) SignOutHost(host string) {
	a.pulls.mu.Lock()
	h := a.pulls.host(host)
	src := h.auth.Source
	h.token, h.auth = "", AuthState{Checked: true}
	for _, s := range a.pulls.bySpace {
		if s.host == host {
			s.list, s.loaded, s.byNumber = PRList{}, false, map[int]*prEntry{}
		}
	}
	a.pulls.mu.Unlock()
	kc := a.gitlabKeychain()
	a.background(func() { _ = kc.Delete(host) })
	switch src {
	case forge.SourceEnv:
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed out here", Body: "The token came from GITLAB_TOKEN; unset it to stay signed out after a restart."}})
	case forge.TokenSource("glab"):
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed out here", Body: "The token came from glab; run `glab auth logout --hostname " + host + "` to forget it there. bento uses it again after a restart."}})
	}
}

func (a *App) GitLabView() forge.HostView { return gitlab.Provider{}.View() }
