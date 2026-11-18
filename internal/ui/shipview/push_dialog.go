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
	CommitFiles(worktreeID core.ID, oid string) ([]gitdiff.File, bool)
}

func (u *ShipView) SetPushSource(s PushSource) { u.Push = s }

const PushDialogWidth unit.Dp = 704

type PushDialog struct {
	rows              map[string]*widget.Clickable
	Open              map[string]bool
	list              widget.List
	force             widget.Clickable
	review            widget.Clickable
	CreatePR          widget.Clickable
	listed, wasBehind bool
	guardUntil        time.Time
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
}

func (u *ShipView) pushStateOf(wt core.ID) pushState {
	if u.Push == nil {
		return pushState{}
	}
	out, loaded := u.Push.Outgoing(wt)
	return pushState{out: out, loaded: loaded, checking: loaded && u.Push.OutgoingChecking(wt), err: u.Push.OutgoingError(wt)}
}

func (u *ShipView) PushBody(gtx layout.Context) layout.Dimensions {
	p := u.ShipPushDialog()
	wt, ok := u.WorktreeByID(u.ShipDialogTarget())
	if !ok {
		return layout.Dimensions{}
	}
	st := u.pushStateOf(wt.ID)
	if behind := st.loaded && st.out.Behind > 0; behind != p.wasBehind {
		if behind && p.listed {
			p.guardUntil = gtx.Now.Add(pushSwapGuard)
		}
		p.wasBehind = behind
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
			return u.LoadingHint(gtx, "Reading what would go out…")
		}))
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
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "a row opens into its files · double-click a file to see it in that commit").Layout),
				)
			}),
		)
		if st.out.Behind > 0 {
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushBehindBox(gtx, st, upstream) }))
		}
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
		parts = append(parts, "No upstream yet: the push sets it.")
	}
	n := len(st.out.Commits)
	switch {
	case n > 0 && st.out.Uncounted:
		parts = append(parts, kit.Plural(n, "commit", "commits")+" · counting files and lines…")
	case n > 0:
		parts = append(parts, fmt.Sprintf("%s · %s · +%d −%d", kit.Plural(n, "commit", "commits"), kit.Plural(st.out.Files(), "file", "files"), st.out.Added(), st.out.Deleted()))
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
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.StatusColor(core.Done), fmt.Sprintf("+%d", added)).Layout),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Danger, fmt.Sprintf("−%d", deleted)).Layout),
		)
	})
}

func (u *ShipView) pushBehindBox(gtx layout.Context, st pushState, upstream string) layout.Dimensions {
	return u.Surface(gtx, 4, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.WarningTriangle(gtx, gtx.Dp(14)) }),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("%s has %s you don't have. A plain push would be rejected.", upstream, kit.Plural(st.out.Behind, "commit", "commits")))
					l.MaxLines = 0
					return kit.LabelledBox("push:behind", l.Layout)(gtx)
				}),
			)
		})
	})
}

func overwriteLabel(behind int) string {
	switch behind {
	case 0:
		return "Overwrite origin…"
	case 1:
		return "Overwrite 1 Commit…"
	}
	return fmt.Sprintf("Overwrite %d Commits…", behind)
}

func (u *ShipView) AskForcePush(c core.AskForcePush, also ...core.Command) {
	n := len(c.Commits)
	remote := remoteOf(c.Upstream)
	spec := uiview.ConfirmSpec{
		Title:   fmt.Sprintf("Overwrite %s on %s?", kit.Plural(n, "commit", "commits"), c.Upstream),
		Message: "Whoever has them keeps them locally.",
		Action:  "Overwrite " + kit.Plural(n, "Commit", "Commits"),
		Cmd:     core.ConfirmPush{WorktreeID: c.WorktreeID, Force: true},
		Also:    also,
		Do:      func() { u.PushAsking = false },
		Wide:    true,
	}
	if n == 0 {
		spec.Title = fmt.Sprintf("Overwrite %s?", c.Upstream)
		spec.Message = remote + " has commits you don't have, and they could not be listed. Whoever has them keeps them locally."
		spec.Action = "Overwrite " + c.Upstream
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

func pushNotReadyWhy(st pushState) string {
	switch {
	case !st.loaded:
		return "Reading what the push would send"
	case st.err != "":
		return "Couldn't read what the push would send: " + st.err
	}
	return "Nothing to push: every commit is on the remote already"
}

func (u *ShipView) PushDialogButtons(gtx layout.Context) layout.Dimensions {
	p := u.ShipPushDialog()
	okBtn, cancelBtn := u.ShipDialogOK(), u.ShipDialogCancel()
	wt, _ := u.WorktreeByID(u.ShipDialogTarget())
	st := u.pushStateOf(wt.ID)
	label, behind, ready := "Push", false, st.loaded && st.err == "" && len(st.out.Commits) > 0
	switch {
	case !ready:
	case st.out.Behind > 0:
		label, behind = "Pull, then push", true
	case st.out.Upstream == "":
		label = "Push new branch"
	default:
		label = fmt.Sprintf("Push %s", kit.Plural(len(st.out.Commits), "commit", "commits"))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, cancelBtn, "btn:cancel", "Cancel", false)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !behind {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &p.force, "btn:force", overwriteLabel(st.out.Behind), false)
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
			if !ready {
				return u.DisabledButton(gtx, "btn:ok", label, pushNotReadyWhy(st))
			}
			return u.Button(gtx, okBtn, "btn:ok", label, true)
		}),
	)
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
	if !st.loaded || st.err != "" || len(st.out.Commits) == 0 || p.guarded(u.Now()) {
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
