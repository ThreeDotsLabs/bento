package core

import "slices"

type ForgeKind string

const (
	ForgeUnknown          ForgeKind = ""
	ForgeGitHub           ForgeKind = "github"
	ForgeGitLab           ForgeKind = "gitlab"
	ForgeGitHubEnterprise ForgeKind = "github_enterprise"
	ForgeOther            ForgeKind = "other"
)

func (k ForgeKind) Known() bool { return k != ForgeUnknown }

func (k ForgeKind) Supported() bool { return k == ForgeGitHub || k == ForgeGitLab }

func (k ForgeKind) Valid() bool {
	switch k {
	case ForgeUnknown, ForgeGitHub, ForgeGitLab, ForgeGitHubEnterprise, ForgeOther:
		return true
	}
	return false
}

func (k ForgeKind) Label() string {
	switch k {
	case ForgeGitHub:
		return "GitHub"
	case ForgeGitLab:
		return "GitLab"
	case ForgeGitHubEnterprise:
		return "GitHub Enterprise"
	case ForgeOther:
		return "Not GitLab or GitHub"
	default:
		return "Unknown"
	}
}

type SetHostKind struct {
	Host string
	Kind ForgeKind
}

func (SetHostKind) isCommand() {}

type SetSpaceForge struct {
	SpaceID ID
	Kind    ForgeKind
	Host    string
}

func (SetSpaceForge) isCommand() {}

func (s *State) MigrateHostKinds() {
	if len(s.Settings.GitLabHosts) == 0 {
		return
	}
	if s.Settings.HostKinds == nil {
		s.Settings.HostKinds = map[string]ForgeKind{}
	}
	for _, raw := range s.Settings.GitLabHosts {
		h := GitLabHostOf(raw)
		if h == "" || h == "gitlab.com" || h == "github.com" {
			continue
		}
		if _, exists := s.Settings.HostKinds[h]; !exists {
			s.Settings.HostKinds[h] = ForgeGitLab
		}
	}
}

func (s *Settings) syncGitLabHosts() {
	var out []string
	for h, k := range s.HostKinds {
		if k == ForgeGitLab && h != "" && h != "gitlab.com" && h != "github.com" {
			out = append(out, h)
		}
	}
	slices.Sort(out)
	s.GitLabHosts = out
}
