package core

import "slices"

type FindSearch struct {
	Query          string   `json:"query,omitempty"`
	Case           bool     `json:"case,omitempty"`
	Words          bool     `json:"words,omitempty"`
	Regex          bool     `json:"regex,omitempty"`
	All            bool     `json:"all,omitempty"`
	Folders        []string `json:"folders,omitempty"`
	FolderWorktree ID       `json:"folderWorktree,omitempty"`
	Mask           string   `json:"mask,omitempty"`
}

func (f FindSearch) Equal(o FindSearch) bool {
	return f.Query == o.Query && f.Case == o.Case && f.Words == o.Words && f.Regex == o.Regex && f.All == o.All &&
		slices.Equal(f.Folders, o.Folders) && f.FolderWorktree == o.FolderWorktree && f.Mask == o.Mask
}

type SetFindWindowSearch struct{ Search FindSearch }

func (SetFindWindowSearch) isCommand() {}

func (a *applier) setFindWindowSearch(c SetFindWindowSearch) error {
	if a.s.FindWindow != nil && a.s.FindWindow.Equal(c.Search) {
		return nil
	}
	s := c.Search
	s.Folders = slices.Clone(s.Folders)
	a.s.FindWindow = &s
	a.emit(SettingsChanged{})
	return nil
}
