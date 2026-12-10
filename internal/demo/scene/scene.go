package scene

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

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

type Key struct{ Action keymap.Action }

type Type struct{ Text string }

type Paste struct{ Text string }

type Wait struct{ For time.Duration }

type Reveal struct{ Target, In, Above Target }

func (Click) step()  {}
func (Hover) step()  {}
func (Key) step()    {}
func (Type) step()   {}
func (Paste) step()  {}
func (Wait) step()   {}
func (Reveal) step() {}

const TypeRate = 50
