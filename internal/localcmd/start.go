package localcmd

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

func (r *Reader) Read(w World, sentence string) Result {
	one := len(strings.Fields(sentence)) < 2
	if !one {
		if tellsAgents(w, sentence) {
			return Result{Call: Call{Action: None}}
		}
		if res, ok := readCommit(w, sentence); ok {
			return res
		}
	}
	if res, ok := readSmallAction(w, sentence); ok {
		return res
	}
	if res, ok := r.readHost(w, sentence); ok {
		return res
	}
	if one {
		return r.readPlain(w, sentence)
	}
	res := r.readStarts(w, sentence)
	if !startsNothing(res) && asksForCommit(w, sentence) {
		return Result{Call: Call{Action: None}}
	}
	if starts(res.Call.Action) && (asksForWork(w, sentence) || res.Problem == "" && agentOnNumber(w, sentence)) {
		return Result{Call: Call{Action: None}}
	}
	begins := starts(res.Call.Action) || res.Call.Action == NewShell
	if begins && asksOfAgents(sentence) {
		return Result{Call: Call{Action: None}}
	}
	if asked, first := asksForSmallAction(w, sentence); asked && (first || begins || res.Problem != "") {
		return Result{Call: Call{Action: None}}
	}
	return res
}

func (r *Reader) readStarts(w World, sentence string) Result {
	if res, ok := r.readTwo(w, sentence); ok {
		return res
	}
	if res, ok := r.readPolite(w, sentence); ok {
		return res
	}
	x := cutWords(w, sentence)
	if res, ok := r.readMany(x); ok {
		return res
	}
	res := r.readStart(x)
	switch res.Call.Action {
	case NewAgent, NewWorktree:
		res.Call.Unread = x.count(res)
		if res.Whole != nil {
			res.Whole.Call.Unread = res.Call.Unread
		}
	}
	return res
}

var politeRe = regexp.MustCompile(`(?i)(?:[\s,;.!]+(?:pls|plz|(?:pretty )?please|thx|thanks|thank you|proszę|prosze|poproszę|dzięki|dzieki))+[\s.!?]*$`)

func (r *Reader) readPolite(w World, sentence string) (Result, bool) {
	at := politeRe.FindStringIndex(sentence)
	if at == nil || at[0] == 0 {
		return Result{}, false
	}
	said := sentence[:at[0]]
	res := r.Read(w, said)
	last := res.Call
	if len(res.Parts) > 0 {
		last = res.Parts[len(res.Parts)-1].Call
	}
	if !starts(last.Action) {
		return Result{}, false
	}
	if n := len(res.Spans); last.Prompt != "" && (n == 0 || res.Spans[n-1].Kind == SpanTask) {
		return Result{}, false
	}
	if res.Whole != nil {
		whole, end := *res.Whole, len(strings.TrimSpace(sentence))+len(sentence)-len(strings.TrimLeft(sentence, " \t\n"))
		whole.Spans = slices.Clone(whole.Spans)
		if n := len(whole.Spans); n > 0 && whole.Spans[n-1].Kind == SpanTask {
			whole.Spans[n-1].End = end
			whole.Call.Prompt = sentence[whole.Spans[n-1].Start:end]
		}
		res.Whole = &whole
	}
	return res, true
}

func starts(action string) bool { return action == NewAgent || action == NewWorktree }

func (r *Reader) readStart(x *words) Result {
	ph := x.phrases()
	lead, body, colon := x.taskStart(ph)
	return r.readFrom(x, ph, lead, body, colon)
}

func (r *Reader) readFrom(x *words, ph []phrase, lead, body int, colon bool) Result {
	plain := func() Result {
		res := r.readPlain(x.w, x.s)
		res.Whole = x.whole(res, nil, -1)
		return res
	}
	head := lead
	if body == 0 {
		head = len(x.toks)
	}
	fresh := x.saysNew(head)
	if len(x.w.Programs) > 0 && fresh {
		if p, ok := x.noPlace(head, ph); ok {
			ph = append(ph, p)
			slices.SortFunc(ph, func(a, b phrase) int { return a.from - b.from })
		}
	}
	if body == 0 {
		if len(ph) == 0 {
			return plain()
		}
		return r.readAround(x, ph, plain)
	}
	from, how, where := x.tail(body, ph, x.namesPlace(head, fresh, ph), fresh)
	taken := slices.DeleteFunc(slices.Clone(ph), func(p phrase) bool { return p.to > lead })
	quoted := body < len(x.toks) && x.quoted[body]
	comma := x.word(lead) == ","
	if len(ph) == 0 && len(where) == 0 && !quoted && !comma && !(colon && x.namesProgram(body)) {
		return plain()
	}
	if len(taken) > 0 && len(ph) == len(taken) && len(where) == 0 && !quoted && !slices.ContainsFunc(taken, func(p phrase) bool { return !p.stays || !x.isAgentWord(p) }) {
		res := plain()
		if starts(res.Call.Action) {
			res = x.withPicks(res, taken)
		}
		if !comma || res.Call.Prompt != "" && strings.TrimPrefix(x.s[x.at[body][0]:], "niech ") == res.Call.Prompt {
			return res
		}
	}
	parts := x.pieces(0, lead, taken)
	for _, at := range where {
		parts = append(parts, x.pieces(at.lead, at.lead+1, nil)...)
		parts = append(parts, x.pieces(at.from, at.to, nil)...)
	}
	joined := false
	for i := body; i < from; i++ {
		joined = joined || joinWords[x.word(i)] || x.word(i) == "," || x.word(i) == ";"
	}
	read := func(lead []piece) (Result, bool) {
		res := r.readPieces(x, parts, slices.Concat(lead, x.pieces(body, from, nil)))
		return res, starts(res.Call.Action) || res.Call.Action == Several
	}
	res, ok := Result{}, false
	if colon && joined {
		res, ok = read(x.pieces(lead, body, nil))
	}
	if !ok {
		res, ok = read([]piece{{tok: -1, text: "with"}, {tok: -1, text: "prompt"}})
	}
	if !ok {
		return plain()
	}
	all := slices.Concat(taken, how)
	res = x.withPicks(res, all)
	res.Whole = x.whole(res, all, body)
	return res
}

func (r *Reader) readAround(x *words, ph []phrase, plain func() Result) Result {
	for {
		res := r.readPieces(x, x.pieces(0, len(x.toks), ph), nil)
		onlyRuns := !slices.ContainsFunc(ph, func(p phrase) bool {
			return slices.ContainsFunc(p.picks, func(k choice) bool { return k.kind != pickBackground })
		})
		if !starts(res.Call.Action) && res.Call.Action != Several && (res.Call.Action != NewShell || !onlyRuns) {
			res := plain()
			if starts(res.Call.Action) {
				start, end := x.taskSpan(res)
				res = x.withPicks(res, slices.DeleteFunc(slices.Clone(ph), func(p phrase) bool { return start >= 0 && p.overlaps(start, end) }))
			}
			return res
		}
		start, end := x.taskSpan(res)
		if from := x.unread(res, ph, start); from > 0 && res.Call.Action != Several {
			return r.readFrom(x, ph, from, from, false)
		}
		inside := func(p phrase) bool { return p.from >= start && p.to < end }
		if start >= 0 && res.Call.Action != Several && slices.ContainsFunc(ph, inside) {
			ph = slices.DeleteFunc(slices.Clone(ph), inside)
			if len(ph) == 0 {
				return plain()
			}
			continue
		}
		res = x.withPicks(res, ph)
		res.Whole = x.whole(res, ph, start)
		return res
	}
}

func (x *words) unread(res Result, ph []phrase, start int) int {
	from, picked := 0, false
	for i := start - 1; i > 0; i-- {
		if slices.ContainsFunc(ph, func(p phrase) bool { return p.overlaps(i, i+1) }) {
			picked = true
			continue
		}
		word := x.word(i)
		read := word == "" || word == ":" || pickJoins[word] || commandWords[word] && !asksFor[word] || agentNouns[word] || workNouns[word] || placeNouns[word] ||
			naming[word] || placeLeads[word] || saysTo[word]
		for _, sp := range res.Spans {
			read = read || x.at[i][0] < sp.End && sp.Start < x.at[i][1]
		}
		if read {
			break
		}
		if picked {
			from = i
		}
	}
	return from
}

func (r *Reader) readPieces(x *words, head, task []piece) Result {
	read := func(head []piece) Result {
		cut := x.build(slices.Concat(head, task))
		return cut.back(r.readPlain(x.w, cut.s))
	}
	asNew := func() Result { return read(append([]piece{{tok: -1, text: "new"}}, head...)) }
	for len(head) > 1 && head[len(head)-1].text == "," {
		head = head[:len(head)-1]
	}
	if len(head) == 1 {
		return asNew()
	}
	res := read(head)
	if starts(res.Call.Action) && res.Problem == "" || res.Call.Action == Several || len(head) == 0 || head[0].tok < 0 {
		return res
	}
	if first := x.word(head[0].tok); agentNouns[first] || workNouns[first] && !x.isName(head[1].tok, head[1].tok+1) {
		if as := asNew(); starts(as.Call.Action) && (as.Problem == "" || !starts(res.Call.Action)) {
			return as
		}
	}
	return res
}

const agentWord = "claude"

func (x *words) isAgentWord(p phrase) bool {
	return p.to == p.from+1 && declined(x.word(p.from), agentWord)
}

type piece struct {
	tok  int
	text string
	at   int
}

func (x *words) pieces(from, to int, without []phrase) []piece {
	gone := make([]bool, len(x.toks)+1)
	text := map[int]string{}
	for _, p := range without {
		if p.stays {
			for i := p.from + 1; i < p.to; i++ {
				gone[i] = true
			}
			text[p.from] = agentWord
			continue
		}
		for i := p.from; i < p.to; i++ {
			gone[i] = true
		}
	}
	for i := from; i < to; i++ {
		if gone[i] || !pickJoins[x.word(i)] && !orWords[x.word(i)] {
			continue
		}
		before, after := i > from && gone[i-1], i+1 < to && gone[i+1]
		last := i + 1
		for last < to && gone[last] {
			last++
		}
		ends := last >= to || x.toks[last] == ":" || x.toks[last] == ","
		first := true
		for k := from; k < i; k++ {
			first = first && gone[k]
		}
		if before && after || after && ends || before && first {
			gone[i] = true
		}
	}
	var out []piece
	for i := from; i < to; i++ {
		if gone[i] {
			continue
		}
		p := piece{tok: i, text: x.toks[i]}
		if t := text[i]; t != "" {
			p.text = t
		}
		out = append(out, p)
	}
	return out
}

type cutSentence struct {
	x     *words
	s     string
	parts []piece
}

func (x *words) build(parts []piece) cutSentence {
	parts = slices.Clone(parts)
	var b strings.Builder
	for i := range parts {
		p := &parts[i]
		switch {
		case i == 0:
		case p.tok > 0 && parts[i-1].tok == p.tok-1:
			b.WriteString(x.s[x.at[p.tok-1][1]:x.at[p.tok][0]])
		case !strings.ContainsAny(p.text[:1], ":,;!?"):
			b.WriteByte(' ')
		}
		p.at = b.Len()
		b.WriteString(p.text)
	}
	return cutSentence{x: x, s: b.String(), parts: parts}
}

func (c cutSentence) back(res Result) Result {
	var spans []Span
	for _, sp := range res.Spans {
		last := -2
		for _, p := range c.parts {
			if p.tok < 0 || p.at+len(p.text) <= sp.Start || p.at >= sp.End {
				continue
			}
			at := c.x.at[p.tok]
			if p.tok == last+1 {
				spans[len(spans)-1].End = at[1]
			} else {
				spans = append(spans, Span{Start: at[0], End: at[1], Kind: sp.Kind})
			}
			last = p.tok
		}
	}
	res.Spans = spans
	for i := range res.Parts {
		for _, p := range c.parts {
			if p.tok >= 0 && p.at >= res.Parts[i].from {
				res.Parts[i].from = c.x.at[p.tok][0]
				break
			}
		}
	}
	return res
}

func (x *words) withPicks(res Result, ph []phrase) Result {
	if len(ph) == 0 {
		return res
	}
	spans := slices.Clone(res.Spans)
	res.Parts = slices.Clone(res.Parts)
	for _, p := range ph {
		start, end := x.at[p.from][0], x.at[p.to-1][1]
		spans = append(spans, Span{Start: start, End: end, Kind: SpanPick})
		call, problem := &res.Call, &res.Problem
		if len(res.Parts) > 0 {
			k := x.partOf(res, start)
			call, problem = &res.Parts[k].Call, &res.Parts[k].Problem
		}
		for _, k := range p.picks {
			if why := call.pick(x.w, k); why != "" && *problem == "" {
				*problem = why
			}
		}
	}
	slices.SortStableFunc(spans, func(a, b Span) int { return a.Start - b.Start })
	res.Spans = spans
	return res
}

func (x *words) partOf(res Result, at int) int {
	k := 0
	for i := 1; i < len(res.Parts); i++ {
		joined := res.Parts[i].from
		for _, sp := range res.Spans {
			if sp.Kind == SpanJoin && sp.End <= res.Parts[i].from && sp.Start >= res.Parts[i-1].from {
				joined = min(joined, sp.Start)
			}
		}
		if at >= joined {
			k = i
		}
	}
	return k
}

func (c *Call) pick(w World, p choice) (why string) {
	two := func(what string, field *string, name func(string) string) string {
		if *field != "" && *field != p.value {
			return fmt.Sprintf("two %s: %s and %s", what, name(*field), name(p.value))
		}
		*field = p.value
		return ""
	}
	as := func(s string) string { return s }
	switch p.kind {
	case pickProgram:
		return two("programs", &c.Program, func(word string) string {
			for _, p := range w.Programs {
				if p.Word == word {
					return p.Name
				}
			}
			return word
		})
	case pickModel:
		return two("models", &c.Model, as)
	case pickEffort:
		return two("efforts", &c.Effort, as)
	case pickBackground:
		c.Background = true
	case pickMachine:
		if why := two("places", &c.Machine, placeName); why != "" {
			return why
		}
	case pickSandbox:
		if why := two("places", &c.Sandbox, placeName); why != "" {
			return why
		}
	case pickNoPlace:
		space := c.Space
		if space == "" {
			space = w.Current.Space
		}
		return fmt.Sprintf("%s has no place called %s", space, p.value)
	}
	if c.Machine != "" && c.Machine != ThisMac && c.Sandbox != "" && c.Sandbox != SandboxDocker {
		return fmt.Sprintf("two places: %s and %s", c.Machine, placeName(c.Sandbox))
	}
	return ""
}

func (c Call) Picks() bool {
	return c.Program != "" || c.Model != "" || c.Effort != "" || c.Machine != "" || c.Sandbox != ""
}

func (c Call) With(w World, agent Call) (both Call, why string) {
	for _, p := range []choice{{pickProgram, agent.Program}, {pickModel, agent.Model}, {pickEffort, agent.Effort}, {pickMachine, agent.Machine}, {pickSandbox, agent.Sandbox}} {
		if p.value == "" {
			continue
		}
		if two := c.pick(w, p); two != "" {
			return c, two
		}
	}
	c.Background = c.Background || agent.Background
	if c.Prompt == "" {
		c.Prompt = agent.Prompt
	}
	return c, ""
}

func (x *words) taskSpan(res Result) (from, to int) {
	from = -1
	for _, sp := range res.Spans {
		if sp.Kind != SpanTask {
			continue
		}
		for i, at := range x.at {
			if at[0] >= sp.Start && at[1] <= sp.End {
				if from < 0 {
					from = i
				}
				to = i + 1
			}
		}
	}
	return from, to
}

func (x *words) whole(res Result, ph []phrase, body int) *Result {
	c := res.Call
	if !starts(c.Action) || c.Prompt == "" || len(res.Candidates) > 0 {
		return nil
	}
	first, end := x.taskSpan(res)
	if first < 0 || end == 0 {
		return nil
	}
	if body < 0 {
		body = first
	}
	rest, placeAfter := false, false
	for i := end; i < len(x.toks); i++ {
		said := slices.ContainsFunc(ph, func(p phrase) bool { return p.overlaps(i, i+1) })
		for _, sp := range res.Spans {
			if (sp.Kind == SpanSpace || sp.Kind == SpanWorktree) && x.at[i][0] < sp.End && sp.Start < x.at[i][1] {
				said, placeAfter = true, true
			}
		}
		rest = rest || said
		if !said && !placeLeads[x.low[i]] && !articles[x.low[i]] && !strings.Contains(",;.!?", x.toks[i]) &&
			!pickJoins[x.low[i]] && !placeNouns[x.low[i]] && !slices.Contains([]string{"for", "of", "dla", "do", "worktree"}, x.low[i]) {
			return nil
		}
	}
	if !rest || x.quoted[body] && x.quoted[end-1] {
		return nil
	}
	if placeAfter && x.word(end) != "" && !placeLeads[x.word(end)] && !slices.ContainsFunc(ph, func(p phrase) bool { return p.from == end }) &&
		!slices.Contains([]string{"for", "dla", "do"}, x.word(end)) && x.word(end) != "," {
		return nil
	}
	start := x.at[body][0]
	c.Prompt = strings.TrimSpace(x.s[start:])
	c.Program, c.Model, c.Effort, c.Background, c.Machine, c.Sandbox = "", "", "", false, "", ""
	if placeAfter {
		c.Space = x.w.Current.Space
		if c.Action == NewAgent {
			c.Worktree = x.w.Current.Worktree
		} else if c.Base != "" {
			if p, _, _ := worktreesSaid(x.w, c.Base, "", false); p != (Place{}) {
				c.Space = p.Space
			}
		}
	}
	out := Result{Call: c}
	for _, sp := range res.Spans {
		if sp.End <= start && sp.Kind != SpanPick {
			out.Spans = append(out.Spans, sp)
		}
	}
	out.Spans = append(out.Spans, Span{Start: start, End: x.at[len(x.at)-1][1], Kind: SpanTask})
	out = x.withPicks(out, slices.DeleteFunc(slices.Clone(ph), func(p phrase) bool { return p.from >= body }))
	return &out
}

func (x *words) number(end int) (n, agents int) {
	for i := 0; i < end; i++ {
		word := x.word(i)
		if !numbers[word] && (word == "" || len(word) > 3 || strings.Trim(word, "0123456789") != "" || word == "1") {
			continue
		}
		for j := i + 1; j < min(end, i+5); j++ {
			if manyAgents[x.word(j)] {
				return i, j
			}
		}
	}
	return -1, -1
}

func (x *words) count(res Result) string {
	from, _ := x.taskSpan(res)
	if from < 0 {
		from = len(x.toks)
	}
	if n, _ := x.number(from); n >= 0 {
		return x.toks[n]
	}
	return ""
}

func (r *Reader) readMany(x *words) (Result, bool) {
	ph := x.phrases()
	lead, body, _ := x.taskStart(ph)
	end := lead
	if body == 0 {
		end = len(x.toks)
	}
	n, agents := x.number(end)
	if n < 0 || listing[x.word(0)] || n > 0 && !asksFor[x.word(n-1)] || n == 0 && body == 0 && len(ph) == 0 {
		return Result{}, false
	}
	polish := x.word(agents) != "agents" && x.word(agents) != "claudes"
	parts := x.pieces(0, len(x.toks), nil)
	parts[agents].text = "agent"
	switch {
	case n == 0 && polish:
		parts[n].text = "nowy"
	case n == 0:
		parts[n].text = "new"
	case polish:
		parts[agents].text = "agenta"
		parts = slices.Delete(parts, n, n+1)
	default:
		parts[n].text = "a"
	}
	cut := x.build(parts)
	res := r.readStart(cutWords(x.w, cut.s))
	if res.Call.Action == Several && len(res.Parts) > 0 && res.Parts[0].Call.Action == NewAgent {
		res = cut.back(res)
		res.Parts[0].Call.Unread = x.toks[n]
		return res, true
	}
	if res.Call.Action != NewAgent {
		return Result{}, false
	}
	res = cut.back(res)
	res.Call.Unread = x.toks[n]
	if res.Whole != nil {
		whole := cut.back(*res.Whole)
		whole.Call.Unread = x.toks[n]
		res.Whole = &whole
	}
	return res, true
}

var (
	joinWords    = set("and then oraz potem i plus")
	lastJoinRe   = regexp.MustCompile(`(?i)[,;]?\s+(?:and then|and|then|oraz|a potem|potem|i|plus)\s+`)
	commandWords = set(`open start launch run new a an the another shell terminal zsh bash tab agent claude session worktree
		in on at inside within of named called there here with
		otwórz otworz uruchom odpal nowy nowa nowego konsola konsolę konsole agenta w na tam`)
	commandNouns = set("shell terminal zsh bash agent claude worktree konsola konsolę konsole agenta")
	thereWords   = set("there tam here")
)

func (r *Reader) readTwo(w World, sentence string) (Result, bool) {
	joins := lastJoinRe.FindAllStringIndex(sentence, -1)
	if len(joins) == 0 {
		return Result{}, false
	}
	at := joins[len(joins)-1]
	for _, q := range quotedIn(sentence) {
		if at[0] < q[1] && q[0] < at[1] {
			return Result{}, false
		}
	}
	first, rest := sentence[:at[0]], sentence[at[1]:]
	if x := cutWords(w, sentence); x.namedInTask(at[1]) {
		return Result{}, false
	}
	if !isCommand(w, rest) {
		return Result{}, false
	}
	second := r.Read(w, rest)
	if a := second.Call.Action; second.Problem != "" || a != NewShell && !starts(a) {
		return Result{}, false
	}
	one := r.Read(w, first)
	lastOne := one.Call
	if one.Call.Action == Several && len(one.Parts) > 0 {
		lastOne = one.Parts[len(one.Parts)-1].Call
	}
	if !starts(lastOne.Action) || lastOne.Prompt == "" {
		return Result{}, false
	}
	parts := one.Parts
	if one.Call.Action != Several {
		parts = []Part{{Q: strings.TrimSpace(first), Call: one.Call, Problem: one.Problem}}
	}
	x := cutWords(w, sentence)
	inNew := false
	for _, word := range cutWords(w, rest).low {
		inNew = inNew || word == "there" || word == "tam"
	}
	if inNew {
		if lastOne.Action == NewWorktree {
			inNew = second.Call.Action != NewWorktree
		} else {
			inNew = false
			second.Call.Space, second.Call.Worktree = lastOne.Space, lastOne.Worktree
		}
	}
	out := Result{Call: Call{Action: Several}, Parts: append(slices.Clone(parts), Part{Q: strings.TrimSpace(rest), Call: second.Call, InNew: inNew})}
	word := strings.TrimLeft(sentence[at[0]:at[1]], ",; \t\n")
	joinAt := at[1] - len(word)
	out.Spans = append(slices.Clone(one.Spans), Span{Start: joinAt, End: joinAt + len(strings.TrimSpace(word)), Kind: SpanJoin})
	for _, sp := range second.Spans {
		out.Spans = append(out.Spans, Span{Start: at[1] + sp.Start, End: at[1] + sp.End, Kind: sp.Kind})
	}
	out.Whole = x.wholeOf(one)
	return out, true
}

func (x *words) namedInTask(at int) bool {
	ph := x.phrases()
	lead, body := x.taskAfterComma(ph, 0, 0)
	i := slices.IndexFunc(x.at, func(a []int) bool { return a[0] >= at })
	if body == 0 || i <= lead {
		return false
	}
	_, p := x.programAt(i)
	_, m := x.modelAt(i)
	return p > 0 || m > 0
}

func (x *words) wholeOf(one Result) *Result {
	res := one
	if one.Whole != nil {
		res = *one.Whole
	}
	if !starts(res.Call.Action) || res.Problem != "" || len(res.Candidates) > 0 {
		return nil
	}
	from, _ := x.taskSpan(res)
	if from < 0 {
		return nil
	}
	start := x.at[from][0]
	res.Call.Prompt = strings.TrimSpace(x.s[start:])
	res.Spans = slices.DeleteFunc(slices.Clone(res.Spans), func(sp Span) bool { return sp.End > start })
	res.Spans = append(res.Spans, Span{Start: start, End: x.at[len(x.at)-1][1], Kind: SpanTask})
	res.Whole = nil
	return &res
}

func isCommand(w World, s string) bool {
	x := cutWords(w, s)
	ph := x.phrases()
	end := len(x.toks)
	if _, body, _ := x.taskStart(ph); body > 0 {
		end = body
		for end > 0 && !commandWords[x.word(end-1)] && !x.known(end-1) {
			end--
		}
	}
	noun, placed := false, false
	for i := 0; i < end; {
		word := x.word(i)
		if k := slices.IndexFunc(ph, func(p phrase) bool { return p.from == i }); k >= 0 {
			noun = noun || ph[k].stays
			i = ph[k].to
			continue
		}
		_, s := x.spaceAt(i)
		_, t := x.worktreeAt(i)
		switch n := max(s, t); {
		case n > 0 && i > 0 && placeLeads[x.word(i-1)]:
			placed = true
			i += n
		case commandWords[word]:
			noun, placed = noun || commandNouns[word], placed || thereWords[word]
			i++
		case i > 0 && naming[x.word(i-1)] && word != "" && !nameEdges[word]:
			i++
		default:
			return false
		}
	}
	return noun && placed
}

func (x *words) known(i int) bool {
	for k := max(0, i-3); k <= i; k++ {
		_, s := x.spaceAt(k)
		_, t := x.worktreeAt(k)
		if k+max(s, t) > i {
			return true
		}
	}
	return false
}
