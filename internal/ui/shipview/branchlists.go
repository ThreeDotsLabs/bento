package shipview

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var branchLists = [3]core.BranchList{core.BranchAll, core.BranchCommitted, core.BranchUncommitted}

var listIDs = map[core.BranchList]string{
	core.BranchAll:         "branch:list:all",
	core.BranchCommitted:   "branch:list:committed",
	core.BranchUncommitted: "branch:list:uncommitted",
}

func filesWords(n int) string {
	if n == 1 {
		return "1 file"
	}
	return Thousands(n) + " files"
}

func (v *PullsView) pressLists(u *ShipView, gtx layout.Context, wt core.Worktree) {
	for i, list := range branchLists {
		if v.lists[i].Clicked(gtx) {
			u.PickBranchList(wt.ID, list)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (v *PullsView) FirstOf(wt core.ID, src uiview.FileSource) (string, bool) {
	if v.wtID != wt || v.Src != src || len(v.Files) == 0 {
		return "", false
	}
	return v.Files[0].Path, true
}

type listSwitchKey struct {
	made                             bool
	files, commits, all, uncommitted int
	base                             string
	isBase, noOrigin, noBase, scoped bool
	picked                           core.BranchList
	width                            int
	metric                           unit.Metric
}

func (v *PullsView) listSwitch(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	info := &v.info
	files := func(t *gitdiff.Tally) int {
		if t == nil {
			return -1
		}
		return t.Files
	}
	k := listSwitchKey{made: true, files: info.Files, commits: info.Commits, all: files(info.All), uncommitted: files(info.Uncommitted), base: info.Base,
		isBase: info.IsBase, noOrigin: info.Point.Ref == "", noBase: info.Err != "", scoped: !wt.PR.Branch.Scope.All(), picked: u.PickedBranchList(wt.ID),
		width: gtx.Constraints.Max.X, metric: gtx.Metric}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if k != v.segsOf {
			v.segsOf = k
			v.makeSegments(k)
			if !u.SegmentsFit(gtx, kit.ControlBar, v.segs[:]...) {
				for i := range v.segs {
					v.segs[i].Count = ""
				}
			}
		}
		return u.SegmentedAcross(gtx, kit.ControlBar, v.segs[:]...)
	})
}

func (v *PullsView) makeSegments(k listSwitchKey) {
	if k.noBase {
		k.picked = core.BranchUncommitted
	}
	for i, list := range branchLists {
		s := kit.Segment{Click: &v.lists[i], ID: listIDs[list], On: list == k.picked}
		files := func(n int, says string) {
			if n >= 0 {
				s.Count, s.CountSays = Thousands(n), filesWords(n)+" "+says
			}
		}
		switch list {
		case core.BranchAll:
			s.Name = "All"
			files(k.all, "changed, committed or not")
		case core.BranchCommitted:
			s.Name = "Committed"
			if !k.noBase {
				files(k.files, "in the commits")
			}
			switch {
			case k.commits > 0 || s.On:
			case k.isBase && k.noOrigin:
				s.Why = "origin has no " + k.base + " to compare with"
			case k.isBase:
				s.Why = "Every commit is pushed"
			default:
				s.Why = "Nothing is committed yet"
			}
		case core.BranchUncommitted:
			s.Name = "Not committed"
			files(k.uncommitted, "not committed")
			if k.uncommitted == 0 && !s.On {
				s.Why = "Everything is committed"
			}
		}
		switch {
		case k.scoped:
			s.Why = "Clear the pick in Commits first"
		case k.noBase && list != core.BranchUncommitted:
			s.Why = "There is no base to compare with"
		}
		v.segs[i] = s
	}
}

func (v *PullsView) hasCommitsRow() bool { return v.info.Err == "" && v.info.Point.Head != "" }

const newFolderFiles = 200

func (v *PullsView) newFolder(dir string, files []uiview.PrFileRow) bool {
	if !v.Src.Branch || !v.Src.List.OnDisk() || len(files) < newFolderFiles || strings.HasPrefix(v.openDir, dir+"/") {
		return false
	}
	for _, f := range files {
		if v.loose[f.Path] != gitdiff.Added {
			return false
		}
	}
	return true
}

func (u *ShipView) fileStats(f gitdiff.File) layout.Widget {
	if !f.Binary {
		return u.Stats(max(f.Added, 0), max(f.Deleted, 0))
	}
	says := "binary"
	if f.Size > 0 {
		says = core.SizeWords(f.Size)
	}
	return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, says).Layout
}

func headSummary(info gitdiff.BranchInfo, list core.BranchList, merged string) (texts []string, t *gitdiff.Tally) {
	state := "not pushed"
	switch {
	case info.Pushed || info.IsBase && info.Commits == 0:
		state = "pushed"
	case info.OnRemote && !info.IsBase:
		state = "pushed, behind"
	}
	if t = info.Uncommitted; list == core.BranchUncommitted || list == core.BranchAll && info.Commits == 0 && t != nil && t.Files > 0 {
		if t == nil {
			return nil, nil
		}
		return []string{filesWords(t.Files) + " not committed"}, t
	}
	if info.Commits == 0 && info.Files == 0 {
		return nil, nil
	}
	t = &gitdiff.Tally{Files: info.Files, Added: info.Added, Deleted: info.Deleted}
	if list == core.BranchAll {
		t = info.All
	}
	summary := kit.Plural(info.Commits, "commit", "commits")
	if t != nil {
		summary += " · " + filesWords(t.Files)
	}
	return []string{merged + summary + " · " + state, merged + summary, summary}, t
}

func (v *PullsView) branchTroubles(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) layout.Dimensions {
	if v.readDisk.Clicked(gtx) {
		u.Sink().Push(core.RefreshPRs{WorktreeID: wt.ID})
	}
	if info.Err == "" && info.DiskErr == "" {
		return layout.Dimensions{}
	}
	line := func(id, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if text == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, text)
			l.MaxLines = 0
			return u.Area(id, l.Layout)(gtx)
		})
	}
	base := info.Err
	if strings.HasSuffix(strings.TrimSuffix(strings.ToLower(base), "."), "isn't in this repository") {
		base = info.Base + " isn't in this repository"
		if info.Local {
			base = "local " + base
		}
	}
	children := []layout.FlexChild{line("branch:error", base)}
	if info.DiskErr != "" {
		children = append(children, line("branch:disk-error", "Couldn't read what isn't committed"),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, info.DiskErr)
				l.MaxLines = 0
				return u.Area("branch:disk-why", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.readDisk, "branch:read-disk", "Refresh")
			}))
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *PullsView) nothingListed(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo, list core.BranchList) layout.Dimensions {
	name := wt.Branch
	if name == "" || name == "HEAD" {
		name = uiview.ShortOID(info.Point.Head)
	}
	ref := info.Point.Name()
	switch {
	case !wt.PR.Branch.Scope.All():
		return u.EmptyHint(gtx, "No changed files.")
	case list == core.BranchUncommitted:
		return u.EmptyHint(gtx, "Everything is committed.")
	case list == core.BranchCommitted && info.Commits == 0 && ref != "":
		return u.EmptyHint(gtx, "No commits ahead of "+ref+".")
	case info.Commits > 0 || info.Uncommitted == nil || info.Uncommitted.Files > 0:
		return u.EmptyHint(gtx, "No changed files.")
	}
	why := name + " has no commits ahead of " + ref
	if ref == "" {
		why = "origin has no " + info.Base + " to compare with, and everything is committed"
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("branch:is-base", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "Nothing to compare").Layout)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
				l.MaxLines = 0
				return u.Area("branch:is-base-why", l.Layout)(gtx)
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.allPRs.Clicked(gtx) {
					u.Sink().Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabList})
					u.ShowToolWindow(uiview.TwPulls)
				}
				return u.Link(gtx, &v.allPRs, "branch:all-prs", "All "+u.WordsOf(wt.ID).PRs)
			}),
		)
	})
}

func (v *PullsView) branchFoot(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo, merged core.MergedPR, isMerged, hasPR bool) layout.Dimensions {
	if v.seeCommit.Clicked(gtx) {
		u.ShowToolWindow(uiview.TwCommit)
	}
	var children []layout.FlexChild
	if t := info.Uncommitted; t != nil && t.Files > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Uncommitted, theme.IconInline, theme.TextDim)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, filesWords(t.Files)+" still not committed")
					l.MaxLines = 1
					dims := u.Area("branch:uncommitted", l.Layout)(gtx)
					dims.Size.X = gtx.Constraints.Max.X
					return dims
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &v.seeCommit, "branch:see-commit", "Commit…")
				}),
			)
		}))
	}
	signedOut := !u.HostAuthOf(wt.ID).LoggedIn
	if info.Err == "" && (isMerged || !hasPR || signedOut) && !(info.IsBase && info.Point.Ref == "") {
		if len(children) > 0 {
			children = append(children, kit.Vspace(theme.Pad))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.branchCreate(u, gtx, wt, info, merged, isMerged)
			}))
		}))
	}
	if len(children) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}),
	)
}

func (v *PullsView) branchCreate(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo, merged core.MergedPR, isMerged bool) layout.Dimensions {
	w := u.WordsOf(wt.ID)
	create := "Create " + w.PRTitle + "…"
	switch {
	case isMerged:
		return u.Button(gtx, &v.openMerged, "btn:branch-open-merged", "Open "+w.PRTitle+" "+w.Ref(merged.Number), false)
	case !u.HostAuthOf(wt.ID).LoggedIn:
		if v.loginLink.Clicked(gtx) {
			u.StartSignIn(wt.ID)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, "btn:branch-create-pr", create, signInToCreate(w))
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &v.loginLink, "branch:login", u.SignInLabelOf(wt.ID), false)
			}),
		)
	case info.IsBase:
		return u.DisabledButton(gtx, "btn:branch-create-pr", create, info.Base+" is the base itself: a "+w.PR+" needs a branch of its own.")
	case info.Commits == 0:
		return u.DisabledButton(gtx, "btn:branch-create-pr", create, "Nothing is committed yet: a "+w.PR+" holds commits.")
	}
	return u.Button(gtx, &v.createPR, "btn:branch-create-pr", create, true)
}

func (v *PullsView) anchorRows(owner string) {
	pos := &v.files.Position
	if v.anchorOf == owner && v.anchor != "" && pos.First > 0 && (pos.First >= len(v.Rows) || v.Rows[pos.First].id != v.anchor) {
		if i := slices.IndexFunc(v.Rows, func(r prTreeRow) bool { return r.id == v.anchor }); i >= 0 {
			pos.First = i
		}
	}
	v.anchorOf = owner
}

func (v *PullsView) noteAnchor() {
	v.anchor = ""
	if i := v.files.Position.First; i < len(v.Rows) {
		v.anchor = v.Rows[i].id
	}
}
