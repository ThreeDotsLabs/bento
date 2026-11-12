package storyboard

import (
	"time"

	"gioui.org/f32"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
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

	Camera Camera
	Pull   float32
	Stop   *Stop
	Hand   Hand
	Bar    Bar
	Title  string
	Setup  bool

	Spec Spec
}

type Seed func(*Stage)

type Term struct {
	Of    string
	Lines []string
	New   int
	Box   bool
	Input string
}

type Camera struct {
	Subject []scene.Target
	Context []scene.Target
	Back    float32
	Land    []scene.Target
}

const MaxZoom = 1.35

type Stop struct {
	Head, Line string
	Anchor     scene.Target
	At         [2]f32.Point
	FromFoot   bool
	Ink        bool
	Watch      []scene.Target
	Panel      f32.Point
}

type Hand struct {
	Shown   bool
	On      scene.Target
	Off     f32.Point
	At      f32.Point
	Pressed bool
}

type Bar struct {
	Chapter, Chapters int
	Step              string
	Elapsed, Length   time.Duration
	Speed             int
	Clock             time.Time
	Keycap            string
}

type Spec struct {
	Read   []Read
	Absent []scene.Target
	Words  []string
	Empty  float64
	Leader float32
	Cut    []scene.Target
}

type Read struct {
	Target scene.Target
	Px     int
	Row    float32
}

func pt(x, y float32) f32.Point { return f32.Pt(x, y) }
