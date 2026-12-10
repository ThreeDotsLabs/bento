package secrets

import (
	"math"
	"slices"
	"sort"
	"strings"
)

const allowSignature = "gitleaks:allow"

type found struct {
	Finding
	secret string
}

func (rs *ruleset) Scan(path string, lines []Line) []Finding {
	if pathAllowed(rs.global, path) {
		return nil
	}
	var all []found
	for _, run := range runs(lines) {
		all = append(all, rs.scanRun(path, run)...)
	}
	for _, r := range rs.rules {
		if r.re == nil && r.path.MatchString(path) && !pathAllowed(r.allowlists, path) {
			all = append(all, found{Finding: rs.finding(r, path, 0, path), secret: path})
		}
	}
	return withoutGenericRepeats(all)
}

type run struct {
	text   string
	starts []int
	first  int
}

func runs(lines []Line) []run {
	var out []run
	for i := 0; i < len(lines); {
		j := i + 1
		for j < len(lines) && lines[j].N == lines[j-1].N+1 {
			j++
		}
		var b strings.Builder
		r := run{first: lines[i].N}
		for k, l := range lines[i:j] {
			if k > 0 {
				b.WriteByte('\n')
			}
			r.starts = append(r.starts, b.Len())
			b.WriteString(l.Text)
		}
		r.text = b.String()
		out = append(out, r)
		i = j
	}
	return out
}

func (r run) lineAt(offset int) int {
	return sort.Search(len(r.starts), func(i int) bool { return r.starts[i] > offset }) - 1
}

func (r run) linesOf(start, end int) string {
	from := r.starts[r.lineAt(start)]
	to := len(r.text)
	if last := r.lineAt(max(end-1, start)); last+1 < len(r.starts) {
		to = r.starts[last+1] - 1
	}
	return r.text[from:to]
}

func (rs *ruleset) scanRun(path string, rn run) []found {
	lower := strings.ToLower(rn.text)
	want := make([]bool, len(rs.rules))
	for _, i := range rs.always {
		want[i] = true
	}
	for _, k := range rs.keywords {
		if strings.Contains(lower, k) {
			for _, i := range rs.byKeyword[k] {
				want[i] = true
			}
		}
	}
	var out []found
	for i, r := range rs.rules {
		if want[i] && r.re != nil {
			out = append(out, rs.scanRule(r, path, rn)...)
		}
	}
	return out
}

func (rs *ruleset) scanRule(r *rule, path string, rn run) []found {
	if pathAllowed(r.allowlists, path) {
		return nil
	}
	if r.path != nil && !r.path.MatchString(path) {
		return nil
	}
	var out []found
	for _, m := range r.re.FindAllStringIndex(rn.text, -1) {
		match := rn.text[m[0]:m[1]]
		secret := strings.Trim(match, "\n")
		start := m[0] + strings.Index(match, secret)
		end := start + len(secret)
		line := rn.linesOf(start, end)
		if strings.Contains(line, allowSignature) {
			continue
		}
		matchText := secret
		if groups := r.re.FindStringSubmatch(matchText); len(groups) >= 2 {
			if r.secretGroup > 0 {
				secret = groups[r.secretGroup]
			} else {
				for _, g := range groups[1:] {
					if g != "" {
						secret = g
						break
					}
				}
			}
		}
		if r.entropy != 0 && shannonEntropy(secret) <= r.entropy {
			continue
		}
		if findingAllowed(rs.global, path, secret, matchText, line) || findingAllowed(r.allowlists, path, secret, matchText, line) {
			continue
		}
		f := rs.finding(r, path, rn.first+rn.lineAt(start), secret)
		out = append(out, found{Finding: f, secret: secret})
	}
	return out
}

func (rs *ruleset) finding(r *rule, path string, line int, secret string) Finding {
	return Finding{RuleID: r.id, Name: r.name, Path: path, Line: line, Fingerprint: fingerprint(r.id, secret)}
}

func pathAllowed(lists []*allowlist, path string) bool {
	if path == "" {
		return false
	}
	for _, a := range lists {
		ok := a.paths != nil && a.paths.MatchString(path)
		if a.and {
			if a.regexes != nil || len(a.stopwords) > 0 {
				continue
			}
			ok = ok && a.commits == 0
		}
		if ok {
			return true
		}
	}
	return false
}

func findingAllowed(lists []*allowlist, path, secret, match, line string) bool {
	for _, a := range lists {
		target := secret
		switch a.regexTarget {
		case "match":
			target = match
		case "line":
			target = line
		}
		regexOK := target != "" && a.regexes != nil && a.regexes.MatchString(target)
		stopOK := a.hasStopword(secret)
		if !a.and {
			if regexOK || stopOK {
				return true
			}
			continue
		}
		ok := a.commits == 0
		if a.paths != nil {
			ok = ok && path != "" && a.paths.MatchString(path)
		}
		if a.regexes != nil {
			ok = ok && regexOK
		}
		if len(a.stopwords) > 0 {
			ok = ok && stopOK
		}
		if ok {
			return true
		}
	}
	return false
}

func (a *allowlist) hasStopword(secret string) bool {
	if secret == "" || len(a.stopwords) == 0 {
		return false
	}
	s := strings.ToLower(secret)
	for _, w := range a.stopwords {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func withoutGenericRepeats(all []found) []Finding {
	var out []Finding
	for _, f := range all {
		if !isGeneric(f.RuleID) || !coveredBySpecific(f, all) {
			out = append(out, f.Finding)
		}
	}
	return out
}

func coveredBySpecific(f found, all []found) bool {
	for _, g := range all {
		if g.Line == f.Line && g.RuleID != f.RuleID && !isGeneric(g.RuleID) && strings.Contains(g.secret, f.secret) {
			return true
		}
	}
	return false
}

func isGeneric(id string) bool {
	return strings.Contains(strings.ToLower(id), "generic")
}

func shannonEntropy(s string) float64 {
	if s == "" {
		return 0
	}
	counts := map[rune]int{}
	for _, c := range s {
		counts[c]++
	}
	var e float64
	inv := 1 / float64(len(s))
	for _, n := range counts {
		freq := float64(n) * inv
		e -= freq * math.Log2(freq)
	}
	return e
}

func Hide(text string, mark func(Finding) string) (string, []Finding) {
	rs := Default().(*ruleset)
	var lines []Line
	for i, l := range strings.Split(text, "\n") {
		lines = append(lines, Line{N: i + 1, Text: l})
	}
	var all []found
	for _, run := range runs(lines) {
		all = append(all, rs.scanRun("terminal", run)...)
	}
	kept := withoutGenericRepeats(all)
	var out []Finding
	for _, f := range all {
		if !slices.ContainsFunc(kept, func(k Finding) bool { return k.Fingerprint == f.Fingerprint && k.RuleID == f.RuleID }) || f.secret == "" || !strings.Contains(text, f.secret) {
			continue
		}
		text = strings.ReplaceAll(text, f.secret, mark(f.Finding))
		out = append(out, f.Finding)
	}
	return text, out
}

type Glimpse struct {
	Finding
	Shown string
}

func InText(text string) []Glimpse {
	rs := Default().(*ruleset)
	var lines []Line
	for i, l := range strings.Split(text, "\n") {
		lines = append(lines, Line{N: i + 1, Text: l})
	}
	var all []found
	for _, run := range runs(lines) {
		all = append(all, rs.scanRun("text", run)...)
	}
	kept := withoutGenericRepeats(all)
	var out []Glimpse
	for _, f := range all {
		if !slices.ContainsFunc(kept, func(k Finding) bool { return k.Fingerprint == f.Fingerprint && k.RuleID == f.RuleID }) ||
			slices.ContainsFunc(out, func(g Glimpse) bool { return g.Fingerprint == f.Fingerprint }) {
			continue
		}
		out = append(out, Glimpse{Finding: f.Finding, Shown: glimpseOf(f.secret)})
	}
	return out
}

func glimpseOf(secret string) string {
	r := []rune(secret)
	if len(r) <= 8 {
		return "…"
	}
	head := min(13, len(r)/3)
	return string(r[:head]) + "…" + string(r[len(r)-4:])
}
