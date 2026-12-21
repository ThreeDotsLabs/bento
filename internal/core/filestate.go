package core

import "strings"

type SpaceFileKind int

const (
	FileFine SpaceFileKind = iota
	FileHasError
	FileWaitsNew
	FileWaitsInUse
	FileWaitsChanged
	FileNotAllowed
)

func (k SpaceFileKind) Waits() bool {
	return k == FileWaitsNew || k == FileWaitsInUse || k == FileWaitsChanged
}

type SpaceFileError struct {
	Head string
	Path string
	Line int
	Good bool
}

type SpaceFileState struct {
	Kind             SpaceFileKind
	Waiting, Refused int
	Error            *SpaceFileError
	Key              string
}

func (s *State) FileStateOf(sp Space) SpaceFileState {
	if sp.Path == "" {
		return SpaceFileState{}
	}
	var st SpaceFileState
	asking := sp.Team.Asking()
	st.Waiting = len(asking)
	for _, c := range sp.Team.Waiting {
		if c.Kept {
			st.Refused++
		}
	}
	switch {
	case sp.FileError != nil:
		st.Kind, st.Error = FileHasError, sp.FileError
		st.Key = "error\x00" + sp.FileError.Path + "\x00" + sp.FileError.Head
	case st.Waiting > 0 && sp.Team.InUseWithoutRecord():
		st.Kind = FileWaitsInUse
	case st.Waiting > 0 && s.NeverAnswered(sp.ID):
		st.Kind = FileWaitsNew
	case st.Waiting > 0:
		st.Kind = FileWaitsChanged
	case st.Refused > 0:
		st.Kind = FileNotAllowed
	}
	if st.Kind.Waits() {
		st.Key = "waits\x00" + strings.Join(TeamShown(asking), "\x01")
	}
	return st
}

func (s *State) FileCardShows(sp Space) bool {
	st := s.FileStateOf(sp)
	return (st.Kind.Waits() || st.Kind == FileHasError) && st.Key != sp.FileAside
}

type SetSpaceFileError struct {
	SpaceID ID
	Error   *SpaceFileError
}

type PutFileAside struct {
	SpaceID ID
	Key     string
}

func (SetSpaceFileError) isCommand() {}
func (PutFileAside) isCommand()      {}

func (a *applier) applyFileState(cmd Command) error {
	switch c := cmd.(type) {
	case SetSpaceFileError:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if (sp.FileError == nil) == (c.Error == nil) && (c.Error == nil || *sp.FileError == *c.Error) {
			return nil
		}
		if c.Error != nil {
			e := *c.Error
			sp.FileError = &e
		} else {
			sp.FileError = nil
		}
		return nil
	case PutFileAside:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Key == "" {
			return ValidationError{"nothing of " + sp.Name + "'s space.yml to put aside"}
		}
		sp.FileAside = c.Key
		return nil
	}
	return ErrUnknownCommand
}
