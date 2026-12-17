package uiview

import (
	"image/color"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type TabGlyph struct {
	Icon   *widget.Icon
	Colour color.NRGBA
	Name   string
}

type TabTile struct {
	Agent   core.AgentKind
	Tool    string
	Busy    bool
	Endless bool
}

func (t TabTile) Name() string {
	switch {
	case t.Agent != "":
		return string(t.Agent)
	case t.Tool != "":
		return t.Tool
	}
	return "shell"
}
