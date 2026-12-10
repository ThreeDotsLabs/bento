package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) moveShellsRow(spec *uiview.ConfirmSpec, wt, remEnv core.ID, from, id string) {
	progs := u.state.MoveShellPrograms(wt, remEnv)
	if name, what := core.MoveTypedRow(progs, u.state.PlaceName(remEnv)); name != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-typed" + id, Kind: "Agents", Name: name, What: what, Prose: true})
	}
	words := core.MoveShellsWords(progs, from)
	if words == "" {
		return
	}
	name, what, _ := strings.Cut(words, ": ")
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-shells-run" + id, Kind: "Ends", Name: name, What: what, Prose: true, Warn: true})
}

func (u *UI) moveEndTypedTick(spec *uiview.ConfirmSpec, wt, remEnv core.ID, id string) bool {
	why := u.state.MoveTypedInTurn(wt, remEnv)
	if why == "" {
		return false
	}
	name, _, _ := strings.Cut(why, " in a shell tab")
	tick := "End " + name + "'s turn in its shell tab"
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-end-typed" + id, Name: tick, Prose: true, Tick: true,
		What:   "the tab closes with the move; unticked, Move waits until the turn ends",
		Needed: why + ": Move waits until its turn ends, or tick " + tick})
	return true
}

func (u *UI) moveStopTypedTick(spec *uiview.ConfirmSpec, wt, remEnv core.ID, id string) bool {
	why := u.state.MoveCarriedInTurn(wt, remEnv)
	if why == "" {
		return false
	}
	name, _, _ := strings.Cut(why, " in a shell tab")
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-stop-typed" + id, Name: "Stop " + name + " and Move", Prose: true, Tick: true,
		What:   name + "'s turn in its shell tab stops as the move starts; bento starts it again on " + u.state.PlaceName(remEnv) + " with its conversation",
		Needed: why + ": Move waits until its turn ends, or tick Stop " + name + " and Move"})
	return true
}

func (u *UI) moveTabsWords(wt, remEnv core.ID, to string) (what string, warn bool) {
	what = "open again on " + to + " in the same folder"
	carried, others := false, false
	for _, sp := range u.state.MoveShellPrograms(wt, remEnv) {
		carried = carried || sp.Carried
		others = others || !sp.Carried
	}
	switch {
	case !carried:
		return what + "; what runs in them ends", true
	case others:
		return what + "; what else runs in them ends", true
	}
	return what, false
}
