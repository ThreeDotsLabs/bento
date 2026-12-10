package said

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type signOff struct {
	name string
	line *regexp.Regexp
	fact bool
	hint bool
}

type mark struct {
	name string
	line *regexp.Regexp
	rank int
	last bool
	next bool
}

const (
	crash    = 0
	specific = 1
	marked   = 2
)

var signOffs = slices.Concat(dockerSignOffs, gitSignOffs, buildSignOffs, systemSignOffs, limaSignOffs, miseSignOffs, runtimeSignOffs)

var marks = slices.Concat(runtimeMarks, gitMarks, buildMarks, dockerMarks, systemMarks, limaMarks, miseMarks, errorMarks)

var errorMarks = []mark{
	{name: "error:", line: regexp.MustCompile(`^error(\[\w+\])?: `), rank: marked},
	{name: "fatal:", line: regexp.MustCompile(`^fatal: `), rank: marked},
	{name: "ERROR", line: regexp.MustCompile(`^(ERROR|FATAL)(:| )`), rank: marked},
	{name: "an exception's name", line: regexp.MustCompile(`^(\w+\.)*\w*(Error|Exception): `), rank: marked},
	{name: "a file's line", line: regexp.MustCompile(`^[\w./~-]*[\w-]\.\w+:\d+(:\d+)?: \S`), rank: marked},
	{name: "a component's error", line: regexp.MustCompile(`^\[[^\]]+\] (error|ERROR|fatal|FATAL)(:| )`), rank: marked},
	{name: "permission denied", line: regexp.MustCompile(`(?i)permission denied`), rank: marked},
}

func Why(out string) string {
	why, _ := pick(Lines(end(out)))
	return why
}

func WhyAt(out string) (string, int) {
	read := Lines(end(out))
	why, at := pick(read)
	if at < 0 {
		return why, at
	}
	return why, at + len(Lines(out)) - len(read)
}

func pick(read []string) (string, int) {
	var kept, facts, hints []string
	var indents, keptAt, factsAt, hintsAt []int
	for i, l := range read {
		t := unframe(strings.TrimSpace(l))
		indent := indentOf(l) + indentOf(t)
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if s, ok := saysNothing(t); ok {
			switch {
			case s.fact:
				facts, factsAt = append(facts, t), append(factsAt, i)
			case s.hint:
				hints, hintsAt = append(hints, t), append(hintsAt, i)
			}
			continue
		}
		kept, indents, keptAt = append(kept, t), append(indents, indent), append(keptAt, i)
	}
	head := heads(indents)
	if l, i, ok := lastCause(kept, head); ok {
		return bare(l), keptAt[i]
	}
	if i, ok := markedLine(kept, head); ok {
		return bare(kept[i]), keptAt[i]
	}
	if len(kept) > 0 {
		last := len(kept) - 1
		for head[last] >= 0 && !strings.HasSuffix(kept[head[last]], ":") {
			last = head[last]
		}
		return bare(kept[last]), keptAt[last]
	}
	if len(facts) > 0 {
		return bare(facts[0]), factsAt[0]
	}
	if w := firstSentence(hints); w != "" {
		return w, hintsAt[0]
	}
	return "", -1
}

func firstSentence(advice []string) string {
	var words []string
	for _, l := range advice {
		l = strings.TrimSpace(strings.TrimPrefix(l, "hint:"))
		if l == "" {
			break
		}
		words = append(words, l)
	}
	s := strings.Join(words, " ")
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}

var causedBy = regexp.MustCompile(`^Caused by:\s*`)

var numbered = regexp.MustCompile(`^\d+: `)

func lastCause(lines []string, head []int) (string, int, bool) {
	at := -1
	for i, l := range lines {
		if causedBy.MatchString(l) {
			at = i
		}
	}
	if at < 0 {
		return "", 0, false
	}
	if rest := causedBy.ReplaceAllString(lines[at], ""); rest != "" {
		return rest, at, true
	}
	var under []int
	for i := at + 1; i < len(lines) && head[i] == at; i++ {
		under = append(under, i)
	}
	switch {
	case len(under) == 0:
		return "", 0, false
	case numbered.MatchString(lines[under[len(under)-1]]):
		last := under[len(under)-1]
		return numbered.ReplaceAllString(lines[last], ""), last, true
	}
	return lines[under[0]], under[0], true
}

func indentOf(l string) int {
	n := 0
	for _, c := range l {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func heads(indents []int) []int {
	head := make([]int, len(indents))
	var open []int
	for i, in := range indents {
		for len(open) > 0 && indents[open[len(open)-1]] >= in {
			open = open[:len(open)-1]
		}
		head[i] = -1
		if len(open) > 0 {
			head[i] = open[len(open)-1]
		}
		open = append(open, i)
	}
	return head
}

func WhyOr(out string, err error) string {
	if w := Why(out); w != "" {
		return w
	}
	return Of(err)
}

func Lines(out string) []string {
	var lines []string
	inKey := false
	for out != "" {
		var raw string
		raw, out, _ = strings.Cut(out, "\n")
		l, ok := readLine(raw)
		if !ok {
			continue
		}
		switch {
		case inKey && keyBodyLine(l):
			if lines[len(lines)-1] != Hidden {
				lines = append(lines, Hidden)
			}
			continue
		case keyBegin.MatchString(raw) && !keyEnd.MatchString(raw):
			inKey = true
			lines = append(lines, l)
			continue
		case !inKey && keyEnd.MatchString(raw) && !keyBegin.MatchString(raw):
			n := len(lines)
			for n > 0 && keyBodyLine(lines[n-1]) {
				n--
			}
			if n < len(lines) {
				lines = append(lines[:n], Hidden)
			}
		}
		inKey = false
		lines = append(lines, l)
	}
	return lines
}

const maxKeyLines = 256

func keyBodyLine(l string) bool {
	l = strings.TrimSpace(l)
	if l == "" {
		return false
	}
	if l == Hidden || strings.HasPrefix(l, "Proc-Type:") || strings.HasPrefix(l, "DEK-Info:") {
		return true
	}
	for i := 0; i < len(l); i++ {
		c := l[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=') {
			return false
		}
	}
	return true
}

const maxLine = 2000

func readLine(l string) (string, bool) {
	l = strings.TrimRight(l, "\r")
	if i := strings.LastIndexByte(l, '\r'); i >= 0 {
		l = l[i+1:]
	}
	l, _ = cutAt(l, 4*maxLine)
	l = escapes.ReplaceAllString(l, "")
	if notText(l) {
		return "", false
	}
	l = strings.TrimRightFunc(strings.Map(printable, l), isSpace)
	if strings.TrimSpace(l) == "" {
		return "", false
	}
	l = Scrub(l)
	if c, cut := cutAt(l, maxLine); cut {
		l = strings.TrimRightFunc(c, isSpace) + "…"
	}
	return l, true
}

func cutAt(l string, n int) (string, bool) {
	if len(l) <= n {
		return l, false
	}
	for n > 0 && !utf8.RuneStart(l[n]) {
		n--
	}
	return l[:n], true
}

func notText(l string) bool {
	bad := 0
	for i := 0; i < len(l); {
		r, n := utf8.DecodeRuneInString(l[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			bad++
		case r < ' ' && r != '\t', r >= 0x7f && r <= 0x9f:
			bad += n
		}
		i += n
	}
	return bad > 0 && bad*4 >= len(l)
}

const readWindow = 64 << 10

func end(out string) string {
	out = strings.TrimRightFunc(out, func(r rune) bool { return r == '\n' || r == '\r' || isSpace(r) })
	if len(out) <= readWindow {
		return out
	}
	cut := len(out) - readWindow
	if i := strings.IndexByte(out[cut:], '\n'); i >= 0 {
		return out[cut+i+1:]
	}
	return out[strings.LastIndexByte(out[:cut], '\n')+1:]
}

func Tail(out string, n int) string {
	if n <= 0 {
		return ""
	}
	var rev []string
	hidden := 0
	for end := len(out); end > 0 && len(rev) < n; {
		start := strings.LastIndexByte(out[:end], '\n') + 1
		raw := out[start:end]
		end = max(start-1, 0)
		l, ok := readLine(raw)
		if !ok {
			continue
		}
		switch {
		case hidden > 0 && !keyBegin.MatchString(raw) && keyBodyLine(l) && hidden <= maxKeyLines:
			hidden++
			continue
		case hidden > 0:
			hidden = 0
		case keyEnd.MatchString(raw) && !keyBegin.MatchString(raw):
			rev = append(rev, l, Hidden)
			hidden = 1
			continue
		}
		rev = append(rev, l)
	}
	if len(rev) > n {
		rev = rev[:n]
	}
	slices.Reverse(rev)
	return strings.Join(rev, "\n")
}

var escapes = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[()][0-9A-Za-z]|\x1b[@-Z\\\\^_=>78]")

func printable(r rune) rune {
	if r < ' ' && r != '\t' || r == 0x7f {
		return -1
	}
	return r
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' }

var stepTime = regexp.MustCompile(`^((#\d+ )?\d+\.\d{3}|#\d+ \d+\.\d)(\s|$)`)

var stepError = regexp.MustCompile(`^#\d+ ERROR\b`)

var journalLine = regexp.MustCompile(`^[A-Z][a-z]{2} [ \d]\d \d{2}:\d{2}:\d{2} \S+ [^:\s]+(\[\d+\])?: `)

func unframe(l string) string {
	if loc := stepTime.FindStringIndex(l); loc != nil {
		return l[loc[1]:]
	}
	if stepError.MatchString(l) {
		_, rest, _ := strings.Cut(l, " ")
		return rest
	}
	if loc := journalLine.FindStringIndex(l); loc != nil {
		return l[loc[1]:]
	}
	if inner, ok := strings.CutPrefix(l, "│"); ok {
		return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(inner), "│"))
	}
	return l
}

func saysNothing(l string) (signOff, bool) {
	for _, s := range signOffs {
		if s.line.MatchString(l) {
			return s, true
		}
	}
	return signOff{}, false
}

var tiers = []struct {
	rank int
	weak bool
}{{crash, false}, {specific, false}, {marked, false}, {marked, true}}

func markedLine(lines []string, head []int) (int, bool) {
	weakAt, markedAt := make([]bool, len(lines)), make([]bool, len(lines))
	for i, l := range lines {
		weakAt[i], markedAt[i] = weak(l), isMarked(l)
	}
	detail := func(i int) bool {
		for h := head[i]; h >= 0; h = head[h] {
			if markedAt[h] {
				return true
			}
		}
		return false
	}
	for _, tier := range tiers {
		at, by := -1, mark{}
		for _, m := range marks {
			if m.rank != tier.rank {
				continue
			}
			i := find(lines, m, func(i int) bool { return weakAt[i] == tier.weak && !detail(i) })
			if i >= 0 && (at < 0 || i < at) {
				at, by = i, m
			}
		}
		if at < 0 {
			continue
		}
		if by.next && strings.HasSuffix(lines[at], ":") && at+1 < len(lines) {
			return at + 1, true
		}
		return at, true
	}
	return 0, false
}

func isMarked(l string) bool {
	for _, m := range marks {
		if m.line.MatchString(l) {
			return true
		}
	}
	return false
}

var failurePhrase = regexp.MustCompile(`(?i)permission denied|no such file or directory`)

var warningLine = regexp.MustCompile(`^(warning|WARNING|WARN|W)(:|\s)|^\S+: warning: |\blevel=warn(ing)?\b|^\[WARN(ING)?\] `)

func weak(l string) bool {
	if !failurePhrase.MatchString(l) {
		return false
	}
	if warningLine.MatchString(l) {
		return true
	}
	located := false
	for _, m := range marks {
		if !m.line.MatchString(l) {
			continue
		}
		switch m.name {
		case "a file's line":
			located = true
		case "permission denied":
		default:
			return false
		}
	}
	return located
}

func find(lines []string, m mark, may func(int) bool) int {
	at := -1
	for i, l := range lines {
		if may(i) && m.line.MatchString(l) {
			if !m.last {
				return i
			}
			at = i
		}
	}
	return at
}

func bare(l string) string {
	for _, strip := range []func(string) string{logrusMsg, miseLevel, opLevel} {
		l = strip(l)
	}
	return strings.TrimSpace(l)
}
