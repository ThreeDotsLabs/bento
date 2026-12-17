package ui

import (
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const listEnd = 1 << 20

type vimWait struct {
	on   bool
	area uiview.FocusArea
}

func (u *UI) vimListHere() bool {
	if !u.VimOn() || u.Modal() != "" || u.AnyMenuOpen() || u.OverviewInside() || u.PanelInOverview() {
		return false
	}
	switch u.focusArea {
	case uiview.AreaSpaces, uiview.AreaAgents, uiview.AreaCommit, uiview.AreaPulls, uiview.AreaBranch, uiview.AreaFiles, uiview.AreaCompose, uiview.AreaFind:
		return true
	case uiview.AreaPane:
		r, ok := u.readingFront()
		return ok && !r.typing
	}
	return false
}

func (u *UI) VimListKeys() bool { return u.vimListHere() }

func (u *UI) vimListFilters() []event.Filter {
	if !u.vimListHere() {
		return nil
	}
	if u.vimFilters == nil {
		u.vimFilters = []event.Filter{
			key.Filter{Focus: &u.rootTag, Name: "J"},
			key.Filter{Focus: &u.rootTag, Name: "K"},
			key.Filter{Focus: &u.rootTag, Name: "H"},
			key.Filter{Focus: &u.rootTag, Name: "L"},
			key.Filter{Focus: &u.rootTag, Name: "G", Optional: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: "/"},
			key.Filter{Focus: &u.rootTag, Name: "D", Required: key.ModCtrl},
			key.Filter{Focus: &u.rootTag, Name: "U", Required: key.ModCtrl},
		}
	}
	return u.vimFilters
}

func (u *UI) vimListKey(gtx layout.Context, e key.Event) bool {
	wait := u.vimG
	u.vimG = vimWait{}
	if !u.vimListHere() {
		return false
	}
	arrow := func(name key.Name) bool {
		u.navigate(key.Event{Name: name, State: key.Press})
		return true
	}
	fold := func(name key.Name) bool {
		if u.focusArea != uiview.AreaPane {
			u.vimKey = true
			u.navigate(key.Event{Name: name, State: key.Press})
			u.vimKey = false
		}
		return true
	}
	switch {
	case e.Modifiers == 0 && e.Name == "J":
		return arrow(key.NameDownArrow)
	case e.Modifiers == 0 && e.Name == "K":
		return arrow(key.NameUpArrow)
	case e.Modifiers == 0 && e.Name == "H":
		return fold(key.NameLeftArrow)
	case e.Modifiers == 0 && e.Name == "L":
		return fold(key.NameRightArrow)
	case e.Modifiers == key.ModShift && e.Name == "G":
		u.moveList(vimBottom)
	case e.Modifiers == 0 && e.Name == "G":
		if !wait.on || wait.area != u.focusArea {
			u.vimG = vimWait{on: true, area: u.focusArea}
			return true
		}
		u.moveList(vimTop)
	case e.Modifiers == key.ModCtrl && e.Name == "D":
		u.moveList(vimHalfDown)
	case e.Modifiers == key.ModCtrl && e.Name == "U":
		u.moveList(vimHalfUp)
	case e.Modifiers == 0 && e.Name == "/":
		if u.focusArea == uiview.AreaPane || u.focusArea == uiview.AreaCompose || u.focusArea == uiview.AreaFind {
			return false
		}
		u.openTreeFilter(gtx)
	default:
		return false
	}
	return true
}

type vimMove int

const (
	vimTop vimMove = iota
	vimBottom
	vimHalfUp
	vimHalfDown
)

func (m vimMove) rows(l *layout.List) int {
	half := max(l.Position.Count/2, 1)
	switch m {
	case vimTop:
		return -listEnd
	case vimBottom:
		return listEnd
	case vimHalfUp:
		return -half
	}
	return half
}

func (u *UI) moveList(m vimMove) {
	switch u.focusArea {
	case uiview.AreaAgents:
		u.Agents.StepAgents(&u.WindowView, m.rows(&u.Agents.List.List))
	case uiview.AreaSpaces:
		u.clearTreeMulti(u.SpacesFileHost(false, 0).Key)
		u.moveSpacesSelection(m.rows(&u.Spaces.List.List))
	case uiview.AreaCommit:
		u.StepCommit(m.rows(&u.Commit.List.List))
	case uiview.AreaPulls, uiview.AreaBranch:
		u.StepPulls(m.rows(u.Review().ShownList()))
	case uiview.AreaFiles:
		u.clearTreeMulti(u.WindowFileHost().Key)
		u.stepFiles(m.rows(&u.files.list.List))
	case uiview.AreaCompose:
		u.stepCompose(m.rows(&u.compose.list.List))
	case uiview.AreaFind:
		u.NavigateFind(u.now, key.Event{Name: [...]key.Name{key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown}[m], State: key.Press})
	case uiview.AreaPane:
		u.readKey([...]key.Event{
			{Name: key.NameHome, State: key.Press},
			{Name: key.NameEnd, State: key.Press},
			{Name: "U", Modifiers: key.ModCtrl, State: key.Press},
			{Name: "D", Modifiers: key.ModCtrl, State: key.Press},
		}[m])
	}
}

func (u *UI) vimLine() bool {
	if !u.VimOn() {
		return false
	}
	if u.popup.Kind == uiview.PopupKeys {
		switch u.line.place {
		case placeSpaces, placeAgents, placeCommit, placePulls, placeBranch, placeFiles, placeCompose, placeFind:
			return true
		}
		return false
	}
	return u.vimListHere()
}

func (u *UI) vimEntries(entries []lineEntry) []lineEntry {
	if !u.vimLine() {
		return entries
	}
	out := make([]lineEntry, len(entries))
	for i, e := range entries {
		switch {
		case e.id == "move" || e.id == "scroll":
			e.keys = append(slices.Clone(e.keys), "J", "K")
		case e.id == "fold" && u.focusArea != uiview.AreaPane:
			e.keys = append(slices.Clone(e.keys), "H", "L")
		case e.id == "filter" && e.typed:
			e.typed, e.keys = false, []key.Name{"/"}
			w := strings.TrimPrefix(e.word, "to ")
			e.word = strings.ToUpper(w[:1]) + w[1:]
			if e.vimWord != "" {
				e.word, e.name = e.vimWord, e.vimName
				e.lit, e.press = nil, nil
			}
		}
		out[i] = e
	}
	return out
}

func vimKey(k key.Name) bool { return len(k) == 1 && k >= "A" && k <= "Z" }
