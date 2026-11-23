package uiview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func HostOf(p PullSource, wt core.ID) forge.HostView {
	if p == nil {
		return forge.GitHubView
	}
	h := p.Host(wt)
	if h.Words.Site == "" {
		return forge.GitHubView
	}
	return h
}

func WordsOf(p PullSource, wt core.ID) forge.Words { return HostOf(p, wt).Words }

func OnGitHub(w forge.Words) bool { return w.Site == forge.GitHubWords.Site }

func OpenOn(w forge.Words) string { return "Open on " + w.Site }

func WhySaid(why string) string {
	if strings.HasPrefix(why, "bento") {
		return why
	}
	return UpperFirst(why)
}

const (
	GitLabTokenLabel = "Use a Token…"
	GitLabSignInWays = "Signed in with glab? bento uses that sign-in by itself. Without glab, a token."
)

func GitLabAuthOf(p PullSource, wt core.ID) forge.AuthState {
	ins := p.GitLabSignIns()
	if len(ins) == 0 {
		return forge.AuthState{Checked: true}
	}
	if list, ok := p.PullRequests(wt); ok && list.Repo.Host != "" {
		for _, in := range ins {
			if in.Host == list.Repo.Host {
				return in.Auth
			}
		}
	}
	checked := true
	for _, in := range ins {
		if in.Auth.LoggedIn {
			return in.Auth
		}
		checked = checked && in.Auth.Checked
	}
	a := ins[0].Auth
	a.Checked = checked
	return a
}
