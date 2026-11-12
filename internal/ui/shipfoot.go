package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func shipRailNews(card core.ApprovalCard) bool {
	return card.Open() && card.Proposal > 1
}

func shipChangedWords(card core.ApprovalCard) string {
	var parts []string
	add := func(s string) {
		if !slices.Contains(parts, s) {
			parts = append(parts, s)
		}
	}
	byTitle := func(title string) (core.ApprovalItem, bool) {
		for _, it := range card.Items {
			if it.Title == title {
				return it, true
			}
		}
		return core.ApprovalItem{}, false
	}
	for _, ch := range card.Changed {
		verb, title, _ := strings.Cut(ch, " ")
		it, ok := byTitle(title)
		switch {
		case verb == "dropped":
			add("dropped " + strings.ToLower(title[:min(1, len(title))]) + title[min(1, len(title)):])
		case verb == "added" && ok:
			add("a new step: " + shipStepName(it))
		case verb == "changed" && ok:
			fields := 0
			now := shipFieldsNow(it)
			for _, key := range shipCompareKeys(it) {
				if was, had := it.Was[key]; had && was != now[key] {
					add(shipFieldWords(it.Kind, key))
					fields++
				}
			}
			if fields == 0 {
				add("what " + shipStepName(it) + " says")
			}
		default:
			add(ch)
		}
	}
	return strings.Join(parts, ", ")
}

func shipChangedParts(card core.ApprovalCard) []string {
	var parts, fields []string
	at := -1
	byTitle := func(title string) (core.ApprovalItem, bool) {
		for _, it := range card.Items {
			if it.Title == title {
				return it, true
			}
		}
		return core.ApprovalItem{}, false
	}
	field := func(s string) {
		if at < 0 {
			at = len(parts)
			parts = append(parts, "")
		}
		if !slices.Contains(fields, s) {
			fields = append(fields, s)
		}
	}
	for _, ch := range card.Changed {
		verb, title, _ := strings.Cut(ch, " ")
		it, ok := byTitle(title)
		switch {
		case verb == "dropped":
			parts = append(parts, "dropped "+lowerFirst(title))
		case verb == "added" && ok:
			parts = append(parts, "a new step: "+shipStepName(it))
		case verb == "changed" && ok:
			n := 0
			now := shipFieldsNow(it)
			for _, key := range shipCompareKeys(it) {
				if was, had := it.Was[key]; had && was != now[key] {
					field(shipFieldWords(it.Kind, key))
					n++
				}
			}
			if n == 0 {
				field("what " + shipStepName(it) + " says")
			}
		default:
			parts = append(parts, ch)
		}
	}
	if at >= 0 {
		parts[at] = "changed " + strings.Join(fields, ", ")
	}
	return parts
}

func shipFieldWords(k core.ApprovalKind, key string) string {
	switch k {
	case core.KindCommit:
		if key == core.WasFiles {
			return "the files to commit"
		}
		return "the commit message"
	case core.KindPush:
		return "where it pushes"
	case core.KindOpenPR:
		switch key {
		case "title":
			return "the PR's title"
		case "body":
			return "the description"
		case "base":
			return "the base branch"
		}
		return "whether it is a draft"
	case core.KindMergeOn:
		switch key {
		case "when":
			return "when it merges"
		case "method":
			return "the merge method"
		}
		return "the merge commit's text"
	case core.KindShipReply:
		return "a reply"
	}
	return key
}

func shipHasWas(card core.ApprovalCard) bool {
	for _, it := range card.Items {
		if len(it.Was) > 0 {
			return true
		}
	}
	return false
}

func (u *UI) shipCompare(gtx layout.Context, c *shipCtx) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range c.card.Items {
		if len(it.Was) == 0 {
			continue
		}
		now := shipFieldsNow(it)
		for _, key := range shipCompareKeys(it) {
			was, ok := it.Was[key]
			if !ok || was == now[key] {
				continue
			}
			if key == "when" && it.Step != nil && it.Step.Merge != nil {
				if o, _ := it.Step.Merge.Option(core.MergeWhen(was)); o.Label != "" {
					was = o.Label
				}
			}
			head := shipStepName(it) + " · " + shipFieldName(key)
			id := "ship:compare:" + it.RefOf() + ":" + key
			if was == "" {
				was = "(empty)"
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, was)
							l.MaxLines = 6
							return u.area(id, l.Layout)(gtx)
						}),
					)
				})
			}))
		}
	}
	if len(rows) == 0 {
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Only the titles changed.").Layout(gtx)
	}
	return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func shipFieldsNow(it core.ApprovalItem) map[string]string {
	out := map[string]string{}
	for k, v := range it.Params {
		out[k] = v
	}
	for k, v := range it.Proposed {
		out[k] = v
	}
	if it.Kind == core.KindCommit && it.Step != nil {
		out[core.WasMessage] = it.Step.Message
		if _, had := it.Was[core.WasFiles]; had {
			out[core.WasFiles] = strings.Join(it.Step.Files, "\n")
		}
	}
	return out
}

func shipCompareKeys(it core.ApprovalItem) []string {
	switch it.Kind {
	case core.KindCommit:
		return []string{core.WasMessage, core.WasFiles}
	case core.KindPush:
		return []string{"remote", "branch"}
	case core.KindOpenPR:
		return []string{"title", "body", "base", "draft"}
	case core.KindMergeOn:
		return []string{"when", "method", "title", "body"}
	case core.KindShipReply:
		var keys []string
		for _, r := range it.ShipReplies() {
			keys = append(keys, core.ShipReplyKey(r.Index, "body"))
		}
		return keys
	}
	return nil
}

func shipFieldName(key string) string {
	switch key {
	case core.WasMessage:
		return "message"
	case core.WasFiles:
		return "files"
	case "body":
		return "text"
	case "when":
		return "when to merge"
	}
	return key
}

func shipChecked(c *shipCtx) string {
	since := c.card.Checked
	if since.IsZero() {
		since = c.card.WaitingSince
		if since.IsZero() {
			since = c.card.Created
		}
	}
	if c.card.Stale != "" {
		return "checked " + ago(c.now, since) + " · " + c.card.Stale
	}
	return "checked " + ago(c.now, since) + " · nothing moved"
}

func (u *UI) shipFooter(gtx layout.Context, c *shipCtx) layout.Dimensions {
	card, st := c.card, c.st
	w := u.cardWidgets(card.ID)
	narrow := gtx.Constraints.Max.X < gtx.Dp(shipRailFrom)
	sentence := func(id, s string, ink colour) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, ink, s)
				l.MaxLines = 2
				if narrow {
					l.MaxLines = 3
				}
				return u.area(id, l.Layout)(gtx)
			})
		})
	}
	btn := func(cl *widget.Clickable, id, label string, kind buttonKind, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipButton(gtx, cl, id, label, hint, kind)
			})
		})
	}
	off := func(id, label, why string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.disabledButton(gtx, id, label, upperFirst(why))
			})
		})
	}
	var children []layout.FlexChild
	sentenceAt := -1
	switch {
	case card.Open():
		discard := btn(&st.reject, "ship:reject", "Discard", buttonPlain, "")
		why, calm := u.state.ShipBlocked(card), false
		switch {
		case c.behind && c.newer.ID != "":
			why, calm = showFirst(c.newer), true
			discard = off("ship:reject", "Discard", why)
		case c.behind:
			why, calm = "A newer proposal arrived: show it first", true
			discard = off("ship:reject", "Discard", why)
		case card.Revising():
			why, calm = upperFirst(core.RevisingBlocked), true
		case card.PullResolving() || pullChecking(card) || pullInTab(card):
			if p, ok := card.ItemByRef(core.RefPull); ok {
				why, calm = upperFirst(p.Problem), true
			}
		}
		switch {
		case why != "" && calm:
			children = append(children, sentence("ship:waits", why, theme.TextDim))
			sentenceAt = len(children) - 1
		case why != "":
			children = append(children, sentence("ship:blocked", why, theme.Danger))
			sentenceAt = len(children) - 1
		case len(pullLeftOut(card)) > 0:
			left := pullLeftOut(card)
			if st.pullUndo.Clicked(gtx) {
				for _, cmd := range pullUndo(card, left) {
					u.sink.Push(cmd)
				}
			}
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, pullLeftOutWords(left)+" ·")
							l.MaxLines = 2
							return u.area("ship:pull-left-out", l.Layout)(gtx)
						}),
						hspace(4),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &st.pullUndo, "ship:pull-undo", "Undo")
						}),
					)
				})
			}))
			sentenceAt = len(children) - 1
		case shipCallerGone(c):
			children = append(children, sentence("ship:gone", c.callee+" is gone · Approve or Discard", theme.TextDim))
			sentenceAt = len(children) - 1
		case wroteShows(card):
			children = append(children, sentence("ship:wrote", u.wroteWords(card, "proposal"), theme.TextDim))
			sentenceAt = len(children) - 1
		case c.batch > 0:
			children = append(children, sentence("ship:unsent", unsentWords(c.batch), theme.TextDim))
			sentenceAt = len(children) - 1
		case len(c.unexplained) > 0:
			children = append(children, sentence("ship:unexplained", unexplainedWords(c.callee, c.card.ShipWord(), c.unexplained), theme.Batch))
			sentenceAt = len(children) - 1
		case c.read != nil && shipNotRead(c) != "":
			children = append(children, sentence("ship:unread", shipNotRead(c), theme.TextDim))
			sentenceAt = len(children) - 1
		case c.read != nil && len(c.read.files) > 0:
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.seenAll(gtx, c.read)
				})
			}))
			sentenceAt = len(children) - 1
		case shipPosts(card):
			children = append(children, sentence("ship:posts-promise", postsPromise, theme.TextDim))
			sentenceAt = len(children) - 1
		default:
			children = append(children, layout.Flexed(1, layout.Spacer{}.Layout))
		}
		sendBack := !c.behind && u.sendBackShows(card)
		sendBackBtn := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.sendBackButton(gtx, c)
			})
		})
		avail := gtx.Constraints.Max.X - gtx.Dp(2*28)
		primary := buttonPrimary
		if u.shipNoting(c) {
			primary = buttonPlain
		}
		if c.batch > 0 {
			others := []string{"Discard", "Approve As It Is"}
			if sendBack {
				others = append(others, sendBackLabel(c.callee))
			}
			send, hint := u.shipFit(gtx, avail, others, sendLabelOf(c.batch, c.callee), "", u.shipKey(c, keymap.ShipApprove))
			if why != "" {
				children = append(children, off("ship:approve", "Approve As It Is", why))
			} else {
				children = append(children, btn(&st.asIs, "ship:approve", "Approve As It Is", buttonPlain, ""))
			}
			children = append(children, discard)
			if sendBack {
				children = append(children, sendBackBtn)
			}
			children = append(children, btn(&w.send, "ship:send", send, primary, hint))
			break
		}
		kind := primary
		if card.Danger() {
			kind = buttonDanger
		}
		chord := keymap.ShipApprove
		if shipBypasses(card) {
			chord = keymap.ShipSendBack
		}
		others := []string{"Discard"}
		if sendBack {
			others = append(others, sendBackLabel(c.callee))
		}
		label, hint := u.shipFit(gtx, avail, others, card.ActionLabel(), card.ShortActionLabel(), u.shipKey(c, chord))
		children = append(children, discard)
		if sendBack {
			children = append(children, sendBackBtn)
		}
		if why != "" {
			children = append(children, off("ship:approve", label, why))
		} else {
			children = append(children, btn(&w.approve, "ship:approve", label, kind, hint))
		}
	case card.Running():
		s := "Shipping, one step after another"
		if card.CommitsOnly() {
			s = "Committing"
		}
		for _, it := range card.Items {
			if it.Result == core.ResultRunning {
				s = shipRunning(it)
			}
		}
		children = []layout.FlexChild{
			layout.Rigid(u.loader(theme.Accent, loaderRegular)),
			sentence("ship:running", s, theme.Text),
		}
		if _, p, ok := u.cancelOf(card, gtx.Now); ok {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.cancelButton(gtx, card, &u.cardWidgets(card.ID).cancelRow, "ship:cancel", p)
				})
			}))
		}
	case card.State == core.CardInterrupted:
		children = []layout.FlexChild{
			sentence("ship:interrupted", shipInterruptedWords(card), theme.Text),
			btn(&st.reject, "ship:stop-here", "Stop Here", buttonPlain, ""),
			btn(&w.cont, "ship:continue", "Continue", buttonPrimary, ""),
		}
	case card.State == core.CardRevising:
		children = []layout.FlexChild{
			sentence("ship:revising", "The proposal waits for "+c.callee+"'s next one, which shows what changed.", theme.TextDim),
			btn(&st.reject, "ship:reject", "Discard", buttonPlain, ""),
		}
	default:
		if stop, ok := u.stopOf(card, u.shipStepNumber(c)); ok {
			words := stop.words
			if stop.why != "" {
				words += ". " + stop.why
			}
			children = []layout.FlexChild{
				sentence("ship:failed", words, theme.Danger),
				btn(&w.dismiss, "ship:dismiss", "Dismiss", buttonPlain, ""),
			}
			sentenceAt = 0
			if stop.skip {
				kind := buttonPrimary
				if stop.retry {
					kind = buttonPlain
				}
				children = append(children, btn(&w.skip, "ship:skip", stop.skipLabel, kind, ""))
			}
			if stop.retry {
				children = append(children, btn(&w.retry, "ship:retry", "Retry From Here", buttonPrimary, ""))
			}
			break
		}
		if it, failed := firstUndone(card); failed && card.State == core.CardDone {
			children = []layout.FlexChild{
				sentence("ship:failed", shipStepName(it)+" did not happen; the steps before it stay done.", theme.Danger),
				btn(&w.dismiss, "ship:dismiss", "Dismiss", buttonPlain, ""),
				btn(&w.retry, "ship:retry", "Retry From Here", buttonPrimary, ""),
			}
			break
		}
		if card.State == core.CardDone {
			s, ink, buttons := u.shipOutcomeFoot(c)
			children = []layout.FlexChild{sentence("ship:ended", s, ink)}
			for _, b := range buttons {
				children = append(children, btn(b.c, b.id, b.label, b.kind, ""))
			}
			break
		}
		children = []layout.FlexChild{sentence("ship:ended", u.shipEnded(card), theme.TextDim)}
		if card.RejectUndoable(c.now) {
			u.undoWake(card, c.now)
			children = []layout.FlexChild{sentence("ship:ended", u.rejectedWords(card), theme.TextDim),
				btn(&w.moments.undo, "ship:undo", "Undo", buttonPlain, "")}
		}
		if c.tab != "" {
			children = append(children, btn(&st.closeTab, "ship:close", "Close Tab", buttonPlain, u.hint(keymap.CloseTab)))
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 28, Right: 28, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if narrow && sentenceAt >= 0 {
					line := children[sentenceAt]
					rest := append(slices.Clone(children[:sentenceAt]), layout.Flexed(1, layout.Spacer{}.Layout))
					rest = append(rest, children[sentenceAt+1:]...)
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, line)
						}),
						vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, rest...)
						}),
					)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		},
	)
}

func (u *UI) shipFit(gtx layout.Context, avail int, before []string, label, short, hint string) (string, string) {
	button := func(s string) int {
		return u.textWidth(gtx, theme.FontUIMedium, theme.TextSize, s) + gtx.Dp(2*buttonPadX+theme.PadSmall)
	}
	for _, b := range before {
		avail -= button(b)
	}
	if hint != "" && button(label)+gtx.Dp(buttonHintGap)+u.textWidth(gtx, theme.FontUI, theme.TextSize, hint) <= avail {
		return label, hint
	}
	if short == "" || button(label) <= avail {
		return label, ""
	}
	return short, ""
}

func (u *UI) shipKey(c *shipCtx, a keymap.Action) string {
	if u.shipNoting(c) {
		return ""
	}
	return u.hint(a)
}

func (u *UI) shipNoting(c *shipCtx) bool {
	return u.review.composer.open
}

func shipInterruptedWords(card core.ApprovalCard) string {
	ran := map[core.ApprovalKind]string{core.KindCommit: "committed", core.KindPush: "pushed", core.KindOpenPR: "opened the pull request",
		core.KindShipReply: "replied", core.KindMergeOn: "set the merge"}
	notYet := map[core.ApprovalKind]string{core.KindCommit: "nothing was committed", core.KindPush: "nothing was pushed",
		core.KindOpenPR: "the pull request wasn't opened", core.KindShipReply: "the replies weren't posted", core.KindMergeOn: "the merge wasn't set"}
	var done []string
	next := ""
	for _, it := range card.Items {
		if !it.Kind.Ships() || it.Off {
			continue
		}
		switch {
		case it.Result == core.ResultDone:
			done = append(done, ran[it.Kind])
		case next != "":
		case it.Result == core.ResultInterrupted:
			next = shipStepObject(it) + " was running when bento quit"
		default:
			next = notYet[it.Kind]
		}
	}
	s := "Interrupted"
	if len(done) > 0 {
		s += ": " + andWords(done)
		if next != "" {
			s += "; " + next
		}
	} else if next != "" {
		s += ": " + next
	}
	return s + ". Continue checks first what already happened, so nothing runs twice."
}

func (u *UI) shipEnded(card core.ApprovalCard) string {
	switch card.State {
	case core.CardRejected:
		return "Discarded: nothing ran."
	case core.CardWithdrawn:
		return u.cardTitle(card)
	}
	var done []string
	for _, it := range card.Items {
		if it.Result != core.ResultDone {
			continue
		}
		done = append(done, strings.ToLower(shipDone(it)[:1])+shipDone(it)[1:])
	}
	if len(done) == 0 {
		return "Done."
	}
	return "Done: " + strings.Join(done, ", ")
}

func (u *UI) shipButton(gtx layout.Context, c *widget.Clickable, id, label, hint string, kind buttonKind) layout.Dimensions {
	if kind == buttonDanger {
		u.dangerIDs = append(u.dangerIDs, id)
	}
	return u.chordButtonKind(gtx, c, id, label, hint, kind, buttonRegular)
}

func (u *UI) shipBar(card core.ApprovalCard, v slotView) slotView {
	id := "card:" + string(card.Caller)
	v.accent, v.icon, v.iconInk = theme.Batch, u.icons.lock, theme.Batch
	wt := card.ShipFor()
	branch := "its work"
	if w, ok := u.worktreeByID(wt); ok {
		branch = w.Branch
	}
	v.text = shipWantsWords(u.cardCallee(card), card, branch)
	v.note = card.Summary()
	switch {
	case u.state.CardPreparing(card):
		v.note = preparingWords(card)
	case wroteShows(card):
		v.note = lowerFirst(u.wroteWords(card, "proposal"))
	case card.Proposal > 1:
		v.note = fmt.Sprintf("%s · proposal %d", v.note, card.Proposal)
	}
	v.actions = []stripAction{{id: id + ":large", label: "Review", primary: true, do: func() {
		u.sink.Push(core.OpenShip{WorktreeID: wt})
	}}}
	if u.sendBackShows(card) {
		callee := u.cardCallee(card)
		v.actions = append([]stripAction{{id: id + ":send-back", label: sendBackLabel(callee), tip: sendBackTip(callee), keeps: true, do: func() {
			u.openSendBack(card)
		}}}, v.actions...)
	}
	return v
}

func shipRunning(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindCommit:
		return "Committing…"
	case core.KindPush:
		if it.Step != nil {
			return "Pushing to " + it.Step.Target.String() + "…"
		}
		return "Pushing…"
	case core.KindOpenPR:
		return "Opening the pull request…"
	case core.KindShipReply:
		return "Posting the replies…"
	case core.KindMergeOn:
		if core.MergeWhen(it.Param("when")) == core.MergeNow {
			return "Merging…"
		}
		return "Enabling auto-merge…"
	}
	return it.Title + "…"
}

func shipPosts(card core.ApprovalCard) bool {
	it, ok := shipRow(card, core.RefReply)
	if !ok || it.Off {
		return false
	}
	posts, _ := it.ShipReplyCounts()
	return posts > 0
}

func (u *UI) shipStepNumber(c *shipCtx) func(core.ApprovalItem) int {
	return shipStepNumbers(c.card)
}

func shipCallerGone(c *shipCtx) bool {
	card := c.card
	return !c.hasAg && card.Open() && c.callee != "" && !core.IsShipCaller(card.Caller) && card.Caller != core.CallerConcierge
}

func shipNotRead(c *shipCtx) string {
	_, _, notRead := shipStepsRead(c.card, c.read)
	return shipNotReadWords(notRead)
}
