package uiview

import (
	"image/color"

	"github.com/ThreeDotsLabs/bento/internal/github"
)

type MergeLine struct {
	Id, Name, Text string
	Ink            color.NRGBA
	State          github.StepState
	Max            int
}
