package core

type AllowGiven struct {
	In    SandboxType `json:"in,omitempty"`
	Ended bool        `json:"ended,omitempty"`
}

func (sp Space) AllowRead(next Sandbox, unread bool) (EditsMode, *AllowGiven) {
	given := sp.AllowGiven
	if given == nil && sp.Sandbox.Edits == EditsAllow {
		given = &AllowGiven{In: sp.Sandbox.Type}
	}
	switch {
	case unread:
		return next.Edits, given
	case next.Edits != EditsAllow:
		return next.Edits, nil
	case given == nil:
		return EditsAllow, &AllowGiven{In: next.Type}
	case given.Ended || given.In != next.Type:
		return EditsAsk, &AllowGiven{In: given.In, Ended: true}
	}
	return EditsAllow, given
}

type SetAllowGiven struct {
	SpaceID ID
	Given   *AllowGiven
}

func (SetAllowGiven) isCommand() {}

func (sp *Space) allowSet(was Sandbox) {
	switch {
	case sp.Sandbox.Edits == EditsAllow:
		sp.AllowGiven = &AllowGiven{In: sp.Sandbox.Type}
	case sp.AllowGiven != nil:
		sp.AllowGiven = &AllowGiven{In: sp.AllowGiven.In, Ended: true}
	case was.Edits == EditsAllow:
		sp.AllowGiven = &AllowGiven{In: was.Type, Ended: true}
	}
}
