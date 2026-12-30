package localcmd

import (
	"regexp"
	"slices"
	"strings"
)

var (
	agentSetVerbs = map[string]string{
		"restart": SetRestart, "relaunch": SetRestart, "zrestartuj": SetRestart, "restartuj": SetRestart, "zrestartować": SetRestart, "restartować": SetRestart, "zrestartowac": SetRestart,
		"sleep": SetSleep, "suspend": SetSleep, "hibernate": SetSleep, "uśpij": SetSleep, "uspij": SetSleep, "uśpić": SetSleep, "uspic": SetSleep,
		"wake": SetWake, "waken": SetWake, "awaken": SetWake, "obudź": SetWake, "obudz": SetWake, "wybudź": SetWake, "wybudz": SetWake, "zbudź": SetWake, "obudzić": SetWake, "wybudzić": SetWake, "zbudzić": SetWake, "wybudzic": SetWake, "zbudzic": SetWake, "obudzic": SetWake,
		"interrupt": SetInterrupt, "przerwij": SetInterrupt, "przerwać": SetInterrupt, "przerwac": SetInterrupt,
	}
	againVerbs = set("uruchom uruchomić uruchomic odpal włącz wlacz")
	againWords = set("ponownie")
	putVerbs   = set("połóż poloz put send get poślij wyślij")

	agentSetStates = map[string]string{
		"idle": StateIdle, "inactive": StateIdle,
		"working": StateWorking, "busy": StateWorking, "running": StateWorking, "active": StateWorking,
		"waiting": StateWaiting, "blocked": StateWaiting,
		"done": StateDone, "finished": StateDone, "completed": StateDone,
		"asleep": StateAsleep, "sleeping": StateAsleep, "dormant": StateAsleep,
		"interrupted": StateInterrupted,
	}
	polishStates = [][2]string{{"bezczynn", StateIdle}, {"nieaktywn", StateIdle}, {"pracując", StateWorking}, {"pracujac", StateWorking},
		{"zajęt", StateWorking}, {"zajet", StateWorking}, {"czekając", StateWaiting}, {"czekajac", StateWaiting}, {"zablokowan", StateWaiting},
		{"skończon", StateDone}, {"skonczon", StateDone}, {"śpiąc", StateAsleep}, {"spiac", StateAsleep}, {"uśpion", StateAsleep}, {"uspion", StateAsleep}, {"uśpien", StateAsleep}, {"uspien", StateAsleep},
		{"przerwan", StateInterrupted}}

	clauseStates = map[string]string{
		"wait": StateWaiting, "czekają": StateWaiting, "czekaja": StateWaiting, "sleep": StateAsleep, "śpią": StateAsleep, "spia": StateAsleep,
		"zasnęli": StateAsleep, "zasneli": StateAsleep, "zasnęły": StateAsleep, "zasnely": StateAsleep, "work": StateWorking, "pracują": StateWorking, "pracuja": StateWorking,
		"skończyli": StateDone, "skonczyli": StateDone, "skończyły": StateDone, "skonczyly": StateDone,
	}
	becomes = set(`just around sitting sit standing stand stoją stoja siedzą siedza aktualnie obecnie are is be been being have has got gotten get went gone go fell fallen became become were was had currently still now
		są sa zostali zostały zostaly byli były byly teraz`)
	been = set("were was had byli były byly")

	agentSetNouns  = set("agents session sessions agent agenty agenci agentów agentow agentami sesje sesji")
	everyone       = set("everyone everybody wszystkich")
	setAll         = set("każdego kazdego all every each everyone everybody wszystkie wszystkich")
	setSmall       = set("any just already właśnie wlasnie obecnie ciągle ciagle nadal wciąż wciaz już juz only tylko whichever whatever każdego kazdego all every each the my our those these up currently still now wszystkie wszystkich moje moich teraz")
	setCopulas     = set("that's that're that've who's who're who've which's which're which've których ktorych that which who są sa które ktore którzy ktorzy co")
	setPlaceWords  = set("in inside within across from of for on w we z ze dla")
	setPlaceEnds   = set("that which who to please now up")
	setEverywhere  = set("everywhere wszędzie wszedzie")
	allSpaceWords  = set("all every each wszystkich każdej kazdej")
	spaceNouns     = set("space spaces project projects repo repos repository repositories przestrzeni przestrzeniach projekcie projektach")
	setHere        = set("this current tej tym bieżącej biezacej")
	waitsFor       = set("me my an a input answer answers reply replies response mnie moją moja odpowiedź odpowiedz")
	waitsTo        = set("answer reply respond")
	noSpaces       = set("new nowy ask tell prompt task todo note message fix feat chore docs test refactor claude codex opencode worktree branch agent shell terminal")
	neverInSpaces  = set("and or then but except unless if when after before without not no than with i oraz lub albo ale oprócz oprocz poza bez jeśli jesli gdy")
	agentSetEnders = set("please pls plz thanks thx now proszę prosze dzięki dzieki teraz . !")
)

var (
	takes        = set("take find get pick weź wez znajdź znajdz")
	beforeVerb   = set(": , ; - – — and then please just now you can could would proszę prosze możesz mozesz")
	themWords    = set("them 'em em ich je")
	englishVerbs = set("restart relaunch sleep suspend hibernate wake waken awaken interrupt put send get")
	otherWords   = set(`sleep sweeping bleeping steeping writing wanting baiting wording worming ruining locked clocked flocked blocker
		competed completes finishes finisher buys ide interrupts`)
	lingers  = set("stuck left stay stays remain sitting standing")
	momentRe = regexp.MustCompile(`^(?:right now|at the moment|at this moment|w tej chwili|w tym momencie)(?: |$)|^right$`)

	statePhrases = []struct {
		state string
		re    *regexp.Regexp
	}{
		{StateWaiting, phraseRe(`ask(?:ing|ed|s)?(?: me)? (?:something|(?:a |some )?questions?)`)},
		{StateWaiting, phraseRe(`ask(?:ing|ed|s)?(?: me)? for (?:my |an? |some )?(?:input|answers?|reply|help|decision|approval|permission)`)},
		{StateWaiting, phraseRe(`(?:need|want|requir)(?:s|e|es|ing|ed)? (?:my|an?|some) (?:answers?|reply|response|input|attention|decision|help|approval)(?: from me)?`)},
		{StateWaiting, phraseRe(`(?:need|want)(?:s|ing)? (?:something from )?me`)},
		{StateWaiting, phraseRe(`(?:have|has|with|got)(?: got)? (?:a |some )?questions?(?: (?:for|to) me)?`)},
		{StateWaiting, phraseRe(`(?:mnie )?o cos (?:mnie )?(?:pytaja|zapytal[iy]|spytal[iy])`)},
		{StateWaiting, phraseRe(`(?:mnie )?(?:pytaja|zapytal[iy]|spytal[iy]|pytajacych)(?: mnie)?(?: o cos)?`)},
		{StateWaiting, phraseRe(`maja (?:do mnie )?(?:jakies )?pytani[ea](?: do mnie)?`)},
		{StateWaiting, phraseRe(`zadal[iy](?: mi)? pytani[ea]`)},
		{StateWaiting, phraseRe(`(?:potrzebuja|wymagaja) (?:mojej )?(?:odpowiedzi|decyzji|uwagi|pomocy)`)},
		{StateWaiting, phraseRe(`czekaja(?: ,)? az (?:im )?(?:odpowiem|odpisze)(?: im)?`)},
		{StateIdle, phraseRe(`(?:doing|do) (?:absolutely )?nothing(?: at all)?`)},
		{StateIdle, phraseRe(`(?:not|aren't|don't|isn't) (?:doing|do) anything(?: at all)?`)},
		{StateIdle, phraseRe(`(?:have|has|with|got)(?: got)? nothing to do`)},
		{StateIdle, phraseRe(`idling`)},
		{StateIdle, phraseRe(`nic (?:teraz )?nie robi(?:a|acych)`)},
		{StateIdle, phraseRe(`nie robia (?:teraz )?nic(?:zego)?`)},
		{StateIdle, phraseRe(`nie maja nic do roboty`)},
		{StateIdle, phraseRe(`(?:sie (?:teraz )?nudza|nudza sie)`)},
		{StateWorking, phraseRe(`(?:doing something|at work|in the middle of (?:something|a turn)|cos (?:teraz )?robia|w trakcie pracy)`)},
		{StateDone, phraseRe(`(?:finished|done|completed)(?: with)? (?:their|the|its) (?:work|tasks?|turns?|jobs?)`)},
		{StateDone, phraseRe(`skonczyl[iy] (?:juz )?(?:swoja |swoje )?(?:prace|zadani[ea])`)},
		{StateAsleep, phraseRe(`(?:poszl[iy] spac|usnel[iy]|uspil[ae]m|i(?:'ve| have)? put to sleep)`)},
		{StateInterrupted, phraseRe(`(?:i(?:'ve| have)? interrupted|przerwal[ae]m)`)},
	}
)

func phraseRe(s string) *regexp.Regexp { return regexp.MustCompile(`^(?:` + s + `)(?: |$)`) }

func readAgentSet(sentence string) (Set, bool) {
	s, _, ok := agentSetRead(sentence)
	return s, ok
}

func SetSpans(sentence string) []Span {
	_, spans, _ := agentSetRead(sentence)
	return spans
}

func agentSetRead(sentence string) (Set, []Span, bool) {
	x := cutWords(World{}, sentence)
	if slices.Contains(x.quoted, true) {
		return Set{}, nil, false
	}
	for i, w := range x.low {
		x.low[i] = strings.ReplaceAll(w, "\u2019", "'")
	}
	from, to := 0, len(x.low)
	if x.asksAboutOwn() {
		return Set{}, nil, false
	}
	question := to > 0 && x.low[to-1] == "?"
	if question {
		to--
	}
	for to > 0 && agentSetEnders[x.low[to-1]] {
		to--
	}
	asked := false
	for from < to && (hostOpeners[x.low[from]] || czyYou[x.low[from]] || x.low[from] == "czy") {
		asked = asked || asksOne[x.low[from]] || czyYou[x.low[from]]
		from++
	}
	if question && !asked {
		return Set{}, nil, false
	}
	r, s, ok := readAgentSetWords(x.low[from:to])
	if !ok {
		return Set{}, nil, false
	}
	var spans []Span
	for _, m := range r.marks {
		spans = append(spans, x.span(from+m.from, from+m.to, m.kind))
	}
	return s, spans, true
}

func readAgentSetWords(low []string) (*agentSetWords, Set, bool) {
	for verb, w := range low {
		if agentSetVerbOf(w) == "" {
			continue
		}
		r := &agentSetWords{low: low}
		if !r.read(verb) {
			continue
		}
		if s, ok := r.set(); ok {
			return r, s, true
		}
	}
	return nil, Set{}, false
}

type agentSetWords struct {
	low                []string
	s                  Set
	agents, plural     bool
	all, placed, toBed bool
	ones               bool
	people             bool
	put, again, redo   bool
	marks              []setMark
}

type setMark struct {
	from, to int
	kind     string
}

func (r *agentSetWords) mark(from, to int, kind string) {
	r.marks = append(r.marks, setMark{from, to, kind})
}

func (r *agentSetWords) word(i int) string {
	if i < 0 || i >= len(r.low) {
		return ""
	}
	return r.low[i]
}

func (r *agentSetWords) read(verb int) bool {
	w := r.low[verb]
	r.put, r.again, r.s.Verb = putVerbs[w], againVerbs[w], agentSetVerbOf(w)
	if r.word(verb-1) == "ponownie" && r.again {
		r.redo = true
		verb--
	}
	end := verb
	for end > 0 && beforeVerb[r.low[end-1]] {
		end--
	}
	if end == 0 {
		return verb == 0 && r.parts(verb+1, len(r.low))
	}
	start := 0
	if takes[r.low[0]] {
		start = 1
	}
	colon := slices.Index(r.low[:verb], ":")
	switch {
	case setPlaceWords[r.low[0]] || setEverywhere[r.low[0]]:
		to, ok := r.place(0, end)
		if !ok {
			return false
		}
		start = to
	case colon > 0 && !slices.ContainsFunc(r.low[:colon], r.isNoSpace):
		if to, ok := r.place(0, colon); !ok || to != colon {
			return false
		}
		start = colon
	}
	rest := verb + 1
	if r.redo {
		rest++
	}
	if start == end || start == colon && colon+1 >= end {
		return r.parts(rest, len(r.low))
	}
	return r.parts(start, end) && r.them(rest, end < verb)
}

func (r *agentSetWords) isNoSpace(w string) bool {
	return noSpaces[w] || nearly(w, commitVerbs) || agentSetNouns[w] || nearly(w, agentSetNouns) || typedStateOf(w) != ""
}

func (r *agentSetWords) them(i int, parted bool) bool {
	verb := r.low[i-1]
	said := false
	for ; i < len(r.low); i++ {
		switch w := r.low[i]; {
		case themWords[w] && !said, w == "it" && !said && slices.ContainsFunc(r.low[:i], func(w string) bool { return w == "any" || w == "each" || w == "every" }):
			said = true
		case w == "all", w == "up" && r.s.Verb == SetWake, setSmall[w] && !setAll[w] && said:
		case w == "to" && (r.word(i+1) == "sleep" || r.word(i+1) == "bed") && r.put:
			r.toBed = true
			i++
		case againWords[w] && r.again:
			r.redo = true
		default:
			return false
		}
	}
	return said || parted || !englishVerbs[verb]
}

func (r *agentSetWords) parts(from, end int) bool {
	for i := from; i < end; {
		w := r.low[i]
		if st, to := r.phrase(i); st != "" {
			if !r.setState(st, i, to) {
				return false
			}
			i = to
			continue
		}
		if to := r.moment(i); to > 0 {
			i = to
			continue
		}
		switch {
		case (w == ":" || w == ",") && r.placed && i+1 < end:
			i++
		case (w == "are" || w == "is") && r.agents && (slices.Contains(r.low[from:i], "whichever") || slices.Contains(r.low[from:i], "whatever")):
			i++
		case againWords[w] && r.again && !r.redo:
			r.redo = true
			i++
		case lingers[w] && r.agents && r.stateNext(i+1):
			i++
		case (w == "in" || w == "with") && r.inState(i) > 0:
			to := r.inState(i)
			if !r.setState(typedStateOf(r.word(to-2)), to-2, to-1) {
				return false
			}
			i = to
		case w == "ones" && !r.agents:
			r.agents, r.plural, r.ones = true, true, true
			i++
		case w == "whoever" && !r.agents && r.word(i+1) == "is":
			r.agents, r.plural, r.ones = true, true, true
			i += 2
		case (w == "tych" || w == "those" || everyone[w]) && !r.agents && (setCopulas[r.word(i+1)] || r.word(i+1) == "," && setCopulas[r.word(i+2)]):
			r.agents, r.plural = true, true
			r.ones = w == "tych" || w == "those"
			r.all = r.all || setAll[w]
			i++
		case w == "," && r.agents && (setCopulas[r.word(i+1)] || setPlaceWords[r.word(i+1)]):
			i++
		case w == "to" && (r.word(i+1) == "sleep" || r.word(i+1) == "bed") && r.put:
			r.toBed = true
			i += 2
		case w == "spać" || w == "spac":
			r.toBed = true
			i++
		case agentSetNouns[w] || everyone[w] && i == end-1 || everyone[w] && setPlaceWords[r.word(i+1)] || nearly(w, agentSetNouns) && !r.agents:
			if r.agents {
				return false
			}
			r.agents, r.plural = true, r.plural || !oneAgent(w)
			r.all = r.all || setAll[w]
			i++
		case typedStateOf(w) != "":
			st := typedStateOf(w)
			if !r.setState(st, i, i+1) {
				return false
			}
			r.people = r.people || strings.HasSuffix(w, "ych")
			i++
			if st == StateWaiting {
				i = r.waitedFor(i)
			}
		case w == "of" && !r.agents:
			i++
		case setCopulas[w] && r.agents:
			to, ok := r.clause(i + 1)
			if !ok {
				return false
			}
			i = to
		case setSmall[w]:
			r.all = r.all || setAll[w]
			i++
		case setPlaceWords[w] || setEverywhere[w] || w == "here" || w == "tu" || w == "tutaj":
			to, ok := r.place(i, end)
			if !ok {
				return false
			}
			i = to
		case strings.HasSuffix(w, "'s"):
			if r.agents || r.placed {
				return false
			}
			r.placed, r.s.Space = true, unPossessive(w)
			r.mark(i, i+1, SpanSpace)
			i++
		default:
			return false
		}
	}
	return true
}

func (r *agentSetWords) setState(st string, from, to int) bool {
	if r.s.State != "" && r.s.State != st {
		return false
	}
	r.s.State = st
	r.mark(from, to, SpanPick)
	return true
}

func (r *agentSetWords) phrase(i int) (state string, to int) {
	rest := unmarked.Replace(strings.Join(r.low[i:], " "))
	for _, p := range statePhrases {
		if said := p.re.FindString(rest); said != "" {
			return p.state, i + strings.Count(strings.TrimSpace(said), " ") + 1
		}
	}
	return "", 0
}

func (r *agentSetWords) stateNext(i int) bool {
	st, _ := r.phrase(i)
	return st != "" || typedStateOf(r.word(i)) != "" || r.word(i) == "in" && r.inState(i) > 0
}

func (r *agentSetWords) inState(i int) (to int) {
	for i++; articles[r.word(i)]; {
		i++
	}
	if w := r.word(i + 1); (w == "state" || w == "status") && typedStateOf(r.word(i)) != "" {
		return i + 2
	}
	return 0
}

func (r *agentSetWords) moment(i int) (to int) {
	said := momentRe.FindString(strings.Join(r.low[i:], " "))
	if said == "" {
		return 0
	}
	return i + strings.Count(strings.TrimSpace(said), " ") + 1
}

func oneAgent(w string) bool {
	return w == "agent" || w == "session" || w == "agenta" || !agentSetNouns[w] && !everyone[w] && slips(w, "agent") == 1 && !strings.HasSuffix(w, "s")
}

func (r *agentSetWords) waitedFor(i int) (to int) {
	if w := r.word(i); w != "for" && w != "on" && w != "na" || !waitsFor[r.word(i+1)] {
		return i
	}
	for i++; waitsFor[r.word(i)]; {
		i++
	}
	if r.word(i) == "to" && waitsTo[r.word(i+1)] || r.word(i) == "from" && r.word(i+1) == "me" {
		i += 2
	}
	return i
}

func (r *agentSetWords) clause(i int) (to int, ok bool) {
	past := false
	for becomes[r.word(i)] || lingers[r.word(i)] && r.stateNext(i+1) {
		if said, _ := r.phrase(i); said != "" {
			break
		}
		past = past || been[r.word(i)]
		i++
	}
	w, end := r.word(i), i+1
	st := clauseStates[w]
	said, after := r.phrase(i)
	switch before := r.waitedFor(i); {
	case said != "" && !(past && said == StateWorking):
		st, end = said, after
	case before > i:
		if w = r.word(before); clauseStates[w] != StateWaiting && typedStateOf(w) != StateWaiting {
			return 0, false
		}
		st, i, end = StateWaiting, before, before+1
	case w == "to" && r.word(i+1) == "sleep" && (r.word(i-1) == "went" || r.word(i-1) == "gone"):
		st, end = StateAsleep, i+2
	case past && (said == StateWorking || typedStateOf(w) == StateWorking):
		return 0, false
	case st == "":
		return i, true
	}
	if !r.setState(st, i, end) {
		return 0, false
	}
	if st == StateWaiting {
		end = r.waitedFor(end)
	}
	return end, true
}

func agentSetVerbOf(w string) string {
	if putVerbs[w] {
		return SetSleep
	}
	if againVerbs[w] {
		return SetRestart
	}
	if v := agentSetVerbs[w]; v != "" {
		return v
	}
	return slipOf(w, agentSetVerbs)
}

func slipOf(w string, list map[string]string) string {
	if otherWords[w] {
		return ""
	}
	w = unmarked.Replace(w)
	found := ""
	for word, means := range list {
		if word = unmarked.Replace(word); slips(w, word) != 1 || w == word+"s" || len(word) < 6 && !sameLetters(w, word) {
			continue
		}
		if found != "" && found != means {
			return ""
		}
		found = means
	}
	return found
}

func sameLetters(a, b string) bool {
	letters := func(s string) string {
		l := []rune(s)
		slices.Sort(l)
		return string(slices.Compact(l))
	}
	return letters(a) == letters(b)
}

func typedStateOf(w string) string {
	if st := agentStateOf(w); st != "" {
		return st
	}
	if st := slipOf(w, agentSetStates); st != "" {
		return st
	}
	return slipOf(w, polishStateForms)
}

var polishStateForms = func() map[string]string {
	forms := map[string]string{}
	for _, p := range polishStates {
		for _, ending := range []string{"ych", "i", "e", "a", "y"} {
			if form := p[0] + ending; len([]rune(form)) >= 8 {
				forms[form] = p[1]
			}
		}
	}
	return forms
}()

func (r *agentSetWords) place(i, end int) (to int, ok bool) {
	if r.placed {
		return 0, false
	}
	r.placed = true
	if setEverywhere[r.word(i)] {
		r.s.Everywhere = true
		return i + 1, true
	}
	if setPlaceWords[r.word(i)] {
		i++
	}
	if hereWords[r.word(i)] {
		return i + 1, true
	}
	if allSpaceWords[r.word(i)] {
		for i++; articles[r.word(i)] || r.word(i) == "my"; {
			i++
		}
		if !spaceNouns[r.word(i)] {
			return 0, false
		}
		r.s.Everywhere = true
		return i + 1, true
	}
	if setHere[r.word(i)] && spaceNouns[r.word(i+1)] {
		return i + 2, true
	}
	for articles[r.word(i)] {
		i++
	}
	from := i
	for i < end && !setPlaceEnds[r.word(i)] {
		w := r.word(i)
		if i > from && (setCopulas[w] || w == "," || w == ":") {
			break
		}
		if st, _ := r.phrase(i); i > from && (st != "" || r.moment(i) > 0 || agentStateOf(w) == StateWaiting && r.waitedFor(i+1) > i+1) {
			break
		}
		if neverInSpaces[w] || strings.Trim(w, "0123456789") == "" || strings.Contains(",:;?!", w) {
			return 0, false
		}
		i++
	}
	name := r.low[from:i]
	for len(name) > 1 && spaceNouns[name[len(name)-1]] {
		name = name[:len(name)-1]
	}
	if len(name) == 0 || len(name) > 4 || agentSetNouns[name[len(name)-1]] {
		return 0, false
	}
	r.s.Space = strings.Join(name, " ")
	r.mark(from, from+len(name), SpanSpace)
	return i, true
}

func (r *agentSetWords) set() (Set, bool) {
	r.agents = r.agents || r.people
	s := r.s
	s.Thing = SetAgents
	switch {
	case r.again && !r.redo:
		return Set{}, false
	case !r.agents || r.put != r.toBed && s.Verb == SetSleep:
		return Set{}, false
	case s.State != "":
	case !r.plural || r.ones:
		return Set{}, false
	case s.Verb == SetWake:
		s.State = StateAsleep
	case s.Verb == SetRestart && !r.all && s.Space == "" && !s.Everywhere:
		return Set{}, false
	}
	return s, true
}

func agentStateOf(w string) string {
	if st := agentSetStates[w]; st != "" {
		return st
	}
	for _, p := range polishStates {
		if rest, ok := strings.CutPrefix(w, p[0]); ok && (adjectiveEndings[rest] || rest == "ych") {
			return p[1]
		}
	}
	return ""
}

func asksOfAgents(s string) bool {
	x := cutWords(World{}, s)
	for i, w := range x.low {
		if hostOpeners[w] || refusals[w] || questionWords[w] || czyYou[w] {
			continue
		}
		v := agentSetVerbs[w]
		if v == "" {
			v = slipOf(w, agentSetVerbs)
		}
		return v != "" || againVerbs[w] && (againWords[x.word(i+1)] || againWords[x.word(len(x.toks)-1)]) || putVerbs[w] && x.toSleep(i+1)
	}
	return false
}

func (x *words) toSleep(i int) bool {
	for ; i+1 < len(x.toks); i++ {
		if x.word(i) != "to" || x.word(i+1) != "sleep" {
			continue
		}
		next := x.word(i + 2)
		return next == "" || agentSetEnders[next] || hostClosers[next] || setPlaceWords[next] || hereWords[next]
	}
	return false
}

var refusals = set("don't dont don\u2019t do not never nie stop")
