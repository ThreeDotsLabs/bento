package forge

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type Kind string

const (
	KindUnknown          Kind = ""
	KindGitHub           Kind = "github"
	KindGitLab           Kind = "gitlab"
	KindGitHubEnterprise Kind = "github_enterprise"
	KindOther            Kind = "other"
)

func (k Kind) Known() bool { return k != KindUnknown }

func (k Kind) Supported() bool { return k == KindGitHub || k == KindGitLab }

func (k Kind) Valid() bool {
	switch k {
	case KindUnknown, KindGitHub, KindGitLab, KindGitHubEnterprise, KindOther:
		return true
	}
	return false
}

func (k Kind) SiteName() string {
	switch k {
	case KindGitHub:
		return "GitHub"
	case KindGitLab:
		return "GitLab"
	case KindGitHubEnterprise:
		return "GitHub Enterprise"
	default:
		return ""
	}
}

var rawSCPLike = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

func ParseRemoteRaw(raw string) (Repo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Repo{}, errors.New("empty remote")
	}
	var host, p string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return Repo{}, err
		}
		host, p = u.Hostname(), u.Path
	} else {
		m := rawSCPLike.FindStringSubmatch(raw)
		if m == nil {
			return Repo{}, fmt.Errorf("not a git remote: %q", raw)
		}
		host, p = m[1], m[2]
	}
	host = strings.ToLower(strings.TrimPrefix(host, "www."))
	p = strings.TrimSuffix(strings.Trim(p, "/"), ".git")
	at := strings.LastIndexByte(p, '/')
	if host == "" || at <= 0 || at == len(p)-1 || strings.Contains(p, "//") {
		return Repo{}, fmt.Errorf("remote %q has no owner/repo", raw)
	}
	return Repo{Kind: KindUnknown, Host: host, Owner: p[:at], Name: p[at+1:]}, nil
}
