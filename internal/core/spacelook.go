package core

import "strings"

type LookKey string

const (
	LookIcon   LookKey = "icon"
	LookColour LookKey = "colour"
)

type SetSpaceLook struct {
	SpaceID  ID
	Key      LookKey
	Value    string
	Mine     bool
	FromFile bool
	Project  bool
}

func (SetSpaceLook) isCommand() {}

type SpaceLookChanged struct {
	SpaceID ID
	Key     LookKey
	Value   string
	Project bool
}

func (SpaceLookChanged) isEvent() {}

func (a *applier) applySpaceLook(cmd Command) error {
	c, ok := cmd.(SetSpaceLook)
	if !ok {
		return ErrUnknownCommand
	}
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	value := strings.TrimSpace(c.Value)
	val, mine := &sp.Icon, &sp.IconMine
	switch c.Key {
	case LookIcon:
	case LookColour:
		val, mine = &sp.Colour, &sp.ColourMine
	default:
		return ValidationError{"a space's look is its icon or its colour, not " + string(c.Key)}
	}
	if *val == value && *mine == c.Mine {
		return nil
	}
	*val, *mine = value, c.Mine
	if !c.FromFile {
		a.emit(SpaceLookChanged{SpaceID: sp.ID, Key: c.Key, Value: value, Project: c.Project})
	}
	return nil
}
