package appsettings

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const pageGitLab = "GitLab"

const codeHostKindKey = "code_hosts.kind.*"

func CodeHostKindKey(host string) string { return "code_hosts.kind." + host }

var codeHostWrites = []core.Command{core.SetHostKind{}}

func codeHostRows() []Row { return []Row{codeHostKindRow()} }

func codeHostKindRow() Row {
	return Row{Key: codeHostKindKey, Page: pageGitLab, Group: "Self-hosted servers", Label: "Kind",
		Help: "What Bento reads this server as; Detected by Bento asks glab's and gh's configs and the server itself.",
		AgentHelp: "Key is code_hosts.kind.<host>, the server's bare host name (code_hosts.kind.git.corp.internal). " +
			"Values: gitlab (Bento reads its merge requests with GitLab's API), other (neither GitLab nor GitHub: Bento reads nothing there), " +
			`"" (Detected by Bento: clears the setting, and Bento decides from glab's or gh's config or by asking the server). ` +
			"github.com and gitlab.com are fixed. Setting it signs in to nothing: the user signs in to it by hand afterwards, in Settings › GitLab.",
		Type: OneOf, Choices: choices(string(core.ForgeGitLab), "GitLab", string(core.ForgeOther), "Not GitLab or GitHub", "", "Detected by Bento"),
		Effect: AtOnce, change: codeHostChange,
		words: func(v string) (string, bool) {
			k := core.ForgeKind(strings.TrimSpace(v))
			if k.Known() && k.Valid() {
				return k.Label(), true
			}
			return "", false
		},
		get: func(s *core.State, key string) string {
			h := name(codeHostKindKey, key)
			if k, ok := s.Settings.HostKinds[h]; ok {
				return string(k)
			}
			if slices.Contains(s.Settings.GitLabHosts, h) {
				return string(core.ForgeGitLab)
			}
			return ""
		},
		set: func(_ *core.State, key, v string) (core.Command, error) {
			h, err := codeHostOf(name(codeHostKindKey, key))
			if err != nil {
				return nil, err
			}
			switch k := core.ForgeKind(v); k {
			case core.ForgeGitLab, core.ForgeOther, core.ForgeUnknown:
				return core.SetHostKind{Host: h, Kind: k}, nil
			case core.ForgeGitHubEnterprise, core.ForgeGitHub:
				return nil, fmt.Errorf("Bento can't read %s as %s: it takes gitlab, other or \"\" (detected)", h, k.Label())
			}
			return nil, fmt.Errorf("%q is no kind of server: it takes gitlab, other or \"\" (detected)", v)
		},
		each: func(s *core.State) map[string]string {
			out := map[string]string{}
			for _, h := range s.Settings.GitLabHosts {
				out[CodeHostKindKey(h)] = string(core.ForgeGitLab)
			}
			for h, k := range s.Settings.HostKinds {
				out[CodeHostKindKey(h)] = string(k)
			}
			return out
		},
	}
}

func codeHostOf(n string) (string, error) {
	if k, ok := forge.BuiltinKind(n); ok {
		return "", fmt.Errorf("%s is always %s", n, k.SiteName())
	}
	if n == "" || n == "*" || core.GitLabHostOf(n) != n || strings.ContainsFunc(n, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == ':')
	}) || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "-") {
		return "", fmt.Errorf("%q isn't a host name: write the server's name alone, as code_hosts.kind.git.corp.internal (no https://, no path, lower case)", n)
	}
	return n, nil
}

func codeHostChange(_ Row, old, new string) Direction {
	known := func(v string) bool { k := core.ForgeKind(v); return k.Valid() }
	switch {
	case !known(old) || !known(new):
		return looser
	case core.ForgeKind(new) == core.ForgeGitLab:
		return looser
	}
	return neutralDir
}
