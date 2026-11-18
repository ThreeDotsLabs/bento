package core

import "strings"

type AddRemote struct {
	SpaceID      ID
	Name, Remote string
}

type AddRemoteRequested struct {
	SpaceID      ID
	Name, Remote string
}

type SpaceRemote struct {
	Name, URL, Repo string
}

func (AddRemote) isCommand()        {}
func (AddRemoteRequested) isEvent() {}

func RemoteNameWhy(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "Name the remote, as upstream"
	case strings.ContainsAny(strings.TrimSpace(name), " /:"):
		return "A remote's name is one word, as upstream"
	}
	return ""
}

func (a *applier) applyAddRemote(cmd Command) error {
	c, ok := cmd.(AddRemote)
	if !ok {
		return ErrUnknownCommand
	}
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if sp.NoGit {
		return ValidationError{NoGitWhy(sp.Name)}
	}
	if why := RemoteNameWhy(c.Name); why != "" {
		return ValidationError{why}
	}
	if strings.TrimSpace(c.Remote) == "" {
		return ValidationError{"Type the repository: owner/name or its URL"}
	}
	a.emit(AddRemoteRequested{SpaceID: sp.ID, Name: strings.TrimSpace(c.Name), Remote: strings.TrimSpace(c.Remote)})
	return nil
}
