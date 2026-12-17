package docs

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	k1           = 1.2
	maxPerPage   = 2
	floor        = 0.12
	snippetWords = 32
	DefaultLimit = 6
	MaxLimit     = 20
)

type field int

const (
	fHeading field = iota
	fCode
	fTrail
	fTitle
	fBody
	nFields
)

var (
	weights = [nFields]float64{fHeading: 4, fCode: 1.5, fTrail: 1.2, fTitle: 1, fBody: 1}
	norms   = [nFields]float64{fHeading: 0.3, fCode: 0.5, fTrail: 0.3, fTitle: 0.3, fBody: 0.75}
)

type doc struct {
	page          *Page
	sec           int
	tf            [nFields]map[string]float64
	len           [nFields]float64
	text, heading string
}

type index struct {
	docs  []doc
	df    map[string]int
	avg   [nFields]float64
	vocab []string
	word  map[string]string
}

var codeBlock = regexp.MustCompile("(?s)```[^\\n]*\\n(.*?)```")

func newIndex(pages []*Page) *index {
	ix := &index{df: map[string]int{}, word: map[string]string{}}
	forms := map[string]map[string]int{}
	for _, p := range pages {
		for i, s := range p.Sections {
			d := doc{page: p, sec: i}
			for f := range d.tf {
				d.tf[f] = map[string]float64{}
			}
			body := s.Own
			heading := s.Heading
			if i == 0 {
				body = p.Description + "\n" + s.Own
				heading = ""
			}
			var code []string
			for _, m := range codeBlock.FindAllStringSubmatch(body, -1) {
				code = append(code, m[1])
			}
			for _, m := range codeSpan.FindAllStringSubmatch(body, -1) {
				code = append(code, m[1])
			}
			d.add(fHeading, heading)
			d.add(fCode, strings.Join(code, "\n"))
			d.add(fTrail, strings.Join(trailBelowTitle(s.Trail), "\n"))
			d.add(fTitle, p.Title)
			d.add(fBody, body)
			d.text = flat(heading + "\n" + body)
			d.heading = flat(heading)
			if i == 0 {
				d.heading = flat(p.Title)
			}
			ix.docs = append(ix.docs, d)
			for _, text := range []string{heading, body} {
				for _, t := range tokens(text) {
					if t.word == "" {
						continue
					}
					if forms[t.term] == nil {
						forms[t.term] = map[string]int{}
					}
					forms[t.term][t.word]++
				}
			}
		}
	}
	for t, ws := range forms {
		ix.word[t] = mostCommon(ws)
	}
	vocab := map[string]bool{}
	for _, d := range ix.docs {
		seen := map[string]bool{}
		for f := range d.tf {
			ix.avg[f] += d.len[f]
			for t := range d.tf[f] {
				if !seen[t] {
					seen[t] = true
					ix.df[t]++
				}
				if !strings.ContainsFunc(t, isJoiner) && len(t) >= 3 {
					vocab[t] = true
				}
			}
		}
	}
	for f := range ix.avg {
		ix.avg[f] = math.Max(ix.avg[f]/float64(len(ix.docs)), 1)
	}
	for t := range vocab {
		ix.vocab = append(ix.vocab, t)
	}
	slices.Sort(ix.vocab)
	return ix
}

func mostCommon(ws map[string]int) string {
	best := ""
	for w, n := range ws {
		if best == "" || n > ws[best] || n == ws[best] && w < best {
			best = w
		}
	}
	return best
}

func trailBelowTitle(trail []string) []string {
	if len(trail) > 0 {
		return trail[1:]
	}
	return nil
}

func (d *doc) add(f field, text string) {
	for _, t := range tokens(text) {
		d.tf[f][t.term] += t.weight
		d.len[f] += t.weight
	}
}

func (ix *index) idf(t string) float64 {
	n, df := float64(len(ix.docs)), float64(ix.df[t])
	return math.Log(1 + (n-df+0.5)/(df+0.5))
}

func (ix *index) bm25(d *doc, t string) float64 {
	tf := 0.0
	for f := range d.tf {
		if n := d.tf[f][t]; n > 0 {
			tf += weights[f] * n / (1 - norms[f] + norms[f]*d.len[f]/ix.avg[f])
		}
	}
	if tf == 0 {
		return 0
	}
	return ix.idf(t) * tf / (k1 + tf)
}

type group struct {
	word string
	alts map[string]float64
}

type Hit struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	URL        string `json:"url"`
	Snippet    string `json:"snippet"`
	MoreOnPage int    `json:"more_on_page,omitempty"`
}

type Results struct {
	Hits []Hit  `json:"results"`
	Note string `json:"note,omitempty"`
}

var ErrEmptyQuery = errors.New("give query: a few words, a setting's key, a tool's name, a label or a message as bento shows it")

func (l *Library) Search(query string, limit int) (Results, error) {
	switch {
	case limit <= 0:
		limit = DefaultLimit
	case limit > MaxLimit:
		limit = MaxLimit
	}
	phrases, rest := quoted(query)
	groups := l.index.groups(rest + " " + strings.Join(phrases, " "))
	if len(groups) == 0 && len(phrases) == 0 {
		return Results{}, ErrEmptyQuery
	}
	var notes []string
	for i := range groups {
		if n := l.index.expand(&groups[i]); n != "" {
			notes = append(notes, n)
		}
	}
	whole := flat(strings.ReplaceAll(query, `"`, ""))
	type scored struct {
		d     *doc
		score float64
	}
	var all []scored
	for i := range l.index.docs {
		d := &l.index.docs[i]
		score, matched := 0.0, 0
		for _, g := range groups {
			gs := 0.0
			for t, w := range g.alts {
				gs += w * l.index.bm25(d, t)
			}
			if gs > 0 {
				matched++
			}
			score += gs
		}
		if len(groups) > 0 {
			score *= math.Pow(float64(matched)/float64(len(groups)), 1.5)
		}
		for _, p := range phrases {
			if strings.Contains(d.text, flat(p)) {
				score = (score + 1) * 2
			} else {
				score *= 0.3
			}
		}
		if strings.Count(whole, " ") >= 1 && strings.Contains(d.text, whole) {
			score *= 1.6
		}
		if whole != "" && d.heading == whole {
			score *= 2
		}
		if score > 0 {
			all = append(all, scored{d, score})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })

	var res Results
	if len(all) == 0 {
		res.Note = "Nothing in bento's docs matches. The docs are in English: try other words, a setting's key or a tool's name, or list_docs for every page."
		if len(notes) > 0 {
			res.Note = strings.Join(notes, "; ") + ". " + res.Note
		}
		return res, nil
	}
	top := all[0].score
	perPage := map[string]int{}
	at := map[string]int{}
	for _, s := range all {
		if s.score < top*floor {
			break
		}
		id := s.d.page.ID
		perPage[id]++
		if perPage[id] > maxPerPage {
			res.Hits[at[id]].MoreOnPage++
			continue
		}
		if len(res.Hits) >= limit {
			continue
		}
		at[id] = len(res.Hits)
		res.Hits = append(res.Hits, l.hit(s.d, groups))
	}
	if len(notes) > 0 {
		res.Note = strings.Join(notes, "; ")
	}
	return res, nil
}

func quoted(q string) (phrases []string, rest string) {
	q = quotes.Replace(q)
	var b strings.Builder
	for {
		i := strings.IndexByte(q, '"')
		j := -1
		if i >= 0 {
			j = strings.IndexByte(q[i+1:], '"')
		}
		if j < 0 {
			b.WriteString(strings.ReplaceAll(q, `"`, " "))
			return phrases, b.String()
		}
		b.WriteString(q[:i] + " ")
		if p := strings.TrimSpace(q[i+1 : i+1+j]); p != "" {
			phrases = append(phrases, p)
		}
		q = q[i+j+2:]
	}
}

func (ix *index) groups(q string) []group {
	var out []group
	for _, w := range words(clean(q)) {
		g := group{word: w, alts: map[string]float64{}}
		if parts := strings.FieldsFunc(w, isJoiner); len(parts) > 1 {
			g.alts[w] = 1
			for _, p := range parts {
				if t := term(p); t != "" {
					g.alts[t] = math.Max(g.alts[t], 0.4)
				}
			}
		} else if t := term(w); t != "" {
			g.alts[t] = 1
		}
		if len(g.alts) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func (ix *index) expand(g *group) string {
	for t, w := range g.alts {
		for _, s := range synonymsOf(t) {
			if _, ok := g.alts[s]; !ok && ix.df[s] > 0 {
				g.alts[s] = w * 0.4
			}
		}
	}
	for t := range g.alts {
		if ix.df[t] > 0 {
			return ""
		}
	}
	var t string
	for alt, w := range g.alts {
		if w == 1 {
			t = alt
		}
	}
	if near := ix.nearest(t); near != "" {
		g.alts[near] = 0.7
		return fmt.Sprintf("the docs don't have %q: read as %q", g.word, cmp.Or(ix.word[near], near))
	}
	return ""
}

func (ix *index) nearest(t string) string {
	n := len([]rune(t))
	if n < 4 || strings.ContainsFunc(t, isJoiner) {
		return ""
	}
	most := 1
	if n >= 8 {
		most = 2
	}
	best, bestD := "", most+1
	for _, v := range ix.vocab {
		if abs(len(v)-len(t)) > most {
			continue
		}
		d := distance(t, v)
		if d < bestD || d == bestD && ix.df[v] > ix.df[best] {
			best, bestD = v, d
		}
	}
	if bestD > most {
		return ""
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (l *Library) hit(d *doc, groups []group) Hit {
	p := d.page
	s := p.Sections[d.sec]
	id, url := p.address(d.sec)
	title := p.Title
	if d.sec > 0 {
		title = strings.Join(append(slices.Clone(s.Trail), s.Heading), " › ")
	}
	body := s.Own
	if d.sec == 0 {
		body = p.Description + "\n" + s.Own
	}
	return Hit{ID: id, Title: title, Kind: p.Kind, URL: url, Snippet: snippet(body, groups)}
}

var (
	tableRule = regexp.MustCompile(`(?m)^\|?\s*:?-{3,}.*$`)
	linkText  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

func readable(md string) string {
	md = quotes.Replace(unescape(md))
	md = tableRule.ReplaceAllString(md, "")
	md = linkText.ReplaceAllString(md, "$1")
	md = strings.NewReplacer("```yaml", "", "```", "", "**", "", "|", " · ", "\\<", "<", "\\~", "~", "\\_", "_").Replace(md)
	return md
}

func snippet(body string, groups []group) string {
	ws := strings.Fields(readable(body))
	if len(ws) == 0 {
		return ""
	}
	hits := make([]int, len(ws))
	for i, w := range ws {
		hits[i] = -1
		ts := tokens(w)
		for gi, g := range groups {
			for _, t := range ts {
				if _, ok := g.alts[t.term]; ok {
					hits[i] = gi
				}
			}
		}
	}
	best, bestN := 0, -1
	for start := 0; start < len(ws); start++ {
		seen := map[int]bool{}
		for i := start; i < min(start+snippetWords, len(ws)); i++ {
			if hits[i] >= 0 {
				seen[hits[i]] = true
			}
		}
		if len(seen) > bestN {
			best, bestN = start, len(seen)
		}
		if start+snippetWords >= len(ws) {
			break
		}
	}
	start := best
	for back := 0; back < 6 && start > 0 && !strings.HasSuffix(ws[start-1], "."); back++ {
		start--
	}
	end := min(start+snippetWords, len(ws))
	out := strings.Join(ws[start:end], " ")
	if start > 0 {
		out = "… " + out
	}
	if end < len(ws) {
		out += " …"
	}
	return out
}
