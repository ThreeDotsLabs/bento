package selfupdate

import "errors"

type Why int

const (
	WhyOther Why = iota
	WhyNothingNewer
	WhyDownload
	WhyChecksum
	WhyHomebrew
	WhyReplace
	whys
)

func Whys() []Why {
	out := make([]Why, whys)
	for i := range out {
		out[i] = Why(i)
	}
	return out
}

type because struct {
	why Why
	err error
}

func (b *because) Error() string { return b.err.Error() }

func (b *because) Unwrap() error { return b.err }

func failedBecause(why Why, err error) error {
	return &because{why: why, err: err}
}

func whyOf(err error) Why {
	var b *because
	if errors.As(err, &b) {
		return b.why
	}
	return WhyOther
}

func (s *Status) failed(err error) {
	s.Error, s.Output, s.Why = err.Error(), outputOf(err), whyOf(err)
}

func (s *Status) clearFailure() {
	s.Error, s.Output, s.Why = "", "", WhyOther
}
