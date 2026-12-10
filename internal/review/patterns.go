package review

import (
	"bufio"
	"bytes"
	"path"
	"slices"
	"strings"
)

type Is string

const (
	IsGenerated Is = "generated"
	IsVendored  Is = "vendored"
	IsLock      Is = "lock"
	IsFixture   Is = "fixture"
	IsAlways    Is = "always-review"
)

var Kinds = []Is{IsGenerated, IsVendored, IsLock, IsFixture, IsAlways}

func (i Is) Label() string {
	switch i {
	case IsGenerated:
		return "Generated"
	case IsVendored:
		return "Vendored"
	case IsLock:
		return "Lock file"
	case IsFixture:
		return "Fixture"
	case IsAlways:
		return "Always review"
	}
	return string(i)
}

func (i Is) Rule() Rule {
	switch i {
	case IsGenerated:
		return RuleGenerated
	case IsVendored:
		return RuleVendored
	case IsLock:
		return RuleLock
	case IsFixture:
		return RuleFixture
	}
	return ""
}

type Source string

const (
	FromGitattributes Source = ".gitattributes"
	FromBuiltin       Source = "built-in"
	FromProject       Source = "project"
	FromLocal         Source = "only me"
)

type Pattern struct {
	Glob string
	Is   Is
	From Source
	File string
}

func (p Pattern) String() string {
	g := p.Glob
	if p.Is == IsAlways {
		g = "!" + g
	}
	from := string(p.From)
	if p.From == FromGitattributes && p.File != "" {
		from = p.File
	}
	return g + " (" + from + ")"
}

var builtinPatterns = func() []Pattern {
	var out []Pattern
	add := func(is Is, globs ...string) {
		for _, g := range globs {
			out = append(out, Pattern{Glob: g, Is: is, From: FromBuiltin})
		}
	}
	add(IsLock, "go.sum", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "uv.lock", "Cargo.lock", "Gemfile.lock", "poetry.lock", "composer.lock", "Pipfile.lock", ".terraform.lock.hcl")
	add(IsVendored, "vendor/", "node_modules/", "dist/")
	add(IsGenerated, "*.pb.go", "*.pb.gw.go", "*.gen.go", "*.sql.go", "*.bob.go", "*_templ.go", "*.min.js", "*.min.css", "*.map", "*.snap")
	add(IsFixture, "testdata/", "__snapshots__/", "*.golden", "*_golden.*")
	return out
}()

func BuiltinPatterns() []Pattern {
	return append([]Pattern(nil), builtinPatterns...)
}

func ParseGitattributes(file string, content []byte) []Pattern {
	dir := path.Dir(file)
	if dir == "." {
		dir = ""
	}
	var out []Pattern
	sc := bufio.NewScanner(bytes.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		var is Is
		for _, attr := range fields[1:] {
			switch attr {
			case "linguist-generated", "linguist-generated=true":
				is = IsGenerated
			case "linguist-vendored", "linguist-vendored=true":
				is = IsVendored
			case "-linguist-generated", "linguist-generated=false", "-linguist-vendored", "linguist-vendored=false":
				is = IsAlways
			}
		}
		if is == "" {
			continue
		}
		out = append(out, Pattern{Glob: scopeGlob(dir, fields[0]), Is: is, From: FromGitattributes, File: file})
	}
	return out
}

func scopeGlob(dir, glob string) string {
	if dir == "" {
		return glob
	}
	if strings.Contains(strings.TrimSuffix(glob, "/"), "/") {
		return dir + "/" + strings.TrimPrefix(glob, "/")
	}
	return dir + "/**/" + glob
}

type PatternSet struct {
	always, own, attrs, builtins []compiled
}

type compiled struct {
	Pattern
	glob Glob
}

func NewPatternSet(patterns []Pattern, disabled []string) PatternSet {
	off := map[string]bool{}
	for _, d := range disabled {
		off[strings.TrimPrefix(strings.TrimSpace(d), "!")] = true
	}
	var s PatternSet
	var local, project []compiled
	for _, p := range patterns {
		if off[p.Glob] {
			continue
		}
		g, err := ParseGlob(p.Glob)
		if err != nil {
			continue
		}
		c := compiled{p, g}
		switch {
		case p.Is == IsAlways || g.Always:
			c.Is = IsAlways
			s.always = append(s.always, c)
		case p.From == FromLocal:
			local = append(local, c)
		case p.From == FromProject:
			project = append(project, c)
		case p.From == FromGitattributes:
			s.attrs = append(s.attrs, c)
		default:
			s.builtins = append(s.builtins, c)
		}
	}
	s.own = append(local, project...)
	for i, j := 0, len(s.attrs)-1; i < j; i, j = i+1, j-1 {
		s.attrs[i], s.attrs[j] = s.attrs[j], s.attrs[i]
	}
	slices.SortStableFunc(s.attrs, func(a, b compiled) int {
		return strings.Count(b.File, "/") - strings.Count(a.File, "/")
	})
	return s
}

func (s PatternSet) Match(p string) (Pattern, bool) {
	return firstMatch(p, s.always, s.own, s.attrs, s.builtins)
}

func (s PatternSet) Beneath(p string) (Pattern, bool) {
	return firstMatch(p, s.own, s.attrs, s.builtins)
}

func firstMatch(p string, lists ...[]compiled) (Pattern, bool) {
	for _, list := range lists {
		for _, c := range list {
			if c.glob.Match(p) {
				return c.Pattern, true
			}
		}
	}
	return Pattern{}, false
}

type Matches struct {
	Count int
	First []string
}

func CountMatches(g Glob, paths []string, first int) Matches {
	var m Matches
	for _, p := range paths {
		if g.Match(p) {
			m.Count++
			if len(m.First) < first {
				m.First = append(m.First, p)
			}
		}
	}
	return m
}

const HeaderCap = 500

type MatchedFiles struct {
	Paths   []string
	Headers map[string]string
}

func MatchAll(g Glob, paths []string) []string {
	var out []string
	for _, p := range paths {
		if g.Match(p) {
			out = append(out, p)
		}
	}
	return out
}

func Generator(header string) string {
	_, rest, ok := strings.Cut(header, "generated by ")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimSpace(rest), " ")
	name = strings.TrimRight(name, ".,;:")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return name
}
