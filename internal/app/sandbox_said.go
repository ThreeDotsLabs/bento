package app

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
)

func sandboxSaid(sentence, program, out string, err error) string {
	return sentence + " " + programWords(program, out, err)
}

func programWords(program, out string, err error) string {
	if w := said.Why(out); w != "" {
		return program + " said: " + programLine(program, w)
	}
	return programEnded(program, err)
}

func programLine(program, line string) string {
	if program == "docker" {
		return said.WithoutSocket(line)
	}
	return line
}

func programEnded(program string, err error) string {
	how := said.Of(err)
	switch {
	case how == "":
		return program + " said nothing."
	case strings.HasPrefix(how, "it "):
		return program + strings.TrimPrefix(how, "it") + " and said nothing."
	}
	return sentenceCap(fullStop(how))
}

func sentenceThen(sentence string, err error) string {
	var own saysItself
	var over sentenceErr
	var whole saidErr
	var kept outputErr
	switch {
	case err == nil:
		return sentence
	case errors.As(err, &over) && over.text != "":
		return sentence + " " + over.text
	case errors.As(err, &own):
		return sentence + " " + own.Said()
	case errors.As(err, &whole):
		return sentence + " " + whole.Error()
	case errors.As(err, &kept):
		return sentence + " " + kept.text
	}
	return sentence + " " + sentenceCap(fullStop(said.Of(err)))
}

type saysItself interface{ Said() string }

func notApproved(waits sandbox.Loosening) error {
	if waits.NotAllowed != nil {
		return waits.NotAllowed
	}
	what := lowerFirst(waits.Line)
	if _, command, ok := strings.Cut(waits.Line, ": "); ok && waits.Grant == core.GrantCommand {
		what = oswords.Say("it runs " + command + " on your Mac")
	}
	return saidErr{errors.New("This sandbox isn't approved yet: " + what + ". Start an agent in the space to approve it.")}
}

func failedThen(sentence string, err error) error {
	if err == nil {
		return nil
	}
	return sentenceErr{text: sentenceThen(sentence, err), err: err, at: analytics.Here(1)}
}

type sentenceErr struct {
	text string
	err  error
	at   analytics.Place
}

func (e sentenceErr) Error() string { return e.text }

func (e sentenceErr) MadeAt() analytics.Place { return e.at }

func (e sentenceErr) Unwrap() error { return e.err }

func sentenceCap(s string) string {
	if strings.HasPrefix(s, "bento") {
		return s
	}
	return upperFirst(s)
}

func fullStop(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "!") {
		return s
	}
	return s + "."
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type saidErr struct{ error }

func (e saidErr) Unwrap() error { return e.error }

func errOutput(err error) string {
	var k interface{ KeptOutput() string }
	if errors.As(err, &k) {
		return k.KeptOutput()
	}
	return ""
}

type outputErr struct {
	text, out string
	err       error
}

func (e outputErr) Error() string { return e.text }

func (e outputErr) Unwrap() error { return e.err }

func (e outputErr) KeptOutput() string { return e.out }

func fileFailed(sentence string, err error) error {
	why := err
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		why = pe.Err
	case errors.As(err, &le):
		why = le.Err
	}
	return sentenceErr{text: sentence + " (" + strings.TrimSuffix(said.Of(why), ".") + ").", err: err}
}

func stepFailed(sentence string, err error) error {
	var over sentenceErr
	var own saysItself
	var whole saidErr
	var kept outputErr
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &over), errors.As(err, &own), errors.As(err, &whole), errors.As(err, &kept):
		return err
	case errors.As(err, &pe), errors.As(err, &le):
		return fileFailed(sentence, err)
	case said.Typed(err):
		return failedThen(sentence+".", err)
	}
	return err
}

func sandboxSaidErr(program string, err error) error {
	var over sentenceErr
	var own saysItself
	var whole saidErr
	switch {
	case err == nil:
		return nil
	case errors.As(err, &over), errors.As(err, &own), errors.As(err, &whole):
		return err
	}
	text := docker.Said(err)
	if rest, ok := strings.CutPrefix(text, "docker said: "); ok && program != "docker" {
		text = program + " said: " + rest
	}
	return programSaid{text: text, err: err}
}

type programSaid struct {
	text string
	err  error
}

func (e programSaid) Error() string { return e.text }

func (e programSaid) Said() string { return e.text }

func (e programSaid) Unwrap() error { return e.err }
