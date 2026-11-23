package sound

import "time"

type Sound interface {
	Bed(track string)
	EndBed()
	Play(effect string)
	Say(line string, on ...OnWord)
}

type OnWord struct {
	Word  string
	After time.Duration
	Do    func()
	Says  string
}

type Device interface {
	Sound
	Hold(on bool)
	Mute(on bool)
	Hush()
	BedFrom(track string, from time.Duration)
	Duck(on bool)
	Fade()
	Stop()
	OutputLatency() time.Duration
}

const (
	DuckLevel = 0.708
	DuckLead  = 400 * time.Millisecond
	DuckDown  = 700 * time.Millisecond
	DuckBack  = 1800 * time.Millisecond
	DuckAfter = 600 * time.Millisecond
	DuckGap   = 1500 * time.Millisecond
	HoldLevel = 0.30
	HushFor   = 150 * time.Millisecond
	FadeFor   = 1200 * time.Millisecond
	EndMargin = 60 * time.Millisecond
)

func EndOf(t Track, pos time.Duration) time.Duration {
	if t.Bar <= 0 {
		return pos
	}
	v := pos + EndMargin
	if r := v % t.Bar; r != 0 {
		v += t.Bar - r
	}
	return v
}
