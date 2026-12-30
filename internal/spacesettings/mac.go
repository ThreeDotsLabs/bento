package spacesettings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const ScriptKeyPrefix = "mac.scripts."

func Proposable(key string) bool {
	return key == core.AgentToolsKey || key == core.NewWorktreesOnKey || key == core.RepoTrustKey || key == "mac.github-reads" || key == GitHubWritesKey || key == ChangesKey || key == core.ForwardRulesKey || strings.HasPrefix(key, ScriptKeyPrefix)
}

func scriptOf(scripts []core.Script, key string) (core.Script, bool) {
	for _, sc := range scripts {
		if !sc.Mine && core.ScriptKey(sc.Kind, sc.Name) == key {
			return sc, true
		}
	}
	return core.Script{}, false
}

const (
	ScriptNever   = "never"
	ScriptAsks    = "asks"
	ScriptAllowed = "allowed"
)

func MacText(st *core.State, sp core.Space, scripts []core.Script, key string) (string, bool) {
	switch {
	case key == core.AgentToolsKey:
		return strconv.FormatBool(!sp.AgentToolsOff), true
	case key == core.NewWorktreesOnKey:
		if h, ok := st.RemEnv(sp.NewWorktreesOn); ok {
			return h.Name, true
		}
		return core.ThisMac, true
	case key == "mac.github-reads":
		return GitHubReadsText(sp.GitHub), true
	case key == GitHubWritesKey:
		return GitHubWritesText(sp.GitHub), true
	case key == ChangesKey:
		return ChangesText(sp.Changes), true
	case key == core.RepoTrustKey:
		if sp.Path == "" {
			return "", false
		}
		if st.RepoTrustOf(sp.ID).Trusted {
			return core.RepoTrustTrusted, true
		}
		return core.RepoTrustRestricted, true
	case key == core.ForwardRulesKey:
		return core.ForwardRulesText(sp.AlwaysForward), true
	case strings.HasPrefix(key, ScriptKeyPrefix):
		sc, ok := scriptOf(scripts, key)
		if !ok {
			return "", false
		}
		if _, ok := st.Sandboxing.Allows(sp.Repo(), sc.Kind, sc.Text); ok {
			return ScriptAllowed, true
		}
		if st.Sandboxing.Refusal(sp.Repo(), sc.Kind, sc.Text).Never {
			return ScriptNever, true
		}
		return ScriptAsks, true
	}
	return "", false
}

func MacCommand(st *core.State, sp core.Space, scripts []core.Script, key, text string) (core.Command, error) {
	text = strings.TrimSpace(text)
	switch {
	case key == core.AgentToolsKey:
		on, err := strconv.ParseBool(text)
		if err != nil {
			return nil, fmt.Errorf("%s takes true or false, not %q", key, text)
		}
		return core.SetSpaceAgentTools{SpaceID: sp.ID, Off: !on}, nil
	case key == core.NewWorktreesOnKey:
		if text == "" || core.NamesThisMac(text) {
			return core.SetSpaceNewWorktreesOn{SpaceID: sp.ID}, nil
		}
		h, ok := st.RemEnvByName(text)
		if !ok {
			return nil, fmt.Errorf("no remote environment named %q: list_remote_environments lists them; %q is the Mac", text, core.ThisMac)
		}
		return core.SetSpaceNewWorktreesOn{SpaceID: sp.ID, RemEnv: h.ID}, nil
	case key == core.RepoTrustKey:
		if sp.Path == "" {
			return nil, fmt.Errorf("%s has no folder: there is no repository's file to trust", sp.Name)
		}
		switch text {
		case core.RepoTrustTrusted, core.RepoTrustRestricted:
		default:
			return nil, fmt.Errorf("%s takes %s or %s, not %q", key, core.RepoTrustRestricted, core.RepoTrustTrusted, text)
		}
		return core.SetRepoTrust{SpaceID: sp.ID, Trusted: text == core.RepoTrustTrusted, Asker: core.TrustByCard, Via: core.TrustViaCard}, nil
	case key == "mac.github-reads":
		rows, err := ParseGitHubReads(text)
		if err != nil {
			return nil, err
		}
		return core.SetGitHubGrants{SpaceID: sp.ID, Rows: rows}, nil
	case key == GitHubWritesKey:
		rows, err := ParseGitHubWrites(text)
		if err != nil {
			return nil, err
		}
		return core.SetGitHubWritesAll{SpaceID: sp.ID, Rows: rows}, nil
	case key == ChangesKey:
		c, err := ParseChanges(text)
		if err != nil {
			return nil, err
		}
		return core.SetSpaceChanges{SpaceID: sp.ID, Changes: c}, nil
	case key == core.ForwardRulesKey:
		ports, err := ParseForwardRules(text)
		if err != nil {
			return nil, err
		}
		return core.SetForwardRules{SpaceID: sp.ID, Ports: ports}, nil
	case strings.HasPrefix(key, ScriptKeyPrefix):
		sc, ok := scriptOf(scripts, key)
		if !ok {
			return nil, fmt.Errorf("%s names no script of %s's files that asks: Settings › %s › Runs on your Mac lists them", key, sp.Name, sp.Name)
		}
		if text != ScriptAsks {
			return nil, fmt.Errorf("%s takes asks only (Stop Allowing, Ask Again): a script is allowed at its own prompt, which shows its text", key)
		}
		now, _ := MacText(st, sp, scripts, key)
		switch now {
		case ScriptAllowed:
			return core.StopAllowingScript{Repo: sp.Repo(), Hash: sc.Hash()}, nil
		case ScriptNever:
			return core.AskScriptAgain{Repo: sp.Repo(), Hash: sc.Hash()}, nil
		}
		return nil, fmt.Errorf("%s asks already", key)
	}
	return nil, fmt.Errorf("%s is no This Mac row a proposal changes", key)
}

func GitHubReadsText(rows []core.GitHubGrantRow) string {
	if len(rows) == 0 {
		return ""
	}
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		b := strings.Builder{}
		b.WriteString("{repo: " + strconv.Quote(r.Repo))
		for _, a := range core.GitHubAreas {
			if v := r.Areas[a]; v == core.GrantYes || v == core.GrantNo {
				b.WriteString(", " + string(a) + ": " + string(v))
			}
		}
		b.WriteString("}")
		parts = append(parts, b.String())
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func ParseGitHubReads(text string) ([]core.GitHubGrantRow, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var raw []map[string]string
	if err := yaml.Unmarshal([]byte(text), &raw); err != nil {
		return nil, errors.New(`mac.github-reads is a list of rows in order, the first naming a repository deciding: [{repo: "owner/name", code: yes, issues: no}, {repo: "*", code: no}]`)
	}
	var out []core.GitHubGrantRow
	for i, m := range raw {
		repo := strings.TrimSpace(m["repo"])
		if repo == "" {
			return nil, fmt.Errorf("mac.github-reads row %d has no repo", i+1)
		}
		if !(core.GitHubGrantRow{Repo: repo}).EveryOther() && repo != core.SearchesRow {
			owner, name, ok := strings.Cut(repo, "/")
			if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
				return nil, fmt.Errorf("mac.github-reads row %d: %q is no repository: owner/name, owner/*, * or searches", i+1, repo)
			}
		}
		if slices.ContainsFunc(out, func(r core.GitHubGrantRow) bool { return strings.EqualFold(r.Repo, repo) }) {
			return nil, fmt.Errorf("mac.github-reads names %s twice", repo)
		}
		row := core.GitHubGrantRow{Repo: repo, Areas: map[core.GitHubArea]core.GrantAnswer{}}
		for k, v := range m {
			if k == "repo" {
				continue
			}
			area := core.GitHubArea(k)
			if !slices.Contains(core.GitHubAreas, area) {
				return nil, fmt.Errorf("mac.github-reads row %d: %q is no area: %s", i+1, k, areaWords())
			}
			switch v := strings.ToLower(strings.TrimSpace(v)); v {
			case "yes", "no":
				row.Areas[area] = core.GrantAnswer(v)
			case "ask", "":
			default:
				return nil, fmt.Errorf("mac.github-reads row %d: %s takes yes, ask or no, not %q", i+1, k, v)
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func areaWords() string {
	var out []string
	for _, a := range core.GitHubAreas {
		out = append(out, string(a))
	}
	return strings.Join(out, ", ")
}

func repoRowWords(repo string) string {
	switch repo {
	case core.EveryOtherRepo:
		return "every other repo"
	case core.EveryOtherPublic:
		return "every other public repo"
	case core.EveryOtherPrivate:
		return "every other private repo"
	case core.SearchesRow:
		return "searches across GitHub"
	}
	return core.RepoWords(repo)
}

func githubReadsWords(text string) string {
	rows, err := ParseGitHubReads(text)
	if err != nil {
		return text
	}
	if len(rows) == 0 {
		return "this space's repos and public ones without asking, others ask"
	}
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		name := repoRowWords(r.Repo)
		var yes, no []string
		for _, a := range core.GitHubAreas {
			switch r.Areas[a] {
			case core.GrantYes:
				yes = append(yes, string(a))
			case core.GrantNo:
				no = append(no, string(a))
			}
		}
		var said []string
		if len(yes) > 0 {
			said = append(said, "reads "+strings.Join(yes, ", "))
		}
		if len(no) > 0 {
			said = append(said, "never "+strings.Join(no, ", "))
		}
		if len(said) == 0 {
			said = append(said, "asks")
		}
		parts = append(parts, name+": "+strings.Join(said, "; "))
	}
	return strings.Join(parts, " · ")
}

func githubReads(_ Row, old, new string) Direction {
	was, err1 := ParseGitHubReads(old)
	now, err2 := ParseGitHubReads(new)
	if err1 != nil || err2 != nil {
		return Looser
	}
	rank := func(rows []core.GitHubGrantRow, repo string, a core.GitHubArea, vis core.Visibility) int {
		answer, _ := core.GitHubReadIn(rows, repo, a, vis)
		return answerRank(answer)
	}
	return byRepos(slices.Concat(was, now), core.GitHubAreas, func(repo string, a core.GitHubArea, vis core.Visibility) (int, int) {
		return rank(was, repo, a, vis), rank(now, repo, a, vis)
	})
}

func byRepos(rows []core.GitHubGrantRow, areas []core.GitHubArea, ranks func(repo string, a core.GitHubArea, vis core.Visibility) (was, now int)) Direction {
	var repos []string
	for _, r := range rows {
		switch {
		case r.EveryOther():
		case r.Repo == core.SearchesRow:
			repos = append(repos, core.EveryOtherRepo)
		case strings.HasSuffix(r.Repo, "/*"):
			repos = append(repos, strings.TrimSuffix(r.Repo, "*")+"\x00other")
		default:
			repos = append(repos, r.Repo)
		}
	}
	repos = append(repos, "\x00other/\x00other")
	d := Neutral
	for _, repo := range repos {
		for _, vis := range []core.Visibility{core.VisibilityPublic, core.VisibilityUnknown} {
			for _, a := range areas {
				switch w, n := ranks(repo, a, vis); {
				case n > w:
					return Looser
				case n < w:
					d = Tighter
				}
			}
		}
	}
	return d
}

func macValueLabel(key, text string) (string, bool) {
	switch {
	case key == "mac.github-reads":
		return githubReadsWords(text), true
	case key == GitHubWritesKey:
		return githubWritesWords(text), true
	case key == ChangesKey:
		return changesWords(text), true
	case key == core.RepoTrustKey:
		switch strings.TrimSpace(text) {
		case core.RepoTrustTrusted:
			return "Trusted", true
		case core.RepoTrustRestricted:
			return "Restricted", true
		}
	case key == core.ForwardRulesKey:
		return forwardRulesWords(text), true
	case strings.HasPrefix(key, ScriptKeyPrefix):
		switch strings.TrimSpace(text) {
		case ScriptAllowed:
			return "Allowed", true
		case ScriptAsks:
			return "Asks first", true
		case ScriptNever:
			return "Doesn't run", true
		}
	}
	return "", false
}

func ParseForwardRules(text string) ([]int, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var ports []int
	if err := yaml.Unmarshal([]byte(text), &ports); err != nil {
		return nil, fmt.Errorf("%s is a list of the sandbox's ports, forwarded to the same number on this Mac's localhost: [3000, 5432]", core.ForwardRulesKey)
	}
	for _, p := range ports {
		if p < 1 || p > 65535 {
			return nil, fmt.Errorf("%s: %d is no port: a port is 1 to 65535", core.ForwardRulesKey, p)
		}
	}
	return ports, nil
}

func forwardRulesWords(text string) string {
	ports, err := ParseForwardRules(text)
	if err != nil {
		return text
	}
	if len(ports) == 0 {
		return "none"
	}
	parts := make([]string, len(ports))
	for i, p := range ports {
		parts[i] = strconv.Itoa(p) + " → localhost:" + strconv.Itoa(p)
	}
	return strings.Join(parts, ", ")
}
