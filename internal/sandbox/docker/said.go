package docker

import (
	"errors"
	"strings"

	"github.com/moby/moby/client"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

const daemonSays = "Error response from daemon: "

type engineSaid struct{ text string }

func (e engineSaid) Error() string { return e.text }

func Said(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	var stream engineSaid
	switch i := strings.Index(text, daemonSays); {
	case i >= 0:
		return dockers(text[i:])
	case errors.As(err, &stream):
		return dockers(stream.text)
	case said.Typed(err):
		return sentence(said.Of(err))
	case client.IsErrConnectionFailed(err):
		return dockers(text)
	}
	if how := said.Of(err); how != said.Scrub(text) {
		return sentence(how)
	}
	return dockers(text)
}

func dockers(line string) string {
	return "docker said: " + said.WithoutSocket(said.Scrub(line))
}

func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type startFailed struct {
	text string
	err  error
}

func (e startFailed) Error() string { return e.text }

func (e startFailed) Unwrap() error { return e.err }
