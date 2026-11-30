package agentrun

import (
	"regexp"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const imageAttachWait = 10 * time.Second

const imageAttachPoll = 15 * time.Millisecond

type promptTab interface {
	Write(p []byte) error
	Screen() term.Screen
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
	for _, p := range pieces {
		if p.path == "" {
			if err := t.Write([]byte("\x1b[200~" + p.words + "\x1b[201~")); err != nil {
				return missed, err
			}
			continue
		}
		before := attachedImages(t.Screen())
		if err := t.Write([]byte("\x1b[200~" + p.path + "\x1b[201~")); err != nil {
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

var escape = regexp.MustCompile(`\x1b\[[0-9;:?<=>]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[@-Z\\-_]`)

func attachedImages(sc term.Screen) int {
	return strings.Count(escape.ReplaceAllString(string(sc.VT), ""), "[Image #")
}
