package term

import (
	"strings"
	"time"
	"unicode"

	"github.com/dlclark/regexp2/v2"
)

type LinkKind int

const (
	LinkURL LinkKind = iota + 1
	LinkPath
	LinkHost
	LinkHyperlink
	LinkImage
	LinkHash
)

type Span struct {
	Row, StartCol, EndCol int
}

type Link struct {
	Text  string
	Kind  LinkKind
	Spans []Span
}

func (l Link) Contains(col, row int) bool {
	for _, s := range l.Spans {
		if s.Row == row && col >= s.StartCol && col <= s.EndCol {
			return true
		}
	}
	return false
}

const (
	urlSchemes                  = `https?://|mailto:|ftp://|file:|ssh:|git://|ssh://|tel:|magnet:|ipfs://|ipns://|gemini://|gopher://|news:`
	ipv6URLPattern              = `(?:\[[:0-9a-fA-F]+\](?::[0-9]+)?)`
	schemeURLChars              = `[\w\-.~:/?#@!$&*+,;=%]`
	pathChars                   = `[\w\-.~:\/?#@!$&*+;=%]`
	optionalBracketedWordSuffix = `(?:[\(\[]\w*[\)\]])?`
	noTrailingPunctuation       = `(?<![,.])`
	noTrailingColon             = `(?<!:)`
	dottedPathLookahead         = `(?=[\w\-.~:\/?#@!$&*+;=%]*\.)`
	nonDottedPathLookahead      = `(?![\w\-.~:\/?#@!$&*+;=%]*\.)`
	dottedPathSpaceSegments     = `(?:(?<!:) (?!\w+:\/\/)(?!\.{0,2}\/)(?!~\/)[\w\-.~:\/?#@!$&*+;=%]*[\/.])*`
	anyPathSpaceSegments        = `(?:(?<!:) (?!\w+:\/\/)(?!\.{0,2}\/)(?!~\/)[\w\-.~:\/?#@!$&*+;=%]+)*`

	schemeURLBranch = `(?:` + urlSchemes + `)` +
		`(?:` + ipv6URLPattern + `|` + schemeURLChars + `+` + optionalBracketedWordSuffix + `)+` +
		noTrailingPunctuation

	rootedOrRelativePathPrefix = `(?:\.\.\/|\.\/|(?<!\w)~\/|(?:[\w][\w\-.]*\/)*(?<!\w)\$[A-Za-z_]\w*\/|\.[\w][\w\-.]*\/|(?<![\w~\/])\/(?!\/))`
	rootedOrRelativePathBranch = rootedOrRelativePathPrefix +
		`(?:` +
		dottedPathLookahead + pathChars + `+` + dottedPathSpaceSegments + noTrailingColon +
		`|` +
		nonDottedPathLookahead + pathChars + `+` + anyPathSpaceSegments + noTrailingColon +
		`)`

	bareRelativePathPrefix = `(?<!\$\d*)(?<!\w)[\w][\w\-.]*\/`
	bareRelativePathBranch = dottedPathLookahead + bareRelativePathPrefix + pathChars + `+` + noTrailingColon

	ipv4Octet  = `(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)`
	ipv4Host   = ipv4Octet + `(?:\.` + ipv4Octet + `){3}`
	hostLabel  = `[A-Za-z0-9](?:[A-Za-z0-9\-]*[A-Za-z0-9])?`
	domainHost = `(?:` + hostLabel + `\.)+(?:` + hostTLDs + `|` + localTLDs + `)`
	hostBranch = `(?<![\w@.\-\/])` +
		`(?:` + ipv4Host + `|localhost(?=:\d|\/)|` + domainHost + `)` +
		`(?![\w\-@]|\.\w)` +
		`(?::\d{1,5}(?!\w))?` +
		`(?:[\/?#]` + schemeURLChars + `*` + optionalBracketedWordSuffix + `)?` +
		noTrailingPunctuation

	linkRegex = schemeURLBranch + `|` + rootedOrRelativePathBranch + `|` + hostBranch + `|` + bareRelativePathBranch
)

const hostTLDs = `com|org|net|edu|gov|io|dev|ai|app|co|me|pl|eu|de|uk|fr|es|it|nl|ch|se|cz|us|ca|au|jp|xyz|tech|cloud|page|blog|site|gg|tv|fm|ly`

const localTLDs = `local|localhost|internal|lan`

var (
	hostRE      = regexp2.MustCompile(`^(?:`+hostBranch+`)$`, regexp2.None)
	plainHostRE = regexp2.MustCompile(`^(?:`+ipv4Host+`|localhost|(?:`+hostLabel+`\.)+(?:`+localTLDs+`))(?:[:\/?#]|$)`, regexp2.None)
)

func HostURL(text string) string {
	if ok, _ := plainHostRE.MatchString(text); ok {
		return "http://" + text
	}
	return "https://" + text
}

var linkRE = func() *regexp2.Regexp {
	re := regexp2.MustCompile(linkRegex, regexp2.None)
	re.MatchTimeout = 50 * time.Millisecond
	return re
}()

var schemePrefixes = []string{"http://", "https://", "mailto:", "ftp://", "file:", "ssh:", "git://", "tel:", "magnet:", "ipfs://", "ipns://", "gemini://", "gopher://", "news:"}

type LinkMatch struct {
	Start, End int
	Text       string
	Kind       LinkKind
}

func MatchLinks(line string) []LinkMatch {
	var (
		out   []LinkMatch
		runes []rune
	)
	m, err := linkRE.FindStringMatch(line)
	for err == nil && m != nil {
		text, start := m.String(), m.RuneIndex
		if start > 0 && (text[0] == '/' || text[0] == '.') {
			if runes == nil {
				runes = []rune(line)
			}
			if elisionBefore(runes, start, text) {
				start--
				text = string(runes[start]) + text
			}
		}
		out = append(out, LinkMatch{Start: start, End: m.RuneIndex + m.RuneLength, Text: text, Kind: linkKind(text)})
		m, err = linkRE.FindNextMatch(m)
	}
	return out
}

func linkKind(text string) LinkKind {
	for _, s := range schemePrefixes {
		if strings.HasPrefix(text, s) {
			return LinkURL
		}
	}
	if ok, _ := hostRE.MatchString(text); ok {
		return LinkHost
	}
	return LinkPath
}

const hardWrapMargin = 1

func (l Link) Shows(snap Snapshot) bool {
	if len(l.Spans) == 0 {
		return false
	}
	var text strings.Builder
	for _, span := range l.Spans {
		if span.Row < 0 || span.Row >= snap.Rows {
			return false
		}
		for col := span.StartCol; col <= min(span.EndCol, snap.Cols-1); col++ {
			cell := snap.At(col, span.Row)
			switch {
			case cell.Continuation:
			case cell.Text == "":
				text.WriteByte(' ')
			default:
				text.WriteString(cell.Text)
			}
		}
	}
	return text.String() == l.Text
}

func FindLink(snap Snapshot, col, row int) (Link, bool) {
	l, ok, _, _ := FindLinks(snap, col, row)
	return l, ok
}

func FindCutPath(snap Snapshot, col, row int) (Link, bool) {
	_, _, cut, ok := FindLinks(snap, col, row)
	return cut, ok
}

func FindLinks(snap Snapshot, col, row int) (l Link, ok bool, cutPath Link, cutOK bool) {
	if r, own := cellRune(snap, col, row); own && !linkRune(r) && r != '…' {
		return Link{}, false, Link{}, false
	}
	return readLinks(snap, col, row)
}

func readLinks(snap Snapshot, col, row int) (l Link, ok bool, cutPath Link, cutOK bool) {
	for margin := 0; margin <= hardWrapMargin; margin++ {
		c, crosses, found := findLink(snap, col, row, snap.Cols-1-margin)
		switch {
		case !found || !crosses:
		case c.Kind == LinkURL:
			return c, true, Link{}, false
		case c.Kind == LinkPath && !cutOK:
			cutPath, cutOK = c, true
		}
	}
	l, _, ok = findLink(snap, col, row, -1)
	return l, ok, cutPath, cutOK
}

func findLink(snap Snapshot, col, row, cutCol int) (l Link, crosses, ok bool) {
	line, owners, cuts, at, ok := lineAt(snap, col, row, cutCol)
	if !ok || (cutCol >= 0 && len(cuts) == 0) {
		return Link{}, false, false
	}
	m, ok := linkMatchAt(line, at)
	if !ok {
		return Link{}, false, false
	}
	for _, cut := range cuts {
		crosses = crosses || (m.Start < cut && cut < m.End)
	}
	return linkOver(snap, owners, m.Start, m.End, m.Text, m.Kind), crosses, true
}

func FindWord(snap Snapshot, col, row int) (Link, bool) {
	line, owners, _, at, ok := lineAt(snap, col, row, -1)
	if !ok {
		return Link{}, false
	}
	runes := []rune(line)
	if at >= len(runes) || !wordRune(runes[at]) {
		return Link{}, false
	}
	start, end := at, at+1
	for start > 0 && wordRune(runes[start-1]) {
		start--
	}
	for end < len(runes) && wordRune(runes[end]) {
		end++
	}
	for end > start && (runes[end-1] == '.' || runes[end-1] == ':') {
		end--
	}
	text := string(runes[start:end])
	if at >= end || strings.Contains(text, "://") {
		return Link{}, false
	}
	return linkOver(snap, owners, start, end, text, LinkPath), true
}

const (
	hashMin = 7
	hashMax = 64
)

func FindHash(snap Snapshot, col, row int) (Link, bool) {
	line, owners, _, at, ok := lineAt(snap, col, row, -1)
	if !ok {
		return Link{}, false
	}
	runes := []rune(line)
	if at >= len(runes) || !hashWordRune(runes[at]) {
		return Link{}, false
	}
	start, end := at, at+1
	for start > 0 && hashWordRune(runes[start-1]) {
		start--
	}
	for end < len(runes) && hashWordRune(runes[end]) {
		end++
	}
	if n := end - start; n < hashMin || n > hashMax {
		return Link{}, false
	}
	for _, r := range runes[start:end] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return Link{}, false
		}
	}
	return linkOver(snap, owners, start, end, string(runes[start:end]), LinkHash), true
}

func hashWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./~+@:", r)
}

func lineAt(snap Snapshot, col, row, cutCol int) (text string, owners, cuts []int, at int, ok bool) {
	if col < 0 || row < 0 || col >= snap.Cols || row >= snap.Rows {
		return "", nil, nil, 0, false
	}
	joined := func(r int) bool {
		return snap.wrapped(r) || snap.hardWrapped(r, cutCol)
	}
	first, last := row, row
	for first > 0 && joined(first-1) {
		first--
	}
	for last+1 < snap.Rows && joined(last) {
		last++
	}
	var line strings.Builder
	line.Grow((last - first + 1) * snap.Cols)
	owners = make([]int, 0, (last-first+1)*snap.Cols)
	at = -1
	for r := first; r <= last; r++ {
		from, to := 0, snap.Cols-1
		if r > first && !snap.wrapped(r-1) {
			from, _ = snap.textBounds(r)
			cuts = append(cuts, len(owners))
		}
		if r < last && !snap.wrapped(r) {
			_, to = snap.textBounds(r)
		}
		for c := from; c <= to; c++ {
			cell := snap.At(c, r)
			pointer := r == row && c == col
			if cell.Continuation {
				if pointer {
					at = max(len(owners)-1, 0)
				}
				continue
			}
			if pointer {
				at = len(owners)
			}
			text := cell.Text
			if text == "" {
				text = " "
			}
			line.WriteString(text)
			for range text {
				owners = append(owners, r*snap.Cols+c)
			}
		}
	}
	if at < 0 {
		return "", nil, nil, 0, false
	}
	return line.String(), owners, cuts, at, true
}

func linkOver(snap Snapshot, owners []int, start, end int, text string, kind LinkKind) Link {
	l := Link{Text: text, Kind: kind}
	for _, cell := range owners[start:end] {
		r, c := cell/snap.Cols, cell%snap.Cols
		if n := len(l.Spans); n > 0 && l.Spans[n-1].Row == r {
			l.Spans[n-1].EndCol = c
			continue
		}
		l.Spans = append(l.Spans, Span{Row: r, StartCol: c, EndCol: c})
	}
	if last := &l.Spans[len(l.Spans)-1]; snap.At(last.EndCol+1, last.Row).Continuation {
		last.EndCol++
	}
	return l
}

func FindHyperlink(at func(col, row int) string, cols, rows, col, row int) (Link, bool) {
	if col < 0 || row < 0 || col >= cols || row >= rows {
		return Link{}, false
	}
	uri := at(col, row)
	if uri == "" {
		return Link{}, false
	}
	spansOf := func(r int) []Span {
		var out []Span
		for c := 0; c < cols; c++ {
			if at(c, r) != uri {
				continue
			}
			if n := len(out); n > 0 && out[n-1].EndCol == c-1 {
				out[n-1].EndCol = c
				continue
			}
			out = append(out, Span{Row: r, StartCol: c, EndCol: c})
		}
		return out
	}
	l := Link{Text: uri, Kind: LinkHyperlink, Spans: spansOf(row)}
	for r := row - 1; r >= 0; r-- {
		above := spansOf(r)
		if len(above) == 0 {
			break
		}
		l.Spans = append(above, l.Spans...)
	}
	for r := row + 1; r < rows; r++ {
		below := spansOf(r)
		if len(below) == 0 {
			break
		}
		l.Spans = append(l.Spans, below...)
	}
	return l, true
}

func (s Snapshot) wrapped(row int) bool {
	return row >= 0 && row < len(s.Wrapped) && s.Wrapped[row]
}

func (s Snapshot) hardWrapped(row, cutCol int) bool {
	if row < 0 || row+1 >= s.Rows || s.wrapped(row) {
		return false
	}
	indent, end := s.textBounds(row)
	if end < 0 || end != cutCol {
		return false
	}
	word := end
	for word > indent && !s.blank(word-1, row) {
		word--
	}
	next, nextEnd := s.textBounds(row + 1)
	if nextEnd < 0 || next < indent || next > word {
		return false
	}
	var rest strings.Builder
	for c := next; c <= nextEnd && !s.blank(c, row+1); c++ {
		rest.WriteString(s.At(c, row+1).Text)
	}
	for _, scheme := range schemePrefixes {
		if strings.HasPrefix(rest.String(), scheme) {
			return false
		}
	}
	for c := word; c <= end; c++ {
		if !linkText(s.At(c, row).Text) {
			return false
		}
	}
	return linkText(rest.String())
}

func (s Snapshot) textBounds(row int) (start, end int) {
	end = s.Cols - 1
	for end >= 0 && s.blank(end, row) {
		end--
	}
	if end < 0 {
		return 0, -1
	}
	for start < end && s.blank(start, row) {
		start++
	}
	return start, end
}

func (s Snapshot) blank(col, row int) bool {
	c := s.At(col, row)
	if c.Continuation {
		return false
	}
	switch c.Text {
	case "", " ":
		return true
	}
	return strings.TrimSpace(c.Text) == ""
}

func linkText(text string) bool {
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(`_-.~:/?#@!$&*+,;=%()[]`, r) {
			return false
		}
	}
	return true
}
