package tools

import (
	"fmt"
	"strconv"
	"strings"
)

type Reading struct {
	Today        string
	Line         string
	Missing, Use string
	Note         string
	Chips        []Chip
}

type Chip struct {
	Label, Spec string
}

func Explain(t Tool, spec string, listed []string) Reading {
	s, err := ParseSpec(spec)
	if err != nil {
		return Reading{}
	}
	rel := t.releases(listed)
	r := Reading{}
	if cands, err := t.candidates(s, listed); err == nil && len(cands) > 0 {
		r.Today = cands[0]
	}
	r.Chips = chips(t, listed, rel, r.Today)
	if r.Today == "" {
		r.Missing, r.Use = missing(t, s, rel)
		return r
	}
	same := ""
	if raw := strings.TrimSpace(spec); raw != s.Text && s.Kind != Latest && s.Kind != LTSSpec {
		same = "The same as " + s.Text + " (how .nvmrc and setup-node write it) · "
	}
	switch s.Kind {
	case Latest:
		r.Line = "Newest release · offers any newer release on Update, including " + nextOf(LineOf(t.Name, rel[0]))
		if pre := newerPre(listed, rel[0], t.Prefix); pre != "" {
			r.Note = "skips pre-releases (" + pre + " is listed, not selected)"
		}
	case LTSSpec:
		r.Line = "Newest LTS release · offers the next LTS line on Update when " + t.Title + " publishes one"
	case Major:
		n := count(rel, s.Text)
		r.Line = same + "Offers newer " + s.Text + ".x on Update (" + nextPatch(r.Today) + ", " + nextMinor(r.Today) + "…) · never " + nextOf(s.Text) + " · " + releasesWord(n) + " in " + s.Text + " so far"
	case Minor:
		r.Line = same + "Offers newer " + s.Text + ".x on Update · never " + nextOf(s.Text)
		if count(rel, s.Text) == 1 {
			r.Note = t.Title + " released only " + r.Today + " in " + s.Text + ": this stays " + r.Today + "."
		}
	case Exact:
		r.Line = "Pinned to " + r.Today + " · won't change automatically"
		if n := newestIn(rel, strconv.Itoa(major(r.Today))); n != "" && Compare(n, r.Today) > 0 {
			r.Note = n + " shows as \"available\" only; nothing changes until you press Update."
		}
	}
	return r
}

func chips(t Tool, listed, rel []string, today string) []Chip {
	if len(rel) == 0 {
		return nil
	}
	var out []Chip
	if today != "" {
		out = append(out, Chip{Label: "Exactly " + today, Spec: today})
		parts := strings.Split(strings.SplitN(today, "+", 2)[0], ".")
		if len(parts) >= 3 {
			minor := parts[0] + "." + parts[1]
			out = append(out, Chip{Label: "Newest " + minor + ".x", Spec: minor})
		}
		if len(parts) >= 2 {
			out = append(out, Chip{Label: "Newest " + parts[0] + ".x", Spec: parts[0]})
		}
	}
	out = append(out, Chip{Label: "Newest of all · " + rel[0], Spec: "latest"})
	if t.LTS != NoLTS {
		if cands, err := t.candidates(Spec{Text: "lts", Kind: LTSSpec}, listed); err == nil && len(cands) > 0 {
			out = append(out, Chip{Label: "LTS · " + cands[0], Spec: "lts"})
		}
	}
	return out
}

func missing(t Tool, s Spec, rel []string) (string, string) {
	if s.Kind == LTSSpec {
		return t.Title + " has no LTS releases; enter latest or a version.", ""
	}
	if len(rel) == 0 {
		return t.Title + " lists no releases.", ""
	}
	if s.Kind == Latest {
		return "", ""
	}
	parts := strings.Split(s.Text, ".")
	for i := len(parts) - 1; i >= 1; i-- {
		line := strings.Join(parts[:i], ".")
		n := count(rel, line)
		if n == 0 {
			continue
		}
		newest := newestIn(rel, line)
		if n == 1 {
			return fmt.Sprintf("%s has no %s: %s had one release, %s.", t.Title, s.Text, line, newest), newest
		}
		return fmt.Sprintf("%s has no %s: %s had %d releases, the newest %s.", t.Title, s.Text, line, n, newest), newest
	}
	return fmt.Sprintf("%s has no %s: its newest is %s.", t.Title, s.Text, rel[0]), rel[0]
}

func count(rel []string, line string) int {
	n := 0
	for _, v := range rel {
		if inLine(v, line) {
			n++
		}
	}
	return n
}

func newestIn(rel []string, line string) string {
	for _, v := range rel {
		if inLine(v, line) {
			return v
		}
	}
	return ""
}

func newerPre(listed []string, newest, prefix string) string {
	best := ""
	for _, v := range listed {
		v = strings.TrimPrefix(strings.TrimSpace(v), prefix)
		if stableRe.MatchString(v) || v == "" || v[0] < '0' || v[0] > '9' {
			continue
		}
		base := strings.FieldsFunc(v, func(r rune) bool { return r == '-' || r == '+' })[0]
		if Compare(base, newest) > 0 && (best == "" || Compare(base, strings.FieldsFunc(best, func(r rune) bool { return r == '-' || r == '+' })[0]) > 0) {
			best = v
		}
	}
	return best
}

func releasesWord(n int) string {
	if n == 1 {
		return "1 release"
	}
	return strconv.Itoa(n) + " releases"
}

func nextOf(line string) string {
	parts := strings.Split(line, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	parts[len(parts)-1] = strconv.Itoa(n + 1)
	return strings.Join(parts, ".")
}

func nextPatch(v string) string {
	parts := strings.Split(strings.SplitN(v, "+", 2)[0], ".")
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	n, _ := strconv.Atoi(parts[2])
	parts[2] = strconv.Itoa(n + 1)
	return strings.Join(parts[:3], ".")
}

func nextMinor(v string) string {
	parts := strings.Split(strings.SplitN(v, "+", 2)[0], ".")
	for len(parts) < 2 {
		parts = append(parts, "0")
	}
	n, _ := strconv.Atoi(parts[1])
	return parts[0] + "." + strconv.Itoa(n+1) + ".0"
}
