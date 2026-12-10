package agentrun

import (
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/paste"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const imageAttachWait = 10 * time.Second

const inputUpWait = 10 * time.Second

const imageAttachPoll = 15 * time.Millisecond

const wordsShowWait = 2 * time.Second

const wordsTail = 24

type promptTab interface {
	Write(p []byte) error
	Screen() term.Screen
	Modes() term.Modes
}

type typedPiece struct {
	words string
	path  string
	n     int
}

func typedPieces(text string, images []core.PromptImage, inside func(core.PromptImage) string, codex bool) []typedPiece {
	var out []typedPiece
	afterImage := false
	for _, p := range core.PromptPieces(text, images) {
		if p.Image != nil {
			out = append(out, typedPiece{path: inside(*p.Image), n: p.Image.N})
			afterImage = true
			continue
		}
		w := p.Text
		if codex && afterImage {
			w = strings.TrimPrefix(w, " ")
		}
		afterImage = false
		if w != "" {
			out = append(out, typedPiece{words: w})
		}
	}
	return out
}

func typePieces(t promptTab, pieces []typedPiece, sleep func(time.Duration), now func() time.Time) (missed []int, err error) {
	missed, err = pastePieces(t, pieces, sleep, now)
	if err != nil {
		return missed, err
	}
	return missed, t.Write([]byte("\r"))
}

func pastePieces(t promptTab, pieces []typedPiece, sleep func(time.Duration), now func() time.Time) (missed []int, err error) {
	waitInputUp(t, sleep, now)
	for _, p := range pieces {
		if p.path == "" {
			before := wordsShown(t.Screen(), p.words)
			if err := t.Write([]byte(paste.Bracketed(p.words))); err != nil {
				return missed, err
			}
			awaitWords(t, p.words, before, sleep, now)
			continue
		}
		before := attachedImages(t.Screen())
		if err := t.Write([]byte(paste.Bracketed(p.path))); err != nil {
			return missed, err
		}
		deadline := now().Add(imageAttachWait)
		for attachedImages(t.Screen()) <= before {
			if !now().Before(deadline) {
				missed = append(missed, p.n)
				break
			}
			sleep(imageAttachPoll)
		}
	}
	return missed, nil
}

func waitInputUp(t promptTab, sleep func(time.Duration), now func() time.Time) {
	deadline := now().Add(inputUpWait)
	for !t.Modes().BracketedPaste && now().Before(deadline) {
		sleep(imageAttachPoll)
	}
}

var escape = regexp.MustCompile(`\x1b\[[0-9;:?<=>]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[@-Z\\-_]`)

func awaitWords(t promptTab, words string, before int, sleep func(time.Duration), now func() time.Time) {
	deadline := now().Add(wordsShowWait)
	for wordsShown(t.Screen(), words) == before && now().Before(deadline) {
		sleep(imageAttachPoll)
	}
}

func wordsShown(sc term.Screen, words string) int {
	plain := escape.ReplaceAllString(string(sc.VT), "")
	n := strings.Count(plain, "[Pasted ")
	if tail := lastNonBlank(words, wordsTail); tail != "" {
		n += strings.Count(withoutBlanks(plain), tail)
	}
	return n
}

func lastNonBlank(s string, n int) string {
	r := []rune(withoutBlanks(s))
	return string(r[max(0, len(r)-n):])
}

func withoutBlanks(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func attachedImages(sc term.Screen) int {
	return strings.Count(escape.ReplaceAllString(string(sc.VT), ""), "[Image #")
}
