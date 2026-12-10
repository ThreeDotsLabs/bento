package core

import (
	"path/filepath"
	"strings"
	"time"
)

type SecureInput struct {
	Held      bool
	KeysIn    ID
	TurnedOff bool
	Holder    string
}

func SecureInputSentence(program string) string {
	return PasswordAskedSentence(program) + " While you type it, other apps on this Mac can't read your keys. It ends with the prompt, or when you leave this pane or bento."
}

func PasswordAskedSentence(program string) string {
	who := "This terminal"
	if program != "" {
		who = program
	}
	return who + " is asking for a password."
}

const SecureKeyboardEntryNote = "Other apps on this Mac can't read what you type in bento while its window is in front. It stays on until you untick it in the bento menu."

const SecureEntryNoteFor = 10 * time.Second

type SetSecurePrompts struct{ Off bool }

type SetSecureKeyboardEntry struct{ On bool }

type TurnOffSecureInput struct{}

type SecureInputHeld struct{ On bool }

type SecureInputHolder struct{ Name string }

type SecureInputKeys struct{ PaneID ID }

func (SetSecurePrompts) isCommand()       {}
func (SetSecureKeyboardEntry) isCommand() {}
func (TurnOffSecureInput) isCommand()     {}
func (SecureInputHeld) isCommand()        {}
func (SecureInputHolder) isCommand()      {}
func (SecureInputKeys) isCommand()        {}

type SecureInputChanged struct{}

func (SecureInputChanged) isEvent() {}

func (s *State) SecureInputWanted() bool {
	if s.WindowAway || s.SecureInput.TurnedOff {
		return false
	}
	if s.Settings.SecureKeyboardEntry {
		return true
	}
	return !s.Settings.NoSecurePrompts && s.PaneAtPrompt(s.SecureInput.KeysIn)
}

func (s *State) PaneAtPrompt(id ID) bool {
	if id == "" {
		return false
	}
	p := s.pane(id)
	return p != nil && p.PasswordPrompt
}

func (s *State) AnyAtPrompt() bool { return s.anyAtPrompt() }

func (s *State) anyAtPrompt() bool { return len(s.PanesAtPrompt()) > 0 }

func (s *State) PanesAtPrompt() []ID {
	var out []ID
	add := func(tabs []Tab) {
		for j := range tabs {
			t := &tabs[j]
			for i := range t.Panes {
				p := &t.Panes[i]
				if p.PasswordPrompt {
					out = append(out, p.ID)
				}
			}
		}
	}
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			add(s.Spaces[i].Worktrees[j].Tabs)
		}
	}
	add(s.Terminal.Tabs)
	return out
}

func (a *applier) applySecureInput(cmd Command) error {
	si := &a.s.SecureInput
	switch c := cmd.(type) {
	case SetSecurePrompts:
		if a.s.Settings.NoSecurePrompts != c.Off {
			a.s.Settings.NoSecurePrompts = c.Off
			a.emit(SettingsChanged{})
		}
		return nil
	case SetSecureKeyboardEntry:
		if a.s.Settings.SecureKeyboardEntry == c.On {
			return nil
		}
		a.s.Settings.SecureKeyboardEntry = c.On
		if c.On && !a.s.Settings.SecureEntryTold {
			a.s.Settings.SecureEntryTold = true
			a.s.Notices = append(a.s.Notices, Notice{
				ID: a.s.newID("notice"), Info: true,
				Title: "Secure Keyboard Entry is on", Body: SecureKeyboardEntryNote,
				Until: a.now.Add(SecureEntryNoteFor),
			})
			a.emit(NoticesChanged{})
		}
		a.emit(SettingsChanged{})
		return nil
	case TurnOffSecureInput:
		if a.s.Settings.SecureKeyboardEntry {
			a.s.Settings.SecureKeyboardEntry = false
			a.emit(SettingsChanged{})
		}
		if a.s.anyAtPrompt() && !si.TurnedOff {
			si.TurnedOff = true
			a.emit(SecureInputChanged{})
		}
		return nil
	case SecureInputHeld:
		if si.Held != c.On {
			si.Held = c.On
			a.emit(SecureInputChanged{})
		}
		return nil
	case SecureInputHolder:
		if si.Holder != c.Name {
			si.Holder = c.Name
			a.emit(SecureInputChanged{})
		}
		return nil
	case SecureInputKeys:
		if si.KeysIn != c.PaneID {
			si.KeysIn = c.PaneID
			a.emit(SecureInputChanged{})
		}
		return nil
	}
	return ErrUnknownCommand
}

func PromptProgram(p Pane) string {
	if len(p.Running.Argv) > 0 {
		return filepath.Base(p.Running.Argv[0])
	}
	if p.Cmd != nil {
		if f := strings.Fields(p.Cmd.Line); len(f) > 0 {
			return filepath.Base(f[0])
		}
	}
	return ""
}
