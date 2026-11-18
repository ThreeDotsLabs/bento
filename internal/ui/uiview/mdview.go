package uiview

import (
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type WritePreview struct {
	Tabs     [2]widget.Clickable
	Preview  bool
	Files    []core.PostedFile
	Pastes   bool
	Problem  string
	PasteTag int
	Pasting  bool
}

func (wp *WritePreview) FilesIn(text string) []core.PostedFile {
	var out []core.PostedFile
	for _, f := range wp.Files {
		named := strings.Contains(text, "]("+f.Name+")")
		for _, l := range strings.Split(text, "\n") {
			named = named || strings.TrimSpace(l) == f.Name
		}
		if named {
			out = append(out, f)
		}
	}
	return out
}

type MdFold struct {
	Click widget.Clickable
	Open  bool
}
