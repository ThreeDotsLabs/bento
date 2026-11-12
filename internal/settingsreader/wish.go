package settingsreader

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokKind int

const (
	tWord tokKind = iota
	tNum
	tVersion
	tPath
	tChord
	tAddr
	tQuote
	tAssign
	tPunct
)

type token struct {
	raw        string
	w          string
	kind       tokKind
	start, end int
	n          float64
	signed     bool
	unit       string
	spaceName  string
	fixed      bool
	used       bool
}

type hit struct {
	concepts []string
	from, to int
	negated  bool
}

type wish struct {
	text     string
	toks     []token
	hits     []hit
	has      map[string][]int
	wordHits []hit
	wordHas  map[string][]int
	space    string
	refuse   bool
}

func fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r))
	}
	return b.String()
}

func foldRune(r rune) rune {
	switch r {
	case 'ą', 'Ą', 'á', 'à', 'ä', 'â':
		return 'a'
	case 'ć', 'Ć', 'č':
		return 'c'
	case 'ę', 'Ę', 'é', 'è', 'ë', 'ê', 'ě':
		return 'e'
	case 'ł', 'Ł':
		return 'l'
	case 'ń', 'Ń', 'ñ':
		return 'n'
	case 'ó', 'Ó', 'ö', 'ô':
		return 'o'
	case 'ś', 'Ś', 'š':
		return 's'
	case 'ź', 'Ź', 'ż', 'Ż', 'ž':
		return 'z'
	case 'ü', 'ú':
		return 'u'
	case '’', '‘', '`':
		return '\''
	case '“', '”', '„':
		return '"'
	case '−', '–':
		return '-'
	}
	return unicode.ToLower(r)
}

func readWish(w World, text string) *wish {
	wi := &wish{text: text, has: map[string][]int{}}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.Contains(trimmed, "://") {
		wi.refuse = true
		return wi
	}
	wi.toks = tokenize(text)
	if len(wi.toks) == 0 || question(wi.toks, trimmed) {
		wi.refuse = true
		return wi
	}
	wi.findSpace(w)
	if wi.refuse {
		return wi
	}
	wi.units()
	wi.correct()
	wi.concepts()
	wi.negate()
	return wi
}

func question(toks []token, text string) bool {
	if strings.HasSuffix(text, "?") {
		return true
	}
	if toks[0].kind != tWord {
		return false
	}
	switch toks[0].w {
	case "what", "why", "how", "who", "which", "where", "co", "dlaczego", "czemu", "jak", "ile", "kto", "gdzie", "czy", "jaki", "jaka", "jakie":
		return true
	}
	return false
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func tokenize(s string) []token {
	var out []token
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			i += size
			continue
		case r == '"' || r == '“' || r == '„' || r == '”' || r == '\'' || r == '‘' || r == '’':
			if t, n, ok := quoted(s, i); ok {
				out = append(out, t)
				i = n
				continue
			}
			i += size
			continue
		case r == '{' && strings.HasPrefix(s[i:], "{{"):
			end := strings.Index(s[i:], "}}")
			if end < 0 {
				i += size
				continue
			}
			out = append(out, token{raw: s[i : i+end+2], w: s[i : i+end+2], kind: tPath, start: i, end: i + end + 2})
			i += end + 2
			continue
		case r == '.' && (strings.HasPrefix(s[i:], "./") || strings.HasPrefix(s[i:], "../")):
		case r == ',' || r == '.' || r == ':' || r == ';' || r == '!' || r == '?' || r == '(' || r == ')':
			out = append(out, token{raw: string(r), w: string(r), kind: tPunct, start: i, end: i + size})
			i += size
			continue
		}
		j := i
		for j < len(s) {
			r2, sz := utf8.DecodeRuneInString(s[j:])
			if unicode.IsSpace(r2) || r2 == '"' || r2 == '“' || r2 == '”' || r2 == '„' || r2 == ',' || r2 == ';' || r2 == '!' || r2 == '?' || r2 == '(' || r2 == ')' {
				break
			}
			j += sz
		}
		if open := strings.Index(s[i:j], "{{"); open >= 0 && !strings.Contains(s[i+open:j], "}}") {
			if end := strings.Index(s[j:], "}}"); end >= 0 {
				j += end + 2
			}
		}
		raw := s[i:j]
		for len(raw) > 1 && (strings.HasSuffix(raw, ".") || strings.HasSuffix(raw, ":")) && !strings.HasSuffix(raw, "..") {
			raw = raw[:len(raw)-1]
		}
		end := i + len(raw)
		out = append(out, classify(raw, i, end)...)
		if end < j {
			out = append(out, token{raw: s[end:j], w: s[end:j], kind: tPunct, start: end, end: j})
		}
		i = j
	}
	return out
}

func quoted(s string, i int) (token, int, bool) {
	open, size := utf8.DecodeRuneInString(s[i:])
	if open == '\'' || open == '‘' || open == '’' {
		if i > 0 {
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			if isWordRune(prev) {
				return token{}, 0, false
			}
		}
	}
	closers := map[rune]string{'"': "\"", '“': "”\"", '„': "”\"“", '”': "”\"", '\'': "'\u2019", '‘': "\u2019'", '’': "\u2019'"}[open]
	for j := i + size; j < len(s); {
		r, sz := utf8.DecodeRuneInString(s[j:])
		if strings.ContainsRune(closers, r) {
			after, _ := utf8.DecodeRuneInString(s[j+sz:])
			if (open == '\'' || open == '‘' || open == '’') && j+sz < len(s) && isWordRune(after) {
				j += sz
				continue
			}
			inner := s[i+size : j]
			return token{raw: inner, w: fold(inner), kind: tQuote, start: i, end: j + sz}, j + sz, true
		}
		j += sz
	}
	return token{}, 0, false
}

func classify(raw string, start, end int) []token {
	f := fold(raw)
	t := token{raw: raw, w: f, start: start, end: end}
	switch {
	case strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../"):
		t.kind = tPath
		return []token{t}
	case isChord(f):
		t.kind = tChord
		return []token{t}
	case isAddr(f):
		t.kind = tAddr
		return []token{t}
	case strings.Contains(raw, "=") && !strings.HasPrefix(raw, "="):
		t.kind = tAssign
		return []token{t}
	}
	if n, signed, unit, ok := number(f); ok {
		t.kind, t.n, t.signed, t.unit = tNum, n, signed, unit
		return []token{t}
	}
	if isVersion(f) {
		t.kind = tVersion
		return []token{t}
	}
	w := strings.TrimSuffix(strings.TrimSuffix(f, "'s"), "'")
	w = strings.ReplaceAll(w, "'", "")
	w = strings.Trim(w, "-.")
	if w == "" {
		t.kind = tPunct
		return []token{t}
	}
	t.w = w
	return splitHyphens(t)
}

func splitHyphens(t token) []token {
	if !strings.Contains(t.w, "-") || known(t.w) {
		return []token{t}
	}
	parts := strings.Split(t.w, "-")
	for _, p := range parts {
		if p == "" || !known(p) {
			return []token{t}
		}
	}
	raws := strings.Split(t.raw, "-")
	if len(raws) != len(parts) {
		return []token{t}
	}
	var out []token
	at := t.start
	for i, p := range parts {
		out = append(out, token{raw: raws[i], w: p, start: at, end: at + len(raws[i])})
		at += len(raws[i]) + 1
	}
	return out
}

var modifiers = map[string]bool{"cmd": true, "command": true, "ctrl": true, "control": true, "alt": true, "opt": true, "option": true, "shift": true, "meta": true, "super": true, "⌘": true, "⌥": true, "⇧": true, "⌃": true}

func isChord(f string) bool {
	if strings.ContainsAny(f, "⌘⌥⇧⌃") {
		return true
	}
	parts := strings.Split(f, "+")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts[:len(parts)-1] {
		if !modifiers[p] {
			return false
		}
	}
	return parts[len(parts)-1] != ""
}

func isAddr(f string) bool {
	host, port, ok := strings.Cut(f, ":")
	if !ok || host == "" || port == "" {
		return false
	}
	if _, err := strconv.Atoi(port); err != nil {
		return false
	}
	for _, r := range host {
		if !(isWordRune(r) || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func number(f string) (n float64, signed bool, unit string, ok bool) {
	s := f
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		signed = true
	}
	i := 0
	if signed {
		i = 1
	}
	j := i
	dots := 0
	for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.' || s[j] == ',') {
		if s[j] == '.' || s[j] == ',' {
			dots++
		}
		j++
	}
	if j == i || dots > 1 {
		return 0, false, "", false
	}
	digits := strings.ReplaceAll(s[i:j], ",", ".")
	if strings.HasSuffix(digits, ".") || strings.HasPrefix(digits, ".") {
		return 0, false, "", false
	}
	v, err := strconv.ParseFloat(digits, 64)
	if err != nil {
		return 0, false, "", false
	}
	if strings.HasPrefix(s, "-") {
		v = -v
	}
	rest := s[j:]
	if rest != "" {
		u, known := unitWords[rest]
		if !known {
			return 0, false, "", false
		}
		unit = u
	}
	return v, signed, unit, true
}

func isVersion(f string) bool {
	parts := strings.Split(f, ".")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

var unitWords = map[string]string{
	"%": "%", "percent": "%", "procent": "%", "procenty": "%", "procentach": "%", "procentow": "%", "proc": "%",
	"s": "s", "sec": "s", "secs": "s", "second": "s", "seconds": "s", "sekunda": "s", "sekundy": "s", "sekund": "s", "sekunde": "s", "sek": "s",
	"min": "min", "mins": "min", "minute": "min", "minutes": "min", "minuta": "min", "minuty": "min", "minut": "min", "minute's": "min",
	"h": "h", "hour": "h", "hours": "h", "godzina": "h", "godziny": "h", "godzin": "h", "godzine": "h", "hr": "h", "hrs": "h",
	"gb": "gb", "g": "gb", "gib": "gb", "giga": "gb", "mb": "mb", "mib": "mb",
	"pt": "pt", "pts": "pt", "point": "pt", "points": "pt", "punkt": "pt", "punkty": "pt", "punktow": "pt", "punktach": "pt",
	"px": "px", "pixel": "px", "pixels": "px", "piksel": "px", "piksele": "px", "pikseli": "px",
	"cpu": "cpu", "cpus": "cpu", "core": "cpu", "cores": "cpu", "rdzenie": "cpu", "rdzeni": "cpu", "procesory": "cpu", "procesorow": "cpu",
}

func (wi *wish) units() {
	for i := range wi.toks {
		t := &wi.toks[i]
		if t.kind != tWord {
			continue
		}
		u, ok := unitWords[t.w]
		if !ok || len(t.w) < 3 || u == "%" || u == "cpu" || u == "pt" || u == "px" || u == "gb" || u == "mb" {
			continue
		}
		if i > 0 && wi.toks[i-1].kind == tNum {
			continue
		}
		t.kind, t.n = tNum, 1
		t.unit = u
	}
	for i := 0; i+1 < len(wi.toks); i++ {
		t, next := &wi.toks[i], &wi.toks[i+1]
		if t.kind != tNum || t.unit != "" || next.kind != tWord {
			continue
		}
		if u, ok := unitWords[next.w]; ok {
			t.unit = u
			if u != "cpu" {
				next.used = true
				next.kind = tPunct
			}
		}
	}
}

func (wi *wish) findSpace(w World) {
	found := ""
	for i := range wi.toks {
		t := &wi.toks[i]
		if t.kind != tWord {
			continue
		}
		for _, name := range w.Spaces {
			if spaceWord(t.w, name) {
				if found != "" && found != name {
					wi.refuse = true
					return
				}
				found = name
				t.spaceName = name
				t.used = true
			}
		}
	}
	wi.space = found
}

var nameJoin = strings.NewReplacer(" ", "", "_", "-")

func spaceWord(word, name string) bool {
	n := nameJoin.Replace(fold(name))
	if word == n {
		return true
	}
	if len(n) >= 4 && strings.HasPrefix(word, n) && len(word)-len(n) <= 3 {
		return true
	}
	switch {
	case len(n) >= 9:
		return dl(word, n, 2) <= 2
	case len(n) >= 5:
		return dl(word, n, 1) <= 1
	}
	return false
}

func (wi *wish) correct() {
	for i := range wi.toks {
		t := &wi.toks[i]
		if t.kind != tWord || t.spaceName != "" || len(t.w) < 5 || known(t.w) {
			continue
		}
		if fix, ok := nearest(t.w); ok {
			t.w, t.fixed = fix, true
		}
	}
}

func (wi *wish) concepts() {
	toks := wi.toks
	for i := 0; i < len(toks); {
		if toks[i].kind == tNum && (toks[i].unit == "pt" || toks[i].unit == "px") {
			wi.add(hit{concepts: []string{"size"}, from: i, to: i})
		}
		if toks[i].kind != tWord || toks[i].spaceName != "" {
			i++
			continue
		}
		if n, cs := matchPhrase(toks, i); n > 0 {
			wi.add(hit{concepts: cs, from: i, to: i + n})
			for k := i; k < i+n; k++ {
				toks[k].used = true
			}
			i += n
			continue
		}
		if toks[i].w == "on" && onAtEnd(toks, i) {
			wi.add(hit{concepts: []string{"on"}, from: i, to: i + 1})
			toks[i].used = true
			i++
			continue
		}
		if cs := wordConcepts(toks[i].w); len(cs) > 0 {
			wi.add(hit{concepts: cs, from: i, to: i + 1})
			toks[i].used = true
		}
		i++
	}
}

func onAtEnd(toks []token, i int) bool {
	for _, t := range toks[i+1:] {
		if t.kind == tPunct {
			return true
		}
		return false
	}
	return true
}

func (wi *wish) add(h hit) {
	wi.hits = append(wi.hits, h)
	for _, c := range h.concepts {
		wi.has[c] = append(wi.has[c], len(wi.hits)-1)
	}
}

func (wi *wish) negate() {
	for _, h := range wi.hits {
		if !hasConcept(h.concepts, "neg") {
			continue
		}
		content := 0
		for k := h.to; k < len(wi.toks) && content < 3; k++ {
			t := wi.toks[k]
			if t.kind == tPunct && (t.w == "," || t.w == "." || t.w == ";") {
				break
			}
			if t.kind == tWord && (t.w == "but" || t.w == "ale" || t.w == "only" || t.w == "tylko") {
				break
			}
			if t.kind == tWord && stopwords[t.w] {
				continue
			}
			content++
			for j := range wi.hits {
				if wi.hits[j].from == k && !hasConcept(wi.hits[j].concepts, "neg") && !negWord(wi.toks[k].w) {
					wi.hits[j].negated = true
				}
			}
		}
	}
}

func negWord(w string) bool { return hasConcept(exact[w], "neg") }

func hasConcept(cs []string, c string) bool {
	for _, x := range cs {
		if x == c {
			return true
		}
	}
	return false
}

func (wi *wish) present(c string) bool { return len(wi.has[c]) > 0 }

func (wi *wish) plain(c string) bool {
	for _, h := range wi.has[c] {
		if !wi.hits[h].negated {
			return true
		}
	}
	return false
}

func (wi *wish) negated(c string) bool {
	for _, h := range wi.has[c] {
		if wi.hits[h].negated {
			return true
		}
	}
	return false
}

func (wi *wish) shortcut() bool {
	if wi.present("shortcut") {
		return true
	}
	for _, t := range wi.toks {
		if t.kind == tChord {
			return true
		}
	}
	return false
}

func appendRunes(buf []rune, s string) []rune {
	for _, r := range s {
		buf = append(buf, r)
	}
	return buf
}

func dl(a, b string, max int) int {
	if d := len(a) - len(b); d > max+2 || -d > max+2 {
		return max + 1
	}
	var bufA, bufB [48]rune
	ra, rb := appendRunes(bufA[:0], a), appendRunes(bufB[:0], b)
	if d := len(ra) - len(rb); d > max || -d > max {
		return max + 1
	}
	var rows [3][49]int
	if len(rb) >= len(rows[0]) {
		return max + 1
	}
	prev2, prev, cur := rows[0][:len(rb)+1], rows[1][:len(rb)+1], rows[2][:len(rb)+1]
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		low := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			v := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			low = min(low, v)
		}
		if low > max {
			return max + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}
