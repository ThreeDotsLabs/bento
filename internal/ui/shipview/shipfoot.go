package shipview

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
			add("a new step: " + uiview.ShipStepName(it))
		case verb == "changed" && ok:
			fields := 0
			now := uiview.ShipFieldsNow(it)
			for _, key := range uiview.ShipCompareKeys(it) {
				if was, had := it.Was[key]; had && was != now[key] {
					add(uiview.ShipWasWords(it, key, was, now[key]))
					fields++
				}
			}
			if fields == 0 {
				add("what " + uiview.ShipStepName(it) + " says")
			}
		default:
			add(ch)
		}
	}
	return strings.Join(parts, ", ")
}

func shipHasWas(card core.ApprovalCard) bool {
	for _, it := range card.Items {
		if len(it.Was) > 0 {
			return true
		}
	}
	return false
}

func (u *ShipView) shipCompare(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range c.Card.Items {
		if len(it.Was) == 0 {
			continue
		}
		now := uiview.ShipFieldsNow(it)
		for _, key := range uiview.ShipCompareKeys(it) {
			was, ok := it.Was[key]
			if !ok || was == now[key] {
				continue
			}
			if key == "when" && it.Step != nil && it.Step.Merge != nil {
				if o, _ := it.Step.Merge.Option(core.MergeWhen(was)); o.Label != "" {
					was = o.Label
				}
			}
			if key == core.WasCode {
				was = strings.Join(core.ChangedCode(was, now[key]), "\n")
			}
			head := uiview.ShipStepName(it) + " · " + shipFieldName(key)
			id := "ship:compare:" + it.RefOf() + ":" + key
			if was == "" {
				was = "(empty)"
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, was)
							l.MaxLines = 6
							return u.Area(id, l.Layout)(gtx)
						}),
					)
				})
			}))
		}
	}
	if len(rows) == 0 {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Only the titles changed.").Layout(gtx)
	}
	return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func shipFieldName(key string) string {
	switch key {
	case core.WasMessage:
		return "message"
	case core.WasFiles:
		return "files"
	case core.WasCode:
		return "code changed in"
	case "body":
		return "text"
	case "when":
		return "when to merge"
	}
	return key
}

func shipChecked(c *ShipCtx) string {
	since := c.Card.Checked
	if since.IsZero() {
		since = c.Card.WaitingSince
		if since.IsZero() {
			since = c.Card.Created
		}
	}
	if c.Card.Stale != "" {
		return "checked " + uiview.Ago(c.Now, since) + " · " + c.Card.Stale
	}
	return "checked " + uiview.Ago(c.Now, since) + " · nothing moved"
}

func (u *ShipView) ShipFooter(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	return kit.LabelledBox("ship:foot", func(gtx layout.Context) layout.Dimensions {
		return u.TabRegion(gtx, shipFootRegion, func(gtx layout.Context) layout.Dimensions { return u.shipFooter(gtx, c) })
	})(gtx)
}

const shipFootRegion = "ship-foot"

func (u *ShipView) footKeyboard(gtx layout.Context, c *ShipCtx, b *widget.Clickable) {
	if b != nil && u.FocusArea() == uiview.AreaPane && u.Modal() == "" {
		u.KeyboardComes(gtx, "ship:"+string(c.Wt.ID), string(c.Card.ID)+string(c.Card.State), b)
	}
}

func (u *ShipView) shipFooter(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	card, st := c.Card, c.St
	w := u.CardWidgets(card.ID)
	narrow := gtx.Constraints.Max.X < gtx.Dp(shipRailFrom)
	sentence := func(id, s string, ink kit.Colour) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
				l.MaxLines, l.LineHeightScale = 2, theme.Leading
				if narrow {
					l.MaxLines = 3
				}
				return u.Area(id, l.Layout)(gtx)
			})
		})
	}
	whole := func(id, s string, ink kit.Colour) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: theme.Pad * 2}.Layout(gtx, u.Area(id, u.NoteColour(s, ink)))
		})
	}
	btn := func(cl *widget.Clickable, id, label string, kind kit.ButtonKind, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ShipButton(gtx, cl, id, label, hint, kind)
			})
		})
	}
	offHint := func(id, label, hint, why string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.DisabledChordButton(gtx, id, label, hint, uiview.UpperFirst(why))
			})
		})
	}
	off := func(id, label, why string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, id, label, uiview.UpperFirst(why))
			})
		})
	}
	u.footCame(c)
	var children []layout.FlexChild
	var keyboard *widget.Clickable
	defer func() { u.footKeyboard(gtx, c, keyboard) }()
	sentenceAt := -1
	switch {
	case card.Open():
		why, calm := u.State().ShipBlocked(card), false
		if why == core.ShipNeedsMessage && core.IsShipCaller(card.Caller) {
			calm = true
		}
		signIn := ""
		if why == "" && !c.Behind {
			signIn = u.ShipSignInWaits(card)
			why = signIn
		}
		switch {
		case c.Behind && c.newer.ID != "":
			why, calm = uiview.ShowFirst(c.newer), true
		case c.Behind:
			why, calm = "A newer proposal is here: show it first", true
		case card.Revising():
			why, calm = uiview.UpperFirst(core.RevisingBlocked), true
		case card.PullResolving() || pullChecking(card) || pullInTab(card):
			if p, ok := card.ItemByRef(core.RefPull); ok {
				why, calm = uiview.UpperFirst(p.Problem), true
			}
		}
		switch {
		case u.State().ShipDrafting(card.ShipFor()):
			children = append(children, layout.Rigid(u.Loader(theme.Accent, uiview.LoaderRegular)), sentence("ship:looking", "Reading what is here…", theme.TextDim))
			sentenceAt = len(children) - 1
		case signIn != "":
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.shipSignInFoot(gtx, c, signIn)
			}))
			sentenceAt = len(children) - 1
		case why != "" && calm:
			children = append(children, sentence("ship:waits", why, theme.TextDim))
			sentenceAt = len(children) - 1
		case why != "" && secretWaits(card):
			children = append(children, sentence("ship:blocked", "Answer about the possible secret first.", theme.TextDim))
			sentenceAt = len(children) - 1
		case why != "":
			children = append(children, sentence("ship:blocked", why, theme.Danger))
			sentenceAt = len(children) - 1
		case len(card.ChangedAfter) > 0:
			children = append(children, sentence("ship:changed-after-foot", ChangedAfterLine(card), theme.Batch))
			sentenceAt = len(children) - 1
		case len(pullLeftOut(card)) > 0:
			left := pullLeftOut(card)
			if st.pullUndo.Clicked(gtx) {
				for _, cmd := range pullUndo(card, left) {
					u.Sink().Push(cmd)
				}
			}
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, pullLeftOutWords(left)+" ·")
							l.MaxLines = 2
							return u.Area("ship:pull-left-out", l.Layout)(gtx)
						}),
						kit.Hspace(4),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &st.pullUndo, "ship:pull-undo", "Undo")
						}),
					)
				})
			}))
			sentenceAt = len(children) - 1
		case shipCallerGone(c):
			children = append(children, sentence("ship:gone", c.Callee+" is gone · Approve or Discard", theme.TextDim))
			sentenceAt = len(children) - 1
		case uiview.WroteShows(card):
			children = append(children, sentence("ship:wrote", u.WroteWords(card, "proposal"), theme.TextDim))
			sentenceAt = len(children) - 1
		case c.Batch > 0:
			children = append(children, sentence("ship:unsent", unsentWords(c.Batch), theme.TextDim))
			sentenceAt = len(children) - 1
		case len(c.unexplained) > 0:
			children = append(children, sentence("ship:unexplained", unexplainedWords(c.Callee, c.Card.ShipWord(), c.unexplained), theme.Batch))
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
		buttons := u.ShipFootButtons(c, why)
		avail := gtx.Constraints.Max.X - 2*gtx.Dp(kit.TabEdge)
		kind := kit.ButtonPrimary
		if u.ShipNoting(c) {
			kind = kit.ButtonPlain
		}
		chord := keymap.ShipApprove
		if c.Batch == 0 && card.Danger() {
			kind = kit.ButtonDanger
		}
		if c.Batch == 0 && ShipBypasses(card) {
			chord = keymap.ShipSendBack
		}
		way := signIn != "" && c.Batch == 0
		var others []string
		for _, b := range buttons {
			if !b.Chord {
				others = append(others, b.Label)
			}
		}
		for _, b := range buttons {
			id := "ship:" + b.Name
			if (b.Click == &st.LookAgain || b.Click == &st.SSO) && b.Click.Clicked(gtx) {
				b.Do()
			}
			switch {
			case b.Name == "send-back":
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.SendBackButton(gtx, c)
					})
				}))
			case b.Chord:
				short := u.LiveCard(card).ShortActionLabel()
				if c.Batch > 0 {
					short = ""
				}
				label, hint := u.shipFit(gtx, avail, others, b.Label, short, u.shipKey(c, chord))
				if way {
					children = append(children, u.shipWayButton(gtx, c, b.Label, label, hint))
					continue
				}
				if w := &st.way; w.stands {
					w.stands, w.left = false, gtx.Now
				}
				if b.Why != "" {
					children = append(children, offHint(id, label, hint, b.Why))
					continue
				}
				width := st.way.width
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.shipWideButton(gtx, b.Click, id, label, hint, kind, width)
					})
				}))
			case b.Why != "":
				children = append(children, off(id, b.Label, b.Why))
			default:
				children = append(children, btn(b.Click, id, b.Label, kit.ButtonPlain, ""))
			}
		}
	case card.Running():
		s := "Shipping, one step after another"
		if card.CommitsOnly() {
			s = "Committing"
		}
		for _, it := range card.Items {
			if it.Result == core.ResultRunning {
				s = uiview.ShipRunning(it)
				if p, ok := u.State().RowNow(card, it); ok {
					if said := p.Said(gtx.Now); said != "" {
						s = said
					}
				}
			}
		}
		children = []layout.FlexChild{
			layout.Rigid(u.Loader(theme.Accent, uiview.LoaderRegular)),
			sentence("ship:running", s, theme.Text),
		}
		if _, p, ok := u.CancelOf(card, gtx.Now); ok {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.CancelButton(gtx, card, &u.CardWidgets(card.ID).CancelRow, "ship:cancel", p)
				})
			}))
		}
	case card.State == core.CardInterrupted:
		keyboard = &w.Cont
		children = []layout.FlexChild{
			sentence("ship:interrupted", shipInterruptedWords(card), theme.Text),
			btn(&st.Reject, "ship:stop-here", "Discard", kit.ButtonPlain, ""),
			btn(&w.Cont, "ship:continue", "Continue", kit.ButtonPrimary, ""),
		}
	case card.State == core.CardRevising:
		children = []layout.FlexChild{
			sentence("ship:revising", "Waiting for "+c.Callee+"'s revised proposal.", theme.TextDim),
			btn(&st.Reject, "ship:reject", "Discard", kit.ButtonPlain, ""),
		}
	default:
		if stop, ok := u.StopOf(card, u.shipStepNumber(c)); ok {
			words := stop.Where
			if stop.Why != "" {
				words += " " + stop.Why
			}
			children = []layout.FlexChild{
				whole("ship:failed", words, theme.TextDim),
				btn(&w.Dismiss, "ship:dismiss", "Dismiss", kit.ButtonPlain, ""),
			}
			sentenceAt = 0
			switch {
			case stop.WayLabel != "":
				keyboard = &w.StopWay
			case stop.Retry:
				keyboard = &w.Retry
			case stop.Skip:
				keyboard = &w.Skip
			default:
				keyboard = &w.Dismiss
			}
			if stop.Skip {
				kind := kit.ButtonPrimary
				if stop.Retry {
					kind = kit.ButtonPlain
				}
				children = append(children, btn(&w.Skip, "ship:skip", stop.SkipLabel, kind, ""))
			}
			retry := kit.ButtonPrimary
			if stop.Row.Out["refused_commit"] != "" {
				retry = kit.ButtonPlain
			}
			if stop.WayLabel != "" {
				retry = kit.ButtonPlain
				children = append(children, btn(&w.StopWay, "ship:"+stop.WayName, stop.WayLabel, kit.ButtonPrimary, ""))
				if w.StopWay.Clicked(gtx) {
					stop.Do()
				}
			}
			if stop.Retry {
				children = append(children, btn(&w.Retry, "ship:retry", "Retry From Here", retry, ""))
			}
			break
		}
		if it, failed := uiview.FirstUndone(card); failed && card.State == core.CardDone {
			keyboard = &w.Retry
			children = []layout.FlexChild{
				sentence("ship:failed", uiview.ShipStepName(it)+" did not happen; the steps before it stay done.", theme.Danger),
				btn(&w.Dismiss, "ship:dismiss", "Dismiss", kit.ButtonPlain, ""),
				btn(&w.Retry, "ship:retry", "Retry From Here", kit.ButtonPrimary, ""),
			}
			break
		}
		if card.State == core.CardDone {
			s, ink, buttons := u.shipOutcomeFoot(c)
			children = []layout.FlexChild{sentence("ship:ended", s, ink)}
			keyboard = &w.Dismiss
			for _, b := range buttons {
				if b.c == &st.showPR {
					keyboard = b.c
				}
				children = append(children, btn(b.c, b.id, b.label, b.kind, ""))
			}
			break
		}
		children = []layout.FlexChild{sentence("ship:ended", u.ShipEnded(card), theme.TextDim)}
		if c.Tab != "" {
			keyboard = &st.closeTab
		}
		if card.RejectUndoable(c.Now) {
			keyboard = &w.Moments.Undo
			u.UndoWake(card, c.Now)
			children = []layout.FlexChild{sentence("ship:ended", u.RejectedWords(card), theme.TextDim),
				btn(&w.Moments.Undo, "ship:undo", "Undo", kit.ButtonPlain, "")}
		}
		if c.Tab != "" {
			children = append(children, btn(&st.closeTab, "ship:close", "Close Tab", kit.ButtonPlain, u.Hint(keymap.CloseTab)))
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx = kit.OnSurface(gtx)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: 11, Bottom: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if narrow && sentenceAt >= 0 {
					line := children[sentenceAt]
					rest := append(slices.Clone(children[:sentenceAt]), layout.Flexed(1, layout.Spacer{}.Layout))
					rest = append(rest, children[sentenceAt+1:]...)
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, line)
						}),
						kit.Vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, rest...)
						}),
					)
				}
				if card.Open() {
					children = append(children, layout.Rigid(func(layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(0, st.way.height)}
					}))
				}
				d := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				if st.way.stands && card.Open() {
					st.way.height = d.Size.Y
				}
				return d
			})
		},
	)
}

func secretWaits(card core.ApprovalCard) bool {
	return slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool {
		return !it.Off && slices.ContainsFunc(it.Facts, core.RowFact.SecretWaits)
	})
}

func (u *ShipView) shipFit(gtx layout.Context, avail int, before []string, label, short, hint string) (string, string) {
	button := func(s string) int {
		return u.TextWidth(gtx, theme.FontUIMedium, theme.TextSize, s) + gtx.Dp(2*kit.ButtonPadX+theme.PadSmall)
	}
	for _, b := range before {
		avail -= button(b)
	}
	if hint != "" && button(label)+gtx.Dp(uiview.ButtonHintGap)+u.TextWidth(gtx, theme.FontUI, theme.TextSize, hint) <= avail {
		return label, hint
	}
	if short == "" || button(label) <= avail {
		return label, ""
	}
	return short, ""
}

func (u *ShipView) shipKey(c *ShipCtx, a keymap.Action) string {
	if u.ShipNoting(c) {
		return ""
	}
	return u.Hint(a)
}

func (u *ShipView) ShipNoting(c *ShipCtx) bool {
	return u.ShipComposerOpen()
}

func shipInterruptedWords(card core.ApprovalCard) string {
	ran := map[core.ApprovalKind]string{core.KindNewBranch: "made the branch", core.KindCommit: "committed", core.KindPush: "pushed", core.KindOpenPR: "opened the pull request",
		core.KindShipReply: "replied", core.KindMergeOn: "set the merge"}
	notYet := map[core.ApprovalKind]string{core.KindNewBranch: "the branch wasn't made", core.KindCommit: "nothing was committed", core.KindPush: "nothing was pushed",
		core.KindOpenPR: "the pull request wasn't opened", core.KindShipReply: "the replies weren't posted", core.KindMergeOn: "the merge wasn't set"}
	var done []string
	next := ""
	for _, it := range card.Items {
		if !it.Kind.Ships() || it.Off || it.LeavesOpen() {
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
		s += ": " + uiview.AndWords(done)
		if next != "" {
			s += "; " + next
		}
	} else if next != "" {
		s += ": " + next
	}
	return s + ". Continue checks first what already happened, so nothing runs twice."
}

func (u *ShipView) ShipEnded(card core.ApprovalCard) string {
	switch card.State {
	case core.CardRejected:
		return "Discarded: nothing ran."
	case core.CardWithdrawn:
		return u.CardTitle(card)
	}
	var done []string
	for _, it := range card.Items {
		if it.Result != core.ResultDone || it.LeavesOpen() {
			continue
		}
		done = append(done, strings.ToLower(uiview.ShipDone(it)[:1])+uiview.ShipDone(it)[1:])
	}
	if len(done) == 0 {
		return "Done."
	}
	return "Done: " + strings.Join(done, ", ")
}

func (u *ShipView) ShipButton(gtx layout.Context, c *widget.Clickable, id, label, hint string, kind kit.ButtonKind) layout.Dimensions {
	if kind == kit.ButtonDanger {
		u.AddDangerID(id)
	}
	return u.chordButtonKind(gtx, c, id, label, hint, kind, kit.ButtonRegular)
}

func (u *ShipView) shipBar(card core.ApprovalCard, v uiview.SlotView) uiview.SlotView {
	id := "card:" + string(card.Caller)
	v.Accent, v.Icon, v.IconInk = theme.Batch, u.Icons().Lock, theme.Batch
	wt := card.ShipFor()
	branch := "its work"
	if w, ok := u.WorktreeByID(wt); ok {
		branch = w.Branch
	}
	v.Text = shipWantsWords(u.CardCallee(card), card, branch)
	v.Note = card.Summary()
	switch {
	case uiview.WroteShows(card):
		v.Note = kit.LowerFirst(u.WroteWords(card, "proposal"))
	case card.Proposal > 1:
		v.Note = fmt.Sprintf("%s · proposal %d", v.Note, card.Proposal)
	}
	v.Actions = []uiview.StripAction{{Id: id + ":" + uiview.ShipReviewName, Label: uiview.ShipReviewLabel, Primary: true, Do: func() {
		u.Sink().Push(core.OpenShip{WorktreeID: wt})
	}}}
	if u.SendBackShows(card) {
		callee := u.CardCallee(card)
		v.Actions = append([]uiview.StripAction{{Id: id + ":send-back", Label: SendBackLabel(callee), Tip: SendBackTip(callee), Keeps: true, Do: func() {
			u.OpenSendBack(card)
		}}}, v.Actions...)
	}
	return v
}

func shipPosts(card core.ApprovalCard) bool {
	it, ok := shipRow(card, core.RefReply)
	if !ok || it.Off {
		return false
	}
	posts, _ := it.ShipReplyCounts()
	return posts > 0
}

func (u *ShipView) shipStepNumber(c *ShipCtx) func(core.ApprovalItem) int {
	return uiview.ShipStepNumbers(c.Card)
}

func shipCallerGone(c *ShipCtx) bool {
	card := c.Card
	return !c.hasAg && card.Open() && c.Callee != "" && !core.IsShipCaller(card.Caller) && card.Caller != core.CallerConcierge
}

func shipNotRead(c *ShipCtx) string {
	_, _, notRead := shipStepsRead(c.listSteps(), c.read)
	return shipNotReadWords(notRead)
}
