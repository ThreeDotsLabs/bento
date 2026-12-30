package localcmd

import (
	"slices"
	"strings"
)

type Program struct {
	Word, Name      string
	Models, Efforts []string
}

const (
	SandboxNone   = "none"
	SandboxMac    = "mac"
	SandboxDocker = "docker"
	SandboxVM     = "vm"
)

const ThisMac = "this mac"

var placeNames = map[string]string{SandboxNone: "No sandbox", SandboxMac: "Mac sandbox", SandboxDocker: "Docker", SandboxVM: "Private VM", ThisMac: "This Mac"}

func placeName(p string) string {
	if n := placeNames[p]; n != "" {
		return n
	}
	return p
}

const (
	pickProgram = iota
	pickModel
	pickEffort
	pickBackground
	pickMachine
	pickSandbox
	pickNoPlace
)

type choice struct {
	kind  int
	value string
}

type phrase struct {
	from, to int
	picks    []choice
	closed   bool
	stays    bool
}

func (p phrase) overlaps(from, to int) bool { return p.from < to && from < p.to }

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

var (
	agentNouns = set("agent agents tab session agenta agentem agentowi sesja sesję sesje zakładka zakładkę")
	workNouns  = set("worktree branch")
	pickLeads  = set("with on using use via running na")
	programIn  = set("in by through w przez")
	placeLeads = set("in on at inside within w we na")
	articles   = set("a an the")
	naming     = set("named called name as worktree branch nazwany nazwie jako")
	asksFor    = set(`start ask launch run open have let get tell up new a an another use boot spawn create add and then , ;
		uruchom odpal otwórz otworz nowy nowa nowego niech poproś popros zapytaj włącz wlacz me need want potrzebuję potrzebuje chcę chce stwórz stworz utwórz utworz daj i oraz`)
	listing      = set("show list which what how pokaż pokaz ile które ktore")
	asking       = set("ask have let tell niech zapytaj poproś popros każ kaz")
	saysTo       = set("to żeby zeby aby")
	baseWords    = set("from off based od z ze")
	requestWords = set("make add could would can you i i'd like want me for my mi please hey to do dla")
	politeWords  = set("please pls plz proszę prosze")
	pickJoins    = set(", and i oraz plus &")
	orWords      = set("or albo lub")
	placeNouns   = set("space repo repository project")
	thisMacs     = set("mac macbook computer machine laptop")
	manyAgents   = set("agents claudes agentów agentow agenty agentami")
	numbers      = set(`two three four five six seven eight nine ten dwa dwóch dwoch trzy trzech cztery czterech
		pięć pieciu pięciu piec sześć szesc sześciu siedem osiem dziewięć dziesięć`)
)

type words struct {
	w                          World
	s                          string
	toks                       []string
	at                         [][]int
	quoted                     []bool
	low                        []string
	terms                      []string
	spaces, worktrees, remotes map[string]string
}

func cutWords(w World, s string) *words {
	x := &words{w: w, s: s, at: wordRe.FindAllStringIndex(s, -1), spaces: map[string]string{}, worktrees: map[string]string{}, remotes: map[string]string{}}
	for _, sp := range w.Spaces {
		x.spaces[glue(sp.Name)] = sp.Name
		for _, wt := range sp.Worktrees {
			x.worktrees[glue(wt)] = wt
		}
	}
	for _, name := range w.Remotes {
		x.remotes[glue(name)] = name
	}
	x.at = splitWith(w, s, x.at)
	x.quoted = make([]bool, len(x.at))
	quotes := quotedIn(s)
	for i, at := range x.at {
		tok := s[at[0]:at[1]]
		x.toks = append(x.toks, tok)
		low := strings.ToLower(tok)
		if i == len(x.at)-1 {
			low = strings.TrimRight(low, ".")
		}
		x.low, x.terms = append(x.low, low), append(x.terms, term(low))
		for _, q := range quotes {
			x.quoted[i] = x.quoted[i] || at[0] < q[1] && q[0] < at[1]
		}
	}
	return x
}

func splitWith(w World, s string, at [][]int) [][]int {
	var out [][]int
	for _, a := range at {
		if tok := strings.ToLower(s[a[0]:a[1]]); strings.HasPrefix(tok, "w/") && isListed(w, tok[2:]) {
			out = append(out, []int{a[0], a[0] + 2}, []int{a[0] + 2, a[1]})
			continue
		}
		out = append(out, a)
	}
	return out
}

func isListed(w World, word string) bool {
	for _, p := range w.Programs {
		if word == strings.ToLower(p.Word) || slices.Contains(p.Models, word) || slices.Contains(p.Efforts, word) {
			return true
		}
	}
	return false
}

var closers = map[rune]string{'"': "\"", '\u201c': "\u201d", '\u201e': "\u201d\u201c", '\u00ab': "\u00bb", '`': "`", '\'': "'", '\u2018': "\u2019"}

func quotedIn(s string) [][2]int {
	var out [][2]int
	for i := 0; i < len(s); {
		r, n := rune(s[i]), 1
		for c := range closers {
			if strings.HasPrefix(s[i:], string(c)) {
				r, n = c, len(string(c))
			}
		}
		closing, ok := closers[r]
		single := r == '\'' || r == '\u2018'
		if !ok || i > 0 && !strings.ContainsRune(" \t\n:,;(", rune(s[i-1])) {
			i += n
			continue
		}
		end := -1
		for j := i + n; j < len(s); j++ {
			k := strings.IndexAny(s[j:], closing)
			if k < 0 {
				break
			}
			j += k
			size := 1
			for _, c := range s[j:] {
				size = len(string(c))
				break
			}
			after := j + size
			if !single || after == len(s) || strings.ContainsRune(" \t\n:,;.!?)", rune(s[after])) {
				end = after
				break
			}
		}
		if end < 0 {
			i += n
			continue
		}
		out = append(out, [2]int{i, end})
		i = end
	}
	return out
}

func (x *words) word(i int) string {
	if i < 0 || i >= len(x.low) || x.quoted[i] {
		return ""
	}
	return x.low[i]
}

func (x *words) term(i int) string {
	if x.word(i) == "" {
		return ""
	}
	return x.terms[i]
}

func glue(s string) string { return strings.ReplaceAll(norm(s), " ", "") }

func (x *words) named(i int, names map[string]string) (name string, n int) {
	run := ""
	for k := i; k < min(len(x.toks), i+4); k++ {
		word := x.word(k)
		if word == "" {
			break
		}
		run += glue(word)
		if found, ok := names[run]; ok {
			name, n = found, k+1-i
		}
	}
	return name, n
}

func (x *words) spaceAt(i int) (string, int)    { return x.named(i, x.spaces) }
func (x *words) worktreeAt(i int) (string, int) { return x.named(i, x.worktrees) }

func (x *words) isName(from, to int) bool {
	_, a := x.spaceAt(from)
	_, b := x.worktreeAt(from)
	return a >= to-from || b >= to-from
}

func (x *words) programAt(i int) (string, int) {
	for n := 2; n > 0; n-- {
		run := ""
		for k := i; k < i+n; k++ {
			if x.word(k) == "" {
				run = ""
				break
			}
			run += strings.TrimSuffix(x.word(k), "'s")
		}
		for _, p := range x.w.Programs {
			if run != "" && (declined(run, strings.ToLower(p.Word)) || declined(run, glue(p.Name))) {
				return p.Word, n
			}
		}
	}
	return "", 0
}

func (x *words) modelAt(i int) (string, int) {
	for _, p := range x.w.Programs {
		for _, m := range p.Models {
			if declined(x.word(i), strings.ToLower(m)) {
				if next := x.word(i + 1); next != "" && next[0] >= '0' && next[0] <= '9' {
					return "", 0
				}
				return m, 1
			}
		}
	}
	return "", 0
}

func (x *words) levelAt(i int) (string, int) {
	switch a, b := x.term(i), x.term(i+1); {
	case a == "extra" && b == "high" || a == "very" && b == "high":
		return "xhigh", 2
	case a == "extra-high" || a == "x-high":
		return "xhigh", 1
	case a == "maximum" || a == "maximal":
		return "max", 1
	}
	for _, p := range x.w.Programs {
		if slices.Contains(p.Efforts, x.term(i)) {
			return x.term(i), 1
		}
	}
	return "", 0
}

func (x *words) phrases() []phrase {
	if len(x.w.Programs) == 0 {
		return nil
	}
	var out []phrase
	for i := 0; i < len(x.toks); {
		last := -1
		if len(out) > 0 {
			last = out[len(out)-1].to
		}
		joined := last >= 0 && last < i
		for k := last; joined && k < i; k++ {
			joined = pickJoins[x.word(k)] || orWords[x.word(k)]
		}
		p, ok := x.phraseAt(i, last == i, joined)
		if !ok {
			i++
			continue
		}
		out = append(out, p)
		i = p.to
	}
	return out
}

func (x *words) phraseAt(i int, afterPick, joined bool) (phrase, bool) {
	if x.word(i) == "" {
		return phrase{}, false
	}
	for _, read := range []func(int) (phrase, bool){x.background, x.effort, x.runsIn, x.startsWith} {
		if p, ok := read(i); ok {
			p.closed = true
			return p, true
		}
	}
	if x.term(i) == "with" && (x.term(i+1) == "docker" || x.term(i+1) == "vm") && !x.isName(i+1, i+2) {
		if p, ok := x.listed(i + 1); ok {
			p.from, p.closed = i, false
			return p, true
		}
	}
	if afterPick || joined {
		if p, ok := x.listed(i); ok {
			return p, true
		}
	}
	return x.bare(i, afterPick, joined)
}

func (x *words) listed(i int) (phrase, bool) {
	j := i
	if x.word(j) == "on" || x.word(j) == "at" {
		j++
	}
	p := phrase{from: i, closed: true}
	if level, n := x.levelAt(j); n > 0 {
		p.to, p.picks = j+n, []choice{{pickEffort, level}}
	} else if j > i || x.isName(i, i+1) {
		return phrase{}, false
	} else if x.term(i) == "docker" {
		p.to, p.picks = i+1, []choice{{pickSandbox, SandboxDocker}}
	} else if x.term(i) == "vm" {
		p.to, p.picks = i+1, []choice{{pickSandbox, SandboxVM}}
	} else {
		return phrase{}, false
	}
	next := x.word(p.to)
	return p, p.to == len(x.toks) || pickJoins[next] || next == ":" || placeLeads[next] || pickLeads[x.term(p.to)]
}

func one(from, to, kind int, value string) (phrase, bool) {
	return phrase{from: from, to: to, picks: []choice{{kind, value}}}, true
}

func (x *words) background(i int) (phrase, bool) {
	j := i + 1
	if x.word(j) == "the" {
		j++
	}
	if x.word(i) == "in" && x.word(j) == "background" && !x.isName(j, j+1) || x.word(i) == "w" && x.word(j) == "tle" {
		return one(i, j+1, pickBackground, "")
	}
	if x.word(i) == "background" && agentNouns[x.word(i+1)] && !x.isName(i, i+1) {
		return one(i, i+1, pickBackground, "")
	}
	return phrase{}, false
}

func (x *words) effort(i int) (phrase, bool) {
	j := i
	if t := x.term(j); t == "with" || t == "at" || t == "on" || t == "na" || t == "using" {
		j++
	}
	if articles[x.word(j)] {
		j++
	}
	if level, n := x.levelAt(j); n > 0 && x.term(j+n) == "effort" {
		return one(i, j+n+1, pickEffort, level)
	}
	if x.term(j) == "effort" {
		j++
		if x.word(j) == ":" {
			j++
		}
		if level, n := x.levelAt(j); n > 0 {
			return one(i, j+n, pickEffort, level)
		}
	}
	return phrase{}, false
}

func (x *words) runsIn(i int) (phrase, bool) {
	lead, j := x.term(i), i+1
	if lead == "without" || (lead == "with" || lead == "in") && x.word(j) == "no" {
		if articles[x.word(j)] || x.term(j) == "any" || x.word(j) == "no" {
			j++
		}
		if x.term(j) == "sandbox" {
			return one(i, j+1, pickSandbox, SandboxNone)
		}
		return phrase{}, false
	}
	if !placeLeads[lead] {
		return phrase{}, false
	}
	if name, n := x.named(j, x.remotes); n > 0 && !x.isName(j, j+n) {
		return one(i, j+n, pickMachine, name)
	}
	if lead == "on" || lead == "na" {
		mine := x.term(j) == "this" || x.term(j) == "my"
		switch {
		case (mine && thisMacs[x.term(j+1)] || x.word(j) == "the" && x.word(j+1) == "mac") && x.term(j+2) != "sandbox" && x.term(j+2) != "virtual":
			return one(i, j+2, pickMachine, ThisMac)
		case lead == "na" && x.term(j) == "mac" && x.term(j+1) != "sandbox" && !x.isName(j, j+1):
			return one(i, j+1, pickMachine, ThisMac)
		}
	}
	if articles[x.word(j)] {
		j++
	}
	if x.isName(j, j+1) {
		return phrase{}, false
	}
	private := x.term(j) == "private"
	if private {
		j++
	}
	switch a, b := x.term(j), x.term(j+1); {
	case a == "vm":
		return one(i, j+1, pickSandbox, SandboxVM)
	case a == "virtual" && b == "machine", a == "machine" && b == "virtual":
		return one(i, j+2, pickSandbox, SandboxVM)
	case private:
	case a == "docker" && (b == "container" || b == "sandbox"), (a == "container" || a == "sandbox") && b == "docker":
		return one(i, j+2, pickSandbox, SandboxDocker)
	case a == "docker":
		return one(i, j+1, pickSandbox, SandboxDocker)
	case a == "mac" && b == "sandbox", a == "sandbox" && b == "mac":
		return one(i, j+2, pickSandbox, SandboxMac)
	}
	return phrase{}, false
}

func (x *words) startsWith(i int) (phrase, bool) {
	lead, j := x.term(i), i+1
	if !pickLeads[lead] && !programIn[lead] || lead == "use" && i == 0 {
		return phrase{}, false
	}
	article := x.word(j)
	if articles[article] {
		j++
	}
	if _, n := x.programAt(j + 1); n > 0 && agentNouns[x.word(j)] {
		j++
	}
	if x.term(j) == "model" {
		j++
	}
	p := phrase{from: i}
	value := j
	if word, n := x.programAt(j); n > 0 {
		p.picks = append(p.picks, choice{pickProgram, word})
		j += n
	}
	if model, n := x.modelAt(j); n > 0 && !programIn[lead] {
		p.picks = append(p.picks, choice{pickModel, model})
		j += n
		if x.term(j) == "model" {
			j++
		}
	}
	if len(p.picks) == 0 || placeLeads[lead] && x.isName(value, j) {
		return phrase{}, false
	}
	if (article == "a" || article == "an") && agentNouns[x.word(j)] {
		j++
	}
	p.to = j
	return p, true
}

func (x *words) bare(i int, afterPick, joined bool) (phrase, bool) {
	prev := x.word(i - 1)
	if i > 0 && naming[prev] {
		return phrase{}, false
	}
	p, j := phrase{from: i}, i
	if x.term(i) == "model" {
		j++
		if x.word(j) == ":" {
			j++
		}
		if model, n := x.modelAt(j); n > 0 {
			return one(i, j+n, pickModel, model)
		}
		return phrase{}, false
	}
	if p, ok := x.either(i); ok {
		return p, true
	}
	word, n := x.programAt(j)
	if n > 0 {
		p.picks = append(p.picks, choice{pickProgram, word})
		j += n
	}
	if model, n := x.modelAt(j); n > 0 {
		p.picks = append(p.picks, choice{pickModel, model})
		j += n
	}
	if len(p.picks) == 0 {
		return phrase{}, false
	}
	p.to = j
	if next := x.word(j); next == "tab" || next == "session" {
		p.stays = true
		return p, true
	} else if agentNouns[next] || workNouns[next] && !x.isName(i, j) {
		return p, true
	}
	if joined && (orWords[prev] || !x.leadsAway(j)) || word != "" && (agentNouns[prev] || manyAgents[prev]) && !x.isName(i, j) {
		p.closed = true
		return p, true
	}
	if prev == "," && !x.leadsAway(j) && (j == len(x.toks) || pickJoins[x.word(j)] || x.word(j) == ":" || placeLeads[x.word(j)] || pickLeads[x.term(j)]) {
		p.closed = true
		return p, true
	}
	if word == "" && (i == 0 && x.leadsAway(j) || asksFor[prev] && !pickJoins[prev]) {
		p.stays = true
		return p, true
	}
	if word != "" && (i == 0 || asksFor[prev]) {
		if len(p.picks) == 2 {
			p.to = i + n
			p.picks = p.picks[:1]
		}
		p.stays = true
		return p, true
	}
	if word == "" && (afterPick || joined || agentNouns[prev] || prev == "," || x.placeEndsAt(i)) {
		p.closed = afterPick || joined
		return p, true
	}
	return phrase{}, false
}

func (x *words) either(i int) (phrase, bool) {
	p := phrase{from: i}
	for j := i; ; j++ {
		if word, n := x.programAt(j); n > 0 {
			p.picks, j = append(p.picks, choice{pickProgram, word}), j+n
		} else if model, n := x.modelAt(j); n > 0 {
			p.picks, j = append(p.picks, choice{pickModel, model}), j+n
		} else {
			return phrase{}, false
		}
		if !orWords[x.word(j)] {
			p.to = j
			return p, len(p.picks) > 1 && agentNouns[x.word(j)]
		}
	}
}

func (x *words) leadsAway(i int) bool {
	if !placeLeads[x.word(i)] {
		return false
	}
	_, runs := x.runsIn(i)
	_, back := x.background(i)
	_, starts := x.startsWith(i)
	return !runs && !back && !starts
}

func (x *words) placeEndsAt(i int) bool {
	for n := 1; n <= 4 && i-n > 0; n++ {
		if placeLeads[x.word(i-n-1)] && x.isName(i-n, i) {
			return true
		}
	}
	return false
}

func (x *words) noPlace(end int, taken []phrase) (phrase, bool) {
	named := false
	for i := 0; i+1 < end; i++ {
		next := x.word(i + 1)
		if naming[x.word(i)] && next != "" && !nameEdges[next] {
			named = true
			continue
		}
		if !named || x.word(i) != "on" || x.word(i-1) == "based" || next == "" || nameEdges[next] {
			continue
		}
		switch next {
		case "top", "main", "master", "develop", "trunk", "origin", "this", "docker", "vm":
			continue
		}
		if x.isName(i+1, i+2) || strings.Contains(next, "/") || slices.ContainsFunc(taken, func(p phrase) bool { return p.overlaps(i, i+2) }) {
			continue
		}
		if after := x.word(i + 2); i+2 < end && !nameEdges[after] && !slices.ContainsFunc(taken, func(p phrase) bool { return p.from == i+2 }) {
			continue
		}
		return phrase{from: i, to: i + 2, picks: []choice{{pickNoPlace, strings.TrimRight(x.toks[i+1], ".")}}, closed: true}, true
	}
	return phrase{}, false
}

func (x *words) taskStart(ph []phrase) (lead, body int, colon bool) {
	lead, body, colon = x.taskSaid(ph)
	if comma, first := x.taskAfterComma(ph, lead, body); first > 0 {
		return comma, first, false
	}
	return lead, body, colon
}

func (x *words) taskAfterComma(ph []phrase, lead, body int) (comma, first int) {
	if len(ph) == 0 && !x.saysListed() {
		return 0, 0
	}
	end := len(x.toks)
	if body > 0 {
		end = lead
	}
	for i := 1; i < end; i++ {
		if x.word(i) != "," || !x.isRequest(i, ph) {
			continue
		}
		first := i + 1
		for first < end && politeWords[x.word(first)] {
			first++
		}
		if first >= end || x.startsOther(first, ph) {
			continue
		}
		return i, first
	}
	return 0, 0
}

func (x *words) saysListed() bool {
	for i := range x.toks {
		switch x.term(i) {
		case "docker", "vm", "sandbox", "effort":
			return true
		}
	}
	return x.namesProgram(0)
}

func (x *words) isRequest(end int, ph []phrase) bool {
	asked := false
	for i := 0; i < end; i++ {
		word := x.word(i)
		if k := slices.IndexFunc(ph, func(p phrase) bool { return p.from <= i && i < p.to }); k >= 0 {
			asked, i = asked || ph[k].stays, ph[k].to-1
			continue
		}
		prev := x.word(i - 1)
		switch {
		case agentNouns[word] || manyAgents[word] || workNouns[word]:
			asked = true
		case word == "":
			return false
		case word == ",", asksFor[word], commandWords[word], articles[word], numbers[word], placeLeads[word], placeNouns[word], naming[word], baseWords[word], requestWords[word], politeWords[word], x.known(i):
		case strings.Trim(word, "0123456789") == "", naming[prev], placeLeads[prev], baseWords[prev]:
		default:
			return false
		}
	}
	return asked && (!x.saysNew(end) || x.namesNew(end))
}

func (x *words) startsOther(i int, ph []phrase) bool {
	at := func(i int) *phrase {
		for k := range ph {
			if ph[k].from == i {
				return &ph[k]
			}
		}
		return nil
	}
	if p := at(i); p != nil && !p.stays {
		if next := p.to; next == len(x.toks) || !agentNouns[x.word(next)] && !manyAgents[x.word(next)] {
			return true
		}
	}
	switch word, next := x.word(i), x.word(i+1); {
	case word == "i" && (next == "want" || next == "need" || next == "would" || next == "think"):
	case pickJoins[word], word == "then", word == "next", word == "potem", word == "a" && next == "potem":
		return true
	}
	if word := x.word(i); word == "" || placeLeads[word] || baseWords[word] || naming[word] && !workNouns[word] || pickLeads[x.term(i)] && word != "use" && word != "run" {
		return true
	}
	if _, n := x.spaceAt(i); n > 0 {
		return true
	}
	if x.opens(i) {
		return true
	}
	for i < len(x.toks) {
		word := x.word(i)
		if p := at(i); p != nil {
			if p.stays {
				return p.to == len(x.toks) || x.leadsAway(p.to)
			}
			i = p.to
			continue
		}
		if workNouns[word] {
			return true
		}
		if agentNouns[word] || manyAgents[word] || commandNouns[word] {
			for agentNouns[x.word(i)] || commandNouns[x.word(i)] || manyAgents[x.word(i)] {
				i++
			}
			next := x.word(i)
			_, s := x.spaceAt(i + 1)
			_, w := x.worktreeAt(i + 1)
			return i == len(x.toks) || next == ":" || next == "," || pickJoins[next] || thereWords[next] || placeLeads[next] && max(s, w) > 0 || at(i) != nil
		}
		if !asksFor[word] && !articles[word] && !numbers[word] && (word == "" || strings.Trim(word, "0123456789") != "") {
			return false
		}
		i++
	}
	return false
}

func (x *words) opens(i int) bool {
	if word := x.word(i); word != "open" && word != "show" && word != "poka\u017c" && word != "otw\u00f3rz" {
		return false
	}
	i++
	for articles[x.word(i)] {
		i++
	}
	switch x.word(i) {
	case "settings", "commit", "ustawienia":
		return i+1 == len(x.toks)
	case "pull":
		return i+2 == len(x.toks)
	}
	_, s := x.spaceAt(i)
	_, w := x.worktreeAt(i)
	return max(s, w) > 0 && i+max(s, w) == len(x.toks)
}

func (x *words) taskSaid(ph []phrase) (lead, body int, colon bool) {
	said, words := 0, 0
	toks := slices.Clone(x.toks)
	for i := 1; i < len(toks); i++ {
		if w := x.word(i); x.word(i-1) == "z" && (w == "promptem" || w == "zadaniem") {
			toks[i-1], toks[i] = "with", "prompt"
		}
	}
	at, afterLead := taskLead(toks)
	inPhrase := func(i int) *phrase {
		for k := range ph {
			if ph[k].from <= i && i < ph[k].to {
				return &ph[k]
			}
		}
		return nil
	}
	for i := 0; i < len(x.toks); i++ {
		if said > 0 && at == i && i > 0 {
			return at, afterLead, false
		}
		if p := inPhrase(i); p != nil {
			if p.stays {
				said, words = said+1, words+1
				if asking[x.word(p.from-1)] {
					next := p.to
					if placeLeads[x.word(next)] {
						_, s := x.spaceAt(next + 1)
						_, w := x.worktreeAt(next + 1)
						if n := max(s, w); n > 0 {
							next += n + 1
						}
					}
					if word := x.word(next); next < len(x.toks) && !placeLeads[word] && !pickLeads[x.term(next)] && !saysTo[word] && !strings.Contains(":,;", x.toks[next]) &&
						!slices.ContainsFunc(ph, func(p phrase) bool { return p.from == next }) {
						return next, next, false
					}
				}
			}
			i = p.to - 1
			next := p.to
			if pickJoins[x.word(next)] {
				next++
			}
			if said > 0 && (x.word(next) == "prompt" || x.word(next) == "task" || x.word(next) == "promptem" || x.word(next) == "zadaniem") && next+1 < len(x.toks) {
				if x.word(next+1) == ":" {
					return p.to, next + 2, false
				}
				return p.to, next + 1, false
			}
			continue
		}
		word := x.word(i)
		if x.quoted[i] && !x.quoted[i-min(i, 1)] && said > 0 && words >= 2 && !naming[x.word(i-1)] &&
			(i+1 < len(x.toks) && x.quoted[i+1] || !x.saysNew(i) || x.namesNew(i)) {
			return i, i, false
		}
		switch {
		case agentNouns[word] || manyAgents[word] || workNouns[word]:
			said++
		case said == 0 || i+1 >= len(x.toks):
		case word == ":" && words >= 2:
			return i, i + 1, true
		case saysTo[word] && words >= 2 && !x.toPlace(i):
			return i, i + 1, false
		}
		words++
	}
	return 0, 0, false
}

func (x *words) toPlace(i int) bool {
	if articles[x.word(i+1)] {
		i++
	}
	_, n := x.spaceAt(i + 1)
	return n > 0
}

func (x *words) saysNew(end int) bool {
	for i := 0; i < end; i++ {
		if workNouns[x.word(i)] {
			return true
		}
	}
	return false
}

func (x *words) namesProgram(i int) bool {
	for ; i < len(x.toks); i++ {
		_, p := x.programAt(i)
		_, m := x.modelAt(i)
		if p > 0 || m > 0 {
			return true
		}
	}
	return false
}

func (x *words) namesNew(end int) bool {
	for i := 0; i+1 < end; i++ {
		if next := x.word(i + 1); naming[x.word(i)] && next != "" && !nameEdges[next] && !naming[next] {
			return true
		}
	}
	return false
}

func (x *words) namesPlace(end int, fresh bool, ph []phrase) bool {
	for i := 0; i < end; i++ {
		if slices.ContainsFunc(ph, func(p phrase) bool { return p.overlaps(i, i+1) }) {
			continue
		}
		if _, n := x.spaceAt(i); n > 0 {
			return true
		}
		if _, n := x.worktreeAt(i); n > 0 && !fresh {
			return true
		}
		if !fresh && hereRe.MatchString(x.word(i)) && x.word(i) != "" {
			return true
		}
	}
	return false
}

func (x *words) disagree(ph []phrase) bool {
	var c Call
	for _, p := range ph {
		for _, k := range p.picks {
			if c.pick(x.w, k) != "" {
				return true
			}
		}
	}
	return false
}

type tailPlace struct{ lead, from, to int }

func (x *words) tail(body int, ph []phrase, placed, fresh bool) (from int, how []phrase, where []tailPlace) {
	from = len(x.toks)
	space, worktree := placed, placed || fresh
	for end := from; ; {
		found := false
		for _, p := range ph {
			if p.to == end && p.from > body && p.closed {
				how = append(how, p)
				from, end, found = p.from, p.from, true
				break
			}
		}
		if found {
			continue
		}
		to, noun := end, false
		if placeNouns[x.word(to-1)] {
			to, noun = to-1, true
		}
		for n := 1; n <= 4 && to-n-1 > body && !found; n++ {
			lead := to - n - 1
			if noun && articles[x.word(lead)] || placeNouns[x.word(lead)] {
				lead--
			}
			if lead <= body || !placeLeads[x.word(lead)] {
				continue
			}
			_, s := x.spaceAt(to - n)
			_, w := x.worktreeAt(to - n)
			switch {
			case s == n && !space:
				space, found = true, true
			case w == n && !worktree && !noun:
				worktree, found = true, true
			}
			if found {
				where = append(where, tailPlace{lead, to - n, to})
				from, end = lead, lead
			}
		}
		if found {
			continue
		}
		if joins := x.word(end - 1); from < len(x.toks) && end == from && end-2 > body && (pickJoins[joins] || orWords[joins]) {
			end--
			if joins == "," {
				from = end
			}
			continue
		}
		slices.Reverse(how)
		slices.Reverse(where)
		if x.disagree(how) || (pickJoins[x.word(from-1)] || orWords[x.word(from-1)]) && slices.ContainsFunc(ph, func(p phrase) bool { return p.to == from-1 }) {
			return len(x.toks), nil, nil
		}
		return from, how, where
	}
}
