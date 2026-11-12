package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type BranchSource interface {
	BranchInfo(worktreeID core.ID) (gitdiff.BranchInfo, bool)
	BranchChanges(worktreeID core.ID) (gitdiff.Changes, bool)
	BranchDiff(worktreeID core.ID, path string) (gitdiff.FileDiff, bool)
	BranchInsights(worktreeID core.ID) (review.Insights, bool)
	BranchBases(worktreeID core.ID) []string
}

func (u *UI) SetBranchSource(s BranchSource) { u.branches = s }

func branchFileKey(p string) string { return "branch:" + p }

func (u *UI) branchDiffActive(wt core.Worktree) bool {
	return wt.PR.Branch.InDiff && wt.PR.Branch.Open && u.branches != nil
}

type fileSource struct {
	branch bool
	number int
	carry  bool
}

func (s fileSource) id() string {
	if s.branch {
		return "branch"
	}
	return fmt.Sprint(s.number)
}

func (s fileSource) markKey(p string) string {
	if s.branch {
		return branchFileKey(p)
	}
	return prFileKey(s.number, p)
}

func (s fileSource) context() core.ThreadContext {
	if s.branch {
		return core.ThreadContext{Kind: core.ContextBranch}
	}
	return core.ThreadContext{Kind: core.ContextPR, PR: s.number}
}

func (s fileSource) selected(wt core.Worktree) string {
	if s.branch {
		return wt.PR.Branch.Selected
	}
	return wt.PR.Selected
}

func (s fileSource) selectCmd(wt core.ID, p string, open bool) core.Command {
	if s.branch {
		return core.SelectBranchFile{WorktreeID: wt, Path: p, Open: open}
	}
	return core.SelectPRFile{WorktreeID: wt, Path: p, Open: open}
}

func (s fileSource) browseCmd(wt core.ID, p string) core.Command {
	if s.branch {
		return core.SelectBranchFile{WorktreeID: wt, Path: p, Open: true, Browse: true}
	}
	return core.SelectPRFile{WorktreeID: wt, Path: p, Open: true, Browse: true}
}

func (u *UI) treeMark(wt core.Worktree, src fileSource, p, hash, content string) core.MarkState {
	keys := []string{src.markKey(p)}
	if src.carry {
		keys = append(keys, branchFileKey(p), p)
	}
	if content != "" && wt.Review.MarkIn(keys, "", content) == core.Reviewed {
		return core.Reviewed
	}
	m := wt.Review.Mark(src.markKey(p), hash)
	if m == core.NotReviewed && src.carry && hash != "" && wt.Review.Mark(branchFileKey(p), hash) == core.Reviewed {
		return core.Reviewed
	}
	return m
}

func (u *UI) treeContent(wt core.Worktree, src fileSource, p string) string {
	var ch gitdiff.Changes
	ok := false
	switch {
	case src.branch && u.branches != nil:
		ch, ok = u.branches.BranchChanges(wt.ID)
	case !src.branch && u.pulls != nil:
		ch, ok = u.pulls.PRChanges(wt.ID, src.number)
	}
	if !ok {
		return ""
	}
	for _, f := range ch.Files {
		if f.Path == p {
			return gitdiff.ContentKey(ch.Base[p], f.Blob)
		}
	}
	return ""
}

type treeMarks struct {
	own, carried map[string]string
	carry        bool
	contents     map[string][]string
}

func (m *treeMarks) read(wt core.Worktree, src fileSource) {
	if m.own == nil {
		m.own, m.carried, m.contents = map[string]string{}, map[string]string{}, map[string][]string{}
	}
	clear(m.own)
	clear(m.carried)
	clear(m.contents)
	m.carry = src.carry
	own, carried := src.markKey(""), branchFileKey("")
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

func (m *treeMarks) mark(p, hash, content string) core.MarkState {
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

func (u *UI) mergedPR(wt core.ID) (core.MergedPR, bool) {
	f, ok := u.freshnessOf(wt)
	if !ok || !f.Known || f.Err != "" || f.IsBase || f.PR == nil || !f.PR.HeadMatches {
		return core.MergedPR{}, false
	}
	return *f.PR, true
}

func (u *UI) openMergedPR(wt core.Worktree, pr core.MergedPR) {
	u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: pr.Number, Title: pr.Title, As: core.TabPR})
}

func mergedNote(pr core.MergedPR) string {
	s := "Merged"
	if !pr.MergedAt.IsZero() {
		s += " " + pr.MergedAt.Local().Format("2 Jan")
	}
	if pr.By != "" {
		s += " by " + pr.By
	}
	return s + ": nothing was committed after it."
}

const (
	baseFieldWidth   = 240
	baseListWidth    = 300
	baseOneLineWidth = 440
)

func (v *pullsView) updateBase(u *UI, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) {
	v.base.ed.SingleLine, v.base.ed.Submit = true, true
	v.base.listWidth = baseListWidth
	u.textField(&v.base.ed, areaPulls)
	if bases := u.branches.BranchBases(wt.ID); !sameSlice(bases, v.baseFrom) || v.baseFor != info.Default+"\x00"+wt.Branch {
		v.base.options, v.baseFrom, v.baseFor = baseOptions(info.Default, wt.Branch, bases), bases, info.Default+"\x00"+wt.Branch
	}
	if !gtx.Enabled() {
		return
	}
	focused := gtx.Source.Focused(&v.base.ed)
	defer func() { v.baseHadFocus = focused }()
	submit := v.base.update(gtx)
	if focused && !v.baseHadFocus {
		v.base.ed.SetCaret(v.base.ed.Len(), 0)
	}
	if submit || v.base.picked {
		typed := strings.TrimSpace(v.base.ed.Text())
		base := typed
		if base == info.Default {
			base = ""
		}
		if typed != info.Base {
			u.sink.Push(core.SetBranchBase{WorktreeID: wt.ID, Base: base})
		}
		gtx.Execute(key.FocusCmd{})
		focused = false
	}
	if !focused && v.base.ed.Text() != info.Base {
		v.base.setText(info.Base)
		v.base.ed.SetCaret(0, 0)
	}
}

func baseOptions(def, branch string, bases []string) []string {
	out := make([]string, 0, len(bases)+1)
	if def != "" && def != branch {
		out = append(out, def)
	}
	for _, b := range bases {
		if b != branch && b != def {
			out = append(out, b)
		}
	}
	return out
}

func sameSlice(a, b []string) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (v *pullsView) branchHeader(u *UI, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo, review bool) layout.Dimensions {
	state := "not pushed"
	switch {
	case info.Pushed:
		state = "pushed"
	case info.OnRemote:
		state = "pushed, behind"
	}
	if review {
		state = "No pull request"
	}
	summary := fmt.Sprintf("%s · %s", plural(info.Commits, "commit", "commits"), plural(info.Files, "file", "files"))
	if merged, ok := u.mergedPR(wt.ID); ok {
		summary = fmt.Sprintf("Merged via #%d · %s", merged.Number, summary)
	} else if !review {
		summary = "No pull request yet · " + summary
	}
	v.updateBase(u, gtx, wt, info)
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				base := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(baseFieldWidth))
					return u.comboBox("branch-base", &v.base, "Branch to compare with")(gtx)
				}
				stacked := func(gtx layout.Context) layout.Dimensions {
					if u.pulls == nil {
						return layout.Dimensions{}
					}
					parent, _, _, ok := u.stackParent(wt.ID, info.Base)
					if !ok {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.outlineTag(gtx, "branch:stacked-on", fmt.Sprintf("Stacked on #%d", parent.Number), theme.Accent)
					})
				}
				wide := gtx.Constraints.Max.X >= gtx.Dp(baseOneLineWidth)
				first := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.branch, theme.IconInline, theme.Accent)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !review {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Branch").Layout)
					}),
					layout.Rigid(u.area("branch:name", u.label(theme.FontMono, theme.TextSizeMono, theme.Text, wt.Branch).Layout)),
					hspace(theme.PadSmall),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "→").Layout),
				}
				if wide {
					first = append(first, hspace(theme.PadSmall), layout.Rigid(base), layout.Rigid(stacked))
				}
				first = append(first,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !review {
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, state).Layout(gtx)
						}
						return u.link(gtx, &v.closeReview, "branch:close-review", "Close Review")
					}),
				)
				row := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, first...)
				}
				if wide {
					return row(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(row),
					vspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(base), layout.Rigid(stacked))
					}),
				)
			}),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if info.Err != "" {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary)
						l.MaxLines = 2
						return u.area("branch:summary", l.Layout)(gtx)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(u.stats(info.Added, info.Deleted)),
				)
			}),
		)
	})
}

func (v *pullsView) uncommittedNote(u *UI, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	if u.changes == nil {
		return layout.Dimensions{}
	}
	ch, ok := u.changes.Changes(wt.ID)
	if !ok || len(ch.Files) == 0 {
		return layout.Dimensions{}
	}
	if v.seeCommit.Clicked(gtx) {
		u.showToolWindow(twCommit)
	}
	text := fmt.Sprintf("%s not included.", plural(len(ch.Files), "uncommitted file is", "uncommitted files are"))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.info, 13, theme.TextFaint)
			})
		}),
		hspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 0
					return u.area("branch:uncommitted", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &v.seeCommit, "branch:see-commit", "Show them in Commit")
				}),
			)
		}),
	)
}

func (v *pullsView) layoutBranch(u *UI, gtx layout.Context, wt core.Worktree, auth github.AuthState) layout.Dimensions {
	if u.branches == nil {
		return u.emptyHint(gtx, "Branch review is not available.")
	}
	info, ok := u.branches.BranchInfo(wt.ID)
	switch {
	case !ok:
		return u.loadingHint(gtx, "Comparing "+wt.Branch+" with its base…")
	case info.IsBase:
		if v.allPRs.Clicked(gtx) {
			u.sink.Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabList})
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.area("branch:is-base", u.dim(wt.Branch+" is the base, nothing to compare.").Layout)),
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &v.allPRs, "branch:all-prs", "All pull requests")
				}),
			)
		})
	case wt.PR.Branch.Open && info.Err == "":
		return v.layoutBranchReview(u, gtx, wt, info)
	}
	if v.createPR.Clicked(gtx) && auth.LoggedIn {
		u.openCreatePR(wt)
	}
	if v.loginLink.Clicked(gtx) {
		u.startLogin()
	}
	if v.reviewBranch.Clicked(gtx) {
		u.sink.Push(core.OpenBranchReview{WorktreeID: wt.ID})
		u.focusArea = areaPulls
	}
	merged, isMerged := u.mergedPR(wt.ID)
	if v.openMerged.Clicked(gtx) && isMerged {
		u.openMergedPR(wt, merged)
	}
	body := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.branchHeader(u, gtx, wt, info, false) }),
	}
	note := func(s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s)
				l.MaxLines = 0
				return l.Layout(gtx)
			})
		})
	}
	var actions []layout.FlexChild
	switch {
	case info.Err != "":
		actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, info.Err)
			l.MaxLines = 0
			return u.area("branch:error", l.Layout)(gtx)
		}), note("Pick another base above."))
	case info.Commits == 0:
		actions = append(actions, layout.Rigid(u.area("branch:nothing", u.dim(fmt.Sprintf("Nothing to review: %s has no commits since %s.", wt.Branch, info.Base)).Layout)))
	default:
		if isMerged {
			actions = append(actions,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.wideButton(gtx, &v.openMerged, "btn:branch-open-merged", fmt.Sprintf("Open Pull Request #%d", merged.Number), true, "")
				}),
				note(mergedNote(merged)),
			)
		} else {
			actions = append(actions,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.wideButton(gtx, &v.createPR, "btn:branch-create-pr", "Create Pull Request…", true, signInWhy(auth.LoggedIn))
				}),
			)
		}
		switch {
		case isMerged:
		case auth.LoggedIn:
			if b := prBase(info.Base); b != wt.Branch {
				actions = append(actions, note(fmt.Sprintf("Opens the dialog with %s → %s filled in.", wt.Branch, b)))
			}
		default:
			actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &v.loginLink, "branch:login", core.GitHubSignInLabel)
				})
			}))
		}
		actions = append(actions,
			vspace(theme.Pad+2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.wideButton(gtx, &v.reviewBranch, "btn:branch-review", "Review Branch", false, "")
			}),
			note("The same review without GitHub: files, marks, comments."),
		)
	}
	actions = append(actions, vspace(theme.Pad+2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return v.uncommittedNote(u, gtx, wt)
	}))
	body = append(body, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, actions...)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
}

func (v *pullsView) layoutBranchReview(u *UI, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) layout.Dimensions {
	if v.closeReview.Clicked(gtx) {
		u.sink.Push(core.CloseBranchReview{WorktreeID: wt.ID})
	}
	merged, isMerged := u.mergedPR(wt.ID)
	if v.openMerged.Clicked(gtx) && isMerged {
		u.openMergedPR(wt, merged)
	} else if v.createPR.Clicked(gtx) && !isMerged {
		u.openCreatePR(wt)
	}
	src := fileSource{branch: true}
	ch, filesOK := u.branches.BranchChanges(wt.ID)
	ch, filesOK = u.scopedChanges(wt, src, ch, filesOK)
	ins, _ := u.branches.BranchInsights(wt.ID)
	v.handleSort(u, gtx)
	v.filterInput(u, gtx, wt, src)
	v.buildFiles(u, wt, src, nil, ch, ins)
	loggedIn := u.pulls != nil && u.pulls.GitHubAuth().LoggedIn
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.branchHeader(u, gtx, wt, info, true) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, v.sortChips(u))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.progress(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterRow(u, gtx) }),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutScopeRow(u, gtx, wt, src, github.Detail{}) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutCommits(u, gtx, wt, src, github.Detail{}) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case !filesOK:
				return u.loadingHint(gtx, "Reading the branch…")
			case len(ch.Files) == 0:
				return u.emptyHint(gtx, "No changed files.")
			case v.fileFilter.active() && len(v.rows) == 0:
				return u.treeFilterEmpty(gtx, v.fileFilter, "pulls")
			}
			return v.fileList(u, gtx, wt)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterFoot(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.batchRow(gtx, wt, &u.review.batch.pullsRow, "pulls:batch")
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.uncommittedNote(u, gtx, wt) }),
					vspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if isMerged {
									return u.button(gtx, &v.openMerged, "btn:branch-open-merged", fmt.Sprintf("Open Pull Request #%d", merged.Number), false)
								}
								if !loggedIn {
									if v.loginLink.Clicked(gtx) {
										u.startLogin()
									}
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.disabledButton(gtx, "btn:branch-create-pr", "Create Pull Request…", signInToCreatePR)
										}),
										hspace(theme.Pad),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.link(gtx, &v.loginLink, "branch:login", core.GitHubSignInLabel)
										}),
									)
								}
								return u.button(gtx, &v.createPR, "btn:branch-create-pr", "Create Pull Request…", true)
							}),
						)
					}),
				)
			})
		}),
	)
}

const progressBarMin unit.Dp = 24

func (v *pullsView) progress(u *UI, gtx layout.Context) layout.Dimensions {
	if v.total == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hide := u.state.Settings.PRHide()
		v.hide.update(gtx, hide, u.setPRHide)
		kinds := chipsAll
		if v.identicalUp {
			kinds = chipsMain
		}
		room := gtx.Constraints.Max.X - v.hide.width(u, gtx, "pulls", hide, v.hideOf, kinds) - gtx.Dp(2*theme.Pad+progressBarMin)
		toReview := v.total - v.folded
		reviewed := fmt.Sprintf("%d of %d reviewed", v.reviewed, toReview)
		texts := []string{reviewed}
		if v.folded > 0 {
			texts = append([]string{fmt.Sprintf("%s · %d need no review", reviewed, v.folded)}, texts...)
		}
		left := toReview - v.reviewed
		if left > 0 {
			texts = append(texts, fmt.Sprintf("%d to review", left))
		} else {
			texts = append(texts, "all reviewed")
		}
		text := u.fitText(gtx, room, texts...)
		verb := "are marked"
		if v.reviewed == 1 {
			verb = "is marked"
		}
		sentence := fmt.Sprintf("%d of the %s to review %s ✓ Reviewed", v.reviewed, plural(toReview, "file", "files"), verb)
		if v.folded > 0 {
			sentence += "; " + plural(v.folded, "file needs", "files need") + " no review (generated, vendored, lock files and the like)"
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Max.X, gtx.Dp(4)
				if w < gtx.Dp(progressBarMin) {
					return layout.Dimensions{Size: image.Pt(w, h)}
				}
				fillRoundRect(gtx, image.Pt(w, h), theme.Border, h/2)
				if v.folded > 0 {
					fillRoundRect(gtx, image.Pt(w*(v.reviewed+v.folded)/v.total, h), theme.Mix(theme.Border, theme.StatusColor(core.Done), 0.45), h/2)
				}
				if v.reviewed > 0 {
					fillRoundRect(gtx, image.Pt(w*v.reviewed/v.total, h), theme.StatusColor(core.Done), h/2)
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.textTip(gtx, "tree:progress", sentence+".", u.area("tree:progress", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.hide.layout(u, gtx, "pulls", hide, v.hideOf, u.setPRHide, kinds)
			}),
		)
	})
}

const signInToCreatePR = "bento isn't signed in to GitHub: sign in first"

func signInWhy(loggedIn bool) string {
	if loggedIn {
		return ""
	}
	return signInToCreatePR
}

func (u *UI) wideButton(gtx layout.Context, c *widget.Clickable, id, label string, primary bool, why string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if why != "" {
		return u.disabledButtonWide(gtx, id, label, why)
	}
	kind := buttonPlain
	if primary {
		kind = buttonPrimary
	}
	return u.buttonWith(gtx, c, id, kind, buttonRegular, func(ink color.NRGBA) layout.Widget {
		l := u.label(theme.FontUIMedium, theme.TextSize, ink, label)
		l.Alignment = text.Middle
		return l.Layout
	})
}

func (u *UI) disabledButtonWide(gtx layout.Context, id, label, why string) layout.Dimensions {
	return u.tipped(gtx, "tooltip:"+id, why, u.area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
			return buttonInset(buttonRegular).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSize, theme.TextFaint, label)
				l.Alignment = text.Middle
				return l.Layout(gtx)
			})
		})
	}))
}

func (u *UI) disabledButton(gtx layout.Context, id, label, why string) layout.Dimensions {
	return u.tipped(gtx, "tooltip:"+id, why, u.area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
			return buttonInset(buttonRegular).Layout(gtx, u.label(theme.FontUIMedium, theme.TextSize, theme.TextFaint, label).Layout)
		})
	}))
}
