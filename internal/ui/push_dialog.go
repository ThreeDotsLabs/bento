package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type PushSource interface {
	Outgoing(worktreeID core.ID) (gitdiff.Outgoing, bool)
	OutgoingError(worktreeID core.ID) string
	OutgoingFetchedAt(worktreeID core.ID) time.Time
	OutgoingChecking(worktreeID core.ID) bool
	CommitFiles(worktreeID core.ID, oid string) ([]gitdiff.File, bool)
}

func (u *UI) SetPushSource(s PushSource) { u.push = s }

const pushDialogWidth unit.Dp = 704

type pushDialog struct {
	rows              map[string]*widget.Clickable
	open              map[string]bool
	list              widget.List
	force             widget.Clickable
	review            widget.Clickable
	createPR          widget.Clickable
	listed, wasBehind bool
	guardUntil        time.Time
}

const pushSwapGuard = 400 * time.Millisecond

func (p *pushDialog) guarded(now time.Time) bool { return now.Before(p.guardUntil) }

func (p *pushDialog) row(id string) *widget.Clickable {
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

func (u *UI) pollPushDialog() {
	wtID := u.state.PushDialog
	if wtID == "" {
		u.pushShown, u.pushAsking = "", false
		return
	}
	if u.pushAsking && u.dialog.kind == dialogNone {
		u.pushShown, u.pushAsking = "", false
	}
	if u.pushShown == wtID || u.dialog.kind != dialogNone {
		return
	}
	if _, ok := u.worktreeByID(wtID); !ok || u.push == nil {
		u.pushShown = wtID
		u.sink.Push(core.ClosePushDialog{})
		return
	}
	u.pushShown = wtID
	u.dialog = &dialogState{kind: dialogPush, target: wtID}
	u.dialog.push.open = map[string]bool{}
}

type pushState struct {
	out      gitdiff.Outgoing
	loaded   bool
	checking bool
	err      string
}

func (u *UI) pushStateOf(wt core.ID) pushState {
	if u.push == nil {
		return pushState{}
	}
	out, loaded := u.push.Outgoing(wt)
	return pushState{out: out, loaded: loaded, checking: loaded && u.push.OutgoingChecking(wt), err: u.push.OutgoingError(wt)}
}

func (u *UI) pushBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	p := &d.push
	wt, ok := u.worktreeByID(d.target)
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
		u.askForcePush(ask)
		u.pushAsking = true
		return layout.Dimensions{}
	}
	if p.createPR.Clicked(gtx) {
		u.closeDialog()
		u.openCreatePR(wt)
		return layout.Dimensions{}
	}
	if u.pushRowClicks(gtx, wt, st) {
		return layout.Dimensions{}
	}
	upstream := st.out.Upstream
	target := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(labelledBox("push:branch", u.label(theme.FontMono, theme.TextSize, theme.Text, wt.Branch).Layout)),
			hspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextFaint, "→").Layout),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !st.loaded {
					return u.label(theme.FontMono, theme.TextSize, theme.TextDim, wt.PushTo().String()).Layout(gtx)
				}
				if upstream == "" {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(labelledBox("push:upstream", u.label(theme.FontMono, theme.TextSize, theme.Text, wt.PushTo().String()).Layout)),
						hspace(theme.PadSmall),
						layout.Rigid(labelledBox("push:new-branch", u.label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, "· new branch").Layout)),
					)
				}
				return labelledBox("push:upstream", u.label(theme.FontMono, theme.TextSize, theme.Text, upstream).Layout)(gtx)
			}),
		)
	}
	hint := u.pushHint(gtx, wt, st)
	children := []layout.FlexChild{
		layout.Rigid(target),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(labelledBox("push:hint", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !st.checking {
						return layout.Dimensions{}
					}
					sep := " · "
					if hint == "" {
						sep = ""
					}
					return u.area("push:checking", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, sep).Layout),
							layout.Rigid(u.loader(theme.StatusColor(core.Working), loaderSmall)),
							hspace(4),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), "checking origin…").Layout),
						)
					})(gtx)
				}),
			)
		}),
		vspace(10),
	}
	switch {
	case !st.loaded:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(60)
			return u.loadingHint(gtx, "Reading what would go out…")
		}))
	case st.err != "":
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSize, theme.Danger, st.err)
			l.MaxLines = 0
			return labelledBox("push:error", l.Layout)(gtx)
		}))
	case len(st.out.Commits) == 0:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(60)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.dotSized(gtx, core.Done, false, theme.Dot)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(labelledBox("push:up-to-date", u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Everything is already on "+upstreamOr(upstream, wt)+".").Layout)),
				)
			})
		}))
	default:
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushList(gtx, wt, st) }),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &p.review, "push:review", "Review as one diff")
					}),
					hspace(theme.Pad),
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "a row opens into its files · double-click a file to see it in that commit").Layout),
				)
			}),
		)
		if st.out.Behind > 0 {
			children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushBehindBox(gtx, st, upstream) }))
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

func (u *UI) pushHint(gtx layout.Context, wt core.Worktree, st pushState) string {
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
		parts = append(parts, plural(n, "commit", "commits")+" · counting files and lines…")
	case n > 0:
		parts = append(parts, fmt.Sprintf("%s · %s · +%d −%d", plural(n, "commit", "commits"), plural(st.out.Files(), "file", "files"), st.out.Added(), st.out.Deleted()))
	}
	if u.push != nil && !st.checking {
		if at := u.push.OutgoingFetchedAt(wt.ID); !at.IsZero() {
			parts = append(parts, wt.PushTo().Remote+" checked "+ago(gtx.Now, at))
		}
	}
	return strings.Join(parts, " · ")
}

func (u *UI) pushRowClicks(gtx layout.Context, wt core.Worktree, st pushState) bool {
	p := &u.dialog.push
	for _, c := range st.out.Commits {
		if p.row("commit:" + c.OID).Clicked(gtx) {
			p.open[c.OID] = !p.open[c.OID]
		}
		if !p.open[c.OID] || u.push == nil {
			continue
		}
		files, _ := u.push.CommitFiles(wt.ID, c.OID)
		for _, f := range files {
			id := "file:" + c.OID + ":" + f.Path
			row := p.row(id)
			row.Clicked(gtx)
			if _, pressed := u.pressedNow(gtx, row); pressed && u.pressCount(gtx, "push:"+id) == 2 {
				u.openBranchReviewAt(wt.ID, st.out.Upstream, core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}, f.Path)
				return true
			}
		}
	}
	return false
}

func (u *UI) openBranchReviewAt(wt core.ID, upstream string, scope core.CommitScope, file string) {
	u.sink.Push(core.OpenBranchReview{WorktreeID: wt})
	u.sink.Push(core.SetBranchBase{WorktreeID: wt, Base: upstream})
	u.sink.Push(core.SetCommitScope{WorktreeID: wt, Branch: true, Scope: scope})
	if file != "" {
		u.sink.Push(core.SelectBranchFile{WorktreeID: wt, Path: file, Open: true})
	}
	u.closeDialog()
}

func (u *UI) pushList(gtx layout.Context, wt core.Worktree, st pushState) layout.Dimensions {
	p := &u.dialog.push
	type item struct {
		commit  gitdiff.OutCommit
		file    gitdiff.File
		isFile  bool
		reading bool
	}
	var items []item
	for _, c := range st.out.Commits {
		items = append(items, item{commit: c})
		if !p.open[c.OID] || u.push == nil {
			continue
		}
		files, ok := u.push.CommitFiles(wt.ID, c.OID)
		if !ok {
			items = append(items, item{commit: c, reading: true})
		}
		for _, f := range files {
			items = append(items, item{commit: c, file: f, isFile: true})
		}
	}
	p.list.Axis = layout.Vertical
	const rowH = 26
	return u.surface(gtx, 6, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(unit.Dp(rowH*min(len(items), 12))))
		gtx.Constraints.Min = gtx.Constraints.Max
		return layoutList(gtx, &p.list.List, len(items), func(gtx layout.Context, k int) layout.Dimensions {
			it := items[k]
			switch {
			case it.reading:
				return layout.Inset{Left: 36, Top: 4, Bottom: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading the files…").Layout)
			case it.isFile:
				return u.pushFileRow(gtx, it.commit, it.file)
			}
			return u.pushCommitRow(gtx, it.commit, st.out.Uncounted)
		})
	})
}

func (u *UI) pushCommitRow(gtx layout.Context, c gitdiff.OutCommit, uncounted bool) layout.Dimensions {
	p := &u.dialog.push
	ic := u.icons.collapsed
	if p.open[c.OID] {
		ic = u.icons.expanded
	}
	files := plural(c.Files, "file", "files")
	if uncounted {
		files = ""
	}
	return u.clickRow(gtx, p.row("commit:"+c.OID), "push:commit:"+c.Short, false, 26, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, ic, theme.IconChevron) }),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(58)
					return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, c.Short).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSize, theme.Text, c.Subject)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, files).Layout),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if uncounted {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(pushCountsWidth), 0)}
					}
					return u.pushCounts(gtx, c.Added, c.Deleted)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(28)
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, initials(c.Author)).Layout(gtx)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(44)
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, since(gtx.Now, c.When)).Layout(gtx)
				}),
			)
		})
	})
}

func (u *UI) pushFileRow(gtx layout.Context, c gitdiff.OutCommit, f gitdiff.File) layout.Dimensions {
	p := &u.dialog.push
	id := "file:" + c.OID + ":" + f.Path
	kind, colour := string(f.Kind), theme.Accent
	switch f.Kind {
	case gitdiff.Added:
		colour = theme.StatusColor(core.Done)
	case gitdiff.Deleted:
		colour = theme.Danger
	}
	dir, base := path.Split(f.Path)
	return u.clickRow(gtx, p.row(id), "push:file:"+c.Short+":"+f.Path, false, 22, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + 26, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.label(theme.FontMono, theme.TextSizeSmall, colour, kind).Layout(gtx)
				}),
				layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, base).Layout),
				hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, dir)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushCounts(gtx, f.Added, f.Deleted) }),
				hspace(unit.Dp(80)),
			)
		})
	})
}

const pushCountsWidth = unit.Dp(84)

func (u *UI) pushCounts(gtx layout.Context, added, deleted int) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(pushCountsWidth)
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if added < 0 || deleted < 0 {
			return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "binary").Layout(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.StatusColor(core.Done), fmt.Sprintf("+%d", added)).Layout),
			hspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Danger, fmt.Sprintf("−%d", deleted)).Layout),
		)
	})
}

func (u *UI) pushBehindBox(gtx layout.Context, st pushState, upstream string) layout.Dimensions {
	return u.surface(gtx, 4, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(14)) }),
				hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("%s has %s you don't have. A plain push would be rejected.", upstream, plural(st.out.Behind, "commit", "commits")))
					l.MaxLines = 0
					return labelledBox("push:behind", l.Layout)(gtx)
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

func (u *UI) askForcePush(c core.AskForcePush, also ...core.Command) {
	n := len(c.Commits)
	spec := confirmSpec{
		title:   fmt.Sprintf("Overwrite %s on %s?", plural(n, "commit", "commits"), c.Upstream),
		message: "These commits leave the branch on " + remoteOf(c.Upstream) + ". Whoever has them keeps them locally.",
		action:  "Overwrite",
		cmd:     core.ConfirmPush{WorktreeID: c.WorktreeID, Force: true},
		also:    also,
		do:      func() { u.pushAsking = false },
	}
	if n == 0 {
		spec.title = fmt.Sprintf("Overwrite %s?", c.Upstream)
		spec.message = remoteOf(c.Upstream) + " has commits you don't have, and they could not be listed. They leave the branch on " + remoteOf(c.Upstream) + "; whoever has them keeps them locally."
	}
	for i, oc := range c.Commits {
		if i == confirmRowsMax {
			spec.list = append(spec.list, confirmRow{id: "more", name: fmt.Sprintf("and %d more", n-i)})
			break
		}
		what := oc.Subject
		for _, s := range []string{oc.Author, since(u.now, oc.When)} {
			if s != "" {
				what += " · " + s
			}
		}
		spec.list = append(spec.list, confirmRow{id: oc.Short, name: oc.Short, what: what})
	}
	u.openConfirm(spec)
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

func (u *UI) pushDialogButtons(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	p := &d.push
	wt, _ := u.worktreeByID(d.target)
	st := u.pushStateOf(wt.ID)
	label, behind, ready := "Push", false, st.loaded && st.err == "" && len(st.out.Commits) > 0
	switch {
	case !ready:
	case st.out.Behind > 0:
		label, behind = "Pull, then push", true
	case st.out.Upstream == "":
		label = "Push new branch"
	default:
		label = fmt.Sprintf("Push %s", plural(len(st.out.Commits), "commit", "commits"))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &d.cancel, "btn:cancel", "Cancel", false)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !behind {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &p.force, "btn:force", overwriteLabel(st.out.Behind), false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ready || behind || !u.pushOffersPR(wt) {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &p.createPR, "btn:push-create-pr", "Push and Create PR…", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ready {
				return u.disabledButton(gtx, "btn:ok", label, pushNotReadyWhy(st))
			}
			return u.button(gtx, &d.ok, "btn:ok", label, true)
		}),
	)
}

func (u *UI) pushOffersPR(wt core.Worktree) bool {
	if u.pulls == nil {
		return false
	}
	if _, has := u.pulls.PRForBranch(wt.ID); has {
		return false
	}
	f, known := u.freshnessOf(wt.ID)
	return known && !f.IsBase && f.Base != "" && f.Base != wt.Branch
}

func (u *UI) submitPush() {
	d := u.dialog
	wt, ok := u.worktreeByID(d.target)
	if !ok {
		u.closeDialog()
		return
	}
	st := u.pushStateOf(wt.ID)
	if !st.loaded || st.err != "" || len(st.out.Commits) == 0 || d.push.guarded(u.now) {
		return
	}
	u.sink.Push(core.ConfirmPush{WorktreeID: wt.ID, PullFirst: st.out.Behind > 0})
	u.closeDialog()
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
