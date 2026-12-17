package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const commitMessageLines = 3

const commitShortLen = 12

type commitTabView struct {
	diff      *codeview.DiffPane
	open      map[string]bool
	showAll   widget.Clickable
	copySHA   widget.Clickable
	copied    time.Time
	copiedOID string
}

func (u *UI) SetCommitSource(s uiview.CommitSource) { u.commits = s }

func (u *UI) Commits() uiview.CommitSource { return u.commits }

func (u *UI) commitPane() *codeview.DiffPane {
	if u.commitTab.diff == nil {
		p := &codeview.DiffPane{}
		p.Hover, p.MenuRow = -1, -1
		p.List.Axis = layout.Vertical
		u.commitTab.diff = p
	}
	return u.commitTab.diff
}

func (u *UI) layoutCommitTab(gtx layout.Context, wt core.Worktree, pane core.Pane) layout.Dimensions {
	return u.Area("commit-tab:"+pane.Commit, func(gtx layout.Context) layout.Dimensions {
		kit.Fill(gtx, theme.Bg)
		if u.commits == nil {
			return u.EmptyHint(gtx, u.commitTabWords(wt, pane))
		}
		shown, ready, err := u.commits.ShownCommit(wt.ID, pane.Commit)
		switch {
		case err != nil:
			return kit.LabelledBox("commit-tab:error", func(gtx layout.Context) layout.Dimensions {
				return u.EmptyHint(gtx, err.Error())
			})(gtx)
		case !ready:
			words, place := u.liveState.ReadWait(wt.ID, "git is reading", "the commit")
			return u.LoadingHint(gtx, u.commitTabWords(wt, pane), kit.Load{What: words, Op: "load/commit", Place: string(place)})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.commitHead(gtx, wt, shown) }),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.LayoutCommitFiles(gtx, wt, shown, func(gtx layout.Context) layout.Dimensions {
					src := uiview.DiffSrc{Path: uiview.FileSource{Commit: shown.OID}.Selected(wt), Commit: shown.OID}
					return u.commitPane().Layout(&u.CodeView, gtx, wt, src)
				})
			}),
		)
	})(gtx)
}

func (u *UI) commitTabWords(wt core.Worktree, pane core.Pane) string {
	short := uiview.ShortOID(pane.Commit)
	if u.commits == nil {
		return "Commit " + short
	}
	shown, ready, err := u.commits.ShownCommit(wt.ID, pane.Commit)
	switch {
	case err != nil:
		return err.Error()
	case !ready:
		return "Reading " + short + "…"
	}
	return fmt.Sprintf("%s %s · %s", shown.Short, shown.Subject, commitFilesWords(len(shown.Changes.Files)))
}

func (u *UI) commitHead(gtx layout.Context, wt core.Worktree, shown gitdiff.CommitShown) layout.Dimensions {
	v := &u.commitTab
	if v.showAll.Clicked(gtx) {
		if v.open == nil {
			v.open = map[string]bool{}
		}
		v.open[shown.OID] = !v.open[shown.OID]
	}
	if v.copySHA.Clicked(gtx) {
		u.SetPendingCopy(shown.OID)
		v.copied, v.copiedOID = gtx.Now, shown.OID
	}
	body := commitBody(shown.Message)
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("commit-tab:subject", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, shown.Subject)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.commitMessage(gtx, shown.OID, body)
				})
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.commitFacts(gtx, wt, shown) }),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.commitFigures(gtx, shown) }),
		)
	})
}

func (u *UI) commitMessage(gtx layout.Context, oid, body string) layout.Dimensions {
	v := &u.commitTab
	open := v.open[oid]
	text, cutLines := foldMessage(body, commitMessageLines)
	if open {
		text, cutLines = body, false
	}
	l := u.Label(theme.FontUI, theme.TextSize, theme.Text, text)
	l.LineHeightScale = 1.4
	l.MaxLines = 0
	if !open {
		l.MaxLines = commitMessageLines
	}
	cut := cutLines
	words := kit.LabelledBox("commit-tab:message", func(gtx layout.Context) layout.Dimensions {
		dims, c := labelCut(gtx, l)
		cut = cut || c
		return dims
	})
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(words),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !open && !cut {
				return layout.Dimensions{}
			}
			text := "Show All"
			if open {
				text = "Show Less"
			}
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.Link(gtx, &v.showAll, "commit-tab:show-all", text)
			})
		}),
	)
}

func (u *UI) commitFacts(gtx layout.Context, wt core.Worktree, shown gitdiff.CommitShown) layout.Dimensions {
	v := &u.commitTab
	dot := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "·").Layout)
	}
	note := func(id, s string) layout.FlexChild {
		return layout.Rigid(kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, s).Layout))
	}
	copyWords := "Copy SHA"
	if v.copiedOID == shown.OID && u.copiedWords(v.copied, gtx.Now) == "Copied" {
		copyWords = "Copied"
	}
	children := []layout.FlexChild{
		layout.Rigid(kit.LabelledBox("commit-tab:author", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, shown.Author).Layout)),
		layout.Rigid(dot),
		note("commit-tab:when", commitWhen(gtx.Now, shown.When)),
		layout.Rigid(dot),
		layout.Rigid(kit.LabelledBox("commit-tab:hash", u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, commitLongShort(shown.OID)).Layout)),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &v.copySHA, "commit-tab:copy-sha", copyWords)
		}),
	}
	if words := u.commitBranchWords(wt, shown); words != "" {
		children = append(children, layout.Rigid(dot), note("commit-tab:branch", words))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (u *UI) commitBranchWords(wt core.Worktree, shown gitdiff.CommitShown) string {
	if shown.InBranch || u.branches == nil {
		return ""
	}
	info, ok := u.branches.BranchInfo(wt.ID)
	if !ok || info.IsBase || info.Err != "" || info.Point.Head == "" {
		return ""
	}
	return notOnBranchWords(wt)
}

func notOnBranchWords(wt core.Worktree) string {
	return "not on " + wt.DisplayName() + "'s branch"
}

func (u *UI) commitFigures(gtx layout.Context, shown gitdiff.CommitShown) layout.Dimensions {
	added, deleted := 0, 0
	for _, f := range shown.Changes.Files {
		added += max(f.Added, 0)
		deleted += max(f.Deleted, 0)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Stats(added, deleted)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			words := commitFilesWords(len(shown.Changes.Files))
			if added > 0 || deleted > 0 {
				words = "in " + words
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("commit-tab:files:"+words, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			words := commitReadAs(shown)
			if words == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("commit-tab:read-as", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+words).Layout))
		}),
	)
}

func commitFilesWords(n int) string {
	if n == 1 {
		return "1 file"
	}
	return shipview.Thousands(n) + " files"
}

func commitReadAs(shown gitdiff.CommitShown) string {
	switch {
	case shown.Merge() && shown.Remerged:
		return "a merge: what it adds over git's own merge of its parents"
	case shown.Merge():
		return "a merge: against its first parent"
	case shown.Root():
		return "the first commit: every file added"
	}
	return ""
}

func commitBody(message string) string {
	_, body, _ := strings.Cut(strings.TrimSpace(message), "\n")
	return strings.ReplaceAll(strings.TrimSpace(body), "\t", "    ")
}

func foldMessage(body string, n int) (string, bool) {
	lines := strings.Split(body, "\n")
	if len(lines) <= n {
		return body, false
	}
	head := lines[:n]
	for len(head) > 1 && strings.TrimSpace(head[len(head)-1]) == "" {
		head = head[:len(head)-1]
	}
	return strings.Join(head, "\n") + "…", true
}

func commitLongShort(oid string) string {
	if len(oid) > commitShortLen {
		return oid[:commitShortLen]
	}
	return oid
}

func commitWhen(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.In(now.Location())
	day := shipview.DayOf(now, t)
	switch day {
	case "Today", "Yesterday":
		day = strings.ToLower(day)
	default:
		if t.Year() != now.Year() {
			day = t.Format("Jan 2 2006")
		}
	}
	return day + " " + t.Format("15:04")
}

func (u *UI) stepCommitFile(step int) bool {
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return false
	}
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneCommit {
		return false
	}
	u.StepCommitFile(wt, tab.Active().Commit, step)
	return true
}
