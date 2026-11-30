package analytics

import (
	"errors"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

type Failure struct {
	err   error
	count func(*reportpb.Usage)
}

func NewFailure(text string, count func(*reportpb.Usage)) error {
	return &Failure{err: errors.New(text), count: count}
}

func WrapFailure(err error, count func(*reportpb.Usage)) error {
	return &Failure{err: err, count: count}
}

func (f *Failure) Error() string { return f.err.Error() }

func (f *Failure) Unwrap() error { return f.err }

func (f *Failure) Count(u *reportpb.Usage) { f.count(u) }

func FailureOf(err error) (*Failure, bool) {
	var f *Failure
	ok := errors.As(err, &f)
	return f, ok
}
