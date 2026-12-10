package uiview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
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

const GitLabSite = "GitLab"

func HasHostMark(site string) bool { return site == forge.GitHubWords.Site || site == GitLabSite }

func OpenOn(w forge.Words) string { return "Open on " + w.Site }

func WhySaid(why string) string {
	if strings.HasPrefix(why, "bento") {
		return why
	}
	return UpperFirst(why)
}

const (
	GitLabTokenLabel = "Use a Token…"
	GlabSignInLabel  = "Sign In with glab…"
	GlabAgainLabel   = "Sign In with glab Again…"
	GlabSignInLine   = "glab opens gitlab.com in your browser; bento signs in when glab does."
	GlabWaiting      = "Waiting for glab: sign in in the browser it opened…"
	GlabWaitingLine  = "This changes by itself once you're signed in."
)

func GlabMissingLine() string {
	return "glab isn't installed on this Mac (" + oswords.Install("glab") + "): use a token."
}

func GitLabTokenKept(where string) string {
	if strings.Contains(where, "/") {
		return "It goes to " + where + ", a file only you can read; it expires within a year."
	}
	return "It goes to the " + where + ", never to a file; it expires within a year."
}

func SecretsKept(where, sentence string) string {
	if !strings.Contains(where, "/") {
		return oswords.Say(sentence)
	}
	file := where + ", a file only you can read"
	s := strings.ReplaceAll(sentence, ", never to a file", "")
	s = strings.ReplaceAll(s, "your Keychain", file)
	return oswords.Say(strings.ReplaceAll(s, "the Keychain", file))
}

func GlabElsewhereLine(host string) string {
	return "Signed in with glab there (glab auth login --hostname " + host + ")? bento uses it by itself. Or use a token."
}

func GlabOffered(in forge.HostSignIn) bool { return in.Host == "gitlab.com" }

func GlabLabel(in forge.HostSignIn) string {
	if in.Auth.Source == "glab" && in.Auth.Err != "" {
		return GlabAgainLabel
	}
	return GlabSignInLabel
}

func GitLabWayLine(in forge.HostSignIn) string {
	switch {
	case in.GlabRunning:
		return GlabWaitingLine
	case !GlabOffered(in):
		return GlabElsewhereLine(in.Host)
	case !in.GlabInstalled:
		return GlabMissingLine()
	}
	return GlabSignInLine
}

func GitLabAuthOf(p PullSource, wt core.ID) forge.AuthState {
	return GitLabSignInOf(p, wt).Auth
}

func GitLabSignInOf(p PullSource, wt core.ID) forge.HostSignIn {
	ins := p.GitLabSignIns()
	if len(ins) == 0 {
		return forge.HostSignIn{Host: "gitlab.com", Auth: forge.AuthState{Checked: true}}
	}
	if list, ok := p.PullRequests(wt); ok && list.Repo.Host != "" {
		for _, in := range ins {
			if in.Host == list.Repo.Host {
				return in
			}
		}
	}
	checked := true
	for _, in := range ins {
		if in.Auth.LoggedIn {
			return in
		}
		checked = checked && in.Auth.Checked
	}
	in := ins[0]
	in.Auth.Checked = checked
	return in
}
