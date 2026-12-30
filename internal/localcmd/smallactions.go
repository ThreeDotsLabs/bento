package localcmd

import (
	"slices"
	"strconv"
	"strings"
)

const (
	muteIsForAll  = "bento mutes all notifications, not one space"
	budgetPercent = "a budget is a percent of the week, 1 to 100"
)

var (
	muteVerbs   = set("mute silence snooze wycisz wyciszyć wyciszyc")
	pauseVerbs  = set("pause disable stop hide wyłącz wylacz wstrzymaj zatrzymaj")
	showVerbs   = set("show send give want showing sending pokazuj wysyłaj wysylaj chcę chce")
	meWords     = set("me mnie mi")
	noneWords   = set("no zero without bez żadnych zadnych")
	unmuteVerbs = set("unmute odcisz odciszyć odciszyc")
	turnVerbs   = set("turn switch")
	keepVerbs   = set("keep leave zostaw trzymaj")
	mutedWords  = set("muted silent silenced quiet off paused wyciszone wyłączone wylaczone")
	backVerbs   = set("włącz wlacz włączyć wlaczyc bring")
	backWords   = set("back ponownie znowu znów znow")
	restores    = set("restore przywróć przywroc przywrócić przywrocic")
	unmutes     = set("wyłącz wylacz cofnij zakończ zakoncz")
	mutings     = set("wyciszenie wyciszanie")
	bellNouns   = set("notifications notification alerts powiadomienia powiadomien notyfikacje notyfikacji")
	bellVerbs   = set("notify powiadamiaj")
	muteFill    = set("all the my any more every everything bento bento's wszystkie wszystko moje mi now desktop , :")
	nextWords   = set("next najbliższe najblizsze najbliższą najblizsza najbliższy najblizszy następne nastepne następną nastepna kolejne kolejną kolejna")
	untilWords  = set("until till til do")
	tomorrows   = set("tomorrow jutra")
	forevers    = set("forever indefinitely")
	asLongAs    = set("dopóki dopoki póki poki aż az")
	backFill    = set("i i'll it them they the notifications turn turned switch switched back again myself ja sam sama ich je nie znowu znów znow ponownie z powrotem powiadomienia powiadomień powiadomien")
	backOn      = set("on unmute unmuted włączę wlacze odciszę odcisze")

	budgetNouns = set("budget budzet budzetu")
	budgetVerbs = set("bump drop boost cut set change raise lower increase decrease reduce make give put adjust update ustaw zmień zmien daj ustawić ustawic zmienić zmienic podnieś podnies zwiększ zwieksz zmniejsz obniż obniz")
	limitVerbs  = set("limit cap restrict ogranicz ograniczyć ograniczyc")
	holdVerbs   = set("keep hold trzymaj")
	letVerbs    = set("let allow niech pozwól pozwol pozwalaj")
	budgetFill  = set("a an the to at of for : = weekly tygodniowy na do")
	atMost      = set("at up to only under below within of a co tylko do poniżej ponizej")
	mostWords   = set("most max maximum najwyżej najwyzej maksymalnie maksimum")
	noWords     = set("no not never can't cannot nie")
	moreThan    = [][2]string{{"more", "than"}, {"over", ""}, {"above", ""}, {"więcej", "niż"}, {"wiecej", "niz"}, {"ponad", ""}}
	mayWords    = set("should ma can may can't cannot może moze")
	useVerbs    = set("używać uzywac have use spend burn consume zużyć zuzyc zużyje zuzyje zużywać zuzywac zużywa zuzywa wykorzystać wykorzystac użyć uzyc")
	capNouns    = set("limit cap quota allowance limitu")
	useNouns    = set("cap usage use limit limits quota allowance zużycia zuzycia zużycie zuzycie użycia uzycia limitu wykorzystania")
	ofWhich     = set("of from per a the my our your its this each every z ze na")
	insides     = set("in inside within at w we")
	moneyWords  = set("usd dollar dollars buck bucks eur euro euros gbp pounds pln zł zl złotych zlotych")
	percents    = set("% percent procent pct")

	renameVerbs = set("rename przemianuj przemianować przemianowac")
	callVerbs   = set("call name nazwij nazwać nazwac")
	giveVerbs   = set("give nadaj daj nadać nadac")
	newWords    = set("a the new nową nowa")
	ofNames     = set("name nazwę nazwe")
	nameJoins   = set("to as : na into -> => jako")
	tabNouns    = set(`tab terminal shell zakładki zakladki zakładkę zakladke zakładce zakladce karty kartę karte karta karcie
		taba tabu tabowi terminala terminalowi`)
	pointers = set("it that those these them")
	inView   = set(`this current active my the tej tę te tą ta tego ten temu bieżącej biezacej bieżącą biezaca bieżącego biezacego
		aktualną aktualna aktualnej aktualnego obecną obecna obecnej obecnego`)

	forwardVerbs = set("forward fwd przekieruj przekierować przekierowac port-forward forwarduj sforwarduj zforwarduj forwardować forwardowac")
	portNouns    = set("port portu portem")
	reachVerbs   = set("get reach mieć miec make expose open bring let tunnel publish map share spraw udostępnij udostepnij udostępnić udostepnic wystaw otwórz otworz zrób zrob")
	wants        = set("like want need chcę chce potrzebuję potrzebuje")
	reachFill    = set("reachable available accessible visible open be dostępny dostepny widoczny osiągalny osiagalny")
	soThat       = set("it so that sure tak , żeby zeby aby by")
	isReach      = set("is był byl jest będzie bedzie")
	forwardMakes = set("make do create add set up start zrób zrob ustaw dodaj włącz wlacz a an the port new")
	myWords      = set("my this mój moj moim mojego mojego ten tym tego")
	localWords   = set("locally lokalnie")
	myMacs       = set("komputer komputerze komputera kompie laptopie laptopa maku maca macu macbooku macbooka")
	sandboxNouns = set("docker sandbox container")

	minuteWords = set("m min mins minute minutes minut minuty minutę minute")
	hourWords   = set("h hr hrs hour hours godz godzina godzinę godzine godziny godzin")
	dayWords    = set("d day days dzień dzien dni")
	moreNumbers = map[string]int{"seven": 7, "eight": 8, "nine": 9, "eleven": 11, "twelve": 12, "hundred": 100, "sto": 100, "stu": 100,
		"jeden": 1, "dwa": 2, "czterech": 4, "szesc": 6, "szesciu": 6, "siedem": 7, "siedmiu": 7, "osiem": 8, "osmiu": 8, "dziewiec": 9, "dziewieciu": 9,
		"dziesieciu": 10, "dwanascie": 12, "dwunastu": 12, "pietnastu": 15, "dwudziestu": 20, "trzydziestu": 30,
		"fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90, "czterdziesci": 40, "czterdziestu": 40, "piecdziesiat": 50, "piecdziesieciu": 50,
		"szescdziesiat": 60, "szescdziesieciu": 60, "siedemdziesiat": 70, "siedemdziesieciu": 70, "osiemdziesiat": 80, "osiemdziesieciu": 80,
		"dziewiecdziesiat": 90, "dziewiecdziesieciu": 90}
)

type smallWords struct {
	hostWords
	res   Result
	place hostPlace
	said  bool
}

func readSmallAction(w World, s string) (Result, bool) {
	x := cutWords(w, s)
	if len(x.toks) == 0 {
		return Result{}, false
	}
	if _, _, ok := nameAlone(w, s, true); ok {
		return Result{}, false
	}
	h := smallWords{hostWords: hostWords{words: x, to: len(x.toks)}}
	for h.to > 1 && hostClosers[x.word(h.to-1)] {
		h.to--
	}
	for h.from < h.to-1 && hostOpeners[x.word(h.from)] {
		h.from++
	}
	if x.word(h.from) == "czy" && czyYou[x.word(h.from+1)] || czyYou[x.word(h.from)] {
		for h.from++; h.from < h.to-1 && (hostOpeners[x.word(h.from)] || czyYou[x.word(h.from)]); {
			h.from++
		}
	}
	if h.asksIfWorked() || x.asksAboutOwn() {
		return Result{}, false
	}
	for _, read := range []func(smallWords) (Result, bool){smallWords.mute, smallWords.unmute, smallWords.budget, smallWords.rename, smallWords.port} {
		if res, ok := read(h); ok {
			sortSpans(&res)
			return res, true
		}
	}
	return Result{}, false
}

func asksForSmallAction(w World, s string) (asked, first bool) {
	x := cutWords(w, s)
	at := 0
	for hostOpeners[x.word(at)] || refusals[x.word(at)] || questionWords[x.word(at)] {
		at++
	}
	if x.asksAboutOwn() {
		for i := at; i < at+8; i++ {
			if word := x.word(i); muteVerbs[word] || unmuteVerbs[word] || renameVerbs[word] || isForward(word) {
				at = i
				break
			}
		}
	}
	word := x.word(at)
	bells := false
	for i := at + 1; i < at+4; i++ {
		bells = bells || isBell(x.word(i))
	}
	switch {
	case muteVerbs[word], unmuteVerbs[word], renameVerbs[word], isForward(word), isBudget(word), giveVerbs[word] && x.newName(at+1),
		bells && (pauseVerbs[word] || keepVerbs[word] || backVerbs[word] || restores[word] || noneWords[word] || turnVerbs[word]):
		return true, true
	}
	if _, body, _ := x.taskStart(x.phrases()); body > 0 {
		return false, false
	}
	h := smallWords{hostWords: hostWords{words: x, to: len(x.toks)}}
	budget, week, made, forward, port, mine := false, false, false, false, false, false
	for i := range x.toks {
		word := x.word(i)
		budget = budget || isBudget(word)
		made = made || agentNouns[word] || workNouns[word]
		forward = forward || i < at+6 && isForward(word)
		port = port || portNouns[word]
		if _, to, sign := h.share(i); to > 0 && sign && h.ofTheWeek(to) > 0 {
			week = true
		}
		_, my := h.toThisMac(i)
		mine = mine || my
	}
	if port && (forward && forwardMakes[word] || mine && (reachVerbs[word] || portNouns[word])) {
		return true, false
	}
	made = made && !(week && (budgetVerbs[word] || limitVerbs[word] || holdVerbs[word] || letVerbs[word]))
	return (budget || week) && !made, week && !made
}

func (x *words) newName(i int) bool {
	for end := i + 6; i < end; i++ {
		if (x.word(i) == "new" || x.word(i) == "nową" || x.word(i) == "nowa") && ofNames[x.word(i+1)] {
			return true
		}
	}
	return false
}

func isBell(word string) bool {
	if nearly(word, bellNouns) {
		return true
	}
	for bell := range bellNouns {
		if len(bell) > 10 && len(word) > 8 && slips(unmarked.Replace(word), bell) == 2 {
			return true
		}
	}
	return false
}

func asksToShow(word string) bool { return showVerbs[word] || bellVerbs[word] }

func isBudget(word string) bool { return nearly(word, budgetNouns) }

func isForward(word string) bool {
	return forwardVerbs[word] || len(word) > 5 && slips(word, "forward") == 1
}

func (x *words) numberSaid(i int) (n, to int) {
	one := func(word string) int {
		if word == "kilka" {
			return 0
		}
		if n := numberWords[word]; n > 0 {
			return n
		}
		return moreNumbers[unmarked.Replace(word)]
	}
	if tens, ones, cut := strings.Cut(x.word(i), "-"); cut && one(tens) >= 20 && one(tens) < 100 && one(ones) > 0 && one(ones) < 10 {
		return one(tens) + one(ones), i + 1
	}
	n = one(x.word(i))
	if n == 0 {
		return 0, 0
	}
	to = i + 1
	switch next := one(x.word(to)); {
	case n == 1 && next == 100:
		return 100, to + 1
	case n >= 20 && n < 100 && next > 0 && next < 10 && x.word(to) != "a" && x.word(to) != "an":
		return n + next, to + 1
	}
	return n, to
}

func (h *smallWords) pick(from, to int) {
	h.res.Spans = append(h.res.Spans, h.span(from, to, SpanPick))
}

func (h *smallWords) where(i int) (to int) {
	at := i
	if hostPlaces[h.word(at)] {
		at++
	}
	if h.said || at >= h.to {
		return 0
	}
	if hereWords[h.word(at)] {
		h.said = true
		return at + 1
	}
	if noun := unPossessive(h.word(at + 1)); inView[h.word(at)] && (h.word(at) != "the") {
		switch {
		case workNouns[noun] && noun != "branch":
			h.place = hostPlace{Place: h.w.Current, kind: SpanWorktree, from: at, to: at + 2}
		case placeNouns[noun]:
			h.place = hostPlace{Place: h.w.Current, kind: SpanSpace, from: at, to: at + 2}
		default:
			return 0
		}
		h.said = true
		return at + 2
	}
	for articles[h.word(at)] {
		at++
	}
	if placeNouns[h.word(at)] || h.word(at) == "worktree" {
		at++
	}
	ends := h.nameEnds(at)
	if len(ends) == 0 || slices.Max(ends) > h.to {
		return 0
	}
	to = slices.Max(ends)
	h.place, h.said = h.worktreeSaid(at, to), true
	return to
}

func (h *smallWords) unknownWhere(i int) (to int) {
	if h.said || !placeLeads[h.word(i)] || i+2 != h.to || !h.canName(i+1, i+2) {
		return 0
	}
	h.place, h.said = h.worktreeSaid(i+1, i+2), true
	return i + 2
}

func (h *smallWords) putPlace() {
	h.res.Call.Space, h.res.Call.Worktree = h.w.Current.Space, h.w.Current.Worktree
	if h.place.to > 0 {
		h.placed(&h.res, h.place)
		h.res.Call.Worktree = h.place.Worktree
	}
}

func (x *words) amount(i int) (n float64, to int) {
	word := x.word(i)
	switch {
	case word == "half" && (x.word(i+1) == "an" || x.word(i+1) == "a"):
		return 0.5, i + 2
	case word == "half", word == "pół", word == "pol":
		return 0.5, i + 1
	case word == "półtorej", word == "poltorej":
		return 1.5, i + 1
	}
	if n, to := x.numberSaid(i); to > 0 {
		return float64(n), to
	}
	if len(word) > 5 || strings.Trim(word, "0123456789.") != "" {
		return 0, 0
	}
	n, err := strconv.ParseFloat(word, 64)
	if err != nil {
		return 0, 0
	}
	return n, i + 1
}

func unitMinutes(word string) float64 {
	switch {
	case minuteWords[word]:
		return 1
	case hourWords[word]:
		return 60
	case dayWords[word]:
		return 24 * 60
	}
	return 0
}

func (x *words) length(i int) (minutes, to int) {
	total := 0.0
	add := func(n float64) { total += n }
	for {
		at := i
		if to > 0 && (x.word(at) == "and" || x.word(at) == "i") {
			at++
			if x.word(at) == "a" && x.word(at+1) == "half" && x.word(i-1) == "hour" {
				add(30)
				return int(total), at + 2
			}
		}
		if n, next := compactLength(x.word(at)); next {
			add(n)
			i, to = at+1, at+1
			continue
		}
		if n, next := x.amount(at); next > 0 && unitMinutes(x.word(next)) > 0 {
			add(n * unitMinutes(x.word(next)))
			i, to = next+1, next+1
			continue
		}
		if to == 0 && hourWords[x.word(at)] && len(x.word(at)) > 3 {
			return 60, at + 1
		}
		return int(total), to
	}
}

func compactLength(word string) (minutes float64, ok bool) {
	for word != "" {
		n := len(word) - len(strings.TrimLeft(word, "0123456789."))
		num, err := strconv.ParseFloat(word[:n], 64)
		if err != nil || n > 5 {
			return 0, false
		}
		word = word[n:]
		u := len(word) - len(strings.TrimLeft(word, "abcdefghijklmnopqrstuvwxyz"))
		unit := unitMinutes(word[:u])
		if unit == 0 {
			return 0, false
		}
		minutes, word, ok = minutes+num*unit, word[u:], true
	}
	return minutes, ok
}

const mostMinutes = 365 * 24 * 60

func (h smallWords) mute() (Result, bool) {
	c := &h.res.Call
	c.Action = Mute
	verb, bell, needsBell, needsOff, needsMuted := false, false, false, false, false
	for i := h.from; i < h.to; {
		word := h.word(i)
		if !verb {
			switch {
			case noneWords[word], refusals[word] && asksToShow(h.word(i+1)), word == "do" && h.word(i+1) == "not" && asksToShow(h.word(i+2)):
				for i++; h.word(i) == "not" || showVerbs[h.word(i)] || meWords[h.word(i)]; {
					i++
				}
				for muteFill[h.word(i)] {
					i++
				}
				if !isBell(h.word(i)) && !(bellVerbs[h.word(i)] && meWords[h.word(i+1)] && !noneWords[word]) {
					return Result{}, false
				}
				if bellVerbs[h.word(i)] {
					i++
				}
				verb, bell = true, true
				i++
				continue
			case muteVerbs[word]:
				verb = true
				i++
				continue
			case pauseVerbs[word], turnVerbs[word] && h.word(i+1) == "off":
				verb, needsBell = true, true
				i++
				if h.word(i) == "off" {
					i++
				}
				continue
			case keepVerbs[word], word == "stay":
				verb, needsMuted = true, true
				i++
				continue
			case isBell(word) && h.word(i+1) == "off":
				verb, bell = true, true
				i += 2
				continue
			case turnVerbs[word]:
				verb, needsBell, needsOff = true, true, true
				i++
				continue
			}
		}
		lead := i
		if word == "for" || word == "na" || word == "przez" {
			lead++
		}
		if h.word(lead) == "the" && nextWords[h.word(lead+1)] {
			lead++
		}
		if nextWords[h.word(lead)] {
			lead++
		}
		if minutes, to := h.length(lead); to > 0 && c.Minutes == 0 && c.Until == "" {
			if minutes < 1 || minutes > mostMinutes {
				return Result{}, false
			}
			c.Minutes = minutes
			h.pick(i, to)
			i = to
			continue
		}
		if until, to := h.until(i); to > 0 && c.Minutes == 0 && c.Until == "" {
			c.Until = until
			h.pick(i, to)
			i = to
			continue
		}
		if !verb && word != "," && word != ":" {
			return Result{}, false
		}
		if mutedWords[word] && needsMuted {
			needsMuted = false
			i++
			continue
		}
		if word == "off" && needsOff {
			needsOff = false
			i++
			continue
		}
		if isBell(word) {
			bell = true
			i++
			continue
		}
		if word == "for" && h.word(i+1) == "me" {
			i += 2
			continue
		}
		if muteFill[word] {
			i++
			continue
		}
		to := h.where(i)
		if to == 0 || h.place.to == 0 {
			return Result{}, false
		}
		i = to
	}
	if !verb || needsOff || needsMuted || needsBell && !bell {
		return Result{}, false
	}
	return h.ofOneSpace(c.Minutes > 0 || c.Until != "")
}

func (h smallWords) ofOneSpace(whole bool) (Result, bool) {
	if h.place.to == 0 {
		return h.res, whole
	}
	h.res.Call.Space = h.place.Space
	h.res.Spans = append(h.res.Spans, h.span(h.place.from, h.place.to, h.place.kind))
	h.res.Problem = muteIsForAll
	return h.res, true
}

func (h *smallWords) until(i int) (until string, to int) {
	switch {
	case forevers[h.word(i)]:
		return UntilTurnedBackOn, i + 1
	case h.word(i) == "for" && (forevers[h.word(i+1)] || h.word(i+1) == "good"):
		return UntilTurnedBackOn, i + 2
	case asLongAs[h.word(i)]:
		return h.backOn(i + 1)
	case h.word(i) == "do" && (h.word(i+1) == "momentu" || h.word(i+1) == "czasu") && asLongAs[h.word(i+2)]:
		return h.backOn(i + 3)
	case h.word(i) == "do" && h.word(i+1) == "odwołania", h.word(i) == "do" && h.word(i+1) == "odwolania":
		return UntilTurnedBackOn, i + 2
	case !untilWords[h.word(i)]:
		return "", 0
	case tomorrows[h.word(i+1)]:
		if h.word(i+2) == "morning" || h.word(i+2) == "rana" {
			return UntilTomorrow, i + 3
		}
		return UntilTomorrow, i + 2
	case h.word(i+1) == "further" && h.word(i+2) == "notice":
		return UntilTurnedBackOn, i + 3
	case h.word(i+1) == "i" && h.word(i+2) == "say" && (h.word(i+3) == "so" || h.word(i+3) == "otherwise"):
		return UntilTurnedBackOn, i + 4
	}
	return h.backOn(i + 1)
}

func (h *smallWords) backOn(i int) (until string, to int) {
	for ; i < h.to; i++ {
		word := h.word(i)
		if backOn[word] {
			to = i + 1
		} else if !backFill[word] {
			break
		}
	}
	if to == 0 {
		return "", 0
	}
	for t := to; t < h.to && (backFill[h.word(t)] || h.word(t) == "on"); t++ {
		if word := h.word(t); word != "powiadomienia" && word != "notifications" {
			to = t + 1
		}
	}
	return UntilTurnedBackOn, to
}

func (h smallWords) unmute() (Result, bool) {
	h.res.Call.Action = Unmute
	i, back, bell := h.from, true, true
	switch word := h.word(i); {
	case unmuteVerbs[word]:
		i++
	case turnVerbs[word]:
		i++
		back, bell = false, false
	case backVerbs[word]:
		i++
		back, bell = false, false
	case restores[word]:
		i++
		bell = false
	case unmutes[word] && mutings[h.word(i+1)]:
		i += 2
	default:
		return Result{}, false
	}
	for i < h.to {
		switch word := h.word(i); {
		case isBell(word):
			bell = true
		case muteFill[word]:
		case word == "back" && h.word(i+1) == "on", word == "on" && h.word(i+1) == "again":
			back = true
			i++
		case word == "z" && h.word(i+1) == "powrotem":
			back = true
			i++
		case backWords[word] && backVerbs[h.word(h.from)]:
			back = true
		default:
			to := h.where(i)
			if to == 0 || h.place.to == 0 {
				return Result{}, false
			}
			i = to
			continue
		}
		i++
	}
	if !back || !bell {
		return Result{}, false
	}
	return h.ofOneSpace(true)
}

func (h *smallWords) share(i int) (percent, to int, sign bool) {
	word := h.word(i)
	if n, to := h.numberSaid(i); to > 0 && percents[h.word(to)] {
		return n, to + 1, true
	}
	digits := strings.TrimLeft(word, "$€£-")
	money := digits != strings.TrimLeft(word, "-") || strings.TrimRight(digits, "$€£") != digits
	digits = strings.TrimRight(digits, "$€£")
	digits, sign = strings.CutSuffix(digits, "%")
	if digits == "" || len(digits) > 9 || strings.Trim(digits, "0123456789.") != "" || strings.Trim(digits, ".") == "" {
		return 0, 0, false
	}
	to = i + 1
	switch next := h.word(to); {
	case !sign && percents[next]:
		sign = true
		to++
	case moneyWords[next]:
		money = true
		to++
	}
	n, err := strconv.Atoi(digits)
	if money || err != nil || strings.HasPrefix(word, "-") || n < 1 || n > 100 {
		return 0, to, sign || money
	}
	return n, to, sign
}

func (h smallWords) budget() (Result, bool) {
	first := h.word(h.from)
	neverLet := refusals[first] && letVerbs[h.word(h.from+1)]
	if neverLet {
		h.from++
		first = h.word(h.from)
	}
	noun, amount, limits := false, false, limitVerbs[first]
	verb, let := budgetVerbs[first] || holdVerbs[first], letVerbs[first]
	week, may, use, bound, usage := false, false, false, false, false
	capped, owned, signed := false, false, false
	no, over := neverLet, false
	i := h.from
	if verb || limits || let {
		i++
	}
	for i < h.to {
		word := h.word(i)
		if percent, to, sign := h.share(i); to > 0 && !amount {
			if limits && !sign {
				return Result{}, false
			}
			amount, signed = true, sign
			h.res.Call.Percent = percent
			h.pick(i, to)
			i = to
			continue
		}
		if to := h.ofTheWeek(i); to > 0 && amount {
			week = true
			i = to
			continue
		}
		if to := h.where(i); to > 0 {
			owned = !insides[word]
			i = to
			continue
		}
		if to := h.moreThan(i); to > 0 && !amount {
			over = true
			i = to
			continue
		}
		switch {
		case isBudget(word) && !noun:
			noun = true
		case mayWords[word] && h.said && !may:
			may = true
			no = no || noWords[word]
		case useVerbs[word] && (may || let || first == "make") && !use:
			use = true
		case noWords[word]:
			no = true
		case isWeekly(word):
			week = true
		case useNouns[word]:
			usage, capped = true, capped || capNouns[word]
		case mostWords[word]:
			bound = bound || !amount
		case !budgetFill[word] && !atMost[word]:
			return Result{}, false
		}
		i++
	}
	if no != over {
		return Result{}, false
	}
	if !amount || limits && !h.said {
		return Result{}, false
	}
	limit := capped && verb && signed && h.place.to > 0 && owned
	if usage && !noun && !week && !limit {
		return Result{}, false
	}
	if asked := verb || let || bound || capped || use && may; !noun && !limits && !limit && (!asked || !week || !h.said) {
		return Result{}, false
	}
	h.res.Call.Action = SetBudget
	h.putPlace()
	if h.place.to == 0 || h.place.kind == SpanSpace {
		h.res.Call.Worktree = ""
	}
	if h.res.Call.Percent == 0 {
		h.res.Problem = budgetPercent
	}
	return h.res, true
}

func (h *smallWords) moreThan(i int) (to int) {
	for _, m := range moreThan {
		if h.word(i) != m[0] {
			continue
		}
		if m[1] == "" {
			return i + 1
		}
		if h.word(i+1) == m[1] {
			return i + 2
		}
	}
	return 0
}

func (h *smallWords) ofTheWeek(i int) (to int) {
	at := i
	if useNouns[h.word(at)] {
		at++
	}
	for end := at + 3; at < end && ofWhich[h.word(at)]; {
		at++
	}
	if useNouns[h.word(at)] && at > i && ofWhich[h.word(at+1)] {
		for at++; ofWhich[h.word(at)]; {
			at++
		}
	}
	if word := unPossessive(h.word(at)); word != "week" && word != "tygodnia" && word != "tydzień" && word != "tydzien" && !isWeekly(word) {
		return 0
	}
	at++
	if useNouns[h.word(at)] || isBudget(h.word(at)) {
		at++
	}
	return at
}

func isWeekly(word string) bool {
	rest, ok := strings.CutPrefix(word, "tygodniow")
	return word == "weekly" || ok && (adjectiveEndings[rest] || rest == "o")
}

func (h smallWords) rename() (Result, bool) {
	c := &h.res.Call
	c.Action = Rename
	i, of, bare := h.from, false, false
	joined, called := false, false
	word := h.word(i)
	switch {
	case renameVerbs[word], len(word) > 4 && slips(word, "rename") == 1:
		i++
	case callVerbs[word]:
		i++
		bare = true
	case (word == "change" || word == "set") && h.word(i+1) == "the" && h.word(i+2) == "name" && h.word(i+3) == "of":
		i += 4
	case word == "a" && h.word(i+1) == "new" && h.word(i+2) == "name" && h.word(i+3) == "for":
		i, joined = i+4, true
	case word == "new" && h.word(i+1) == "name" && h.word(i+2) == "for":
		i, joined = i+3, true
	case h.calledEnds(i) > 0:
		i, called = h.calledEnds(i), true
	case word == "change", word == "set":
		i++
		of = true
	case (word == "zmień" || word == "zmien" || word == "zmienić" || word == "zmienic") && ofNames[h.word(i+1)]:
		i += 2
	case word == "zmień", word == "zmien", giveVerbs[word]:
		i++
		of, bare = true, giveVerbs[word]
	default:
		return Result{}, false
	}
	from := i
	if called {
		from = h.from
	}
	to, ok := h.renamed(from, bare || of || word == "set" || joined || called)
	if called {
		to, bare = i, true
	}
	if !ok {
		return Result{}, false
	}
	if of {
		for bare && newWords[h.word(to)] {
			to++
		}
		if !ofNames[h.word(to)] {
			return Result{}, false
		}
		to++
	}
	switch {
	case (nameJoins[h.word(to)] || of && h.word(to) == ",") && to < h.to:
		to++
	case !bare && (to >= len(h.toks) || !h.quoted[to]):
		return Result{}, false
	}
	if to >= h.to {
		return Result{}, false
	}
	end := len(h.toks)
	if !h.quoted[to] && h.asksForMore(to) {
		return Result{}, false
	}
	if !h.quoted[to] || c.Kind == OfWorktree {
		var there bool
		if end, there = h.newNameEnds(to); !there {
			return Result{}, false
		}
	}
	name := h.span(to, end, SpanWorktree)
	text := h.s[name.Start:name.End]
	if polite := politeRe.FindStringIndex(text); polite != nil && polite[0] > 0 {
		text = text[:polite[0]]
	}
	text = strings.TrimSpace(strings.TrimRight(text, " ?!."))
	if c.Kind == OfWorktree && len(strings.Fields(text)) > 1 && unquotedWhole(text) == text {
		return Result{Call: Call{Action: None}}, true
	}
	name.End = name.Start + len(text)
	h.res.Spans = append(h.res.Spans, name)
	c.Name = strings.TrimSpace(unquotedWhole(text))
	return h.res, c.Name != ""
}

func (h *smallWords) calledEnds(i int) (to int) {
	ends := h.nameEnds(i)
	if len(ends) == 0 {
		return 0
	}
	if to = slices.Max(ends); h.word(to) == "should" && h.word(to+1) == "be" && (h.word(to+2) == "called" || h.word(to+2) == "named") {
		return to + 3
	}
	return 0
}

func (h *smallWords) renamed(i int, known bool) (to int, ok bool) {
	c := &h.res.Call
	if next := h.word(i + 1); h.word(i) == "the" && next != "the" && inView[next] {
		i++
	}
	at := i
	if inView[h.word(at)] {
		at++
	}
	noun := unPossessive(h.word(at))
	if after := h.word(at + 1); (tabNouns[noun] || noun == "agent" || noun == "agenta") && !h.isName(at, at+1) {
		if tabNouns[noun] && tabNouns[after] && nameJoins[h.word(at+2)] {
			at++
			after = h.word(at + 1)
		}
		if at == i && !nameJoins[after] || at+1 >= h.to {
			return 0, false
		}
		c.Kind = OfTab
		if !tabNouns[noun] {
			c.Kind = OfAgent
		}
		return at + 1, true
	}
	c.Kind = OfWorktree
	if at > i && h.word(i) != "the" && noun == "worktree" && len(h.nameEnds(at+1)) == 0 {
		c.Space, c.Worktree = h.w.Current.Space, h.w.Current.Worktree
		c.Old = h.s[h.words.at[i][0]:h.words.at[at][1]]
		if h.word(i) == "current" || h.word(i) == "this" {
			h.res.Spans = append(h.res.Spans, h.span(i, at+1, SpanWorktree))
		}
		return at + 1, true
	}
	from, led := i, false
	for articles[h.word(from)] || h.word(from) == "my" && workNouns[h.word(from+1)] {
		from++
	}
	if noun := h.word(from); noun == "worktree" || noun == "worktree'a" {
		from, led = from+1, true
		if said := h.word(from); (said == "called" || said == "named") && len(h.nameEnds(from+1)) > 0 {
			from++
		}
	} else if (noun == "branch" || noun == "brancha") && !h.isName(from, from+1) && len(h.nameEnds(from+1)) > 0 {
		from++
	}
	ends := h.nameEnds(from)
	if len(ends) > 0 {
		to = slices.Max(ends)
	} else if !known {
		for to = from; to < h.to && !nameJoins[h.word(to)]; {
			to++
		}
		if to == h.to || !led && to != from+1 || !h.canName(from, to) {
			return 0, false
		}
	}
	if to == 0 {
		return 0, false
	}
	p := h.worktreeSaid(from, to)
	if p.kind == SpanSpace {
		return 0, false
	}
	if word := h.word(from); (inView[word] || pointers[word] || workNouns[word] || agentNouns[word] || placeNouns[word]) && !h.isName(from, to) {
		return 0, false
	}
	h.placed(&h.res, p)
	c.Worktree = p.Worktree
	c.Old = unPossessive(h.s[h.words.at[p.from][0]:h.words.at[h.oldEnds(p)-1][1]])
	if p.problem != "" {
		c.Space, c.Worktree = "", ""
	}
	return to, true
}

func (h *smallWords) asksForMore(from int) bool {
	for i := from + 1; i+1 < h.to; i++ {
		if word := h.word(i); word != "and" && word != "then" && word != "i" && word != "," {
			continue
		}
		next := h.word(i + 1)
		if next == "then" {
			next = h.word(i + 2)
		}
		if renameVerbs[next] || forwardVerbs[next] || muteVerbs[next] || unmuteVerbs[next] || budgetVerbs[next] || commitVerbs[next] ||
			agentSetVerbs[next] != "" || next == "push" || next == "open" || next == "close" || next == "start" {
			return true
		}
	}
	return false
}

func (h *smallWords) newNameEnds(from int) (end int, there bool) {
	end = len(h.toks)
	c := &h.res.Call
	if c.Kind != OfWorktree || h.res.Problem != "" {
		return end, true
	}
	for i := from + 1; i+1 < h.to; i++ {
		if !placeLeads[h.word(i)] {
			continue
		}
		space := strings.Join(h.low[i+1:h.to], " ")
		for _, sp := range h.w.Spaces {
			if strings.ToLower(sp.Name) != space {
				continue
			}
			if sp.Name != c.Space && !slices.Contains(sp.Worktrees, c.Worktree) {
				return 0, false
			}
			c.Space = sp.Name
			h.res.Spans = append(h.res.Spans, h.span(i+1, h.to, SpanSpace))
			return i, true
		}
	}
	return end, true
}

func (h *smallWords) oldEnds(p hostPlace) int {
	for i := p.from + 1; i < p.to; i++ {
		if placeLeads[h.word(i)] {
			return i
		}
	}
	return p.to
}

func (h smallWords) port() (Result, bool) {
	verb, reach, named, mine := false, false, false, false
	so := 0
	c := &h.res.Call
	for i := h.from; i < h.to; {
		word := h.word(i)
		if isForward(word) && !verb {
			verb = true
			i++
			continue
		}
		if to := h.makesForward(i); to > 0 && !verb {
			verb = true
			i = to
			continue
		}
		if i == h.from && !verb && reachVerbs[word] {
			verb, reach = true, true
			i++
			continue
		}
		if soThat[word] && c.Port == 0 && !named && (reach || i == h.from+so && h.wanted()) {
			i++
			so++
			continue
		}
		if reach && c.Port > 0 && word == "to" && h.word(i+1) == "be" {
			i += 2
			continue
		}
		if so > 0 && c.Port > 0 && isReach[word] {
			i++
			continue
		}
		if i == h.from+so && !verb && portNouns[word] && h.wanted() {
			verb, reach = true, true
		}
		if verb && meWords[word] || reach && c.Port == 0 && !named && reachVerbs[word] {
			i++
			continue
		}
		if reach && reachFill[word] && c.Port > 0 {
			i++
			continue
		}
		if (word == "for" || word == "of" || word == "dla") && c.Port == 0 && (portNouns[h.word(i+1)] || verb && isPort(h.word(i+1))) {
			i++
			continue
		}
		if portNouns[word] {
			named = true
		}
		if portNouns[word] || portNouns[unPossessive(word)] || word == "the" && portNouns[h.word(i+1)] || word == ":" && c.Port == 0 || word == "localhost" && h.word(i+1) == ":" {
			i++
			continue
		}
		if n, hash := hostNumber(word); n > 0 && !hash && verb && c.Port == 0 {
			c.Port = n
			h.pick(i, i+1)
			i++
			continue
		}
		if to, my := h.toThisMac(i); to > 0 && (c.Port > 0 || reach && my) {
			mine = mine || my
			i = to
			continue
		}
		to := h.where(i)
		if to == 0 && c.Port > 0 {
			to = h.unknownWhere(i)
		}
		if to == 0 {
			return Result{}, false
		}
		i = to
	}
	if !verb || c.Port == 0 || reach && !(named && mine) {
		return Result{}, false
	}
	c.Action = ForwardPort
	h.putPlace()
	return h.res, true
}

func (h *smallWords) wanted() bool {
	return slices.ContainsFunc(h.low[:h.from], func(w string) bool { return wants[w] })
}

func isPort(word string) bool {
	n, hash := hostNumber(word)
	return n > 0 && !hash
}

func (h *smallWords) makesForward(i int) (to int) {
	if i != h.from {
		return 0
	}
	for at := i; at < h.to; at++ {
		word := h.word(at)
		if at > i && (isForward(word) || word == "forwarding" || word == "przekierowanie") {
			return at + 1
		}
		if !forwardMakes[word] {
			return 0
		}
	}
	return 0
}

func (h *smallWords) toThisMac(i int) (to int, mine bool) {
	at := i + 1
	word := h.word(i)
	if localWords[word] {
		return at, true
	}
	switch word {
	case "to", "on", "at", "from", "na", "do", "z":
		my := myWords[h.word(at)]
		if my || h.word(at) == "the" {
			at++
		}
		if noun := h.word(at); thisMacs[noun] || myMacs[noun] {
			return at + 1, my || myMacs[noun]
		}
		if (word == "to" || word == "do") && meWords[h.word(at)] {
			return at + 1, true
		}
		if h.word(at) == "localhost" && at == i+1 {
			return at + 1, true
		}
	}
	at = i + 1
	switch word {
	case "from", "in":
		if h.word(at) == "the" || h.word(at) == "its" {
			at++
		}
		if sandboxNouns[h.word(at)] && !h.isName(at, at+1) {
			return at + 1, false
		}
	}
	return 0, false
}
