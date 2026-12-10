package core

import (
	"strings"
	"time"
)

const ThisMac = "This Mac"

const thisComputer = "This Computer"

func NamesThisMac(place string) bool {
	return strings.EqualFold(place, ThisMac) || strings.EqualFold(place, thisComputer)
}

const NewWorktreesOnLabel = "New worktrees on"

type SetSpaceNewWorktreesOn struct {
	SpaceID ID
	RemEnv  ID
}

func (SetSpaceNewWorktreesOn) isCommand() {}

type SetTaskPlace struct {
	SpaceID ID
	RemEnv  ID
}

type SetLastPlace struct{ On bool }

const LastPlaceLabel = "Start where you last started"

func (SetTaskPlace) isCommand() {}
func (SetLastPlace) isCommand() {}

func (s *State) SheetPlace(space ID, now time.Time) (h RemEnv, why string, ok bool) {
	last, kept := s.LastPlace(space)
	if !kept {
		return s.DefaultPlace(space, now)
	}
	if last == "" {
		return RemEnv{}, "", false
	}
	h, _ = s.RemEnv(last)
	if why := s.RemEnvPlaceWhy(h, space, now); why != "" {
		return h, why, false
	}
	return h, "", true
}

func (s *State) DefaultPlace(space ID, now time.Time) (h RemEnv, why string, ok bool) {
	sp, found := s.Space(space)
	if !found || sp.NewWorktreesOn == "" {
		return RemEnv{}, "", false
	}
	h, found = s.RemEnv(sp.NewWorktreesOn)
	if !found {
		return RemEnv{}, "", false
	}
	if why := s.RemEnvPlaceWhy(h, space, now); why != "" {
		return h, why, false
	}
	return h, "", true
}

func (s *State) placeName(remEnv ID) string {
	if h, ok := s.RemEnv(remEnv); ok {
		return h.Name
	}
	return ThisMac
}

func (a *applier) applyDefaultPlace(cmd Command) error {
	var c SetSpaceNewWorktreesOn
	switch cmd := cmd.(type) {
	case SetSpaceNewWorktreesOn:
		c = cmd
	case SetTaskPlace:
		return a.setTaskPlace(cmd)
	case SetLastPlace:
		if a.s.Settings.LastPlaceOff == cmd.On {
			a.s.Settings.LastPlaceOff = !cmd.On
			a.emit(SettingsChanged{})
		}
		return nil
	default:
		return ErrUnknownCommand
	}
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if c.RemEnv != "" && a.s.remEnv(c.RemEnv) == nil {
		return NotFoundError{"remote environment", c.RemEnv}
	}
	if sp.NewWorktreesOn != c.RemEnv {
		a.made(macChange(*sp, NewWorktreesOnKey, NewWorktreesOnLabel, a.s.placeName(sp.NewWorktreesOn), a.s.placeName(c.RemEnv)))
		sp.NewWorktreesOn = c.RemEnv
		a.emit(SettingsChanged{})
	}
	return nil
}

func (s *State) LastPlace(space ID) (remEnv ID, kept bool) {
	sp, found := s.Space(space)
	if !found || s.Settings.LastPlaceOff || !sp.TaskPlaceKept {
		return "", false
	}
	if sp.TaskPlace != "" {
		if _, ok := s.RemEnv(sp.TaskPlace); !ok {
			return "", false
		}
	}
	return sp.TaskPlace, true
}

func (a *applier) setTaskPlace(c SetTaskPlace) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if c.RemEnv != "" && a.s.remEnv(c.RemEnv) == nil {
		return NotFoundError{"remote environment", c.RemEnv}
	}
	sp.TaskPlace, sp.TaskPlaceKept = c.RemEnv, true
	return nil
}

func OnRemEnvWords(h RemEnv) string { return "On " + h.Name }

func RemEnvShellWords(h RemEnv, inSandbox bool) string {
	if inSandbox {
		return OnRemEnvWords(h) + " · in a container like its agents'"
	}
	who := ""
	if h.Facts.Account != "" {
		who = ", as " + h.Facts.Account
	}
	return OnRemEnvWords(h) + who + " · outside the agents' containers"
}

func RemEnvAgentWords(h RemEnv) string { return "Docker on " + h.Name }
