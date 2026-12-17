package shipview

import (
	"fmt"
	"image"
	"path"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PushSource interface {
	Outgoing(worktreeID core.ID) (gitdiff.Outgoing, bool)
	OutgoingError(worktreeID core.ID) string
	OutgoingFetchedAt(worktreeID core.ID) time.Time
	OutgoingChecking(worktreeID core.ID) bool
	OutgoingCheck(worktreeID core.ID) (*core.PullCheck, []string)
	OutgoingWait(worktreeID core.ID) (core.StepWait, bool)
	CommitFiles(worktreeID core.ID, oid string) ([]gitdiff.File, bool)
}

func (u *ShipView) SetPushSource(s PushSource) { u.Push = s }

const PushDialogWidth unit.Dp = 704

type PushDialog struct {
	rows       map[string]*widget.Clickable
	Open       map[string]bool
	list       widget.List
	force      widget.Clickable
	Pull       widget.Clickable
	review     widget.Clickable
	CreatePR   widget.Clickable
	listed     bool
	footer     string
	guardUntil time.Time
}

const pushSwapGuard = 400 * time.Millisecond

func (p *PushDialog) guarded(now time.Time) bool { return now.Before(p.guardUntil) }

func (p *PushDialog) row(id string) *widget.Clickable {
	if p.rows == nil {
		p.rows = map[string]*widget.Clickable{}
	}
	c, ok := p.rows[id]
	if !ok {
		c = &widget.Clickable{}
		p.rows[id] = c
	}
	return c
}

func (u *ShipView) PollPushDialog() {
	wtID := u.State().PushDialog
	if wtID == "" {
		u.PushShown, u.PushAsking = "", false
		return
	}
	if u.PushAsking && u.ShipDialogKind() == uiview.DialogNone {
		u.PushShown, u.PushAsking = "", false
	}
	if u.PushShown == wtID || u.ShipDialogKind() != uiview.DialogNone {
		return
	}
	if _, ok := u.WorktreeByID(wtID); !ok || u.Push == nil {
		u.PushShown = wtID
		u.Sink().Push(core.ClosePushDialog{})
		return
	}
	u.PushShown = wtID
	u.ShipOpenPushDialog(wtID)
}

type pushState struct {
	out      gitdiff.Outgoing
	loaded   bool
	checking bool
	err      string
	check    *core.PullCheck
	dirty    []string
	wait     core.StepWait
	waits    bool
}

func (u *ShipView) pushStateOf(wt core.ID) pushState {
	if u.Push == nil {
		return pushState{}
	}
	out, loaded := u.Push.Outgoing(wt)
	st := pushState{out: out, loaded: loaded, checking: loaded && u.Push.OutgoingChecking(wt), err: u.Push.OutgoingError(wt)}
	st.check, st.dirty = u.Push.OutgoingCheck(wt)
	if !loaded {
		st.wait, st.waits = u.Push.OutgoingWait(wt)
	}
	return st
}

func pushReadWords(st pushState, now time.Time) string {
	if !st.waits {
		return "Reading what would go out…"
	}
	what, clock := core.WaitWords(st.wait, now)
	if now.Sub(st.wait.Since) < core.WaitShownAfter {
		return what
	}
	return what + " · " + clock
}

type pushBehind struct {
	text, note      string
	clean, checking bool
	conflicts       bool
	dirty           string
}

func pushBehindOf(st pushState, upstream string) pushBehind {
	n := len(st.out.Commits)
	head := fmt.Sprintf("%s has %s you don't have.", upstream, kit.Plural(st.out.Behind, "commit", "commits"))
	yours, goes, them := fmt.Sprintf("your %d", n), "go", "them"
	if n == 1 {
		yours, goes = "yours", "goes"
	}
	if st.out.Behind == 1 {
		them = "it"
	}
	plain := head + " A plain push would be rejected."
	c := st.check
	switch {
	case c != nil && c.Verdict == core.PullConflicts:
		return pushBehind{conflicts: true, text: head + " Putting " + yours + " on top stops on conflicts in " + core.SomeFiles(c.Files) + "."}
	case len(st.dirty) > 0:
		why := "Uncommitted changes in " + core.SomeFiles(st.dirty) + ": git won't put commits on top over them"
		return pushBehind{dirty: why, text: head + " " + why + ". Commit them or put them aside first."}
	case c != nil && c.Verdict == core.PullClean:
		return pushBehind{clean: true, text: head + " " + strings.ToUpper(yours[:1]) + yours[1:] + " " + goes + " on top of " + them + " with no conflicts."}
	case c != nil && (c.Verdict == core.PullUnchecked || c.Verdict == core.PullFailed):
		return pushBehind{text: plain, note: core.UncheckedWords(c)}
	}
	return pushBehind{text: plain, note: "checking…", checking: true}
}

func (u *ShipView) PushBody(gtx layout.Context) layout.Dimensions {
	p := u.ShipPushDialog()
	wt, ok := u.WorktreeByID(u.ShipDialogTarget())
	if !ok {
		return layout.Dimensions{}
	}
	st := u.pushStateOf(wt.ID)
	if footer := u.pushPrimary(wt, st).label; footer != p.footer {
		if p.listed {
			p.guardUntil = gtx.Now.Add(pushSwapGuard)
		}
		p.footer = footer
	}
	p.listed = p.listed || st.loaded
	if p.review.Clicked(gtx) {
		u.openBranchReviewAt(wt.ID, st.out.Upstream, core.CommitScope{}, "")
		return layout.Dimensions{}
	}
	if p.force.Clicked(gtx) && !p.guarded(gtx.Now) {
		ask := core.AskForcePush{WorktreeID: wt.ID, Upstream: upstreamOr(st.out.Upstream, wt)}
		for _, c := range st.out.Incoming {
			ask.Commits = append(ask.Commits, core.OriginCommit{Short: c.Short, Subject: c.Subject, Author: c.Author, When: c.When})
		}
		u.AskForcePush(ask)
		u.PushAsking = true
		return layout.Dimensions{}
	}
	if p.Pull.Clicked(gtx) && !p.guarded(gtx.Now) {
		u.Sink().Push(core.ConfirmPush{WorktreeID: wt.ID, PullFirst: true})
		u.CloseDialog()
		return layout.Dimensions{}
	}
	if p.CreatePR.Clicked(gtx) {
		u.CloseDialog()
		u.OpenCreatePR(wt)
		return layout.Dimensions{}
	}
	if u.pushRowClicks(gtx, wt, st) {
		return layout.Dimensions{}
	}
	upstream := st.out.Upstream
	target := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("push:branch", u.Label(theme.FontMono, theme.TextSize, theme.Text, wt.Branch).Layout)),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "→").Layout),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !st.loaded {
					return u.Label(theme.FontMono, theme.TextSize, theme.TextDim, wt.PushTo().String()).Layout(gtx)
				}
				if upstream == "" {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(kit.LabelledBox("push:upstream", u.Label(theme.FontMono, theme.TextSize, theme.Text, wt.PushTo().String()).Layout)),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(kit.LabelledBox("push:new-branch", u.Label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, "· new branch").Layout)),
					)
				}
				return kit.LabelledBox("push:upstream", u.Label(theme.FontMono, theme.TextSize, theme.Text, upstream).Layout)(gtx)
			}),
		)
	}
	hint := u.pushHint(gtx, wt, st)
	children := []layout.FlexChild{
		layout.Rigid(target),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(kit.LabelledBox("push:hint", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !st.checking {
						return layout.Dimensions{}
					}
					sep := " · "
					if hint == "" {
						sep = ""
					}
					return u.Area("push:checking", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, sep).Layout),
							layout.Rigid(u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)),
							kit.Hspace(4),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), "checking origin…").Layout),
						)
					})(gtx)
				}),
			)
		}),
		kit.Vspace(10),
	}
	switch {
	case !st.loaded:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(60)
			return u.LoadingHint(gtx, pushReadWords(st, gtx.Now), kit.Load{})
		}))
		if st.waits && st.wait.Total > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, kit.LabelledBox("push:bring-bar", func(gtx layout.Context) layout.Dimensions {
					return kit.ProgressBar(gtx, float32(st.wait.Done)/float32(st.wait.Total), 260)
				}))
			}))
		}
	case st.err != "":
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Danger, st.err)
			l.MaxLines = 0
			return kit.LabelledBox("push:error", l.Layout)(gtx)
		}))
	case len(st.out.Commits) == 0:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(60)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.DotSized(gtx, core.Done, false, theme.Dot)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(kit.LabelledBox("push:up-to-date", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Everything is already on "+upstreamOr(upstream, wt)+".").Layout)),
				)
			})
		}))
	default:
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushList(gtx, wt, st) }),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &p.review, "push:review", "Review as one diff")
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click a commit to expand its files · double-click a file to view its diff").Layout),
				)
			}),
		)
		if st.out.Behind > 0 && !st.out.Stopped.Stops() {
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushBehindBox(gtx, st, upstream) }))
		}
	}
	if st.loaded && st.err == "" && st.out.Stopped.Stops() {
		children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.pushWarnBox(gtx, "push:stopped", st.out.Stopped.Refusal(wt.Branch))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func remoteOf(upstream string) string {
	remote, _, _ := strings.Cut(upstream, "/")
	return remote
}

func upstreamOr(upstream string, wt core.Worktree) string {
	if upstream != "" {
		return upstream
	}
	return wt.PushTo().String()
}

func (u *ShipView) pushHint(gtx layout.Context, wt core.Worktree, st pushState) string {
	if !st.loaded {
		return "Reading the commits…"
	}
	if st.err != "" {
		return "Could not read what would go out."
	}
	parts := []string{}
	if st.out.Upstream == "" {
		parts = append(parts, "No upstream branch yet; pushing will set it.")
	}
	n := len(st.out.Commits)
	switch {
	case n > 0 && st.out.Uncounted:
		parts = append(parts, kit.Plural(n, "commit", "commits")+" · counting files and lines…")
	case n > 0:
		parts = append(parts, kit.Plural(n, "commit", "commits")+" · "+kit.Plural(st.out.Files(), "file", "files")+" · +"+Thousands(st.out.Added())+" −"+Thousands(st.out.Deleted()))
	}
	if u.Push != nil && !st.checking {
		if at := u.Push.OutgoingFetchedAt(wt.ID); !at.IsZero() {
			parts = append(parts, wt.PushTo().Remote+" checked "+uiview.Ago(gtx.Now, at))
		}
	}
	return strings.Join(parts, " · ")
}

func (u *ShipView) pushRowClicks(gtx layout.Context, wt core.Worktree, st pushState) bool {
	p := u.ShipPushDialog()
	for _, c := range st.out.Commits {
		if p.row("commit:" + c.OID).Clicked(gtx) {
			p.Open[c.OID] = !p.Open[c.OID]
		}
		if !p.Open[c.OID] || u.Push == nil {
			continue
		}
		files, _ := u.Push.CommitFiles(wt.ID, c.OID)
		for _, f := range files {
			id := "file:" + c.OID + ":" + f.Path
			row := p.row(id)
			row.Clicked(gtx)
			if _, pressed := u.PressedNow(gtx, row); pressed && u.PressCount(gtx, "push:"+id) == 2 {
				u.openBranchReviewAt(wt.ID, st.out.Upstream, core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}, f.Path)
				return true
			}
		}
	}
	return false
}

func (u *ShipView) openBranchReviewAt(wt core.ID, upstream string, scope core.CommitScope, file string) {
	u.Sink().Push(core.OpenBranchReview{WorktreeID: wt})
	u.Sink().Push(core.SetBranchBase{WorktreeID: wt, Base: upstream})
	u.Sink().Push(core.SetCommitScope{WorktreeID: wt, Branch: true, Scope: scope})
	if file != "" {
		u.Sink().Push(core.SelectBranchFile{WorktreeID: wt, Path: file, Open: true})
	}
	u.ShowToolWindow(uiview.TwBranch)
	u.CloseDialog()
}

func (u *ShipView) pushList(gtx layout.Context, wt core.Worktree, st pushState) layout.Dimensions {
	p := u.ShipPushDialog()
	type item struct {
		commit  gitdiff.OutCommit
		file    gitdiff.File
		isFile  bool
		reading bool
	}
	var items []item
	for _, c := range st.out.Commits {
		items = append(items, item{commit: c})
		if !p.Open[c.OID] || u.Push == nil {
			continue
		}
		files, ok := u.Push.CommitFiles(wt.ID, c.OID)
		if !ok {
			items = append(items, item{commit: c, reading: true})
		}
		for _, f := range files {
			items = append(items, item{commit: c, file: f, isFile: true})
		}
	}
	p.list.Axis = layout.Vertical
	const rowH = 26
	return u.Surface(gtx, 6, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(unit.Dp(rowH*min(len(items), 12))))
		gtx.Constraints.Min = gtx.Constraints.Max
		return kit.LayoutList(gtx, &p.list.List, len(items), func(gtx layout.Context, k int) layout.Dimensions {
			it := items[k]
			switch {
			case it.reading:
				return layout.Inset{Left: 36, Top: 4, Bottom: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading the files…").Layout)
			case it.isFile:
				return u.pushFileRow(gtx, it.commit, it.file)
			}
			return u.pushCommitRow(gtx, it.commit, st.out.Uncounted)
		})
	})
}

func (u *ShipView) pushCommitRow(gtx layout.Context, c gitdiff.OutCommit, uncounted bool) layout.Dimensions {
	p := u.ShipPushDialog()
	ic := u.Icons().Collapsed
	if p.Open[c.OID] {
		ic = u.Icons().Expanded
	}
	files := kit.Plural(c.Files, "file", "files")
	if uncounted {
		files = ""
	}
	return u.ClickRow(gtx, p.row("commit:"+c.OID), "push:commit:"+c.Short, false, 26, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, ic, theme.IconChevron) }),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(58)
					return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, c.Short).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Subject)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, files).Layout),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if uncounted {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(pushCountsWidth), 0)}
					}
					return u.pushCounts(gtx, c.Added, c.Deleted)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(28)
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, initials(c.Author)).Layout(gtx)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(44)
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.Since(gtx.Now, c.When)).Layout(gtx)
				}),
			)
		})
	})
}

func (u *ShipView) pushFileRow(gtx layout.Context, c gitdiff.OutCommit, f gitdiff.File) layout.Dimensions {
	p := u.ShipPushDialog()
	id := "file:" + c.OID + ":" + f.Path
	kind, colour := string(f.Kind), theme.Accent
	switch f.Kind {
	case gitdiff.Added:
		colour = theme.StatusColor(core.Done)
	case gitdiff.Deleted:
		colour = theme.Danger
	}
	dir, base := path.Split(f.Path)
	return u.ClickRow(gtx, p.row(id), "push:file:"+c.Short+":"+f.Path, false, 22, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + 26, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.Label(theme.FontMono, theme.TextSizeSmall, colour, kind).Layout(gtx)
				}),
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, base).Layout),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, dir)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushCounts(gtx, f.Added, f.Deleted) }),
				kit.Hspace(unit.Dp(80)),
			)
		})
	})
}

const pushCountsWidth = unit.Dp(84)

func (u *ShipView) pushCounts(gtx layout.Context, added, deleted int) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(pushCountsWidth)
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if added < 0 || deleted < 0 {
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "binary").Layout(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.StatusColor(core.Done), "+"+Thousands(added)).Layout),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Danger, "−"+Thousands(deleted)).Layout),
		)
	})
}

func (u *ShipView) pushBehindBox(gtx layout.Context, st pushState, upstream string) layout.Dimensions {
	b := pushBehindOf(st, upstream)
	mark := func(gtx layout.Context) layout.Dimensions { return u.WarningTriangle(gtx, gtx.Dp(14)) }
	if b.clean {
		mark = func(gtx layout.Context) layout.Dimensions {
			return kit.LabelledBox("push:behind:clean", func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Tick, 14, theme.StatusColor(core.Done))
			})(gtx)
		}
	}
	var note layout.Widget
	if b.note != "" {
		note = func(gtx layout.Context) layout.Dimensions {
			return u.Area("push:check", func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				children := []layout.FlexChild{}
				if b.checking {
					ink = theme.StatusColor(core.Working)
					children = append(children, layout.Rigid(u.Loader(ink, uiview.LoaderSmall)), kit.Hspace(4))
				}
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, b.note).Layout))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})(gtx)
		}
	}
	return u.pushBox(gtx, "push:behind", b.text, mark, note)
}

func (u *ShipView) pushWarnBox(gtx layout.Context, id, text string) layout.Dimensions {
	return u.pushBox(gtx, id, text, func(gtx layout.Context) layout.Dimensions { return u.WarningTriangle(gtx, gtx.Dp(14)) }, nil)
}

func (u *ShipView) pushBox(gtx layout.Context, id, text string, mark, note layout.Widget) layout.Dimensions {
	return u.Surface(gtx, 4, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(mark),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
					l.MaxLines = 0
					if note == nil {
						return kit.LabelledBox(id, l.Layout)(gtx)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.LabelledBox(id, l.Layout)),
						kit.Vspace(2),
						layout.Rigid(note),
					)
				}),
			)
		})
	})
}

const forcePushLabel = "Force Push…"

func (u *ShipView) AskForcePush(c core.AskForcePush, also ...core.Command) {
	n := len(c.Commits)
	remote := remoteOf(c.Upstream)
	spec := uiview.ConfirmSpec{
		Title:   fmt.Sprintf("Force push to %s?", c.Upstream),
		Message: fmt.Sprintf("It overwrites %s there. Whoever has them keeps them locally.", kit.Plural(n, "commit", "commits")),
		Action:  "Force Push",
		Cmd:     core.ConfirmPush{WorktreeID: c.WorktreeID, Force: true},
		Also:    also,
		Do:      func() { u.PushAsking = false },
		Wide:    true,
	}
	if n == 0 {
		spec.Message = remote + " has commits you don't have, and they could not be listed: a force push overwrites them. Whoever has them keeps them locally."
		u.OpenConfirm(spec)
		return
	}
	row := uiview.ConfirmRow{Id: "leaves", Kind: "Leaves " + remote, Lost: true}
	for i, oc := range c.Commits {
		if i == uiview.ConfirmRowsMax {
			row.Lines = append(row.Lines, fmt.Sprintf("and %d more", n-i))
			row.LineIds = append(row.LineIds, "more")
			break
		}
		what := oc.Short + " " + oc.Subject
		for _, s := range []string{oc.Author, uiview.Since(u.Now(), oc.When)} {
			if s != "" {
				what += " · " + s
			}
		}
		row.Lines = append(row.Lines, what)
		row.LineIds = append(row.LineIds, oc.Short)
	}
	spec.Rows = []uiview.ConfirmRow{row}
	u.OpenConfirm(spec)
}

func pushNotReadyWhy(st pushState, branch string) string {
	switch {
	case !st.loaded:
		return "Reading what the push would send"
	case st.err != "":
		return "Couldn't read what the push would send: " + st.err
	case st.out.Stopped.Stops():
		return st.out.Stopped.Refusal(branch)
	}
	return "Nothing to push: every commit is on the remote already"
}

type pushPrimary struct {
	label, why string
	behind     bool
	b          pushBehind
}

func (u *ShipView) pushPrimary(wt core.Worktree, st pushState) pushPrimary {
	switch {
	case !pushReady(st):
		return pushPrimary{label: "Push", why: pushNotReadyWhy(st, wt.Branch)}
	case st.out.Behind > 0:
		p := pushPrimary{label: "Pull, then push", behind: true, b: pushBehindOf(st, upstreamOr(st.out.Upstream, wt))}
		switch {
		case p.b.conflicts:
			word, _ := u.SpaceAgent(u.SpaceOfWorktree(wt.ID))
			p.label, p.why = "Fix Conflicts with "+word+"…", u.PushFixConflictsCant(wt.ID)
		case p.b.dirty != "":
			p.why = p.b.dirty
		}
		return p
	case st.out.Upstream == "":
		return pushPrimary{label: "Push new branch"}
	}
	return pushPrimary{label: fmt.Sprintf("Push %s", kit.Plural(len(st.out.Commits), "commit", "commits"))}
}

func (u *ShipView) PushDialogButtons(gtx layout.Context) layout.Dimensions {
	p := u.ShipPushDialog()
	okBtn, cancelBtn := u.ShipDialogOK(), u.ShipDialogCancel()
	wt, _ := u.WorktreeByID(u.ShipDialogTarget())
	st := u.pushStateOf(wt.ID)
	primary := u.pushPrimary(wt, st)
	label, behind, ready := primary.label, primary.behind, pushReady(st)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, u.FootRoom("push")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, cancelBtn, "btn:cancel", "Cancel", false)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !behind {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &p.force, "btn:force", forcePushLabel, false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !primary.b.conflicts {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &p.Pull, "btn:pull", "Pull, then push", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ready || behind || !u.pushOffersPR(wt) {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &p.CreatePR, "btn:push-create-pr", "Push and Create PR…", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if primary.why != "" {
				return u.DisabledButton(gtx, "btn:ok", label, primary.why)
			}
			return u.Button(gtx, okBtn, "btn:ok", label, true)
		}),
	)
}

func pushReady(st pushState) bool {
	return st.loaded && st.err == "" && len(st.out.Commits) > 0 && !st.out.Stopped.Stops()
}

func (u *ShipView) pushOffersPR(wt core.Worktree) bool {
	if u.Pulls() == nil {
		return false
	}
	if _, has := u.Pulls().PRForBranch(wt.ID); has {
		return false
	}
	f, known := u.FreshnessOf(wt.ID)
	return known && !f.IsBase && f.Base != "" && f.Base != wt.Branch
}

func (u *ShipView) SubmitPush() {
	p := u.ShipPushDialog()
	wt, ok := u.WorktreeByID(u.ShipDialogTarget())
	if !ok {
		u.CloseDialog()
		return
	}
	st := u.pushStateOf(wt.ID)
	primary := u.pushPrimary(wt, st)
	if !pushReady(st) || primary.why != "" || p.guarded(u.Now()) {
		return
	}
	if primary.b.conflicts {
		u.CloseDialog()
		u.PushFixConflicts(wt, upstreamOr(st.out.Upstream, wt))
		return
	}
	u.Sink().Push(core.ConfirmPush{WorktreeID: wt.ID, PullFirst: st.out.Behind > 0})
	u.CloseDialog()
}

func initials(name string) string {
	var b strings.Builder
	for _, w := range strings.Fields(name) {
		b.WriteString(strings.ToUpper(w[:1]))
		if b.Len() >= 2 {
			break
		}
	}
	return b.String()
}
