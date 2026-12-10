package app

import (
	"cmp"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type stepFailure struct {
	sentence string
	err      error
}

func moveStepFailed(sentence string, err error) error {
	if err == nil {
		return nil
	}
	var sf stepFailure
	if errors.As(err, &sf) {
		return err
	}
	return stepFailure{sentence: sentence, err: err}
}

func (e stepFailure) Error() string { return e.sentence + " (" + rawWords(e.err) + ")" }
func (e stepFailure) Unwrap() error { return e.err }

func (e stepFailure) short() string {
	return e.sentence + " (" + cutRaw(rawWords(e.err)) + ")"
}

func rawWords(err error) string {
	return strings.TrimSuffix(strings.TrimSpace(err.Error()), ".")
}

const stepRawMax = 200

func cutRaw(raw string) string {
	r := []rune(raw)
	if len(r) <= stepRawMax {
		return raw
	}
	return strings.TrimSpace(string(r[:stepRawMax-1])) + "…"
}

func shortWords(err error) string {
	s := err.Error()
	var sf stepFailure
	if errors.As(err, &sf) {
		s = strings.Replace(s, sf.Error(), sf.short(), 1)
	}
	return s
}

func stepWhy(err error) string {
	return sentenceCase(strings.TrimSuffix(shortWords(err), "."))
}

func failedFile(err error, dirs ...string) string {
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Path == "" {
		return ""
	}
	path := pe.Path
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if rel, err := filepath.Rel(d, path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return path
}

func (s continueSide) thereName() string { return cmp.Or(s.toRemEnv, core.ThisMac) }

func (s continueSide) hereName() string {
	if s.fromRemEnv != nil {
		return s.fromRemEnv.remEnv.Name
	}
	return core.ThisMac
}

func (s continueSide) copyFailedWords(what string, err error) string {
	where := " to " + s.to + " on " + s.thereName()
	if f := failedFile(err, s.src, s.dst); f != "" {
		return "bento couldn't copy " + f + ", one of " + what + "," + where
	}
	return "bento couldn't copy " + what + where
}
