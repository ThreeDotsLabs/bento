package core

import (
	"maps"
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
		return a.setHostKind(c.Host, ForgeGitLab)
	case RemoveGitLabHost:
		return a.setHostKind(c.Host, ForgeUnknown)
	case SetHostKind:
		return a.setHostKind(c.Host, c.Kind)
	case SetSpaceForge:
		for i := range a.s.Spaces {
			if a.s.Spaces[i].ID == c.SpaceID {
				h := GitLabHostOf(c.Host)
				if a.s.Spaces[i].ForgeKind == c.Kind && a.s.Spaces[i].ForgeHost == h {
					return nil
				}
				a.s.Spaces[i].ForgeKind = c.Kind
				a.s.Spaces[i].ForgeHost = h
				return nil
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) setHostKind(address string, kind ForgeKind) error {
	h := GitLabHostOf(address)
	if h == "" || h == "gitlab.com" || h == "github.com" || !kind.Valid() {
		return nil
	}
	cur := a.s.Settings.HostKinds[h]
	if cur == kind {
		return nil
	}
	next := maps.Clone(a.s.Settings.HostKinds)
	if kind == ForgeUnknown {
		delete(next, h)
	} else {
		if next == nil {
			next = map[string]ForgeKind{}
		}
		next[h] = kind
	}
	a.s.Settings.HostKinds = next
	a.s.Settings.syncGitLabHosts()
	a.emit(SettingsChanged{})
	return nil
}

type OpenGitLabSettings struct{}

func (OpenGitLabSettings) isCommand() {}

const GitLabSignInLabel = "Sign In to GitLab…"
