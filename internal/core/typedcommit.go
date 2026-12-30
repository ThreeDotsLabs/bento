package core

import (
	"fmt"
	"strings"
)

type CommitTyped struct {
	WorktreeID ID
	Message    string
	Sentence   string
}

type TypedCommitMade struct {
	WorktreeID ID
	Sentence   string
	OID        string
	Files      int
}

type TypedCommitRefused struct {
	WorktreeID ID
	Message    string
}

type CommitRefusalShown struct{}

type CommitUndone struct {
	WorktreeID ID
	Message    string
	Pins       *DraftPins
}

type DraftPins struct {
	Pinned          []PinnedFile
	From            ID
	By              string
	ProposedMessage string
	UserPinned      bool
}

func (CommitTyped) isCommand()        {}
func (TypedCommitMade) isCommand()    {}
func (TypedCommitRefused) isCommand() {}
func (CommitRefusalShown) isCommand() {}
func (CommitUndone) isCommand()       {}

func (a *applier) applyTypedCommit(cmd Command) error {
	switch c := cmd.(type) {
	case CommitTyped:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if why := wt.Changes.commitRefused(c.Message, false); why != nil {
			return why
		}
		a.keepMessage(c.Message)
		a.emit(SettingsChanged{})
		a.emit(CommitRequested{WorktreeID: wt.ID, Message: c.Message, Typed: true, Sentence: c.Sentence})
		return nil
	case TypedCommitMade:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		undo := UndoCommit{WorktreeID: wt.ID, OID: c.OID}
		if wt.Changes.Pinned != nil {
			pins := wt.Changes.pins()
			undo.Pins = &pins
			wt.Changes.setPins(DraftPins{})
		}
		files := "files"
		if c.Files == 1 {
			files = "file"
		}
		a.typedNotice(Notice{
			Title: fmt.Sprintf("Committed %d %s in %s", c.Files, files, wt.DisplayName()),
			Actions: []NoticeAction{
				{Label: "Undo", Cmd: UndoTyped{Sentence: c.Sentence, Cmds: []Command{undo}}},
				{Label: "Not what I meant", Quiet: true, Cmd: UndoTyped{Sentence: c.Sentence, Cmds: []Command{undo}, Misread: true}},
			},
		})
		a.emit(ChangesChanged{wt.ID})
		return nil
	case TypedCommitRefused:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(wt.Changes.Message) != strings.TrimSpace(c.Message) {
			a.keepMessage(wt.Changes.Message)
		}
		wt.Changes.Message, wt.Changes.Amend = c.Message, false
		a.s.Settings.CommitFormHidden = false
		a.s.CommitRefused = wt.ID
		a.emit(ChangesChanged{wt.ID})
		a.emit(SettingsChanged{})
		return nil
	case CommitRefusalShown:
		a.s.CommitRefused = ""
		return nil
	case CommitUndone:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(wt.Changes.Message) == "" {
			wt.Changes.Message, wt.Changes.Amend = c.Message, false
		} else {
			a.keepMessage(c.Message)
			a.emit(SettingsChanged{})
		}
		if c.Pins != nil && wt.Changes.Pinned == nil {
			wt.Changes.setPins(*c.Pins)
		}
		a.emit(ChangesChanged{wt.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (c Changes) commitRefused(message string, amend bool) error {
	switch {
	case strings.TrimSpace(message) == "" && !amend:
		return ValidationError{"commit message must not be empty"}
	case c.Committing():
		return ValidationError{"a commit is running in this worktree"}
	}
	return nil
}

func (c Changes) pins() DraftPins {
	return DraftPins{Pinned: c.Pinned, From: c.From, By: c.By, ProposedMessage: c.ProposedMessage, UserPinned: c.UserPinned}
}

func (c *Changes) setPins(p DraftPins) {
	c.Pinned, c.From, c.By, c.ProposedMessage, c.UserPinned = p.Pinned, p.From, p.By, p.ProposedMessage, p.UserPinned
}

func (a *applier) keepMessage(message string) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return
	}
	h := append([]string{msg}, remove(a.s.Settings.CommitMessages, msg)...)
	if len(h) > CommitMessageHistory {
		h = h[:CommitMessageHistory]
	}
	a.s.Settings.CommitMessages = h
}
