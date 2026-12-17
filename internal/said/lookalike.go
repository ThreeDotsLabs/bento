package said

//go:generate go run ./gen

import (
	"sort"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func lookalikes(s string) []bool {
	var look []bool
	mark := func(i int) {
		if look == nil {
			look = make([]bool, len(s))
		}
		look[i] = true
	}
	start := -1
	for i := 0; ; {
		if i == len(s) {
			if start >= 0 {
				judgeLabel(s[start:], start, mark)
			}
			return look
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if separatesLabels(r) {
			if start >= 0 {
				judgeLabel(s[start:i], start, mark)
			}
			start = -1
		} else if start < 0 {
			start = i
		}
		i += n
	}
}

func separatesLabels(r rune) bool {
	if r < utf8.RuneSelf {
		return !asciiAlnum(r)
	}
	return unicode.IsSpace(r)
}

func asciiAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func judgeLabel(l string, off int, mark func(int)) {
	ascii := true
	for i := 0; i < len(l); i++ {
		if l[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return
	}
	if mixedScripts(l) || readsAsASCII(l) {
		for i, r := range l {
			if r >= utf8.RuneSelf {
				mark(off + i)
			}
		}
		return
	}
	for i, r := range l {
		if r >= utf8.RuneSelf && (foldsToASCII(r) || overlay(r) || dotBesideASCII(l, i, r)) {
			mark(off + i)
		}
	}
}

func foldsToASCII(r rune) bool {
	d := norm.NFKC.PropertiesString(string(r)).Decomposition()
	return len(d) == 1 && asciiAlnum(rune(d[0]))
}

func overlay(r rune) bool {
	return norm.NFD.PropertiesString(string(r)).CCC() == 1
}

func dotBesideASCII(l string, i int, r rune) bool {
	if !isMiddleDot(r) {
		return false
	}
	before, _ := utf8.DecodeLastRuneInString(l[:i])
	after, _ := utf8.DecodeRuneInString(l[i+utf8.RuneLen(r):])
	if r == 0x00B7 && (before == 'l' || before == 'L') && (after == 'l' || after == 'L') {
		return false
	}
	return i > 0 && asciiAlnum(before) || i+utf8.RuneLen(r) < len(l) && asciiAlnum(after)
}

func isMiddleDot(r rune) bool {
	for _, d := range middleDots {
		if d == r {
			return true
		}
	}
	return false
}

func confusable(r rune) (byte, bool) {
	i := sort.Search(len(confusableASCII), func(i int) bool { return confusableASCII[i].r >= r })
	if i < len(confusableASCII) && confusableASCII[i].r == r {
		return confusableASCII[i].to, true
	}
	return 0, false
}

func readsAsASCII(l string) bool {
	var base rune
	for _, r := range l {
		if r < utf8.RuneSelf {
			base = r
			continue
		}
		if Unseen(r) {
			continue
		}
		if to, ok := confusable(r); ok {
			base = rune(to)
			continue
		}
		for _, c := range norm.NFD.String(string(r)) {
			to, ok := confusable(c)
			switch {
			case c < utf8.RuneSelf:
				base = c
			case ok:
				base = rune(to)
			case c == 0x0323 && asciiAlnum(base), c == 0x0307 && (base == 'i' || base == 'j'):
			default:
				return false
			}
		}
	}
	return true
}

type scriptSet [4]uint64

func (s *scriptSet) add(id int) { s[id/64] |= 1 << (id % 64) }
func (s scriptSet) and(o scriptSet) scriptSet {
	for i := range s {
		s[i] &= o[i]
	}
	return s
}
func (s scriptSet) empty() bool { return s == scriptSet{} }

type scriptTables struct {
	ranges     []scriptRange
	extensions []scriptSet
	unknown    int
	ids        map[string]int
}

func (t *scriptTables) id(name string) int { return t.ids[name] }

type scriptRange struct {
	lo, hi rune
	set    scriptSet
	any    bool
}

var scripts = sync.OnceValue(func() *scriptTables {
	names := make([]string, 0, len(unicode.Scripts)+4)
	for name := range unicode.Scripts {
		names = append(names, name)
	}
	sort.Strings(names)
	names = append(names, "Jpan", "Kore", "Hanb", "Unknown")
	if len(names) > len(scriptSet{})*64 {
		panic("said: more scripts than a scriptSet holds")
	}
	ids := map[string]int{}
	for i, n := range names {
		ids[n] = i
	}
	augmented := map[string][]string{
		"Han":      {"Jpan", "Kore", "Hanb"},
		"Hiragana": {"Jpan"},
		"Katakana": {"Jpan"},
		"Hangul":   {"Kore"},
		"Bopomofo": {"Hanb"},
	}
	setOf := func(scripts ...string) scriptSet {
		var s scriptSet
		for _, n := range scripts {
			s.add(ids[n])
			for _, a := range augmented[n] {
				s.add(ids[a])
			}
		}
		return s
	}
	t := &scriptTables{unknown: ids["Unknown"], ids: ids}
	for name, tab := range unicode.Scripts {
		set, any := setOf(name), name == "Common" || name == "Inherited"
		add := func(lo, hi, stride rune) {
			if stride == 1 {
				t.ranges = append(t.ranges, scriptRange{lo, hi, set, any})
				return
			}
			for r := lo; r <= hi; r += stride {
				t.ranges = append(t.ranges, scriptRange{r, r, set, any})
			}
		}
		for _, r := range tab.R16 {
			add(rune(r.Lo), rune(r.Hi), rune(r.Stride))
		}
		for _, r := range tab.R32 {
			add(rune(r.Lo), rune(r.Hi), rune(r.Stride))
		}
	}
	sort.Slice(t.ranges, func(i, j int) bool { return t.ranges[i].lo < t.ranges[j].lo })
	t.extensions = make([]scriptSet, len(scriptExtensions))
	for i, e := range scriptExtensions {
		t.extensions[i] = setOf(e.scripts...)
	}
	return t
})

func scriptsOf(r rune) (set scriptSet, any bool) {
	t := scripts()
	if i := sort.Search(len(scriptExtensions), func(i int) bool { return scriptExtensions[i].hi >= r }); i < len(scriptExtensions) && scriptExtensions[i].lo <= r {
		return t.extensions[i], false
	}
	if i := sort.Search(len(t.ranges), func(i int) bool { return t.ranges[i].hi >= r }); i < len(t.ranges) && t.ranges[i].lo <= r {
		return t.ranges[i].set, t.ranges[i].any
	}
	set.add(t.unknown)
	return set, false
}

func mixedScripts(l string) bool {
	var resolved scriptSet
	first := true
	for _, r := range l {
		if Unseen(r) {
			continue
		}
		set, any := scriptsOf(r)
		if any {
			continue
		}
		if first {
			resolved, first = set, false
		} else {
			resolved = resolved.and(set)
		}
		if resolved.empty() {
			return !latinWithCJK(l)
		}
	}
	return false
}

func latinWithCJK(l string) bool {
	t := scripts()
	latin := unicode.Scripts["Latin"]
	var cjk scriptSet
	for _, n := range []string{"Jpan", "Kore", "Hanb"} {
		cjk.add(t.id(n))
	}
	var rest scriptSet
	first, letter := true, false
	for _, r := range l {
		if Unseen(r) || unicode.Is(latin, r) {
			continue
		}
		set, any := scriptsOf(r)
		if any {
			continue
		}
		if first {
			rest, first = set, false
		} else {
			rest = rest.and(set)
		}
		letter = letter || unicode.IsLetter(r)
	}
	return !first && letter && !rest.and(cjk).empty()
}
