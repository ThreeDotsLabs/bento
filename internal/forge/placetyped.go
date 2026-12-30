package forge

import (
	"net/url"
	"slices"
	"strings"
)

func PlaceTyped(text string) (place string, link bool) {
	s := strings.TrimSpace(text)
	if arg, ok := cloneArgument(s); ok {
		s = arg
	}
	s = unquoted(s)
	if rest, ok := strings.CutPrefix(s, "file://"); ok {
		rest = strings.TrimPrefix(rest, "localhost")
		if p, err := url.PathUnescape(rest); err == nil {
			rest = p
		}
		return rest, false
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") {
		return unescaped(s), false
	}
	if !strings.Contains(s, "://") && hostFirst(s) {
		s = "https://" + s
	}
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return repositoryOf(s), true
	}
	return s, strings.Contains(s, "://") || scpLink(s)
}

func scpLink(s string) bool {
	at, colon, slash := strings.Index(s, "@"), strings.Index(s, ":"), strings.Index(s, "/")
	return at > 0 && colon > at && (slash < 0 || slash > colon)
}

func hostFirst(s string) bool {
	host, rest, _ := strings.Cut(s, "/")
	owner, repo, _ := strings.Cut(rest, "/")
	dot := strings.LastIndexByte(host, '.')
	return dot > 0 && dot < len(host)-1 && owner != "" && repo != "" && !strings.ContainsAny(host, " @:\\")
}

func cloneArgument(s string) (string, bool) {
	words := strings.Fields(strings.TrimPrefix(s, "$ "))
	for _, c := range []struct {
		command []string
		host    string
	}{
		{[]string{"git", "clone"}, ""},
		{[]string{"gh", "repo", "clone"}, "github.com"},
		{[]string{"glab", "repo", "clone"}, "gitlab.com"},
	} {
		if len(words) <= len(c.command) || !slices.Equal(words[:len(c.command)], c.command) {
			continue
		}
		for _, w := range words[len(c.command):] {
			w = unquoted(w)
			switch {
			case strings.HasPrefix(w, "-"):
			case strings.Contains(w, "://"), scpLink(w), hostFirst(w):
				return w, true
			case c.host != "" && strings.Contains(w, "/"):
				return "https://" + c.host + "/" + w, true
			}
		}
	}
	return "", false
}

var repositoryPages = []string{"blame", "blob", "commit", "commits", "issues", "pull", "pulls", "raw", "tree"}

var notOwners = []string{"apps", "enterprises", "marketplace", "notifications", "orgs", "settings", "sponsors", "topics", "users"}

func repositoryOf(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return link
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	keep := len(parts)
	switch host {
	case "github.com":
		if slices.Contains(notOwners, parts[0]) {
			keep = 1
			break
		}
		keep = min(keep, 2)
	case "bitbucket.org", "codeberg.org":
		keep = min(keep, 2)
	default:
		if i := slices.Index(parts, "-"); i >= 2 {
			keep = i
		} else if i := slices.IndexFunc(parts, func(p string) bool { return slices.Contains(repositoryPages, p) }); i >= 2 {
			keep = i
		}
	}
	if keep == len(parts) && u.RawQuery == "" && u.Fragment == "" {
		return link
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = "/"+strings.Join(parts[:keep], "/"), "", "", ""
	return u.String()
}

func unquoted(s string) string {
	for _, q := range []string{`"`, "'"} {
		if len(s) > 2 && strings.HasPrefix(s, q) && strings.HasSuffix(s, q) {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func unescaped(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(" '\"()[]{}&;$!*?<>|#`\\", s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
