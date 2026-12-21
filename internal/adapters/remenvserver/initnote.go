package remenvserver

import (
	"errors"
	"io"
	"os"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

var initOut io.Writer = os.Stdout

type InitFailed struct{ Note launchnote.Note }

func (f *InitFailed) Error() string {
	if f.Note.Words != "" {
		return f.Note.Words
	}
	return f.Note.Line
}

func initWords(words string) error {
	return &InitFailed{Note: launchnote.Note{Kind: launchnote.KindFailed, Cause: launchnote.CauseOther, Words: words, Line: words}}
}

func initAsks() {
	_, _ = io.WriteString(initOut, launchnote.Note{Kind: launchnote.KindAsking}.String())
}

func initHandsOver() {
	_, _ = io.WriteString(initOut, launchnote.Note{Kind: launchnote.KindExec}.String())
}

func InitWords(err error) string {
	var f *InitFailed
	if errors.As(err, &f) && f.Note.Words != "" {
		return f.Note.Words
	}
	return "the shell didn't start: bento's launcher in its container stopped before it ran. Open it again."
}

func SayInitFailed(err error) {
	n := launchnote.Note{Kind: launchnote.KindFailed, Cause: launchnote.CauseOther, Line: err.Error()}
	var f *InitFailed
	if errors.As(err, &f) {
		n = f.Note
	}
	_, _ = io.WriteString(initOut, n.String())
}
