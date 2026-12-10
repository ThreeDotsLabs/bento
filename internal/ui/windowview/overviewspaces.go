package windowview

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

const SpacesFieldOver = 10

func (u *WindowView) ovSpacesShown() int {
	n := 0
	for i := range u.State().Spaces {
		if u.State().Overview.ShowsSpace(u.State().Spaces[i].ID) {
			n++
		}
	}
	return n
}

func (u *WindowView) ovSeveralSpaces() bool { return u.ovSpacesShown() > 1 }

func ovScope(o *core.Overview) string {
	var b strings.Builder
	for _, id := range o.HiddenSpaces {
		b.WriteString(string(id))
		b.WriteByte(' ')
	}
	return b.String()
}

func (u *WindowView) spaceWords() (lead, words string) {
	o := &u.State().Overview
	var shown, hidden []string
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		if o.ShowsSpace(sp.ID) {
			shown = append(shown, sp.Name)
		} else {
			hidden = append(hidden, sp.Name)
		}
	}
	switch {
	case len(hidden) == 0:
		return "Space: ", "all spaces"
	case len(shown) == 1:
		return "Space: ", shown[0]
	case len(shown) == 2:
		return "Spaces: ", strings.Join(shown, ", ")
	case len(hidden) <= 2:
		return "Spaces: ", "all but " + strings.Join(hidden, ", ")
	}
	return "", strconv.Itoa(len(shown)) + " of " + kit.Plural(len(shown)+len(hidden), "space", "spaces")
}

func (u *WindowView) spaceTip() string {
	if lead, _ := u.spaceWords(); lead != "" {
		return ""
	}
	var shown []string
	for i := range u.State().Spaces {
		if sp := &u.State().Spaces[i]; u.State().Overview.ShowsSpace(sp.ID) {
			shown = append(shown, sp.Name)
		}
	}
	return "Showing " + strings.Join(shown, ", ")
}

func (u *WindowView) ovSpaceTiles(space core.ID) (agents, shells int) {
	col := u.State().Overview.ColumnOf(space)
	if col == nil {
		return 0, 0
	}
	for _, id := range col.Tiles {
		_, _, p, ok := u.State().Pane(id)
		switch {
		case !ok:
		case p.Kind == core.PaneShell:
			shells++
		default:
			agents++
		}
	}
	return agents, shells
}

func ovTilesHint(agents, shells int, withShells bool) string {
	var parts []string
	if agents > 0 {
		parts = append(parts, kit.Plural(agents, "agent", "agents"))
	}
	if withShells && shells > 0 {
		parts = append(parts, kit.Plural(shells, "shell", "shells"))
	}
	return strings.Join(parts, ", ")
}

func (v *OverviewView) SpacesMenu(u *WindowView) []menus.MenuItem {
	o := &u.State().Overview
	spaces := u.State().Spaces
	many := len(spaces) > SpacesFieldOver
	v.spaceMenu.FilterHint = ""
	if many {
		v.spaceMenu.FilterHint = "Filter " + kit.Plural(len(spaces), "space", "spaces")
	}
	shown := u.ovSpacesShown()
	row := func(sp *core.Space) menus.MenuItem {
		on := o.ShowsSpace(sp.ID)
		agents, shells := u.ovSpaceTiles(sp.ID)
		it := menus.MenuItem{Id: "overview-space:" + sp.Name, Label: sp.Name, Hint: ovTilesHint(agents, shells, o.Shells), TickSlot: true, Ticked: on, Stays: true,
			Action: func() { v.tickSpace(u, sp, !on) }}
		if on && shown == 1 {
			it.Disabled, it.Line = true, "One space stays on the board"
		}
		return it
	}
	query := strings.ToLower(v.spaceMenu.FilterText())
	if query != "" {
		var items []menus.MenuItem
		for i := range spaces {
			if strings.Contains(strings.ToLower(spaces[i].Name), query) {
				items = append(items, row(&spaces[i]))
			}
		}
		if len(items) == 0 {
			items = append(items, menus.MenuItem{Id: "overview-space-none", Label: "No space matches “" + v.spaceMenu.FilterText() + "”", Disabled: true})
		}
		return items
	}
	all := len(o.HiddenSpaces) == 0
	items := []menus.MenuItem{{Id: "overview-space-all", Label: "All Spaces", TickSlot: true, Ticked: all, Stays: true, Action: func() {
		v.toggleAllSpaces(u, all)
	}}, menus.Separator()}
	for i := range spaces {
		items = append(items, row(&spaces[i]))
	}
	return items
}

func (v *OverviewView) toggleAllSpaces(u *WindowView, all bool) {
	if !all || len(u.State().Spaces) < 2 {
		v.showSpace(u, "", "Show All Spaces")
		return
	}
	keep := u.State().ActiveSpaceID
	if _, ok := u.State().Space(keep); !ok {
		keep = u.State().Spaces[0].ID
	}
	v.showSpace(u, keep, "Hide All Spaces")
}

func (v *OverviewView) tickSpace(u *WindowView, sp *core.Space, show bool) {
	hide := slices.Clone(u.State().Overview.HiddenSpaces)
	name := "Hide " + sp.Name
	if show {
		hide = slices.DeleteFunc(hide, func(id core.ID) bool { return id == sp.ID })
		name = "Show " + sp.Name
	} else {
		hide = append(hide, sp.ID)
	}
	v.setHiddenSpaces(u, hide, name)
}

func (v *OverviewView) showSpace(u *WindowView, id core.ID, name string) {
	var hide []core.ID
	if id != "" {
		for i := range u.State().Spaces {
			if sp := u.State().Spaces[i].ID; sp != id {
				hide = append(hide, sp)
			}
		}
	}
	v.setHiddenSpaces(u, hide, name)
}

func (v *OverviewView) setHiddenSpaces(u *WindowView, hide []core.ID, name string) {
	v.Board.wantWorktree = ""
	was := slices.Clone(u.State().Overview.HiddenSpaces)
	if !sameSpaces(was, hide) {
		v.Undo.push(u, name, core.SetOverviewHiddenSpaces{IDs: was})
	}
	u.Sink().Push(core.SetOverviewHiddenSpaces{IDs: hide})
}

func sameSpaces(a, b []core.ID) bool {
	if len(a) != len(b) {
		return false
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			return false
		}
	}
	return true
}
