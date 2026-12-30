package uiview

import (
	"cmp"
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

func NoPRs(p PullSource, wt core.ID) bool { return p != nil && p.HostState(wt).NoPRs() }

type promptTaker interface {
	TakesPrompts(paneID core.ID) bool
}

func TakesPrompts(p PullSource, paneID core.ID) bool {
	to, ok := p.(promptTaker)
	return !ok || to.TakesPrompts(paneID)
}

func WordsOf(p PullSource, wt core.ID) forge.Words { return HostOf(p, wt).Words }

func OnGitHub(w forge.Words) bool { return w.Site == forge.GitHubWords.Site }

const (
	GitHubSite = "GitHub"
	GitLabSite = "GitLab"
)

func IsGitHubHost(host string) bool { return host == forge.GitHubView.Host }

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
	GlabWaitingLine  = "Updates automatically once you're signed in."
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
	return "Signed in with glab there (glab auth login --hostname " + host + ")? bento uses it automatically, or you can use a token."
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

func HostOfSpace(p PullSource, s *core.State, id core.ID) forge.HostView {
	if s != nil {
		if sp, ok := s.Space(id); ok && len(sp.Worktrees) > 0 {
			return HostOf(p, sp.Worktrees[0].ID)
		}
	}
	return forge.GitHubView
}

func HostOfLink(p PullSource, link string) forge.HostView {
	host := LinkHost(link)
	if host == "" || host == forge.GitHubView.Host || p == nil {
		return forge.GitHubView
	}
	return p.GitLabView()
}

func LinkHost(link string) string {
	rest, ok := strings.CutPrefix(link, "https://")
	if !ok {
		return ""
	}
	host, _, _ := strings.Cut(rest, "/")
	return host
}

func HostOfItem(p PullSource, s *core.State, it core.ApprovalItem) forge.HostView {
	if it.PRWords().SiteName() != forge.GitHubWords.Site && p != nil {
		return p.GitLabView()
	}
	if it.Step != nil && it.Step.Worktree != "" {
		return HostOf(p, it.Step.Worktree)
	}
	if sp := core.ID(it.Param("space")); sp != "" && s != nil {
		if _, ok := s.Space(sp); ok {
			return HostOfSpace(p, s, sp)
		}
	}
	return HostOfLink(p, cmp.Or(it.Param(core.CommentParamRepo), core.PostContextOf(it.Param).OnURL))
}

func HostAuthOf(p PullSource, wt core.ID) forge.AuthState {
	if p == nil {
		return forge.AuthState{}
	}
	if OnGitHub(WordsOf(p, wt)) {
		return p.GitHubAuth()
	}
	return GitLabAuthOf(p, wt)
}

func ItemAuth(p PullSource, s *core.State, it core.ApprovalItem) forge.AuthState {
	if p == nil {
		return forge.AuthState{}
	}
	if OnGitHub(HostOfItem(p, s, it).Words) {
		return p.GitHubAuth()
	}
	if s != nil {
		if sp, ok := s.Space(core.ID(it.Param("space"))); ok && len(sp.Worktrees) > 0 {
			return HostAuthOf(p, sp.Worktrees[0].ID)
		}
	}
	host := LinkHost(cmp.Or(it.Param(core.CommentParamRepo), core.PostContextOf(it.Param).OnURL))
	for _, in := range p.GitLabSignIns() {
		if in.Host == host {
			return in.Auth
		}
	}
	return forge.AuthState{}
}

func AnyHostLoggedIn(p PullSource) bool {
	if p == nil {
		return false
	}
	if p.GitHubAuth().LoggedIn {
		return true
	}
	for _, in := range p.GitLabSignIns() {
		if in.Auth.LoggedIn {
			return true
		}
	}
	return false
}

func GitLabAuthOf(p PullSource, wt core.ID) forge.AuthState {
	return GitLabSignInOf(p, wt).Auth
}

func GitLabSignInOf(p PullSource, wt core.ID) forge.HostSignIn {
	ins := p.GitLabSignIns()
	if len(ins) == 0 {
		return forge.HostSignIn{Host: "gitlab.com", Auth: forge.AuthState{Checked: true}}
	}
	host := p.HostState(wt).Host
	if list, ok := p.PullRequests(wt); ok && list.Repo.Host != "" {
		host = list.Repo.Host
	}
	for _, in := range ins {
		if in.Host == host {
			return in
		}
	}
	for _, h := range p.CodeHosts() {
		if h.Host == host && h.Kind == forge.KindGitLab {
			return h.SignIn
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
