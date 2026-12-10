package core

import (
	"slices"
	"strconv"
)

type IgnoredMode string

const (
	IgnoredChoose IgnoredMode = ""
	IgnoredAll    IgnoredMode = "all"
	IgnoredNone   IgnoredMode = "none"
)

var IgnoredModes = []IgnoredMode{IgnoredAll, IgnoredNone, IgnoredChoose}

func (m IgnoredMode) Label() string {
	switch m {
	case IgnoredAll:
		return "All"
	case IgnoredNone:
		return "None"
	}
	return "Choose"
}

type IgnoredChoice struct {
	Place ID          `json:"place,omitempty"`
	Mode  IgnoredMode `json:"mode,omitempty"`
	Off   []string    `json:"off,omitempty"`
	On    []string    `json:"on,omitempty"`
}

func (c IgnoredChoice) Starts(path string, over bool) bool {
	switch {
	case slices.Contains(c.Off, path):
		return false
	case slices.Contains(c.On, path):
		return true
	}
	return !over
}

func (c IgnoredChoice) Remembers(path string, over bool) bool {
	return c.Starts(path, over) == over
}

func (c IgnoredChoice) Taken(ig []MoveIgnored) []string {
	var out []string
	for _, p := range ig {
		switch c.Mode {
		case IgnoredNone:
			continue
		case IgnoredAll:
		default:
			if !c.Starts(p.Path, p.Over) {
				continue
			}
		}
		out = append(out, p.Path)
	}
	return out
}

func (s *State) IgnoredChoiceOf(space, place ID) IgnoredChoice {
	if sp, ok := s.Space(space); ok {
		for _, c := range sp.IgnoredChoices {
			if c.Place == place {
				return c
			}
		}
	}
	return IgnoredChoice{Place: place}
}

type RememberIgnoredChoice struct {
	SpaceID ID
	Choice  IgnoredChoice
}

func (RememberIgnoredChoice) isCommand() {}

func (a *applier) rememberIgnored(space ID, c IgnoredChoice) error {
	sp := a.s.space(space)
	if sp == nil {
		return NotFoundError{"space", space}
	}
	c.Off, c.On = slices.Clone(c.Off), slices.Clone(c.On)
	if c.Mode != IgnoredChoose {
		c.Off, c.On = nil, nil
	}
	sp.IgnoredChoices = slices.DeleteFunc(sp.IgnoredChoices, func(o IgnoredChoice) bool { return o.Place == c.Place })
	sp.IgnoredChoices = append(sp.IgnoredChoices, c)
	return nil
}

type SetRemEnvNoKeys struct {
	ID ID
	On bool
}

func (SetRemEnvNoKeys) isCommand() {}

func (p Place) TakesNoKeys() bool { return p.noKeys }

func (p Place) NoKeysWhy() string {
	return p.Name + " is set to take no files with keys or tokens (Settings › Remote Environments › " + p.Name + ")"
}

func (p Place) KeysStay(paths []string) (goes, stays []string) {
	if !p.noKeys {
		return slices.Clone(paths), nil
	}
	for _, q := range paths {
		if LooksSecret(q) {
			stays = append(stays, q)
		} else {
			goes = append(goes, q)
		}
	}
	return goes, stays
}

func KeysStayFoot(agent, place, from string, stays []string) string {
	if len(stays) == 0 {
		return ""
	}
	out := agent + " might not work on " + place + " without " + stays[0]
	if len(stays) > 1 {
		return out + " and " + strconv.Itoa(len(stays)-1) + " more: they stay on " + from
	}
	return out + ": it stays on " + from
}

func KeysStayedWords(stays []string, from, to string) string {
	if len(stays) == 0 {
		return ""
	}
	n := strconv.Itoa(len(stays)) + " files with keys or tokens stayed on "
	if len(stays) == 1 {
		n = "1 file with keys or tokens stayed on "
	}
	shown := stays
	more := ""
	if len(shown) > 3 {
		shown, more = shown[:3], " and "+strconv.Itoa(len(stays)-3)+" more"
	}
	list := ""
	for i, s := range shown {
		if i > 0 {
			list += ", "
		}
		list += s
	}
	return n + from + " (" + list + more + "): " + to + " is set to take no files with keys or tokens (Settings › Remote Environments › " + to + ")"
}

func NamesAndMore(paths []string, shown int) string {
	switch {
	case len(paths) == 0:
		return ""
	case len(paths) == 1:
		return paths[0]
	case len(paths) <= shown:
		out := paths[0]
		for _, p := range paths[1 : len(paths)-1] {
			out += ", " + p
		}
		return out + " and " + paths[len(paths)-1]
	}
	out := paths[0]
	for _, p := range paths[1:shown] {
		out += ", " + p
	}
	return out + " and " + strconv.Itoa(len(paths)-shown) + " more"
}

func AsideKept(place string) string {
	return "kept 7 days in bento's trash on " + place + "; Restore, on the move's balloon and in Recent Tabs, brings it back"
}

func AsideWithWords(stays []string, place string) string {
	if len(stays) == 0 {
		return AsideKept(place)
	}
	return "with what stays in it: " + NamesAndMore(stays, 2) + " · " + AsideKept(place)
}

func MoveLeavesWords(removeThere, from, once string) string {
	aside := "the folder on " + from + " is set aside " + once + ", kept 7 days in bento's trash on " + from
	switch removeThere {
	case "true":
		return aside
	case "false":
		return "the folder on " + from + " stays where it is"
	}
	return aside + "; if files git ignores or files with keys stay in it, it stays where it is"
}

func AndIgnoredIn(stays []string) string {
	if len(stays) == 0 {
		return ""
	}
	return ", and " + NamesAndMore(stays, 2) + " in it"
}

func IgnoredStayToo(stays []string) string {
	if len(stays) == 0 {
		return ""
	}
	verb := " stay"
	if len(stays) == 1 {
		verb = " stays"
	}
	return "; " + NamesAndMore(stays, 2) + verb + " in the folder too"
}

func KeysKeepFolderWhy(place, to string, keys []string) string {
	if len(keys) == 1 {
		return "The old folder stays on " + place + ": " + keys[0] + " isn't sent to " + to + ", so the copy in it is the only one"
	}
	return "The old folder stays on " + place + ": " + NamesAndMore(keys, 1) + " aren't sent to " + to + ", so the copies in it are the only ones"
}
