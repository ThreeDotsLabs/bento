package measure

import (
	"fmt"
	"math"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Sentence struct {
	Lead string
	Why  string
}

func Tag(step Step, base, v float64) string {
	if step == Start || step == Memory || base <= 0 || v <= 0 {
		return ""
	}
	r := v / base
	switch {
	case r >= 1/1.1 && r <= 1.1:
		return "same"
	case r > 1:
		return times(r) + " slower"
	}
	return times(1/r) + " faster"
}

func Meaning(m Measurement) []Sentence {
	var out []Sentence
	for _, s := range []func(Measurement) (Sentence, bool){testsMeaning, buildMeaning} {
		if sen, ok := s(m); ok {
			out = append(out, sen)
		}
	}
	files := []core.SandboxType{core.SandboxDocker, core.SandboxVM}
	if !hasType(m, core.SandboxDocker) && !hasType(m, core.SandboxVM) {
		files = []core.SandboxType{core.SandboxMac}
	}
	for _, t := range files {
		if sen, ok := filesMeaning(m, t); ok {
			out = append(out, sen)
		}
	}
	return out
}

func sums(m Measurement, step Step) (base core.MeasureSummary, others []core.MeasureSummary, ok bool) {
	for _, t := range m.Types {
		s, found := m.Of(string(step), t)
		if !found || !s.Ran() || s.Median <= 0 {
			continue
		}
		if t == core.SandboxNone {
			base, ok = s, true
		} else {
			others = append(others, s)
		}
	}
	return base, others, ok && len(others) > 0
}

func testsMeaning(m Measurement) (Sentence, bool) {
	base, others, ok := sums(m, Tests)
	if !ok {
		return Sentence{}, false
	}
	lo, hi := base.Median-base.Check, base.Median-base.Check
	linux := false
	for _, s := range others {
		w := s.Median - s.Check
		lo, hi = math.Min(lo, w), math.Max(hi, w)
		linux = linux || s.Type.Containers()
	}
	checked := base.Check >= 0.3 && base.Programs > 0
	why := ""
	if checked {
		each := math.Round(base.Check/float64(base.Programs)*100) * 10
		why = fmt.Sprintf("Every edit makes %d new test programs, and macOS checks each one the first time it runs (about %.0f ms each, measured on this Mac)", base.Programs, each)
		if linux {
			why += "; a Linux container doesn't"
		}
		why += ". bento times this check separately so the two can be compared."
	}
	if checked && linux && lo > 0 && hi/lo <= 1.75 {
		return Sentence{
			Lead: fmt.Sprintf("Tests after an edit: same build and test work everywhere (%s), plus %s of macOS verification overhead on the Mac.", secondsRange(lo, hi), Seconds(base.Check)),
			Why:  why,
		}, true
	}
	return Sentence{Lead: "Tests after an edit: " + compared(base, others) + ".", Why: why}, true
}

func buildMeaning(m Measurement) (Sentence, bool) {
	base, others, ok := sums(m, Build)
	if !ok {
		return Sentence{}, false
	}
	for _, s := range others {
		if Tag(Build, base.Median, s.Median) != "same" {
			return Sentence{Lead: "Building: " + compared(base, others) + "."}, true
		}
	}
	return Sentence{Lead: "Building takes the same time everywhere."}, true
}

func filesMeaning(m Measurement, t core.SandboxType) (Sentence, bool) {
	if !hasType(m, t) {
		return Sentence{}, false
	}
	names := map[Step]string{Git: "git status", Search: "search", SmallFiles: "the worktree's small files"}
	var slower []string
	lo, hi := math.Inf(1), 0.0
	measured := false
	for _, step := range []Step{Git, Search, SmallFiles} {
		base, okB := m.Of(string(step), core.SandboxNone)
		s, okS := m.Of(string(step), t)
		if !okB || !okS || base.Median <= 0 || s.Median <= 0 || !base.Ran() || !s.Ran() {
			continue
		}
		measured = true
		if r := s.Median / base.Median; r > 1.1 {
			slower = append(slower, names[step])
			lo, hi = math.Min(lo, r), math.Max(hi, r)
		}
	}
	if !measured {
		return Sentence{}, false
	}
	if len(slower) == 0 {
		return Sentence{Lead: "git status, search and small files take the same time in " + whereThe(t) + "."}, true
	}
	ratio := times(lo)
	if times(lo) != times(hi) {
		ratio = strings.TrimSuffix(times(lo), "×") + "–" + times(hi)
	}
	lead := fmt.Sprintf("%s %s %s slower in %s.", upperFirst(joinWords(slower)), isAre(len(slower), strings.HasSuffix(slower[0], "files")), ratio, whereThe(t))
	why := "Every file access is checked against the Mac sandbox rules."
	if t.Containers() {
		sharing := "the VM's file sharing"
		if t == core.SandboxDocker {
			engine := "the engine"
			if f := strings.Fields(m.Engine); len(f) > 0 {
				engine = f[0]
			}
			sharing = engine + "'s file sharing"
		}
		why = "The worktree stays on your Mac and is accessed through " + sharing
		base, okB := m.Of(string(SmallFilesCache), core.SandboxNone)
		s, okS := m.Of(string(SmallFilesCache), t)
		if okB && okS && base.Median > 0 && s.Median > 0 && s.Median < base.Median/1.1 {
			why += "; files in a cache volume are " + times(base.Median/s.Median) + " faster"
		}
		why += "."
	}
	return Sentence{Lead: lead, Why: why}, true
}

func hasType(m Measurement, t core.SandboxType) bool {
	for _, x := range m.Types {
		if x == t {
			return true
		}
	}
	return false
}

func compared(base core.MeasureSummary, others []core.MeasureSummary) string {
	var parts []string
	for _, s := range others {
		c := Compare(base.Median, s.Median)
		if c == "same speed" {
			c = "the same"
		}
		parts = append(parts, s.Type.Name()+" "+c)
	}
	return strings.Join(parts, ", ")
}

func whereThe(t core.SandboxType) string {
	switch t {
	case core.SandboxDocker:
		return "Docker"
	case core.SandboxVM:
		return "the Private VM"
	}
	return "the Mac sandbox"
}

func secondsRange(lo, hi float64) string {
	if hi >= 0.5 && hi < 10 {
		a, b := fmt.Sprintf("%.1f", lo), fmt.Sprintf("%.1f", hi)
		if a == b {
			return a + " s"
		}
		return a + "–" + b + " s"
	}
	a, b := Seconds(lo), Seconds(hi)
	if a == b {
		return a
	}
	if ua, ub := unit(a), unit(b); ua == ub {
		return strings.TrimSuffix(a, " "+ua) + "–" + b
	}
	return a + "–" + b
}

func unit(s string) string {
	if i := strings.LastIndexByte(s, ' '); i >= 0 {
		return s[i+1:]
	}
	return ""
}

func joinWords(w []string) string {
	if len(w) < 2 {
		return strings.Join(w, "")
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

func isAre(n int, plural bool) string {
	if n == 1 && !plural {
		return "is"
	}
	return "are"
}

func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' || strings.HasPrefix(s, "git") {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
