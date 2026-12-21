package spacesettings

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	ChangesKey      = "mac.changes"
	GitHubWritesKey = "mac.github-writes"
)

const changesGroup = "in-bento"

func ChangesText(c core.ChangeRules) string {
	var parts []string
	if c.InBento != core.GrantAsk {
		parts = append(parts, changesGroup+": "+string(c.InBento))
	}
	for _, k := range slices.Sorted(maps.Keys(c.Tools)) {
		parts = append(parts, string(k)+": "+answerWord(c.Tools[k]))
	}
	if len(parts) == 0 {
		return ""
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func answerWord(a core.GrantAnswer) string {
	if a == core.GrantAsk {
		return "ask"
	}
	return string(a)
}

func readAnswer(key, what, v string) (core.GrantAnswer, error) {
	switch v := strings.ToLower(strings.TrimSpace(v)); v {
	case "yes", "no":
		return core.GrantAnswer(v), nil
	case "ask", "":
		return core.GrantAsk, nil
	}
	return "", fmt.Errorf("%s: %s takes yes, ask or no, not %q", key, what, v)
}

func ParseChanges(text string) (core.ChangeRules, error) {
	var out core.ChangeRules
	if strings.TrimSpace(text) == "" {
		return out, nil
	}
	var raw map[string]string
	if err := yaml.Unmarshal([]byte(text), &raw); err != nil {
		return out, errors.New(ChangesKey + ` is a map: {in-bento: yes, close_tab: ask}; in-bento answers for worktrees, agents and tabs, a tool's kind sets it apart, each yes, ask or no`)
	}
	for k, v := range raw {
		a, err := readAnswer(ChangesKey, k, v)
		if err != nil {
			return out, err
		}
		if k == changesGroup {
			out.InBento = a
			continue
		}
		kind := core.ApprovalKind(k)
		if core.StepPolicy(kind).Class != core.ClassInBento {
			return out, fmt.Errorf("%s: %q is none of bento's own changes: %s", ChangesKey, k, strings.Join(changeKinds(), ", "))
		}
		if out.Tools == nil {
			out.Tools = map[core.ApprovalKind]core.GrantAnswer{}
		}
		out.Tools[kind] = a
	}
	return out, nil
}

func changeKinds() []string {
	out := []string{changesGroup}
	for _, k := range core.InBentoKinds() {
		out = append(out, string(k))
	}
	return out
}

func GitHubWritesText(rows []core.GitHubGrantRow) string {
	var parts []string
	for _, r := range rows {
		if len(r.Writes) == 0 {
			continue
		}
		b := strings.Builder{}
		b.WriteString("{repo: " + strconv.Quote(r.Repo))
		for _, a := range core.GitHubWriteAreas {
			if v, ok := r.Writes[a]; ok {
				b.WriteString(", " + string(a) + ": " + answerWord(v))
			}
		}
		b.WriteString("}")
		parts = append(parts, b.String())
	}
	if len(parts) == 0 {
		return ""
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func ParseGitHubWrites(text string) ([]core.GitHubWritesRow, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var raw []map[string]string
	if err := yaml.Unmarshal([]byte(text), &raw); err != nil {
		return nil, errors.New(GitHubWritesKey + ` is a list of rows: [{repo: "owner/name", code: yes, pull_requests: ask, merges: no}]; areas ` + writeAreaWords() + `; yes is only for the space's own repositories`)
	}
	var out []core.GitHubWritesRow
	for i, m := range raw {
		repo := strings.TrimSpace(m["repo"])
		if repo == "" {
			return nil, fmt.Errorf("%s row %d has no repo", GitHubWritesKey, i+1)
		}
		if slices.ContainsFunc(out, func(r core.GitHubWritesRow) bool { return strings.EqualFold(r.Repo, repo) }) {
			return nil, fmt.Errorf("%s names %s twice", GitHubWritesKey, repo)
		}
		row := core.GitHubWritesRow{Repo: repo, Writes: map[core.GitHubArea]core.GrantAnswer{}}
		for k, v := range m {
			if k == "repo" {
				continue
			}
			area := core.GitHubArea(k)
			if !slices.Contains(core.GitHubWriteAreas, area) {
				return nil, fmt.Errorf("%s row %d: %q is no area with writes: %s", GitHubWritesKey, i+1, k, writeAreaWords())
			}
			a, err := readAnswer(GitHubWritesKey, k, v)
			if err != nil {
				return nil, err
			}
			row.Writes[area] = a
		}
		out = append(out, row)
	}
	return out, nil
}

func writeAreaWords() string {
	var out []string
	for _, a := range core.GitHubWriteAreas {
		out = append(out, string(a))
	}
	return strings.Join(out, ", ")
}

func answerRank(a core.GrantAnswer) int {
	switch a {
	case core.GrantNo:
		return 0
	case core.GrantYes:
		return 2
	}
	return 1
}

func changesDirection(_ Row, old, new string) Direction {
	was, err1 := ParseChanges(old)
	now, err2 := ParseChanges(new)
	if err1 != nil || err2 != nil {
		return Looser
	}
	d := Neutral
	for _, k := range core.InBentoKinds() {
		switch w, n := answerRank(was.Answer(k)), answerRank(now.Answer(k)); {
		case n > w:
			return Looser
		case n < w:
			d = Tighter
		}
	}
	return d
}

func githubWritesDirection(_ Row, old, new string) Direction {
	was, err1 := ParseGitHubWrites(old)
	now, err2 := ParseGitHubWrites(new)
	if err1 != nil || err2 != nil {
		return Looser
	}
	asRows := func(in []core.GitHubWritesRow) core.Space {
		var sp core.Space
		for _, r := range in {
			sp.GitHub = append(sp.GitHub, core.GitHubGrantRow{Repo: r.Repo, Writes: r.Writes})
		}
		return sp
	}
	wasSp, nowSp := asRows(was), asRows(now)
	rank := func(sp core.Space, repo string, a core.GitHubArea, vis core.Visibility) int {
		answer, _, _ := core.GitHubWriteOf(sp, repo, a, vis)
		return answerRank(answer)
	}
	return byRepos(slices.Concat(wasSp.GitHub, nowSp.GitHub), core.GitHubWriteAreas, func(repo string, a core.GitHubArea, vis core.Visibility) (int, int) {
		return rank(wasSp, repo, a, vis), rank(nowSp, repo, a, vis)
	})
}

func changesWords(text string) string {
	c, err := ParseChanges(text)
	if err != nil {
		return text
	}
	parts := []string{"In bento: " + answerLabel(c.InBento)}
	for _, k := range slices.Sorted(maps.Keys(c.Tools)) {
		parts = append(parts, k.Label()+": "+answerLabel(c.Tools[k]))
	}
	return strings.Join(parts, " · ")
}

func githubWritesWords(text string) string {
	rows, err := ParseGitHubWrites(text)
	if err != nil {
		return text
	}
	if len(rows) == 0 {
		return "every change asks"
	}
	var parts []string
	for _, r := range rows {
		var said []string
		for _, a := range core.GitHubWriteAreas {
			if v, ok := r.Writes[a]; ok {
				said = append(said, a.Label()+" "+answerLabel(v))
			}
		}
		parts = append(parts, core.RepoWords(r.Repo)+": "+strings.Join(said, ", "))
	}
	return strings.Join(parts, " · ")
}

func answerLabel(a core.GrantAnswer) string {
	switch a {
	case core.GrantYes:
		return "Allow"
	case core.GrantNo:
		return "Off"
	}
	return "Ask"
}

func changesLets(agents, old, new string) Lets {
	plain := Lets{agents, "change more in bento itself", "see the row for which changes"}
	was, err1 := ParseChanges(old)
	now, err2 := ParseChanges(new)
	if err1 != nil || err2 != nil {
		return plain
	}
	var runs, asks []string
	for _, k := range core.InBentoKinds() {
		switch w, n := answerRank(was.Answer(k)), answerRank(now.Answer(k)); {
		case n == 2 && w < 2:
			runs = append(runs, string(k))
		case n == 1 && w < 1:
			asks = append(asks, string(k))
		}
	}
	switch {
	case len(runs) == len(core.InBentoKinds()):
		return Lets{agents, "change worktrees, agents and tabs in bento without asking", ""}
	case len(runs) > 0:
		return Lets{agents, "call " + andList(runs) + " without asking", ""}
	case len(asks) > 0:
		return Lets{agents, "propose " + andList(asks) + " again", "each waits for your approval"}
	}
	return plain
}

func githubWritesLets(agents, old, new string) Lets {
	plain := Lets{agents, "change more on GitHub through bento", "see the rows for which repositories and areas"}
	was, err1 := ParseGitHubWrites(old)
	now, err2 := ParseGitHubWrites(new)
	if err1 != nil || err2 != nil {
		return plain
	}
	before := func(repo string, a core.GitHubArea) core.GrantAnswer {
		for _, r := range was {
			if strings.EqualFold(r.Repo, repo) {
				return r.Writes[a]
			}
		}
		return core.GrantAsk
	}
	var runs, asks []string
	for _, r := range now {
		for _, a := range core.GitHubWriteAreas {
			what := strings.ToLower(a.Label()) + " in " + core.RepoWords(r.Repo)
			switch w, n := answerRank(before(r.Repo, a)), answerRank(r.Writes[a]); {
			case n == 2 && w < 2:
				runs = append(runs, what)
			case n == 1 && w < 1:
				asks = append(asks, what)
			}
		}
	}
	switch {
	case len(runs) > 0:
		return Lets{agents, "change " + andList(runs) + " on GitHub as you, without asking", ""}
	case len(asks) > 0:
		return Lets{agents, "propose changes to " + andList(asks) + " on GitHub again", "each waits for your approval"}
	}
	return plain
}
