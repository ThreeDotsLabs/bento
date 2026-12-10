package seatbelt

import (
	"regexp"
	"strings"
)

func Access(profile, path string) (read, write bool) {
	for _, r := range parseRules(profile) {
		if !r.matches(path) {
			continue
		}
		if r.read {
			read = r.allow
		}
		if r.write {
			write = r.allow
		}
	}
	return read, write
}

type rule struct {
	allow, read, write bool
	literals, subpaths []string
	regexes            []*regexp.Regexp
}

func (r rule) matches(p string) bool {
	for _, l := range r.literals {
		if p == l {
			return true
		}
	}
	for _, s := range r.subpaths {
		if p == s || strings.HasPrefix(p, strings.TrimSuffix(s, "/")+"/") {
			return true
		}
	}
	for _, re := range r.regexes {
		if re.MatchString(p) {
			return true
		}
	}
	return false
}

var (
	ruleHead = regexp.MustCompile(`^\((allow|deny) ((?:file-[a-z*-]+ ?)+)`)
	filter   = regexp.MustCompile(`\((literal|subpath) "((?:[^"\\]|\\.)*)"\)|\(regex #"((?:[^"\\]|\\.)*)"\)`)
)

func parseRules(profile string) []rule {
	var out []rule
	var cur strings.Builder
	depth := 0
	for _, line := range strings.Split(profile, "\n") {
		t := strings.TrimSpace(line)
		if depth == 0 && (t == "" || strings.HasPrefix(t, ";")) {
			continue
		}
		cur.WriteString(t + " ")
		depth += strings.Count(t, "(") - strings.Count(t, ")")
		if depth > 0 {
			continue
		}
		if r, ok := parseRule(strings.TrimSpace(cur.String())); ok {
			out = append(out, r)
		}
		cur.Reset()
		depth = 0
	}
	return out
}

func parseRule(s string) (rule, bool) {
	m := ruleHead.FindStringSubmatch(s)
	if m == nil {
		return rule{}, false
	}
	r := rule{allow: m[1] == "allow"}
	for _, op := range strings.Fields(m[2]) {
		switch op {
		case "file-read*", "file-read-data":
			r.read = true
		case "file-write*", "file-write-data", "file-write-create":
			r.write = true
		}
	}
	if !r.read && !r.write {
		return rule{}, false
	}
	for _, f := range filter.FindAllStringSubmatch(s[len(m[0]):], -1) {
		switch {
		case f[1] == "literal":
			r.literals = append(r.literals, unquote(f[2]))
		case f[1] == "subpath":
			r.subpaths = append(r.subpaths, unquote(f[2]))
		default:
			if re, err := regexp.Compile(f[3]); err == nil {
				r.regexes = append(r.regexes, re)
			}
		}
	}
	return r, true
}

func unquote(s string) string { return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(s) }
