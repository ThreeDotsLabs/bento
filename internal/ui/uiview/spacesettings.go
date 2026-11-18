package uiview

import (
	"gioui.org/io/event"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func SpaceSettingsName(sp core.Space) string { return sp.Name + " Settings" }

const DefaultAccount = "bento's default"

func Capitalise(s string) string { return UpperFirst(s) }

type SpaceTab int

const (
	SpaceTabAgent SpaceTab = iota
	SpaceTabReview
	SpaceTabSandbox
	SpaceTabWorktrees
	SpaceTabMCP
	SpaceTabGitHub
	SpaceTabOverview
	SpaceTabScripts
	SpaceTabImage
)

type SaveForChoice struct {
	Project bool
	Options [2]widget.Clickable
	Open    widget.Clickable
}

func (s *SaveForChoice) Targets() []event.Tag {
	return []event.Tag{&s.Options[0], &s.Options[1]}
}
