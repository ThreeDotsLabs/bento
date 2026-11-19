package core

import (
	"slices"
	"strconv"
	"strings"
)

const AreaAccount GitHubArea = "account"

func (r GitHubRead) Across() bool { return r.Repo == EveryOtherRepo || r.Repo == "" }

func (g GitHubGrant) Across() bool { return g.Repo == EveryOtherRepo || g.Repo == "" }

func (r GitHubRead) Query() string {
	q, ok := strings.CutPrefix(r.What, "search ")
	if !ok {
		return ""
	}
	return q
}

func acrossNoun(tool string, area GitHubArea) string {
	t := strings.ToLower(tool)
	switch {
	case strings.Contains(t, "repositor"):
		return "repositories"
	case strings.Contains(t, "user"), area == AreaAccount:
		return "people"
	}
	switch area {
	case AreaCode, "":
		return "code"
	case AreaPullRequests:
		return "pull requests"
	case AreaCI:
		return "CI runs"
	case AreaSecurity:
		return "security advisories"
	}
	return strings.TrimPrefix(area.Reading(), "the ")
}

func (r GitHubRead) Noun() string { return acrossNoun(r.Tool, r.Area) }

func (r GitHubRead) Shows() string {
	switch {
	case r.Across() && r.Query() != "" && acrossNoun(r.Tool, r.Area) == "code":
		return "the paths of matching files and a few lines around each match"
	case r.Across() && r.Query() != "":
		return "the matching " + acrossNoun(r.Tool, r.Area) + ", up to a page of them"
	case r.Number > 0:
		return "its " + r.Area.What()
	}
	return r.Area.What()
}

func quoted(q string) string { return "“" + q + "”" }

func (r GitHubRead) acrossObject() string {
	if q := r.Query(); q != "" {
		return "a search of " + acrossNoun(r.Tool, r.Area) + " for " + quoted(q) + r.inWhere()
	}
	if strings.EqualFold(r.Tool, "get_me") {
		return "your GitHub account"
	}
	if r.Tool != "" {
		return "what " + r.Tool + " reads on GitHub"
	}
	return "GitHub, past any one repository"
}

func (r GitHubRead) Act() string {
	if q := r.Query(); q != "" {
		return "search " + acrossNoun(r.Tool, r.Area) + r.onWhere() + " for " + quoted(q)
	}
	return "read " + r.Object()
}

func (r GitHubRead) ReachesPrivate() bool {
	return r.Across() && (!r.PrivateKnown || len(r.PrivateOwners) > 0)
}

func (r GitHubRead) WhereWords(login string) string {
	who := "your GitHub sign-in"
	if login != "" {
		who = login
	}
	if !r.PrivateKnown {
		return "Public repositories, and the private ones " + who + " can open"
	}
	if len(r.PrivateOwners) == 0 {
		return "Public repositories only: " + who + " opens no private one"
	}
	owners := make([]string, 0, len(r.PrivateOwners))
	total := 0
	for o, n := range r.PrivateOwners {
		owners = append(owners, o)
		total += n
	}
	slices.SortFunc(owners, func(a, b string) int {
		if d := r.PrivateOwners[b] - r.PrivateOwners[a]; d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	var named []string
	for _, o := range owners[:min(3, len(owners))] {
		named = append(named, o+" ("+strconv.Itoa(r.PrivateOwners[o])+")")
	}
	list := strings.Join(named, ", ")
	if more := len(owners) - len(named); more > 0 {
		list += " and " + strconv.Itoa(more) + " more"
	}
	ones := strconv.Itoa(total) + " private ones"
	if total == 1 {
		ones = "1 private one"
	}
	return "Public repositories, and " + ones + " " + who + " can open: " + list
}

func (r GitHubRead) onWhere() string {
	switch {
	case r.Across() && r.PrivateKnown && !r.ReachesPrivate():
		return " on GitHub, public repositories only,"
	case r.Across() && r.PrivateKnown:
		return " on GitHub, private repositories included,"
	case r.Across():
		return " on GitHub"
	}
	return " in " + RepoWords(r.Repo)
}

func (r GitHubRead) inWhere() string {
	if r.Across() {
		return ""
	}
	return " in " + RepoWords(r.Repo)
}

func (g GitHubGrant) acrossWords() string {
	switch g.Area {
	case "":
		return "every search with any words"
	case AreaAccount:
		return "your account and searches of people with any words"
	}
	return "searches of " + acrossNoun("", g.Area) + " with any words"
}

func (g GitHubGrant) Doing() string {
	if g.Across() {
		switch g.Area {
		case "":
			return "searches GitHub with any words"
		case AreaAccount:
			return "reads your GitHub account and searches people with any words"
		}
		return "searches " + acrossNoun("", g.Area) + " on GitHub with any words"
	}
	return "reads " + g.Words() + " on GitHub"
}

func (r GitHubRead) Does() string {
	if r.Query() != "" {
		return "searches " + acrossNoun(r.Tool, r.Area) + r.onWhere() + " for " + quoted(r.Query())
	}
	return "reads " + r.Object()
}

func RepoWords(repo string) string {
	switch {
	case repo == EveryOtherRepo || repo == "":
		return "all of GitHub"
	case strings.HasSuffix(repo, "/*"):
		return "every repository of " + strings.TrimSuffix(repo, "/*")
	}
	return repo
}

func SearchFoundWords(private map[string]int, public int) string {
	if len(private) == 0 {
		return ""
	}
	repos := make([]string, 0, len(private))
	for r := range private {
		repos = append(repos, r)
	}
	slices.SortFunc(repos, func(a, b string) int {
		if d := private[b] - private[a]; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	results := func(n int) string {
		if n == 1 {
			return "1 result"
		}
		return strconv.Itoa(n) + " results"
	}
	var parts []string
	for _, r := range repos[:min(3, len(repos))] {
		parts = append(parts, results(private[r])+" in "+r+" (private)")
	}
	out := strings.Join(parts, ", ")
	if more := len(repos) - len(parts); more > 0 {
		out += " and " + strconv.Itoa(more) + " more private repositories"
	}
	if public > 0 {
		out += "; " + results(public) + " from public ones"
	}
	return out
}
