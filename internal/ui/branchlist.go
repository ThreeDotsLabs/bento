package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type branchListPick struct {
	wt     core.ID
	list   core.BranchList
	noBase bool
	at     uint64
	shown  shownList
	set    bool
	follow bool
}

type shownList struct {
	list   core.BranchList
	scoped bool
}

func (u *UI) noteBranchList(gtx layout.Context) {
	if u.branches == nil {
		return
	}
	wt, ok := u.DockWorktree()
	if !ok {
		return
	}
	came := wt.ID != u.branchPick.wt
	if came {
		u.branchPick = branchListPick{wt: wt.ID}
	}
	b := &u.branchPick
	if _, open := u.state.DiffTab(wt.ID); !open || !u.BranchDiffActive(wt) {
		b.set, b.follow = false, false
		return
	}
	u.followBranchList(gtx, wt, came)
}

func (u *UI) followBranchList(gtx layout.Context, wt core.Worktree, came bool) {
	b := &u.branchPick
	now := shownList{list: u.BranchList(wt), scoped: !wt.PR.Branch.Scope.All()}
	if !b.set || b.shown != now {
		b.follow = came || b.set
		b.shown, b.set = now, true
		if b.follow {
			gtx.Execute(op.InvalidateCmd{})
		}
		return
	}
	if !b.follow {
		return
	}
	if now.scoped {
		b.follow = false
		return
	}
	ch, read := u.branches.BranchChanges(wt.ID, now.list)
	if !read {
		return
	}
	has := func(p string) bool {
		return slices.ContainsFunc(ch.Files, func(f gitdiff.File) bool { return f.Path == p })
	}
	if has(wt.PR.Branch.Selected) {
		b.follow = false
		return
	}
	if info, _ := u.branches.BranchInfo(wt.ID); info.Reading {
		return
	}
	b.follow = false
	if len(ch.Files) == 0 {
		return
	}
	src, first := uiview.FileSource{Branch: true, List: now.list}, ch.Files[0].Path
	if p, ok := u.Br.FirstOf(wt.ID, src); ok && has(p) {
		first = p
	}
	u.sink.Push(src.SelectCmd(wt.ID, first, false))
}

func (u *UI) PickedBranchList(wt core.ID) core.BranchList {
	if u.branchPick.wt != wt {
		return core.BranchAll
	}
	return u.branchPick.list
}

func (u *UI) PickBranchList(wt core.ID, list core.BranchList) {
	if u.branchPick.wt != wt {
		u.branchPick = branchListPick{wt: wt}
	}
	u.branchPick.list = list
}

func (u *UI) BranchList(wt core.Worktree) core.BranchList {
	if !wt.PR.Branch.Scope.All() {
		return core.BranchCommitted
	}
	if u.branches == nil {
		return core.BranchAll
	}
	b := &u.branchPick
	if b.wt != wt.ID {
		info, ok := u.branches.BranchInfo(wt.ID)
		if ok && info.Err != "" {
			return core.BranchUncommitted
		}
		return core.BranchAll
	}
	if b.at != u.frameN {
		info, ok := u.branches.BranchInfo(wt.ID)
		b.at, b.noBase = u.frameN, ok && info.Err != ""
	}
	if b.noBase {
		return core.BranchUncommitted
	}
	return b.list
}

type looseIndex struct {
	wt     core.ID
	of     []gitdiff.File
	byPath map[string]gitdiff.Kind
	left   map[string]bool
}

func (u *UI) LooseFiles(wt core.ID) map[string]gitdiff.Kind {
	if u == nil || u.branches == nil {
		return nil
	}
	ch, _ := u.branches.BranchChanges(wt, core.BranchUncommitted)
	l := &u.loose
	if l.byPath != nil && l.wt == wt && len(l.of) == len(ch.Files) && shipview.SliceAt(l.of) == shipview.SliceAt(ch.Files) {
		return l.byPath
	}
	*l = looseIndex{wt: wt, of: ch.Files, byPath: make(map[string]gitdiff.Kind, len(ch.Files))}
	for _, f := range ch.Files {
		l.byPath[f.Path] = f.Kind
		if f.Kind == gitdiff.Renamed && f.OldPath != "" {
			if l.left == nil {
				l.left = map[string]bool{}
			}
			l.left[f.OldPath] = true
		}
	}
	return l.byPath
}

func (u *UI) goneFromDisk(wt core.ID, p string) bool {
	kind := u.LooseFiles(wt)[p]
	return kind == gitdiff.Deleted || kind == "" && u.loose.left[p]
}

func (u *UI) BranchMarkKey(wt core.ID, list core.BranchList, p string) string {
	return uiview.BranchMarkKey(list, p, list == core.BranchAll && u.LooseFiles(wt)[p] != "")
}

func listedPath(key string) (string, bool) {
	for _, prefix := range []string{core.BranchMarkPrefix, core.AllMarkPrefix} {
		if p, ok := strings.CutPrefix(key, prefix); ok {
			return p, true
		}
	}
	return key, !strings.Contains(key, ":")
}

func (u *UI) sameDiffMarks(wt core.Worktree, t uiview.MarkTarget) []core.ReviewMark {
	p, ok := listedPath(t.Key)
	if !ok || t.Hash == "" || u.branches == nil || u.LooseFiles(wt.ID)[p] == "" {
		return nil
	}
	var out []core.ReviewMark
	for _, list := range []core.BranchList{core.BranchAll, core.BranchCommitted, core.BranchUncommitted} {
		key := u.BranchMarkKey(wt.ID, list, p)
		if ins, _ := u.branches.BranchInsights(wt.ID, list); key == t.Key || ins.Hashes[p] != t.Hash {
			continue
		}
		out = append(out, core.ReviewMark{Path: key, Hash: t.Hash, Content: u.TreeContent(wt, uiview.FileSource{Branch: true, List: list}, p)})
	}
	return out
}

func sameDiffKeys(wt core.Worktree, t uiview.MarkTarget) []string {
	p, ok := listedPath(t.Key)
	if !ok {
		return nil
	}
	var out []string
	for _, k := range []string{uiview.BranchFileKey(p), uiview.AllFileKey(p), p} {
		m, marked := wt.Review.MarkFor(k)
		if marked && k != t.Key && (t.Hash != "" && m.Hash == t.Hash || t.Content != "" && m.Content == t.Content) {
			out = append(out, k)
		}
	}
	return out
}
