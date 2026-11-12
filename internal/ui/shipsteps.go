package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"iter"
	"slices"
	"strings"
	"unsafe"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) shipStep(gtx layout.Context, c *shipCtx, n int, it core.ApprovalItem) layout.Dimensions {
	r := u.rowOf(c.card, it, true)
	id := "ship:step:" + it.RefOf()
	u.rowInput(gtx, c.card, it, r)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipStepHead(gtx, c, it, r, id) }),
	}
	if line, ink := shipStepLine(c.card, it); line != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, ink, line)
				l.MaxLines = 3
				return u.area(id+":line", l.Layout)(gtx)
			})
		}))
	}
	for i, f := range it.Facts {
		i, f := i, f
		if f.Kind == core.FactHeldBack || f.Kind == core.FactSecret && u.shipFileShown(c, it, f.Path) || f.Kind == core.FactBypass && it.Kind == core.KindMergeOn {
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipFact(gtx, c, it, fmt.Sprintf("ship:fact:%s:%d", it.RefOf(), i), f, false)
			})
		}))
	}
	var body layout.Widget
	switch spec := kindSpecOf(it.Kind); {
	case spec.step != nil:
		body = func(gtx layout.Context) layout.Dimensions { return spec.step(u, gtx, c, it, r) }
	case spec.row != nil:
		body = func(gtx layout.Context) layout.Dimensions { return spec.row(u, gtx, c.card, it, true) }
	default:
		body = u.rowSections(c.card, it, r, id, true)
	}
	if body != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, body)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.stepNotes(gtx, c, it, r, id)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if n == 1 {
				return layout.Dimensions{}
			}
			return hline(theme.BorderLight)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.stepNumber(gtx, n, theme.TextDim)
					}),
					hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
					}),
				)
			})
		}),
	)
}

func (u *UI) shipStepHead(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow, id string) layout.Dimensions {
	w := u.shipStepWords(c, it)
	title, detail, target := w.title, w.detail, w.target
	ink := theme.Text
	if it.Off && c.card.Open() {
		ink = theme.TextDim
	}
	if it.Step != nil && it.Step.Force {
		ink = theme.Batch
	}
	children := make([]layout.FlexChild, 0, 12)
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipTick(gtx, c, it, r, id) }),
		hspace(10),
		layout.Rigid(u.area(id+":title", u.label(theme.FontUIBold, theme.TextSize, ink, title).Layout)),
	)
	if w.pre != "" {
		children = append(children, hspace(theme.PadSmall), layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.pre).Layout))
	}
	switch {
	case it.Kind == core.KindPush && c.card.Open() && slices.Contains(it.Editable, "remote") && !it.Off:
		children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipTargetButton(gtx, c, target)
		}))
	case target != "":
		children = append(children, hspace(theme.PadSmall), layout.Rigid(u.area(id+":target", u.label(theme.FontMono, theme.TextSizeNote, theme.Text, target).Layout)))
	}
	if detail != "" {
		children = append(children, hspace(theme.Pad), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, detail)
			return u.area(id+":detail", l.Layout)(gtx)
		}))
	} else {
		children = append(children, layout.Flexed(1, layout.Spacer{}.Layout))
	}
	if tag, warn := shipTag(it); tag != "" {
		tagInk := theme.TextDim
		if warn {
			tagInk = theme.Batch
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.cardTag(gtx, tag, tagInk) }))
	}
	if c.card.Open() && it.Kind.Ships() && !core.IsShipCaller(c.card.Caller) {
		children = append(children, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.noteHere(c.card, it.RefOf()) {
				return layout.Dimensions{}
			}
			return u.linkSized(gtx, &r.suggest, id+":suggest", "Suggest a Change…", theme.TextSizeNote)
		}))
	}
	h := c.st.headHover(it.RefOf())
	if h.inside {
		c.st.hoverStep = it.RefOf()
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if it.Kind == core.KindPush {
		head = u.area(stepSecID(it.RefOf(), "target"), head)
	}
	return h.layout(gtx, head)
}

func (u *UI) shipTick(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow, id string) layout.Dimensions {
	size := unit.Dp(16)
	switch it.Result {
	case core.ResultRunning:
		return layout.Inset{Left: 2, Right: 2}.Layout(gtx, u.loader(theme.Accent, loaderSmall))
	case core.ResultDone:
		return u.area(id+":done", func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkOK, size, theme.PROpen)
		})(gtx)
	case core.ResultFailed, core.ResultNotRun, core.ResultCancelled:
		return u.area(id+":failed", func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkFail, size, theme.Danger)
		})(gtx)
	case core.ResultInterrupted:
		return smallIconColour(gtx, u.icons.info, size, theme.Batch)
	case core.ResultRejected:
		if !c.card.Open() {
			return smallIconColour(gtx, u.icons.close, size, theme.TextFaint)
		}
	}
	if !c.card.Open() || it.Kind == core.KindMergeOn {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
	}
	ic, ink := u.icons.checked, theme.Accent
	if it.Off {
		ic, ink = u.icons.unchecked, theme.TextDim
	}
	return r.tick.Layout(gtx, labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
		if u.held(&r.tick, id+":tick") || r.tick.Hovered() {
			fillRoundRect(gtx, image.Pt(gtx.Dp(size), gtx.Dp(size)), stateFill(theme.Hover, theme.Hover, theme.Pressed, u.held(&r.tick, id+":tick"), true), gtx.Dp(theme.Radius))
		}
		return smallIconColour(gtx, ic, size, ink)
	}))
}

type stepWords struct{ title, pre, target, detail string }

func (u *UI) shipStepWords(c *shipCtx, it core.ApprovalItem) stepWords {
	s := it.Step
	if s == nil {
		return stepWords{title: it.Title, detail: it.Detail}
	}
	switch it.Kind {
	case core.KindCommit:
		files := 0
		mine, theirs := shipWhose(c.card)
		if len(s.Commits) == 0 {
			mine = 0
		}
		if c.card.Open() && c.wt.Changes.From == c.card.ID {
			files = shipTickedFiles(c)
		} else {
			files = len(s.Files)
		}
		var parts []string
		switch {
		case mine == 0:
		case c.callee == "" || theirs == 0:
			parts = append(parts, plural(mine, "commit", "commits")+" not pushed yet")
		case theirs == mine:
			parts = append(parts, plural(mine, "commit", "commits")+" by "+c.callee)
		default:
			parts = append(parts, plural(mine, "commit", "commits")+" not pushed yet, "+itoa(theirs)+" by "+c.callee)
		}
		if files > 0 {
			parts = append(parts, plural(files, "file", "files")+" to commit")
		}
		return stepWords{title: "Commit", detail: strings.Join(parts, ", ")}
	case core.KindPush:
		target := s.Target.String()
		if s.Force {
			return stepWords{title: "Push, overwriting", target: target}
		}
		title := "Push"
		if n := shipPushCount(c.card); n > 0 {
			title = "Push " + plural(n, "commit", "commits")
		}
		return stepWords{title: title, pre: "→", target: target, detail: it.Detail}
	case core.KindOpenPR:
		w := stepWords{title: "Open a pull request", pre: "into", target: cmp.Or(it.Param("base"), s.Base)}
		if s.HeadRepo != "" {
			w.detail = "from " + s.HeadRepo + ":" + s.Target.Branch
		}
		return w
	case core.KindMergeOn:
		return stepWords{title: "Merge"}
	case core.KindShipReply:
		return stepWords{title: "Reply", detail: shipReplyDetail(it)}
	}
	return stepWords{title: it.Title, detail: it.Detail}
}

func shipReplyDetail(it core.ApprovalItem) string {
	lines := it.ShipReplies()
	w := plural(len(lines), "reply", "replies")
	if n := it.ShipReplyNumber(); n > 0 {
		w = fmt.Sprintf("%s on #%d", plural(len(lines), "reply", "replies"), n)
	}
	w += ", posted as you after the push"
	if slices.ContainsFunc(lines, func(r core.ShipReply) bool { return r.HasShaHolder() }) {
		w += " · " + core.ShaHolder + " becomes the pushed commit"
	}
	return w
}

func shipTickedFiles(c *shipCtx) int {
	if !c.loaded {
		if it, ok := shipRow(c.card, core.RefCommit); ok && it.Step != nil {
			return len(it.Step.Files)
		}
		return 0
	}
	ch := c.wt.Changes
	k := shipTickKey{files: len(c.changes.Files), filesAt: sliceAt(c.changes.Files), pinned: len(ch.Pinned), pinnedAt: sliceAt(ch.Pinned),
		unticked: len(ch.Unticked), untickedAt: sliceAt(ch.Unticked), leftOut: len(ch.LeftOut), included: len(ch.Included)}
	if c.st.ticked.ok && c.st.ticked.key == k {
		return c.st.ticked.n
	}
	n := 0
	for _, f := range c.changes.Files {
		if review.Ticked(ch, f) {
			n++
		}
	}
	c.st.ticked.key, c.st.ticked.n, c.st.ticked.ok = k, n, true
	return n
}

type shipTickKey struct {
	files, pinned, unticked, leftOut, included int
	filesAt, pinnedAt, untickedAt              unsafe.Pointer
}

func shipPushCount(card core.ApprovalCard) int {
	n := shipUnpushedCount(card)
	for _, it := range card.Items {
		if it.Kind == core.KindPush {
			break
		}
		if it.Kind == core.KindCommit && it.Step != nil && !it.Off && it.Result != core.ResultDone && len(it.Step.Files) > 0 {
			n++
		}
	}
	return n
}

func shipUnpushed(card core.ApprovalCard) iter.Seq[core.ShipCommit] {
	return func(yield func(core.ShipCommit) bool) {
		for _, c := range card.ShipCommits() {
			if !c.Pushed && !yield(c) {
				return
			}
		}
	}
}

func shipWhose(card core.ApprovalCard) (unpushed, theirs int) {
	for c := range shipUnpushed(card) {
		unpushed++
		if c.Caller {
			theirs++
		}
	}
	return unpushed, theirs
}

func shipUnpushedCount(card core.ApprovalCard) int {
	n := 0
	for range shipUnpushed(card) {
		n++
	}
	return n
}

func shipTag(it core.ApprovalItem) (string, bool) {
	switch it.Kind {
	case core.KindPush:
		if it.Step != nil && it.Step.Force {
			return "rewrites the remote", true
		}
		return "leaves the app", false
	case core.KindOpenPR, core.KindShipReply, core.KindRequestReview:
		return "posts to GitHub", false
	case core.KindMergeOn:
		return "", false
	}
	return "", false
}

func shipStepLine(card core.ApprovalCard, it core.ApprovalItem) (string, color.NRGBA) {
	switch {
	case it.Result == core.ResultFailed || it.Result == core.ResultNotRun || it.Result == core.ResultCancelled:
		return it.Error, theme.Danger
	case it.Result == core.ResultInterrupted:
		return "running when bento quit", theme.Batch
	case it.Result == core.ResultDone:
		return shipDone(it), theme.TextDim
	case card.Open() && !it.Off && it.Problem != "" && !(it.Kind == core.KindPull && it.Step != nil && it.Step.Pull != nil):
		return it.Problem, theme.Danger
	case card.Open() && it.PRNow != "":
		return it.PRNow, theme.Batch
	case card.Open() && it.Off && it.TickWhy != "":
		return "Never ticked for you: it " + it.TickWhy + ". Tick it to do it.", theme.TextDim
	case card.Open() && it.Off && it.OffWhy != "":
		return it.OffWhy + " · ticking this ticks it again", theme.TextDim
	}
	return "", theme.TextDim
}

func shipDone(it core.ApprovalItem) string {
	if it.Note != "" {
		return it.Note
	}
	switch {
	case it.Out["commit"] != "":
		return "Committed " + short7(it.Out["commit"])
	case it.Out["pushed"] != "":
		return "Pushed " + short7(it.Out["pushed"])
	case it.Out["pr"] != "":
		return "Opened #" + it.Out["pr"]
	case it.Out["url"] != "":
		return it.Out["url"]
	case it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) == core.MergeReady:
		return "Auto-merge enabled"
	case it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) == core.MergeNow:
		return "Merged"
	}
	return "Done"
}

func short7(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

func (u *UI) shipFileShown(c *shipCtx, it core.ApprovalItem, p string) bool {
	if it.Kind != core.KindCommit || !c.card.Open() || !c.loaded || it.Step == nil || len(it.Step.Files) == 0 && it.Step.Message == "" {
		return false
	}
	return slices.ContainsFunc(c.changes.Files, func(f gitdiff.File) bool { return f.Path == p })
}

func (u *UI) shipFact(gtx layout.Context, c *shipCtx, it core.ApprovalItem, id string, f core.RowFact, inBox bool) layout.Dimensions {
	fr := c.st.fact(id)
	if f.Kind == core.FactSecret && f.Unticked {
		f.Warn = false
	}
	var offers []factOffer
	if c.card.Open() {
		switch f.Offer {
		case core.OfferPullThenPush:
			offers = append(offers, factOffer{&fr.first, id + ":pull-first", "Pull, Then Push", func() {
				u.sink.Push(core.EditApprovalItem{CardID: c.card.ID, ItemID: it.ID, Key: "pull_first", Value: "true"})
			}})
		case core.OfferNotASecret, core.OfferUntickFile:
			if f.Path != "" && it.Kind == core.KindCommit && it.CommitDraft().Ticked(f.Path, false) {
				offers = append(offers, factOffer{&fr.first, id + ":untick", "Untick This File", func() {
					u.sink.Push(core.TickStepFiles{CardID: c.card.ID, ItemID: it.ID, Paths: []string{f.Path}, On: false})
				}})
			}
			if f.Offer == core.OfferNotASecret && f.Key != "" {
				offers = append(offers, factOffer{&fr.second, id + ":not-a-secret", "Not a Secret", func() {
					u.sink.Push(core.NotASecret{WorktreeID: c.wt.ID, Key: f.Key})
				}})
			}
		case core.OfferTakeNewer:
			offers = append(offers, factOffer{&fr.first, id + ":take-newer", "Take Newer", func() {
				u.sink.Push(core.TakeNewerOnDisk{WorktreeID: c.wt.ID, Paths: []string{f.Path}, CardID: c.card.ID, ItemID: it.ID})
			}})
		}
	}
	for _, o := range offers {
		if o.btn.Clicked(gtx) {
			o.do()
		}
	}
	line := func(gtx layout.Context) layout.Dimensions {
		if len(offers) > 0 && gtx.Constraints.Max.X < gtx.Dp(520) {
			return u.shipFactStacked(gtx, id, f, offers)
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if f.Warn {
					ink = theme.Batch
				}
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.info, 14, ink) })
			}),
			hspace(theme.PadSmall + 2),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if f.Warn {
					ink = theme.Text
				}
				l := u.label(theme.FontUI, theme.TextSizeNote, ink, f.Text)
				l.MaxLines = 3
				return u.area(id, l.Layout)(gtx)
			}),
		}
		for _, o := range offers {
			o := o
			children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.buttonWith(gtx, o.btn, o.id, buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, o.text))
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if !f.Warn || inBox {
		return line(gtx)
	}
	box := func(gtx layout.Context) layout.Dimensions {
		return u.boxPadded(gtx, theme.Batch, theme.WarnTint, theme.PadSmall+2, line)
	}
	return box(gtx)
}

type factOffer struct {
	btn      *widget.Clickable
	id, text string
	do       func()
}

func (u *UI) shipFactStacked(gtx layout.Context, id string, f core.RowFact, offers []factOffer) layout.Dimensions {
	ink := theme.TextDim
	if f.Warn {
		ink = theme.Text
	}
	buttons := make([]layout.FlexChild, 0, 2*len(offers))
	for i, o := range offers {
		o := o
		if i > 0 {
			buttons = append(buttons, hspace(theme.PadSmall))
		}
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.buttonWith(gtx, o.btn, o.id, buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, o.text))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, ink, f.Text)
			l.MaxLines = 4
			return u.area(id, l.Layout)(gtx)
		}),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
		}),
	)
}

func (u *UI) shipCommitBody(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions {
	s := it.Step
	if s == nil {
		return layout.Dimensions{}
	}
	var lines []string
	switch mine, theirs := shipWhose(c.card); {
	case mine == 0:
	case c.callee == "" || theirs == 0:
		lines = append(lines, plural(mine, "commit", "commits")+" not pushed")
	case theirs == mine:
		lines = append(lines, plural(mine, "commit", "commits")+" of "+c.callee+"'s, not pushed")
	default:
		lines = append(lines, plural(mine, "commit", "commits")+" not pushed, "+itoa(theirs)+" of them "+c.callee+"'s")
	}
	if c.card.Open() && strings.TrimSpace(c.wt.Changes.Message) != "" {
		lines = append(lines, plural(shipTickedFiles(c), "file", "files")+" to commit: "+firstLineOf(c.wt.Changes.Message))
	}
	rows := make([]layout.FlexChild, 0, len(lines)+1)
	for i, l := range lines {
		l := l
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lb := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, l)
			lb.MaxLines = 1
			return u.area(fmt.Sprintf("ship:commit:line:%d", i), lb.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func shipTarget(card core.ApprovalCard) string {
	if it, ok := shipRow(card, core.RefPush); ok && it.Step != nil {
		return it.Step.Target.String()
	}
	return "the remote"
}

func (u *UI) shipField(gtx layout.Context, id string, ed *widget.Editor, editable, multi bool, maxH unit.Dp) layout.Dimensions {
	return u.shipFieldIn(gtx, id, ed, editable, multi, maxH, areaPane)
}

func (u *UI) shipFieldIn(gtx layout.Context, id string, ed *widget.Editor, editable, multi bool, maxH unit.Dp, area focusArea) layout.Dimensions {
	u.textField(ed, area)
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	fillC := theme.Bg
	if !editable {
		fillC = theme.Surface
	}
	face, size := theme.FontUI, theme.TextSizeNote
	if multi {
		face, size = theme.FontMono, theme.TextSizeMono
	}
	if !multi {
		return u.inputBox(gtx, border, fillC, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			es := material.Editor(u.th.Theme, ed, "")
			es.Font, es.TextSize, es.Color, es.SelectionColor = face, size, theme.Text, theme.TextSelection
			return u.area(id, es.Layout)(gtx)
		})
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(maxH))
	return u.boxPadded(gtx, border, fillC, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(36)
		es := material.Editor(u.th.Theme, ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = face, size, theme.Text, theme.TextSelection
		return u.area(id, es.Layout)(gtx)
	})
}

func (u *UI) shipPushBody(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions {
	s := it.Step
	if s == nil {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, len(s.Overwrites)+8)
	line := func(id, sha, text, after string, ink colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(72)
						return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sha).Layout(gtx)
					}),
					layout.Flexed(1, u.area(id, u.label(theme.FontUI, theme.TextSizeNote, ink, text).Layout)),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, after).Layout),
				)
			})
		})
	}
	sends := shipPushSends(c.card, it)
	if c.card.Open() {
		grant := shipPushGrant(c.callee, c.wt.DisplayName(), it, len(sends))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, grant)
				l.MaxLines = 3
				return u.area("ship:push:grant", l.Layout)(gtx)
			})
		}))
	}
	if len(sends) > 0 {
		children = append(children, layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "It sends "+plural(len(sends), "commit", "commits")+", oldest first").Layout))
		for i, sd := range sends {
			children = append(children, line("ship:push:sends:"+itoa(i), sd.sha, sd.text, sd.after, theme.Text))
		}
	}
	for _, o := range u.state.OtherShipCards(c.card) {
		o := o
		btn := c.st.otherList(o.ID)
		if btn.Clicked(gtx) {
			u.sink.Push(core.OpenShip{WorktreeID: c.wt.ID, CardID: o.ID})
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:push:other:"+string(o.ID), shipOtherListWords(o, s.Target.Branch), btn, "ship:push:show:"+string(o.ID), "Show "+o.CallerName+"'s List")
			})
		}))
	}
	if moved := it.RemoteMoved(); moved != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:push:moved", shipMovedWords(it), &c.st.pushReread, "ship:push:read-again", "Read Again")
			})
		}))
	}
	if facts := shipPushFacts(c, it); facts != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, facts)
				l.MaxLines = 3
				return u.area("ship:push:facts", l.Layout)(gtx)
			})
		}))
	}
	for _, o := range s.Overwrites {
		o := o
		if !s.Force && hasPullStep(c.card) {
			break
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(64)
					return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, o.Short).Layout(gtx)
				}),
				layout.Flexed(1, u.area("ship:overwrites:"+o.Short, u.label(theme.FontUI, theme.TextSizeNote, theme.Text, o.Subject+shipBy(o.Author)).Layout)),
			)
		}))
	}
	if c.card.Open() && slices.Contains(it.Editable, "remote") && c.st.targetOpen {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipTargets(gtx, c, it, r) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) shipTargetButton(gtx layout.Context, c *shipCtx, target string) layout.Dimensions {
	st := c.st
	id := "ship:push:target"
	return u.ringed(gtx, &st.target, buttonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return st.target.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.held(&st.target, id), st.target.Hovered()
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Bg, theme.Hover, theme.Pressed, held, over), buttonRadius(gtx))
					u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, buttonRadius(gtx), 1, theme.BorderLight)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 6, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.area(id+":"+target, u.label(theme.FontMono, theme.TextSizeNote, theme.Text, target).Layout)),
							hspace(4),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, u.icons.dropdown, theme.IconChevron, theme.TextDim)
							}),
						)
					})
				},
			)
		}))
	})
}

func (u *UI) shipTargets(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions {
	st := c.st
	cur := core.PushTarget{Remote: it.Param("remote"), Branch: it.Param("branch")}
	var choices []core.PushChoice
	if it.Step != nil {
		choices = it.Step.Targets
	}
	for len(st.targets) < len(choices) {
		st.targets = append(st.targets, widget.Clickable{})
	}
	pick := func(t core.PushTarget) {
		if t.Remote != cur.Remote {
			u.sink.Push(core.EditApprovalItem{CardID: c.card.ID, ItemID: it.ID, Key: "remote", Value: t.Remote})
		}
		if t.Branch != cur.Branch {
			u.sink.Push(core.EditApprovalItem{CardID: c.card.ID, ItemID: it.ID, Key: "branch", Value: t.Branch})
		}
		u.sink.Push(core.ReadCardAgain{CardID: c.card.ID})
		st.targetOpen, st.otherTarget = false, false
	}
	rows := make([]layout.FlexChild, 0, len(choices)+3)
	for i, ch := range choices {
		i, ch := i, ch
		if st.targets[i].Clicked(gtx) && ch.Off == "" && ch.Target() != cur {
			pick(ch.Target())
		}
		label := ch.Target().String()
		if ch.Tag != "" {
			label += " · " + ch.Tag
		}
		note := ch.Words
		if ch.Off != "" {
			note = "Off: " + ch.Off
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipRadio(gtx, &st.targets[i], "ship:push:target:"+ch.Remote+"/"+ch.Branch, label, note, ch.Target() == cur && !st.otherTarget, ch.Off == "", ch.Warn)
		}))
	}
	if st.otherBtn.Clicked(gtx) {
		st.otherTarget = true
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.shipRadio(gtx, &st.otherBtn, "ship:push:target:other", "Another branch…", "Type a remote and a branch name.", st.otherTarget, true, false)
	}))
	if st.otherTarget {
		for _, f := range []paramField{{"remote", "Remote", false}, {"branch", "Branch", false}} {
			f := f
			ed, editable := u.fieldOf(c.card, it, r, f.key, false)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Left: 26}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.paramRowIn(gtx, "ship:push:"+f.key, f, ed, editable, areaPane)
				})
			}))
		}
		if st.readTarget.Clicked(gtx) {
			u.sink.Push(core.ReadCardAgain{CardID: c.card.ID})
			st.targetOpen, st.otherTarget = false, false
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Left: 26}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &st.readTarget, "ship:push:use-target", "Push There", false)
			})
		}))
	}
	return u.boxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func shipBy(author string) string {
	if author == "" {
		return ""
	}
	return " · " + author
}

func (u *UI) shipMethod(gtx layout.Context, c *shipCtx, it core.ApprovalItem) layout.Dimensions {
	method := cmp.Or(it.Param("method"), "SQUASH")
	allowed := []string{method}
	if it.Step != nil && it.Step.Merge != nil && len(it.Step.Merge.Methods) > 0 {
		allowed = it.Step.Merge.Methods
	}
	return u.methodDrop(gtx, "ship:merge-method", method, allowed, c.card.Open() && !it.Off, &c.st.methodBtn, &c.st.methodMenu, func(m string) {
		u.sink.Push(core.EditApprovalItem{CardID: c.card.ID, ItemID: it.ID, Key: "method", Value: m})
	})
}

func (u *UI) methodDrop(gtx layout.Context, id, method string, allowed []string, open bool, btn *widget.Clickable, m *menu, pick func(string)) layout.Dimensions {
	words := methodLabel(method)
	if !open || len(allowed) == 0 || len(allowed) < 2 && allowed[0] == method {
		return u.area(id+":fact", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)(gtx)
	}
	return m.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.dropButton(gtx, btn, id, nil, words, m.area.Active())
	}, func() []menuItem {
		var items []menuItem
		for _, x := range []string{"MERGE", "SQUASH", "REBASE"} {
			if !slices.Contains(allowed, x) {
				continue
			}
			x := x
			items = append(items, menuItem{id: id + ":" + x, label: methodLabel(x), ticked: x == method, action: func() { pick(x) }})
		}
		return items
	})
}

func shipMergeNote(f core.MergeFacts, o core.MergeOption) string {
	if o.Off != "" {
		return "Off: " + o.Off
	}
	wants := strings.Join(f.Required, " and ")
	switch o.When {
	case core.MergeReady:
		if wants != "" {
			return "GitHub merges it once " + wants + " pass. A later push turns it off."
		}
		return "GitHub merges it once it is ready. A later push turns it off."
	case core.MergeNow:
		if o.Warn {
			return "Skips " + wants + ". GitHub records it as a bypass."
		}
		return "Nothing in the base's rules waits for it."
	}
	return ""
}

func (u *UI) shipRadio(gtx layout.Context, c *widget.Clickable, id, label, note string, on, enabled, warn bool) layout.Dimensions {
	noteInk := theme.TextDim
	if warn {
		noteInk = theme.Batch
	}
	return u.shipRadioWith(gtx, c, id, label, note, on, enabled, noteInk)
}

func (u *UI) shipRadioWith(gtx layout.Context, c *widget.Clickable, id, label, note string, on, enabled bool, noteInk color.NRGBA) layout.Dimensions {
	labelInk := theme.Text
	if !enabled && !on {
		labelInk = theme.TextFaint
		noteInk = theme.TextDim
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if held, over := u.held(c, id), c.Hovered(); enabled && (held || over) {
					fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), gtx.Dp(theme.Radius))
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.radioDot(gtx, on) })
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, labelInk, label).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if note == "" {
										return layout.Dimensions{}
									}
									l := u.label(theme.FontUI, theme.TextSizeSmall, noteInk, note)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
							)
						}),
					)
				})
			},
		)
	}
	if !enabled {
		return u.area(id+":disabled", body)(gtx)
	}
	return c.Layout(gtx, u.area(id, body))
}

func shipStepObject(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindCommit:
		return "the commit"
	case core.KindPush:
		return "the push"
	case core.KindOpenPR:
		return "the pull request"
	case core.KindMergeOn:
		return "the merge"
	case core.KindShipReply:
		return "the replies"
	}
	return "this step"
}

type shipPushSend struct {
	sha, text, after string
}

func shipPushSends(card core.ApprovalCard, push core.ApprovalItem) []shipPushSend {
	var out []shipPushSend
	num := map[string]int{}
	for _, st := range shipListSteps(card) {
		num[st.key] = st.n
	}
	commits := slices.Collect(shipUnpushed(card))
	slices.Reverse(commits)
	for _, c := range commits {
		after := core.StepMark(num[c.OID]) + " " + shipWhoseWords(calleeOf(card), c)
		if !c.Approved.IsZero() {
			after = "✓ approved " + c.Approved.Local().Format("15:04")
		}
		out = append(out, shipPushSend{sha: c.Short, text: c.Subject, after: after})
	}
	for _, it := range card.Items {
		if it.ID == push.ID {
			break
		}
		if it.Kind != core.KindCommit || it.Off {
			continue
		}
		sha, after := "new", core.StepMark(num[string(it.ID)])+" commits when it runs"
		if c := it.Out["commit"]; c != "" {
			sha, after = short7(c), "made by "+core.StepMark(num[string(it.ID)])
		}
		out = append(out, shipPushSend{sha: sha, text: firstLineOf(it.CommitMessage()), after: after})
	}
	return out
}

func shipPushGrant(callee, wt string, it core.ApprovalItem, sends int) string {
	s := it.Step
	who := cmp.Or(callee, "the agent") + " in " + wt
	where := s.Target.Branch + " on " + cmp.Or(s.HeadRepo, s.Target.Remote)
	if s.HeadRepo != "" {
		where += " (" + s.Target.Remote + ")"
	}
	what := "push " + plural(sends, "commit", "commits") + " to " + where
	if sends == 0 {
		what = "push the branch to " + where
	}
	not := "it can't force-push, and a later push asks again"
	if s.Force {
		what = "overwrite " + plural(len(s.Overwrites), "commit", "commits") + " on " + where
		not = "a later push asks again"
	}
	return "Approve lets " + who + " " + what + ", once, as this list runs · " + not
}

func shipOtherListWords(o core.ApprovalCard, branch string) string {
	who := o.CallerName
	if who == "" {
		who = "Another agent"
	}
	return who + "'s list pushes " + branch + " too · each push is checked again as it runs"
}

func shipMovedWords(it core.ApprovalItem) string {
	w := it.RemoteMoved() + " since the proposal"
	if it.Param("pull_first") == "true" || it.Step.Force {
		return w
	}
	return w + " · git refuses a push that lacks them, and the list stops here unless it pulls first"
}

func shipPushFacts(c *shipCtx, it core.ApprovalItem) string {
	s := it.Step
	var parts []string
	switch {
	case s.RemoteHead != "":
		parts = append(parts, s.Target.String()+" is at "+short7(s.RemoteHead))
	case s.Target.Remote != "":
		parts = append(parts, s.Target.Branch+" is new on "+s.Target.Remote)
	}
	if !c.card.Checked.IsZero() && c.card.Open() {
		parts = append(parts, "Facts read "+ago(c.now, c.card.Checked))
	}
	num := shipStepNumbers(c.card)
	var before []string
	for _, o := range c.card.Items {
		if o.ID == it.ID {
			break
		}
		if o.Kind == core.KindCommit && !o.Off && o.Result != core.ResultDone {
			before = append(before, core.StepMark(num(o)))
		}
	}
	if len(before) > 0 {
		parts = append(parts, "If "+strings.Join(before, " or ")+" fails, the push does not run")
	}
	return strings.Join(parts, " · ")
}
