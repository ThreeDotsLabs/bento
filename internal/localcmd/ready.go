package localcmd

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const ReadyWithChanges float32 = 0.81

type ReadyReader struct {
	v     *VerdictReader
	vocab map[uint32]bool
}

//go:embed ready.q8
var readyWeights []byte

var builtInReady = sync.OnceValues(func() (*ReadyReader, error) {
	r, err := loadReady(readyWeights)
	if err != nil {
		return nil, fmt.Errorf("localcmd: the built-in reader of finished tasks: %w", err)
	}
	return r, nil
})

func NewReadyReader() (*ReadyReader, error) { return builtInReady() }

func (r *ReadyReader) Read(message string) float32 {
	words := r.tokens(message)
	if len(words) == 0 {
		return 0
	}
	return float32(r.v.probs(words)[0])
}

const (
	readyMagic   = "bntready"
	readyVersion = 1
)

func loadReady(raw []byte) (*ReadyReader, error) {
	short := errors.New("the weights are cut short")
	if len(raw) < len(readyMagic) {
		return nil, short
	}
	if string(raw[:len(readyMagic)]) != readyMagic {
		return nil, errors.New("not a file of these weights")
	}
	raw = raw[len(readyMagic):]
	next := func(n int) []byte {
		if n > len(raw) {
			return nil
		}
		out := raw[:n]
		raw = raw[n:]
		return out
	}
	number := binary.LittleEndian.Uint32
	version := next(4)
	if version == nil {
		return nil, short
	}
	if v := number(version); v != readyVersion {
		return nil, fmt.Errorf("the weights are version %d, this reads version %d", v, readyVersion)
	}
	head := next(5 * 4)
	if head == nil {
		return nil, short
	}
	var size [5]int
	for i := range size {
		size[i] = int(number(head[4*i:]))
		if size[i] < 1 || size[i] > 1<<20 {
			return nil, fmt.Errorf("the weights have a size of %d", size[i])
		}
	}
	buckets, dim, hid, classes := size[0], size[1], size[2], size[3]
	crcs := next(4 * size[4])
	if crcs == nil {
		return nil, short
	}
	vocab := make(map[uint32]bool, size[4])
	for i := range size[4] {
		vocab[number(crcs[4*i:])] = true
	}
	cut := false
	table := func(rows, cols int) []float32 {
		scales, weights := next(4*rows), next(rows*cols)
		if cut = cut || scales == nil || weights == nil; cut {
			return nil
		}
		out := make([]float32, len(weights))
		for i, b := range weights {
			out[i] = float32(int8(b)) * math.Float32frombits(number(scales[i/cols*4:]))
		}
		return out
	}
	layer := func() gru {
		return gru{in: dim, hid: hid, wih: table(3*hid, dim), whh: table(3*hid, hid), bih: table(1, 3*hid), bhh: table(1, 3*hid)}
	}
	t := &tagger{buckets: buckets, vownB: buckets, vownD: dim, vhid: hid, verdicts: make([]string, classes)}
	t.vown = table(buckets, dim)
	t.vfwd, t.vbwd = layer(), layer()
	t.verdictW, t.verdictB = table(classes, 4*hid), table(1, classes)
	if cut {
		return nil, short
	}
	if len(raw) > 0 {
		return nil, errors.New("bytes left over after the weights")
	}
	return &ReadyReader{v: &VerdictReader{t: t}, vocab: vocab}, nil
}

const (
	codeMark    = "‹code›"
	numberMark  = "‹n›"
	rareMark    = "‹rare›"
	linkMark    = "‹link›"
	emailMark   = "‹email›"
	tokenMark   = "‹token›"
	addressMark = "‹address›"
	nameMark    = "‹name›"
)

const (
	readyPunct = ":,;!?.…"
	readyStrip = "\"'\u201c\u201d\u201e\u2019\u2018[]{}<>«»-–—•→#|/\\~+=%$&^"
	readyCode  = "/\\~@_=<>{}[]$#%&^|+"
)

var (
	pythonSpaces = strings.NewReplacer("\x1c", " ", "\x1d", " ", "\x1e", " ", "\x1f", " ")

	emailRe   = regexp.MustCompile(`[\p{L}\p{N}_.+-]+@[\p{L}\p{N}_-]+(?:\.[\p{L}\p{N}_-]+)+`)
	linkRe    = regexp.MustCompile(`https?://[^ ]+`)
	homeRe    = regexp.MustCompile("(?:/Users|/home)/[^/ `'\"]+")
	addressRe = regexp.MustCompile(`^\p{Nd}{1,3}(?:\.\p{Nd}{1,3}){3}`)
	secretRe  = regexp.MustCompile(`^(?:sk|pk|ghp|gho|ghs|github_pat|glpat|xox[abp])[-_][A-Za-z0-9_-]{12,}`)
	longRe    = regexp.MustCompile(`[A-Za-z0-9_+/=-]{32,}`)
	tickRe    = regexp.MustCompile("`[^`\n]*`")
	camelRe   = regexp.MustCompile(`[a-ząćęłńóśźż][A-ZĄĆĘŁŃÓŚŹŻ]`)
	markRe    = regexp.MustCompile("‹(?:code|n|rare|link|email|token|address|name)›")
)

var otherDigits = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0xb2, Hi: 0xb3, Stride: 1}, {Lo: 0xb9, Hi: 0xb9, Stride: 1},
		{Lo: 0x1369, Hi: 0x1371, Stride: 1}, {Lo: 0x19da, Hi: 0x19da, Stride: 1},
		{Lo: 0x2070, Hi: 0x2070, Stride: 1}, {Lo: 0x2074, Hi: 0x2079, Stride: 1},
		{Lo: 0x2080, Hi: 0x2089, Stride: 1}, {Lo: 0x2460, Hi: 0x2468, Stride: 1},
		{Lo: 0x2474, Hi: 0x247c, Stride: 1}, {Lo: 0x2488, Hi: 0x2490, Stride: 1},
		{Lo: 0x24ea, Hi: 0x24ea, Stride: 1}, {Lo: 0x24f5, Hi: 0x24fd, Stride: 1},
		{Lo: 0x24ff, Hi: 0x24ff, Stride: 1}, {Lo: 0x2776, Hi: 0x277e, Stride: 1},
		{Lo: 0x2780, Hi: 0x2788, Stride: 1}, {Lo: 0x278a, Hi: 0x2792, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x10a40, Hi: 0x10a43, Stride: 1}, {Lo: 0x10e60, Hi: 0x10e68, Stride: 1},
		{Lo: 0x11052, Hi: 0x1105a, Stride: 1}, {Lo: 0x1f100, Hi: 0x1f10a, Stride: 1},
	},
	LatinOffset: 2,
}

func (r *ReadyReader) tokens(message string) []string {
	text := scrub(focus(pythonSpaces.Replace(message)))
	text = tickRe.ReplaceAllString(text, " "+codeMark+" ")
	var out []string
	for _, tok := range verdictWordRe.FindAllString(text, -1) {
		s := shape(tok)
		switch {
		case s == "":
			continue
		case s == nameMark:
			s = rareMark
		case !isMark(s) && !strings.Contains(readyPunct, s) && !r.vocab[crc32.ChecksumIEEE([]byte(s))]:
			s = rareMark
		}
		if out = append(out, s); len(out) == verdictMaxWords {
			break
		}
	}
	return out
}

func scrub(s string) string {
	s = emailRe.ReplaceAllLiteralString(s, emailMark)
	s = linkRe.ReplaceAllLiteralString(s, linkMark)
	s = homeRe.ReplaceAllLiteralString(s, "~")
	s = replaceAtWords(s, addressRe, true, addressMark)
	s = replaceAtWords(s, secretRe, false, tokenMark)
	return replaceLong(s)
}

func replaceAtWords(s string, re *regexp.Regexp, whole bool, mark string) string {
	var out strings.Builder
	done := 0
	for i := 0; i < len(s); {
		if wordEdge(s, i) {
			if m := re.FindStringIndex(s[i:]); m != nil && (!whole || wordEdge(s, i+m[1])) {
				out.WriteString(s[done:i] + mark)
				i += m[1]
				done = i
				continue
			}
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		i += n
	}
	return out.String() + s[done:]
}

func replaceLong(s string) string {
	var out strings.Builder
	done := 0
	for _, m := range longRe.FindAllStringIndex(s, -1) {
		from, to := m[0], m[1]
		for from < to && !wordEdge(s, from) {
			from++
		}
		for to > from && !wordEdge(s, to) {
			to--
		}
		if to-from >= 32 {
			out.WriteString(s[done:from] + tokenMark)
			done = to
		}
	}
	return out.String() + s[done:]
}

func wordEdge(s string, i int) bool {
	word := func(r rune, n int) bool {
		return n > 0 && (r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r))
	}
	return word(utf8.DecodeLastRuneInString(s[:i])) != word(utf8.DecodeRuneInString(s[i:]))
}

func isMark(s string) bool { return s != "" && markRe.FindString(s) == s }

func shape(tok string) string {
	if strings.Contains(readyPunct, tok) {
		return tok
	}
	core := strings.Trim(tok, readyStrip)
	if core == "" {
		return ""
	}
	if m := markRe.FindString(tok); m != "" {
		return m
	}
	digit := func(r rune) bool { return unicode.IsDigit(r) || unicode.Is(otherDigits, r) }
	switch {
	case strings.ContainsFunc(core, digit):
		return numberMark
	case strings.ContainsAny(core, readyCode) || camelRe.MatchString(core):
		return codeMark
	}
	return strings.ToLower(strings.ReplaceAll(core, "İ", "i\u0307"))
}
