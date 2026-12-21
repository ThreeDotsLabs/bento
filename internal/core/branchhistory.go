package core

import (
	"path"
	"strings"
)

type BranchSide string

const (
	SideAuto    BranchSide = ""
	SideChanges BranchSide = "changes"
	SideHistory BranchSide = "history"
	SidePR      BranchSide = "pr"
)

const HistoryStep = 10

type HistoryView struct {
	Ref         string `json:"ref,omitempty"`
	MainOpen    bool   `json:"-"`
	Shown       int    `json:"-"`
	Open        string `json:"-"`
	ChangesOpen string `json:"changesOpen,omitempty"`
	Left        string `json:"left,omitempty"`
	DiffOID     string `json:"diffOid,omitempty"`
	DiffPath    string `json:"diffPath,omitempty"`
	InDiff      bool   `json:"inDiff,omitempty"`
	Gone        string `json:"gone,omitempty"`
}

func (h HistoryView) ShownOr() int { return max(h.Shown, HistoryStep) }

func (h HistoryView) OpenFrom(from BranchSide) string {
	if from == SideChanges {
		return h.ChangesOpen
	}
	return h.Open
}

func (b BranchReview) SideOf(nothingToCompare bool) BranchSide {
	switch {
	case b.Side != SideAuto:
		return b.Side
	case nothingToCompare:
		return SideHistory
	}
	return SideChanges
}

func WindowCommitDiffTitle(oid, file string) string {
	return shortSHA(oid) + ": " + path.Base(file)
}

type SetBranchSide struct {
	WorktreeID ID
	Side       BranchSide
}

type PickHistoryRef struct {
	WorktreeID ID
	Ref        string
}

type HistoryRefGone struct {
	WorktreeID ID
	Ref        string
}

type ShowDefaultCommits struct {
	WorktreeID ID
	Open       bool
}

type ShowMoreHistory struct{ WorktreeID ID }

type OpenWindowCommit struct {
	WorktreeID ID
	OID        string
	From       BranchSide
}

type CloseWindowCommit struct {
	WorktreeID ID
	From       BranchSide
}

type SelectWindowCommitFile struct {
	WorktreeID ID
	OID        string
	Path       string
	Open       bool
	Browse     bool
}

func (SetBranchSide) isCommand()          {}
func (PickHistoryRef) isCommand()         {}
func (HistoryRefGone) isCommand()         {}
func (ShowDefaultCommits) isCommand()     {}
func (ShowMoreHistory) isCommand()        {}
func (OpenWindowCommit) isCommand()       {}
func (CloseWindowCommit) isCommand()      {}
func (SelectWindowCommitFile) isCommand() {}

func (a *applier) applyBranchHistory(cmd Command) error {
	var id ID
	switch c := cmd.(type) {
	case SetBranchSide:
		id = c.WorktreeID
	case PickHistoryRef:
		id = c.WorktreeID
	case HistoryRefGone:
		id = c.WorktreeID
	case ShowDefaultCommits:
		id = c.WorktreeID
	case ShowMoreHistory:
		id = c.WorktreeID
	case OpenWindowCommit:
		id = c.WorktreeID
	case CloseWindowCommit:
		id = c.WorktreeID
	case SelectWindowCommitFile:
		id = c.WorktreeID
	default:
		return ErrUnknownCommand
	}
	sp, wt := a.s.worktree(id)
	if wt == nil {
		return NotFoundError{"worktree", id}
	}
	b := &wt.PR.Branch
	h := &b.History
	switch c := cmd.(type) {
	case SetBranchSide:
		if c.Side != SideChanges && c.Side != SideHistory {
			return ValidationError{"unknown side " + string(c.Side)}
		}
		b.Side = c.Side
	case PickHistoryRef:
		ref := strings.TrimSpace(c.Ref)
		if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, " \t\n") {
			return ValidationError{"no branch named " + ref}
		}
		if ref == wt.Branch {
			ref = ""
		}
		*h = HistoryView{Ref: ref, ChangesOpen: h.ChangesOpen, DiffOID: h.DiffOID, DiffPath: h.DiffPath, InDiff: h.InDiff}
		b.Side = SideHistory
	case HistoryRefGone:
		if h.Ref == "" || h.Ref != strings.TrimSpace(c.Ref) {
			return nil
		}
		h.Ref, h.Gone, h.Open, h.Left, h.Shown, h.MainOpen = "", c.Ref, "", "", 0, false
	case ShowDefaultCommits:
		h.MainOpen = c.Open
		if !c.Open {
			h.Shown = 0
		}
	case ShowMoreHistory:
		h.Shown = h.ShownOr() + HistoryStep
	case OpenWindowCommit:
		oid := strings.ToLower(strings.TrimSpace(c.OID))
		if oid == "" {
			return ValidationError{"no commit to open"}
		}
		switch c.From {
		case SideChanges:
			h.ChangesOpen = oid
		case SideHistory:
			h.Open, h.Left = oid, ""
		case SidePR:
			if wt.PR.Number == 0 {
				return ValidationError{"no pull request open"}
			}
			wt.PR.Commit = oid
			a.emit(PRChanged{wt.ID})
			return nil
		default:
			return ValidationError{"unknown side " + string(c.From)}
		}
		b.Side = c.From
		h.Gone = ""
	case CloseWindowCommit:
		switch c.From {
		case SidePR:
			wt.PR.Commit = ""
		case SideChanges:
			h.ChangesOpen = ""
		case SideHistory:
			if h.Open != "" {
				h.Left = h.Open
			}
			h.Open = ""
		default:
			return ValidationError{"unknown side " + string(c.From)}
		}
	case SelectWindowCommitFile:
		oid := strings.ToLower(strings.TrimSpace(c.OID))
		p := strings.TrimSpace(c.Path)
		if oid == "" || p == "" {
			return ValidationError{"no file selected"}
		}
		h.DiffOID, h.DiffPath, h.InDiff = oid, p, true
		wt.PR.InDiff, b.InDiff = false, false
		a.emit(PRChanged{wt.ID})
		return a.showDiffTab(sp, wt, WindowCommitDiffTitle(oid, p), c.Open, c.Browse)
	}
	a.emit(PRChanged{wt.ID})
	return nil
}
