package scene

import "time"

type Step interface{ step() }

type Target struct {
	Label  string
	Prefix string
	Suffix string
	Nth    int
}

func Label(l string) Target { return Target{Label: l} }

func Prefixed(p string) Target { return Target{Prefix: p} }

func Around(p, s string) Target { return Target{Prefix: p, Suffix: s} }

func (t Target) String() string {
	if t.Prefix != "" || t.Suffix != "" {
		return t.Prefix + "…" + t.Suffix
	}
	return t.Label
}

type Click struct {
	Target Target
	Mods   string
	Right  bool
	X      float32
}

type Hover struct{ Target Target }

type Key struct{ Chord string }

type Type struct{ Text string }

type Paste struct{ Text string }

type Wait struct{ For time.Duration }

func (Click) step() {}
func (Hover) step() {}
func (Key) step()   {}
func (Type) step()  {}
func (Paste) step() {}
func (Wait) step()  {}

const (
	TypeRate    = 40
	ReadBase    = 600 * time.Millisecond
	ReadPerWord = 300 * time.Millisecond
)

func ReadingTime(texts ...string) time.Duration {
	words := 0
	for _, t := range texts {
		words += countWords(t)
	}
	return ReadBase + time.Duration(words)*ReadPerWord
}

func countWords(s string) int {
	n, in := 0, false
	for _, r := range s {
		space := r == ' ' || r == '\n' || r == '\t'
		if !space && !in {
			n++
		}
		in = !space
	}
	return n
}
