package app

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/gitlab"
)

const gitlabTokenService = "bento GitLab"

type tokenStore interface {
	Get(host string) (string, error)
	Set(host, token string) error
	Delete(host string) error
}

func (a *App) gitlabKeychain() tokenStore {
	old := github.Keychain{Files: a.Files, Dir: a.GitHub.Keychain.Dir, Service: gitlabTokenService}
	if a.GitHub.Keychain.Dir != "" {
		return old
	}
	return systemTokens{store: a.secrets(), old: old}
}

func (a *App) GitLabTokenStore() string {
	if a.GitHub.Keychain.Dir != "" {
		return filepath.Join(a.GitHub.Keychain.Dir, "gitlab-<host>.token")
	}
	return a.secrets().where()
}

type systemTokens struct {
	store secretStore
	old   github.Keychain
}

func (t systemTokens) Get(host string) (string, error) {
	v, err := t.store.find(gitlabTokenService, host)
	if err == nil && v != "" {
		return v, nil
	}
	v, oldErr := t.old.Get(host)
	if oldErr != nil || v == "" {
		return "", errNoSecret
	}
	if t.store.add(gitlabTokenService, host, v) == nil && t.store.where() != "Keychain" {
		_ = t.old.Delete(host)
	}
	return v, nil
}

func (t systemTokens) Set(host, token string) error {
	return t.store.add(gitlabTokenService, host, token)
}

func (t systemTokens) Delete(host string) error {
	_ = t.old.Delete(host)
	return t.store.remove(gitlabTokenService, host)
}

func (a *App) Host(worktreeID core.ID) forge.HostView {
	sp, _, ok := a.spaceOfWorktree(worktreeID)
	if !ok {
		return forge.GitHubView
	}
	a.pulls.mu.Lock()
	host := a.pulls.space(sp.ID).host
	a.pulls.mu.Unlock()
	if !a.otherHost(host) {
		return forge.GitHubView
	}
	return a.providerFor(host).View()
}

func (a *App) GitLabSignIns() []forge.HostSignIn {
	hosts := append([]string{"gitlab.com"}, a.gitlabHosts()...)
	out := make([]forge.HostSignIn, 0, len(hosts))
	for _, h := range hosts {
		a.tokenFor(h)
		a.pulls.mu.Lock()
		running := a.pulls.host(h).glabCancel != nil
		a.pulls.mu.Unlock()
		out = append(out, forge.HostSignIn{Host: h, Auth: a.HostAuth(h), GlabInstalled: a.glabInstalled, GlabRunning: running})
	}
	return out
}

func (a *App) SignInWithToken(address, token string) {
	host := cmp.Or(core.GitLabHostOf(address), "gitlab.com")
	token = strings.TrimSpace(token)
	if !slices.Contains(a.State.Settings.GitLabHosts, host) && host != "gitlab.com" {
		a.apply(a.now(), core.AddGitLabHost{Host: host})
		a.publishForges()
	}
	a.pulls.mu.Lock()
	h := a.pulls.host(host)
	h.checking, h.auth.Err = true, ""
	a.pulls.mu.Unlock()
	kc := a.gitlabKeychain()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		login, err := a.connect(host, token).Viewer(ctx)
		cancel()
		var saveErr error
		if err == nil {
			saveErr = kc.Set(host, token)
		}
		a.post(func() {
			a.pulls.mu.Lock()
			h := a.pulls.host(host)
			h.checking = false
			switch {
			case errors.Is(err, forge.ErrUnauthorized):
				h.auth, h.token = AuthState{Checked: true, Err: host + " rejected the token: check it has the api scope and hasn't expired."}, ""
			case err != nil:
				h.auth, h.token = AuthState{Checked: true, Err: "Could not reach " + host + ": " + err.Error()}, ""
			default:
				h.auth = AuthState{Checked: true, LoggedIn: true, Login: login, Source: forge.SourceKeychain}
				h.token = token
				if saveErr != nil {
					h.auth.Err = secretFailed("Signed in, but the token could not be saved in the Keychain", saveErr)
				}
			}
			signedIn := h.auth.LoggedIn
			a.pulls.mu.Unlock()
			if signedIn {
				a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.CodeHostSignIn.SignedIn.Gitlab++ })
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed in to GitLab", Body: "as " + login + " on " + host, Info: true}})
				a.refreshPullsOn(host)
			} else {
				a.signInFailed(err)
			}
		})
	})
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
