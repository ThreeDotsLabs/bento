package secrets

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type rule struct {
	id          string
	name        string
	re          *regexp.Regexp
	secretGroup int
	entropy     float64
	path        *regexp.Regexp
	keywords    []string
	allowlists  []*allowlist
}

type allowlist struct {
	and         bool
	commits     int
	paths       *regexp.Regexp
	regexTarget string
	regexes     *regexp.Regexp
	stopwords   []string
}

type skipped struct {
	id     string
	reason string
}

type ruleset struct {
	rules     []*rule
	global    []*allowlist
	skipped   []skipped
	keywords  []string
	byKeyword map[string][]int
	always    []int
}

var (
	topKeys       = []string{"title", "description", "minversion", "rules", "allowlist", "allowlists"}
	ruleKeys      = []string{"id", "description", "regex", "secretgroup", "entropy", "path", "keywords", "tags", "allowlist", "allowlists"}
	allowlistKeys = []string{"description", "condition", "commits", "paths", "regextarget", "regexes", "stopwords"}
	globalKeys    = append(slices.Clone(allowlistKeys), "targetrules")
)

type fileConfig struct {
	Rules      []fileRule      `toml:"rules"`
	Allowlist  *fileAllowlist  `toml:"allowlist"`
	Allowlists []fileAllowlist `toml:"allowlists"`
}

type fileRule struct {
	ID          string          `toml:"id"`
	Description string          `toml:"description"`
	Regex       string          `toml:"regex"`
	SecretGroup int             `toml:"secretGroup"`
	Entropy     float64         `toml:"entropy"`
	Path        string          `toml:"path"`
	Keywords    []string        `toml:"keywords"`
	Allowlist   *fileAllowlist  `toml:"allowlist"`
	Allowlists  []fileAllowlist `toml:"allowlists"`
}

type fileAllowlist struct {
	Condition   string   `toml:"condition"`
	Commits     []string `toml:"commits"`
	Paths       []string `toml:"paths"`
	RegexTarget string   `toml:"regexTarget"`
	Regexes     []string `toml:"regexes"`
	StopWords   []string `toml:"stopwords"`
	TargetRules []string `toml:"targetRules"`
}

func parse(data []byte) (*ruleset, error) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if k := unknownKey(raw, topKeys); k != "" {
		return nil, fmt.Errorf("the file has %q, which the scanner does not read", k)
	}
	var cfg fileConfig
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	rawRules, _ := raw["rules"].([]any)

	rs := &ruleset{byKeyword: map[string][]int{}}

	globals := cfg.Allowlists
	rawGlobals, _ := raw["allowlists"].([]any)
	if cfg.Allowlist != nil {
		if len(globals) > 0 {
			return nil, errors.New("[allowlist] and [[allowlists]] are both there; gitleaks refuses that")
		}
		globals = []fileAllowlist{*cfg.Allowlist}
		rawGlobals = []any{raw["allowlist"]}
	}
	targeted := map[string][]*allowlist{}
	for i, fa := range globals {
		if k := unknownKey(rawGlobals[i], globalKeys); k != "" {
			return nil, fmt.Errorf("global allowlist %d: %q is not read by the scanner", i+1, k)
		}
		a, err := compileAllowlist(fa)
		if err != nil {
			return nil, fmt.Errorf("global allowlist %d: %w", i+1, err)
		}
		if len(fa.TargetRules) == 0 {
			rs.global = append(rs.global, a)
			continue
		}
		for _, id := range fa.TargetRules {
			targeted[id] = append(targeted[id], a)
		}
	}

	for i, fr := range cfg.Rules {
		r, reason := compileRule(fr, rawRules[i])
		if reason != "" {
			rs.skipped = append(rs.skipped, skipped{id: fr.ID, reason: reason})
			continue
		}
		r.allowlists = append(r.allowlists, targeted[r.id]...)
		delete(targeted, r.id)
		rs.add(r)
	}
	for id := range targeted {
		if !slices.ContainsFunc(rs.skipped, func(s skipped) bool { return s.id == id }) {
			return nil, fmt.Errorf("a global allowlist targets %q, which is not a rule", id)
		}
	}
	sort.Strings(rs.keywords)
	return rs, nil
}

func (rs *ruleset) add(r *rule) {
	i := len(rs.rules)
	rs.rules = append(rs.rules, r)
	if len(r.keywords) == 0 {
		rs.always = append(rs.always, i)
		return
	}
	for _, k := range r.keywords {
		if _, ok := rs.byKeyword[k]; !ok {
			rs.keywords = append(rs.keywords, k)
		}
		rs.byKeyword[k] = append(rs.byKeyword[k], i)
	}
}

func compileRule(fr fileRule, raw any) (*rule, string) {
	if strings.TrimSpace(fr.ID) == "" {
		return nil, "it has no id"
	}
	if k := unknownKey(raw, ruleKeys); k != "" {
		return nil, fmt.Sprintf("it uses %q, which the scanner does not read", k)
	}
	if fr.Regex == "" && fr.Path == "" {
		return nil, "it has neither a regex nor a path"
	}
	r := &rule{
		id:          fr.ID,
		name:        nameOf(fr.ID, fr.Description),
		secretGroup: fr.SecretGroup,
		entropy:     fr.Entropy,
	}
	var err error
	if fr.Regex != "" {
		if r.re, err = regexp.Compile(fr.Regex); err != nil {
			return nil, "its regex does not compile in Go: " + err.Error()
		}
		if r.secretGroup > r.re.NumSubexp() {
			return nil, fmt.Sprintf("its secretGroup %d is past the regex's %d groups", r.secretGroup, r.re.NumSubexp())
		}
	}
	if fr.Path != "" {
		if r.path, err = regexp.Compile(fr.Path); err != nil {
			return nil, "its path does not compile in Go: " + err.Error()
		}
	}
	for _, k := range fr.Keywords {
		k = strings.ToLower(k)
		if !slices.Contains(r.keywords, k) {
			r.keywords = append(r.keywords, k)
		}
	}

	lists := fr.Allowlists
	rawLists, _ := rawMap(raw)["allowlists"].([]any)
	if fr.Allowlist != nil {
		if len(lists) > 0 {
			return nil, "it has both [rules.allowlist] and [[rules.allowlists]]"
		}
		lists = []fileAllowlist{*fr.Allowlist}
		rawLists = []any{rawMap(raw)["allowlist"]}
	}
	for i, fa := range lists {
		if k := unknownKey(rawLists[i], allowlistKeys); k != "" {
			return nil, fmt.Sprintf("its allowlist uses %q, which the scanner does not read", k)
		}
		a, err := compileAllowlist(fa)
		if err != nil {
			return nil, "its allowlist: " + err.Error()
		}
		r.allowlists = append(r.allowlists, a)
	}
	return r, ""
}

func compileAllowlist(fa fileAllowlist) (*allowlist, error) {
	a := &allowlist{commits: len(fa.Commits)}
	switch strings.ToUpper(fa.Condition) {
	case "AND", "&&":
		a.and = true
	case "", "OR", "||":
	default:
		return nil, fmt.Errorf("unknown condition %q", fa.Condition)
	}
	switch fa.RegexTarget {
	case "", "secret":
	case "match", "line":
		a.regexTarget = fa.RegexTarget
	default:
		return nil, fmt.Errorf("unknown regexTarget %q", fa.RegexTarget)
	}
	if len(fa.Commits) == 0 && len(fa.Paths) == 0 && len(fa.Regexes) == 0 && len(fa.StopWords) == 0 {
		return nil, errors.New("it checks nothing: no commits, paths, regexes or stopwords")
	}
	var err error
	if a.paths, err = joinOr(fa.Paths); err != nil {
		return nil, fmt.Errorf("a path does not compile in Go: %w", err)
	}
	if a.regexes, err = joinOr(fa.Regexes); err != nil {
		return nil, fmt.Errorf("a regex does not compile in Go: %w", err)
	}
	for _, w := range fa.StopWords {
		w = strings.ToLower(w)
		if !slices.Contains(a.stopwords, w) {
			a.stopwords = append(a.stopwords, w)
		}
	}
	return a, nil
}

func joinOr(patterns []string) (*regexp.Regexp, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	for _, p := range patterns {
		if _, err := regexp.Compile(p); err != nil {
			return nil, err
		}
	}
	return regexp.Compile("(?:" + strings.Join(patterns, "|") + ")")
}

func rawMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func unknownKey(v any, known []string) string {
	var keys []string
	for k := range rawMap(v) {
		if !slices.Contains(known, strings.ToLower(k)) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Strings(keys)
	return keys[0]
}
