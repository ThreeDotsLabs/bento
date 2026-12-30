package localcmd

import (
	"slices"
	"strings"
	"unicode"
)

var (
	commitVerbs = set(`commit commituj zacommituj scommituj skomituj zakomituj komituj zakomitowac zacommitowac commitnij
		commitowac scommitowac skomitowac commitujemy zacommitujmy zcommituj skommituj zakommituj`)
	commitNouns   = set("commit commita komit komita")
	makeVerbs     = set(`make do create zrob utworz stworz wykonaj rob robimy zrobmy zrobic daj`)
	makeFillers   = set("a an the one new another quick small git me us mi nam jeden nowy nowego szybki szybkiego maly malego sobie")
	newCommits    = set("new another nowy nowego")
	polishMakes   = set("zrob utworz stworz wykonaj rob robimy zrobmy zrobic daj")
	commitOpeners = set(`please pls plz proszę prosze can could would you ok okay now just and go ahead let's lets teraz git
		then so alright right yes yeah hey also next to weź wez dobra dobrze więc wiec możesz mozesz tak a
		i want need like let me us chcę chce`)
	commitAsides  = set("please pls plz proszę prosze now teraz just quickly szybko mi me nam here tutaj")
	fromPlaces    = set("from for of z ze dla")
	commitPlaces  = set("in on at inside within to w we na do")
	commitObjects = set(`changes change files work edits diff everything all it this these nothing stuff staged zmiany zmianę
		zmiane zmian pliki plików plikow wszystko wszystkiego tego zmianami plikami`)
	commitArticles = set("the my all local uncommitted pending latest these this our current staged of moje te wszystkie wszystkich tych moich to obecne")
	messageNouns   = set(`message description title subject text comment wiadomoscia wiadomosc opisem opis komunikatem
		komunikat tytulem trescia tekstem komentarzem messagem messageem`)
	shortNouns   = set("msg msgem mesg messg")
	messageLeads = set("with using z ze w/ w whit")
	nounFillers  = set("a an the this following short commit")
	bareNouns    = set("message wiadomosc wiadomoscia withmessage")
	callings     = set("called named titled entitled labelled saying jako nazwany nazwanego zatytulowany zatytulowanego")
	polishNouns  = map[string]map[string]bool{"o": set("tresci tytule nazwie opisie"), "pod": set("tytulem nazwa haslem"), "under": set("title name")}
	notCallings  = set("soon usual always before is normal needed you i we if though planned long far well many much")
	dashes       = set("- – —")
	ownWords     = set(`commits commity commitu commitem commitow messages massage massages messaged descriptions
		title titles tile tiles tilde titled subjects texts test tests next tent tex testem popisem comments commend
		width wish wit call calls caller callee culled name names tamed gamed named tiled tilted tilled paying laying
		staying playing slaying swaying saving jak jaki jaka jakie jakos jakas jajko nazwanym nazwane nazwana zatytulowana
		tekstom wiadomosci tytule`)
	aboutCommits = set(`window view form dialog panel tab pane tool button message messages msg history log list hash id
		hook hooks graph diff details template author settings okno okna okienko historia historię`)
	notMessages = set(`and & + then i oraz potem or lub push amend when if after before once until unless while every later now
		as from by for tomorrow today soon again gdy kiedy jak jeśli jesli po później pozniej teraz jutro wypchnij
		is isn't was are does doesn't did didn't has jest`)
	unmarked = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")
)

func nearly(word string, list map[string]bool) bool {
	word = unmarked.Replace(word)
	if word == "" || list[word] {
		return word != ""
	}
	if ownWords[word] || len([]rune(word)) < 3 {
		return false
	}
	for w := range list {
		if len(w) >= 4 && slips(word, w) == 1 {
			return true
		}
	}
	return false
}

func (x *words) commitVerb(i int) (end int, made bool) {
	if nearly(x.word(i), commitVerbs) {
		return i + 1, false
	}
	word := unmarked.Replace(x.word(i))
	at := i + 1
	if !makeVerbs[word] && !newCommits[word] {
		return 0, false
	}
	for makeFillers[unmarked.Replace(x.word(at))] {
		at++
	}
	if !nearly(x.word(at), commitNouns) {
		return 0, false
	}
	return at + 1, true
}

func (x *words) commitAsked() (at, end int, made bool, where []int) {
	i := 0
	for commitOpeners[x.word(i)] || i > 0 && x.word(i) == "," || x.word(i) == "no" && x.word(i+1) == "to" {
		if end, made = x.commitVerb(i); end > 0 {
			break
		}
		i++
	}
	if end, made = x.commitVerb(i); end > 0 {
		return i, end, made, nil
	}
	if !placeLeads[x.word(i)] {
		return 0, 0, false, nil
	}
	for at = i + 2; at < len(x.toks) && at-i <= 6; at++ {
		if end, made = x.commitVerb(at); end == 0 {
			continue
		}
		to := at
		if x.word(to-1) == "," || x.word(to-1) == ":" {
			to--
		}
		if !x.canName(i+1, to) {
			return 0, 0, false, nil
		}
		return at, end, made, []int{i + 1, to}
	}
	return 0, 0, false, nil
}

func asksForCommit(w World, s string) bool {
	x := cutWords(w, s)
	_, end, made, _ := x.commitAsked()
	if end == 0 {
		return false
	}
	for i := end; made && i < min(len(x.toks), end+3); i++ {
		if x.word(i) == ":" {
			break
		}
		if workNouns[x.word(i)] || agentNouns[x.word(i)] {
			return false
		}
	}
	return true
}

func startsNothing(res Result) bool {
	for _, part := range res.Parts {
		if a := part.Call.Action; a != None && a != Show {
			return false
		}
	}
	return len(res.Parts) > 0 || res.Call.Action == None || res.Call.Action == Show
}

func readCommit(w World, s string) (Result, bool) {
	x := cutWords(w, s)
	verb, i, made, where := x.commitAsked()
	if i == 0 {
		return Result{}, false
	}
	i = x.pastAsides(i)
	what := x.pastAsides(x.commitObject(i))
	from, led := x.messageStart(what)
	switch {
	case led || where != nil:
	case x.placedBefore(what) != nil:
		where = x.placedBefore(what)
		from, led = x.ledAt(where[1])
	case hereRe.MatchString(x.word(what)):
		if from, led = x.messageStart(what + 1); !led && (from >= len(x.toks) || !x.quoted[from]) {
			return Result{}, false
		}
	case commitPlaces[x.word(what)]:
		to := 0
		from, to, led = x.commitPlace(what + 1)
		if to == 0 {
			return Result{}, false
		}
		where = []int{what + 1, to}
	}
	if from >= len(x.toks) {
		return Result{}, false
	}
	if !led && (what > i || x.notMessage(from)) {
		return Result{}, false
	}
	if !led && where == nil && x.leadAfter(from) {
		return Result{}, false
	}
	if made && !polishMakes[unmarked.Replace(x.word(verb))] && what == i && (nearly(x.word(i), bareNouns) || shortNouns[x.word(i)]) && from == i+1 && !x.quoted[from] {
		return Result{}, false
	}
	if made && !led && where == nil && !x.quoted[from] && !(polishMakes[unmarked.Replace(x.word(verb))] && len(x.toks)-from > 1 && !aboutCommits[x.word(from)]) {
		return Result{}, false
	}
	at := x.at[from][0]
	end := len(strings.TrimRight(s, " \t\r\n"))
	message := s[at:end]
	problem := ""
	if q := quotedIn(message); len(q) == 1 && q[0][0] == 0 {
		if q[0][1] == len(message) {
			message = strings.TrimSpace(unquoted(message))
		} else if x.placeAfter(at + q[0][1]) {
			problem = "name the worktree before the message"
		}
	}
	if !strings.ContainsFunc(message, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return Result{}, false
	}
	c := Call{Action: Commit, Message: message}
	if problem != "" {
		c.Space, c.Worktree = w.Current.Space, w.Current.Worktree
		return Result{Call: c, Problem: problem}, true
	}
	task := Span{Start: at, End: end, Kind: SpanTask}
	if w.Commit != (Place{}) {
		w.Current = w.Commit
	}
	if where == nil {
		c.Space, c.Worktree = w.Current.Space, w.Current.Worktree
		return Result{Call: c, Spans: []Span{task}}, true
	}
	place, typed := x.commitWhere(w, c, where[0], where[1])
	place.Spans = append(typed, task)
	return place, true
}

func (x *words) pastAsides(i int) int {
	at := i
	for commitAsides[x.word(at)] || x.word(at) == "for" && x.word(at+1) == "me" {
		at++
	}
	if at > i {
		if _, led := x.ledAt(at); led || commitPlaces[x.word(at)] {
			return at
		}
	}
	return i
}

func (x *words) placedBefore(i int) []int {
	if fromPlaces[x.word(i)] {
		i++
	}
	ends := x.nameEnds(i)
	for _, to := range slices.Backward(ends) {
		if _, led := x.ledAt(to); led && x.word(to) != ":" && !dashes[x.word(to)] {
			return []int{i, to}
		}
	}
	return nil
}

func (x *words) leadAfter(i int) bool {
	for at := i; at < min(len(x.toks), i+5) && x.word(at) != "" && x.word(at) != ":"; at++ {
		if !messageLeads[x.word(at)] {
			continue
		}
		if from, led := x.clearStart(at); led && from < len(x.toks) {
			return true
		}
	}
	return false
}

func (x *words) placeAfter(at int) bool {
	i := slices.IndexFunc(x.at, func(tok []int) bool { return tok[0] >= at })
	return i > 0 && placeLeads[x.word(i)] && slices.Contains(x.nameEnds(i+1), len(x.toks))
}

func (x *words) commitObject(i int) int {
	at := i
	if messageLeads[x.word(i)] {
		if to := x.commitObject(i + 1); to > i+1 {
			if _, led := x.messageStart(to); led {
				return to
			}
		}
		return i
	}
	for commitArticles[x.word(at)] && (commitArticles[x.word(at+1)] || commitObjects[x.word(at+1)]) {
		at++
	}
	if x.word(at) == "to" {
		if _, led := x.messageStart(at + 1); led || placeLeads[x.word(at+1)] {
			return at + 1
		}
	}
	if !commitObjects[x.word(at)] || x.word(at) == "work" && x.word(at+1) == "in" && x.word(at+2) == "progress" {
		return i
	}
	return at + 1
}

func (x *words) messageStart(i int) (from int, led bool) {
	if from, led = x.clearStart(i); led {
		return from, led
	}
	switch word := x.word(i); {
	case word == ",":
		return x.messageStart(i + 1)
	case word == "as" && !notCallings[x.word(i+1)],
		nearly(word, callings):
		return x.pastColon(i + 1), true
	case x.pastSaying(i) > i:
		return x.pastColon(x.pastSaying(i)), true
	case nearly(word, bareNouns) || shortNouns[word]:
		if next := x.word(i + 1); i+1 < len(x.toks) && next != ":" && (notMessages[next] || x.onlyAboutCommits(i+1)) {
			return i, false
		}
		return x.pastColon(x.pastSaying(i + 1)), true
	}
	return i, false
}

func (x *words) clearStart(i int) (from int, led bool) {
	switch word := x.word(i); {
	case word == "-m" || word == "-am" || word == "--message":
		return i + 1, true
	case word == "-a" || word == "--all":
		return x.clearStart(i + 1)
	case word == ":" || dashes[word]:
		return i + 1, true
	case word == ",":
		return x.clearStart(i + 1)
	case (nearly(word, messageNouns) || shortNouns[word]) && (x.word(i+1) == ":" || i+1 < len(x.toks) && x.quoted[i+1]):
		return x.pastColon(i + 1), true
	case polishNouns[word] != nil && nearly(x.word(i+1), polishNouns[word]):
		return x.pastColon(i + 2), true
	case word == "under" && x.word(i+1) == "the" && nearly(x.word(i+2), polishNouns[word]):
		return x.pastColon(i + 3), true
	case nearly(word, messageLeads):
		at := i + 1
		for nounFillers[x.word(at)] {
			at++
		}
		if last := unmarked.Replace(x.word(at)); at == len(x.toks)-1 && startsOne(last, messageNouns) || at == len(x.toks) {
			return len(x.toks), true
		}
		if !nearly(x.word(at), messageNouns) && !shortNouns[x.word(at)] {
			return i, false
		}
		return x.pastColon(x.pastSaying(at + 1)), true
	}
	return i, false
}

func startsOne(word string, list map[string]bool) bool {
	for w := range list {
		if word != "" && strings.HasPrefix(w, word) {
			return true
		}
	}
	return false
}

func (x *words) pastSaying(i int) int {
	switch {
	case x.word(i) == "saying":
		return i + 1
	case (x.word(i) == "that" || x.word(i) == "which") && (x.word(i+1) == "says" || x.word(i+1) == "reads"):
		return i + 2
	case x.word(i) == "as" && x.word(i+1) == "follows":
		return i + 2
	}
	return i
}

func (x *words) pastColon(i int) int {
	if x.word(i) == ":" || x.word(i) == "=" {
		return i + 1
	}
	return i
}

func (x *words) onlyAboutCommits(i int) bool {
	for ; i < len(x.toks); i++ {
		if !aboutCommits[x.word(i)] && !politeWords[x.word(i)] {
			return false
		}
	}
	return true
}

func (x *words) notMessage(i int) bool {
	word := x.word(i)
	return notMessages[word] || nearly(word, bareNouns) || shortNouns[word] || word == "a" && x.word(i+1) == "potem" || word == "," || strings.HasPrefix(word, "-") || x.onlyAboutCommits(i)
}

func (x *words) canName(from, to int) bool {
	if to <= from || to-from > 5 {
		return false
	}
	for i := from; i < to; i++ {
		if word := x.word(i); word == "" || strings.Contains(":,;!?", word) || asksFor[word] && !articles[word] {
			return false
		}
	}
	return true
}

func (x *words) ledAt(i int) (from int, led bool) {
	if from, led = x.messageStart(i); led {
		return from, led
	}
	if what := x.commitObject(i); what > i {
		return x.messageStart(what)
	}
	return i, false
}

func (x *words) nameEnds(i int) []int {
	for articles[x.word(i)] {
		i++
	}
	one := func(i int) (int, bool) {
		_, a := x.spaceAt(i)
		_, b := x.worktreeAt(i)
		if max(a, b) == 0 {
			return 0, false
		}
		to := i + max(a, b)
		for placeNouns[x.word(to)] || workNouns[x.word(to)] {
			to++
		}
		return to, true
	}
	to, ok := one(i)
	if !ok {
		return nil
	}
	ends := []int{to}
	next := to
	if placeLeads[x.word(next)] || x.word(next) == "/" {
		next++
	}
	for articles[x.word(next)] {
		next++
	}
	if second, ok := one(next); ok {
		ends = append(ends, second)
	}
	return ends
}

func (x *words) commitPlace(i int) (from, to int, led bool) {
	ends := x.nameEnds(i)
	for _, to := range slices.Backward(ends) {
		if from, led = x.ledAt(to); led {
			return from, to, true
		}
	}
	for to = i + 1; to < len(x.toks) && x.canName(i, to); to++ {
		if from, led = x.clearStart(to); led {
			return from, to, true
		}
	}
	if len(ends) > 0 {
		return ends[0], ends[0], false
	}
	for to = i + 1; to < len(x.toks) && x.canName(i, to); to++ {
		if from, led = x.ledAt(to); led {
			return from, to, true
		}
	}
	return 0, 0, false
}

func (x *words) commitWhere(w World, c Call, from, to int) (Result, []Span) {
	span := Span{Start: x.at[from][0], End: x.at[to-1][1], Kind: SpanWorktree}
	typed := x.s[span.Start:span.End]
	c.Worktree = typed
	if in := slices.IndexFunc(x.low[from:to], func(word string) bool { return placeLeads[word] }); in > 0 && from+in+1 < to {
		c.Worktree, c.Space = x.s[span.Start:x.at[from+in-1][1]], x.s[x.at[from+in+1][0]:span.End]
	} else if _, _, two := twoNames(w, typed); two || strings.Contains(typed, "/") {
		c.Worktree, c.Space = "", typed
	}
	if sp, _, whole := spacesSaid(w, typed, false); sp != "" && whole {
		span.Kind = SpanSpace
	}
	found, problem, candidates := place(w, x.s, c)
	return Result{Call: found, Problem: problem, Candidates: candidates}, []Span{span}
}

func unquoted(s string) string {
	r := []rune(s)
	return string(r[1 : len(r)-1])
}
