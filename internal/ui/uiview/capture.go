package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type SwitcherEntry struct {
	Id                      string
	Label                   string
	Detail                  string
	End                     string
	Tab                     bool
	Dim                     bool
	Dot                     bool
	Status                  core.Status
	NoAgent                 bool
	Shell                   core.ShellTabMark
	Tile                    *TabTile
	Space                   string
	Open                    func()
	Current                 bool
	Menu                    func() []menus.MenuItem
	OwnFocus                bool
	Glyph                   *TabGlyph
	File                    string
	Path                    string
	Head                    bool
	Off                     bool
	Line                    string
	InFront                 bool
	Letter                  string
	Warn                    bool
	LabelMarks, DetailMarks []int
	Strip                   StripGlyph
}

func (e SwitcherEntry) Pickable() bool { return !e.Head && !e.Off }
