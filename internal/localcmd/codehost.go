package localcmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var (
	prWords      = set("pr mr pr-a pra pr'a pr-u pr-em pr-ze pull-request pullrequest merge-request mergerequest mr-a mr'a")
	pullWords    = []string{"pull", "merge"}
	requestNouns = set("request requesta requestu requestem requestowi request'a request'u")
	issueWords   = set(`issue issue'a issuea issue'u issuem issue'em issue-a ticket ticketa ticketu ticketem bug buga bugu bugiem
		zgłoszenie zgloszenie zgłoszenia zgloszenia zgłoszeniu zgloszeniu zgłoszeniem zgloszeniem`)
	notNouns    = set("issues issued tissue requests requested bus but big bag rug tickets pul full puli mergers")
	numberMarks = set("number no no. nr nr. num numer numerze numeru")

	hostOpeners = set(`please pls plz proszę prosze can could would you ok okay now just and go ahead let's lets then so alright
		yes yeah hey also well dobra dobrze więc wiec możesz mozesz tak i want need like to me us i'd we'd we chcę chce chciałbym`)
	hostClosers = set("please pls plz proszę prosze thanks thx dzięki dzieki now teraz ? ! . ,")

	finds = set(`open show see view find get display look at go to jump take me check what is what's whats which bring up switch the a an my our for
		where is status of gimme lemme let
		pokaż pokaz otwórz otworz zobacz znajdź znajdz idź idz do przejdź przejdz mi na wyświetl wyswietl zobaczyć podgląd`)
	starters = set(`start started begin kick fix tackle implement solve pick take grab do go
		weź wez zajmij zrób zrob rób rob robić robic zrobić zrobic napraw zacznij rozpocznij startuj wystartuj zaimplementuj`)
	workVerbs = set(`work working pracuj popracuj popracować popracowac pracować pracowac pracę prace praca pracy pracujmy`)
	workFill  = set("on up off at get have the a an our my new over się sie za nad na z od from for dla do of")
	workFor   = set("on for from of dla nad na do z od")
	toWorking = set("start begin kick get")
	asksOne   = set("can could would will możesz mozesz")
	makesWork = set("new create make add start spin up a an nowy nowego nowa nową utwórz utworz stwórz stworz zrób zrob odpal uruchom")

	makes = set(`create craete crate make new raise submit file prepare report add log write send put utwórz utworz stwórz stworz zrób zrob załóż zaloz
		wystaw przygotuj zgłoś zglos dodaj wrzuć wrzuc nowy nowe nowego nową`)
	opensOne = set("open start otwórz otworz")
	aNew     = set("a an new another up nowy nowe nowego")
	makeFill = set("a an the new another up me us my mi nam nowy nowe nowego github gitlab")
	drafts   = set("draft drafted draftowy draftowego drafta szkic szkicowy roboczy roboczego")
	draftAs  = set("as a an in make it jako w")

	titleCalls = set("called titled named entitled saying about for that zatytułowane zatytułowany zatytulowane pod")
	titleAbout = set("about called titled named with on for regarding that which says mentioning : o dotyczący dotyczace dotyczące")
	intoWords  = set("into to against onto")
	hostPlaces = set("in on at inside within w we na for from of dla z ze do")
	hereWords  = set("here tu tutaj")
)

func (r *Reader) readHost(w World, s string) (Result, bool) {
	x := cutWords(w, s)
	if len(x.toks) == 0 {
		return Result{}, false
	}
	if _, _, ok := nameAlone(w, s, true); ok {
		return Result{}, false
	}
	h := &hostWords{words: x, to: len(x.toks)}
	for h.to > 1 && hostClosers[x.word(h.to-1)] {
		h.to--
	}
	for h.from < h.to-1 && hostOpeners[x.word(h.from)] {
		h.from++
	}
	if res, ok := h.startWork(); ok {
		return res, true
	}
	if res, ok := h.createPR(); ok {
		return res, true
	}
	if res, ok := h.newIssue(); ok {
		return res, true
	}
	if res, ok := h.find(); ok {
		return res, true
	}
	return h.findTitle(r)
}

func asksForWork(w World, s string) bool {
	x := cutWords(w, s)
	if _, body, _ := x.taskStart(x.phrases()); body > 0 {
		return false
	}
	for i := range x.toks {
		if n := x.refAt(i); n.to > 0 && !x.isName(i, n.to) {
			for k := range i {
				if workVerbs[x.word(k)] || starters[x.word(k)] && (n.of != "" || n.hash) {
					return true
				}
			}
			return false
		}
	}
	return false
}

func agentOnNumber(w World, s string) bool {
	x := cutWords(w, s)
	if _, body, _ := x.taskStart(x.phrases()); body > 0 {
		return false
	}
	agent := false
	for i := range x.toks {
		if n := x.refAt(i); n.to > 0 && !x.isName(i, n.to) {
			return agent && workFor[x.word(i-1)]
		}
		agent = agent || agentNouns[x.word(i)]
	}
	return false
}

type hostWords struct {
	*words
	from, to int
}

type hostRef struct {
	of     string
	number int
	hash   bool
	space  string
	to     int
}

func (x *words) nounAt(i int) (of string, to int) {
	near := func(word, want string) bool {
		return word == want || len(want) >= 4 && len([]rune(word)) >= 4 && !notNouns[word] && slips(word, want) == 1
	}
	word := x.word(i)
	for _, pull := range pullWords {
		if next := x.word(i + 1); near(word, pull) && !notNouns[next] && (requestNouns[next] || near(next, "request")) {
			return OfPullRequest, i + 2
		}
	}
	switch {
	case prWords[word]:
		return OfPullRequest, i + 1
	case issueWords[word], near(word, "issue"):
		return OfIssue, i + 1
	}
	return "", 0
}

func (x *words) refAt(i int) hostRef {
	of, at := x.nounAt(i)
	if at == 0 {
		at = i
		for _, joined := range []struct{ word, of string }{{"pr", OfPullRequest}, {"mr", OfPullRequest}, {"issue", OfIssue}} {
			if rest, ok := strings.CutPrefix(x.word(i), joined.word); ok {
				if rest == "" {
					break
				}
				if n, hash := hostNumber(rest); n > 0 {
					return hostRef{of: joined.of, number: n, hash: hash, to: i + 1}
				}
			}
		}
	} else if numberMarks[x.word(at)] || x.word(at) == ":" {
		at++
	}
	if x.word(at) == "!" && at+1 < len(x.toks) && x.at[at][1] == x.at[at+1][0] {
		if n, hash := hostNumber(x.word(at + 1)); n > 0 && !hash && of != OfIssue {
			return hostRef{of: OfPullRequest, number: n, to: at + 2}
		}
	}
	if n, hash := hostNumber(x.word(at)); n > 0 {
		if at+1 < len(x.toks) && x.toks[at+1] == ":" && at+2 < len(x.toks) && x.at[at][1] == x.at[at+1][0] && x.at[at+1][1] == x.at[at+2][0] {
			return hostRef{}
		}
		if after, to := x.nounAt(at + 1); to > 0 && of == "" && x.refAt(at+1).to == 0 {
			return hostRef{of: after, number: n, hash: hash, to: to}
		}
		return hostRef{of: of, number: n, hash: hash, to: at + 1}
	}
	if name, digits, ok := strings.Cut(x.word(at), "#"); ok && name != "" {
		if n, _ := hostNumber(digits); n > 0 && x.spaces[glue(name)] != "" {
			return hostRef{of: of, number: n, hash: true, space: x.spaces[glue(name)], to: at + 1}
		}
	}
	return hostRef{}
}

func hostNumber(word string) (n int, hash bool) {
	digits, hash := strings.CutPrefix(word, "#")
	if digits == "" || len(digits) > 7 || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	n, _ = strconv.Atoi(digits)
	return n, hash
}

type hostPlace struct {
	Place
	kind     string
	from, to int
	problem  string
}

func (x *words) spaceSaid(i int) (p hostPlace, to int) {
	at := i
	if hostPlaces[x.word(at)] {
		at++
		if hereWords[x.word(at)] {
			return hostPlace{}, at + 1
		}
		if x.word(at) == "this" && placeNouns[x.word(at+1)] {
			return hostPlace{}, at + 2
		}
	} else if hereWords[x.word(at)] {
		return hostPlace{}, at + 1
	}
	for articles[x.word(at)] {
		at++
	}
	name, n := x.spaceAt(at)
	if n == 0 {
		return hostPlace{}, 0
	}
	p = hostPlace{Place: Place{Space: name}, kind: SpanSpace, from: at, to: at + n}
	to = p.to
	for placeNouns[x.word(to)] {
		to++
	}
	return p, to
}

func (x *words) mistypedSpace(i, end int) (p hostPlace, to int) {
	if !placeLeads[x.word(i)] || i+2 != end || x.word(i+1) == "" {
		return hostPlace{}, 0
	}
	typed := x.toks[i+1]
	p = hostPlace{kind: SpanSpace, from: i + 1, to: i + 2}
	one, several, _ := spacesSaid(x.w, typed, x.w.Typing && end == len(x.toks))
	switch {
	case one != "":
		p.Space = one
	case len(several) > 0:
		p.problem = fmt.Sprintf("%q is %s", typed, strings.Join(several, " or "))
	default:
		p.problem = fmt.Sprintf("no space like %q", typed)
	}
	return p, end
}

func (x *words) span(from, to int, kind string) Span {
	return Span{Start: x.at[from][0], End: x.at[to-1][1], Kind: kind}
}

func (x *words) placed(res *Result, p hostPlace) {
	if p.to == 0 {
		return
	}
	res.Spans = append(res.Spans, x.span(p.from, p.to, p.kind))
	res.Call.Space = p.Space
	if p.problem != "" && res.Problem == "" {
		res.Problem = p.problem
	}
}

func sortSpans(res *Result) {
	slices.SortStableFunc(res.Spans, func(a, b Span) int { return a.Start - b.Start })
}

func (h *hostWords) find() (Result, bool) {
	res := Result{Call: Call{Action: Find, Space: h.w.Current.Space}}
	seen := hostRef{}
	place := hostPlace{}
	for i := h.from; i < h.to; {
		if ref := h.refAt(i); ref.to > 0 && seen.to == 0 {
			seen = ref
			res.Spans = append(res.Spans, h.span(i, ref.to, SpanPick))
			i = ref.to
			continue
		}
		p, to := h.spaceSaid(i)
		if to == 0 && seen.to > 0 {
			p, to = h.mistypedSpace(i, h.to)
		}
		switch {
		case to > 0 && (p.to == 0 || place.to == 0):
			if p.to > 0 {
				place = p
			}
			i = to
		case seen.to == 0 && finds[h.word(i)], h.word(i) == ",":
			i++
		default:
			return Result{}, false
		}
	}
	if seen.to == 0 || seen.space != "" && place.to > 0 {
		return Result{}, false
	}
	res.Call.Number, res.Call.Of, res.Call.Hash = seen.number, seen.of, seen.hash
	if seen.space != "" {
		res.Call.Space = seen.space
	}
	h.placed(&res, place)
	sortSpans(&res)
	return res, true
}

func (h *hostWords) findTitle(r *Reader) (Result, bool) {
	i := h.from
	for finds[h.word(i)] && !articles[h.word(i)] {
		i++
	}
	the := articles[h.word(i)]
	for articles[h.word(i)] {
		i++
	}
	if i >= h.to {
		return Result{}, false
	}
	of, body := h.nounAt(i)
	noun := h.span(i, max(body, i+1), SpanPick)
	end := h.to
	if body == 0 {
		last := end - 1
		for n := 1; n <= 2 && of == ""; n++ {
			if o, to := h.nounAt(end - n); to == end {
				of, last = o, end-n
			}
		}
		if of == "" || !the || last <= i {
			return Result{}, false
		}
		noun, body, end = h.span(last, end, SpanPick), i, last
	} else {
		for titleAbout[h.word(body)] {
			body++
		}
	}
	res := Result{Call: Call{Action: Find, Of: of, Space: h.w.Current.Space}, Spans: []Span{noun}}
	place, from := h.placeAtEnd(body, end)
	if place.to > 0 {
		end = from
	}
	if body >= end {
		return Result{}, false
	}
	for k := body; k < end; k++ {
		if word := h.word(k); agentNouns[word] || manyAgents[word] || workNouns[word] || commandNouns[word] || h.refAt(k).to > 0 {
			return Result{}, false
		}
	}
	if old := r.readStarts(h.w, h.s); old.Problem == "" && old.Call.Action != None && old.Call.Action != Show || old.Mixed {
		return Result{}, false
	}
	h.placed(&res, place)
	title := h.span(body, end, SpanTask)
	res.Call.Title = h.s[title.Start:title.End]
	if !slices.ContainsFunc(h.low[body:end], func(word string) bool { return len(word) > 2 && strings.ContainsFunc(word, unicode.IsLetter) }) {
		return Result{}, false
	}
	res.Spans = append(res.Spans, title)
	sortSpans(&res)
	return res, true
}

func (x *words) placeAtEnd(body, end int) (p hostPlace, from int) {
	for i := max(body, end-6); i < end; i++ {
		if !placeLeads[x.word(i)] {
			continue
		}
		if p, to := x.spaceSaid(i); to == end && p.to > 0 {
			return p, i
		}
		if word := x.word(i + 1); i+2 == end && len([]rune(word)) >= 5 {
			for typed, name := range x.spaces {
				if slips(glue(word), typed) == 1 {
					return hostPlace{Place: Place{Space: name}, kind: SpanSpace, from: i + 1, to: end}, i
				}
			}
		}
	}
	return hostPlace{}, 0
}

func (h *hostWords) asksIfWorked() bool {
	for i := range h.from {
		if asksOne[h.word(i)] {
			return false
		}
	}
	for i := h.to; i < len(h.toks); i++ {
		if h.word(i) == "?" {
			return true
		}
	}
	return false
}

func (h *hostWords) startWork() (Result, bool) {
	ph := h.phrases()
	at, ref := 0, hostRef{}
	for i := h.from; i < h.to && ref.to == 0; i++ {
		if slices.ContainsFunc(ph, func(p phrase) bool { return p.overlaps(i, i+1) }) {
			continue
		}
		at, ref = i, h.refAt(i)
	}
	if ref.to == 0 {
		return Result{}, false
	}
	if _, body, _ := h.taskStart(ph); body > 0 && body <= at {
		return Result{}, false
	}
	res := Result{Call: Call{Action: StartWork, Space: h.w.Current.Space, Number: ref.number, Of: ref.of, Hash: ref.hash}}
	res.Spans = []Span{h.span(at, ref.to, SpanPick)}
	head, body := h.to, 0
	for i := ref.to; i < h.to; i++ {
		if h.word(i) == ":" {
			head, body = i, i+1
		} else if h.word(i) == "with" && (h.word(i+1) == "prompt" || h.word(i+1) == "task") || h.word(i) == "z" && (h.word(i+1) == "promptem" || h.word(i+1) == "zadaniem") {
			head, body = i, i+2
			if h.word(body) == ":" {
				body++
			}
		} else if h.quoted[i] {
			head, body = i, i
		} else if next := i + 1; h.word(i) == "," && next < h.to && !h.startsOther(next, ph) && !naming[h.word(next)] {
			head, body = i, next
		} else {
			continue
		}
		break
	}
	if body > 0 && body >= len(h.toks) {
		return Result{}, false
	}
	var picks []phrase
	place := hostPlace{}
	starter, work, made, lead := false, false, false, ""
	agent, asked, going := false, false, false
	for i := h.from; i < head; {
		if i == at {
			i = ref.to
			continue
		}
		if k := slices.IndexFunc(ph, func(p phrase) bool { return p.from == i }); k >= 0 && ph[k].to <= head {
			picks = append(picks, ph[k])
			starter = starter || ph[k].stays
			i = ph[k].to
			continue
		}
		word := h.word(i)
		if p, to := h.spaceSaid(i); to > 0 && (p.to == 0 || place.to == 0) {
			if p.to > 0 {
				place = p
			}
			i = to
			continue
		}
		if i > at {
			next := h.word(i + 1)
			switch {
			case pickJoins[word] && i+1 < head:
				i++
				continue
			case (baseWords[word] || word == "based") && next != "" && i+1 < head:
				if next == "on" || next == "of" {
					i++
				}
				if i+1 >= head || res.Call.Base != "" {
					return Result{}, false
				}
				res.Call.Base = h.toks[i+1]
				res.Spans = append(res.Spans, h.span(i+1, i+2, SpanBase))
				i += 2
				continue
			case naming[word] && !workNouns[word] && next != "" && i+1 < head && !articles[next]:
				if res.Call.Branch != "" {
					return Result{}, false
				}
				res.Call.Branch = h.toks[i+1]
				res.Spans = append(res.Spans, h.span(i+1, i+2, SpanWorktree))
				i += 2
				continue
			case word == "in" && articles[next] && workNouns[h.word(i+2)] && naming[h.word(i+3)]:
				i += 3
				continue
			}
			if p, to := h.mistypedSpace(i, head); to > 0 && place.to == 0 {
				if _, n := h.worktreeAt(i + 1); n > 0 {
					return Result{}, false
				}
				place, i = p, to
				continue
			}
			return Result{}, false
		}
		lead = word
		agent = agent || agentNouns[word]
		going = going || word == "working" && !(i > h.from && toWorking[h.word(i-1)])
		asked = asked || starters[word] || makesWork[word] && !articles[word] || opensOne[word]
		switch {
		case workVerbs[word]:
			work = true
		case workNouns[word] || agentNouns[word] && word != "tab" && word != "session":
			made = true
		case starters[word]:
			starter = true
		case workFill[word] || makesWork[word] || word == ",":
		case opensOne[word] && aNew[h.word(i+1)]:
		default:
			return Result{}, false
		}
		i++
	}
	if (agent || going) && !asked || body == 0 && h.asksIfWorked() {
		return Result{}, false
	}
	bare := ref.of == "" && !ref.hash
	if made {
		starter = workFor[lead] && !work
	}
	if !starter && !work || bare && !work {
		return Result{}, false
	}
	if ref.space != "" {
		if place.to > 0 {
			return Result{}, false
		}
		res.Call.Space = ref.space
	}
	h.placed(&res, place)
	if body == 0 {
		res = h.withPicks(res, picks)
		sortSpans(&res)
		return res, true
	}
	return h.workTask(res, ph, picks, body, place.to > 0), true
}

func (h *hostWords) workTask(res Result, ph, picks []phrase, body int, placed bool) Result {
	from, how, where := h.tail(body, ph, placed, true)
	task := func(res Result, to int) Result {
		sp := h.span(body, to, SpanTask)
		res.Call.Prompt = strings.TrimSpace(unquotedWhole(h.s[sp.Start:sp.End]))
		res.Spans = append(slices.Clone(res.Spans), sp)
		return res
	}
	all := h.withPicks(task(res, len(h.toks)), picks)
	sortSpans(&all)
	if from == len(h.toks) || from <= body {
		return all
	}
	out := task(res, from)
	for _, at := range where {
		name, _ := h.spaceAt(at.from)
		h.placed(&out, hostPlace{Place: Place{Space: name}, kind: SpanSpace, from: at.from, to: at.to})
	}
	out = h.withPicks(out, slices.Concat(picks, how))
	sortSpans(&out)
	out.Whole = &all
	return out
}

func unquotedWhole(s string) string {
	if q := quotedIn(s); len(q) == 1 && q[0] == [2]int{0, len(s)} {
		return unquoted(s)
	}
	return s
}

func (h *hostWords) makesNew(of string) (res Result, place hostPlace, after int, ok bool) {
	asked, open, one := false, false, false
	for i := h.from; i < h.to; {
		if got, to := h.nounAt(i); to > 0 && got == of {
			return res, place, to, asked || open && (one || res.Call.Draft)
		}
		word := h.word(i)
		switch {
		case drafts[word] && of == OfPullRequest:
			res.Call.Draft = true
			asked = asked || i == h.from
			res.Spans = append(res.Spans, h.span(i, i+1, SpanPick))
		case makes[word]:
			asked = true
		case opensOne[word]:
			open = true
		case makeFill[word], word == ",", word == ":":
		default:
			p, to := h.whereSaid(i, of)
			if to == 0 || place.to > 0 {
				return Result{}, hostPlace{}, 0, false
			}
			place, i = p, to
			continue
		}
		one = one || aNew[word]
		i++
	}
	return Result{}, hostPlace{}, 0, false
}

func (h *hostWords) whereSaid(i int, of string) (hostPlace, int) {
	if of == OfIssue {
		if !hostPlaces[h.word(i)] && i != h.from {
			return hostPlace{}, 0
		}
		return h.spaceSaid(i)
	}
	at := i
	if hostPlaces[h.word(at)] {
		at++
	}
	if hereWords[h.word(at)] {
		return hostPlace{}, at + 1
	}
	if at > i && (h.word(at) == "this" || h.word(at) == "current") && (placeNouns[h.word(at+1)] || workNouns[h.word(at+1)]) {
		return hostPlace{}, at + 2
	}
	from := at
	for articles[h.word(from)] {
		from++
	}
	ends := h.nameEnds(from)
	if len(ends) == 0 {
		return hostPlace{}, 0
	}
	to := ends[len(ends)-1]
	return h.worktreeSaid(from, to), to
}

func (h *hostWords) worktreeSaid(from, to int) hostPlace {
	name := to
	for name > from+1 && (placeNouns[h.word(name-1)] || workNouns[h.word(name-1)]) {
		name--
	}
	found, spans := h.commitWhere(h.w, Call{Action: CreatePR}, from, name)
	p := hostPlace{Place: Place{found.Call.Space, found.Call.Worktree}, kind: spans[0].Kind, from: from, to: name, problem: found.Problem}
	return p
}

func (h *hostWords) createPR() (Result, bool) {
	res, place, i, ok := h.makesNew(OfPullRequest)
	if !ok {
		return Result{}, false
	}
	res.Call.Action = CreatePR
	for i < h.to {
		at := i
		for draftAs[h.word(at)] {
			at++
		}
		if drafts[h.word(at)] && !res.Call.Draft {
			res.Call.Draft = true
			res.Spans = append(res.Spans, h.span(at, at+1, SpanPick))
			i = at + 1
			continue
		}
		if intoWords[h.word(i)] && res.Call.Base == "" && i+1 < h.to && h.word(i+1) != "" && !articles[h.word(i+1)] {
			res.Call.Base = h.toks[i+1]
			res.Spans = append(res.Spans, h.span(i+1, i+2, SpanBase))
			i += 2
			continue
		}
		if from := h.prTitle(i); from > i && from < h.to {
			title := h.span(from, h.to, SpanTask)
			res.Call.Title = unquotedWhole(h.s[title.Start:title.End])
			res.Spans = append(res.Spans, title)
			break
		}
		if h.word(i) == "," {
			i++
			continue
		}
		if place.to > 0 {
			return Result{}, false
		}
		p, to := h.whereSaid(i, OfPullRequest)
		if to == 0 && hostPlaces[h.word(i)] && h.word(i+1) != "me" {
			to = i + 1
			for to < h.to && h.word(to) != "," && !draftAs[h.word(to)] && !drafts[h.word(to)] {
				to++
			}
			if !h.canName(i+1, to) {
				return Result{}, false
			}
			if _, _, digits := hostDigits(h.words, i+1, to); digits {
				return Result{}, false
			}
			p = h.worktreeSaid(i+1, to)
		}
		if to == 0 {
			return Result{}, false
		}
		if p.to > 0 {
			place = p
		}
		i = to
	}
	res.Call.Space, res.Call.Worktree = h.w.Current.Space, h.w.Current.Worktree
	if place.to > 0 {
		h.placed(&res, place)
		res.Call.Worktree = place.Worktree
	}
	sortSpans(&res)
	return res, true
}

func (h *hostWords) prTitle(i int) int {
	if word := h.word(i); word == "for" || word == "about" || word == "that" || word == "," {
		return i
	}
	return h.titleStart(i)
}

func hostDigits(x *words, from, to int) (hostRef, int, bool) {
	for i := from; i < to; i++ {
		if ref := x.refAt(i); ref.to > 0 {
			return ref, i, true
		}
	}
	return hostRef{}, 0, false
}

func (h *hostWords) newIssue() (Result, bool) {
	res, place, i, ok := h.makesNew(OfIssue)
	if !ok {
		return Result{}, false
	}
	res.Call.Action, res.Call.Space = NewIssue, h.w.Current.Space
	end := h.to
	if place.to == 0 {
		if p, to := h.whereSaid(i, OfIssue); to > 0 {
			place, i = p, to
		}
	}
	i = h.titleStart(i)
	if place.to == 0 {
		if p, from := h.placeAtEnd(i, end); p.to > 0 {
			place, end = p, from
		}
	}
	h.placed(&res, place)
	if i < end {
		title := h.span(i, end, SpanTask)
		if end == h.to {
			title.End = len(strings.TrimRight(h.s, " \t\r\n"))
			if polite := politeRe.FindStringIndex(h.s[title.Start:]); polite != nil {
				title.End = title.Start + polite[0]
			}
		}
		res.Call.Title = strings.TrimSpace(unquotedWhole(h.s[title.Start:title.End]))
		res.Spans = append(res.Spans, title)
	}
	sortSpans(&res)
	return res, true
}

func (x *words) titleStart(i int) int {
	switch word := x.word(i); {
	case word == ":" || word == "," || dashes[word]:
		return i + 1
	case titleCalls[word] && word != "pod":
		return x.pastColon(i + 1)
	case (word == "with" || word == "z" || word == "pod") && !x.quoted[i]:
		at := i + 1
		for articles[x.word(at)] {
			at++
		}
		if next := x.word(at); next == "title" || next == "tytułem" || next == "tytulem" {
			return x.pastColon(at + 1)
		}
	case word == "title" && x.word(i+1) == ":":
		return i + 2
	}
	return i
}
