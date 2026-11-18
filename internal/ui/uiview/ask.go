package uiview

import (
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

const (
	AskMaxWidth unit.Dp = 600
	AskSide     unit.Dp = 12
)

type AskHeadParts struct {
	Fold func()
	Then []asksheet.Then
	Pick func(id string)
}
