package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) shipStep(gtx layout.Context, c *ShipCtx, n int, it core.ApprovalItem) layout.Dimensions {
	head, rest := u.shipStepParts(gtx, c, it)
	children := append([]layout.FlexChild{layout.Rigid(head)}, rest...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if n == 1 {
				return layout.Dimensions{}
			}
			return kit.Hline(theme.BorderLight)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.StepNumber(gtx, n, theme.TextDim)
					}),
					kit.Hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
					}),
				)
			})
		}),
	)
}

func (u *ShipView) shipStepParts(gtx layout.Context, c *ShipCtx, it core.ApprovalItem) (layout.Widget, []layout.FlexChild) {
	r := u.RowOf(c.Card, it, true)
	id := "ship:step:" + it.RefOf()
	u.RowInput(gtx, c.Card, it, r)
	head := func(gtx layout.Context) layout.Dimensions { return u.shipStepHead(gtx, c, it, r, id) }
	var children []layout.FlexChild
	if line, ink := shipStepLine(c.Card, it); line != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, line)
				l.MaxLines = 3
				return u.Area(id+":line", l.Layout)(gtx)
			})
		}))
	}
	for i, f := range it.Facts {
		i, f := i, f
		if f.Kind == core.FactHeldBack || f.Kind == core.FactSecret && u.shipFileShown(c, it, f.Path) || f.Kind == core.FactBypass && it.Kind == core.KindMergeOn {
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			in := layout.Inset{Top: 6}
			if f.SecretWaits() {
				in.Bottom = shipNoticeGap - in.Top
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipFact(gtx, c, it, fmt.Sprintf("ship:fact:%s:%d", it.RefOf(), i), f, false)
			})
		}))
	}
	body := u.shipPostBody(c, it, r, id)
	if body == nil {
		body = u.ShipKindBody(c, it, r)
	}
	if body == nil {
		body = u.RowSections(c.Card, it, r, id, true)
	}
	if body != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, body)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.StepNotes(gtx, c, it, r, id)
	}))
	return head, children
}

func postStep(k core.ApprovalKind) bool {
	switch k {
	case core.KindReply, core.KindComment, core.KindReview, core.KindShipReply:
		return true
	}
	return false
}

func (u *ShipView) shipPostBody(c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Widget {
	if it.Kind != core.KindReply && it.Kind != core.KindComment && it.Kind != core.KindReview {
		return nil
	}
	r.View = uiview.RowView{Card: c.Card, It: it, R: r, Id: id, Wide: true}
	x := &r.View
	return func(gtx layout.Context) layout.Dimensions {
		var parts []layout.FlexChild
		if it.Kind == core.KindReview {
			verdict := kit.CmpOr(core.ReviewEventWords(it.Param(core.ReviewParamEvent)), "Comment")
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Verdict").Layout),
					kit.Hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if !c.Card.Open() || it.Off || !slices.Contains(it.Editable, core.ReviewParamEvent) {
							return u.Area(id+":value", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, verdict).Layout)(gtx)
						}
						return u.reviewVerdictValue(gtx, c.Card, it, r, id, verdict)
					}),
				)
			}), kit.Vspace(6))
			parts = append(parts, u.reviewBelow(c.Card, it, r, id, x)...)
		} else {
			ctx := core.PostContextOf(it.Param)
			if ctx.Answers == "" && it.Param(core.CommentParamQuote) != "" {
				ctx.Answers, ctx.AnswersAuthor = it.Param(core.CommentParamQuote), it.Param(core.CommentParamQuoteAuthor)
			}
			if sub := postSub(ctx); sub != "" {
				parts = append(parts, layout.Rigid(u.Area(id+":sub", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sub).Layout)))
			}
			parts = append(parts, u.postBelow(c.Card, it, r, id, x, ctx)...)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	}
}

func (u *ShipView) shipStepHead(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Dimensions {
	w := u.shipStepWords(c, it)
	title, detail, target := w.title, w.detail, w.target
	ink := theme.Text
	if it.Off && c.Card.Open() {
		ink = theme.TextDim
	}
	if it.Step != nil && it.Step.Force {
		ink = theme.Batch
	}
	children := make([]layout.FlexChild, 0, 12)
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.Card.Open() && it.Kind == core.KindMergeOn {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipTick(gtx, c, it, r, id) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			words := u.Area(id+":title", u.Label(theme.FontUIBold, theme.TextSize, ink, title).Layout)
			if shipTicks(c, it) && it.Cannot == "" {
				words = kit.TickPress(&r.Tick, words)
			}
			return words(gtx)
		}),
	)
	if w.pre != "" {
		children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.pre).Layout))
	}
	switch {
	case it.Kind == core.KindPush && c.Card.Open() && slices.Contains(it.Editable, "remote") && !it.Off:
		children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipTargetButton(gtx, c, target)
		}))
	case target != "":
		children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(u.Area(id+":target", u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, target).Layout)))
	}
	if detail != "" {
		children = append(children, kit.Hspace(theme.Pad), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, detail)
			return u.Area(id+":detail", l.Layout)(gtx)
		}))
	} else {
		children = append(children, layout.Flexed(1, layout.Spacer{}.Layout))
	}
	if tag, warn := shipTagOn(it, u.WordsOf(c.Wt.ID).Site); tag != "" {
		tagInk := theme.TextDim
		if warn {
			tagInk = theme.Batch
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.CardTag(gtx, tag, tagInk) }))
	}
	if c.Card.Open() && it.Kind.Ships() && !core.IsShipCaller(c.Card.Caller) && !postStep(it.Kind) {
		children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.NoteHere(c.Card, it.RefOf()) {
				return layout.Dimensions{}
			}
			return u.LinkSized(gtx, &r.Suggest, id+":suggest", "Suggest a Change…", theme.TextSizeNote)
		}))
	}
	h := c.St.headHover(it.RefOf())
	if h.Inside {
		c.St.HoverStep = it.RefOf()
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if it.Kind == core.KindPush {
		head = u.Area(uiview.StepSecID(it.RefOf(), "target"), head)
	}
	return h.Layout(gtx, head)
}

func (u *ShipView) shipTick(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Dimensions {
	size := unit.Dp(16)
	switch it.Result {
	case core.ResultRunning:
		return layout.Inset{Left: 2, Right: 2}.Layout(gtx, u.Loader(theme.Accent, uiview.LoaderSmall))
	case core.ResultDone:
		return u.Area(id+":done", func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().CheckOK, size, theme.PROpen)
		})(gtx)
	case core.ResultFailed:
		return u.Area(id+":failed", func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().CheckFail, size, theme.Danger)
		})(gtx)
	case core.ResultNotRun, core.ResultCancelled:
		return u.Area(id+":not-run", func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().Hide, size, theme.TextDim)
		})(gtx)
	case core.ResultInterrupted:
		return kit.SmallIconColour(gtx, u.Icons().Info, size, theme.Batch)
	case core.ResultRejected:
		if !c.Card.Open() {
			return kit.SmallIconColour(gtx, u.Icons().Close, size, theme.TextFaint)
		}
	}
	if !shipTicks(c, it) {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
	}
	if it.Cannot != "" {
		return u.CheckboxGreyed(id+":tick", false, "")(gtx)
	}
	tick := u.TickBox(&r.Tick, id+":tick", !it.Off, kit.WordsElsewhere())
	tick.Room = size
	return tick.Layout(gtx)
}

func shipTicks(c *ShipCtx, it core.ApprovalItem) bool {
	switch it.Result {
	case core.ResultRunning, core.ResultDone, core.ResultFailed, core.ResultNotRun, core.ResultCancelled, core.ResultInterrupted:
		return false
	}
	return c.Card.Open() && it.Kind != core.KindMergeOn
}

type stepWords struct{ title, pre, target, detail string }

func (u *ShipView) shipStepWords(c *ShipCtx, it core.ApprovalItem) stepWords {
	s := it.Step
	if s == nil {
		return stepWords{title: it.Title, detail: it.Detail}
	}
	if it.Cannot != "" {
		return stepWords{title: it.Title}
	}
	switch it.Kind {
	case core.KindNewBranch:
		return stepWords{title: "New Branch", target: it.Param(core.ParamNewBranch), detail: it.Detail}
	case core.KindCommit:
		files := 0
		mine, theirs := shipWhose(c.Card)
		if len(s.Commits) == 0 {
			mine = 0
		}
		if c.Card.Open() && c.Wt.Changes.From == c.Card.ID {
			files = shipTickedFiles(c)
		} else {
			files = len(s.Files)
		}
		var parts []string
		switch {
		case mine == 0:
		case c.Callee == "" || theirs == 0:
			parts = append(parts, kit.Plural(mine, "commit", "commits")+" not pushed yet")
		case theirs == mine:
			parts = append(parts, kit.Plural(mine, "commit", "commits")+" by "+c.Callee)
		default:
			parts = append(parts, kit.Plural(mine, "commit", "commits")+" not pushed yet, "+uiview.Itoa(theirs)+" by "+c.Callee)
		}
		if files > 0 {
			parts = append(parts, kit.Plural(files, "file", "files")+" to commit")
		}
		return stepWords{title: "Commit", detail: strings.Join(parts, ", ")}
	case core.KindPush:
		target := s.Target.String()
		if s.Force {
			return stepWords{title: "Push, overwriting", target: target}
		}
		title := "Push"
		if n := shipPushCount(c.Card); n > 0 {
			title = "Push " + kit.Plural(n, "commit", "commits")
		}
		return stepWords{title: title, pre: "→", target: target, detail: it.Detail}
	case core.KindOpenPR:
		w := stepWords{title: "Open a " + u.WordsOf(c.Wt.ID).PR, pre: "into", target: cmp.Or(it.Param("base"), s.Base)}
		if s.HeadRepo != "" {
			w.detail = "from " + s.HeadRepo + ":" + s.Target.Branch
		}
		return w
	case core.KindMergeOn:
		return stepWords{title: "Merge"}
	case core.KindShipReply:
		return stepWords{title: "Reply", detail: shipReplyDetailIn(it, u.WordsOf(c.Wt.ID))}
	}
	return stepWords{title: it.Title, detail: it.Detail}
}

func shipReplyDetailIn(it core.ApprovalItem, words forge.Words) string {
	lines := it.ShipReplies()
	w := kit.Plural(len(lines), "reply", "replies")
	if n := it.ShipReplyNumber(); n > 0 {
		w = fmt.Sprintf("%s on %s", kit.Plural(len(lines), "reply", "replies"), words.Ref(n))
	}
	w += ", posted as you after the push"
	if slices.ContainsFunc(lines, func(r core.ShipReply) bool { return r.HasShaHolder() }) {
		w += " · " + core.ShaHolder + " becomes the pushed commit"
	}
	return w
}

func shipTickedFiles(c *ShipCtx) int {
	if !c.loaded {
		if it, ok := shipRow(c.Card, core.RefCommit); ok && it.Step != nil {
			return len(it.Step.Files)
		}
		return 0
	}
	ch := c.Wt.Changes
	k := shipTickKey{files: len(c.changes.Files), filesAt: SliceAt(c.changes.Files), pinned: len(ch.Pinned), pinnedAt: SliceAt(ch.Pinned),
		unticked: len(ch.Unticked), untickedAt: SliceAt(ch.Unticked), leftOut: len(ch.LeftOut), included: len(ch.Included)}
	if c.St.ticked.ok && c.St.ticked.key == k {
		return c.St.ticked.n
	}
	n := 0
	for _, f := range c.changes.Files {
		if review.Ticked(ch, f) {
			n++
		}
	}
	c.St.ticked.key, c.St.ticked.n, c.St.ticked.ok = k, n, true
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

func shipTagOn(it core.ApprovalItem, site string) (string, bool) {
	switch it.Kind {
	case core.KindPush:
		if it.Step != nil && it.Step.Force {
			return "rewrites the remote", true
		}
		return "leaves the Mac", false
	case core.KindOpenPR, core.KindShipReply, core.KindRequestReview:
		return "posts to " + kit.CmpOr(site, "GitHub"), false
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
		return uiview.ShipDone(it), theme.TextDim
	case card.Open() && !it.Off && it.Problem != "" && !(it.Kind == core.KindPull && it.Step != nil && it.Step.Pull != nil):
		return it.Problem, theme.Danger
	case card.Open() && it.PRNow != "":
		return it.PRNow, theme.Batch
	case card.Open() && it.OffReason() != "" && it.CannotShort != "":
		return uiview.UpperFirst(it.CannotShort) + ".", theme.TextDim
	case card.Open() && it.Off && it.TickWhy != "":
		return "Never ticked for you: it " + it.TickWhy + ". Tick it to do it.", theme.TextDim
	case card.Open() && it.Off && it.OffWhy != "":
		return it.OffLine(), theme.TextDim
	}
	return "", theme.TextDim
}

func (u *ShipView) shipFileShown(c *ShipCtx, it core.ApprovalItem, p string) bool {
	if it.Kind != core.KindCommit || !c.Card.Open() || !c.loaded || it.Step == nil || len(it.Step.Files) == 0 && it.Step.Message == "" {
		return false
	}
	return slices.ContainsFunc(c.changes.Files, func(f gitdiff.File) bool { return f.Path == p })
}

func (u *ShipView) shipFact(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, id string, f core.RowFact, inBox bool) layout.Dimensions {
	fr := c.St.fact(id)
	if f.Kind == core.FactSecret && f.Unticked {
		f.Warn = false
	}
	var offers []factOffer
	if c.Card.Open() {
		switch f.Offer {
		case core.OfferPullThenPush:
			offers = append(offers, factOffer{&fr.first, id + ":pull-first", "Pull, Then Push", func() {
				u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Key: "pull_first", Value: "true"})
			}})
		case core.OfferNotASecret, core.OfferUntickFile:
			if f.Path != "" && it.Kind == core.KindCommit && it.CommitDraft().Ticked(f.Path, false) {
				offers = append(offers, factOffer{&fr.first, id + ":untick", "Untick This File", func() {
					u.Sink().Push(core.TickStepFiles{CardID: c.Card.ID, ItemID: it.ID, Paths: []string{f.Path}, On: false})
				}})
			}
			if f.Offer == core.OfferNotASecret && f.Key != "" {
				offers = append(offers, factOffer{&fr.second, id + ":not-a-secret", "Not a Secret", func() {
					u.Sink().Push(core.NotASecret{WorktreeID: c.Wt.ID, Key: f.Key})
				}})
			}
		case core.OfferSetIdentity:
			return u.shipIdentity(gtx, c, fr, id, f)
		case core.OfferTakeNewer:
			offers = append(offers, factOffer{&fr.first, id + ":take-newer", "Take Newer", func() {
				u.Sink().Push(core.TakeNewerOnDisk{WorktreeID: c.Wt.ID, Paths: []string{f.Path}, CardID: c.Card.ID, ItemID: it.ID})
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
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, u.Icons().Info, 14, ink) })
			}),
			kit.Hspace(theme.PadSmall + 2),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if f.Warn {
					ink = theme.Text
				}
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, f.Text)
				l.MaxLines = 3
				return u.Area(id, l.Layout)(gtx)
			}),
		}
		for _, o := range offers {
			o := o
			children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, o.btn, o.id, kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, o.text))
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if !f.Warn || inBox {
		return line(gtx)
	}
	if f.Kind == core.FactSecret && len(offers) > 0 {
		return u.NoticeView(gtx, secretNotice(id, f, func(gtx layout.Context) layout.Dimensions {
			buttons := make([]layout.Widget, len(offers))
			for i, o := range offers {
				buttons[i] = func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, o.btn, o.id, o.text, false) }
			}
			return uiview.FlowRowMiddle(gtx, 8, 6, buttons...)
		}))
	}
	box := func(gtx layout.Context) layout.Dimensions {
		return u.BoxPadded(gtx, theme.Batch, theme.WarnTint, theme.PadSmall+2, line)
	}
	return box(gtx)
}

func secretNotice(id string, f core.RowFact, actions layout.Widget) kit.Notice {
	where := f.Path
	if f.Line > 0 {
		where += fmt.Sprintf(", line %d,", f.Line)
	}
	what, _, _ := strings.Cut(f.Text+" ", ": ")
	what = strings.TrimSpace(what)
	return kit.Notice{ID: id, Kind: kit.NoticeBad, Title: where + " " + kit.LowerFirst(what), Text: "Anyone who can read the repository would have it.", Actions: actions}
}

type factOffer struct {
	btn      *widget.Clickable
	id, text string
	do       func()
}

func (u *ShipView) shipFactStacked(gtx layout.Context, id string, f core.RowFact, offers []factOffer) layout.Dimensions {
	ink := theme.TextDim
	if f.Warn {
		ink = theme.Text
	}
	buttons := make([]layout.FlexChild, 0, 2*len(offers))
	for i, o := range offers {
		o := o
		if i > 0 {
			buttons = append(buttons, kit.Hspace(theme.PadSmall))
		}
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonWith(gtx, o.btn, o.id, kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, o.text))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, f.Text)
			l.MaxLines = 4
			return u.Area(id, l.Layout)(gtx)
		}),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
		}),
	)
}

func (u *ShipView) ShipCommitBody(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions {
	s := it.Step
	if s == nil {
		return layout.Dimensions{}
	}
	var lines []string
	switch mine, theirs := shipWhose(c.Card); {
	case mine == 0:
	case c.Callee == "" || theirs == 0:
		lines = append(lines, kit.Plural(mine, "commit", "commits")+" not pushed")
	case theirs == mine:
		lines = append(lines, kit.Plural(mine, "commit", "commits")+" of "+c.Callee+"'s, not pushed")
	default:
		lines = append(lines, kit.Plural(mine, "commit", "commits")+" not pushed, "+uiview.Itoa(theirs)+" of them "+c.Callee+"'s")
	}
	if c.Card.Open() && strings.TrimSpace(c.Wt.Changes.Message) != "" {
		lines = append(lines, kit.Plural(shipTickedFiles(c), "file", "files")+" to commit: "+uiview.FirstLineOf(c.Wt.Changes.Message))
	}
	rows := make([]layout.FlexChild, 0, len(lines)+1)
	for i, l := range lines {
		l := l
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lb := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, l)
			lb.MaxLines = 1
			return u.Area(fmt.Sprintf("ship:commit:line:%d", i), lb.Layout)(gtx)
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

func (u *ShipView) messageField(gtx layout.Context, id string, ed *widget.Editor, editable bool, maxH unit.Dp) layout.Dimensions {
	return u.shipFieldIn(gtx, id, ed, editable, kit.FieldWords, maxH, uiview.AreaPane)
}

func (u *ShipView) shipFieldIn(gtx layout.Context, id string, ed *widget.Editor, editable bool, holds kit.FieldText, maxH unit.Dp, area uiview.FocusArea) layout.Dimensions {
	u.TextField(ed, area)
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	fillC := kit.WellFill(gtx)
	if !editable {
		fillC = theme.Surface
	}
	size := theme.TextSize
	if holds == kit.FieldCode {
		size = theme.TextSizeMono
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(maxH))
	return u.BoxPadded(gtx, border, fillC, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(36)
		es := material.Editor(u.Th.Theme, ed, "")
		es.TextSize, es.Color, es.SelectionColor = size, theme.Text, theme.TextSelection
		return u.Area(id, u.FieldEditor(es, holds))(gtx)
	})
}

func (u *ShipView) ShipPushBody(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions {
	s := it.Step
	if s == nil {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, len(s.Overwrites)+8)
	line := func(id, sha, text, after string, approved bool, ink kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(72)
						return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sha).Layout(gtx)
					}),
					layout.Flexed(1, u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, ink, text).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						words := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, after).Layout
						if !approved {
							return words(gtx)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.StepMarkOn(theme.TextSizeSmall, kit.StepDone)), kit.Hspace(theme.PadSmall), layout.Rigid(words))
					}),
				)
			})
		})
	}
	sends := shipPushSends(c.Card, it)
	if c.Card.Open() {
		grant := shipPushGrant(c.Callee, c.Wt.DisplayName(), it, len(sends))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, grant)
				l.MaxLines = 3
				return u.Area("ship:push:grant", l.Layout)(gtx)
			})
		}))
	}
	if len(sends) > 0 {
		children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "It sends "+kit.Plural(len(sends), "commit", "commits")+", oldest first").Layout))
		for i, sd := range sends {
			children = append(children, line("ship:push:sends:"+uiview.Itoa(i), sd.sha, sd.text, sd.after, sd.approved, theme.Text))
		}
	}
	for _, o := range u.State().OtherShipCards(c.Card) {
		o := o
		btn := c.St.otherList(o.ID)
		if btn.Clicked(gtx) {
			u.Sink().Push(core.OpenShip{WorktreeID: c.Wt.ID, CardID: o.ID})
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
				return u.shipAmber(gtx, "ship:push:moved", shipMovedWords(it), &c.St.pushReread, "ship:push:read-again", "Read Again")
			})
		}))
	}
	if facts := shipPushFacts(c, it); facts != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, facts)
				l.MaxLines = 3
				return u.Area("ship:push:facts", l.Layout)(gtx)
			})
		}))
	}
	for _, o := range s.Overwrites {
		o := o
		if !s.Force && hasPullStep(c.Card) {
			break
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(64)
					return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, o.Short).Layout(gtx)
				}),
				layout.Flexed(1, u.Area("ship:overwrites:"+o.Short, u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, o.Subject+shipBy(o.Author)).Layout)),
			)
		}))
	}
	if c.Card.Open() && slices.Contains(it.Editable, "remote") && c.St.targetOpen {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipTargets(gtx, c, it, r) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) shipTargetButton(gtx layout.Context, c *ShipCtx, target string) layout.Dimensions {
	st := c.St
	id := "ship:push:target"
	return u.Ringed(gtx, &st.target, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return st.target.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.Held(&st.target, id), st.target.Hovered()
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.PlainFace(gtx, gtx.Constraints.Min, over, held)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 6, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Area(id+":"+target, u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, target).Layout)),
							kit.Hspace(4),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconChevron, theme.TextDim)
							}),
						)
					})
				},
			)
		}))
	})
}

func (u *ShipView) shipTargets(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions {
	st := c.St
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
			u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Key: "remote", Value: t.Remote})
		}
		if t.Branch != cur.Branch {
			u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Key: "branch", Value: t.Branch})
		}
		u.Sink().Push(core.ReadCardAgain{CardID: c.Card.ID})
		st.targetOpen, st.otherTarget = false, false
	}
	rows := make([]layout.FlexChild, 0, len(choices)+3)
	chosen := len(choices)
	if !st.otherTarget {
		chosen = -1
		for i, ch := range choices {
			if ch.Target() == cur {
				chosen = i
			}
		}
	}
	st.targetRadios = st.targetRadios[:0]
	for i := range choices {
		st.targetRadios = append(st.targetRadios, &st.targets[i])
	}
	st.targetRadios = append(st.targetRadios, &st.otherBtn)
	u.Choices(gtx, st.targetRadios, chosen, kit.ArrowChooses)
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
		for _, f := range []uiview.ParamField{{Key: "remote", Label: "Remote", Multi: false}, {Key: "branch", Label: "Branch", Multi: false}} {
			f := f
			ed, editable := u.FieldOf(c.Card, it, r, f.Key, false)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Left: 26}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.paramRowIn(gtx, "ship:push:"+f.Key, f, ed, editable, uiview.AreaPane)
				})
			}))
		}
		if st.readTarget.Clicked(gtx) {
			u.Sink().Push(core.ReadCardAgain{CardID: c.Card.ID})
			st.targetOpen, st.otherTarget = false, false
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Left: 26}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &st.readTarget, "ship:push:use-target", "Push There", false)
			})
		}))
	}
	return u.BoxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func shipBy(author string) string {
	if author == "" {
		return ""
	}
	return " · " + author
}

func (u *ShipView) shipMethod(gtx layout.Context, c *ShipCtx, it core.ApprovalItem) layout.Dimensions {
	method := cmp.Or(it.Param("method"), "SQUASH")
	allowed := []string{method}
	if it.Step != nil && it.Step.Merge != nil && len(it.Step.Merge.Methods) > 0 {
		allowed = it.Step.Merge.Methods
	}
	return u.methodDrop(gtx, "ship:merge-method", method, allowed, c.Card.Open() && !it.Off, &c.St.methodBtn, &c.St.methodMenu, func(m string) {
		u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Key: "method", Value: m})
	})
}

func (u *ShipView) methodDrop(gtx layout.Context, id, method string, allowed []string, open bool, btn *widget.Clickable, m *menus.Menu, pick func(string)) layout.Dimensions {
	words := methodLabel(method)
	if !open || len(allowed) == 0 || len(allowed) < 2 && allowed[0] == method {
		return u.Area(id+":fact", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)(gtx)
	}
	return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.DropButton(gtx, btn, id, nil, words, m.Area.Active())
	}, func() []menus.MenuItem {
		var items []menus.MenuItem
		for _, x := range []string{"MERGE", "SQUASH", "REBASE"} {
			if !slices.Contains(allowed, x) {
				continue
			}
			x := x
			items = append(items, menus.MenuItem{Id: id + ":" + x, Label: methodLabel(x), Radio: true, Ticked: x == method, Action: func() { pick(x) }})
		}
		return items
	})
}

func shipMergeNote(f core.MergeFacts, o core.MergeOption, site string) string {
	if o.Off != "" {
		return "Off: " + o.Off
	}
	wants := strings.Join(f.Required, " and ")
	switch o.When {
	case core.MergeReady:
		if wants != "" {
			return site + " merges it once " + wants + " pass. A later push turns it off."
		}
		return site + " merges it once it is ready. A later push turns it off."
	case core.MergeNow:
		if o.Warn {
			return "Skips " + wants + ". " + site + " records it as a bypass."
		}
		return "Nothing in the base's rules waits for it."
	}
	return ""
}

func (u *ShipView) shipRadio(gtx layout.Context, c *widget.Clickable, id, label, note string, on, enabled, warn bool) layout.Dimensions {
	noteInk := theme.TextDim
	if warn {
		noteInk = theme.Batch
	}
	return u.shipRadioWith(gtx, c, id, label, note, on, enabled, noteInk)
}

func (u *ShipView) shipRadioWith(gtx layout.Context, c *widget.Clickable, id, label, note string, on, enabled bool, noteInk color.NRGBA) layout.Dimensions {
	labelInk := theme.Text
	if !enabled && !on {
		labelInk = theme.TextFaint
		noteInk = theme.TextDim
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if held, over := u.Held(c, id), c.Hovered(); enabled && (held || over) {
					kit.RowFace(gtx, gtx.Constraints.Min, kit.StateFill(theme.Hover, theme.Hover, theme.Pressed, held, over))
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.RadioFace(gtx, on, !enabled)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, labelInk, label).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if note == "" {
										return layout.Dimensions{}
									}
									l := u.Label(theme.FontUI, theme.TextSizeSmall, noteInk, note)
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
		return u.Area(id+":disabled", body)(gtx)
	}
	return u.Ringed(gtx, c, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, u.Area(id, body))
	})
}

func shipStepObject(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindNewBranch:
		return "the new branch"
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

func (u *ShipView) ShipNewBranchBody(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions {
	id := "ship:step:" + it.RefOf()
	ed, editable := u.FieldOf(c.Card, it, r, core.ParamNewBranch, false)
	if escaped(gtx, ed) {
		u.SetLeaveField(true)
	}
	return u.Area(uiview.StepSecID(it.RefOf(), "name"), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(480))
				return u.paramRowIn(gtx, id+":name", uiview.ParamField{Key: core.ParamNewBranch, Label: "Name"}, ed, editable && !it.Off, uiview.AreaPane)
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				words := "The commits go to this branch. " + it.Step.From + " stays where it is."
				switch detached := it.Step.From == core.DetachedHead; {
				case detached && it.Off:
					words = "Unticked: the commits go to no branch."
				case detached:
					words = "The commits go to this branch. " + core.NoBranchWhy
				case it.Off:
					words = "Unticked: the commits go to " + it.Step.From + "."
				}
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
				l.MaxLines = 3
				return u.Area(id+":stays", l.Layout)(gtx)
			}),
		)
	})(gtx)
}

type shipPushSend struct {
	sha, text, after string
	approved         bool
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
			after = "approved " + c.Approved.Local().Format("15:04")
		}
		out = append(out, shipPushSend{sha: c.Short, text: c.Subject, after: after, approved: !c.Approved.IsZero()})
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
			sha, after = uiview.Short7(c), "made by "+core.StepMark(num[string(it.ID)])
		}
		out = append(out, shipPushSend{sha: sha, text: uiview.FirstLineOf(it.CommitMessage()), after: after})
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
	what := "push " + kit.Plural(sends, "commit", "commits") + " to " + where
	if sends == 0 {
		what = "push the branch to " + where
	}
	not := "it can't force-push, and a later push asks again"
	if s.Force {
		what = "overwrite " + kit.Plural(len(s.Overwrites), "commit", "commits") + " on " + where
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
	return w + " · git refuses a push without them, and the list stops here unless it pulls first"
}

func shipPushFacts(c *ShipCtx, it core.ApprovalItem) string {
	s := it.Step
	var parts []string
	switch {
	case s.RemoteHead != "":
		parts = append(parts, s.Target.String()+" is at "+uiview.Short7(s.RemoteHead))
	case s.Target.Remote != "":
		parts = append(parts, s.Target.Branch+" is new on "+s.Target.Remote)
	}
	if !c.Card.Checked.IsZero() && c.Card.Open() {
		parts = append(parts, "Facts read "+uiview.Ago(c.Now, c.Card.Checked))
	}
	num := uiview.ShipStepNumbers(c.Card)
	var before []string
	for _, o := range c.Card.Items {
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
