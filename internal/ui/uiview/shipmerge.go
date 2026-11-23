package uiview

import (
	"image/color"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type MergeLine struct {
	Id, Name, Text string
	Ink            color.NRGBA
	State          forge.StepState
	Max            int
}
