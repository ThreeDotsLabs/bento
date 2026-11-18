package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const TypedNoticeKind = "typed"

const typedUndoFor = 10 * time.Second

type TypedStep struct {
	Label string
	Where string
	Cmd   Command
}

type RunTyped struct {
	Sentence string
	Steps    []TypedStep
}

type UndoTyped struct {
	Sentence string
	Cmds     []Command
	Misread  bool
	Stays    []TypedWorktree
}

type TypedWorktree struct {
	SpaceID ID
	Branch  string
}

type AskRemoveWorktree struct {
	SpaceID ID
	Branch  string
}

type MarkMisread struct{ Sentence string }

type SetLocalCommands struct {
	Off   bool
	NoLog bool
}

func (RunTyped) isCommand()          {}
func (UndoTyped) isCommand()         {}
func (AskRemoveWorktree) isCommand() {}
func (MarkMisread) isCommand()       {}
func (SetLocalCommands) isCommand()  {}

type TypedRan struct {
	Sentence string
	Steps    []string
}

type TypedUndone struct{ Sentence string }

type TypedMisread struct{ Sentence string }

func (TypedRan) isEvent()     {}
func (TypedUndone) isEvent()  {}
func (TypedMisread) isEvent() {}

func (a *applier) applyTyped(cmd Command) error {
	switch c := cmd.(type) {
	case RunTyped:
		return a.runTyped(c)
	case UndoTyped:
		var errs []error
		for _, u := range c.Cmds {
			var missing NotFoundError
			if err := a.apply(u); err != nil && !errors.As(err, &missing) {
				errs = append(errs, err)
			}
		}
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == TypedNoticeKind })
		undone := len(c.Cmds) > 0
		if undone {
			a.emit(TypedUndone{c.Sentence})
		}
		if c.Misread {
			title := "Noted"
			if undone {
				title = "Undone and noted"
			}
			a.misread(c.Sentence, title, c.Stays)
		}
		a.emit(NoticesChanged{})
		return errors.Join(errs...)
	case AskRemoveWorktree:
		return ValidationError{fmt.Sprintf("the worktree %s is not there: it is still being created, or its creation failed", c.Branch)}
	case MarkMisread:
		if strings.TrimSpace(c.Sentence) == "" {
			return ValidationError{"no sentence"}
		}
		a.misread(c.Sentence, "Noted", nil)
		a.emit(NoticesChanged{})
		return nil
	case SetLocalCommands:
		if a.s.Settings.NoLocalCommands == c.Off && a.s.Settings.NoCommandLog == c.NoLog {
			return nil
		}
		a.s.Settings.NoLocalCommands, a.s.Settings.NoCommandLog = c.Off, c.NoLog
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) misread(sentence, title string, stays []TypedWorktree) {
	a.emit(TypedMisread{sentence})
	n := Notice{
		ID: a.s.newID("notice"), Kind: TypedNoticeKind, Info: true, Until: a.now.Add(typedUndoFor / 2),
		Title: title, Body: fmt.Sprintf("“%s” is kept for the next training.", sentence),
	}
	if len(stays) > 0 {
		n.Until = a.now.Add(typedUndoFor)
		n.Title += " · " + a.staysText(stays)
		for _, w := range stays {
			label := "Remove Worktree"
			if len(stays) > 1 {
				label = "Remove " + w.Branch
			}
			n.Actions = append(n.Actions, NoticeAction{Label: label, Plain: true, Cmd: AskRemoveWorktree(w)})
		}
	}
	a.s.Notices = append(a.s.Notices, n)
}

func (a *applier) staysText(stays []TypedWorktree) string {
	if len(stays) > 1 {
		return fmt.Sprintf("%d worktrees stay", len(stays))
	}
	name := stays[0].Branch
	if sp := a.s.space(stays[0].SpaceID); sp != nil {
		name = sp.Name + " › " + name
	}
	return "the worktree " + name + " stays"
}

func (a *applier) runTyped(c RunTyped) error {
	if len(c.Steps) == 0 {
		return ValidationError{"nothing to run"}
	}
	for _, st := range c.Steps {
		if !typedAllowed(st.Cmd) {
			return ValidationError{fmt.Sprintf("%T is not run from a typed sentence", st.Cmd)}
		}
	}
	var undo []Command
	var stays []TypedWorktree
	var lines, labels []string
	for _, st := range c.Steps {
		before := a.s.ActiveWorktreeID
		_, wtBefore := a.s.worktree(before)
		var tabBefore ID
		if wtBefore != nil {
			tabBefore = wtBefore.ActiveTabID
		}
		if err := a.apply(st.Cmd); err != nil {
			return err
		}
		switch cmd := st.Cmd.(type) {
		case NewTab:
			if _, wt := a.s.worktree(cmd.WorktreeID); wt != nil && len(wt.Tabs) > 0 {
				undo = append(undo, CloseTab{ID: wt.Tabs[len(wt.Tabs)-1].ID, Now: true})
			}
			if before != "" && before != cmd.WorktreeID {
				undo = append(undo, OpenWorktree{ID: before})
			}
		case OpenWorktree:
			if before != "" && before != cmd.ID {
				undo = append(undo, OpenWorktree{ID: before})
				if tabBefore != "" {
					undo = append(undo, SelectTab{ID: tabBefore})
				}
			}
		case NewWorktree:
			stays = append(stays, TypedWorktree{SpaceID: cmd.SpaceID, Branch: strings.TrimSpace(cmd.Branch)})
		}
		line := st.Label
		if st.Where != "" {
			line += " in " + st.Where
		}
		lines, labels = append(lines, line), append(labels, line)
	}
	slices.Reverse(undo)
	n := Notice{ID: a.s.newID("notice"), Kind: TypedNoticeKind, Info: true, Until: a.now.Add(typedUndoFor), Title: lines[0]}
	if len(lines) > 1 {
		n.Title = fmt.Sprintf("Ran %d commands", len(lines))
		n.Body = strings.Join(lines, "\n")
	}
	if len(undo) > 0 {
		n.Actions = append(n.Actions, NoticeAction{Label: "Undo", Cmd: UndoTyped{Sentence: c.Sentence, Cmds: undo, Misread: true}})
	}
	if len(undo) == 0 || len(stays) > 0 {
		n.Actions = append(n.Actions, NoticeAction{Label: "Not what I meant", Quiet: true, Cmd: UndoTyped{Sentence: c.Sentence, Cmds: undo, Misread: true, Stays: stays}})
	}
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == TypedNoticeKind })
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
	a.emit(TypedRan{Sentence: c.Sentence, Steps: labels})
	return nil
}

func typedAllowed(cmd Command) bool {
	switch cmd.(type) {
	case NewTab, OpenWorktree, NewWorktree:
		return true
	}
	return false
}
