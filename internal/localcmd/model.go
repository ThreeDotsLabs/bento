package localcmd

import (
	"hash/crc32"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var (
	wordRe    = regexp.MustCompile(`[^\s:,;!?]+|[:,;!?]`)
	sepRe     = regexp.MustCompile(`[-_./]`)
	possRe    = regexp.MustCompile(`['\x{2019}]s\b`)
	gluePunct = regexp.MustCompile(`\s+([:,;!?])`)
	hereRe    = regexp.MustCompile(`(?i)\b(here|this|current|tutaj|tu|tym|tej|bieżącym)\b`)
)

type tagger struct {
	buckets, dim, hid  int
	intents, tags      []string
	single             string
	emb                []float32
	fwd, bwd           gru
	tagW, tagB         []float32
	intentW, intentB   []float32
	verdicts           []string
	vshared            bool
	vownB, vownD       int
	vown               []float32
	vhid               int
	vfwd, vbwd         gru
	verdictW, verdictB []float32
	sure, sureRed      float32
}

type gru struct {
	in, hid            int
	wih, whh, bih, bhh []float32
}

func sigmoid(x float32) float32 { return float32(1 / (1 + math.Exp(float64(-x)))) }

func (g gru) step(x, h []float32) []float32 {
	gi, gh := make([]float32, 3*g.hid), make([]float32, 3*g.hid)
	for r := 0; r < 3*g.hid; r++ {
		a, b := g.bih[r], g.bhh[r]
		row := g.wih[r*g.in : (r+1)*g.in]
		for i, v := range x {
			a += row[i] * v
		}
		rowh := g.whh[r*g.hid : (r+1)*g.hid]
		for i, v := range h {
			b += rowh[i] * v
		}
		gi[r], gh[r] = a, b
	}
	out := make([]float32, g.hid)
	for i := 0; i < g.hid; i++ {
		r := sigmoid(gi[i] + gh[i])
		z := sigmoid(gi[g.hid+i] + gh[g.hid+i])
		n := float32(math.Tanh(float64(gi[2*g.hid+i] + r*gh[2*g.hid+i])))
		out[i] = (1-z)*n + z*h[i]
	}
	return out
}

func normName(s string) string {
	return strings.TrimSpace(sepRe.ReplaceAllString(unPossessive(strings.ToLower(s)), " "))
}

func unPossessive(s string) string {
	if !strings.ContainsAny(s, "'\u2019") {
		return s
	}
	return possRe.ReplaceAllString(s, "")
}

func likeness(w string, names []string) float32 {
	var best float32
	for _, part := range strings.Fields(normName(w)) {
		for _, n := range names {
			if part == n {
				return 1
			}
			if len([]rune(part)) >= 3 {
				s := 1 - float32(lev(part, n))/float32(max(len([]rune(part)), len([]rune(n))))
				best = max(best, s)
			}
		}
	}
	return best
}

type run struct{ from, to int }

func gluedRuns(toks, names []string) []run {
	var glued []string
	longest := 0
	for _, n := range names {
		if g := strings.Join(strings.Fields(normName(n)), ""); len(g) >= 6 {
			glued = append(glued, g)
			longest = max(longest, len(g))
		}
	}
	if len(glued) == 0 {
		return nil
	}
	words := make([]string, len(toks))
	for i, tok := range toks {
		words[i] = strings.ReplaceAll(normName(tok), " ", "")
	}
	var runs []run
	for i := range toks {
		joined := ""
		for j := i; j < len(toks) && j < i+5; j++ {
			if words[j] == "" || strings.ContainsAny(words[j], ":,;!?") {
				break
			}
			if joined += words[j]; len(joined) > longest+2 {
				break
			}
			if gluedName(joined, glued, j > i) {
				runs = append(runs, run{i, j})
			}
		}
	}
	return runs
}

func inRuns(runs []run, n int) []bool {
	in := make([]bool, n)
	for _, r := range runs {
		for k := r.from; k <= r.to; k++ {
			in[k] = true
		}
	}
	return in
}

func toRunEdges(tagged []string, runs []run, tags ...string) {
	runs = slices.Clone(runs)
	sort.SliceStable(runs, func(a, b int) bool { return runs[a].to-runs[a].from > runs[b].to-runs[b].from })
	snapped := make([]bool, len(tagged))
	for _, r := range runs {
		count, best := map[string]int{}, ""
		taken := false
		for k := r.from; k <= r.to; k++ {
			taken = taken || snapped[k]
			if slices.Contains(tags, tagged[k]) {
				count[tagged[k]]++
				if count[tagged[k]] > count[best] {
					best = tagged[k]
				}
			}
		}
		if best == "" || taken {
			continue
		}
		for k := r.from; k <= r.to; k++ {
			tagged[k], snapped[k] = best, true
		}
	}
}

func gluedName(run string, glued []string, several bool) bool {
	n := len(run)
	for _, g := range glued {
		m := len(g)
		switch {
		case run == g:
			return true
		case several && n >= 6 && n < m && strings.HasPrefix(g, run):
			return true
		case n >= 6 && n-m <= 2 && m-n <= 2 && run[0] == g[0] && run[n-1] == g[m-1]:
			if d := slips(run, g); d == 1 || (m >= 10 && d == 2) {
				return true
			}
		}
	}
	return false
}

func nameWords(names []string) []string {
	seen := map[string]bool{}
	for _, n := range names {
		for _, p := range strings.Fields(normName(n)) {
			seen[p] = true
		}
	}
	var out []string
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func (t *tagger) embed(word string) []float32 {
	out := make([]float32, t.dim+2)
	meanRows(t.emb, t.dim, t.pieces(word), uint32(t.buckets), out[:t.dim])
	return out
}

func (t *tagger) pieces(word string) []uint32 {
	w := strings.ToLower(word)
	ids := []uint32{crc32.ChecksumIEEE([]byte("W"+w)) % uint32(t.buckets)}
	p := []rune("<" + w + ">")
	for n := 2; n <= 4; n++ {
		for i := 0; i+n <= len(p); i++ {
			ids = append(ids, crc32.ChecksumIEEE([]byte(string(p[i:i+n])))%uint32(t.buckets))
		}
	}
	return ids
}

func meanRows(table []float32, dim int, ids []uint32, rows uint32, out []float32) {
	for _, id := range ids {
		at := int(id%rows) * dim
		for i, v := range table[at : at+dim] {
			out[i] += v
		}
	}
	for i := range out {
		out[i] /= float32(len(ids))
	}
}

func argmax(w, b []float32, x []float32) int {
	best, at := float32(math.Inf(-1)), 0
	for r := range b {
		s := b[r]
		row := w[r*len(x) : (r+1)*len(x)]
		for i, v := range x {
			s += row[i] * v
		}
		if s > best {
			best, at = s, r
		}
	}
	return at
}

func argmaxBut(w, b []float32, x []float32, but int) int {
	best, at := float32(math.Inf(-1)), 0
	for r := range b {
		if r == but {
			continue
		}
		s := b[r]
		row := w[r*len(x) : (r+1)*len(x)]
		for i, v := range x {
			s += row[i] * v
		}
		if s > best {
			best, at = s, r
		}
	}
	return at
}

func (t *tagger) readFrom(w World, sentence string, least int) (intent string, toks, tagged []string) {
	toks = wordRe.FindAllString(strings.TrimSpace(sentence), -1)
	if len(toks) < least {
		return "none", toks, nil
	}
	if intent, tagged, ok := t.readBeforeTask(w, toks); ok {
		return intent, toks, tagged
	}
	intent, tagged = t.readWords(w, toks)
	return intent, toks, tagged
}

const leadTag = "LEAD"

func taskLead(toks []string) (lead, task int) {
	is := func(i int, words ...string) bool {
		return i < len(toks) && slices.Contains(words, strings.ToLower(toks[i]))
	}
	for i := 1; i < len(toks); i++ {
		at, with := i, is(i, "with", "w/")
		if with {
			at++
			if is(at, "the") {
				at++
			}
		}
		if !is(at, "prompt", "task") {
			continue
		}
		switch colon := is(at+1, ":"); {
		case with && !colon:
			return i, at + 1
		case with, colon && !is(i-1, "the", "a", "this"):
			return i, at + 2
		}
	}
	return 0, 0
}

func saysTask(sentence string) bool {
	lead, _ := taskLead(wordRe.FindAllString(strings.TrimSpace(sentence), -1))
	return lead > 0
}

func (t *tagger) readBeforeTask(w World, toks []string) (intent string, tagged []string, ok bool) {
	lead, task := taskLead(toks)
	head := toks[:lead]
	for len(head) > 0 && (head[len(head)-1] == "," || head[len(head)-1] == ";") {
		head = head[:len(head)-1]
	}
	if len(head) == 0 {
		return "", nil, false
	}
	intent, tagged = t.readWords(w, head)
	single := t.single
	last := 0
	if intent == Several {
		for i, tag := range tagged {
			if tag == "SEP" {
				last = i + 1
			}
		}
	}
	asked, words, tags := intent, head[last:], slices.Clone(tagged[last:])
	if last > 0 {
		if len(words) == 0 {
			return "", nil, false
		}
		asked, tags = t.readWords(w, words)
	}
	if asked == Several {
		asked = t.single
	}
	if asked != NewAgent && asked != NewWorktree {
		return "", nil, false
	}
	stretches(asked, words, tags)
	if slices.Contains(tags, "PROMPT") || taskBegan(asked, words, tags) {
		return "", nil, false
	}
	for i := len(head); i < len(toks); i++ {
		if i < task {
			tagged = append(tagged, leadTag)
		} else {
			tagged = append(tagged, "PROMPT")
		}
	}
	t.single = single
	return intent, tagged, true
}

func taskBegan(intent string, toks, tagged []string) bool {
	for i, tok := range toks {
		switch strings.ToLower(tok) {
		case "that", "which", "who":
			return true
		case "to":
			toSpace := intent == NewWorktree && i+1 < len(toks) && tagged[i+1] == "SPACE" && !slices.Contains(tagged[:i], "SPACE")
			if !toSpace {
				return true
			}
		}
	}
	return false
}

func (t *tagger) readWords(w World, toks []string) (intent string, tagged []string) {
	var spaces, wts []string
	for _, s := range w.Spaces {
		spaces = append(spaces, s.Name)
		wts = append(wts, s.Worktrees...)
	}
	sw, ww := nameWords(spaces), nameWords(wts)
	rs, rw := gluedRuns(toks, spaces), gluedRuns(toks, wts)
	gs, gw := inRuns(rs, len(toks)), inRuns(rw, len(toks))
	xs := make([][]float32, len(toks))
	for i, tok := range toks {
		xs[i] = t.embed(unPossessive(tok))
		xs[i][t.dim], xs[i][t.dim+1] = likeness(tok, sw), likeness(tok, ww)
		if gs[i] {
			xs[i][t.dim] = 1
		}
		if gw[i] {
			xs[i][t.dim+1] = 1
		}
	}
	hs := make([][]float32, len(toks))
	h := make([]float32, t.hid)
	for i := range toks {
		h = t.fwd.step(xs[i], h)
		hs[i] = append([]float32{}, h...)
	}
	h = make([]float32, t.hid)
	for i := len(toks) - 1; i >= 0; i-- {
		h = t.bwd.step(xs[i], h)
		hs[i] = append(hs[i], h...)
	}
	pooled := make([]float32, 4*t.hid)
	for j := 0; j < 2*t.hid; j++ {
		mx := float32(math.Inf(-1))
		for i := range hs {
			pooled[j] += hs[i][j] / float32(len(hs))
			mx = max(mx, hs[i][j])
		}
		pooled[2*t.hid+j] = mx
	}
	intent = t.intents[argmax(t.intentW, t.intentB, pooled)]
	t.single = intent
	if intent == "several" {
		t.single = t.intents[argmaxBut(t.intentW, t.intentB, pooled, slices.Index(t.intents, "several"))]
	}
	tagged = make([]string, len(toks))
	for i := range toks {
		tagged[i] = t.tags[argmax(t.tagW, t.tagB, hs[i])]
	}
	toRunEdges(tagged, rs, "SPACE")
	toRunEdges(tagged, rw, "WT", "BASE")
	return intent, tagged
}

func (t *tagger) predictPart(w World, sentence string, least int, inner bool) Call {
	intent, toks, tagged := t.readFrom(w, sentence, least)
	oneTask(toks, tagged)
	single := t.single
	joined := false
	for _, tg := range tagged {
		joined = joined || tg == "SEP"
	}
	switch {
	case intent == "several" && inner:
		return Call{Action: "none"}
	case intent == "several" && !joined:
		intent = single
	}
	if intent == "several" {
		onlyPunct, allCommands := true, true
		text := typed(sentence)
		cur := [2]int{-1, -1}
		check := func() {
			if cur[0] < 0 {
				return
			}
			part := text(cur[0], cur[1])
			c := t.predictPart(w, part, 1, true)
			if _, problem := resolve(w, sentence, c); c.Action == "none" || problem != "" {
				allCommands = false
			}
			cur = [2]int{-1, -1}
		}
		for i, tok := range toks {
			if tagged[i] != "SEP" {
				if cur[0] < 0 {
					cur[0] = i
				}
				cur[1] = i
				continue
			}
			if tok != "," && tok != ";" {
				onlyPunct = false
			}
			check()
		}
		check()
		switch {
		case allCommands:
			return Call{Action: "several"}
		case !onlyPunct:
			return Call{Action: "none"}
		}
		intent = single
	}
	switch {
	case intent == "none":
		return Call{Action: intent}
	case strings.HasPrefix(intent, "show_"):
		return Call{Action: "show", Window: strings.TrimPrefix(intent, "show_")}
	case strings.HasPrefix(intent, "list_"):
		var space []string
		for i, tok := range toks {
			if tagged[i] == "SPACE" {
				space = append(space, tok)
			}
		}
		return Call{Action: "list_agents", Status: strings.TrimPrefix(intent, "list_"), Space: strings.Join(space, " "), OlderMin: minutesOf(sentence)}
	}
	stretches(intent, toks, tagged)
	parts := map[string][]string{}
	for i, tok := range toks {
		parts[tagged[i]] = append(parts[tagged[i]], tok)
	}
	c := Call{Action: intent, Space: strings.Join(parts["SPACE"], " "), Worktree: strings.Join(parts["WT"], " "), Base: strings.Join(parts["BASE"], " ")}
	if intent == "new_worktree" {
		name := parts["WT"]
		if len(name) > 1 {
			for i := range name {
				name[i] = strings.ToLower(name[i])
			}
		}
		c.Worktree = strings.Join(name, "-")
	}
	c.Prompt = gluePunct.ReplaceAllString(strings.Join(parts["PROMPT"], " "), "$1")
	first, last := slices.Index(tagged, "PROMPT"), len(tagged)-1
	for last >= 0 && tagged[last] != "PROMPT" {
		last--
	}
	if last >= 0 && last-first+1 == len(parts["PROMPT"]) {
		c.Prompt = typed(sentence)(first, last)
	}
	return c
}

func typed(sentence string) func(first, last int) string {
	sentence = strings.TrimSpace(sentence)
	at := wordRe.FindAllStringIndex(sentence, -1)
	return func(first, last int) string { return sentence[at[first][0]:at[last][1]] }
}

func withoutTask(sentence, task string) string {
	if task == "" {
		return sentence
	}
	if i := strings.LastIndex(sentence, task); i >= 0 {
		return sentence[:i] + " " + sentence[i+len(task):]
	}
	return sentence
}

func oneTask(toks, tagged []string) {
	first, last := -1, -1
	for i, tag := range tagged {
		if tag == "PROMPT" {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return
	}
	for i := first - 1; i > 0; i-- {
		if toks[i] == ":" {
			first = i + 1
			break
		}
		if tagged[i] != "O" {
			break
		}
	}
	if first > 0 && toks[first-1] == ":" {
		last = len(toks) - 1
	}
	for i := first; i <= last; i++ {
		if tagged[i] == "SEP" {
			return
		}
	}
	for i := first; i <= last; i++ {
		tagged[i] = "PROMPT"
	}
}

func stretches(intent string, toks, tagged []string) {
	switch intent {
	case NewAgent:
		taskAfterColon(toks, tagged)
	case NewWorktree:
		oneNewName(toks, tagged)
		if slices.Contains(tagged, "WT") {
			taskAfterColon(toks, tagged)
		}
	}
	oneTask(toks, tagged)
}

func taskAfterColon(toks, tagged []string) {
	if slices.Contains(tagged, leadTag) {
		return
	}
	placed, asked := false, false
	for i, tok := range toks {
		if tok == ":" && placed && asked && i+1 < len(toks) {
			for k := i + 1; k < len(toks); k++ {
				if tagged[k] == "SEP" {
					return
				}
			}
			for k := i + 1; k < len(toks); k++ {
				tagged[k] = "PROMPT"
			}
			return
		}
		placed = placed || tagged[i] == "SPACE" || tagged[i] == "WT"
		asked = asked || tagged[i] == "O"
	}
}

var nameEdges = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`: , ; ! ? named called name as into worktree worktrees branch branches
		new a an the my me please create make add start spin up set fire kick off checkout fork give get
		i need want can could would you it this let's lets do run launch boot bring for with using from based on in at
		of inside within under to and then plus also
		nazwany nazwie nazwą jako nowy nowa nowe nową nowego worktree'a gałąź galaz gałęzi zrób zrob utwórz
		utworz stwórz stworz nazwij dodaj daj załóż zaloz w we na z ze od do dla oraz potem bazie o`) {
		nameEdges[w] = true
	}
}

var newNameLead = map[string]bool{"named": true, "called": true, "branch": true, "as": true, "into": true, "nazwany": true, "nazwie": true, "jako": true}

var pastName = map[string]bool{":": true, ",": true, "in": true, "inside": true, "within": true, "from": true, "off": true, "on": true, "based": true, "with": true, "to": true, "for": true, "and": true, "w": true, "z": true, "na": true}

func nameAfterWorktree(toks, tagged []string) (first, last int) {
	for i := 0; i+1 < len(toks); i++ {
		if strings.ToLower(toks[i]) != "worktree" {
			continue
		}
		end := i + 1
		for end < len(toks) && unnamed(tagged[end]) && !nameEdges[strings.ToLower(toks[end])] {
			end++
		}
		if n := end - i - 1; n >= 1 && n <= 3 && (end == len(toks) || pastName[strings.ToLower(toks[end])]) {
			return i + 1, end - 1
		}
	}
	return -1, -1
}

func unnamed(tag string) bool { return tag == "O" || tag == "BASE" || tag == "PROMPT" }

func oneNewName(toks, tagged []string) {
	edge := func(i int) bool { return nameEdges[strings.ToLower(toks[i])] }
	first, last := -1, -1
	for i, tag := range tagged {
		if tag == "WT" {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		for i := 0; i+1 < len(toks); i++ {
			if newNameLead[strings.ToLower(toks[i])] && tagged[i+1] != "SPACE" && tagged[i+1] != "SEP" && !edge(i+1) {
				first, last = i+1, i+1
				break
			}
		}
		if first < 0 {
			first, last = nameAfterWorktree(toks, tagged)
		}
		if first < 0 {
			return
		}
	}
	for i := first; i <= last; i++ {
		if strings.ContainsAny(toks[i], "-_/") {
			return
		}
	}
	for k := 1; k <= 3 && first-k > 0; k++ {
		if tagged[first-k] != "O" || edge(first-k) {
			break
		}
		if edge(first - k - 1) {
			first -= k
			break
		}
	}
	for last+1 < len(toks) && unnamed(tagged[last+1]) && !edge(last+1) {
		last++
	}
	for i := first; i <= last; i++ {
		if tagged[i] == "WT" || !edge(i) && unnamed(tagged[i]) {
			tagged[i] = "WT"
		}
	}
}

func (t *tagger) spans(w World, sentence string) []Span {
	intent, toks, tagged := t.readFrom(w, sentence, 2)
	if tagged == nil {
		return nil
	}
	stretches(intent, toks, tagged)
	kinds := map[string]string{"SPACE": SpanSpace, "WT": SpanWorktree, "BASE": SpanBase, "PROMPT": SpanTask, "SEP": SpanJoin, "AGE": SpanAge}
	off := len(sentence) - len(strings.TrimLeft(sentence, " \t\n"))
	var out []Span
	for i, at := range wordRe.FindAllStringIndex(strings.TrimSpace(sentence), -1) {
		if i >= len(toks) {
			break
		}
		k := kinds[tagged[i]]
		if k == "" {
			continue
		}
		start, end := off+at[0], off+at[1]
		if n := len(out); n > 0 && out[n-1].Kind == k && k != SpanJoin && strings.TrimSpace(sentence[out[n-1].End:start]) == "" {
			out[n-1].End = end
			continue
		}
		out = append(out, Span{Start: start, End: end, Kind: k})
	}
	return out
}

type Part struct {
	Q       string `json:"q"`
	Call    Call   `json:"call"`
	Problem string `json:"problem,omitempty"`
	InNew   bool   `json:"inNew,omitempty"`
	from    int
}

func (t *tagger) several(w World, sentence string) []Part {
	_, toks, tagged := t.readFrom(w, sentence, 2)
	text, at := typed(sentence), wordRe.FindAllStringIndex(strings.TrimSpace(sentence), -1)
	off := len(sentence) - len(strings.TrimLeft(sentence, " \t\n"))
	var texts []string
	var froms []int
	first := -1
	for i := 0; i <= len(toks); i++ {
		if i < len(toks) && (tagged == nil || tagged[i] != "SEP") {
			if first < 0 {
				first = i
			}
			continue
		}
		if first >= 0 {
			texts, froms = append(texts, text(first, i-1)), append(froms, off+at[first][0])
			first = -1
		}
	}
	raw := make([]Call, len(texts))
	placed := make([]bool, len(texts))
	for i, q := range texts {
		raw[i] = t.predictPart(w, q, 1, true)
		placed[i] = raw[i].Space != "" || raw[i].Worktree != ""
	}
	out := make([]Part, len(texts))
	for i, q := range texts {
		c := raw[i]
		creates := (c.Action == "new_agent" || c.Action == "new_shell") && !placed[i] && !hereRe.MatchString(withoutTask(q, c.Prompt))
		if creates && i > 0 && raw[i-1].Action == "new_worktree" {
			res, problem := resolve(w, sentence, c)
			out[i] = Part{Q: q, Call: res, Problem: problem, InNew: true, from: froms[i]}
			continue
		}
		if creates {
			from := -1
			for j := i + 1; j < len(texts) && from < 0; j++ {
				if placed[j] && raw[j].Action != "new_worktree" {
					from = j
				}
			}
			for j := i - 1; j >= 0 && from < 0; j-- {
				if placed[j] && raw[j].Action != "new_worktree" {
					from = j
				}
			}
			if from >= 0 {
				c.Space, c.Worktree = raw[from].Space, raw[from].Worktree
				q += " (" + strings.TrimSpace(raw[from].Space+" "+raw[from].Worktree) + ")"
			}
		}
		res, problem := resolve(w, sentence, c)
		out[i] = Part{Q: q, Call: res, Problem: problem, from: froms[i]}
	}
	return out
}
