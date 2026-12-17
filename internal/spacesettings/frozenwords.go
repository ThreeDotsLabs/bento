package spacesettings

import (
	"maps"
	"net/url"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func frozenSub(space, key, value string) string {
	parts := spacefile.SplitPath(key)
	tool := parts[len(parts)-1]
	c, err := spacefile.ParseAt(key, value)
	if err != nil {
		return "its value doesn't read (" + said.Marked(err.Error()) + "): Bento downloads nothing for it, and agents in " + space + " don't start until the file is fixed"
	}
	ft, ok := c.Sandbox.Frozen[tool]
	if !ok {
		return ""
	}
	var urls []string
	for _, p := range slices.Sorted(maps.Keys(ft.Files)) {
		if u := ft.Files[p].URL; u != "" && !slices.Contains(urls, u) {
			urls = append(urls, u)
		}
	}
	var signIn, header, list string
	if ft.Own != nil {
		signIn, header, list = ft.Own.SignIn, ft.Own.Header, ft.Own.VersionList
	}
	for i, u := range urls {
		urls[i] = uncut(u)
	}
	if len(urls) == 0 && list == "" {
		return ""
	}
	s := "Bento"
	if len(urls) > 0 {
		s += " downloads " + tool + " from " + OrJoin(urls)
	}
	if signIn != "" {
		hname, _ := tools.SignInHeader(core.OwnTool{Header: header})
		if signIn == core.SignInGitHub {
			s += " with the GitHub account Bento is signed in with"
		} else {
			s += " with the secret " + shown(signIn)
		}
		s += " (sent in the " + shown(hname) + " header"
		if hs := signInHosts(ft); len(hs) > 0 {
			s += " to " + AndJoin(hs)
		}
		s += ")"
	}
	if len(urls) > 0 {
		s += ", held to its checksum; agents in " + space + " run it"
	}
	if list != "" {
		if len(urls) > 0 {
			s += "; Bento"
		}
		s += " reads " + uncut(list) + " each day for a newer version"
	}
	return s
}

func frozenSends(key, value string) bool {
	c, err := spacefile.ParseAt(key, value)
	if err != nil {
		return false
	}
	for _, ft := range c.Sandbox.Frozen {
		if ft.Own != nil && ft.Own.SignIn != "" {
			return true
		}
	}
	return false
}

func signInHosts(ft core.FrozenTool) []string {
	var hs []string
	for _, p := range slices.Sorted(maps.Keys(ft.Files)) {
		u, err := url.Parse(ft.Files[p].URL)
		if err != nil || u.Host == "" {
			continue
		}
		if h := hostSaid(u); !slices.Contains(hs, h) {
			hs = append(hs, h)
		}
	}
	return hs
}
