package uiview

import "github.com/ThreeDotsLabs/bento/internal/filepick"

type PathOpts struct {
	Kind          filepick.Kind
	Title, Button string
	Hidden        bool
	Take          func(text, picked string) string
	Lines         bool
	Row           bool
	Counted       func(ChooseEnd)
	Waiting       func(words string)
	Under         int
}

type ChooseEnd int

const (
	ChooseOpened ChooseEnd = iota
	ChoosePicked
	ChooseCancelled
	ChooseFailed
)
