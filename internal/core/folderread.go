package core

import (
	"slices"
	"time"
)

const KindFolderRead ApprovalKind = "folder_read"

const (
	FolderReadParamShown = "folder"
	FolderReadParamPath  = "path"
	FolderReadParamWhy   = "why"
)

type FolderRead struct {
	Path    string    `json:"path"`
	Shown   string    `json:"shown,omitempty"`
	Session string    `json:"session"`
	At      time.Time `json:"at"`
}

func FolderReadRow(shown, path, why string) ApprovalItem {
	it := ApprovalItem{Kind: KindFolderRead, Ref: "folder-read:" + path, Title: FolderReadTitle, Detail: FolderReadSub,
		Params:   map[string]string{FolderReadParamShown: shown, FolderReadParamPath: path, FolderReadParamWhy: why},
		Editable: []string{FolderReadParamShown}}
	if shown == "" {
		it.Problem = FolderReadEmpty
	}
	return it
}

const (
	FolderReadTitle   = "The Concierge wants to read your project's folder"
	FolderReadSub     = "Pick the folder; it isn't one of bento's spaces yet"
	FolderReadWhat    = "Read, list and search text files, .env files too"
	FolderReadNot     = "Can't change or run anything. Can't read outside this folder."
	FolderReadNo      = "Don't Allow"
	folderReadAllow   = "Allow the Concierge to Read "
	FolderReadEmpty   = "Type or choose a folder first"
	FolderReadLooking = "bento is looking for the folder"
	FolderReadLink    = "A git link isn't a folder on this Mac yet"
)

func FolderReadRelative(typed string) string { return typed + " is relative: write it from ~ or /" }

func FolderReadNotThere(shown, nearest string) string {
	return FolderMissing(shown) + ": the nearest folder that does is " + nearest
}

const FolderReadWhereAsked = "the folder you type or choose on the card, and the folders inside it"

func FolderReadWhere(shown string) string {
	return shown + " and the folders inside it; a symlink that points outside is not followed"
}

func FolderReadUntil(shown, name string) string {
	if name == "" || name == "." || name == "/" {
		name = "the folder"
	}
	return name + " is added as a space, or you close this conversation"
}

func FolderReadAllow(shown string) string {
	if shown == "" {
		shown = "the Folder"
	}
	return folderReadAllow + shown
}

func FolderReadWho(program string) string { return "The Concierge: " + program + " on this Mac" }

type GrantFolderRead struct {
	Path, Shown string
	At          time.Time
}

type RevokeFolderRead struct{ Path string }

func (GrantFolderRead) isCommand()  {}
func (RevokeFolderRead) isCommand() {}

func (a *applier) applyFolderRead(cmd Command) error {
	switch c := cmd.(type) {
	case GrantFolderRead:
		if c.Path == "" {
			return ValidationError{"no folder to read"}
		}
		if a.s.Concierge.SessionID == "" {
			return ValidationError{"the Concierge has no conversation open"}
		}
		reads := slices.DeleteFunc(a.s.Concierge.FolderReads, func(r FolderRead) bool { return r.Path == c.Path })
		a.s.Concierge.FolderReads = append(reads, FolderRead{Path: c.Path, Shown: c.Shown, Session: a.s.Concierge.SessionID, At: c.At})
		a.emit(SettingsChanged{})
		return nil
	case RevokeFolderRead:
		n := len(a.s.Concierge.FolderReads)
		a.s.Concierge.FolderReads = slices.DeleteFunc(a.s.Concierge.FolderReads, func(r FolderRead) bool { return r.Path == c.Path })
		if len(a.s.Concierge.FolderReads) != n {
			a.emit(SettingsChanged{})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) FolderReadsStanding(home func(string) string) []FolderRead {
	var out []FolderRead
	for _, r := range s.Concierge.FolderReads {
		if r.Session != s.Concierge.SessionID {
			continue
		}
		if _, ok := s.SpaceAtFolder(r.Path, home); ok {
			continue
		}
		out = append(out, r)
	}
	return out
}
