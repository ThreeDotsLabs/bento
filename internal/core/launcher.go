package core

import (
	"fmt"
	"slices"
	"strconv"
)

const (
	LauncherNoAnswer = "no-answer"
	LauncherUnknown  = "unknown-start"
	LauncherSetup    = "setup"
	LauncherAttach   = "attach"
	LauncherSignIn   = "sign-in"
	LauncherKey      = "key"
	LauncherOther    = "other"
	LauncherHelper   = "helper"
)

func LauncherInContainer(cause string) bool {
	switch cause {
	case LauncherNoAnswer, LauncherUnknown, LauncherAttach, LauncherHelper:
		return true
	}
	return false
}

const StartsUnansweredKind = "starts-unanswered"

const LauncherWarningKind = "launcher-warning"

const (
	WarnSudo         = "sudo"
	WarnClaudeConfig = "claude-config"
	WarnSettings     = "settings"
	WarnClaudeJSON   = "claude-json"
)

type StartsUnanswered struct{ PaneIDs []ID }

type TryStartsAgain struct{ PaneIDs []ID }

type LauncherWarned struct {
	PaneID  ID
	Warning string
}

func (StartsUnanswered) isCommand() {}
func (TryStartsAgain) isCommand()   {}
func (LauncherWarned) isCommand()   {}

func (a *applier) applyLauncher(cmd Command) error {
	switch c := cmd.(type) {
	case OpenNetwork:
		return a.openNetwork(c)
	case StartsUnanswered:
		return a.startsUnanswered(c.PaneIDs)
	case TryStartsAgain:
		a.dropNotices(StartsUnansweredKind)
		for _, id := range c.PaneIDs {
			if p := a.s.pane(id); p != nil && p.DidntStart() {
				if err := a.apply(RestartPane{PaneID: id}); err != nil {
					return err
				}
			}
		}
		return nil
	case LauncherWarned:
		return a.launcherWarned(c)
	}
	return ErrUnknownCommand
}

func (a *applier) dropNotices(kind string) {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == kind })
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) putNotice(n Notice, same func(Notice) bool) error {
	i := slices.IndexFunc(a.s.Notices, same)
	if i < 0 {
		return a.apply(AddNotice{Notice: n})
	}
	n.ID = a.s.Notices[i].ID
	a.s.Notices[i] = n
	a.emit(NoticesChanged{})
	return nil
}

func (a *applier) startsUnanswered(ids []ID) error {
	var still []ID
	for _, id := range ids {
		if p := a.s.pane(id); p != nil && p.DidntStart() && !slices.Contains(still, id) {
			still = append(still, id)
		}
	}
	if len(still) < 2 {
		a.dropNotices(StartsUnansweredKind)
		return nil
	}
	title, body := StartsUnansweredWords(a.s, still)
	n := Notice{Kind: StartsUnansweredKind, Title: title, Body: body, PaneIDs: still,
		Actions: []NoticeAction{
			{Label: "Try All Again", Cmd: TryStartsAgain{PaneIDs: still}},
			{Label: "Not Now", Cmd: NotNow{}, Plain: true},
		}}
	return a.putNotice(n, func(x Notice) bool { return x.Kind == StartsUnansweredKind })
}

func StartsUnansweredWords(s *State, ids []ID) (title, body string) {
	title = strconv.Itoa(len(ids)) + " agents didn't start"
	return title, "bento didn't answer their containers." + spacesOfPanes(s, ids)
}

func spacesOfPanes(s *State, ids []ID) string {
	var names []string
	for _, id := range ids {
		if sp := s.spaceOfPane(id); sp != nil && !slices.Contains(names, sp.Name) {
			names = append(names, sp.Name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return " In " + namesUpTo(names, sentenceNames) + "."
}

func (a *applier) launcherWarned(c LauncherWarned) error {
	if a.s.pane(c.PaneID) == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	same := func(x Notice) bool { return x.Kind == LauncherWarningKind && x.Warning == c.Warning }
	var ids []ID
	if i := slices.IndexFunc(a.s.Notices, same); i >= 0 {
		ids = slices.Clone(a.s.Notices[i].PaneIDs)
	}
	if !slices.Contains(ids, c.PaneID) {
		ids = append(ids, c.PaneID)
	}
	title, body := LauncherWarningWords(a.s, c.Warning, ids)
	if title == "" {
		return nil
	}
	return a.putNotice(Notice{Kind: LauncherWarningKind, Title: title, Body: body, PaneIDs: ids, Warning: c.Warning}, same)
}

func LauncherWarningWords(s *State, warning string, ids []ID) (title, body string) {
	who := "the agent"
	if len(ids) == 1 {
		if ag := s.agentByPane(ids[0]); ag != nil {
			who = AgentKindOfName(ag.Name).Name()
		}
	} else {
		who = fmt.Sprintf("%d agents", len(ids))
	}
	switch warning {
	case WarnClaudeJSON:
		title, body = who+" started without your ~/.claude.json", "It couldn't be copied into the sandbox, so Claude Code has only the keys bento sent."
	case WarnClaudeConfig:
		title, body = who+" started without bento's Claude Code settings", "They couldn't be written into the sandbox, so Claude Code starts with its own."
	case WarnSettings:
		title, body = who+" started without bento's hooks", "Its command has a --settings of its own and Claude Code reads one, so the tab won't show its status."
	case WarnSudo:
		title, body = who+" started without sudo's note", "bento couldn't write the note that says how sudo works in the sandbox."
	default:
		return "", ""
	}
	if len(ids) > 1 {
		body += spacesOfPanes(s, ids)
	}
	return title, body
}
