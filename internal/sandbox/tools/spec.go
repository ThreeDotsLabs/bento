package tools

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type SpecKind int

const (
	Latest SpecKind = iota
	LTSSpec
	Major
	Minor
	Exact
)

type Spec struct {
	Text string
	Kind SpecKind
}

var specRe = regexp.MustCompile(`^\d+(\.\d+)*(\+\d+(\.\d+)*(\.LTS)?)?$`)

func ParseSpec(s string) (Spec, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "latest":
		return Spec{Text: s, Kind: Latest}, nil
	case "lts":
		return Spec{Text: s, Kind: LTSSpec}, nil
	}
	num := strings.TrimPrefix(s, "v")
	num = strings.TrimSuffix(strings.TrimSuffix(num, ".x"), ".X")
	if !specRe.MatchString(num) || num != strings.TrimPrefix(s, "v") && strings.Count(num, ".") > 1 {
		return Spec{}, fmt.Errorf("%q isn't a valid version; enter latest, lts, or a version like 24, 24.11, or 24.11.1", s)
	}
	s = num
	kind := Exact
	if !strings.Contains(s, "+") {
		switch strings.Count(s, ".") {
		case 0:
			kind = Major
		case 1:
			kind = Minor
		}
	}
	return Spec{Text: s, Kind: kind}, nil
}

func (s Spec) Words() string {
	switch s.Kind {
	case Latest:
		return "the newest"
	case LTSSpec:
		return "the newest LTS"
	case Major, Minor:
		return "the newest " + s.Text + ".x"
	}
	return "exactly " + s.Text
}

var stableRe = regexp.MustCompile(`^\d+(\.\d+)*(\+\d+(\.\d+)*(\.LTS)?)?$`)

func (t Tool) releases(listed []string) []string {
	var out []string
	for _, v := range listed {
		v = strings.TrimSpace(v)
		if t.Prefix != "" {
			var ok bool
			if v, ok = strings.CutPrefix(v, t.Prefix); !ok {
				continue
			}
		}
		if stableRe.MatchString(v) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return Compare(b, a) })
	return out
}

func Compare(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	v, build, _ := strings.Cut(v, "+")
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	if build != "" {
		out = append(out, 0)
		for _, p := range strings.Split(build, ".") {
			if n, err := strconv.Atoi(p); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

func major(v string) int {
	n, _ := strconv.Atoi(strings.SplitN(strings.SplitN(v, "+", 2)[0], ".", 2)[0])
	return n
}

func LineParts(name string) int {
	if name == "node" || name == "java" {
		return 1
	}
	return 2
}

func LineOf(name, version string) string {
	version, _, _ = strings.Cut(version, "+")
	parts := strings.Split(version, ".")
	if n := LineParts(name); len(parts) > n {
		parts = parts[:n]
	}
	return strings.Join(parts, ".")
}

func inLine(v, spec string) bool {
	return v == spec || strings.HasPrefix(v, spec+".") || strings.HasPrefix(v, spec+"+")
}

func (t Tool) candidates(s Spec, listed []string) ([]string, error) {
	rel := t.releases(listed)
	var out []string
	switch s.Kind {
	case Latest:
		out = rel
	case LTSSpec:
		if t.LTS == NoLTS {
			return nil, fmt.Errorf("%s has no LTS releases; enter latest or a version", t.Title)
		}
		majors := map[int]bool{}
		for _, v := range rel {
			majors[major(v)] = true
		}
		for _, v := range rel {
			if t.isLTS(major(v), majors) {
				out = append(out, v)
			}
		}
	case Exact:
		for _, v := range rel {
			if v == s.Text || !strings.Contains(s.Text, "+") && strings.HasPrefix(v, s.Text+"+") {
				out = append(out, v)
			}
		}
	default:
		for _, v := range rel {
			if inLine(v, s.Text) {
				out = append(out, v)
			}
		}
	}
	if len(out) == 0 {
		e := NoVersionError{Tool: t.Title, Spec: s.Text}
		if len(rel) > 0 {
			e.Newest = rel[0]
		}
		return nil, e
	}
	return out, nil
}

func (t Tool) isLTS(m int, majors map[int]bool) bool {
	switch t.LTS {
	case LTSEven:
		return m%2 == 0 && majors[m+1]
	case LTSJava:
		return m == 8 || m == 11 || m >= 17 && (m-17)%4 == 0
	}
	return false
}
