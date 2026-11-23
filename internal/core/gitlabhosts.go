package core

import (
	"slices"
	"strings"
)

type AddGitLabHost struct{ Host string }

type RemoveGitLabHost struct{ Host string }

func (AddGitLabHost) isCommand()    {}
func (RemoveGitLabHost) isCommand() {}

func GitLabHostOf(address string) string {
	h := strings.TrimSpace(strings.ToLower(address))
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	h, _, _ = strings.Cut(h, "/")
	return h
}

func (a *applier) applyGitLabHosts(cmd Command) error {
	switch c := cmd.(type) {
	case AddGitLabHost:
		h := GitLabHostOf(c.Host)
		if h == "" || h == "gitlab.com" || slices.Contains(a.s.Settings.GitLabHosts, h) {
			return nil
		}
		a.s.Settings.GitLabHosts = append(slices.Clone(a.s.Settings.GitLabHosts), h)
		a.emit(SettingsChanged{})
		return nil
	case RemoveGitLabHost:
		h := GitLabHostOf(c.Host)
		i := slices.Index(a.s.Settings.GitLabHosts, h)
		if i < 0 {
			return nil
		}
		a.s.Settings.GitLabHosts = slices.Delete(slices.Clone(a.s.Settings.GitLabHosts), i, i+1)
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

type OpenGitLabSettings struct{}

func (OpenGitLabSettings) isCommand() {}

const GitLabSignInLabel = "Sign In to GitLab…"
