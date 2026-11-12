package core

import (
	"slices"
	"strings"
)

type ApplyTypedSetting struct {
	Sentence string
	Change   SettingChange
}

type NoteTypedSetting struct {
	Sentence      string
	IDs           []ID
	Before, After string
}

func (ApplyTypedSetting) isCommand() {}
func (NoteTypedSetting) isCommand()  {}

type TypedSettingRequested struct {
	Sentence string
	Change   SettingChange
}

func (TypedSettingRequested) isEvent() {}

func (a *applier) applyTypedSetting(cmd Command) error {
	switch c := cmd.(type) {
	case ApplyTypedSetting:
		if strings.TrimSpace(c.Change.Key) == "" {
			return ValidationError{"no setting to change"}
		}
		if c.Change.SpaceID != "" {
			if _, ok := a.s.Space(c.Change.SpaceID); !ok {
				return ValidationError{"that space is gone"}
			}
		}
		a.emit(TypedSettingRequested{Sentence: c.Sentence, Change: c.Change})
		return nil
	case NoteTypedSetting:
		return a.noteTypedSetting(c)
	}
	return ErrUnknownCommand
}

func (a *applier) noteTypedSetting(c NoteTypedSetting) error {
	var changes []SettingsChange
	for _, id := range c.IDs {
		if ch, ok := a.s.SettingsChangeByID(id); ok {
			changes = append(changes, ch)
		}
	}
	if len(changes) == 0 {
		return nil
	}
	first, last := changes[0], changes[len(changes)-1]
	before, after := first.BeforeWords(), last.AfterWords()
	if c.Before != "" && c.After != "" {
		before, after = c.Before, c.After
	}
	title := first.Where() + ": " + before + " → " + after
	undo := []Command{UndoSettingsChanges{IDs: c.IDs}}
	n := Notice{ID: a.s.newID("notice"), Kind: TypedNoticeKind, Info: true, Until: a.now.Add(typedUndoFor), Title: title}
	n.Actions = []NoticeAction{
		{Label: "Undo", Cmd: UndoTyped{Sentence: c.Sentence, Cmds: undo}},
		{Label: "Not what I meant", Quiet: true, Cmd: UndoTyped{Sentence: c.Sentence, Cmds: undo, Misread: true}},
	}
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == TypedNoticeKind })
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
	a.emit(TypedRan{Sentence: c.Sentence, Steps: []string{title}})
	return nil
}
