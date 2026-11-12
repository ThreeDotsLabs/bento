package ui

import (
	"fmt"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const maxOverviewUndo = 100

type ovUndo struct {
	steps []ovUndoStep
}

type ovUndoStep struct {
	name      string
	cmds      []core.Command
	sent      core.ID
	discarded core.ID
}

func (s *ovUndo) push(u *UI, name string, cmds ...core.Command) {
	s.add(ovUndoStep{name: name, cmds: cmds})
}

func (s *ovUndo) add(step ovUndoStep) {
	s.steps = append(s.steps, step)
	if len(s.steps) > maxOverviewUndo {
		s.steps = s.steps[len(s.steps)-maxOverviewUndo:]
	}
}

func (s *ovUndo) pushSend(u *UI, pane core.ID, deck core.OverviewDeck) {
	s.add(ovUndoStep{name: sendName(u, pane), cmds: []core.Command{core.RestoreDeck{Deck: deck}}, sent: pane})
}

func (s *ovUndo) pausing(u *UI) core.ID {
	if id := u.state.InFront(); u.overview.deck.pausing(id) {
		return id
	}
	return ""
}

func sendName(u *UI, pane core.ID) string {
	if sh, ok := u.overview.shownOf(pane); ok {
		return "Send to " + sh.title
	}
	return "Send"
}

const sendUnsent = "What you sent was already typed into it and can't be unsent."

func (s *ovUndo) pushDiscard(u *UI, pane, card core.ID, deck core.OverviewDeck) {
	name := "Discard"
	if sh, ok := u.overview.shownOf(pane); ok {
		name = fmt.Sprintf("Discard on %q", sh.title)
	}
	s.add(ovUndoStep{name: name, cmds: []core.Command{core.RestoreDeck{Deck: deck}}, sent: pane, discarded: card})
}

func (s *ovUndo) next(u *UI) string {
	if id := s.pausing(u); id != "" {
		return sendName(u, id)
	}
	if len(s.steps) == 0 {
		return ""
	}
	return s.steps[len(s.steps)-1].name
}

func (s *ovUndo) undo(u *UI) {
	if id := s.pausing(u); id != "" {
		u.overview.deck.keep(u)
		u.overview.balloons.notice(u, ovBalloonNote{pane: id, title: "Kept", text: sendUnsent})
		return
	}
	if len(s.steps) == 0 {
		return
	}
	step := s.steps[len(s.steps)-1]
	s.steps = s.steps[:len(s.steps)-1]
	s.run(u, step)
}

func (s *ovUndo) undoDiscard(u *UI, card core.ID) {
	i := slices.IndexFunc(s.steps, func(st ovUndoStep) bool { return st.discarded == card })
	if i < 0 {
		return
	}
	step := s.steps[i]
	s.steps = slices.Delete(s.steps, i, i+1)
	s.run(u, step)
}

func (s *ovUndo) run(u *UI, step ovUndoStep) {
	v := &u.overview
	cant := ""
	switch {
	case step.discarded != "":
		card, _ := u.state.Card(step.discarded)
		switch {
		case card.RejectUndoable(u.now):
			u.sink.Push(core.UndoReject{CardID: card.ID, At: u.now})
		case card.State == core.CardRejected:
			cant = "Its Discard can't be taken back any more: the agent acted on it, or its 10 seconds passed."
		}
	case step.sent != "":
		cant = sendUnsent
	}
	for _, c := range step.cmds {
		u.sink.Push(c)
	}
	if step.sent != "" {
		v.deck.moved(u, v, step.sent, ovByHand)
	}
	if cant != "" {
		v.balloons.notice(u, ovBalloonNote{pane: step.sent, title: "Brought back", text: cant})
	}
}

func (u *UI) OverviewUndoMenu() (title string, shown, enabled bool) {
	if !u.overviewOpen() {
		return "Undo", false, false
	}
	if n := u.overview.undo.next(u); n != "" {
		return "Undo " + n, true, true
	}
	return "Undo", true, false
}

func (u *UI) UndoOverview() { u.overview.menuUndo = true }

func (v *overviewView) followMenuUndo(u *UI) {
	if v.menuUndo {
		v.menuUndo = false
		v.undo.undo(u)
	}
}
