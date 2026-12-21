package core

import (
	"slices"
	"strings"
	"time"
)

type AgentNote struct {
	ID      ID        `json:"id"`
	Text    string    `json:"text"`
	CardID  ID        `json:"cardId,omitempty"`
	Created time.Time `json:"created,omitzero"`
}

type NotesTold struct {
	AgentID ID
	NoteIDs []ID
}

func (NotesTold) isCommand() {}

type TellAgent struct {
	AgentID ID
	Text    string
	At      time.Time
}

func (TellAgent) isCommand() {}

type NotesChanged struct{ AgentID ID }

func (NotesChanged) isEvent() {}

func (a *applier) applyNotes(cmd Command) error {
	switch c := cmd.(type) {
	case TellAgent:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.noteAgent(ag, strings.TrimSpace(c.Text), "", c.At)
		return nil
	case NotesTold:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		n := len(ag.Notes)
		ag.Notes = slices.DeleteFunc(ag.Notes, func(it AgentNote) bool { return slices.Contains(c.NoteIDs, it.ID) })
		if len(ag.Notes) != n {
			a.emit(NotesChanged{ag.ID})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) noteAgent(ag *Agent, text string, cardID ID, at time.Time) {
	if ag == nil || text == "" {
		return
	}
	if a.s.addNote(ag, text, cardID, at) {
		a.emit(OutboxChanged{ag.ID})
		return
	}
	a.emit(NotesChanged{ag.ID})
}

func (s *State) addNote(ag *Agent, text string, cardID ID, at time.Time) (inOutbox bool) {
	if f, _ := FactsOf(s.paneKind(ag.PaneID)); f.NotesThroughOutbox {
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: s.newID("ob"), WorktreeID: ag.WorktreeID, Text: text, CardID: cardID, Note: true, Created: at})
		return true
	}
	ag.Notes = append(ag.Notes, AgentNote{ID: s.newID("nt"), Text: text, CardID: cardID, Created: at})
	return false
}

func (a *applier) dropCardNotes(ag *Agent, cardID ID) {
	n := len(ag.Notes)
	ag.Notes = slices.DeleteFunc(ag.Notes, func(it AgentNote) bool { return it.CardID == cardID })
	if len(ag.Notes) != n {
		a.emit(NotesChanged{ag.ID})
	}
}

func (s *State) upgradeNotes() {
	for i := range s.Agents {
		ag := &s.Agents[i]
		if f, _ := FactsOf(s.paneKind(ag.PaneID)); f.NotesThroughOutbox {
			continue
		}
		ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool {
			if !it.Note {
				return false
			}
			if it.Text != "" {
				ag.Notes = append(ag.Notes, AgentNote{ID: it.ID, Text: it.Text, CardID: it.CardID, Created: it.Created})
			}
			return true
		})
	}
}
