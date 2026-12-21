package uiview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

func BranchFileKey(p string) string { return "branch:" + p }

type FileSource struct {
	Branch bool
	Number int
	Carry  bool
	Commit string
	Window bool
}

func (s FileSource) Id() string {
	switch {
	case s.Commit != "" && s.Window:
		return "window-commit:" + s.Commit
	case s.Commit != "":
		return "commit:" + s.Commit
	case s.Branch:
		return "branch"
	}
	return fmt.Sprint(s.Number)
}

func (s FileSource) MarkKey(p string) string {
	switch {
	case s.Commit != "":
		return CommitFileKey(s.Commit, p)
	case s.Branch:
		return BranchFileKey(p)
	}
	return PrFileKey(s.Number, p)
}

func CommitFileKey(oid, p string) string { return "commit:" + oid + ":" + p }

func (s FileSource) Context() core.ThreadContext {
	switch {
	case s.Commit != "":
		return core.ThreadContext{Kind: core.ContextCommit, Commit: s.Commit}
	case s.Branch:
		return core.ThreadContext{Kind: core.ContextBranch}
	}
	return core.ThreadContext{Kind: core.ContextPR, PR: s.Number}
}

func (s FileSource) Selected(wt core.Worktree) string {
	switch {
	case s.Commit != "" && s.Window:
		if h := wt.PR.Branch.History; h.DiffOID == s.Commit {
			return h.DiffPath
		}
		return ""
	case s.Commit != "":
		return wt.CommitTabFile(s.Commit)
	case s.Branch:
		return wt.PR.Branch.Selected
	}
	return wt.PR.Selected
}

func (s FileSource) SelectCmd(wt core.ID, p string, open bool) core.Command {
	switch {
	case s.Commit != "" && s.Window:
		return core.SelectWindowCommitFile{WorktreeID: wt, OID: s.Commit, Path: p, Open: open}
	case s.Commit != "":
		return core.SelectCommitFile{WorktreeID: wt, OID: s.Commit, Path: p}
	case s.Branch:
		return core.SelectBranchFile{WorktreeID: wt, Path: p, Open: open}
	}
	return core.SelectPRFile{WorktreeID: wt, Path: p, Open: open}
}

func (s FileSource) BrowseCmd(wt core.ID, p string) core.Command {
	if s.Commit != "" && s.Window {
		return core.SelectWindowCommitFile{WorktreeID: wt, OID: s.Commit, Path: p, Open: true, Browse: true}
	}
	if s.Commit != "" {
		return s.SelectCmd(wt, p, true)
	}
	if s.Branch {
		return core.SelectBranchFile{WorktreeID: wt, Path: p, Open: true, Browse: true}
	}
	return core.SelectPRFile{WorktreeID: wt, Path: p, Open: true, Browse: true}
}

type TreeMarks struct {
	own, carried map[string]string
	carry        bool
	contents     map[string][]string
}

func (m *TreeMarks) Read(wt core.Worktree, src FileSource) {
	if m.own == nil {
		m.own, m.carried, m.contents = map[string]string{}, map[string]string{}, map[string][]string{}
	}
	clear(m.own)
	clear(m.carried)
	clear(m.contents)
	m.carry = src.Carry
	own, carried := src.MarkKey(""), BranchFileKey("")
	for _, mark := range wt.Review.Marks {
		if mark.Content != "" {
			p, ok := strings.CutPrefix(mark.Path, own)
			if !ok && m.carry {
				p, ok = strings.CutPrefix(mark.Path, carried)
			}
			if !ok && m.carry && !strings.Contains(mark.Path, ":") {
				p, ok = mark.Path, true
			}
			if ok {
				m.contents[p] = append(m.contents[p], mark.Content)
			}
		}
		if p, ok := strings.CutPrefix(mark.Path, own); ok {
			if _, seen := m.own[p]; !seen {
				m.own[p] = mark.Hash
			}
		}
		if p, ok := strings.CutPrefix(mark.Path, carried); ok && m.carry {
			if _, seen := m.carried[p]; !seen {
				m.carried[p] = mark.Hash
			}
		}
	}
}

func (m *TreeMarks) Mark(p, hash, content string) core.MarkState {
	if content != "" && slices.Contains(m.contents[p], content) {
		return core.Reviewed
	}
	st := reviewedAt(m.own, p, hash)
	if st == core.NotReviewed && m.carry && hash != "" && reviewedAt(m.carried, p, hash) == core.Reviewed {
		return core.Reviewed
	}
	return st
}

func reviewedAt(marked map[string]string, p, hash string) core.MarkState {
	at, ok := marked[p]
	switch {
	case !ok:
		return core.NotReviewed
	case at == hash || hash == "":
		return core.Reviewed
	}
	return core.Stale
}

type BranchSource interface {
	BranchInfo(worktreeID core.ID) (gitdiff.BranchInfo, bool)
	BranchChanges(worktreeID core.ID) (gitdiff.Changes, bool)
	BranchDiff(worktreeID core.ID, path string) (gitdiff.FileDiff, bool)
	BranchInsights(worktreeID core.ID) (review.Insights, bool)
	BranchBases(worktreeID core.ID) []string
}
