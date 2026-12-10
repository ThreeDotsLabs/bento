package core

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type FileOp string

const (
	FileOpCopy       FileOp = "copy"
	FileOpCut        FileOp = "cut"
	FileOpPaste      FileOp = "paste"
	FileOpMoveHere   FileOp = "move here"
	FileOpDuplicate  FileOp = "duplicate"
	FileOpDelete     FileOp = "delete"
	FileOpShow       FileOp = "show"
	FileOpDragMove   FileOp = "drag move"
	FileOpDragCopy   FileOp = "drag copy"
	FileOpTypePaths  FileOp = "type paths"
	FileOpFinderDrop FileOp = "finder drop"
	FileOpRename     FileOp = "rename"
	FileOpNew        FileOp = "new"
	FileOpCopyPath   FileOp = "copy path"
)

var FileOps = []FileOp{FileOpCopy, FileOpCut, FileOpPaste, FileOpMoveHere, FileOpDuplicate, FileOpDelete, FileOpShow,
	FileOpDragMove, FileOpDragCopy, FileOpTypePaths, FileOpFinderDrop, FileOpRename, FileOpNew, FileOpCopyPath}

var FileOpOnRemEnv = map[FileOp]bool{
	FileOpCopy: false, FileOpCut: false, FileOpPaste: false, FileOpMoveHere: false, FileOpDuplicate: false,
	FileOpDelete: true, FileOpShow: false, FileOpDragMove: true, FileOpDragCopy: false, FileOpTypePaths: true,
	FileOpFinderDrop: false, FileOpRename: true, FileOpNew: true, FileOpCopyPath: true,
}

func (s *State) RemEnvFileWhy(op FileOp, from, to ID) string {
	fh, th := s.worktreeRemEnv(from), s.worktreeRemEnv(to)
	if fh == "" && th == "" {
		return ""
	}
	if fh == th && FileOpOnRemEnv[op] {
		return ""
	}
	if fh != "" {
		return s.remEnvThingWhy(fh, "file")
	}
	if op == FileOpTypePaths {
		return s.remEnvThingWhy(th, "terminal")
	}
	return s.remEnvThingWhy(th, "folder")
}

func (s *State) RemEnvPathsWhy(op FileOp, paths []string, to ID) string {
	th := s.worktreeRemEnv(to)
	for _, p := range paths {
		id, _, on, err := remenv.RemEnvPathOf(p)
		if err != nil {
			return "This path leaves its remote environment's folder"
		}
		fh := ID("")
		if on {
			fh = ID(id)
		}
		if fh == "" && th == "" {
			continue
		}
		if fh == th && FileOpOnRemEnv[op] {
			continue
		}
		if fh != "" {
			return s.remEnvThingWhy(fh, "file")
		}
		return s.remEnvThingWhy(th, "folder")
	}
	return ""
}

func CantOnRemEnv(op FileOp, why string) string {
	verb := map[FileOp]string{
		FileOpCopy: "copy", FileOpCut: "cut", FileOpPaste: "paste", FileOpMoveHere: "move here",
		FileOpDuplicate: "duplicate", FileOpDelete: "delete", FileOpShow: "show it in Finder",
		FileOpDragMove: "move", FileOpDragCopy: "copy", FileOpTypePaths: "type its path",
		FileOpFinderDrop: "copy", FileOpRename: "rename", FileOpNew: "make it", FileOpCopyPath: "copy its path",
	}[op]
	return "Can't " + verb + ": " + strings.ToLower(why[:1]) + why[1:]
}

func (s *State) worktreeRemEnv(id ID) ID {
	if id == "" {
		return ""
	}
	if _, wt := s.worktree(id); wt != nil {
		return wt.RemEnv
	}
	return ""
}

func (s *State) remEnvThingWhy(id ID, thing string) string {
	if h, ok := s.RemEnv(id); ok {
		return "This " + thing + " is on " + h.Name
	}
	return "This " + thing + " is in a remote environment no longer in bento"
}

func (s *State) pasteOnRemEnvWhy(c PasteFiles) (FileOp, string) {
	if c.Sources == nil {
		op := FileOpPaste
		if c.Move {
			op = FileOpMoveHere
		}
		return op, s.RemEnvFileWhy(op, "", c.WorktreeID)
	}
	op := FileOpDragCopy
	switch {
	case c.Mode == PasteDuplicate:
		op = FileOpDuplicate
	case c.Move:
		op = FileOpDragMove
	}
	if why := s.RemEnvPathsWhy(op, c.Sources, c.WorktreeID); why != "" {
		return op, why
	}
	return op, ""
}

func (s *State) BaseCheckoutFor(sp Space, wt Worktree, base string) (checkout Worktree, why string, found bool) {
	var other, mac *Worktree
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if w.Branch != base || w.ID == wt.ID {
			continue
		}
		if w.RemEnv == wt.RemEnv {
			return *w, "", true
		}
		if w.RemEnv == "" && mac == nil {
			mac = &sp.Worktrees[i]
		}
		if other == nil {
			other = &sp.Worktrees[i]
		}
	}
	if mac != nil {
		return *mac, "", true
	}
	if other == nil {
		return Worktree{}, "", false
	}
	return Worktree{}, "This worktree is on " + s.machineName(wt.RemEnv) + " and " + base + "'s checkout on " + s.machineName(other.RemEnv) + ": git there doesn't have its commits", false
}

func (s *State) MachineName(remEnv ID) string { return s.machineName(remEnv) }

func (s *State) machineName(remEnv ID) string {
	if remEnv == "" {
		return "this Mac"
	}
	if h, ok := s.RemEnv(remEnv); ok {
		return h.Name
	}
	return "a remote environment no longer in bento"
}
