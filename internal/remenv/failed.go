package remenv

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Failed struct {
	Sentence string
	By       string
	Line     string
	Ended    string
	Output   string
	Err      error
}

func FailedBy(sentence, program, out string, err error) *Failed {
	f := &Failed{Sentence: sentence, By: program, Line: Line(said.Why(out), MaxDetail), Output: KeptOutput(out), Err: err}
	if f.Line == "" && err != nil {
		f.Ended = said.Of(err)
	}
	return f
}

func (f *Failed) Error() string {
	s := f.Said()
	switch {
	case s == "":
		return f.Sentence
	case f.Sentence == "":
		return s
	}
	return f.Sentence + " " + s
}

func FailedOfWords(words string) *Failed {
	words = strings.TrimSpace(words)
	for i := 0; ; {
		j := strings.Index(words[i:], " said: ")
		if j < 0 {
			return &Failed{Sentence: words}
		}
		j += i
		head := words[:j]
		k := strings.LastIndexAny(head, " \n")
		by := head[k+1:]
		sentence := strings.TrimSpace(head[:k+1])
		if by != "" && !strings.ContainsAny(by, ".,:;") && (sentence == "" || strings.HasSuffix(sentence, ".")) {
			return &Failed{Sentence: sentence, By: by, Line: words[j+len(" said: "):]}
		}
		i = j + 1
	}
}

func (f *Failed) Unwrap() error { return f.Err }

func (f *Failed) Said() string {
	switch {
	case f.By == "":
		return ""
	case f.Line != "":
		return f.By + " said: " + f.Line
	case f.Ended != "":
		return f.By + " " + strings.TrimPrefix(f.Ended, "it ") + " and said nothing."
	}
	return ""
}

func KeptOutput(out string) string {
	if len(out) <= MaxOutput {
		return out
	}
	cut := out[len(out)-MaxOutput:]
	if i := strings.IndexByte(cut, '\n'); i >= 0 && i < len(cut)-1 {
		cut = cut[i+1:]
	}
	return cut
}

const (
	ChecksReportedNothing = "The checks ran and reported nothing."
	ChecksSaidNothing     = "the checks said nothing"
)

func After(sentence string, err error) string {
	why := said.Of(err)
	if why == "" {
		return sentence + "."
	}
	if r := why[0]; (r >= 'A' && r <= 'Z') || strings.HasPrefix(why, "bento ") {
		return sentence + ". " + why
	}
	return sentence + ": " + why
}

func ImageName(tag string) string {
	if strings.HasPrefix(tag, "bento/sandbox-packages:") {
		return "the space's packages"
	}
	return "the sandbox's image"
}

func Capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func OlderServer(there, carried uint64) string {
	return fmt.Sprintf("bento's server there is older than this bento carries (revision %d, this one %d).", there, carried)
}
