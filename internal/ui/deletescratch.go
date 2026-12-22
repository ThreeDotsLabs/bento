package ui

import (
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) scratchSelPath() (string, bool) {
	return strings.CutPrefix(u.SpacesSelFile, windowview.ScratchSelPrefix)
}

func (u *UI) DeleteScratch(p string) {
	move := func() {
		if sel, ok := u.scratchSelPath(); !ok || sel != p {
			return
		}
		u.SpacesSelFile = ""
		list := u.scratches()
		i := slices.Index(list, p)
		switch {
		case i >= 0 && i+1 < len(list):
			u.SpacesSelFile = windowview.ScratchSelPrefix + list[i+1]
		case i > 0:
			u.SpacesSelFile = windowview.ScratchSelPrefix + list[i-1]
		}
	}
	u.sendGuardedOf("deleted", func(st *codeview.EditorState) bool { return st.Path == p }, move, []core.Command{core.DeleteScratch{Path: p}})
}

func (u *UI) ScratchMenu(p string) []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "scratch-copy-path", Label: "Copy Path", Action: func() { u.SetPendingCopy(p) }},
		{Id: "scratch-show-finder", Label: "Show in " + fileManagerName(), Action: func() { u.sink.Push(core.ShowInFinder{Paths: []string{p}}) }},
		menus.Separator(),
		{Id: "scratch-delete", Label: "Delete", Hint: u.Hint(keymap.DeleteSelected), Of: keymap.DeleteSelected, Danger: true, Action: func() { u.DeleteScratch(p) }},
	}
}
