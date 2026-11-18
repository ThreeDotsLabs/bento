package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type SwitcherEntry struct {
	Id                      string
	Label                   string
	Detail                  string
	Tab                     bool
	Dim                     bool
	Dot                     bool
	Status                  core.Status
	NoAgent                 bool
	Shell                   core.ShellTabMark
	Open                    func()
	Current                 bool
	OwnFocus                bool
	Glyph                   *TabGlyph
	File                    string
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
