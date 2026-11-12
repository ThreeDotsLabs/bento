package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const startSheetWidth = 640

type startSheetState struct {
	tag                             struct{}
	focused                         bool
	start, cancel, concierge, close widget.Clickable
	signIn, howGitHub               widget.Clickable
	openIt, startAnother            widget.Clickable
	others                          widget.Clickable
	its, plain                      widget.Clickable
	chooseFolder, useFolder         widget.Clickable
	mode                            [2]widget.Clickable
	files                           []widget.Clickable
	folder                          widget.Editor
	another, many                   bool
	choosing                        bool
	list                            widget.List
	facts                           factsFold
}

func (u *UI) startState(id core.ID) *startSheetState {
	if u.startSheets == nil {
		u.startSheets = map[core.ID]*startSheetState{}
	}
	s, ok := u.startSheets[id]
	if !ok {
		s = &startSheetState{}
		s.list.Axis = layout.Vertical
		s.folder.SingleLine = true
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
		_, failed := firstUndone(card)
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

func (u *UI) startWorkFrom(link string) {
	u.startAsk = nil
	u.sink.Push(core.StartWorkFrom{Link: strings.TrimSpace(link), At: u.now})
}

type startAskState struct {
	tag           struct{}
	focused       bool
	link          widget.Editor
	start, cancel widget.Clickable
	err           string
}

func (u *UI) openStartAsk() {
	u.closePopup()
	u.startAsk = &startAskState{}
	u.startAsk.link.SingleLine, u.startAsk.link.Submit = true, true
}

func (u *UI) startAskSubmit(a *startAskState) {
	link := strings.TrimSpace(a.link.Text())
	if _, ok := core.IssueRefOf(link); !ok {
		a.err = "Not a link to a GitHub issue or pull request: github.com/owner/name/issues/N or …/pull/N"
		return
	}
	u.startWorkFrom(link)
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
	u.textField(&a.link, areaConcierge)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx, u.area("start-ask:title", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Start Work from a Link").Layout))
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						border := theme.BorderLight
						if gtx.Source.Focused(&a.link) {
							border = theme.Accent
						}
						return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := material.Editor(u.th.Theme, &a.link, "Paste a GitHub issue or pull request link")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
							return u.area("start-ask:link", es.Layout)(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						text, ink := "bento reads it: where the work could go, the issue and who wrote it. Nothing starts before you press Start.", theme.TextDim
						if a.err != "" {
							text, ink = a.err, sbAmber()
						}
						return layout.Inset{Top: 6}.Layout(gtx, u.area("start-ask:note", u.label(theme.FontUI, theme.TextSizeSmall, ink, text).Layout))
					}),
				)
			})
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startFooterFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &a.cancel, "start-ask:cancel", "Cancel", false)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &a.start, "start-ask:read", "Read the Link", true)
					}),
				)
			})
		}),
	)
}

func (u *UI) layoutStartSheet(gtx layout.Context) bool {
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
	top := max(u.tabsBottom, u.bodyTop) + gtx.Dp(12)
	maxH := gtx.Constraints.Max.Y - top - gtx.Dp(40)
	px := func(n int) unit.Dp { return unit.Dp(float32(n) / gtx.Metric.PxPerDp) }
	u.overlayAt(gtx, layout.N, layout.Inset{Top: px(top)}, startSheetWidth, "start-sheet", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = max(maxH, gtx.Dp(200))
		if ask != nil {
			return u.layoutStartAsk(gtx, ask)
		}
		if load != nil {
			return u.startLoading(gtx, *load)
		}
		if !card.Open() {
			gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Constraints.Max.X, 0), Max: image.Pt(gtx.Constraints.Max.X, min(gtx.Constraints.Max.Y, gtx.Dp(620)))}
			return u.approvalCard(gtx, card, true)
		}
		h := u.cardWidgets(card.ID).home(homeSheet)
		card, newer := u.see(gtx, h, homeSheet, card, false)
		return u.startCard(gtx, card, false, h, newer)
	})
	return true
}

func (u *UI) startLoading(gtx layout.Context, load core.StartLoad) layout.Dimensions {
	s := u.startState("loading")
	if s.close.Clicked(gtx) || s.cancel.Clicked(gtx) {
		u.sink.Push(core.CancelStartWork{At: gtx.Now})
	}
	u.startKeys(gtx, s, nil, func() {})
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx, u.area("start-sheet:title", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Start Work on "+load.Ref).Layout))
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if load.Err != "" {
					l := u.label(theme.FontUI, theme.TextSizeNote, sbAmber(), "bento can't start from this link: "+load.Err)
					l.MaxLines = 0
					return u.area("start-sheet:error", l.Layout)(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.spinnerSmall(theme.TextDim)),
					hspace(8),
					layout.Rigid(u.area("start-sheet:reading", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading the link: where it could go, the issue and who wrote it…").Layout)),
				)
			})
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startFooterFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if load.Err != "" {
							return u.button(gtx, &s.close, "start-sheet:close", "Close", true)
						}
						return u.button(gtx, &s.cancel, "start-sheet:cancel", "Cancel", false)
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

func (u *UI) startCard(gtx layout.Context, card core.ApprovalCard, docked bool, h *cardHome, newer core.ApprovalCard) layout.Dimensions {
	row, _ := card.StartRow()
	use, hasUse := card.UseRow()
	s := u.startState(card.ID)
	id := startIDOf(card)
	own := card.Caller == core.CallerStart
	w := u.cardWidgets(card.ID)
	wr := u.rowOf(card, row, true)
	behind := newer.ID != ""
	start := func() {
		if card.Open() && card.Blocked() == "" && !behind && !u.guarded(h, gtx.Now) {
			u.sink.Push(core.ApproveCard{CardID: card.ID, At: gtx.Now})
		}
	}
	if s.start.Clicked(gtx) {
		start()
	}
	if s.cancel.Clicked(gtx) {
		u.sink.Push(core.CancelStartWork{At: gtx.Now})
	}
	if s.concierge.Clicked(gtx) {
		u.writeWithConcierge(card, row, use)
	}
	if s.signIn.Clicked(gtx) {
		u.startLogin()
	}
	if s.howGitHub.Clicked(gtx) {
		u.openSettingsAt(pageGitHub)
	}
	cameFrom, came := u.cameFrom(row)
	if s.openIt.Clicked(gtx) && came {
		u.sink.Push(core.OpenWorktree{ID: cameFrom.ID})
		if own {
			u.sink.Push(core.CancelStartWork{At: gtx.Now})
		}
	}
	if s.startAnother.Clicked(gtx) {
		s.another = true
	}
	folded := came && !s.another && card.Open()
	if own && card.Open() {
		primary := start
		if folded {
			primary = func() {
				u.sink.Push(core.OpenWorktree{ID: cameFrom.ID})
				u.sink.Push(core.CancelStartWork{At: gtx.Now})
			}
		}
		var eds []*widget.Editor
		for _, ed := range wr.editors {
			eds = append(eds, ed)
		}
		eds = append(eds, &s.folder)
		u.startKeys(gtx, s, eds, primary)
	} else {
		for _, ed := range wr.editors {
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
				return u.cameFromLine(gtx, s, cameFrom, row, id, !s.another)
			})
		}
		if folded {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 20, Right: 20, Top: 4, Bottom: 10}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Work in, Branch, Agent… stay folded until Start Another.").Layout)
			})
		} else {
			rows = append(rows, u.startForm(card, row, use, hasUse, wr, s, id, docked, false)...)
		}
		rows = append(rows, u.droppedLines(card, &w.moments, id, side)...)
		return u.materialList(gtx, &s.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return rows[i](gtx) })
	}
	return u.cardFrameIf(gtx, own, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(head)}
		if behind {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.proposalBar(gtx, id+":newer", id+":show-newer", newer, &h.show, side)
			}), vspace(6))
		}
		children = append(children, u.cardMoments(card, &w.moments, id, side)...)
		children = append(children, layout.Rigid(hline(theme.Border)))
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return body(gtx)
		}))
		if !own && card.Open() && newer.ID == "" && (u.noteHere(card, "card") || u.cardHasNotes(card)) {
			children = append(children, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.cardNoteBox(gtx, card)
			}))
		}
		children = append(children, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if own {
				return u.startFooter(gtx, card, s, id, folded)
			}
			_, batch := u.cardBatch(card)
			return u.cardFooter(gtx, card, w, batch, !docked, newer)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) cardFrameIf(gtx layout.Context, own bool, content layout.Widget) layout.Dimensions {
	if own {
		return content(gtx)
	}
	return u.cardFrame(gtx, theme.Batch, content)
}

func (u *UI) startKeys(gtx layout.Context, s *startSheetState, eds []*widget.Editor, primary func()) {
	event.Op(gtx.Ops, &s.tag)
	if !s.focused {
		s.focused = true
		gtx.Execute(key.FocusCmd{Tag: &s.tag})
	}
	filters := []event.Filter{key.FocusFilter{Target: &s.tag}, key.Filter{Focus: &s.tag, Name: key.NameReturn, Required: key.ModShortcut}}
	for _, ed := range eds {
		filters = append(filters, key.Filter{Focus: ed, Name: key.NameReturn, Required: key.ModShortcut})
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
		ev, ok := gtx.Event(key.Filter{Focus: ed, Name: key.NameReturn, Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			do()
		}
	}
}

func (u *UI) startHead(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, id string, docked bool) layout.Dimensions {
	ref := startRef(row)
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
			l := u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Start Work on "+ref)
			l.MaxLines = 2
			return u.area(id+":title", l.Layout)(gtx)
		})}
		if title != "" {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSize, theme.Text, "“"+title+"”")
				l.MaxLines = 2
				return u.area(id+":issue-title", l.Layout)(gtx)
			}))
		} else if row.Param(core.ParamIssueAuthor) == "" && signedOut(row) {
			lines = append(lines, layout.Rigid(u.area(id+":issue-title", u.label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "title unknown · author unknown").Layout)))
		}
		if by != "" {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if row.Param(core.ParamIssueTheirs) == "true" {
					ink = sbAmber()
				}
				return u.area(id+":by", u.label(theme.FontUI, theme.TextSizeSmall, ink, by).Layout)(gtx)
			}))
		}
		for i, l := range linked {
			if i == 2 {
				break
			}
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lb := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Linked: "+l)
				lb.MaxLines = 1
				return u.area(id+":linked:"+itoa(i), lb.Layout)(gtx)
			}))
		}
		if card.Open() && card.InterruptedByUser && card.Caller == core.CallerConcierge {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, u.area(id+":interrupted", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, core.ConciergeInterruptedTitle).Layout))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
}

func startRef(row core.ApprovalItem) string {
	if ref, ok := core.IssueRefOf(row.Param(core.ParamLink)); ok {
		return ref
	}
	if n := row.Param("pull_request"); n != "" {
		return row.Param("repo") + "#" + n
	}
	return row.Param("issue")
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

func (u *UI) cameFromLine(gtx layout.Context, s *startSheetState, wt core.Worktree, row core.ApprovalItem, id string, primary bool) layout.Dimensions {
	what := wt.DisplayName() + " came from " + row.StartNumber()
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID {
			what += " (" + ag.Name + " " + strings.ToLower(ag.Status.String()) + ")"
			break
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 20, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.branch, 14, theme.TextDim)
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, what)
						l.MaxLines = 2
						return u.area(id+":came-from", l.Layout)(gtx)
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &s.openIt, id+":open-it", "Open It", primary)
					}),
				)
			})
		})
}

func (u *UI) startForm(card core.ApprovalCard, row, use core.ApprovalItem, hasUse bool, wr *approvalRow, s *startSheetState, id string, docked, inline bool) []layout.Widget {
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
							return layout.E.Layout(gtx, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout)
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
				return u.box(gtx, theme.PROpen, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.checkOK, 13, theme.PROpen)
						}),
						hspace(8),
						layout.Flexed(1, u.area(id+":signed-in", u.label(theme.FontUI, theme.TextSizeNote, theme.Text, note).Layout)),
					)
				})
			})
		})
	}
	if signedOut(row) {
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.box(gtx, sbAmber(), theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeNote, sbAmber(), "bento can't read the issue, so its author and text are unknown; "+startAgentName(card, row)+" gets the link only.")
							l.MaxLines = 0
							return u.area(id+":signed-out", l.Layout)(gtx)
						}),
						vspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &s.signIn, id+":sign-in", core.GitHubSignInLabel, false)
								}),
								hspace(12),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.linkSized(gtx, &s.howGitHub, id+":how-github", "How bento Uses GitHub", theme.TextSizeSmall)
								}),
							)
						}),
					)
				})
			})
		})
	}
	if hasUse && !inline {
		useID := rowLabel(card, use)
		out = append(out, field("Work in", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.area(useID+":sec:source", func(gtx layout.Context) layout.Dimensions {
					return u.startWorkIn(gtx, card, use, s, id, docked)
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					secs := u.rowSectionsExcept(card, use, u.rowOf(card, use, true), useID, !docked, "source")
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
					secs := u.rowSections(card, it, u.rowOf(card, it, true), rowLabel(card, it), !docked)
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
	rowID := rowLabel(card, row)
	agentW := u.area(rowID+":sec:agent", func(gtx layout.Context) layout.Dimensions {
		return u.startAgent(gtx, card, row, use, wr, s, id)
	})
	out = append(out, field("Agent", agentW))
	out = append(out, field("First message", u.area(rowID+":sec:message", func(gtx layout.Context) layout.Dimensions {
		return u.firstMessage(gtx, card, row, wr, id, id+":instruction", "Leave it empty: "+startAgentName(card, row)+" gets the issue and decides")
	})))
	out = append(out, func(gtx layout.Context) layout.Dimensions {
		return u.startFacts2(gtx, card, row, s, id, side)
	})
	return out
}

func issueNoun(row core.ApprovalItem) string {
	if row.Param(core.ParamIssueKind) == "pull request" || row.Param("pull_request") != "" {
		return "Pull request"
	}
	return "Issue"
}

func signedOut(row core.ApprovalItem) bool {
	for _, f := range row.Facts {
		if f.Kind == core.FactSignIn {
			return true
		}
	}
	return false
}

func startAgentName(card core.ApprovalCard, row core.ApprovalItem) string {
	if use, ok := card.UseRow(); ok {
		if o, ok := use.PickedOption(); ok && o.Agent != "" {
			return o.Agent
		}
	}
	return cmpOr(row.Param(core.ParamAgentName), string(core.AgentClaude))
}

func (u *UI) startWorkIn(gtx layout.Context, card core.ApprovalCard, use core.ApprovalItem, s *startSheetState, id string, docked bool) layout.Dimensions {
	r := u.rowOf(card, use, true)
	options := use.UseOptions()
	for i := range options {
		options[i] = use.OptionShown(options[i])
	}
	for len(r.picks) < len(options) {
		r.picks = append(r.picks, widget.Clickable{})
	}
	picked := use.Param(core.UseParamPick)
	for i, o := range options {
		if !r.picks[i].Clicked(gtx) || !card.Open() || o.Pick == picked {
			continue
		}
		s.choosing = false
		if o.Pick == "clone" && o.Path != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPath, Value: o.Path})
		}
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPick, Value: o.Pick})
	}
	if s.chooseFolder.Clicked(gtx) && card.Open() {
		s.choosing = true
		gtx.Execute(key.FocusCmd{Tag: &s.folder})
	}
	if s.useFolder.Clicked(gtx) && card.Open() {
		if p := strings.TrimSpace(s.folder.Text()); p != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPick, Value: "folder:" + p})
			s.choosing = false
		}
	}
	if s.others.Clicked(gtx) {
		s.many = !s.many
	}
	if s.its.Clicked(gtx) && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamGuardPick, Value: core.GuardIts})
	}
	if s.plain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamGuardPick, Value: core.GuardPlain})
	}
	folder, folderPicked := strings.CutPrefix(picked, "folder:")
	var rows []layout.FlexChild
	shown := 0
	for i, o := range options {
		i, o := i, o
		on := o.Pick == picked && !s.choosing
		if docked && !on && !s.many && picked != "" {
			continue
		}
		shown++
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return r.picks[i].Layout(gtx, labelled(id+":pick:"+o.Pick, func(gtx layout.Context) layout.Dimensions {
				return u.startRadio(gtx, on, o.Label, o.Reason)
			}))
		}))
		if on && o.Pick == "clone" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.cloneGuard(gtx, card, use, s, id)
			}))
		}
	}
	if docked && picked != "" && !s.many && len(options) > shown {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 22, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &s.others, id+":others", plural(len(options)-shown, "other", "others")+" ▾", theme.TextSizeSmall)
			})
		}))
	}
	if !docked || s.many || picked == "" || folderPicked {
		chosen := s.choosing || folderPicked && !s.choosing
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := "Choose a Folder…"
			why := ""
			if folderPicked {
				label, why = folder, "a folder you chose, added as a space"
			}
			return s.chooseFolder.Layout(gtx, labelled(id+":pick:folder", func(gtx layout.Context) layout.Dimensions {
				return u.startRadio(gtx, chosen, label, why)
			}))
		}))
		if s.choosing {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				u.textField(&s.folder, areaConcierge)
				return layout.Inset{Left: 22, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							border := theme.BorderLight
							if gtx.Source.Focused(&s.folder) {
								border = theme.Accent
							}
							return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								es := material.Editor(u.th.Theme, &s.folder, "~/src/a-checkout-of-it")
								es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
								return u.area(id+":folder", es.Layout)(gtx)
							})
						}),
						hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &s.useFolder, id+":use-folder", "Use This Folder", false)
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
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.radioDot(gtx, on) })
			}),
			hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if on {
					ink = theme.Text
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSizeNote, ink, middleCut(label, 72))
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if why == "" {
							return layout.Dimensions{}
						}
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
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

func (u *UI) cloneGuard(gtx layout.Context, card core.ApprovalCard, use core.ApprovalItem, s *startSheetState, id string) layout.Dimensions {
	guard := use.Param(core.UseParamGuard)
	if guard == "" {
		if why := use.Param(core.UseParamGuardUnread); why != "" {
			return layout.Inset{Left: 22, Top: 2, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Its .bento/space.yml could not be read before cloning ("+why+"): if it names its own agent command, the new tab asks before running it.")
				l.MaxLines = 0
				return u.area(id+":guard-unread", l.Layout)(gtx)
			})
		}
		return layout.Dimensions{}
	}
	files := strings.Split(use.Param(core.UseParamGuardFiles), ",")
	for len(s.files) < len(files) {
		s.files = append(s.files, widget.Clickable{})
	}
	repo, ref := use.Param(core.UseParamRepo), cmpOr(use.Param(core.UseParamGuardRef), "HEAD")
	for i, f := range files {
		if s.files[i].Clicked(gtx) {
			u.openPage("https://github.com/" + repo + "/blob/" + ref + "/" + f)
		}
	}
	pick := use.Param(core.UseParamGuardPick)
	choice := func(c *widget.Clickable, key, name, what string) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			on := pick == key
			return c.Layout(gtx, labelled(id+":guard:"+key, func(gtx layout.Context) layout.Dimensions {
				border := theme.BorderLight
				if on {
					border = theme.Accent
				}
				return u.box(gtx, border, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.startRadio(gtx, on, name, what)
				})
			}))
		})
	}
	return layout.Inset{Left: 22, Top: 4, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, sbAmber(), theme.Surface, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Its .bento/space.yml starts claude with a command of its own:").Layout),
				vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						l := u.label(theme.FontMono, theme.TextSizeMono, theme.Text, guard)
						l.MaxLines = 0
						return u.area(id+":guard", l.Layout)(gtx)
					})
				}),
				vspace(6),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "read from GitHub's copy on "+ref+", nothing cloned yet").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var children []layout.FlexChild
					for i, f := range files {
						i, f := i, f
						if i > 0 {
							children = append(children, hspace(12))
						}
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.linkSized(gtx, &s.files[i], id+":guard-file:"+f, "Open "+pathBase(f), theme.TextSizeSmall)
						}))
					}
					return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
					})
				}),
				vspace(10),
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "How claude starts in this space").Layout),
				vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						choice(&s.its, core.GuardIts, "Its Command", "runs on your Mac as you"),
						hspace(8),
						choice(&s.plain, core.GuardPlain, "Plain claude", "as bento starts it; kept for you in space.local.yml"),
					)
				}),
				vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Either holds for the space's next tabs. Space Settings › Agent changes it.")
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
			)
		})
	})
}

func pathBase(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (u *UI) startRemote(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, id string) layout.Dimensions {
	r := u.rowOf(card, it, true)
	if r.tick.Clicked(gtx) && card.Open() {
		u.sink.Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID})
	}
	return r.tick.Layout(gtx, labelled(id+":remote:"+string(it.ID), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic, c := u.icons.checked, theme.Accent
					if it.Off {
						ic, c = u.icons.unchecked, theme.TextFaint
					}
					return smallIconColour(gtx, ic, 15, c)
				}),
				hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					text := it.Title
					if it.Detail != "" {
						text += " · " + it.Detail
					}
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
			)
		})
	}))
}

func (u *UI) startBranch(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, wr *approvalRow, id string) layout.Dimensions {
	input := func(key, hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			ed, editable := u.fieldOf(card, row, wr, key, false)
			u.textField(ed, areaConcierge)
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			fill := theme.Bg
			if !editable {
				fill = theme.Surface
			}
			return u.inputBox(gtx, border, fill, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := material.Editor(u.th.Theme, ed, hint)
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
				return u.area(id+":"+key, es.Layout)(gtx)
			})
		}
	}
	if n := row.Param("pull_request"); n != "" {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(input("branch", "")),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "starts at #"+n+"'s head").Layout)
			}),
		)
	}
	base := "main"
	if o, ok := use.PickedOption(); ok && o.Base != "" {
		base = o.Base
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(0.62, input("branch", "")),
		hspace(10),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Base").Layout),
		hspace(8),
		layout.Flexed(0.38, input("base", base)),
	)
}

func (u *UI) startAgent(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, wr *approvalRow, s *startSheetState, id string) layout.Dimensions {
	for i, m := range []string{"default", "plan"} {
		if s.mode[i].Clicked(gtx) && card.Open() && row.Param("mode") != m {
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
		command = startAgentName(card, row)
		if p, _ := core.ParseUsePick(o.Pick); p.Space != "" {
			if sp, ok := u.state.Space(p.Space); ok {
				command = cmpOr(u.spaceConfigOf(sp, u.now).Agent.Command, command)
			}
		}
	default:
		command = startAgentName(card, row)
		if sp, ok := u.state.Space(core.ID(row.Param("space"))); ok {
			command = cmpOr(u.spaceConfigOf(sp, u.now).Agent.Command, command)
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
					return u.inputBox(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						if command == "" {
							return u.area(id+":agent", u.label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "waits for the choice above").Layout)(gtx)
						}
						l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, command)
						l.MaxLines = 1
						return u.area(id+":agent", l.Layout)(gtx)
					})
				}),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.segmented(gtx, id+":mode", []*widget.Clickable{&s.mode[0], &s.mode[1]}, []string{"Default", "Plan"}, []string{"default", "plan"}, on)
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
					ink = sbAmber()
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Runs in").Layout),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						border := theme.BorderLight
						if amber {
							border = sbAmber()
						}
						return u.inputBox(gtx, border, theme.Surface, u.area(id+":runs-in", u.label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout))
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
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
	words, amber = runsInWords(sb, skips)
	return words, amber, note
}

func runsInWords(sb core.Sandbox, skips bool) (words string, amber bool) {
	if !sb.On() {
		if skips {
			return "No sandbox · skips permissions: runs as you", true
		}
		return "No sandbox: runs as you", true
	}
	if l := sandbox.Loosenings(sb, ""); len(l) > 0 {
		return sb.Type.Name() + " · " + l[0].Short, true
	}
	return sb.Type.Name() + " · Balanced", false
}

func (u *UI) startFacts2(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, s *startSheetState, id string, side unit.Dp) layout.Dimensions {
	r := u.rowOf(card, row, true)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: side, Right: side, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.whereWorkCanGo(gtx, card, row, r, &s.facts, id, true)
			})
		})
}

type factsFold struct {
	details, checkAgain widget.Clickable
	open                bool
}

func (u *UI) whereWorkCanGo(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *approvalRow, fold *factsFold, id string, sheet bool) layout.Dimensions {
	return u.area(rowLabel(card, row)+":sec:where", func(gtx layout.Context) layout.Dimensions {
		return u.whereWorkBody(gtx, card, row, r, fold, id, sheet)
	})(gtx)
}

func (u *UI) whereWorkBody(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *approvalRow, fold *factsFold, id string, sheet bool) layout.Dimensions {
	if fold.details.Clicked(gtx) {
		fold.open = !fold.open
	}
	_, start := card.StartRow()
	if fold.checkAgain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.RecheckStartWork{CardID: card.ID})
	}
	if r.signIn.Clicked(gtx) {
		u.startLogin()
	}
	if r.howGitHub.Clicked(gtx) {
		u.openSettingsAt(pageGitHub)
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
		children := []layout.FlexChild{layout.Rigid(u.area(id+":facts-head", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Where the work can go").Layout))}
		if checked != "" {
			when := "checked"
			if t, err := time.Parse(time.RFC3339, checked); err == nil {
				when = "checked " + ago(gtx.Now, t)
			}
			children = append(children, layout.Rigid(u.area(id+":checked", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+when).Layout)))
			if card.Open() && start {
				children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &fold.checkAgain, id+":check-again", "Check Again", theme.TextSizeSmall)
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
				hspace(8),
				layout.Rigid(u.area(id+":checking", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Checking the sign-in, the permission and a push…").Layout)),
			)
		}))
	case !warn && !fold.open && len(facts) > 0:
		summary := factsSummary(facts, cmpOr(row.Param(core.ParamSpaceRepo), row.Param("repo")))
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.checkOK, 13, theme.PROpen)
					})
				}),
				hspace(6),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary)
							l.MaxLines = 2
							return u.area(id+":facts-summary", l.Layout)(gtx)
						}),
						hspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.linkSized(gtx, &fold.details, id+":details", "Details", theme.TextSizeSmall)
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
		if !warn && fold.open {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &fold.details, id+":details", "Less", theme.TextSizeSmall)
				})
			}))
		}
	}
	if reads := cmpOr(row.Param(core.ParamReads), readLine(row)); reads != "" {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reads)
				l.MaxLines = 0
				return u.area(rowLabel(card, row)+":sec:reads", u.area(id+":reads", l.Layout))(gtx)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{layout.Rigid(headLine), vspace(5)}, lines...)...)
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
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 16, Top: 10, Bottom: 10}.Layout(gtx, content)
		})
}

func (u *UI) startFooter(gtx layout.Context, card core.ApprovalCard, s *startSheetState, id string, folded bool) layout.Dimensions {
	return u.startFooterFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{}
		if u.conciergeSrc != nil && u.beta(core.BetaConcierge) && !folded {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &s.concierge, id+":concierge", "Write It with the Concierge")
			}))
		}
		if why := blockerWords(card); why != "" && !folded {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, why)
				l.MaxLines = 2
				return layout.Inset{Left: 12, Right: 10}.Layout(gtx, u.area(id+":blocked", l.Layout))
			}))
		} else {
			children = append(children, layout.Flexed(1, layout.Spacer{}.Layout))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &s.cancel, id+":cancel", "Cancel", false)
			}),
			hspace(8))
		if folded {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &s.startAnother, id+":start-another", "Start Another", false)
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
		label := card.ActionLabel()
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why := card.Blocked(); why != "" {
				return u.disabledButton(gtx, id+":start", label, upperFirst(why))
			}
			return u.button(gtx, &s.start, id+":start", label, true)
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 6}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "⌘↩").Layout)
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
	u.showConcierge()
	u.sink.Push(core.ConciergeType{Text: text, Submit: true})
}
