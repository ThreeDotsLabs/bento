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
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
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
	title, text string
	checking    bool
	conflicts   bool
	dirty       string
}

func pushBehindOf(st pushState, upstream string) pushBehind {
	n := len(st.out.Commits)
	b := pushBehind{title: fmt.Sprintf("%s has %s you don't have", upstream, kit.Plural(st.out.Behind, "commit", "commits"))}
	yours, goes, them := fmt.Sprintf("your %d", n), "go", "them"
	if n == 1 {
		yours, goes = "yours", "goes"
	}
	if st.out.Behind == 1 {
		them = "it"
	}
	c := st.check
	switch {
	case c != nil && c.Verdict == core.PullConflicts:
		b.conflicts, b.text = true, "Putting "+yours+" on top stops on conflicts in "+core.SomeFiles(c.Files)+"."
	case len(st.dirty) > 0:
		b.dirty = "Uncommitted changes in " + core.SomeFiles(st.dirty) + ": git won't put commits on top over them"
		b.text = b.dirty + ". Commit them or put them aside first."
	case c != nil && c.Verdict == core.PullClean:
		b.text = uiview.UpperFirst(yours) + " " + goes + " on top of " + them + " with no conflicts."
	case c != nil && (c.Verdict == core.PullUnchecked || c.Verdict == core.PullFailed):
		b.text = "A plain push would be rejected. " + core.UncheckedWords(c) + "."
	default:
		b.checking, b.text = true, "A plain push would be rejected. Checking whether "+yours+" "+goes+" on top…"
	}
	return b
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
	if !st.loaded {
		return u.pushReading(gtx, st)
	}
	switch {
	case st.err != "":
		return kit.LabelledBox("push:error", u.NoteColour(st.err, theme.Danger))(gtx)
	case len(st.out.Commits) == 0:
		return kit.LabelledBox("push:up-to-date", u.NoteColour("Everything is already on "+upstreamOr(st.out.Upstream, wt)+".", theme.TextDim))(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-gtx.Dp(28))
			return u.pushList(gtx, wt, st)
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &p.review, "push:review", "Review as one diff", theme.TextSizeNote)
		}),
	)
}

func (u *ShipView) pushReading(gtx layout.Context, st pushState) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(60)
			return u.LoadingHint(gtx, pushReadWords(st, gtx.Now), kit.Load{})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !st.waits || st.wait.Total <= 0 {
				return layout.Dimensions{}
			}
			return layout.Center.Layout(gtx, kit.LabelledBox("push:bring-bar", func(gtx layout.Context) layout.Dimensions {
				return kit.ProgressBar(gtx, float32(st.wait.Done)/float32(st.wait.Total), 260)
			}))
		}),
	)
}

func (u *ShipView) PushTitle() string {
	st := u.pushStateOf(u.ShipDialogTarget())
	if n := len(st.out.Commits); st.loaded && n > 0 {
		return "Push " + kit.Plural(n, "commit", "commits")
	}
	return "Push commits"
}

func (u *ShipView) PushTarget(gtx layout.Context) layout.Dimensions {
	wt, ok := u.WorktreeByID(u.ShipDialogTarget())
	if !ok {
		return layout.Dimensions{}
	}
	st := u.pushStateOf(wt.ID)
	name := func(id, text string) layout.FlexChild {
		return layout.Rigid(kit.LabelledBox(id, u.Label(theme.FontMono, theme.TextSizeMono, theme.TextDim, text).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				name("push:branch", wt.Branch), kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "→").Layout), kit.Hspace(6),
				name("push:upstream", upstreamOr(st.out.Upstream, wt)),
			}
			if st.loaded && st.err == "" && st.out.Upstream == "" {
				children = append(children, kit.Hspace(theme.Pad), layout.Rigid(kit.LabelledBox("push:new-branch", u.Label(theme.FontUI, theme.TextSizeNote, theme.CheckPending, "a new branch there").Layout)))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		}),
		kit.Vspace(3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(kit.LabelledBox("push:hint", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.pushHint(gtx, wt, st)).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !st.checking {
						return layout.Dimensions{}
					}
					return u.Area("push:checking", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							kit.Hspace(theme.PadSmall),
							layout.Rigid(u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)),
							kit.Hspace(4),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.StatusColor(core.Working), "Checking "+wt.PushTo().Remote+"…").Layout),
						)
					})(gtx)
				}),
			)
		}),
	)
}

func (u *ShipView) PushVerdict() *kit.Notice {
	wt, ok := u.WorktreeByID(u.ShipDialogTarget())
	if !ok {
		return nil
	}
	st := u.pushStateOf(wt.ID)
	switch {
	case !st.loaded || st.err != "":
		return nil
	case st.out.Stopped.Stops():
		title, text, _ := strings.Cut(st.out.Stopped.Refusal(wt.Branch), ": ")
		return &kit.Notice{ID: "push:stopped", Kind: kit.NoticeBad, Title: uiview.UpperFirst(title), Text: uiview.UpperFirst(strings.TrimSuffix(text, ".")) + "."}
	case st.out.Behind == 0 || len(st.out.Commits) == 0:
		return nil
	}
	b := pushBehindOf(st, upstreamOr(st.out.Upstream, wt))
	n := &kit.Notice{ID: "push:behind", Kind: kit.NoticeWaits, Title: b.title, Text: b.text}
	if b.conflicts || b.dirty != "" {
		n.Kind = kit.NoticeBad
	}
	return n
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
	switch {
	case !st.loaded:
		return "Reading the commits…"
	case st.err != "":
		return "bento couldn't read what would go out."
	}
	var says []string
	switch n := len(st.out.Commits); {
	case n > 0 && st.out.Uncounted:
		says = append(says, "Counting files and lines…")
	case n > 0:
		says = append(says, kit.Plural(st.out.Files(), "file", "files")+", +"+Thousands(st.out.Added())+" −"+Thousands(st.out.Deleted())+".")
	}
	if st.out.Upstream == "" {
		says = append(says, "The push makes it the upstream.")
	}
	if u.Push != nil && !st.checking {
		if at := u.Push.OutgoingFetchedAt(wt.ID); !at.IsZero() {
			says = append(says, wt.PushTo().Remote+" checked "+uiview.Ago(gtx.Now, at)+".")
		}
	}
	return strings.Join(says, " ")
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
			if p.row(id).Clicked(gtx) {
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
	h := 0
	for _, it := range items {
		if it.isFile || it.reading {
			h += gtx.Dp(pushFileRowH)
			continue
		}
		h += gtx.Dp(pushCommitRowH)
	}
	authors := pushAuthors(st.out.Commits)
	pad := gtx.Dp(4)
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, min(gtx.Constraints.Max.Y, h+2*pad, gtx.Dp(12*pushCommitRowH)))
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-2*pad)))
			return u.OverlayList(gtx, &p.list, len(items), func(gtx layout.Context, k int) layout.Dimensions {
				it := items[k]
				switch {
				case it.reading:
					return layout.Inset{Left: pushFileIn, Top: 4, Bottom: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading the files…").Layout)
				case it.isFile:
					return u.pushFileRow(gtx, it.commit, it.file)
				}
				return u.pushCommitRow(gtx, it.commit, st.out.Uncounted, authors)
			})
		})
	})
}

const (
	pushCommitRowH unit.Dp = 32
	pushFileRowH   unit.Dp = 24
	pushFileIn     unit.Dp = 36
)

func pushAuthors(cs []gitdiff.OutCommit) bool {
	for _, c := range cs {
		if c.Author != cs[0].Author {
			return true
		}
	}
	return false
}

func (u *ShipView) pushCommitRow(gtx layout.Context, c gitdiff.OutCommit, uncounted, authors bool) layout.Dimensions {
	p := u.ShipPushDialog()
	ic := u.Icons().Collapsed
	if p.Open[c.OID] {
		ic = u.Icons().Expanded
	}
	files := kit.Plural(c.Files, "file", "files")
	if uncounted {
		files = ""
	}
	cell := func(w unit.Dp, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	}
	return u.ClickRow(gtx, p.row("commit:"+c.OID), "push:commit:"+c.Short, false, pushCommitRowH, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: asksheet.RowPadX() - 4, Right: asksheet.RowPadX() - 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, ic, theme.IconChevron) }),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(62)
					return u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, c.Short).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Subject)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(16),
			}
			if authors {
				children = append(children, cell(96, c.Author), kit.Hspace(12))
			}
			children = append(children,
				cell(48, uiview.Since(gtx.Now, c.When)),
				kit.Hspace(12),
				cell(48, files),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if uncounted {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(pushCountsWidth), 0)}
					}
					return u.pushCounts(gtx, c.Added, c.Deleted)
				}),
			)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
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
	return u.ClickRow(gtx, p.row(id), "push:file:"+c.Short+":"+f.Path, false, pushFileRowH, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: pushFileIn - 4, Right: asksheet.RowPadX() - 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.Label(theme.FontMono, theme.TextSizeNote, colour, kind).Layout(gtx)
				}),
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, base).Layout),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, dir)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushCounts(gtx, f.Added, f.Deleted) }),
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
			layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeNote, theme.StatusColor(core.Done), "+"+Thousands(added)).Layout),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeNote, theme.Danger, "−"+Thousands(deleted)).Layout),
		)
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
	spec.Cols = []asksheet.Col{{Head: "Leaves " + remote}, {Head: "By", W: 96}, {Head: "Made", W: 56}}
	for _, oc := range c.Commits {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "leaves:" + oc.Short, Name: oc.Subject, What: oc.Short, Prose: true,
			Cells: []asksheet.Cell{{Text: oc.Author, Dim: true}, {Text: uiview.Since(u.Now(), oc.When), Dim: true}}})
	}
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
		p := pushPrimary{label: "Pull, Then Push", behind: true, b: pushBehindOf(st, upstreamOr(st.out.Upstream, wt))}
		switch {
		case p.b.conflicts:
			word, _ := u.SpaceAgent(u.SpaceOfWorktree(wt.ID))
			p.label, p.why = "Fix Conflicts with "+word+"…", u.PushFixConflictsCant(wt.ID)
		case p.b.dirty != "":
			p.why = p.b.dirty
		}
		return p
	case st.out.Upstream == "":
		return pushPrimary{label: "Push New Branch"}
	}
	return pushPrimary{label: "Push " + kit.Plural(len(st.out.Commits), "Commit", "Commits")}
}

func (u *ShipView) PushDialogButtons(gtx layout.Context) layout.Dimensions {
	p := u.ShipPushDialog()
	wt, _ := u.WorktreeByID(u.ShipDialogTarget())
	primary := u.pushPrimary(wt, u.pushStateOf(wt.ID))
	button := func(b asksheet.Button) layout.Widget { return asksheet.FootButton(u.MenusOf(), b) }
	var left, beside layout.Widget
	if primary.behind {
		left = button(asksheet.Button{Click: &p.force, ID: "btn:force", Label: forcePushLabel})
	}
	switch {
	case primary.b.conflicts:
		beside = button(asksheet.Button{Click: &p.Pull, ID: "btn:pull", Label: "Pull, Then Push"})
	case !primary.behind && pushReady(u.pushStateOf(wt.ID)) && u.pushOffersPR(wt):
		beside = button(asksheet.Button{Click: &p.CreatePR, ID: "btn:push-create-pr", Label: "Push and Create PR…"})
	}
	return asksheet.FootRow(gtx, left, u.FootRoom("push"),
		button(asksheet.Button{Click: u.ShipDialogCancel(), ID: "btn:cancel", Label: "Cancel", Chord: keymap.Spell("Esc")}),
		beside,
		button(asksheet.Button{Click: u.ShipDialogOK(), ID: "btn:ok", Label: primary.label, Chord: keymap.Spell("↩"), Kind: kit.ButtonPrimary, Off: primary.why}))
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
