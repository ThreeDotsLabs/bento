package core

import (
	"strconv"
	"strings"
)

const (
	ParamPRSite    = "pr_site"
	ParamPRWord    = "pr_word"
	ParamRefMark   = "ref_mark"
	ParamForgeKind = "forge_kind"
)

func ForgeKindIn(params map[string]string) ForgeKind {
	k := ForgeKind(params[ParamForgeKind])
	if k.Valid() {
		return k
	}
	return ForgeUnknown
}

func PutForgeKind(params map[string]string, k ForgeKind) {
	if k.Known() && k.Valid() {
		params[ParamForgeKind] = string(k)
	}
}

type PRWords struct {
	Site string `json:"site,omitempty"`
	Noun string `json:"noun,omitempty"`
	Mark string `json:"mark,omitempty"`
}

var GitHubPRWords = PRWords{Site: "GitHub", Noun: "pull request", Mark: "#"}

func PRWordsIn(params map[string]string) PRWords {
	return PRWords{Site: params[ParamPRSite], Noun: params[ParamPRWord], Mark: params[ParamRefMark]}
}

func (it ApprovalItem) PRWords() PRWords { return PRWordsIn(it.Params) }

func (w PRWords) Put(params map[string]string) {
	put := func(key, v, github string) {
		if v != "" && v != github {
			params[key] = v
		}
	}
	put(ParamPRSite, w.Site, GitHubPRWords.Site)
	put(ParamPRWord, w.Noun, GitHubPRWords.Noun)
	put(ParamRefMark, w.Mark, GitHubPRWords.Mark)
}

func (w PRWords) SiteName() string { return cmpOr(w.Site, GitHubPRWords.Site) }

func (w PRWords) PR() string { return cmpOr(w.Noun, GitHubPRWords.Noun) }

func (w PRWords) PRs() string { return w.PR() + "s" }

func (w PRWords) PRTitle() string {
	words := strings.Fields(w.PR())
	for i, s := range words {
		words[i] = strings.ToUpper(s[:1]) + s[1:]
	}
	return strings.Join(words, " ")
}

func (w PRWords) PRsTitle() string { return w.PRTitle() + "s" }

func (w PRWords) Short() string {
	var b strings.Builder
	for _, s := range strings.Fields(w.PR()) {
		b.WriteString(strings.ToUpper(s[:1]))
	}
	return b.String()
}

func (w PRWords) AShort() string {
	s := w.Short()
	if s != "" && strings.ContainsRune("AEFHILMNORSX", rune(s[0])) {
		return "an " + s
	}
	return "a " + s
}

func (w PRWords) Ref(n int) string { return cmpOr(w.Mark, GitHubPRWords.Mark) + strconv.Itoa(n) }

func (w PRWords) CIRun() string {
	if w.SiteName() == "GitLab" {
		return "pipeline"
	}
	return "workflow run"
}

func (w PRWords) CIWorkflow() string {
	if w.SiteName() == "GitLab" {
		return "pipeline"
	}
	return "workflow"
}

const ParamRepo = "repo"

func RepoRef(host, owner, name string) string {
	if host == "" || host == "github.com" {
		return owner + "/" + name
	}
	return "https://" + host + "/" + owner + "/" + name
}

func RepoRefName(ref string) string {
	if rest, ok := strings.CutPrefix(ref, "https://"); ok {
		if _, path, ok := strings.Cut(rest, "/"); ok {
			return path
		}
	}
	return ref
}
