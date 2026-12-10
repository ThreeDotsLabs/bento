package app

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type hostRefusal struct {
	words, title, said, host string
	err                      error
}

func (e hostRefusal) Error() string { return e.words }
func (e hostRefusal) Unwrap() error { return e.err }

func hostRefused(what string, err error) error {
	var fe *forge.Error
	var done hostRefusal
	if !errors.As(err, &fe) || (fe.Status == 0 && !fe.Said) || fe.SAML || errors.Is(err, forge.ErrUnauthorized) || errors.As(err, &done) {
		return err
	}
	host := fe.HostName()
	r := hostRefusal{title: fe.Sentence(what), host: host, err: err, said: fe.HostWords()}
	r.words = r.title + "."
	if r.said != "" {
		r.words += " " + host + " said: " + r.said
	}
	return r
}

func hostSaid(err error) string {
	var r hostRefusal
	switch {
	case !errors.As(hostRefused("it", err), &r):
		return said.Of(err)
	case r.said == "":
		return r.words
	}
	var fe *forge.Error
	if errors.As(err, &fe) && fe.Reason() != "" {
		return r.words
	}
	return r.host + " said: " + r.said
}

func hostSentence(sentence string, err error) string {
	var fe *forge.Error
	var r hostRefusal
	if !errors.As(hostRefused("it", err), &r) || !errors.As(err, &fe) {
		words := err.Error()
		if first, _ := utf8.DecodeRuneInString(words); unicode.IsUpper(first) {
			return sentence + ". " + strings.TrimRight(words, ".") + "."
		}
		return sentence + ": " + said.Of(err)
	}
	switch why := fe.Reason(); {
	case why != "":
		sentence += ": " + why
	case fe.Status != 0:
		sentence += fmt.Sprintf(" (%d)", fe.Status)
		if fe.Why != "" {
			sentence += ": " + fe.Why
		}
	}
	if r.said == "" {
		return sentence + "."
	}
	return sentence + ". " + r.host + " said: " + r.said
}

func hostWords(what string, err error) string {
	var r hostRefusal
	if e := hostRefused(what, err); errors.As(e, &r) {
		return e.Error()
	}
	return said.Of(err)
}

type hostSentenceError struct {
	words string
	err   error
}

func (e hostSentenceError) Error() string { return e.words }
func (e hostSentenceError) Unwrap() error { return e.err }

func hostFailedAs(sentence string, err error) error {
	return hostSentenceError{words: hostSentence(sentence, err), err: err}
}

func hostFailedNotice(n *core.Notice, title string, err error) {
	var r hostRefusal
	if errors.As(err, &r) && r.said != "" {
		n.Title, n.Reason, n.ReasonBy = r.title, r.said, r.host
		return
	}
	n.Title, n.Body = title, said.Of(err)
	if errors.As(err, &r) {
		n.Title, n.Body = r.title, ""
	}
}
