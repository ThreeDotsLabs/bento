package app

import (
	"errors"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

type turnedDown struct {
	err   error
	count func(*reportpb.Usage)
}

func (e *turnedDown) Error() string { return e.err.Error() }

func (e *turnedDown) Unwrap() error { return e.err }

func turnedDownOf(err error) (*turnedDown, bool) {
	var d *turnedDown
	ok := errors.As(err, &d)
	return d, ok
}

func cardRule(err error) error {
	return &turnedDown{err: err, count: func(u *reportpb.Usage) { u.ToolFailures.Refused.CardRules++ }}
}

func noAccess(err error) error {
	return &turnedDown{err: err, count: func(u *reportpb.Usage) { u.ToolFailures.Refused.Access++ }}
}

func turnedOff(err error) error {
	return &turnedDown{err: err, count: func(u *reportpb.Usage) { u.ToolFailures.Refused.TurnedOff++ }}
}

func busyNow(err error) error {
	return &turnedDown{err: err, count: func(u *reportpb.Usage) { u.ToolFailures.Refused.Busy++ }}
}

func badArguments(err error) error {
	return &turnedDown{err: err, count: func(u *reportpb.Usage) { u.ToolFailures.WrongInput.Arguments++ }}
}

func notThere(err error) error {
	return &turnedDown{err: err, count: func(u *reportpb.Usage) { u.ToolFailures.WrongInput.NotThere++ }}
}
