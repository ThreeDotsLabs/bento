package windowview

import (
	"fmt"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const maxOverviewUndo = 100

type ovUndo struct {
	steps []ovUndoStep
}

type ovUndoStep struct {
	name      string
	cmds      []core.Command
	sent      core.ID
	unsend    *ovUnsend
	discarded core.ID
}

type ovUnsend struct {
	wt   core.ID
	sent uiview.PrSent
}

func (s *ovUndo) push(u *WindowView, name string, cmds ...core.Command) {
	s.add(ovUndoStep{name: name, cmds: cmds})
}

func (s *ovUndo) add(step ovUndoStep) {
	s.steps = append(s.steps, step)
	if len(s.steps) > maxOverviewUndo {
		s.steps = s.steps[len(s.steps)-maxOverviewUndo:]
	}
}

func (s *ovUndo) pushSend(u *WindowView, pane core.ID, deck core.OverviewDeck, un *ovUnsend) {
	s.add(ovUndoStep{name: sendName(u, pane), cmds: []core.Command{core.RestoreDeck{Deck: deck}}, sent: pane, unsend: un})
}

func (s *ovUndo) pausing(u *WindowView) core.ID {
	if id := u.State().InFront(); u.Overview.Deck.pausing(id) {
		return id
	}
	return ""
}

func sendName(u *WindowView, pane core.ID) string {
	if sh, ok := u.Overview.ShownOf(pane); ok {
		return "Send to " + sh.Title
	}
	return "Send"
}

const sendUnsent = "What you sent was already typed into it and can't be unsent."

func (s *ovUndo) unsent(u *WindowView, pane core.ID, un *ovUnsend) bool {
	if un == nil {
		return false
	}
	undone, copied := u.UnsendPR(un.wt, un.sent)
	if !undone {
		return false
	}
	who := "the agent"
	if ag, ok := u.State().Agent(un.sent.Agent); ok {
		who = ag.Name
	}
	text := "The text left " + who + "'s outbox; the card is back with it."
	if copied {
		text = "The text left " + who + "'s outbox and is on the clipboard; the card is back with the draft you started since."
	}
	u.Overview.Balloons.notice(u, ovBalloonNote{pane: pane, title: sendName(u, pane) + " undone", text: text})
	return true
}

func (s *ovUndo) pushDiscard(u *WindowView, pane, card core.ID, deck core.OverviewDeck) {
	name := "Discard"
	if sh, ok := u.Overview.ShownOf(pane); ok {
		name = fmt.Sprintf("Discard on %q", sh.Title)
	}
	s.add(ovUndoStep{name: name, cmds: []core.Command{core.RestoreDeck{Deck: deck}}, sent: pane, discarded: card})
}

func (s *ovUndo) Next(u *WindowView) string {
	if id := s.pausing(u); id != "" {
		return sendName(u, id)
	}
	if len(s.steps) == 0 {
		return ""
	}
	return s.steps[len(s.steps)-1].name
}

func (s *ovUndo) undo(u *WindowView) {
	if id := s.pausing(u); id != "" {
		un := u.Overview.Deck.pause.unsend
		u.Overview.Deck.keep(u)
		if !s.unsent(u, id, un) {
			u.Overview.Balloons.notice(u, ovBalloonNote{pane: id, title: "Kept", text: sendUnsent})
		}
		return
	}
	if len(s.steps) == 0 {
		return
	}
	step := s.steps[len(s.steps)-1]
	s.steps = s.steps[:len(s.steps)-1]
	s.run(u, step)
}

func (s *ovUndo) undoDiscard(u *WindowView, card core.ID) {
	i := slices.IndexFunc(s.steps, func(st ovUndoStep) bool { return st.discarded == card })
	if i < 0 {
		return
	}
	step := s.steps[i]
	s.steps = slices.Delete(s.steps, i, i+1)
	s.run(u, step)
}

func (s *ovUndo) run(u *WindowView, step ovUndoStep) {
	v := &u.Overview
	cant := ""
	switch {
	case step.discarded != "":
		card, _ := u.State().Card(step.discarded)
		switch {
		case card.RejectUndoable(u.Now()):
			u.Sink().Push(core.UndoReject{CardID: card.ID, At: u.Now()})
		case card.State == core.CardRejected:
			cant = "Its Discard can't be taken back any more: the agent acted on it, or its 10 seconds passed."
		}
	case step.sent != "" && step.unsend != nil && s.unsent(u, step.sent, step.unsend):
	case step.sent != "":
		cant = sendUnsent
	}
	for _, c := range step.cmds {
		u.Sink().Push(c)
	}
	if step.sent != "" {
		v.Deck.moved(u, v, step.sent, ovByHand)
	}
	if cant != "" {
		v.Balloons.notice(u, ovBalloonNote{pane: step.sent, title: "Brought back", text: cant})
	}
}

func (u *WindowView) OverviewUndoMenu() (title string, shown, enabled bool) {
	if !u.OverviewOpen() {
		return "Undo", false, false
	}
	if n := u.Overview.Undo.Next(u); n != "" {
		return "Undo " + n, true, true
	}
	return "Undo", true, false
}

func (u *WindowView) UndoOverview() { u.Overview.menuUndo = true }

func (v *OverviewView) followMenuUndo(u *WindowView) {
	if v.menuUndo {
		v.menuUndo = false
		v.Undo.undo(u)
	}
}
