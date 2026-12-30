package shipview

import (
	"errors"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const windowMessageLines = 2

const copiedFor = 2 * time.Second

type WindowCommit struct {
	back, older, newer widget.Clickable
	openTab, copySHA   widget.Clickable
	showAll            widget.Clickable
	open               map[string]bool
	copied             time.Time
	copiedOID          string
	Tree               PullsView
	Frame              int
	waitOlder          string
	seen               map[string]string
	last               map[string]gitdiff.CommitShown
}

func (c *WindowCommit) SeenList(wt core.ID, side core.BranchSide) {
	if c.seen == nil {
		c.seen = map[string]string{}
	}
	c.seen[string(wt)+"\x00"+string(side)] = ""
}

func (c *WindowCommit) fresh(wt core.ID, side core.BranchSide, oid string) bool {
	if c.seen == nil {
		c.seen = map[string]string{}
	}
	k := string(wt) + "\x00" + string(side)
	was, known := c.seen[k]
	c.seen[k] = oid
	return known && was != oid
}

func WindowOpen(wt core.Worktree, from core.BranchSide) string {
	if from == core.SidePR {
		return wt.PR.Commit
	}
	return wt.PR.Branch.History.OpenFrom(from)
}

func (u *ShipView) commitOf(v *PullsView) *WindowCommit {
	if v == &u.Prs {
		return &u.PrCommit
	}
	return &u.Log.Commit
}

func windowCommitSrc(oid string) uiview.FileSource {
	return uiview.FileSource{Commit: oid, Window: true}
}

func (u *ShipView) commitWalk(wt core.Worktree, from core.BranchSide) (walk []gitdiff.Commit, more, ready bool, name string) {
	if from == core.SidePR {
		name := u.WordsOf(wt.ID).Ref(wt.PR.Number)
		if u.History() == nil {
			return nil, false, false, name
		}
		commits, ok := u.History().ReviewCommits(wt.ID, wt.PR.Number)
		return commits, false, ok, name
	}
	if from == core.SideChanges {
		if u.History() == nil {
			return nil, false, false, wt.Branch
		}
		commits, ok := u.History().ReviewCommits(wt.ID, 0)
		return commits, false, ok, wt.Branch
	}
	if u.Logs() == nil {
		return nil, false, false, ""
	}
	h := wt.PR.Branch.History
	facts, ok, err := u.Logs().LogFacts(wt.ID, h.Ref)
	if !ok || err != nil {
		return nil, false, false, ""
	}
	n := h.ShownOr()
	if facts.Folds() {
		n = OwnMost
	}
	own, ownMore, ownOK, _ := u.Logs().LogPage(wt.ID, h.Ref, gitdiff.LogOwn, n)
	if !facts.Folds() {
		if total, ok := u.Logs().LogCount(wt.ID, h.Ref, gitdiff.LogAll); ok && len(own) >= total {
			ownMore = false
		}
		return own, ownMore, ownOK, facts.Name
	}
	if !h.MainOpen {
		return own, true, ownOK, facts.Name
	}
	mains, mainsMore, mainsOK, _ := u.Logs().LogPage(wt.ID, h.Ref, gitdiff.LogDefault, h.ShownOr())
	if total, ok := u.Logs().LogCount(wt.ID, h.Ref, gitdiff.LogDefault); ok && len(mains) >= total {
		mainsMore = false
	}
	return append(own[:len(own):len(own)], mains...), mainsMore, ownOK && mainsOK, facts.Name
}

func (v *PullsView) layoutWindowCommit(u *ShipView, gtx layout.Context, wt core.Worktree, from core.BranchSide) layout.Dimensions {
	c := u.commitOf(v)
	c.Frame = v.Frame
	oid := WindowOpen(wt, from)
	pick := c.fresh(wt.ID, from, oid) && gtx.Enabled()
	walk, more, walkOK, refName := u.commitWalk(wt, from)
	at := OidIndex(walk, oid)
	if c.waitOlder != "" && gtx.Enabled() {
		if i := OidIndex(walk, c.waitOlder); i >= 0 && i+1 < len(walk) {
			if c.waitOlder == oid {
				u.Sink().Push(core.OpenWindowCommit{WorktreeID: wt.ID, OID: walk[i+1].OID, From: from})
			}
			c.waitOlder = ""
		}
	}
	if c.back.Clicked(gtx) {
		u.Sink().Push(core.CloseWindowCommit{WorktreeID: wt.ID, From: from})
	}
	newerOK, olderOK := at > 0, at >= 0 && (at+1 < len(walk) || more)
	if c.newer.Clicked(gtx) && newerOK {
		u.Sink().Push(core.OpenWindowCommit{WorktreeID: wt.ID, OID: walk[at-1].OID, From: from})
	}
	if c.older.Clicked(gtx) && olderOK {
		switch {
		case at+1 < len(walk):
			u.Sink().Push(core.OpenWindowCommit{WorktreeID: wt.ID, OID: walk[at+1].OID, From: from})
		case from == core.SideHistory && !wt.PR.Branch.History.MainOpen && at == len(walk)-1 && u.historyFolds(wt):
			u.Sink().Push(core.ShowDefaultCommits{WorktreeID: wt.ID, Open: true})
			c.waitOlder = oid
		default:
			u.Sink().Push(core.ShowMoreHistory{WorktreeID: wt.ID})
			c.waitOlder = oid
		}
	}
	back := "History"
	switch from {
	case core.SideChanges:
		back = "Changes"
	case core.SidePR:
		back = refName
	}
	gone := walkOK && at < 0
	if gone {
		newerOK, olderOK = false, false
	}
	var shown gitdiff.CommitShown
	ready := false
	var err error
	if u.Commits() != nil {
		shown, ready, err = u.Commits().ShownCommit(wt.ID, oid)
	}
	if c.last == nil {
		c.last = map[string]gitdiff.CommitShown{}
	}
	missing := false
	var unknown gitdiff.UnknownCommitError
	switch {
	case err == nil && ready:
		if len(c.last) > 64 {
			clear(c.last)
		}
		c.last[oid] = shown
	case errors.As(err, &unknown):
		missing, err = true, nil
		shown, ready = c.last[oid], true
		if shown.OID == "" {
			shown = gitdiff.CommitShown{OID: oid}
		}
	}
	if pick && !ready {
		c.seen[string(wt.ID)+"\x00"+string(from)] = ""
	}
	if c.openTab.Clicked(gtx) && ready {
		u.Sink().Push(core.OpenCommit{WorktreeID: wt.ID, OID: shown.OID, Short: shown.Short, Subject: shown.Subject})
	}
	if c.copySHA.Clicked(gtx) {
		u.SetPendingCopy(oid)
		c.copied, c.copiedOID = gtx.Now, oid
	}
	if c.showAll.Clicked(gtx) {
		if c.open == nil {
			c.open = map[string]bool{}
		}
		c.open[oid] = !c.open[oid]
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.windowCommitNav(u, gtx, back, newerOK, olderOK)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case err != nil:
				return u.EmptyHint(gtx, err.Error())
			case !ready:
				return u.LoadingHint(gtx, "Reading "+uiview.ShortOID(oid)+"…", u.readLoad(wt.ID, "git is reading", "the commit", "load/commit"))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.windowCommitHead(u, gtx, shown, gone, refName, missing)
				}),
				layout.Rigid(kit.Hline(theme.Border)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if missing {
						return layout.Dimensions{}
					}
					return v.windowCommitFiles(u, gtx, wt, shown, pick)
				}),
			)
		}),
	)
}

func (u *ShipView) historyFolds(wt core.Worktree) bool {
	if u.Logs() == nil {
		return false
	}
	f, ok, _ := u.Logs().LogFacts(wt.ID, wt.PR.Branch.History.Ref)
	return ok && f.Folds()
}

func (v *PullsView) windowCommitNav(u *ShipView, gtx layout.Context, back string, newerOK, olderOK bool) layout.Dimensions {
	c := u.commitOf(v)
	step := func(cl *widget.Clickable, id, words, why string, icon *widget.Icon, ok bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			face := func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if !ok {
					ink = theme.TextFaint
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, icon, theme.IconInline, ink)
					}),
					kit.Hspace(2),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout),
				)
			}
			if !ok {
				return u.Tipped(gtx, "tip:"+id, why, u.Area(id+":off", face))
			}
			return u.QuietControl(gtx, cl, id, face)
		})
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.BackLink(gtx, &c.back, "window-commit:back", back, u.Icons().NavBack)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			step(&c.older, "window-commit:older", "Older", "This is the oldest commit", u.Icons().Down, olderOK),
			kit.Hspace(theme.PadSmall),
			step(&c.newer, "window-commit:newer", "Newer", "This is the newest commit", u.Icons().Up, newerOK),
		)
	})
}

func (v *PullsView) windowCommitHead(u *ShipView, gtx layout.Context, shown gitdiff.CommitShown, gone bool, refName string, missing bool) layout.Dimensions {
	c := u.commitOf(v)
	body := messageBody(shown.Message)
	added, deleted := 0, 0
	for _, f := range shown.Changes.Files {
		added += max(f.Added, 0)
		deleted += max(f.Deleted, 0)
	}
	copyWords := "Copy SHA"
	if c.copiedOID == shown.OID && gtx.Now.Sub(c.copied) < copiedFor {
		copyWords = "Copied"
		u.WakeAt(c.copied.Add(copiedFor))
	}
	who, _, _ := strings.Cut(strings.TrimSpace(shown.Author), " ")
	dot := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 4, Right: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "·").Layout)
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("window-commit:subject", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, shown.Subject)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				words, id := "", ""
				switch {
				case missing:
					words, id = uiview.ShortOID(shown.OID)+" isn't in this repository any more", "window-commit:missing"
				case gone:
					words, id = "Not on "+refName+" any more: it was rewritten.", "window-commit:gone"
				default:
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 3}.Layout(gtx, u.Area(id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), words).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.windowMessage(u, gtx, shown.OID, body)
				})
			}),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Area("window-commit:hash:"+shortHash(shown.OID), u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, shortHash(shown.OID)).Layout)),
					layout.Rigid(dot),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, who).Layout),
					layout.Rigid(dot),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, shown.When.Format("15:04")).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.Stats(added, deleted)),
				)
			}),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &c.openTab, "window-commit:open-tab", "Open in Tab")
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &c.copySHA, "window-commit:copy-sha", copyWords, false)
					}),
				)
			}),
		)
	})
}

func (v *PullsView) windowMessage(u *ShipView, gtx layout.Context, oid, body string) layout.Dimensions {
	c := u.commitOf(v)
	open := c.open[oid]
	text, cut := foldLines(body, windowMessageLines)
	if open {
		text, cut = body, false
	}
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
	l.MaxLines = 0
	if !open {
		l.MaxLines = windowMessageLines
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area("window-commit:message", l.Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !open && !cut {
				return layout.Dimensions{}
			}
			words := "Show All"
			if open {
				words = "Show Less"
			}
			gtx.Constraints.Min = image.Point{}
			return u.Link(gtx, &c.showAll, "window-commit:show-all", words)
		}),
	)
}

func (v *PullsView) windowCommitFiles(u *ShipView, gtx layout.Context, wt core.Worktree, shown gitdiff.CommitShown, pick bool) layout.Dimensions {
	t := &u.commitOf(v).Tree
	t.Frame++
	t.Branch = v.Branch
	src := windowCommitSrc(shown.OID)
	var ins review.Insights
	if u.Commits() != nil {
		ins, _ = u.Commits().CommitInsights(wt.ID, shown.OID)
	}
	sel := src.Selected(wt)
	t.foldDirs, t.openDir = len(shown.Changes.Files) > CommitFoldDirsAbove, sel
	t.handleSort(u, gtx)
	t.filterInput(u, gtx, wt, src)
	t.buildFiles(u, wt, src, nil, shown.Changes, ins)
	if _, ok := t.byPath[sel]; pick && !ok && len(t.Files) > 0 {
		u.Sink().Push(src.SelectCmd(wt.ID, t.Files[0].Path, true))
	}
	return u.Area("window-commit:tree", func(gtx layout.Context) layout.Dimensions {
		return t.layoutCommitTree(u, gtx, wt, shown)
	})(gtx)
}

func messageBody(message string) string {
	_, body, _ := strings.Cut(strings.TrimSpace(message), "\n")
	return strings.ReplaceAll(strings.TrimSpace(body), "\t", "    ")
}

func foldLines(body string, n int) (string, bool) {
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

func shortHash(oid string) string {
	if len(oid) > 8 {
		return oid[:8]
	}
	return oid
}
