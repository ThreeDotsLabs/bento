package agent

import (
	"errors"
	"net/http"
)

const (
	HeaderRefused        = "Bento-Refused"
	RefusedUnknownTab    = "unknown-tab"
	RefusedNotRegistered = "not-registered"
)

func MarkRefused(w http.ResponseWriter, why string) { w.Header().Set(HeaderRefused, why) }

var ErrNotRegistered = errors.New("not registered")

func NotRegistered(why string) error { return notRegistered(why) }

type notRegistered string

func (n notRegistered) Error() string        { return string(n) }
func (n notRegistered) Is(target error) bool { return target == ErrNotRegistered }
