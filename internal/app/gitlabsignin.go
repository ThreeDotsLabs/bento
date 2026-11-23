package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/gitlab"
)

func (a *App) gitlabKeychain() github.Keychain {
	return github.Keychain{Files: a.Files, Dir: a.GitHub.Keychain.Dir, Service: "bento GitLab"}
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
	hosts := append([]string{"gitlab.com"}, a.State.Settings.GitLabHosts...)
	out := make([]forge.HostSignIn, 0, len(hosts))
	for _, h := range hosts {
		a.tokenFor(h)
		out = append(out, forge.HostSignIn{Host: h, Auth: a.HostAuth(h)})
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
					h.auth.Err = "Signed in, but the token could not be saved in the Keychain: " + saveErr.Error()
				}
			}
			signedIn := h.auth.LoggedIn
			a.pulls.mu.Unlock()
			if signedIn {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Signed in to GitLab", Body: "as " + login + " on " + host, Info: true}})
				a.refreshPullsOn(host)
			}
		})
	})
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
