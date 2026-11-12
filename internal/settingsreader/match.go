package settingsreader

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type valueKind int

const (
	vSwitch valueKind = iota
	vChoice
	vNumber
	vText
	vCommand
	vPath
	vChord
	vVersion
	vList
	vEnv
)

type choice struct {
	value string
	words []string
}

type target struct {
	key        string
	space      bool
	need       [][]string
	also       []string
	kind       valueKind
	on, off    []string
	bare       bool
	yes, no    string
	choices    []choice
	offValue   string
	ordered    bool
	numChoices bool
	min, max   float64
	unit       string
	step       float64
	base       float64
	signed     bool
	emptyOK    bool
	fixed      []choice
	item       func(wi *wish) (string, []int)
	loose      [][]string
	vm, notVM  bool
	words      bool
	vocab      map[string]bool
}

type source int

const (
	srcExplicit source = iota
	srcBare
	srcDirection
)

type valueOut struct {
	text string
	src  source
	key  string
	used []int
	own  bool
}

func (wi *wish) hitsFor(t *target) ([]hit, map[string][]int) {
	if t.words {
		wi.wordLevel()
		return wi.wordHits, wi.wordHas
	}
	return wi.hits, wi.has
}

func (wi *wish) wordLevel() {
	if wi.wordHas != nil {
		return
	}
	wi.wordHas = map[string][]int{}
	for i, t := range wi.toks {
		if t.kind != tWord || t.spaceName != "" || stopwords[t.w] {
			continue
		}
		cs := append(cloneList(wordConcepts(t.w)), "w:"+t.w)
		wi.wordHits = append(wi.wordHits, hit{concepts: cs, from: i, to: i + 1})
		for _, c := range cs {
			wi.wordHas[c] = append(wi.wordHas[c], len(wi.wordHits)-1)
		}
	}
}

func (wi *wish) bestNeed(w World, t *target) ([]string, bool) {
	_, has := wi.hitsFor(t)
	vmSpace := t.space && w.runsIn(wi.space) == "vm"
	if t.notVM && (len(has["vm"]) > 0 || vmSpace) {
		return nil, false
	}
	var best []string
	bestW := -1.0
	for _, alt := range t.need {
		ok, sum := true, 0.0
		for _, c := range alt {
			if len(has[c]) == 0 && !(c == "vm" && t.vm && vmSpace) {
				ok = false
				break
			}
			sum += weight(c)
		}
		if ok && sum > bestW {
			best, bestW = alt, sum
		}
	}
	if t.vm && len(has["vm"]) == 0 && !vmSpace {
		return nil, false
	}
	return best, bestW >= 0
}

func (wi *wish) anyAlt(w World, alts [][]string, empty bool) bool {
	if len(alts) == 0 {
		return empty
	}
	for _, alt := range alts {
		ok := true
		for _, c := range alt {
			if !wi.plain(c) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (wi *wish) value(w World, t *target, need []string, space, old string) (valueOut, bool) {
	switch t.kind {
	case vSwitch:
		return wi.switchValue(t, need)
	case vChoice:
		return wi.choiceValue(t, old)
	case vNumber:
		return wi.numberValue(t, old)
	case vText:
		return wi.textValue(false)
	case vCommand:
		return wi.textValue(true)
	case vPath:
		return wi.pathValue(t)
	case vChord:
		return wi.chordValue()
	case vVersion:
		return wi.versionValue()
	case vList:
		item, used := t.item(wi)
		if item == "" {
			return valueOut{}, false
		}
		return valueOut{text: listWith(old, item), src: srcExplicit, used: used}, true
	case vEnv:
		for i, tok := range wi.toks {
			if tok.kind != tAssign {
				continue
			}
			name, val, _ := strings.Cut(tok.raw, "=")
			if name == "" || strings.ContainsAny(name, " .") {
				return valueOut{}, false
			}
			return valueOut{text: yamlScalar(val), key: "sandbox.env." + name, src: srcExplicit, used: []int{i}}, true
		}
	}
	return valueOut{}, false
}

func (wi *wish) signal(hits []hit, has map[string][]int, concepts []string, sign int, seen map[int]bool) (sum, n int) {
	for _, c := range concepts {
		for _, h := range has[c] {
			if seen[h] {
				continue
			}
			seen[h] = true
			s := sign
			if hits[h].negated {
				s = -s
			}
			sum += s
			n++
		}
	}
	return sum, n
}

func agree(sum, n int) int {
	switch {
	case n == 0:
		return 0
	case sum == n:
		return 1
	case sum == -n:
		return -1
	}
	return 0
}

func (wi *wish) switchValue(t *target, need []string) (valueOut, bool) {
	hits, has := wi.hitsFor(t)
	yes, no := cmpOr(t.yes, "true"), cmpOr(t.no, "false")
	pick := func(side int, src source) (valueOut, bool) {
		if side > 0 {
			return valueOut{text: yes, src: src}, true
		}
		return valueOut{text: no, src: src}, true
	}
	naming := map[int]bool{}
	for i, h := range hits {
		for _, c := range h.concepts {
			if !functional[c] && slices.Contains(need, c) && !slices.Contains(t.on, c) && !slices.Contains(t.off, c) {
				naming[i] = true
			}
		}
	}
	rowSide := func() (int, bool) {
		seen := map[int]bool{}
		on, n1 := wi.signal(hits, has, t.on, 1, seen)
		off, n2 := wi.signal(hits, has, t.off, -1, seen)
		return agree(on+off, n1+n2), n1+n2 > 0
	}
	common := func() (int, bool) {
		seen := maps.Clone(naming)
		for i, h := range hits {
			for _, c := range h.concepts {
				if slices.Contains(t.on, c) || slices.Contains(t.off, c) {
					seen[i] = true
				}
			}
		}
		gOn, m1 := wi.signal(hits, has, []string{"on", "show"}, 1, seen)
		gOff, m2 := wi.signal(hits, has, []string{"off", "hide"}, -1, seen)
		return agree(gOn+gOff, m1+m2), m1+m2 > 0
	}
	reads := []struct {
		read func() (int, bool)
		own  bool
	}{{rowSide, true}, {common, false}}
	if len(t.off) == 0 {
		reads[0], reads[1] = reads[1], reads[0]
	}
	for _, r := range reads {
		if side, said := r.read(); said {
			if side == 0 {
				return valueOut{}, false
			}
			v, ok := pick(side, srcExplicit)
			v.own = r.own
			return v, ok
		}
	}
	words := t.vocab
	if len(t.on)+len(t.off) > 0 {
		words = map[string]bool{}
		for _, alt := range t.need {
			for _, c := range alt {
				words[c] = true
			}
		}
	}
	for c := range words {
		if functional[c] {
			continue
		}
		for _, h := range has[c] {
			if hits[h].negated {
				return pick(-1, srcExplicit)
			}
		}
	}
	if t.bare {
		return pick(1, srcBare)
	}
	return valueOut{}, false
}

func (wi *wish) choiceValue(t *target, old string) (valueOut, bool) {
	_, has := wi.hitsFor(t)
	found := ""
	for _, c := range t.choices {
		for _, word := range c.words {
			if wi.plain(word) {
				if found != "" && found != c.value {
					return valueOut{}, false
				}
				found = c.value
			}
		}
	}
	if found != "" {
		return valueOut{text: found, src: srcExplicit}, true
	}
	if t.numChoices {
		if n, used, ok := wi.oneNumber(t); ok {
			for _, c := range t.choices {
				if v, err := strconv.ParseFloat(c.value, 64); err == nil && v == n {
					return valueOut{text: c.value, src: srcExplicit, used: used}, true
				}
			}
			return valueOut{}, false
		}
	}
	if t.ordered {
		if d := wi.dir(); d != 0 {
			i := slices.IndexFunc(t.choices, func(c choice) bool { return c.value == strings.TrimSpace(old) })
			if i < 0 {
				return valueOut{}, false
			}
			steps := 1
			if wi.plain("much") {
				steps = 2
			}
			j := min(max(i+d*steps, 0), len(t.choices)-1)
			if j == i {
				return valueOut{}, false
			}
			return valueOut{text: t.choices[j].value, src: srcDirection}, true
		}
	}
	if t.offValue != "" {
		if wi.plain("off") || wi.plain("hide") || wi.plain("never") {
			return valueOut{text: t.offValue, src: srcExplicit}, true
		}
		for _, alt := range t.need {
			for _, c := range alt {
				for _, h := range has[c] {
					if wi.hits[h].negated {
						return valueOut{text: t.offValue, src: srcExplicit}, true
					}
				}
			}
		}
	}
	return valueOut{}, false
}

func (wi *wish) dir() int {
	up, down := wi.plain("up"), wi.plain("down")
	switch {
	case up && !down:
		return 1
	case down && !up:
		return -1
	}
	return 0
}

var unitScale = map[string]map[string]float64{
	"s":   {"s": 1, "min": 60, "h": 3600},
	"min": {"min": 1, "h": 60},
	"mb":  {"mb": 1, "gb": 1024},
	"gb":  {"gb": 1},
	"%":   {"%": 1},
	"pt":  {"pt": 1},
	"px":  {"px": 1},
	"cpu": {"cpu": 1},
}

func (wi *wish) oneNumber(t *target) (float64, []int, bool) {
	found, at := 0.0, -1
	for i, tok := range wi.toks {
		if tok.kind != tNum || tok.used {
			continue
		}
		if tok.signed && !t.signed {
			continue
		}
		n := tok.n
		switch {
		case tok.unit == "" || tok.unit == t.unit:
		case t.unit == "" && (tok.unit == "pt" || tok.unit == "%" || tok.unit == "cpu"):
		default:
			scale, ok := unitScale[t.unit][tok.unit]
			if !ok {
				continue
			}
			n *= scale
		}
		if at >= 0 && n != found {
			return 0, nil, false
		}
		found, at = n, i
	}
	if at < 0 {
		return 0, nil, false
	}
	return found, []int{at}, true
}

func (wi *wish) numberValue(t *target, old string) (valueOut, bool) {
	if n, used, ok := wi.oneNumber(t); ok {
		if (t.min != 0 || t.max != 0) && (n < t.min || n > t.max) {
			return valueOut{}, false
		}
		return valueOut{text: numText(n), src: srcExplicit, used: used}, true
	}
	for _, f := range t.fixed {
		for _, c := range f.words {
			if wi.plain(c) {
				return valueOut{text: f.value, src: srcExplicit}, true
			}
		}
	}
	if t.emptyOK && wi.plain("default") {
		return valueOut{text: "", src: srcExplicit}, true
	}
	d := wi.dir()
	if d == 0 {
		return valueOut{}, false
	}
	now, err := strconv.ParseFloat(strings.TrimSpace(old), 64)
	if err != nil {
		if t.base == 0 {
			return valueOut{}, false
		}
		now = t.base
	}
	next := now
	steps := 1.0
	if wi.plain("much") {
		steps = 2
	}
	switch {
	case t.step == 0 && d > 0:
		next = now * math.Pow(2, steps)
	case t.step == 0:
		next = now / math.Pow(2, steps)
	default:
		next = now + float64(d)*t.step*steps
	}
	if t.min != 0 || t.max != 0 {
		next = min(max(next, t.min), t.max)
	}
	next = math.Round(next*100) / 100
	if next == now {
		return valueOut{}, false
	}
	return valueOut{text: numText(next), src: srcDirection}, true
}

func numText(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func (wi *wish) textValue(command bool) (valueOut, bool) {
	for i, tok := range wi.toks {
		if tok.kind == tQuote && strings.TrimSpace(tok.raw) != "" {
			return valueOut{text: strings.TrimSpace(tok.raw), src: srcExplicit, used: []int{i}}, true
		}
	}
	from := -1
	for i, tok := range wi.toks {
		if tok.kind == tPunct && tok.w == ":" && i > 0 && !(i == 1 && wi.toks[0].spaceName != "") {
			from = i + 1
			break
		}
	}
	if from < 0 && command {
		for i, tok := range wi.toks {
			if tok.kind != tWord || wi.inPhrase(i) {
				continue
			}
			switch tok.w {
			case "run", "uruchom", "odpal", "wykonaj", "execute", "uruchamiaj", "odpalaj", "uruchomic", "odpalic":
				from = i + 1
			}
			if from >= 0 {
				break
			}
		}
	}
	if from < 0 || from >= len(wi.toks) {
		return valueOut{}, false
	}
	text := strings.TrimSpace(wi.text[wi.toks[from].start:])
	text = strings.TrimRight(text, " .!")
	if text == "" {
		return valueOut{}, false
	}
	var used []int
	for i := from; i < len(wi.toks); i++ {
		used = append(used, i)
	}
	if command {
		text = yamlScalar(text)
	}
	return valueOut{text: text, src: srcExplicit, used: used}, true
}

func (wi *wish) inPhrase(i int) bool {
	for _, h := range wi.hits {
		if h.to-h.from > 1 && i >= h.from && i < h.to {
			return true
		}
	}
	return false
}

func (wi *wish) pathValue(t *target) (valueOut, bool) {
	at := -1
	for i, tok := range wi.toks {
		if tok.kind == tPath && !strings.HasPrefix(tok.raw, "{{") {
			if at >= 0 {
				return valueOut{}, false
			}
			at = i
		}
	}
	if at < 0 {
		if t.emptyOK && wi.plain("default") {
			return valueOut{text: "", src: srcExplicit}, true
		}
		return valueOut{}, false
	}
	used := []int{at}
	end := wi.toks[at].end
	if at+1 < len(wi.toks) && strings.HasPrefix(wi.toks[at+1].raw, "{{") && wi.toks[at+1].start == end {
		end = wi.toks[at+1].end
		used = append(used, at+1)
	}
	text := strings.TrimRight(wi.text[wi.toks[at].start:end], ".")
	if t.space {
		text = yamlScalar(text)
	}
	return valueOut{text: text, src: srcExplicit, used: used}, true
}

func (wi *wish) chordValue() (valueOut, bool) {
	for i, tok := range wi.toks {
		if tok.kind != tChord {
			continue
		}
		c, err := keymap.Parse(tok.raw)
		if err != nil {
			return valueOut{}, false
		}
		return valueOut{text: c.Encode(), src: srcExplicit, used: []int{i}}, true
	}
	if wi.plain("default") {
		return valueOut{text: "default", src: srcExplicit}, true
	}
	if wi.plain("off") || wi.plain("remove") || wi.present("neg") {
		return valueOut{text: "", src: srcExplicit}, true
	}
	return valueOut{}, false
}

func (wi *wish) versionValue() (valueOut, bool) {
	for i, tok := range wi.toks {
		if (tok.kind == tVersion || tok.kind == tNum && !tok.signed && tok.unit == "") && !tok.used {
			return valueOut{text: yamlScalar(tok.raw), src: srcExplicit, used: []int{i}}, true
		}
	}
	switch {
	case wi.plain("lts"):
		return valueOut{text: "lts", src: srcExplicit}, true
	case wi.plain("latest"):
		return valueOut{text: "latest", src: srcExplicit}, true
	}
	return valueOut{}, false
}

func listWith(old, item string) string {
	var items []any
	if strings.TrimSpace(old) != "" {
		var v any
		if yaml.Unmarshal([]byte(old), &v) == nil {
			switch x := v.(type) {
			case []any:
				items = x
			case nil:
			default:
				items = []any{x}
			}
		}
	}
	var add any = item
	if n, err := strconv.Atoi(item); err == nil {
		add = n
	}
	for _, x := range items {
		if strings.EqualFold(strings.TrimSpace(toText(x)), item) {
			return old
		}
	}
	items = append(items, add)
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, x := range items {
		n := &yaml.Node{}
		if err := n.Encode(x); err != nil {
			continue
		}
		seq.Content = append(seq.Content, n)
	}
	b, err := yaml.Marshal(seq)
	if err != nil {
		return "[" + item + "]"
	}
	return strings.TrimSpace(string(b))
}

func toText(x any) string {
	switch v := x.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	}
	b, _ := yaml.Marshal(x)
	return strings.TrimSpace(string(b))
}

func yamlScalar(s string) string {
	n := &yaml.Node{Kind: yaml.ScalarNode, Value: s}
	var back string
	b, err := yaml.Marshal(n)
	if err == nil && yaml.Unmarshal(b, &back) == nil && back == s && !strings.Contains(strings.TrimSpace(string(b)), "\n") {
		return strings.TrimSpace(string(b))
	}
	return strconv.Quote(s)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (wi *wish) unknownWords(t *target, v valueOut) int {
	n := 0
	for i, tok := range wi.toks {
		if tok.kind != tWord || tok.used || tok.spaceName != "" || stopwords[tok.w] || slices.Contains(v.used, i) {
			continue
		}
		n++
	}
	return n
}

const unexplainedValue = 3

func takesDirection(t *target) bool {
	return t.kind == vNumber || t.ordered || t.kind == vVersion
}

const unknownWord = 0.5

func (wi *wish) score(w World, t *target, need []string, v valueOut) float64 {
	hits, has := wi.hitsFor(t)
	s := 0.0
	counted := map[string]bool{}
	for _, c := range need {
		s += weight(c)
		counted[c] = true
	}
	for _, alt := range t.need {
		for _, c := range alt {
			if !counted[c] && len(has[c]) > 0 {
				s += weight(c)
				counted[c] = true
			}
		}
	}
	for _, c := range t.also {
		if len(has[c]) > 0 && !functional[c] && !counted[c] {
			s++
			counted[c] = true
		}
	}
	switch v.src {
	case srcExplicit, srcDirection:
		s++
	case srcBare:
		s += 0.5
	}
	if (wi.plain("up") || wi.plain("down")) && !takesDirection(t) {
		s -= 1.5
	}
	usedTok := map[int]bool{}
	for _, i := range v.used {
		usedTok[i] = true
	}
	for _, h := range hits {
		explained, fn, area, word := false, true, false, true
		for _, c := range h.concepts {
			if t.vocab[c] {
				explained = true
			}
			if strings.HasPrefix(c, "w:") {
				continue
			}
			word = false
			if !functional[c] {
				fn = false
			}
			if areas[c] {
				area = true
			}
		}
		switch {
		case explained || usedTok[h.from]:
		case word:
			s -= unknownWord
		case fn:
		case area:
			s -= 2.5
		default:
			s -= 0.8
		}
	}
	covered := map[int]bool{}
	for _, h := range hits {
		for k := h.from; k < h.to; k++ {
			covered[k] = true
		}
	}
	for i, tok := range wi.toks {
		if usedTok[i] || covered[i] || tok.spaceName != "" {
			continue
		}
		switch tok.kind {
		case tWord:
			if !stopwords[tok.w] && !(t.words && tok.used) {
				s -= unknownWord
			}
		case tPunct:
		case tNum:
			if tok.unit == "cpu" && t.vocab["cpu"] {
				continue
			}
			s -= unexplainedValue
		default:
			s -= unexplainedValue
		}
	}
	if !t.space && wi.space != "" {
		s -= 2
	}
	return s
}

func (wi *wish) namesAnother(t *target) bool {
	rest := map[string]bool{}
	for _, h := range wi.hits {
		if slices.ContainsFunc(h.concepts, func(c string) bool { return t.vocab[c] }) {
			continue
		}
		for _, c := range h.concepts {
			if !functional[c] {
				rest[c] = true
			}
		}
	}
	if len(rest) == 0 {
		return false
	}
	for i := range targets {
		u := &targets[i]
		if u.key == t.key {
			continue
		}
		for _, alt := range u.need {
			all, other := true, false
			for _, c := range alt {
				if !wi.present(c) {
					all = false
					break
				}
				other = other || rest[c] && !areas[c]
			}
			if all && other {
				return true
			}
		}
	}
	return false
}

func (wi *wish) saysOnly(t *target, v valueOut) bool {
	explained := map[int]bool{}
	for _, i := range v.used {
		explained[i] = true
	}
	hits, _ := wi.hitsFor(t)
	for _, h := range hits {
		if slices.ContainsFunc(h.concepts, func(c string) bool { return t.vocab[c] || functional[c] }) {
			for k := h.from; k < h.to; k++ {
				explained[k] = true
			}
		}
	}
	for i, tok := range wi.toks {
		if tok.kind == tWord && tok.spaceName == "" && !stopwords[tok.w] && !explained[i] {
			return false
		}
	}
	return true
}
