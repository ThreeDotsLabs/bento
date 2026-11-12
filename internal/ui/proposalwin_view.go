package ui

import (
	"image"
	"reflect"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) besideColumn(gtx layout.Context) (image.Rectangle, bool) {
	if !u.inProposal || !u.docks.shown(twConcierge) {
		return image.Rectangle{}, false
	}
	s := u.sideOf(twConcierge)
	if !s.inRow(u) {
		return image.Rectangle{}, false
	}
	width := s.shownW + gtx.Dp(theme.DragHandleHit)
	if s.hasStrip(u) {
		width += gtx.Dp(theme.StripWidth)
	}
	size := gtx.Constraints.Max
	if s.right {
		return image.Rect(size.X-width, u.bodyTop, size.X, size.Y), true
	}
	return image.Rect(0, u.bodyTop, width, size.Y), true
}

func (u *UI) proposalKeys(gtx layout.Context, card core.ApprovalCard) {
	s := &u.settings
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameDownArrow, Required: key.ModCtrl | key.ModShortcut},
			key.Filter{Focus: &s.find.ed, Name: key.NameDownArrow, Required: key.ModCtrl | key.ModShortcut},
			key.Filter{Name: key.NameReturn, Required: key.ModShortcut},
			key.Filter{Focus: &s.find.ed, Name: key.NameReturn, Required: key.ModShortcut},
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

func (u *UI) nextProposalPage(card core.ApprovalCard) {
	pages := u.proposalPages(card)
	if len(pages) == 0 {
		return
	}
	at := u.shownPageKey()
	next := 0
	for i, p := range pages {
		if p.key() == at {
			next = (i + 1) % len(pages)
		}
	}
	u.showProposalPage(pages[next])
}

func (u *UI) approveProposal(card core.ApprovalCard, gtx layout.Context) {
	if card.Blocked() != "" || u.proposalDeaf(card, gtx.Now) {
		return
	}
	u.sink.Push(core.ApproveCard{CardID: card.ID, At: gtx.Now})
	u.settings.win.proposal = proposalWin{}
	u.closeDialog()
}

func (u *UI) proposalInput(gtx layout.Context, card core.ApprovalCard) {
	pv := &u.settings.win.proposal
	if pv.compareBtn.Clicked(gtx) {
		pv.compare = !pv.compare
	}
	if pv.onlyBtn.Clicked(gtx) {
		pv.only = !pv.only
	}
	if pv.readAgain.Clicked(gtx) {
		u.sink.Push(core.ReadCardAgain{CardID: card.ID})
	}
	if pv.showNewer.Clicked(gtx) && u.cardHoldsOlder(card) {
		u.showHeldProposal(gtx, card)
	}
	if pv.askRefused.Clicked(gtx) && pv.refusedAsk != "" {
		u.askConcierge(pv.refusedAsk)
	}
	if pv.discard.Clicked(gtx) {
		u.sink.Push(core.RejectCard{CardID: card.ID, At: gtx.Now})
		pv.card = ""
		u.closeDialog()
		return
	}
	if pv.revise.Clicked(gtx) && u.reviseIsNote(card) && !card.Revising() {
		u.showConcierge()
		u.noteOnCard(gtx, card)
	}
	if pv.approve.Clicked(gtx) {
		u.approveProposal(card, gtx)
		return
	}
	for i, p := range u.proposalPages(card) {
		if i < len(pv.pageBtns) && pv.pageBtns[i].Clicked(gtx) {
			u.showProposalPage(p)
		}
	}
	pins := u.proposalPins(card)
	shown, more := pins.Shown()
	for _, l := range shown {
		if c := pv.pins[l.Item]; c != nil && c.Clicked(gtx) {
			u.landOnProposalRow(card, l.Item)
		}
	}
	if pv.more.Clicked(gtx) && more > 0 {
		u.landOnProposalRow(card, pins.Loose[len(shown)].Item)
	}
	if pv.seen == nil {
		pv.seen = map[string]bool{}
	}
	pv.seen[u.shownPageKey()] = true
}

func (u *UI) landOnProposalRow(card core.ApprovalCard, item core.ID) {
	it, ok := card.Item(item)
	if !ok {
		return
	}
	if core.ProposesSpace(it) {
		u.showProposalPage(u.proposalPageOfSpace(it))
		return
	}
	ch, ok := core.SettingChangeOf(it)
	if !ok {
		return
	}
	p := pageOfChange(ch)
	u.showProposalPage(p)
	if p.space == "" {
		u.settings.win.proposal.landApp = ch.Key
	} else {
		u.settings.win.jump = spaceJump{pending: true, space: p.space, tab: p.tab, key: ch.Key}
	}
}

func proposalCounts(card core.ApprovalCard) string {
	out := proposalChangeCounts(card)
	if n := teamCommits(card); n > 0 {
		out += " · " + plural(n, "commit", "commits")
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
		out := plural(len(spaces), "new space", "new spaces")
		if n > 0 {
			out += " · " + plural(n, "setting", "settings")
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
	return plural(len(changes), "setting", "settings") + " in " + strings.Join(where, ", ")
}

func (u *UI) proposalBand(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	pv := &u.settings.win.proposal
	toggle := func(c *widget.Clickable, id, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.settingsChip(gtx, c, id, label, on)
			})
		})
	}
	band := func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRect(gtx, gtx.Constraints.Min, theme.WarnTint)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 16, Right: 16, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "Proposal from the Concierge").Layout),
						hspace(8),
						layout.Flexed(1, u.area("proposal-band", func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, proposalCounts(card)+" · nothing changes until you approve · your edits join it")
							l.MaxLines = 2
							return l.Layout(gtx)
						})),
						toggle(&pv.compareBtn, "proposal-compare", "Compare", pv.compare),
						toggle(&pv.onlyBtn, "proposal-only", "Show Only Changes", pv.only),
					)
				})
			},
		)
	}
	children := []layout.FlexChild{layout.Rigid(band)}
	if pins := u.proposalPins(card); !pins.Empty() {
		children = append(children, layout.Rigid(hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.proposalPinned(gtx, pins)
		}))
	}
	if pv.refused != "" {
		children = append(children, layout.Rigid(hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area("proposal-refused", func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, pv.refused)
						l.MaxLines = 2
						return l.Layout(gtx)
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if pv.refusedAsk == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &pv.askRefused, "btn:proposal-ask-refused", "Ask the Concierge")
						})
					}),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) proposalPinned(gtx layout.Context, pins core.ProposalPins) layout.Dimensions {
	pv := &u.settings.win.proposal
	if pv.pins == nil {
		pv.pins = map[core.ID]*widget.Clickable{}
	}
	shown, more := pins.Shown()
	var lines []layout.FlexChild
	for i, g := range pins.Gets {
		g := g
		lines = append(lines, layout.Rigid(u.area("proposal-gets-line:"+strconv.Itoa(i), func(gtx layout.Context) layout.Dimensions { return u.getsLine(gtx, g) })))
	}
	for _, l := range shown {
		l := l
		c := pv.pins[l.Item]
		if c == nil {
			c = &widget.Clickable{}
			pv.pins[l.Item] = c
		}
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lb := u.label(theme.FontUI, theme.TextSizeSmall, theme.Batch, u.pinText(gtx, l))
						lb.MaxLines = 1
						return u.area("proposal-pin:"+string(l.Item), lb.Layout)(gtx)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, c, "proposal-pin-go:"+string(l.Item), "↓")
					}),
				)
			})
		}))
	}
	if more > 0 {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &pv.more, "proposal-pins-more", "and "+strconv.Itoa(more)+" more ↓")
			})
		}))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.Bg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 7}.Layout(gtx, u.area("proposal-pins", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}))
		},
	)
}

func (u *UI) proposalWaitsBar(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	pv := &u.settings.win.proposal
	if pv.review.Clicked(gtx) {
		u.reviewInSettings(card)
	}
	pages := u.proposalPages(card)
	n := len(card.SettingChanges())
	what := plural(n, "change", "changes")
	if len(proposedSpaces(card)) > 0 || teamCommits(card) > 0 {
		what = proposalCounts(card)
	} else if len(pages) == 1 {
		what += " in " + pages[0].name
		if pages[0].space == "" {
			what += " (This Mac)"
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.WarnTint)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 16, Right: 16, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "The Concierge's proposal waits").Layout),
					hspace(8),
					layout.Flexed(1, u.area("proposal-waits", func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, what+" · what you see here is how things are now")
						l.MaxLines = 2
						return l.Layout(gtx)
					})),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.smallButton(gtx, &pv.review, "btn:proposal-review", "Review", true)
					}),
				)
			})
		},
	)
}

func (u *UI) proposalNavRow(gtx layout.Context, p proposalPage, i int) layout.Dimensions {
	pv := &u.settings.win.proposal
	for len(pv.pageBtns) <= i {
		pv.pageBtns = append(pv.pageBtns, widget.Clickable{})
	}
	on := u.shownPageKey() == p.key()
	name, left := p.name, unit.Dp(16)
	if p.under() {
		name, left = p.short, 38
	}
	return u.clickRow(gtx, &pv.pageBtns[i], "proposal-page:"+p.key(), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			mark, ink := plural(p.n, "change", "changes"), sbAmber()
			if p.commit != "" {
				mark = plural(p.n, "file", "files")
			}
			if pv.seen[p.key()] && !on {
				mark, ink = "✓", sbGreen()
			}
			if p.fresh && p.n == 0 && !(pv.seen[p.key()] && !on) {
				mark = ""
			}
			room := gtx.Constraints.Max.X
			if mark != "" {
				room -= u.textWidth(gtx, theme.FontUIMedium, theme.TextSizeSmall, mark) + gtx.Dp(6)
			}
			tag := func(gtx layout.Context) layout.Dimensions {
				return u.area("proposal-page-new:"+p.key(), func(gtx layout.Context) layout.Dimensions { return u.cardTag(gtx, "new", theme.Accent) })(gtx)
			}
			if p.fresh {
				g := gtx
				g.Constraints.Min = image.Point{}
				m := op.Record(gtx.Ops)
				room -= tag(g).Size.X
				m.Stop()
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = max(0, min(gtx.Constraints.Max.X, room))
					l := u.label(theme.FontUI, theme.TextSize, theme.Text, name)
					l.MaxLines = 1
					return u.area("proposal-page-name:"+p.key(), l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !p.fresh {
						return layout.Dimensions{}
					}
					return tag(gtx)
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				hspace(6),
				layout.Rigid(u.area("proposal-page-mark:"+p.key(), u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, mark).Layout)),
			)
		})
	})
}

func (u *UI) proposalNavHead(gtx layout.Context, p proposalPage) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.MenuRowHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, p.spaceName)
			l.MaxLines = 1
			return u.area("proposal-space:"+p.spaceName, l.Layout)(gtx)
		})
	})
}

func (u *UI) proposalTag(gtx layout.Context, id string, yours bool) layout.Dimensions {
	text, ink, part := "Proposed", sbAmber(), "proposed"
	if yours {
		text, ink, part = "Yours", sourceInk(spacesettings.You), "yours"
	}
	return labelledBox(id+":"+part, func(gtx layout.Context) layout.Dimensions {
		r := gtx.Dp(9)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.strokeRoundRect(gtx, gtx.Constraints.Min, ink, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 7, Right: 7, Top: 1, Bottom: 1}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, text).Layout)
			},
		)
	})(gtx)
}

func (u *UI) changedRowBar(gtx layout.Context, yours bool, w layout.Widget) layout.Dimensions {
	ink := sbAmber()
	if yours {
		ink = sourceInk(spacesettings.You)
	}
	pad := gtx.Dp(10)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Max.X = max(0, gtx.Constraints.Max.X-pad)
	g.Constraints.Min.X = max(0, gtx.Constraints.Min.X-pad)
	off := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	dims := w(g)
	off.Pop()
	call := m.Stop()
	fillRectAt(gtx, image.Rect(0, gtx.Dp(6), gtx.Dp(3), dims.Size.Y-gtx.Dp(6)), ink)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(dims.Size.X+pad, dims.Size.Y), Baseline: dims.Baseline}
}

func (u *UI) proposalRowLines(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, effect bool) []layout.FlexChild {
	pv := &u.settings.win.proposal
	id := ch.Key
	proposed, yours := valueYours(it)
	words := settingWords{}
	{
		var w settingRowWidgets
		words = *w.wordsFor(ch)
	}
	useIt, ask, useThis, again := pv.link("use-it:"+id), pv.link("ask:"+id), pv.link("use-this:"+id), pv.link("again:"+id)
	if useIt.Clicked(gtx) && yours {
		u.editProposalValue(card, it, ch, proposed)
	}
	newer, hasNewer := it.Newer[core.ChangeParamValue]
	if useThis.Clicked(gtx) && hasNewer {
		u.sink.Push(core.TakeNewer{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue})
	}
	if ask.Clicked(gtx) {
		u.askConcierge("About " + words.place + " › " + words.label + " (" + words.old + " → " + words.now + ", in your proposal): ")
	}
	if again.Clicked(gtx) {
		u.sink.Push(core.ReadCardAgain{CardID: card.ID})
	}
	line := func(lid, text string, ink colour, link *widget.Clickable, linkID, linkText string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area(lid, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
						l.MaxLines = 3
						return l.Layout(gtx)
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if link == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.quietLink(gtx, link, linkID, linkText)
						})
					}),
				)
			})
		})
	}
	out := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area("proposal-old:"+id, u.struck(words.old, theme.TextDim))),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "  now · "+words.now+" after you approve")
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
			)
		})
	})}
	switch {
	case words.loosens != "":
		out = append(out, line("proposal-loosens:"+id, words.loosens, theme.Batch, nil, "", ""))
	case words.tightens != "":
		out = append(out, line("proposal-tightens:"+id, words.tightens, theme.PROpen, nil, "", ""))
	}
	if effect && ch.Effect != "" {
		out = append(out, line("proposal-effect:"+id, ch.Effect, theme.TextDim, nil, "", ""))
	}
	if words.yours != "" {
		out = append(out, line("proposal-yours-stays:"+id, words.yours, sourceInk(spacesettings.You), nil, "", ""))
	}
	switch {
	case yours && (it.ByUser || it.Param(proposalAddedParam) == "true"):
		out = append(out, line("proposal-yours:"+id, addedByYouLine, sourceInk(spacesettings.You), useIt, "btn:use-it:"+id, "Take It Out"))
	case yours:
		out = append(out, line("proposal-yours:"+id, "yours · the Concierge proposed "+changeValueLabel(ch, proposed), sourceInk(spacesettings.You), useIt, "btn:use-it:"+id, "Use It"))
	case ch.Why != "":
		out = append(out, line("proposal-why:"+id, words.why, theme.TextDim, ask, "btn:ask-about:"+id, "Ask About This…"))
	default:
		out = append(out, line("proposal-ask:"+id, "", theme.TextDim, ask, "btn:ask-about:"+id, "Ask About This…"))
	}
	if hasNewer {
		out = append(out, line("proposal-newer:"+id, "the Concierge proposed something else: "+changeValueLabel(ch, newer)+" · your value stays", theme.TextDim, useThis, "btn:use-this:"+id, "Use This"))
	}
	if since, ok := it.ChangedSince(); ok {
		out = append(out, line("proposal-since:"+id, "changed since the proposal: now "+since, theme.Danger, again, "btn:read-again-row:"+id, "Read Again"))
	}
	if it.Problem != "" {
		out = append(out, line("proposal-problem:"+id, upperFirst(it.Problem), theme.Danger, nil, "", ""))
	}
	return out
}

func (u *UI) appProposalMarks(b *pageRows) map[int]core.ApprovalItem {
	card, ok := u.shownProposal()
	if !ok {
		return nil
	}
	var out map[int]core.ApprovalItem
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || !ch.ThisMac() {
			continue
		}
		r, ok := appsettings.Find(ch.Key)
		if !ok || pageOfChange(ch).page != b.page {
			continue
		}
		row := -1
		for _, want := range []string{r.Label, r.Group} {
			for _, e := range b.entries {
				if want != "" && e.label == want && row < 0 {
					row = e.row
				}
			}
		}
		if row < 0 {
			continue
		}
		if out == nil {
			out = map[int]core.ApprovalItem{}
		}
		out[row] = it
	}
	return out
}

func (u *UI) appProposalRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, w layout.Widget) layout.Dimensions {
	ch, _ := core.SettingChangeOf(it)
	_, yours := valueYours(it)
	lines := u.proposalRowLines(gtx, card, it, ch, true)
	return u.area("proposal-row:"+ch.Key, func(gtx layout.Context) layout.Dimensions {
		return u.changedRowBar(gtx, yours, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Flexed(1, w),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.proposalTag(gtx, "proposal-tag:"+ch.Key, yours)
							})
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
				vspace(6),
			)
		})
	})(gtx)
}

func (u *UI) proposalFoot(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	pv := &u.settings.win.proposal
	text, ink := u.proposalCost(card), theme.TextDim
	blocked := card.Blocked()
	held := u.cardHoldsOlder(card)
	switch {
	case held:
		text = showFirst(card)
	case blocked != "":
		text, ink = blockerWords(card), theme.Danger
	}
	btn := func(c *widget.Clickable, id, label string, primary bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, c, id, label, primary)
			})
		})
	}
	children := []layout.FlexChild{layout.Flexed(1, u.area("proposal-foot", func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, text)
		l.MaxLines = 2
		return l.Layout(gtx)
	}))}
	if card.Stale != "" {
		children = append(children, btn(&pv.readAgain, "btn:proposal-read-again", "Read Again", blocked != "" && !held))
	}
	if u.reviseIsNote(card) && !card.Revising() {
		children = append(children, btn(&pv.revise, "btn:proposal-revise", "Revise…", false))
	}
	children = append(children, btn(&pv.discard, "btn:proposal-discard", "Discard", false))
	if held {
		children = append(children, btn(&pv.showNewer, "btn:proposal-show-newer", "Show Proposal "+strconv.Itoa(card.Proposal), true))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if blocked != "" || held {
				why := upperFirst(blocked)
				if held {
					why = "A newer proposal arrived: Show Proposal " + strconv.Itoa(card.Proposal) + " first"
				}
				return u.disabledButton(gtx, "btn:proposal-approve", card.ActionLabel(), why)
			}
			return u.button(gtx, &pv.approve, "btn:proposal-approve", card.ActionLabel(), true)
		})
	}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 6}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "⌘↩").Layout)
	}))
	return layout.Inset{Left: 16, Right: 16, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *UI) proposalCost(card core.ApprovalCard) string {
	cost := u.proposalWriteCost(card)
	if it, ok := card.TeamCommitRow(); ok && !it.Off {
		cost += " · then commits " + core.TeamFile + " on " + cmpOr(it.Step.Team.Branch, "its branch") + " in " + it.Step.Team.SpaceName + "; nothing is pushed"
	}
	return cost
}

func (u *UI) proposalWriteCost(card core.ApprovalCard) string {
	if len(proposedSpaces(card)) > 0 {
		return "Nothing is made until you approve · a step that fails stops the list; what is done stays"
	}
	restarts := map[core.ID]bool{}
	st := u.live()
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
					if pn.Kind == core.PaneAgent {
						restarts[pn.ID] = true
					}
				}
			}
		}
	}
	if n := len(restarts); n > 0 {
		return plural(n, "running agent needs", "running agents need") + " a restart after · it waits for their turns to end"
	}
	if !card.ProposalUndoes() {
		return "Applies at once after you approve"
	}
	return "Applies at once after you approve · Undo for " + strconv.Itoa(int(core.ProposalUndoFor.Seconds())) + " s"
}

func (u *UI) proposalGets(p *spacePage) (now, after spacesettings.Tldr, ok bool) {
	live := u.liveSettingsOf(p.sp)
	if live == nil {
		return now, after, false
	}
	in := u.tldrIn(p)
	after = spacesettings.ReadTldr(in)
	pv := &u.settings.win.proposal
	if pv.gets == nil {
		pv.gets = map[core.ID]spacesettings.Tldr{}
	}
	if pv.ov.fresh[p.sp.ID] {
		pv.gets[p.sp.ID] = after
		return spacesettings.Tldr{}, after, true
	}
	if sp, found := u.live().Space(p.sp.ID); found {
		in.Sandbox = sp.Sandbox
	}
	in.Values = live
	now = spacesettings.ReadTldr(in)
	if reflect.DeepEqual(now, after) {
		return now, after, false
	}
	pv.gets[p.sp.ID] = after
	return now, after, true
}

func (u *UI) firstProposalPage(card core.ApprovalCard, space core.ID, tab spaceTab) bool {
	for _, p := range u.proposalPages(card) {
		if p.space == space {
			return p.tab == tab
		}
	}
	return false
}

func (u *UI) getsView(gtx layout.Context, space string, now, after spacesettings.Tldr, fresh bool) layout.Dimensions {
	col := func(id, title, mark string, ink colour, was, will []spacesettings.TldrItem) layout.FlexChild {
		has := func(items []spacesettings.TldrItem, text string) bool {
			for _, it := range items {
				if it.Text == text {
					return true
				}
			}
			return false
		}
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, ink, mark+" "+title).Layout), vspace(4)}
			for _, it := range will {
				text, c := it.Text, theme.Text
				if !fresh && !has(was, it.Text) {
					text, c = "+ "+it.Text, sbGreen()
				}
				children = append(children, layout.Rigid(u.area("proposal-gets:"+id+":"+it.Text, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, c, text)
					l.MaxLines = 2
					return layout.Inset{Bottom: 4}.Layout(gtx, l.Layout)
				})))
			}
			for _, it := range was {
				if has(will, it.Text) {
					continue
				}
				children = append(children, layout.Rigid(u.area("proposal-gets-lost:"+id+":"+it.Text, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 4}.Layout(gtx, u.struck(it.Text, theme.Danger))
				})))
			}
			if len(will) == 0 && len(was) == 0 {
				children = append(children, layout.Rigid(u.noteColour("Nothing", theme.TextDim)))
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
	return u.area("proposal-gets", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
					hspace(8),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
				)
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.codeBox(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						col("can", "Can", "✓", sbGreen(), now.Can, after.Can),
						col("asks", "Asks you first", "?", sbAmber(), now.Asks, after.Asks),
						col("cant", "Can't", "✕", theme.Danger, now.Cant, after.Cant),
					)
				})
			}),
		)
	})(gtx)
}

func (u *UI) compareView(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	at := u.shownPageKey()
	var rows []core.ApprovalItem
	var page proposalPage
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off {
			continue
		}
		if p := pageOfChange(ch); p.key() == at {
			rows, page = append(rows, it), p
		}
	}
	all := 0
	if page.space == "" {
		for _, r := range appsettings.Rows {
			if pageOfChange(core.SettingChange{Key: r.Key}).page == page.page {
				all++
			}
		}
	} else {
		for _, r := range spacesettings.Rows {
			if r.Page() == spaceTabName(page.tab) {
				all++
			}
		}
	}
	same := max(0, all-len(rows))
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "Now").Layout),
			layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "After you approve").Layout),
		)
	}
	children := []layout.FlexChild{layout.Rigid(u.area("proposal-compare-head", head)), vspace(6), layout.Rigid(hline(theme.Border))}
	for _, it := range rows {
		ch, _ := core.SettingChangeOf(it)
		var w settingRowWidgets
		words := *w.wordsFor(ch)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, u.area("compare-row:"+ch.Key, func(gtx layout.Context) layout.Dimensions {
				side := func(value string, after bool) layout.Widget {
					return func(gtx layout.Context) layout.Dimensions {
						lines := []layout.FlexChild{
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, words.label).Layout),
							vspace(3),
						}
						if after {
							lines = append(lines, layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, value).Layout))
							if words.loosens != "" {
								lines = append(lines, vspace(3), layout.Rigid(u.noteColour(words.loosens, theme.Batch)))
							}
							if ch.Effect != "" {
								lines = append(lines, vspace(3), layout.Rigid(u.noteColour(ch.Effect, theme.TextDim)))
							}
							if words.why != "" {
								lines = append(lines, vspace(3), layout.Rigid(u.noteColour(words.why, theme.TextDim)))
							}
						} else {
							lines = append(lines, layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, value).Layout))
						}
						return layout.Inset{Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
						})
					}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, side(words.old, false)),
					layout.Flexed(1, side(words.now, true)),
				)
			}))
		}), layout.Rigid(hline(theme.Border)))
	}
	if same > 0 {
		children = append(children, vspace(10), layout.Rigid(u.area("compare-fold", u.noteColour("› "+plural(same, "row", "rows")+" on this page unchanged · Compare off shows them", theme.TextDim))))
	}
	title := page.name
	if page.space == "" {
		title += " · This Mac"
	}
	return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{
			layout.Rigid(u.area("settings-compare-title", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
			vspace(12),
		}, children...)...)
	})
}

func (u *UI) pageInProposal(card core.ApprovalCard) bool {
	at := u.shownPageKey()
	for _, p := range u.proposalPages(card) {
		if p.key() == at {
			return true
		}
	}
	return false
}

func (u *UI) proposalSpacePage(p *spacePage) {
	card, ok := u.shownProposal()
	if !ok {
		return
	}
	pv := &u.settings.win.proposal
	fresh := isProposedSpace(p.sp.ID)
	if pv.only && !fresh {
		var kept []spaceItem
		for _, it := range p.items {
			if _, _, ok := u.proposalChangeAt(card, p.sp.ID, it.keys); ok {
				kept = append(kept, it)
			}
		}
		if len(kept) > 0 {
			kept[0].top = 4
		}
		p.items = kept
	}
	if !u.firstProposalPage(card, p.sp.ID, p.d.spaceTab) {
		return
	}
	now, after, ok := u.proposalGets(p)
	if !ok {
		return
	}
	name := p.sp.Name
	gets := spaceItem{top: 4, w: func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.getsView(gtx, name, now, after, fresh) })
	}}
	if fresh {
		gets.top = 22
		p.items = append(p.items, gets)
		return
	}
	if len(p.items) > 0 && p.items[0].top < 12 {
		p.items[0].top = 12
	}
	p.items = append([]spaceItem{gets}, p.items...)
}
