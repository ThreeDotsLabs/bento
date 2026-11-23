package shipview

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) ProposalKeys(gtx layout.Context, card core.ApprovalCard) {
	ed := u.ShipSettingsFindEditor()
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameDownArrow, Required: key.ModCtrl | keymap.Shortcut()},
			key.Filter{Focus: ed, Name: key.NameDownArrow, Required: key.ModCtrl | keymap.Shortcut()},
			key.Filter{Name: key.NameReturn, Required: keymap.Shortcut()},
			key.Filter{Focus: ed, Name: key.NameReturn, Required: keymap.Shortcut()},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			u.nextProposalPage(card)
		case key.NameReturn:
			u.approveProposal(card, gtx)
		}
	}
}

func (u *ShipView) nextProposalPage(card core.ApprovalCard) {
	pages := u.ProposalPages(card)
	if len(pages) == 0 {
		return
	}
	at := u.ShownPageKey()
	next := 0
	for i, p := range pages {
		if p.Key() == at {
			next = (i + 1) % len(pages)
		}
	}
	u.showProposalPage(pages[next])
}

func (u *ShipView) approveProposal(card core.ApprovalCard, gtx layout.Context) {
	pv := u.ShipProposalWin()
	if card.Blocked() != "" || u.proposalDeaf(card, gtx.Now) || pv.Answered == card.ID {
		return
	}
	u.Sink().Push(core.ApproveCard{CardID: card.ID, At: gtx.Now})
	pv.Answered = card.ID
}

func (u *ShipView) ProposalInput(gtx layout.Context, card core.ApprovalCard) {
	pv := u.ShipProposalWin()
	if pv.ReadAgain.Clicked(gtx) {
		u.Sink().Push(core.ReadCardAgain{CardID: card.ID})
	}
	if pv.ShowNewer.Clicked(gtx) && u.cardHoldsOlder(card) {
		u.showHeldProposal(gtx, card)
	}
	if pv.AskRefused.Clicked(gtx) && pv.RefusedAsk != "" {
		u.AskConcierge(pv.RefusedAsk)
	}
	if pv.Discard.Clicked(gtx) {
		u.Sink().Push(core.RejectCard{CardID: card.ID, At: gtx.Now})
		pv.Card = ""
		u.CloseDialog()
		return
	}
	if pv.Approve.Clicked(gtx) {
		u.approveProposal(card, gtx)
		return
	}
	for i, p := range u.ProposalPages(card) {
		if i < len(pv.PageBtns) && pv.PageBtns[i].Clicked(gtx) {
			u.showProposalPage(p)
			u.landOnFirstChange(card, p)
		}
	}
	if pv.Seen == nil {
		pv.Seen = map[string]bool{}
	}
	pv.Seen[u.ShownPageKey()] = true
}

func (u *ShipView) landOnFirstChange(card core.ApprovalCard, p uiview.ProposalPage) {
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || PageOfChange(ch).Key() != p.Key() {
			continue
		}
		if p.Space == "" {
			u.ShipProposalWin().LandApp = ch.Key
		} else {
			u.ShipSetSpaceJump(uiview.SpaceJump{Pending: true, Space: p.Space, Tab: p.Tab, Key: ch.Key})
		}
		return
	}
}

func proposalCounts(card core.ApprovalCard) string {
	out := proposalChangeCounts(card)
	if n := teamCommits(card); n > 0 {
		out += " · " + kit.Plural(n, "commit", "commits")
	}
	return out
}

func teamCommits(card core.ApprovalCard) int {
	n := 0
	for _, it := range card.Items {
		if it.TeamCommit() && !it.Off {
			n++
		}
	}
	return n
}

func proposalChangeCounts(card core.ApprovalCard) string {
	if spaces := proposedSpaces(card); len(spaces) > 0 {
		n := len(card.SettingChanges())
		for _, it := range spaces {
			n += len(core.NewSpaceSettings(it))
			if it.Param(core.UseParamAccount) != "" {
				n++
			}
		}
		out := kit.Plural(len(spaces), "new space", "new spaces")
		if n > 0 {
			out += " · " + kit.Plural(n, "setting", "settings")
		}
		return out
	}
	changes := card.SettingChanges()
	places := map[string]bool{}
	var where []string
	for _, ch := range changes {
		w := "This Mac"
		if !ch.ThisMac() {
			w = ch.SpaceName
		}
		if !places[w] {
			places[w] = true
			where = append(where, w)
		}
	}
	return kit.Plural(len(changes), "setting", "settings") + " in " + strings.Join(where, ", ")
}

const (
	proposalDotRevise    = "proposal-revise"
	proposalDotOnly      = "proposal-only"
	proposalDotCompare   = "proposal-compare"
	proposalDotReadAgain = "proposal-read-again"
)

func (u *ShipView) ProposalAsk(card core.ApprovalCard) asksheet.Ask {
	pv := u.ShipProposalWin()
	a := asksheet.Ask{ID: "proposal", TitleID: "proposal-band", Title: u.CardTitle(card), Caution: u.Live().CardWidens(card), Reason: card.CallerSaid,
		No:  asksheet.Button{ID: "btn:proposal-discard", Label: "Discard", Click: &pv.Discard},
		Yes: asksheet.Button{ID: "btn:proposal-approve", Label: card.ActionLabel(), Chord: "⌘↩", Kind: kit.ButtonPrimary, Click: &pv.Approve}}
	blocked := card.Blocked()
	readAgain := false
	switch {
	case u.cardHoldsOlder(card):
		a.Yes = asksheet.Button{ID: "btn:proposal-show-newer", Label: "Show Proposal " + strconv.Itoa(card.Proposal), Kind: kit.ButtonPrimary, Click: &pv.ShowNewer}
	case blocked != "" && card.Stale != "":
		a.Yes = asksheet.Button{ID: "btn:proposal-read-again", Label: "Read Again", Kind: kit.ButtonPrimary, Click: &pv.ReadAgain}
		readAgain = true
	case blocked != "":
		a.Yes.Off = uiview.UpperFirst(blocked)
	}
	if u.ReviseIsNote(card) && !card.Revising() {
		a.Dots = append(a.Dots, asksheet.Item{ID: proposalDotRevise, Label: "Revise…"})
	}
	a.Dots = append(a.Dots,
		asksheet.Item{ID: proposalDotOnly, Label: "Show Only Changes", Ticked: pv.Only},
		asksheet.Item{ID: proposalDotCompare, Label: "Compare", Ticked: pv.Compare})
	if card.Stale != "" && !readAgain {
		a.Dots = append(a.Dots, asksheet.Item{ID: proposalDotReadAgain, Label: "Read Again"})
	}
	return a
}

func (u *ShipView) ProposalPressed(gtx layout.Context, card core.ApprovalCard, press asksheet.Press) {
	if press.Kind != asksheet.PressDots {
		return
	}
	pv := u.ShipProposalWin()
	switch press.ID {
	case proposalDotRevise:
		if u.ReviseIsNote(card) && !card.Revising() {
			u.ShowConcierge()
			u.NoteOnCard(gtx, card)
		}
	case proposalDotOnly:
		pv.Only = !pv.Only
	case proposalDotCompare:
		pv.Compare = !pv.Compare
	case proposalDotReadAgain:
		u.Sink().Push(core.ReadCardAgain{CardID: card.ID})
	}
}

func (u *ShipView) ProposalNote(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	pv := u.ShipProposalWin()
	text, ink, id := pv.Refused, theme.Danger, "proposal-refused"
	switch {
	case text != "":
	case u.cardHoldsOlder(card):
		text, ink, id = uiview.ShowFirst(card), theme.TextDim, "proposal-held"
	case card.Blocked() != "" && card.Stale != "":
		text, id = BlockerWords(card), "proposal-blocked"
	}
	if text == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: 6, Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Area(id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if id != "proposal-refused" || pv.RefusedAsk == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &pv.AskRefused, "btn:proposal-ask-refused", "Ask the Concierge")
				})
			}),
		)
	})
}

func (u *ShipView) ProposalWaitsLine(card core.ApprovalCard) asksheet.Result {
	pages := u.ProposalPages(card)
	n := len(card.SettingChanges())
	what := kit.Plural(n, "change", "changes")
	if len(proposedSpaces(card)) > 0 || teamCommits(card) > 0 {
		what = proposalCounts(card)
	} else if len(pages) == 1 {
		what += " in " + pages[0].Name
		if pages[0].Space == "" {
			what += " (This Mac)"
		}
	}
	return asksheet.Result{ID: "proposal-waits", Mark: asksheet.ResultNone, What: u.CardTitle(card),
		Line: uiview.UpperFirst(what) + " · what you see here is how things are now",
		Next: []asksheet.Action{{ID: "review", Label: "Review", Primary: true}}}
}

func (u *ShipView) ProposalWaitsPressed(card core.ApprovalCard, press asksheet.ResultPress) {
	if press.Next == "review" {
		u.ReviewInSettings(card)
	}
}

func (u *ShipView) ProposalNavRow(gtx layout.Context, p uiview.ProposalPage, i int) layout.Dimensions {
	pv := u.ShipProposalWin()
	for len(pv.PageBtns) <= i {
		pv.PageBtns = append(pv.PageBtns, widget.Clickable{})
	}
	on := u.ShownPageKey() == p.Key()
	name, left := p.Name, unit.Dp(16)
	if p.Under() {
		name, left = p.Short, 38
	}
	return u.ClickRow(gtx, &pv.PageBtns[i], "proposal-page:"+p.Key(), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			mark, ink := kit.Plural(p.N, "change", "changes"), theme.TextDim
			if p.Commit != "" {
				mark = kit.Plural(p.N, "file", "files")
			}
			if pv.Seen[p.Key()] && !on {
				mark, ink = "✓", uiview.SbGreen()
			}
			if p.Fresh && p.N == 0 && !(pv.Seen[p.Key()] && !on) {
				mark = ""
			}
			room := gtx.Constraints.Max.X
			if mark != "" {
				room -= u.TextWidth(gtx, theme.FontUIMedium, theme.TextSizeSmall, mark) + gtx.Dp(6)
			}
			tag := func(gtx layout.Context) layout.Dimensions {
				return u.Area("proposal-page-new:"+p.Key(), func(gtx layout.Context) layout.Dimensions { return u.CardTag(gtx, "new", theme.Accent) })(gtx)
			}
			if p.Fresh {
				g := gtx
				g.Constraints.Min = image.Point{}
				m := op.Record(gtx.Ops)
				room -= tag(g).Size.X
				m.Stop()
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = max(0, min(gtx.Constraints.Max.X, room))
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, name)
					l.MaxLines = 1
					return u.Area("proposal-page-name:"+p.Key(), l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !p.Fresh {
						return layout.Dimensions{}
					}
					return tag(gtx)
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				kit.Hspace(6),
				layout.Rigid(u.Area("proposal-page-mark:"+p.Key(), u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, mark).Layout)),
			)
		})
	})
}

func (u *ShipView) ProposalNavHead(gtx layout.Context, p uiview.ProposalPage) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.MenuRowHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, p.SpaceName)
			l.MaxLines = 1
			return u.Area("proposal-space:"+p.SpaceName, l.Layout)(gtx)
		})
	})
}

func (u *ShipView) ProposalTag(gtx layout.Context, id string, yours bool) layout.Dimensions {
	text := "proposed"
	if yours {
		text = "yours"
	}
	return kit.LabelledBox(id+":"+text, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)(gtx)
}

func (u *ShipView) ChangedRowBar(gtx layout.Context, yours bool, w layout.Widget) layout.Dimensions {
	return w(gtx)
}

func (u *ShipView) ProposalRowLines(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, effect bool) []layout.FlexChild {
	pv := u.ShipProposalWin()
	id := ch.Key
	proposed, yours := uiview.ValueYours(it)
	words := uiview.SettingWords{}
	{
		var w uiview.SettingRowWidgets
		words = *w.WordsFor(ch)
	}
	useIt, ask, useThis, again := pv.Link("use-it:"+id), pv.Link("ask:"+id), pv.Link("use-this:"+id), pv.Link("again:"+id)
	if useIt.Clicked(gtx) && yours {
		u.editProposalValue(card, it, ch, proposed)
	}
	newer, hasNewer := it.Newer[core.ChangeParamValue]
	if useThis.Clicked(gtx) && hasNewer {
		u.Sink().Push(core.TakeNewer{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue})
	}
	if ask.Clicked(gtx) {
		u.AskConcierge("About " + words.Place + " › " + words.Label + " (" + words.Old + " → " + words.Now + ", in your proposal): ")
	}
	if again.Clicked(gtx) {
		u.Sink().Push(core.ReadCardAgain{CardID: card.ID})
	}
	line := func(lid, text string, ink kit.Colour, link *widget.Clickable, linkID, linkText string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return u.Area(lid, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
							l.MaxLines = 3
							return l.Layout(gtx)
						})(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if link == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.QuietLink(gtx, link, linkID, linkText)
						})
					}),
				)
			})
		})
	}
	var out []layout.FlexChild
	since, changed := it.ChangedSince()
	switch {
	case it.Problem != "":
		out = append(out, line("proposal-problem:"+id, uiview.UpperFirst(it.Problem), theme.Danger, nil, "", ""))
	case changed:
		out = append(out, line("proposal-since:"+id, "changed since the proposal: now "+since, theme.Danger, again, "btn:read-again-row:"+id, "Read Again"))
	case hasNewer:
		out = append(out, line("proposal-newer:"+id, "the Concierge proposed something else: "+uiview.ChangeValueLabel(ch, newer)+" · your value stays", theme.TextDim, useThis, "btn:use-this:"+id, "Use This"))
	case words.Yours != "":
		out = append(out, line("proposal-yours-stays:"+id, words.Yours, theme.TextDim, nil, "", ""))
	case yours && (it.ByUser || it.Param(proposalAddedParam) == "true"):
		out = append(out, line("proposal-yours:"+id, addedByYouLine, theme.TextDim, useIt, "btn:use-it:"+id, "Take It Out"))
	case yours:
		was := uiview.ChangeValueLabel(ch, proposed)
		use := "Use " + was
		if len([]rune(was)) > 16 {
			use = "Use It"
		}
		out = append(out, line("proposal-yours:"+id, u.CardCallee(card)+" proposed "+was, theme.TextDim, useIt, "btn:use-it:"+id, use))
	case words.Loosens != "":
		lets := strings.TrimPrefix(words.Loosens, "⚠ loosens · ")
		out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, u.Area("proposal-loosens:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, uiview.UpperFirst(lets))
				l.MaxLines = 3
				return l.Layout(gtx)
			}))
		}))
	case words.Tightens != "":
		out = append(out, line("proposal-tightens:"+id, words.Tightens, theme.TextDim, nil, "", ""))
	case effect && ch.Effect != "":
		out = append(out, line("proposal-effect:"+id, ch.Effect, theme.TextDim, nil, "", ""))
	}
	return out
}

func (u *ShipView) ProposalWhy(ch core.SettingChange) string {
	if ch.Why == "" {
		return ""
	}
	var w uiview.SettingRowWidgets
	return w.WordsFor(ch).Why
}

func (u *ShipView) ProposalAskAbout(ch core.SettingChange) {
	var w uiview.SettingRowWidgets
	words := w.WordsFor(ch)
	u.AskConcierge("About " + words.Place + " › " + words.Label + " (" + words.Old + " → " + words.Now + ", in your proposal): ")
}

func (u *ShipView) AppProposalRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, w layout.Widget) layout.Dimensions {
	ch, _ := core.SettingChangeOf(it)
	_, yours := uiview.ValueYours(it)
	lines := u.ProposalRowLines(gtx, card, it, ch, true)
	return u.Area("proposal-row:"+ch.Key, func(gtx layout.Context) layout.Dimensions {
		return u.ChangedRowBar(gtx, yours, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Flexed(1, w),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.ProposalTag(gtx, "proposal-tag:"+ch.Key, yours)
							})
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
				kit.Vspace(6),
			)
		})
	})(gtx)
}

func (u *ShipView) ProposalFoot(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	return layout.Inset{Left: 16, Right: 16, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, u.ShipSettingsClose(), "btn:settings-close", "Close", false)
			}),
		)
	})
}

func (u *ShipView) ProposalAnswered(now time.Time) (r asksheet.Result, panes []core.ID, ok bool) {
	pv := u.ShipProposalWin()
	if pv.Answered == "" {
		return r, nil, false
	}
	card, found := u.State().Card(pv.Answered)
	if !found || card.Open() {
		return r, nil, false
	}
	return u.ProposalResult(card, "proposal-answered", now)
}

func (u *ShipView) ProposalResult(card core.ApprovalCard, id string, now time.Time) (r asksheet.Result, panes []core.ID, ok bool) {
	r.ID = id
	switch {
	case card.Running():
		r.Mark, r.What = asksheet.ResultNone, u.CardTitle(card)
		return r, nil, true
	case card.State != core.CardDone:
		return r, nil, false
	case card.Undone:
		r.Mark, r.What = asksheet.ResultNo, u.ProposalDoneWords(card, now)+"."
		return r, nil, true
	case !u.ProposalDone(card):
		r.Mark, r.What = asksheet.ResultFailed, u.CardTitle(card)+"."
		return r, nil, true
	}
	r.What = proposalDoneWhat(card) + "."
	panes, names := u.proposalRestarts(card)
	switch len(panes) {
	case 0:
	case 1:
		r.Line = names[0] + " keeps the old until it restarts."
		r.Next = []asksheet.Action{{ID: "restart", Label: "Restart " + strings.SplitN(names[0], " in ", 2)[0]}}
	default:
		r.Line = strconv.Itoa(len(panes)) + " running agents keep the old until they restart."
		r.Next = []asksheet.Action{{ID: "restart", Label: "Restart " + strconv.Itoa(len(panes)) + " Agents"}}
	}
	if card.ProposalUndoable(now) {
		r.Undo = true
		u.WakeAt(card.Until)
	}
	return r, panes, true
}

func (u *ShipView) UndoAnsweredProposal(now time.Time) bool {
	pv := u.ShipProposalWin()
	card, ok := u.State().Card(pv.Answered)
	if pv.Answered == "" || !ok || !card.ProposalUndoable(now) {
		return false
	}
	u.Sink().Push(core.UndoProposal{CardID: card.ID, At: now})
	return true
}

func proposalDoneWhat(card core.ApprovalCard) string {
	var names []string
	settings := 0
	for _, it := range card.Items {
		if it.Off || it.Result != core.ResultDone {
			continue
		}
		if core.ProposesSpace(it) {
			names = append(names, it.Param(core.UseParamName))
			settings += len(core.NewSpaceSettings(it))
		}
	}
	what := "Changed " + proposalChangeCounts(card)
	switch {
	case len(names) == 1:
		what = "Added " + names[0]
	case len(names) > 1:
		what = "Added " + kit.Plural(len(names), "space", "spaces")
	}
	if len(names) > 0 {
		settings += len(card.SettingChanges())
		if settings > 0 {
			what += ", with " + kit.Plural(settings, "setting", "settings")
		}
	}
	if it, ok := teamCommitDone(card); ok {
		what += " · " + teamCommitDoneWords(it)
	}
	return what
}

func (u *ShipView) proposalRestarts(card core.ApprovalCard) (panes []core.ID, names []string) {
	seen := map[core.ID]bool{}
	st := u.Live()
	for _, ch := range card.SettingChanges() {
		if ch.ThisMac() {
			continue
		}
		r, ok := spacesettings.Find(ch.Key)
		if !ok {
			continue
		}
		if e := r.EffectOf(ch.Old, ch.Value); e != spacesettings.NewAgents && e != spacesettings.NewConversation {
			continue
		}
		sp, ok := st.Space(ch.SpaceID)
		if !ok {
			continue
		}
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, pn := range t.Panes {
					if pn.Kind != core.PaneAgent || seen[pn.ID] {
						continue
					}
					seen[pn.ID] = true
					name := "the agent"
					if ag, ok := st.AgentForPane(pn.ID); ok && ag.Name != "" {
						name = ag.Name
					}
					panes, names = append(panes, pn.ID), append(names, name+" in "+wt.DisplayName())
				}
			}
		}
	}
	return panes, names
}

func (u *ShipView) FirstProposalPage(card core.ApprovalCard, space core.ID, tab uiview.SpaceTab) bool {
	for _, p := range u.ProposalPages(card) {
		if p.Space == space {
			return p.Tab == tab
		}
	}
	return false
}

func (u *ShipView) GetsView(gtx layout.Context, space string, now, after spacesettings.Tldr, fresh bool) layout.Dimensions {
	col := func(id, title, mark string, ink kit.Colour, was, will []spacesettings.TldrItem) layout.FlexChild {
		has := func(items []spacesettings.TldrItem, text string) bool {
			for _, it := range items {
				if it.Text == text {
					return true
				}
			}
			return false
		}
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, ink, mark+" "+title).Layout), kit.Vspace(4)}
			for _, it := range will {
				text, c := it.Text, theme.Text
				if !fresh && !has(was, it.Text) {
					text, c = "+ "+it.Text, uiview.SbGreen()
				}
				children = append(children, layout.Rigid(u.Area("proposal-gets:"+id+":"+it.Text, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, c, text)
					l.MaxLines = 2
					return layout.Inset{Bottom: 4}.Layout(gtx, l.Layout)
				})))
			}
			for _, it := range was {
				if has(will, it.Text) {
					continue
				}
				children = append(children, layout.Rigid(u.Area("proposal-gets-lost:"+id+":"+it.Text, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 4}.Layout(gtx, u.Struck(it.Text, theme.Danger))
				})))
			}
			if len(will) == 0 && len(was) == 0 {
				children = append(children, layout.Rigid(u.NoteColour("Nothing", theme.TextDim)))
			}
			return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	}
	title, sub := "What agents in "+space+" get", "after you approve, the changes marked"
	if fresh {
		title, sub = "What agents in "+space+" will get", "once you approve"
	}
	return u.Area("proposal-gets", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
					kit.Hspace(8),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CodeBox(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						col("can", "Can", "✓", uiview.SbGreen(), now.Can, after.Can),
						col("asks", "Asks you first", "?", uiview.SbAmber(), now.Asks, after.Asks),
						col("cant", "Can't", "✕", theme.Danger, now.Cant, after.Cant),
					)
				})
			}),
		)
	})(gtx)
}

func (u *ShipView) CompareView(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	at := u.ShownPageKey()
	var rows []core.ApprovalItem
	var page uiview.ProposalPage
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off {
			continue
		}
		if p := PageOfChange(ch); p.Key() == at {
			rows, page = append(rows, it), p
		}
	}
	all := 0
	if page.Space == "" {
		for _, r := range appsettings.Rows {
			if PageOfChange(core.SettingChange{Key: r.Key}).Page == page.Page {
				all++
			}
		}
	} else {
		for _, r := range spacesettings.Rows {
			if r.Page() == uiview.SpaceTabName(page.Tab) {
				all++
			}
		}
	}
	same := max(0, all-len(rows))
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "Now").Layout),
			layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "After you approve").Layout),
		)
	}
	children := []layout.FlexChild{layout.Rigid(u.Area("proposal-compare-head", head)), kit.Vspace(6), layout.Rigid(kit.Hline(theme.Border))}
	for _, it := range rows {
		ch, _ := core.SettingChangeOf(it)
		var w uiview.SettingRowWidgets
		words := *w.WordsFor(ch)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, u.Area("compare-row:"+ch.Key, func(gtx layout.Context) layout.Dimensions {
				side := func(value string, after bool) layout.Widget {
					return func(gtx layout.Context) layout.Dimensions {
						lines := []layout.FlexChild{
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, words.Label).Layout),
							kit.Vspace(3),
						}
						if after {
							lines = append(lines, layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, value).Layout))
							if words.Loosens != "" {
								lines = append(lines, kit.Vspace(3), layout.Rigid(u.NoteColour(words.Loosens, theme.Batch)))
							}
							if ch.Effect != "" {
								lines = append(lines, kit.Vspace(3), layout.Rigid(u.NoteColour(ch.Effect, theme.TextDim)))
							}
							if words.Why != "" {
								lines = append(lines, kit.Vspace(3), layout.Rigid(u.NoteColour(words.Why, theme.TextDim)))
							}
						} else {
							lines = append(lines, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, value).Layout))
						}
						return layout.Inset{Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
						})
					}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, side(words.Old, false)),
					layout.Flexed(1, side(words.Now, true)),
				)
			}))
		}), layout.Rigid(kit.Hline(theme.Border)))
	}
	if same > 0 {
		children = append(children, kit.Vspace(10), layout.Rigid(u.Area("compare-fold", u.NoteColour("› "+kit.Plural(same, "row", "rows")+" on this page unchanged · Compare off shows them", theme.TextDim))))
	}
	title := page.Name
	if page.Space == "" {
		title += " · This Mac"
	}
	return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{
			layout.Rigid(u.Area("settings-compare-title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
			kit.Vspace(12),
		}, children...)...)
	})
}

func (u *ShipView) PageInProposal(card core.ApprovalCard) bool {
	at := u.ShownPageKey()
	for _, p := range u.ProposalPages(card) {
		if p.Key() == at {
			return true
		}
	}
	return false
}
