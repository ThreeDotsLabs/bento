package ui

import (
	"cmp"
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const startSheetWidth = 640

func (u *UI) StartState(id core.ID) *shipview.StartSheetState {
	if u.startSheets == nil {
		u.startSheets = map[core.ID]*shipview.StartSheetState{}
	}
	s, ok := u.startSheets[id]
	if !ok {
		s = &shipview.StartSheetState{}
		s.List.Axis = layout.Vertical
		s.Folder.SingleLine = true
		u.startSheets[id] = s
	}
	return s
}

func (u *UI) startSheetCard() (core.ApprovalCard, bool) {
	card, ok := u.state.CardOf(core.CallerStart)
	if !ok {
		return card, false
	}
	switch {
	case card.Open(), card.State == core.CardInterrupted:
		return card, true
	case !card.Large:
	case card.Running():
		return card, true
	case card.State == core.CardDone:
		_, failed := uiview.FirstUndone(card)
		return card, failed
	}
	return card, false
}

func (u *UI) startSheetOpen() bool {
	if u.state.StartLoad != nil || u.startAsk != nil {
		return true
	}
	_, ok := u.startSheetCard()
	return ok
}

func (u *UI) cancelStartSheet() bool {
	if u.startAsk != nil {
		u.startAsk = nil
		return true
	}
	if u.state.StartLoad != nil {
		u.sink.Push(core.CancelStartWork{At: u.now})
		return true
	}
	card, ok := u.startSheetCard()
	if !ok {
		return false
	}
	if card.Open() {
		u.sink.Push(core.CancelStartWork{At: u.now})
	} else {
		u.sink.Push(core.DismissCard{CardID: card.ID})
	}
	return true
}

func (u *UI) StartWorkFrom(link string) {
	u.startAsk = nil
	u.sink.Push(core.StartWorkFrom{Link: strings.TrimSpace(link), At: u.now})
}

type startAskState struct {
	tag           struct{}
	focused       bool
	link          widget.Editor
	start, cancel widget.Clickable
	err           string
	open          bool
}

func (u *UI) openStartAsk() {
	u.ClosePopup()
	u.startAsk = &startAskState{}
	u.startAsk.link.SingleLine, u.startAsk.link.Submit = true, true
}

func (u *UI) openLinkAsk() {
	u.openStartAsk()
	u.startAsk.open = true
}

func (u *UI) OpenLinkInBento(link string) {
	u.sink.Push(core.OpenGitHubLink{Link: strings.TrimSpace(link)})
}

func (u *UI) startAskSubmit(a *startAskState) {
	link := strings.TrimSpace(a.link.Text())
	if _, ok := core.IssueRefOf(link); !ok {
		a.err = "Not a link to an issue or pull/merge request"
		return
	}
	if a.open {
		u.startAsk = nil
		u.OpenLinkInBento(link)
		return
	}
	u.StartWorkFrom(link)
}

func (u *UI) layoutStartAsk(gtx layout.Context, a *startAskState) layout.Dimensions {
	if a.cancel.Clicked(gtx) {
		u.startAsk = nil
		return layout.Dimensions{}
	}
	if a.start.Clicked(gtx) {
		u.startAskSubmit(a)
	}
	if !a.focused {
		a.focused = true
		gtx.Execute(key.FocusCmd{Tag: &a.link})
	}
	for {
		ev, ok := a.link.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			u.startAskSubmit(a)
		case widget.ChangeEvent:
			a.err = ""
		}
	}
	u.TextField(&a.link, uiview.AreaConcierge)
	title, note, button := "Start Work from a Link", "bento reads the issue, author, and target space before starting anything.", "Read the Link"
	if a.open {
		title, note, button = "Open a Link in bento", "Opens your space's pull/merge requests in a tab, or other ones and issues read-only.", "Open"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx, u.Area("start-ask:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout))
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						border := theme.BorderLight
						if gtx.Source.Focused(&a.link) {
							border = theme.Accent
						}
						return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := material.Editor(u.Th.Theme, &a.link, "Paste an issue or pull/merge request link")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("start-ask:link", u.FieldEditor(es, kit.FieldCodeAsked))(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						text, ink := note, theme.TextDim
						if a.err != "" {
							text, ink = a.err, uiview.SbAmber()
						}
						return layout.Inset{Top: 6}.Layout(gtx, u.Area("start-ask:note", u.Label(theme.FontUI, theme.TextSizeSmall, ink, text).Layout))
					}),
				)
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startFooterFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &a.cancel, "start-ask:cancel", "Cancel", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &a.start, "start-ask:read", button, true)
					}),
				)
			})
		}),
	)
}

func (u *UI) LayoutStartSheet(gtx layout.Context) bool {
	load := u.state.StartLoad
	card, ok := u.startSheetCard()
	if load != nil || ok {
		u.startAsk = nil
	}
	ask := u.startAsk
	if load == nil {
		delete(u.startSheets, "loading")
	}
	if load == nil && !ok && ask == nil {
		return false
	}
	win := gtx.Constraints.Max
	top := gtx.Dp(asksheet.SheetTop)
	width := min(gtx.Dp(startSheetWidth), win.X-2*gtx.Dp(theme.Pad))
	height := max(win.Y-top-gtx.Dp(20), gtx.Dp(200))
	sheet := func(gtx layout.Context) layout.Dimensions {
		if ask != nil {
			return u.layoutStartAsk(gtx, ask)
		}
		if load != nil {
			return u.startLoading(gtx, *load)
		}
		if !card.Open() {
			gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Constraints.Max.X, 0), Max: image.Pt(gtx.Constraints.Max.X, min(gtx.Constraints.Max.Y, gtx.Dp(620)))}
			return u.ApprovalCard(gtx, card, true)
		}
		h := u.CardWidgets(card.ID).Home(uiview.HomeSheet)
		card, newer := u.See(gtx, h, uiview.HomeSheet, card, false)
		return u.StartCard(gtx, card, false, h, newer)
	}
	macro := op.Record(gtx.Ops)
	stack := clip.Rect{Max: win}.Push(gtx.Ops)
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	u.Area("start-sheet:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
	func() {
		defer op.Offset(image.Pt((win.X-width)/2, top)).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
		u.TabScoped(g, "start-sheet", u.Area("start-sheet", func(gtx layout.Context) layout.Dimensions {
			return u.Surface(gtx, gtx.Dp(asksheet.Radius), sheet)
		}))
	}()
	stack.Pop()
	kit.Defer(gtx, macro.Stop())
	return true
}

func (u *UI) startLoading(gtx layout.Context, load core.StartLoad) layout.Dimensions {
	s := u.StartState("loading")
	if s.Close.Clicked(gtx) || s.Cancel.Clicked(gtx) {
		u.sink.Push(core.CancelStartWork{At: gtx.Now})
	}
	u.startKeys(gtx, s, nil, func() {})
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx, u.Area("start-sheet:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Start Work on "+load.Ref).Layout))
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if load.Err != "" {
					l := u.Label(theme.FontUI, theme.TextSizeNote, uiview.SbAmber(), "bento can't start from this link: "+load.Err)
					l.MaxLines = 0
					return u.Area("start-sheet:error", l.Layout)(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.spinnerSmall(theme.TextDim)),
					kit.Hspace(8),
					layout.Rigid(u.Area("start-sheet:reading", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading the link: target space, issue, and author…").Layout)),
				)
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startFooterFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if load.Err != "" {
							return u.Button(gtx, &s.Close, "start-sheet:close", "Close", true)
						}
						return u.Button(gtx, &s.Cancel, "start-sheet:cancel", "Cancel", false)
					}),
				)
			})
		}),
	)
}

func startIDOf(card core.ApprovalCard) string {
	if card.Caller == core.CallerStart {
		return "start-sheet"
	}
	return "start:" + string(card.Caller)
}

func (u *UI) StartCard(gtx layout.Context, card core.ApprovalCard, docked bool, h *uiview.CardHome, newer core.ApprovalCard) layout.Dimensions {
	row, _ := card.StartRow()
	use, hasUse := card.UseRow()
	s := u.StartState(card.ID)
	id := startIDOf(card)
	own := card.Caller == core.CallerStart
	w := u.CardWidgets(card.ID)
	wr := u.RowOf(card, row, true)
	behind := newer.ID != ""
	start := func() {
		if card.Open() && card.Blocked() == "" && !behind && !u.Guarded(h, gtx.Now) {
			u.ApproveCard(core.ApproveCard{CardID: card.ID, At: gtx.Now})
		}
	}
	if s.Start.Clicked(gtx) {
		start()
	}
	if s.Cancel.Clicked(gtx) {
		u.sink.Push(core.CancelStartWork{At: gtx.Now})
	}
	if s.Concierge.Clicked(gtx) {
		u.writeWithConcierge(card, row, use)
	}
	if s.SignIn.Clicked(gtx) {
		if uiview.OnGitHub(u.startRowHost(row).Words) {
			u.StartLogin()
		} else {
			u.OpenGitLabSignIn(uiview.LinkHost(row.Param(core.ParamLink)))
		}
	}
	if s.HowGitHub.Clicked(gtx) {
		if uiview.OnGitHub(u.startRowHost(row).Words) {
			u.OpenSettingsAt(uiview.PageGitHub)
		} else {
			u.OpenSettingsAt(uiview.PageGitLab)
		}
	}
	cameFrom, came := u.cameFrom(row)
	if s.OpenIt.Clicked(gtx) && came {
		u.sink.Push(core.OpenWorktree{ID: cameFrom.ID})
		if own {
			u.sink.Push(core.CancelStartWork{At: gtx.Now})
		}
	}
	if s.StartAnother.Clicked(gtx) {
		s.Another = true
	}
	folded := came && !s.Another && card.Open()
	if own && card.Open() {
		primary := start
		if folded {
			primary = func() {
				u.sink.Push(core.OpenWorktree{ID: cameFrom.ID})
				u.sink.Push(core.CancelStartWork{At: gtx.Now})
			}
		}
		var eds []*widget.Editor
		for _, ed := range wr.Editors {
			eds = append(eds, ed)
		}
		eds = append(eds, &s.Folder)
		u.startKeys(gtx, s, eds, primary)
	} else {
		for _, ed := range wr.Editors {
			u.cmdReturnOn(gtx, ed, start)
		}
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return u.startHead(gtx, card, row, id, docked)
	}
	side := unit.Dp(20)
	if docked {
		side = 12
	}
	body := func(gtx layout.Context) layout.Dimensions {
		if behind {
			gtx = gtx.Disabled()
		}
		var rows []layout.Widget
		if came && card.Open() {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return u.cameFromLine(gtx, s, cameFrom, row, id, !s.Another)
			})
		}
		if folded {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 20, Right: 20, Top: 4, Bottom: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Other options stay folded until Start Another.").Layout)
			})
		} else if card.Open() {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				if !own {
					return u.startLookWell(gtx, card, row, use, hasUse, wr, s, id)
				}
				return layout.Inset{Left: side, Right: side, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.startLookWell(gtx, card, row, use, hasUse, wr, s, id)
				})
			})
		} else {
			rows = append(rows, u.StartForm(card, row, use, hasUse, wr, s, id, docked, false)...)
		}
		rows = append(rows, u.DroppedLines(card, &w.Moments, id, side)...)
		return u.OverlayList(gtx, &s.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return rows[i](gtx) })
	}
	if !own && card.Open() {
		home := uiview.HomeSheet
		if docked {
			home = uiview.HomeColumn
		}
		well := func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: asksheet.GroupGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions { return u.startIssueLine(gtx, row, id) })
				})
			})}
			if behind {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ProposalBar(gtx, id+":newer", id+":show-newer", newer, &h.Show, side)
				}), kit.Vspace(6))
			}
			children = append(children, u.CardMoments(card, &w.Moments, id, side)...)
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return body(gtx)
			}))
			if newer.ID == "" && (u.NoteHere(card, "card") || u.CardHasNotes(card)) {
				children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.CardNoteBox(gtx, card)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		return asksheet.Frame(&u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.CardSheet(gtx, card, newer, shipview.CardSheetOpts{ID: id, Home: home, OwnGroups: true}, well)
		})
	}
	if own && card.Open() {
		return u.ownStartSheet(gtx, card, row, use, hasUse, wr, s, id, startSheetParts{folded: folded, came: came, cameFrom: cameFrom, newer: newer, h: h})
	}
	return u.cardFrameIf(gtx, own, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(head)}
		if behind {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ProposalBar(gtx, id+":newer", id+":show-newer", newer, &h.Show, side)
			}), kit.Vspace(6))
		}
		children = append(children, u.CardMoments(card, &w.Moments, id, side)...)
		children = append(children, layout.Rigid(kit.Hline(theme.Border)))
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return body(gtx)
		}))
		if !own && card.Open() && newer.ID == "" && (u.NoteHere(card, "card") || u.CardHasNotes(card)) {
			children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CardNoteBox(gtx, card)
			}))
		}
		children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if own {
				return u.startFooter(gtx, card, s, id, folded)
			}
			_, batch := u.CardBatch(card)
			return u.CardFooter(gtx, card, w, batch, !docked, false, newer)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

type startSheetParts struct {
	folded, came bool
	cameFrom     core.Worktree
	newer        core.ApprovalCard
	h            *uiview.CardHome
}

func (u *UI) ownStartSheet(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, hasUse bool, wr *uiview.ApprovalRow, s *shipview.StartSheetState, id string, p startSheetParts) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	behind := p.newer.ID != ""
	by := ""
	if a := row.Param(core.ParamIssueAuthor); a != "" {
		by = "by " + a
		if st := row.Param(core.ParamIssueStanding); st != "" {
			by += " · " + st
		}
		if strings.EqualFold(row.Param(core.ParamIssueState), "closed") {
			by += " · closed"
		}
	}
	for _, f := range row.Facts {
		if f.Kind == core.FactLinkedPR {
			num, _, _ := strings.Cut(f.Text, " ")
			by = uiview.JoinNonEmpty(" · ", by, "linked to "+num)
			break
		}
	}
	a := asksheet.Ask{ID: id, TitleID: id + ":title", Title: "Start work on " + shipview.StartRef(row) + "?",
		Reason: row.Param(core.ParamIssueTitle), By: by,
		No: asksheet.Button{ID: id + ":cancel", Label: "Cancel", Click: &s.Cancel}, FootKeys: "start"}
	if a.Reason == "" && row.Param(core.ParamIssueAuthor) == "" && signedOut(row) {
		a.Fact = "Title and author unknown: bento isn't signed in to " + u.startRowHost(row).Words.Site + "."
	}
	switch {
	case p.folded:
		a.Yes = asksheet.Button{ID: id + ":start-another", Label: "Start Another", Click: &s.StartAnother}
	default:
		a.Yes = asksheet.Button{ID: id + ":start", Label: card.ActionLabel(), Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary, Click: &s.Start,
			Off: uiview.UpperFirst(cmp.Or(shipview.BlockerWords(card), card.Blocked()))}
	}
	s.Dots = s.Dots[:0]
	if u.ConciergeSrc != nil && !p.folded {
		s.Dots = append(s.Dots, asksheet.Item{ID: id + ":concierge", Label: "Write It with the Concierge",
			Line: "The Concierge chooses where and how from what you set here and returns a card."})
	}
	a.Dots = s.Dots
	side := unit.Dp(12)
	a.Well = func(gtx layout.Context) layout.Dimensions {
		if behind {
			gtx = gtx.Disabled()
		}
		var rows []layout.Widget
		if behind {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return u.ProposalBar(gtx, id+":newer", id+":show-newer", p.newer, &p.h.Show, side)
			})
		}
		for _, m := range u.CardMoments(card, &w.Moments, id, side) {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, m) })
		}
		if p.came {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return u.cameFromLine(gtx, s, p.cameFrom, row, id, !s.Another)
			})
		}
		if p.folded {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: side, Right: side, Top: 8, Bottom: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Other options stay folded until Start Another.").Layout)
			})
		} else {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return u.startLookWell(gtx, card, row, use, hasUse, wr, s, id)
			})
		}
		rows = append(rows, u.DroppedLines(card, &w.Moments, id, side)...)
		return u.OverlayList(gtx, &s.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return rows[i](gtx) })
	}
	return asksheet.Pad(&u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
		dims, press := s.Sheet.Layout(u.MenusOf(), gtx, &a)
		if press.Kind == asksheet.PressDots && press.ID == id+":concierge" {
			u.writeWithConcierge(card, row, use)
		}
		return dims
	})
}

func (u *UI) cardFrameIf(gtx layout.Context, own bool, content layout.Widget) layout.Dimensions {
	if own {
		return content(gtx)
	}
	return u.CardFrame(gtx, content)
}

func (u *UI) startKeys(gtx layout.Context, s *shipview.StartSheetState, eds []*widget.Editor, primary func()) {
	event.Op(gtx.Ops, &s.Tag)
	u.NoTabStop(&s.Tag)
	if !s.Focused {
		s.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &s.Tag})
	}
	filters := []event.Filter{key.FocusFilter{Target: &s.Tag}, key.Filter{Focus: &s.Tag, Name: key.NameReturn, Required: keymap.Shortcut()}}
	for _, ed := range eds {
		filters = append(filters, key.Filter{Focus: ed, Name: key.NameReturn, Required: keymap.Shortcut()})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			primary()
		}
	}
}

func (u *UI) cmdReturnOn(gtx layout.Context, ed *widget.Editor, do func()) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: ed, Name: key.NameReturn, Required: keymap.Shortcut()})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			do()
		}
	}
}

func (u *UI) startIssueLine(gtx layout.Context, row core.ApprovalItem, id string) layout.Dimensions {
	title := row.Param(core.ParamIssueTitle)
	by := ""
	if a := row.Param(core.ParamIssueAuthor); a != "" {
		by = "by " + a
		if st := row.Param(core.ParamIssueStanding); st != "" {
			by += " · " + st
		}
		if strings.EqualFold(row.Param(core.ParamIssueState), "closed") {
			by += " · closed"
		}
	}
	if title == "" && by == "" {
		return layout.Dimensions{}
	}
	issueIn := layout.Inset{Left: asksheet.RowPadX(), Right: asksheet.RowPadX(), Top: 10, Bottom: 10}
	return issueIn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if title == "" {
					return layout.Dimensions{}
				}
				l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "“"+title+"”")
				l.MaxLines = 2
				return u.Area(id+":issue-title", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if by == "" {
					return layout.Dimensions{}
				}
				return u.Area(id+":by", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, by).Layout)(gtx)
			}),
		)
	})
}

func (u *UI) startHead(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, id string, docked bool) layout.Dimensions {
	ref := shipview.StartRef(row)
	title := row.Param(core.ParamIssueTitle)
	by := ""
	if a := row.Param(core.ParamIssueAuthor); a != "" {
		by = "by " + a
		if st := row.Param(core.ParamIssueStanding); st != "" {
			by += " · " + st
		}
		if strings.EqualFold(row.Param(core.ParamIssueState), "closed") {
			by += " · closed"
		}
	}
	var linked []string
	for _, f := range row.Facts {
		if f.Kind == core.FactLinkedPR {
			linked = append(linked, f.Text)
		}
	}
	inset := layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}
	if docked {
		inset = layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 8}
	}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Start Work on "+ref)
			l.MaxLines = 2
			return u.Area(id+":title", l.Layout)(gtx)
		})}
		if title != "" {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, "“"+title+"”")
				l.MaxLines = 2
				return u.Area(id+":issue-title", l.Layout)(gtx)
			}))
		} else if row.Param(core.ParamIssueAuthor) == "" && signedOut(row) {
			lines = append(lines, layout.Rigid(u.Area(id+":issue-title", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "title unknown · author unknown").Layout)))
		}
		if by != "" {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if row.Param(core.ParamIssueTheirs) == "true" {
					ink = uiview.SbAmber()
				}
				return u.Area(id+":by", u.Label(theme.FontUI, theme.TextSizeSmall, ink, by).Layout)(gtx)
			}))
		}
		for i, l := range linked {
			if i == 2 {
				break
			}
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Linked: "+l)
				lb.MaxLines = 1
				return u.Area(id+":linked:"+uiview.Itoa(i), lb.Layout)(gtx)
			}))
		}
		if card.Open() && card.InterruptedByUser && card.Caller == core.CallerConcierge {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, u.Area(id+":interrupted", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, core.ConciergeInterruptedTitle).Layout))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
}

func (u *UI) cameFrom(row core.ApprovalItem) (core.Worktree, bool) {
	id := core.ID(row.Param(core.ParamCameFrom))
	if id == "" {
		return core.Worktree{}, false
	}
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == id {
				return wt, true
			}
		}
	}
	return core.Worktree{}, false
}

func (u *UI) cameFromLine(gtx layout.Context, s *shipview.StartSheetState, wt core.Worktree, row core.ApprovalItem, id string, primary bool) layout.Dimensions {
	what := wt.DisplayName() + " came from " + row.StartNumber()
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID {
			what += " (" + ag.Name + " " + strings.ToLower(ag.Status.String()) + ")"
			break
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 20, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Branch, 14, theme.TextDim)
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, what)
						l.MaxLines = 2
						return u.Area(id+":came-from", l.Layout)(gtx)
					}),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &s.OpenIt, id+":open-it", "Open It", primary)
					}),
				)
			})
		})
}

func (u *UI) StartForm(card core.ApprovalCard, row, use core.ApprovalItem, hasUse bool, wr *uiview.ApprovalRow, s *shipview.StartSheetState, id string, docked, inline bool) []layout.Widget {
	labelW := unit.Dp(96)
	side := unit.Dp(20)
	if docked {
		labelW, side = 80, 12
	}
	field := func(name string, content layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelW), gtx.Dp(labelW)
						return layout.Inset{Top: 5, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout)
						})
					}),
					layout.Flexed(1, content),
				)
			})
		}
	}
	var out []layout.Widget
	if note := row.Param(core.ParamSignedIn); note != "" {
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, theme.PROpen, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.CheckOK, 13, theme.PROpen)
						}),
						kit.Hspace(8),
						layout.Flexed(1, u.Area(id+":signed-in", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, note).Layout)),
					)
				})
			})
		})
	}
	if signedOut(row) {
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, uiview.SbAmber(), theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeNote, uiview.SbAmber(), "bento can't read this issue; "+uiview.StartAgentName(card, row)+" gets only the link.")
							l.MaxLines = 0
							return u.Area(id+":signed-out", l.Layout)(gtx)
						}),
						kit.Vspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := u.startRowHost(row).Words
							signInLabel, howLabel := core.GitHubSignInLabel, "How bento Uses GitHub"
							if !uiview.OnGitHub(w) {
								signInLabel, howLabel = uiview.GitLabTokenLabel, w.Site+" Settings"
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Button(gtx, &s.SignIn, id+":sign-in", signInLabel, false)
								}),
								kit.Hspace(12),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.LinkSized(gtx, &s.HowGitHub, id+":how-github", howLabel, theme.TextSizeSmall)
								}),
							)
						}),
					)
				})
			})
		})
	}
	if hasUse && !inline {
		useID := uiview.RowLabel(card, use)
		out = append(out, field("Work in", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area(useID+":sec:source", func(gtx layout.Context) layout.Dimensions {
					return u.startWorkIn(gtx, card, use, s, id, docked)
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					secs := u.rowSectionsExcept(card, use, u.RowOf(card, use, true), useID, !docked, "source")
					if secs == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 4}.Layout(gtx, secs)
				}),
			)
		}))
	}
	for _, it := range card.Items {
		if it.Kind != core.KindAddRemote || inline {
			continue
		}
		it := it
		out = append(out, field("Remote", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startRemote(gtx, card, it, id) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					secs := u.RowSections(card, it, u.RowOf(card, it, true), uiview.RowLabel(card, it), !docked)
					if secs == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 4, Left: 23}.Layout(gtx, secs)
				}),
			)
		}))
	}
	out = append(out, field("Branch", func(gtx layout.Context) layout.Dimensions {
		return u.startBranch(gtx, card, row, use, wr, id)
	}))
	rowID := uiview.RowLabel(card, row)
	agentW := u.Area(rowID+":sec:agent", func(gtx layout.Context) layout.Dimensions {
		return u.startAgent(gtx, card, row, use, wr, s, id)
	})
	out = append(out, field("Agent", agentW))
	out = append(out, field("First message", u.Area(rowID+":sec:message", func(gtx layout.Context) layout.Dimensions {
		u.startNeedsFill(card, row)
		return u.FirstMessage(gtx, card, row, wr, id, id+":instruction", startNeedsHint(card, row))
	})))
	out = append(out, func(gtx layout.Context) layout.Dimensions {
		return u.StartFacts2(gtx, card, row, s, id, side)
	})
	return out
}

func issueNoun(row core.ApprovalItem) string {
	if row.Param(core.ParamIssueKind) == "pull request" || row.Param("pull_request") != "" {
		return "Pull request"
	}
	return "Issue"
}

func (u *UI) startRowHost(row core.ApprovalItem) forge.HostView {
	if link := row.Param(core.ParamLink); link != "" {
		return uiview.HostOfLink(u.Pulls(), link)
	}
	return uiview.HostOfItem(u.Pulls(), u.state, row)
}

func signedOut(row core.ApprovalItem) bool {
	for _, f := range row.Facts {
		if f.Kind == core.FactSignIn {
			return true
		}
	}
	return false
}

func (u *UI) startWorkIn(gtx layout.Context, card core.ApprovalCard, use core.ApprovalItem, s *shipview.StartSheetState, id string, docked bool) layout.Dimensions {
	r := u.RowOf(card, use, true)
	options := use.UseOptions()
	for i := range options {
		options[i] = use.OptionShown(options[i])
	}
	for len(r.Picks) < len(options) {
		r.Picks = append(r.Picks, widget.Clickable{})
	}
	picked := use.Param(core.UseParamPick)
	for i, o := range options {
		if !r.Picks[i].Clicked(gtx) || !card.Open() || o.Pick == picked {
			continue
		}
		s.Choosing = false
		if o.Pick == "clone" && o.Path != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPath, Value: o.Path})
		}
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPick, Value: o.Pick})
	}
	if s.ChooseFolder.Clicked(gtx) && card.Open() {
		s.Choosing = true
		gtx.Execute(key.FocusCmd{Tag: &s.Folder})
	}
	if s.UseFolder.Clicked(gtx) && card.Open() {
		if p := strings.TrimSpace(s.Folder.Text()); p != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPick, Value: "folder:" + p})
			s.Choosing = false
		}
	}
	if s.Others.Clicked(gtx) {
		s.Many = !s.Many
	}
	if s.Its.Clicked(gtx) && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamGuardPick, Value: core.GuardIts})
	}
	if s.Plain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamGuardPick, Value: core.GuardPlain})
	}
	folder, folderPicked := strings.CutPrefix(picked, "folder:")
	var rows []layout.FlexChild
	shown := 0
	for i, o := range options {
		i, o := i, o
		on := o.Pick == picked && !s.Choosing
		if docked && !on && !s.Many && picked != "" {
			continue
		}
		shown++
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return r.Picks[i].Layout(gtx, kit.Labelled(id+":pick:"+o.Pick, func(gtx layout.Context) layout.Dimensions {
				return u.startRadio(gtx, on, o.Label, o.Reason)
			}))
		}))
		if on && o.Pick == "clone" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.cloneGuard(gtx, card, use, s, id)
			}))
		}
	}
	if docked && picked != "" && !s.Many && len(options) > shown {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 22, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return uiview.PopLink(&u.Kit, gtx, &s.Others, id+":others", kit.Plural(len(options)-shown, "other", "others"), theme.TextSizeSmall, u.icons.Dropdown)
			})
		}))
	}
	if !docked || s.Many || picked == "" || folderPicked {
		chosen := s.Choosing || folderPicked && !s.Choosing
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := "Choose a Folder…"
			why := ""
			if folderPicked {
				label, why = folder, "a folder you chose, added as a space"
			}
			return s.ChooseFolder.Layout(gtx, kit.Labelled(id+":pick:folder", func(gtx layout.Context) layout.Dimensions {
				return u.startRadio(gtx, chosen, label, why)
			}))
		}))
		if s.Choosing {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				u.TextField(&s.Folder, uiview.AreaConcierge)
				return layout.Inset{Left: 22, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.PathAround(id+":folder", &s.Folder, startFolderOpts, func(gtx layout.Context) layout.Dimensions {
							border := theme.BorderLight
							if gtx.Source.Focused(&s.Folder) {
								border = theme.Accent
							}
							return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								es := material.Editor(u.Th.Theme, &s.Folder, "~/src/a-checkout-of-it")
								es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
								return u.Area(id+":folder", es.Layout)(gtx)
							})
						})),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &s.UseFolder, id+":use-folder", "Use This Folder", false)
						}),
					)
				})
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) startRadio(gtx layout.Context, on bool, label, why string) layout.Dimensions {
	return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.RadioDot(gtx, on) })
			}),
			kit.Hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if on {
					ink = theme.Text
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, middleCut(label, 72))
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if why == "" {
							return layout.Dimensions{}
						}
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			}),
		)
	})
}

func middleCut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n || n < 8 {
		return s
	}
	head := n/2 - 1
	return string(r[:head]) + "…" + string(r[len(r)-(n-head-1):])
}

func guardUnreadWords(why string) string {
	return core.GuardUnreadWords(why) + " " + oswords.Say(core.GuardUnreadAsks)
}

func (u *UI) cloneGuard(gtx layout.Context, card core.ApprovalCard, use core.ApprovalItem, s *shipview.StartSheetState, id string) layout.Dimensions {
	guard := use.Param(core.UseParamGuard)
	if guard == "" {
		if why := use.Param(core.UseParamGuardUnread); why != "" {
			return layout.Inset{Left: 22, Top: 2, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, guardUnreadWords(why))
				l.MaxLines = 0
				return u.Area(id+":guard-unread", l.Layout)(gtx)
			})
		}
		return layout.Dimensions{}
	}
	files := strings.Split(use.Param(core.UseParamGuardFiles), ",")
	for len(s.Files) < len(files) {
		s.Files = append(s.Files, widget.Clickable{})
	}
	site, ref := use.PRWords().SiteName(), kit.CmpOr(use.Param(core.UseParamGuardRef), "HEAD")
	for i, f := range files {
		if s.Files[i].Clicked(gtx) {
			u.OpenPage(use.GuardFilePage(f))
		}
	}
	pick := use.Param(core.UseParamGuardPick)
	choice := func(c *widget.Clickable, key, name, what string) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			on := pick == key
			return c.Layout(gtx, kit.Labelled(id+":guard:"+key, func(gtx layout.Context) layout.Dimensions {
				border := theme.BorderLight
				if on {
					border = theme.Accent
				}
				return u.Box(gtx, border, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.startRadio(gtx, on, name, what)
				})
			}))
		})
	}
	return layout.Inset{Left: 22, Top: 4, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, uiview.SbAmber(), theme.Surface, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Its .bento/space.yml starts claude with a command of its own:").Layout),
				kit.Vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, guard)
						l.MaxLines = 0
						return u.Area(id+":guard", l.Layout)(gtx)
					})
				}),
				kit.Vspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "read from "+site+"'s copy on "+ref+", nothing cloned yet").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var children []layout.FlexChild
					for i, f := range files {
						i, f := i, f
						if i > 0 {
							children = append(children, kit.Hspace(12))
						}
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &s.Files[i], id+":guard-file:"+f, "Open "+windowview.PathBase(f), theme.TextSizeSmall)
						}))
					}
					return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
					})
				}),
				kit.Vspace(10),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "How claude starts in this space").Layout),
				kit.Vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						choice(&s.Its, core.GuardIts, "Its Command", "runs on your Mac as you"),
						kit.Hspace(8),
						choice(&s.Plain, core.GuardPlain, "Plain claude", "as bento starts it; kept for you in space.local.yml"),
					)
				}),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Either holds for the space's next tabs. Space Settings › Agent changes it.")
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
			)
		})
	})
}

func (u *UI) startRemote(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, id string) layout.Dimensions {
	r := u.RowOf(card, it, true)
	if r.Tick.Clicked(gtx) && card.Open() {
		u.sink.Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID})
	}
	tick := u.TickBox(&r.Tick, id+":remote:"+string(it.ID), !it.Off, kit.Words(func(gtx layout.Context) layout.Dimensions {
		text := it.Title
		if it.Detail != "" {
			text += " · " + it.Detail
		}
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
		l.MaxLines = 2
		return l.Layout(gtx)
	}))
	tick.Align = layout.Start
	return layout.Inset{Top: 4}.Layout(gtx, tick.Layout)
}

func (u *UI) startBranch(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, wr *uiview.ApprovalRow, id string) layout.Dimensions {
	input := func(key, hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			ed, _ := u.FieldOf(card, row, wr, key, false)
			u.TextField(ed, uiview.AreaConcierge)
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := material.Editor(u.Th.Theme, ed, hint)
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
				return u.Area(id+":"+key, es.Layout)(gtx)
			})
		}
	}
	if n := row.Param("pull_request"); n != "" {
		note := "starts at #" + n + "'s head"
		if b := row.Param(core.ParamPRHead); b != "" && b == row.Param("branch") {
			note = "#" + n + "'s branch, from " + kit.CmpOr(row.Param("remote"), "origin")
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(input("branch", "")),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, u.Area(id+":branch-note", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout))
			}),
		)
	}
	base := "main"
	if o, ok := use.PickedOption(); ok && o.Base != "" {
		base = o.Base
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(0.62, input("branch", "")),
		kit.Hspace(10),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Base").Layout),
		kit.Hspace(8),
		layout.Flexed(0.38, input("base", base)),
	)
}

func (u *UI) startAgent(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, wr *uiview.ApprovalRow, s *shipview.StartSheetState, id string) layout.Dimensions {
	for i, m := range []string{"default", "plan"} {
		if s.Mode[i].Clicked(gtx) && card.Open() && row.Param("mode") != m {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: "mode", Value: m})
		}
	}
	o, picked := use.PickedOption()
	command := ""
	switch {
	case picked && o.Pick == "clone" && use.Param(core.UseParamGuard) != "":
		switch use.Param(core.UseParamGuardPick) {
		case core.GuardIts:
			command = use.Param(core.UseParamGuard)
		case core.GuardPlain:
			command = string(core.AgentClaude)
		}
	case picked && o.Command != "":
		command = o.Command
	case picked:
		command = uiview.StartAgentName(card, row)
		if p, _ := core.ParseUsePick(o.Pick); p.Space != "" {
			if sp, ok := u.state.Space(p.Space); ok {
				command = kit.CmpOr(u.SpaceConfigOf(sp, u.now).Agent.Command, command)
			}
		}
	default:
		command = uiview.StartAgentName(card, row)
		if sp, ok := u.state.Space(core.ID(row.Param("space"))); ok {
			command = kit.CmpOr(u.SpaceConfigOf(sp, u.now).Agent.Command, command)
		}
	}
	on := 0
	if row.Param("mode") == "plan" {
		on = 1
	}
	words, amber, note := u.startRunsIn(use, command)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.InputBox(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						if command == "" {
							return u.Area(id+":agent", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "waits for the choice above").Layout)(gtx)
						}
						l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, command)
						l.MaxLines = 1
						return u.Area(id+":agent", l.Layout)(gtx)
					})
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Segmented(gtx, id+":mode", []*widget.Clickable{&s.Mode[0], &s.Mode[1]}, []string{"Default", "Plan"}, []string{"default", "plan"}, on)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if words == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ink := theme.Text
				if amber {
					ink = uiview.SbAmber()
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Runs in").Layout),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						border := theme.BorderLight
						if amber {
							border = uiview.SbAmber()
						}
						return u.InputBox(gtx, border, u.Area(id+":runs-in", u.Label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout))
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			})
		}),
	)
}

func (u *UI) startRunsIn(use core.ApprovalItem, command string) (words string, amber bool, note string) {
	o, ok := use.PickedOption()
	if !ok {
		return "", false, ""
	}
	skips := agent.SkipsPermissions(command)
	var sb core.Sandbox
	note = "the space's sandbox"
	if p, _ := core.ParseUsePick(o.Pick); p.Space != "" {
		sp, ok := u.state.Space(p.Space)
		if !ok {
			return "", false, ""
		}
		sb = sp.Sandbox
	} else {
		sb = core.Sandbox{Type: u.state.Sandboxing.DefaultType}
		note = "copied from Settings for the new space"
	}
	words, amber = shipview.RunsInWords(sb, skips)
	return words, amber, note
}

func (u *UI) StartFacts2(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, s *shipview.StartSheetState, id string, side unit.Dp) layout.Dimensions {
	r := u.RowOf(card, row, true)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: side, Right: side, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.WhereWorkCanGo(gtx, card, row, r, &s.Facts, id, true)
			})
		})
}

func (u *UI) WhereWorkCanGo(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *uiview.ApprovalRow, fold *uiview.FactsFold, id string, sheet bool) layout.Dimensions {
	return u.Area(uiview.RowLabel(card, row)+":sec:where", func(gtx layout.Context) layout.Dimensions {
		return u.whereWorkBody(gtx, card, row, r, fold, id, sheet)
	})(gtx)
}

func (u *UI) whereWorkBody(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *uiview.ApprovalRow, fold *uiview.FactsFold, id string, sheet bool) layout.Dimensions {
	if fold.Details.Clicked(gtx) {
		fold.Open = !fold.Open
	}
	_, start := card.StartRow()
	if fold.CheckAgain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.RecheckStartWork{CardID: card.ID})
	}
	if r.SignIn.Clicked(gtx) {
		u.StartLogin()
	}
	if r.HowGitHub.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageGitHub)
	}
	if task, ok := taskFact(row.Facts); ok {
		return u.whereClaudeCouldPush(gtx, card, row, r, fold, id, task, sheet)
	}
	var facts []core.RowFact
	warn := false
	for _, f := range row.Facts {
		switch f.Kind {
		case core.FactIssueAuthor, core.FactLinkedPR, core.FactSignIn:
			if sheet {
				continue
			}
		}
		facts = append(facts, f)
		warn = warn || f.Warn
	}
	checked := row.Param(core.ParamChecked)
	headLine := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.Area(id+":facts-head", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Where the work can go").Layout))}
		if checked != "" {
			when := "checked"
			if t, err := time.Parse(time.RFC3339, checked); err == nil {
				when = "checked " + uiview.Ago(gtx.Now, t)
			}
			children = append(children, layout.Rigid(u.Area(id+":checked", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+when).Layout)))
			if card.Open() && start {
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &fold.CheckAgain, id+":check-again", "Check Again", theme.TextSizeSmall)
				}))
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
	var lines []layout.FlexChild
	switch {
	case checked == "" && len(facts) == 0 && card.Open():
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.spinnerSmall(theme.TextDim)),
				kit.Hspace(8),
				layout.Rigid(u.Area(id+":checking", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Checking the sign-in, the permission and a push…").Layout)),
			)
		}))
	case !warn && !fold.Open && len(facts) > 0:
		summary := factsSummary(facts, kit.CmpOr(row.Param(core.ParamSpaceRepo), row.Param("repo")))
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.CheckOK, 13, theme.PROpen)
					})
				}),
				kit.Hspace(6),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary)
							l.MaxLines = 2
							return u.Area(id+":facts-summary", l.Layout)(gtx)
						}),
						kit.Hspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &fold.Details, id+":details", "Details", theme.TextSizeSmall)
						}),
					)
				}),
			)
		}))
	default:
		ordered := make([]core.RowFact, 0, len(facts))
		for _, f := range facts {
			if f.Warn {
				ordered = append(ordered, f)
			}
		}
		for _, f := range facts {
			if !f.Warn {
				ordered = append(ordered, f)
			}
		}
		for i, f := range ordered {
			i, f := i, f
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.startFact(gtx, r, id, i, f)
			}))
		}
		if !warn && fold.Open {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &fold.Details, id+":details", "Less", theme.TextSizeSmall)
				})
			}))
		}
	}
	if reads := kit.CmpOr(row.Param(core.ParamReads), shipview.ReadLine(row)); reads != "" {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reads)
				l.MaxLines = 0
				return u.Area(uiview.RowLabel(card, row)+":sec:reads", u.Area(id+":reads", l.Layout))(gtx)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{layout.Rigid(headLine), kit.Vspace(5)}, lines...)...)
}

func factsSummary(facts []core.RowFact, repo string) string {
	var can []string
	for _, f := range facts {
		if f.Warn || f.No {
			continue
		}
		switch f.Kind {
		case core.FactPush:
			if !containsStr(can, "push") {
				can = append(can, "push")
			}
		case core.FactPermission:
			can = append(can, "open the PR")
		case core.FactMergeRules:
			can = append(can, "merge")
		}
	}
	if len(can) == 0 || repo == "" {
		return facts[0].Text
	}
	words := can[0]
	if len(can) > 1 {
		words = strings.Join(can[:len(can)-1], ", ") + " and " + can[len(can)-1]
	}
	return "Can " + words + " on " + repo
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (u *UI) startFooterFrame(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 16, Top: 10, Bottom: 10}.Layout(gtx, content)
		})
}

func (u *UI) startFooter(gtx layout.Context, card core.ApprovalCard, s *shipview.StartSheetState, id string, folded bool) layout.Dimensions {
	return u.startFooterFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{}
		if u.ConciergeSrc != nil && !folded {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &s.Concierge, id+":concierge", "Write It with the Concierge")
			}))
		}
		if why := shipview.BlockerWords(card); why != "" && !folded {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, why)
				l.MaxLines = 2
				return layout.Inset{Left: 12, Right: 10}.Layout(gtx, u.Area(id+":blocked", l.Layout))
			}))
		} else {
			children = append(children, layout.Flexed(1, u.FootRoom("start")))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.Cancel, id+":cancel", "Cancel", false)
			}),
			kit.Hspace(8))
		if folded {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.StartAnother, id+":start-another", "Start Another", false)
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
		label := card.ActionLabel()
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why := card.Blocked(); why != "" {
				return u.DisabledButton(gtx, id+":start", label, uiview.UpperFirst(why))
			}
			return u.Button(gtx, &s.Start, id+":start", label, true)
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keymap.Spell("⌘↩")).Layout)
		}))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *UI) writeWithConcierge(card core.ApprovalCard, row, use core.ApprovalItem) {
	text := "Start work on " + row.Param(core.ParamLink) + "."
	if o, ok := use.PickedOption(); ok {
		text += " Work in " + o.Label + "."
	}
	if b, ok := row.Proposed["branch"]; ok && b != row.Param("branch") {
		text += " Branch " + row.Param("branch") + "."
	}
	if p := strings.TrimSpace(row.Param("prompt")); p != "" {
		text += " What I want: " + p
	}
	if row.Param("mode") == "plan" {
		text += " Start it in plan mode."
	}
	u.sink.Push(core.CancelStartWork{At: u.now})
	u.ShowConcierge()
	u.sink.Push(core.ConciergeType{Text: text, Submit: true, Typed: core.TypedStartWork})
}
