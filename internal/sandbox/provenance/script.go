package provenance

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

type Script struct {
	Shebang   string
	Lines     int
	Text      string
	Truncated bool
	Fetches   []Fetch
}

type Fetch struct {
	Line    int
	URL     string
	Command string
}

var (
	urlInText  = regexp.MustCompile("https?://[^\\s\"'<>`|]+")
	downloader = regexp.MustCompile(`(?:^|[;|&(]|\$\(|\b(?:if|then|elif|else|do|while|until|command|exec|sudo|!)\s)\s*(curl|wget|git(?:\s+-{1,2}\S+)*\s+(?:clone|fetch|pull|submodule))\b`)
)

func readScriptText(text string) Script {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	s := Script{Text: text, Lines: len(lines)}
	if text == "" {
		s.Lines = 0
	}
	if len(lines) > 0 && strings.HasPrefix(lines[0], "#!") {
		s.Shebang = strings.TrimSpace(strings.TrimPrefix(lines[0], "#!"))
	}
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		cmd := ""
		if m := downloader.FindStringSubmatch(t); m != nil {
			cmd = m[1]
			if strings.HasPrefix(cmd, "git") {
				cmd = "git " + cmd[strings.LastIndexAny(cmd, " \t")+1:]
			}
		}
		urls := urlInText.FindAllString(t, -1)
		for _, u := range urls {
			s.Fetches = append(s.Fetches, Fetch{Line: i + 1, URL: strings.TrimRight(u, ".,;:)}"), Command: cmd})
		}
		if len(urls) == 0 && cmd != "" {
			s.Fetches = append(s.Fetches, Fetch{Line: i + 1, Command: cmd})
		}
	}
	return s
}

type branchAddress struct {
	Owner, Repo, Ref string
	before, after    string
}

var commitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

func readBranchAddress(raw string) (branchAddress, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return branchAddress{}, false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	var o, r string
	var rest []string
	switch u.Hostname() {
	case "raw.githubusercontent.com":
		if len(parts) < 4 {
			return branchAddress{}, false
		}
		o, r, rest = parts[0], parts[1], parts[2:]
	case "github.com":
		if len(parts) < 5 || parts[2] != "raw" {
			return branchAddress{}, false
		}
		o, r, rest = parts[0], parts[1], parts[3:]
	default:
		return branchAddress{}, false
	}
	refParts := 1
	if len(rest) > 3 && rest[0] == "refs" && (rest[1] == "heads" || rest[1] == "tags") {
		refParts = 3
	}
	if len(rest) <= refParts {
		return branchAddress{}, false
	}
	ref := strings.Join(rest[:refParts], "/")
	if commitSHA.MatchString(ref) {
		return branchAddress{}, false
	}
	prefix := u.Scheme + "://" + u.Host + "/" + strings.Join(parts[:len(parts)-len(rest)], "/") + "/"
	suffix := "/" + strings.Join(rest[refParts:], "/")
	if u.RawQuery != "" {
		suffix += "?" + u.RawQuery
	}
	return branchAddress{Owner: o, Repo: r, Ref: ref, before: prefix, after: suffix}, true
}

func pin(ctx context.Context, g Getter, a branchAddress) (Pin, error) {
	ref := strings.TrimPrefix(strings.TrimPrefix(a.Ref, "refs/heads/"), "refs/tags/")
	c, err := commit(ctx, g, a.Owner, a.Repo, ref)
	if err != nil {
		return Pin{}, err
	}
	return Pin{Owner: a.Owner, Repo: a.Repo, Branch: ref, Commit: c.SHA, URL: a.before + c.SHA + a.after}, nil
}
