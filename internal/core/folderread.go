package core

import (
	"fmt"
	"slices"
	"time"
)

const KindFolderRead ApprovalKind = "folder_read"

const (
	FolderReadParamShown = "folder"
	FolderReadParamPath  = "path"
	FolderReadParamWhy   = "why"
	FolderReadParamLine  = "line"
)

type FolderRead struct {
	Path    string    `json:"path"`
	Shown   string    `json:"shown,omitempty"`
	Session string    `json:"session"`
	At      time.Time `json:"at"`
}

func FolderReadRow(shown, path, why string) ApprovalItem {
	it := ApprovalItem{Kind: KindFolderRead, Ref: "folder-read:" + path, Title: FolderReadTitle, Detail: why,
		Params:   map[string]string{FolderReadParamShown: shown, FolderReadParamPath: path, FolderReadParamWhy: why},
		Editable: []string{FolderReadParamShown}}
	if shown == "" {
		it.Detail, it.Problem = FolderReadSub, FolderReadEmpty
	}
	return it
}

type FolderReadAsk struct{ Shown, Path, Why, Problem string }

func FolderReadRows(asks []FolderReadAsk, line string) []ApprovalItem {
	rows := make([]ApprovalItem, 0, len(asks))
	for _, a := range asks {
		ref := "folder-read-one-of:" + a.Path
		if a.Path == "" {
			ref += a.Shown
		}
		rows = append(rows, ApprovalItem{Kind: KindFolderRead, Ref: ref, Title: "Read " + a.Shown, Detail: a.Why, Problem: a.Problem, TickWhy: a.Problem,
			Params: map[string]string{FolderReadParamShown: a.Shown, FolderReadParamPath: a.Path, FolderReadParamWhy: a.Why, FolderReadParamLine: line}})
	}
	return rows
}

func (c ApprovalCard) ReadsFolders() bool { return len(c.Items) > 0 && readsFolders(c.Items) }

func readsFolders(items []ApprovalItem) bool {
	return !slices.ContainsFunc(items, func(it ApprovalItem) bool { return it.Kind != KindFolderRead })
}

func (c ApprovalCard) folderReadLabel() string {
	if len(c.Items) == 1 {
		return FolderReadAllow(c.Items[0].Param(FolderReadParamShown))
	}
	var ticked []string
	for _, it := range c.Items {
		if !it.Off {
			ticked = append(ticked, it.Param(FolderReadParamShown))
		}
	}
	switch len(ticked) {
	case 0:
		return folderReadAllow + "the Folders"
	case 1:
		return FolderReadAllow(ticked[0])
	}
	return fmt.Sprintf(folderReadAllow+"%d Folders", len(ticked))
}

func (c ApprovalCard) FolderReadWaits() string {
	switch {
	case c.Ticked() > 0:
		return c.Blocked()
	case !slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return it.Problem == "" }):
		return "None of these folders can be read"
	}
	return "Tick a folder first"
}

const (
	FolderReadTitle     = "The Concierge wants to read a folder on this Mac"
	FolderReadSub       = "Pick the folder your projects are in, or one project's folder"
	FolderReadWhat      = "Read, list and search text files, .env files too"
	FolderReadNot       = "Can't change or run anything. Can't read outside this folder, or files there that look like keys or sign-ins."
	FolderReadNotThese  = "Can't change or run anything. Can't read outside these folders, or files there that look like keys or sign-ins."
	FolderReadUntilEach = "you close this conversation, or sooner for a folder you add as a space"
	FolderReadNo        = "Don't Allow"
	folderReadAllow     = "Allow the Concierge to Read "
	FolderReadEmpty     = "Type or choose a folder first"
	FolderReadLooking   = "Bento is looking for the folder"
	FolderReadLink      = "A git link isn't a folder on this Mac yet"
	FolderReadHome      = "That is your whole home folder, " + folderReadHomeHas
	FolderReadAboveHome = "That folder holds your whole home folder, " + folderReadHomeHas
	folderReadHomeHas   = "with your keys and other apps' files in it. Pick the folder your projects are in."
)

func FolderReadsTitle(n int) string {
	return fmt.Sprintf("The Concierge wants to read %d folders on this Mac", n)
}

func FolderReadRelative(typed string) string { return typed + " is relative: write it from ~ or /" }

func FolderReadNotThere(shown, nearest string) string {
	return FolderMissing(shown) + ": the nearest folder that does is " + nearest
}

const FolderReadWhereAsked = "the folder you type or choose on the card, and the folders inside it"

func FolderReadWhere(shown string) string {
	return shown + " and the folders inside it; a symlink that points outside is not followed"
}

func FolderReadUntil(shown, name string) string {
	if name == "" || name == "." || name == "/" || name == "~" {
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
