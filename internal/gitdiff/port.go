package gitdiff

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func modeString(m git.Mode) string {
	if m == 0 {
		return ""
	}
	s := strconv.FormatUint(uint64(m), 8)
	for len(s) < 6 {
		s = "0" + s
	}
	return s
}

func modeOfString(s string) git.Mode {
	n, err := strconv.ParseUint(s, 8, 32)
	if err != nil {
		return 0
	}
	return git.Mode(n)
}

func kindOf(k git.ChangeKind) Kind {
	switch k {
	case git.Added:
		return Added
	case git.Deleted:
		return Deleted
	case git.Renamed:
		return Renamed
	case git.Untracked:
		return Untracked
	case git.Unmerged:
		return Unmerged
	}
	return Modified
}

func fileOf(c git.FileChange) File {
	f := File{
		Path: c.Path, OldPath: c.OldPath, Kind: kindOf(c.Kind),
		Staged: c.Staged, Unstaged: c.Unstaged, Binary: c.Binary,
		Added: c.Added, Deleted: c.Deleted,
		OldMode: modeString(c.OldMode), NewMode: modeString(c.NewMode),
		Size: c.Size,
	}
	if c.Kind == git.Unmerged {
		f.OldMode, f.NewMode = "", ""
	}
	return f
}

func fileDiffOf(d git.FileDiff) FileDiff {
	out := FileDiff{
		Path: d.Path, OldPath: d.OldPath, Binary: d.Binary,
		OldBlob: string(d.OldBlob), NewBlob: string(d.NewBlob),
		OldSize: d.OldSize, NewSize: d.NewSize,
	}
	for _, h := range d.Hunks {
		hk := Hunk{Header: h.Header, OldStart: h.OldStart, OldLines: h.OldLines, NewStart: h.NewStart, NewLines: h.NewLines,
			Lines: make([]Line, len(h.Lines))}
		for i, l := range h.Lines {
			hk.Lines[i] = Line{Kind: lineKindOf(l.Kind), Text: l.Text, OldNo: l.OldNo, NewNo: l.NewNo, NoNewline: l.NoNewline}
		}
		hk.ID = hunkID(hk)
		out.Hunks = append(out.Hunks, hk)
	}
	return out
}

func lineKindOf(k git.LineKind) LineKind {
	switch k {
	case git.Add:
		return AddedLine
	case git.Del:
		return Removed
	}
	return Context
}

func openOf(op git.Operation) Unfinished {
	switch op {
	case git.Merging:
		return OpenMerge
	case git.Rebasing:
		return OpenRebase
	case git.CherryPicking:
		return OpenCherryPick
	}
	return ""
}

func oids(list []string) []git.Oid {
	out := make([]git.Oid, 0, len(list))
	for _, s := range list {
		if s != "" {
			out = append(out, git.Oid(s))
		}
	}
	return out
}
