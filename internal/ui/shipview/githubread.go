package shipview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func ReadFactsLines(r core.GitHubRead) (shows, where string, amber bool) {
	shows = "Reading " + r.Area.Reading() + " shows " + r.Area.What() + "."
	if r.Number > 0 {
		shows = "Reading " + article(r.Area.One()) + " " + r.Area.One() + " shows its " + r.Area.What() + "."
	}
	switch {
	case r.Across():
		return shows, r.WhereWords(""), r.ReachesPrivate()
	case r.Leaks():
		return shows, r.Repo + " is private; this work goes to " + r.Target + ", which is public: text read here could end up in its pull request. Nothing is picked: choose what you mean.", true
	case !r.Seen:
		return shows, "", false
	case r.Private && strings.EqualFold(r.Repo, r.Target):
		return shows, r.Repo + " is private; this work goes to the same repository, so nothing read here can reach a public page.", false
	case r.Private && r.TargetSeen:
		return shows, r.Repo + " is private; this work goes to " + r.Target + ", also private.", false
	case r.Private:
		return shows, "", false
	}
	return shows, r.Repo + " is public.", false
}

func article(word string) string {
	if word != "" && strings.ContainsRune("aeiouAEIOU", rune(word[0])) {
		return "an"
	}
	return "a"
}
