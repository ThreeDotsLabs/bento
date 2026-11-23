package storyboard

import (
	"time"

	"gioui.org/f32"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/demo/sound"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

type Keyframe struct {
	Name  string
	Mock  string
	Shows string

	First bool
	Seeds []Seed
	Terms []Term
	UI    []scene.Step
	Look  ui.Presentation

	Camera  Camera
	Pull    float32
	Hand    Hand
	Bar     Bar
	Title   string
	GreyBar bool
	Least   time.Duration
	Rest    bool

	Opening bool
	Grey    *Grey
	Problem int
	Out     bool
	Seen    time.Duration

	Rings []scene.Target

	Outlines   []Outline
	Underlines []Outline

	End bool

	Sound []sound.Cue

	Spec Spec
}

type Outline struct {
	Words, Part string
	In, Not     scene.Target
	Top         scene.Target
	Across      scene.Target
}

func (k Keyframe) Film() bool { return k.Opening && k.Pull == 0 || k.Grey != nil }

type TermRead struct {
	Call string
	Read []scene.Target
}

type Seed func(*Stage)

type Term struct {
	Of    string
	Lines []string
	New   int
	Reads []TermRead
	Box   bool
	Input string
	Quiet bool
	Every time.Duration
}

type Camera struct {
	Subject []scene.Target
	Context []scene.Target
	Also    []scene.Target
	Back    float32
	Land    []scene.Target
	Left    scene.Target
}

const MaxZoom = 1.35

type Hand struct {
	Shown   bool
	On      scene.Target
	X       float32
	Off     f32.Point
	At      f32.Point
	Pressed bool
}

type Bar struct {
	Keycap      string
	KeycapUnder scene.Target
	Above       bool
}

type Spec struct {
	Read   []Read
	Absent []scene.Target
	Words  []string
	Empty  float64
	Cut    []scene.Target
}

type Read struct {
	Target scene.Target
	Px     int
	Row    float32
}

func pt(x, y float32) f32.Point { return f32.Pt(x, y) }
