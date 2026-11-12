package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	notifWidth = 380
	notifLines = 3
	notifLit   = 2 * time.Second
)

type notifView struct {
	list                  widget.List
	cards                 map[core.ID]*notifButtons
	lines                 map[core.ID]*notifButtons
	doneAll               widget.Clickable
	earlier, clearEarlier widget.Clickable
	earlierFolded         bool
	unfolded              map[core.ID]bool
	more                  widget.Clickable
	moreMenu              menu
	unmute                widget.Clickable
	selected              int
	rows                  []notifRow
}

type notifButtons struct {
	open, done, goTo widget.Clickable
}

func (v *notifView) buttons(m *map[core.ID]*notifButtons, id core.ID) *notifButtons {
	if *m == nil {
		*m = map[core.ID]*notifButtons{}
	}
	b, ok := (*m)[id]
	if !ok {
		b = &notifButtons{}
		(*m)[id] = b
	}
	return b
}

type notifRow struct {
	label   string
	count   int
	card    []core.HistoryEntry
	earlier bool
	line    *core.HistoryEntry
	empty   bool
}

func (u *UI) openHistory() {
	v := &u.notifs
	v.selected = -1
	v.list.Axis = layout.Vertical
	v.list.Position = layout.Position{}
	u.popup = popupState{kind: popupHistory}
}

func (u *UI) toggleHistory() {
	if u.popup.kind == popupHistory {
		u.closePopup()
		return
	}
	u.openHistory()
}

func (u *UI) anyDealt() bool {
	for _, e := range u.state.History {
		if e.Dealt() {
			return true
		}
	}
	return false
}

func (u *UI) notifRows(now time.Time) []notifRow {
	h := u.state.History
	byStack := map[core.ID][]core.HistoryEntry{}
	var order []core.ID
	dealt := 0
	for i := len(h) - 1; i >= 0; i-- {
		if h[i].Dealt() {
			dealt++
			continue
		}
		if _, seen := byStack[h[i].Stack]; !seen {
			order = append(order, h[i].Stack)
		}
		byStack[h[i].Stack] = append(byStack[h[i].Stack], h[i])
	}
	for _, n := range u.state.NeedsYou() {
		if !n.Waits {
			break
		}
		e, ok := u.waitingCard(n)
		if !ok {
			continue
		}
		card, known := byStack[e.Stack]
		if slices.ContainsFunc(card, core.HistoryEntry.Holds) {
			continue
		}
		if !known {
			order = append(order, e.Stack)
		}
		byStack[e.Stack] = append([]core.HistoryEntry{e}, card...)
	}
	var waiting, news []notifRow
	for _, stack := range order {
		card := byStack[stack]
		waits := false
		for _, e := range card {
			waits = waits || e.Waiting()
		}
		if waits {
			waiting = append(waiting, notifRow{card: card})
		} else {
			news = append(news, notifRow{card: card})
		}
	}
	var rows []notifRow
	if len(waiting) > 0 {
		rows = append(append(rows, notifRow{label: "Waiting for you", count: len(waiting)}), waiting...)
	}
	if len(news) > 0 {
		rows = append(append(rows, notifRow{label: "News", count: len(news)}), news...)
	}
	if len(order) == 0 {
		rows = append(rows, notifRow{empty: true})
	}
	if dealt == 0 {
		return rows
	}
	rows = append(rows, notifRow{earlier: true, count: dealt})
	if u.notifs.earlierFolded {
		return rows
	}
	day := dayStart(now)
	for i := len(h) - 1; i >= 0; i-- {
		if !h[i].Dealt() {
			continue
		}
		if d := dayStart(h[i].At); !d.Equal(day) {
			day = d
			rows = append(rows, notifRow{label: dayLabel(now, h[i].At)})
		}
		rows = append(rows, notifRow{line: &h[i]})
	}
	return rows
}

func (u *UI) waitingCard(n core.Need) (core.HistoryEntry, bool) {
	e := core.HistoryEntry{Kind: core.PingInput, At: n.Since, AgentID: n.AgentID, CardID: n.CardID}
	if n.For == core.WaitCard {
		e.Kind = core.PingApproval
	}
	if n.WorktreeID != "" {
		return e, false
	}
	if n.AgentID == "" && n.For == core.WaitRead {
		reads := u.readsOf(core.CallerConcierge)
		if len(reads) == 0 {
			return e, false
		}
		e.Stack, e.Concierge, e.Title = "concierge", true, "Concierge"
		e.What, e.Detail = core.Waiting{Kind: core.WaitRead, Detail: reads[0].Object()}.Words()
		return e, true
	}
	if n.AgentID == "" {
		c, ok := u.state.Card(n.CardID)
		if !ok {
			return e, false
		}
		e.Stack, e.Concierge, e.Title = "concierge", true, "Concierge"
		e.What, e.Detail = core.Waiting{Kind: core.WaitCard, Detail: c.Summary()}.Words()
		return e, true
	}
	ag, ok := u.state.Agent(n.AgentID)
	if !ok {
		return e, false
	}
	e.Stack, e.Title = ag.ID, u.agentTitle(&ag)
	e.What, e.Detail = u.state.WaitingFor(&ag).Words()
	return e, true
}

func cardHolds(card []core.HistoryEntry) bool {
	return slices.ContainsFunc(card, core.HistoryEntry.Holds)
}

func (u *UI) anyDismissable() bool {
	for _, e := range u.state.History {
		if !e.Dealt() && !e.Holds() {
			return true
		}
	}
	return false
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.Local().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func dayLabel(now, t time.Time) string {
	switch days := int(dayStart(now).Sub(dayStart(t)).Hours()/24 + 0.5); days {
	case 0:
		return "Today"
	case 1:
		return "Yesterday"
	}
	return t.Local().Format("Mon 2 Jan")
}

func notifAge(now, t time.Time) string {
	if !dayStart(now).Equal(dayStart(t)) {
		return t.Local().Format("15:04")
	}
	switch d := now.Sub(t); {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	default:
		return fmt.Sprintf("%d h", int(d/time.Hour))
	}
}

func (u *UI) notifOpenWord(e core.HistoryEntry) string {
	switch {
	case !e.PR.IsZero(), e.URL != "":
		return "Open"
	case e.CardID != "":
		if c, ok := u.state.Card(e.CardID); ok && c.Open() || e.AgentID != "" {
			return "Open Its Tab"
		}
		return "Open"
	case e.AgentID != "", e.PaneID != "":
		return "Open Its Tab"
	}
	return "Open"
}

func (u *UI) openNotifCard(e core.HistoryEntry) {
	if u.popup.kind == popupHistory {
		u.closePopup()
	}
	u.sink.Push(core.SeeHistoryOf{Stack: e.Stack})
	switch {
	case !e.PR.IsZero():
		u.openPRKey(e.PR, e.Title, e.Focus)
	case e.URL != "":
		u.openPage(e.URL)
	case e.CardID != "":
		if c, ok := u.state.Card(e.CardID); ok && c.Open() {
			u.goToCard(c)
		} else if e.AgentID != "" {
			u.goToAgent(e.AgentID)
		} else if e.Concierge {
			u.showConcierge()
		}
	case e.AgentID != "":
		u.goToAgent(e.AgentID)
	case e.PaneID != "":
		u.goToPane(e.PaneID)
	case e.Concierge || e.Kind == core.PingMessage:
		u.showConcierge()
	case e.Kind == core.PingUsage:
		u.openUsagePopup()
	}
}

func (u *UI) notifMenu(now time.Time) []menuItem {
	st := u.state.Settings
	set := func(change func(*core.SetPRNotify)) func() {
		return func() {
			c := prNotifyOf(st)
			change(&c)
			u.sink.Push(c)
		}
	}
	off := st.PRNotifyOff
	items := []menuItem{{id: "history-mute", label: "Mute Notifications", sub: u.muteChoice(now)}}
	items = append(items, separator(),
		menuItem{id: "history-pr", label: "Notify Me About My Pull Requests", ticked: !off, action: set(func(c *core.SetPRNotify) { c.On = !c.On })},
		menuItem{id: "history-pr-comments", label: "Comments", ticked: !st.PRCommentsOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.Comments = !c.Comments })},
		menuItem{id: "history-pr-reviews", label: "Reviews", ticked: !st.PRReviewsOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.Reviews = !c.Reviews })},
		menuItem{id: "history-pr-checks", label: "Checks Failed on the Branch", ticked: !st.PRChecksOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.Checks = !c.Checks })},
		menuItem{id: "history-pr-checks-pass", label: "Checks Passed on the Branch", ticked: !st.PRChecksPassOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.ChecksPass = !c.ChecksPass })},
		menuItem{id: "history-pr-after-merge", label: "Checks After the Merge", ticked: !st.PRAfterMergeOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.AfterMerge = !c.AfterMerge })},
		menuItem{id: "history-pr-after-push", label: "Checks After a Push to the Default Branch", ticked: !st.PRAfterPushOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.AfterPush = !c.AfterPush })},
		menuItem{id: "history-pr-review-requests", label: "Review Requested from You", ticked: !st.PRReviewAskOff, disabled: off, action: set(func(c *core.SetPRNotify) { c.ReviewRequests = !c.ReviewRequests })},
		separator(),
		menuItem{id: "history-read-all", label: "Mark All Pull Requests as Read", disabled: len(u.state.PRNews) == 0, action: func() { u.sink.Push(core.ReadAllPRs{}) }},
		menuItem{id: "history-clear-earlier", label: "Clear Earlier", disabled: !u.anyDealt(), action: func() { u.sink.Push(core.ClearHistory{Dealt: true}) }},
		separator(),
		menuItem{id: "history-settings", label: "Notification Settings…", action: func() {
			u.closePopup()
			u.openSettingsAt(pageNotifications)
		}},
	)
	return items
}

func tomorrowMorning(now time.Time) time.Time {
	y, m, d := now.Local().Date()
	return time.Date(y, m, d+1, 8, 0, 0, 0, time.Local)
}

func (u *UI) notifMuted(gtx layout.Context) layout.Dimensions {
	until, left := muteState(u.state.Settings, gtx.Now)
	return u.area("history:muted", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.bellPaused, 14, theme.Batch)
				}),
				hspace(6),
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Batch, until).Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if left == "" {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}
					return layout.Inset{Left: 5}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeNote, theme.Batch, "· "+left).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &u.notifs.unmute, "btn:history-unmute", "Unmute", theme.TextSizeNote)
				}),
			)
		})
	})(gtx)
}

func (u *UI) notifDone(r notifRow) {
	switch {
	case r.card != nil && cardHolds(r.card):
	case r.card != nil:
		u.sink.Push(core.SeeHistoryOf{Stack: r.card[0].Stack})
	case r.line != nil:
		u.sink.Push(core.ClearHistory{ID: r.line.ID})
	}
}

func (u *UI) notifOpen(r notifRow) {
	switch {
	case r.card != nil:
		u.openNotifCard(r.card[0])
	case r.line != nil:
		u.openNotifCard(*r.line)
	case r.earlier:
		u.notifs.earlierFolded = !u.notifs.earlierFolded
	}
}

func (u *UI) notifUnfold(id core.ID, on bool) {
	v := &u.notifs
	if !on {
		delete(v.unfolded, id)
		return
	}
	if v.unfolded == nil {
		v.unfolded = map[core.ID]bool{}
	}
	v.unfolded[id] = true
}

func (u *UI) notifKey(e key.Event, rows []notifRow) {
	v := &u.notifs
	var stops []int
	at := -1
	for i, r := range rows {
		if r.card != nil || r.line != nil || r.earlier {
			if i == v.selected {
				at = len(stops)
			}
			stops = append(stops, i)
		}
	}
	switch e.Name {
	case key.NameDownArrow, key.NameUpArrow:
		if len(stops) == 0 {
			return
		}
		next := min(at+1, len(stops)-1)
		if e.Name == key.NameUpArrow {
			next = max(at-1, 0)
		}
		v.selected = stops[next]
		v.list.List.ScrollTo(v.selected)
	case key.NameReturn:
		if at >= 0 {
			u.notifOpen(rows[v.selected])
		}
	case key.NameDeleteBackward:
		if at >= 0 {
			u.notifDone(rows[v.selected])
		}
	case key.NameRightArrow, key.NameLeftArrow:
		if at < 0 {
			return
		}
		switch r := rows[v.selected]; {
		case r.line != nil:
			u.notifUnfold(r.line.ID, e.Name == key.NameRightArrow)
		case r.earlier:
			v.earlierFolded = e.Name == key.NameLeftArrow
		}
	}
}

func (u *UI) layoutHistory(gtx layout.Context) {
	p, v := &u.popup, &u.notifs
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	v.list.Axis = layout.Vertical
	rows := u.notifRows(gtx.Now)
	if v.selected >= len(rows) {
		v.selected = -1
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &p.tag, Name: key.NameRightArrow},
			key.Filter{Focus: &p.tag, Name: key.NameReturn},
			key.Filter{Focus: &p.tag, Name: key.NameDeleteBackward},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || e.Modifiers != 0 {
			continue
		}
		if e.Name == key.NameEscape {
			u.escape()
			return
		}
		u.notifKey(e, rows)
		if u.popup.kind != popupHistory {
			return
		}
	}
	if v.doneAll.Clicked(gtx) {
		u.sink.Push(core.SeeHistoryOf{All: true})
	}
	if v.unmute.Clicked(gtx) {
		u.sink.Push(core.MuteNotifications{})
	}
	if v.clearEarlier.Clicked(gtx) {
		v.earlier.Clicked(gtx)
		u.sink.Push(core.ClearHistory{Dealt: true})
	} else if v.earlier.Clicked(gtx) {
		v.earlierFolded = !v.earlierFolded
	}
	liveCards, liveLines := map[core.ID]bool{}, map[core.ID]bool{}
	for _, r := range rows {
		var b *notifButtons
		switch {
		case r.card != nil:
			liveCards[r.card[0].Stack] = true
			b = v.buttons(&v.cards, r.card[0].Stack)
		case r.line != nil:
			liveLines[r.line.ID] = true
			b = v.buttons(&v.lines, r.line.ID)
		default:
			continue
		}
		if b.done.Clicked(gtx) {
			b.open.Clicked(gtx)
			u.notifDone(r)
			continue
		}
		if r.line != nil && b.goTo.Clicked(gtx) {
			b.open.Clicked(gtx)
			u.notifOpen(r)
			return
		}
		if b.open.Clicked(gtx) {
			if r.line != nil {
				u.notifUnfold(r.line.ID, !v.unfolded[r.line.ID])
				continue
			}
			u.notifOpen(r)
			return
		}
	}
	for id := range v.cards {
		if !liveCards[id] {
			delete(v.cards, id)
		}
	}
	for id := range v.lines {
		if !liveLines[id] {
			delete(v.lines, id)
			delete(v.unfolded, id)
		}
	}
	v.moreMenu.area.Activation = pointer.ButtonPrimary
	v.moreMenu.area.AbsolutePosition = true
	v.more.Clicked(gtx)

	px := func(n int) unit.Dp { return unit.Dp(float32(n) / gtx.Metric.PxPerDp) }
	inset := layout.Inset{Top: px(u.bodyTop) + 4, Right: 8, Bottom: 12}
	u.overlayAt(gtx, layout.NE, inset, notifWidth, popupIDs[popupHistory], func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.notifHeader), layout.Rigid(hline(theme.Border))}
		if u.state.Settings.Muted(gtx.Now) {
			u.wakeForMute(gtx.Now)
			children = append(children, layout.Rigid(u.notifMuted))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutList(gtx, &v.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					side := unit.Dp(12)
					if rows[i].line != nil {
						side = 4
					}
					return layout.Inset{Left: side, Right: side, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.notifRow(gtx, rows[i], i == v.selected)
					})
				})
			})
		}))
		m := op.Record(gtx.Ops)
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		call := m.Stop()
		defer clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(6)).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		call.Add(gtx.Ops)
		return dims
	})
}

func (u *UI) notifHeader(gtx layout.Context) layout.Dimensions {
	v := &u.notifs
	some := u.anyDismissable()
	return layout.Inset{Left: 12, Right: 6, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Notifications").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !some {
					return layout.Dimensions{}
				}
				return u.linkSized(gtx, &v.doneAll, "btn:history-done-all", "Dismiss All", theme.TextSizeNote)
			}),
			hspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.moreMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.iconButton(gtx, &v.more, "btn:history-more", u.icons.more, false, 24)
				}, func() []menuItem { return u.notifMenu(gtx.Now) })
			}),
		)
	})
}

func (u *UI) notifRow(gtx layout.Context, r notifRow, selected bool) layout.Dimensions {
	v := &u.notifs
	switch {
	case r.empty:
		return u.area("history:empty", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 36, Bottom: 36}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.checkOK, 28, theme.BorderLight)
					}),
					vspace(6),
					layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.TextDim, "Nothing waits for you").Layout),
				)
			})
		})(gtx)
	case r.earlier:
		return u.notifEarlierRow(gtx, r.count, selected)
	case r.card != nil:
		b := v.buttons(&v.cards, r.card[0].Stack)
		return b.open.Layout(gtx, labelled("history-card:"+string(r.card[0].Stack), func(gtx layout.Context) layout.Dimensions {
			return u.notifCard(gtx, r.card, b, selected)
		}))
	case r.line != nil:
		b := v.buttons(&v.lines, r.line.ID)
		return b.open.Layout(gtx, labelled("history-line:"+string(r.line.ID), func(gtx layout.Context) layout.Dimensions {
			return u.notifEntry(gtx, *r.line, b, selected)
		}))
	}
	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.label).Layout)}
		if r.count > 0 {
			children = append(children, hspace(6), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, plural(r.count, "notification", "notifications")).Layout))
		}
		return u.area("history-group:"+r.label, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		})(gtx)
	})
}

func (u *UI) notifEarlierRow(gtx layout.Context, n int, selected bool) layout.Dimensions {
	v := &u.notifs
	chevron, state := u.icons.expanded, "open"
	if v.earlierFolded {
		chevron, state = u.icons.collapsed, "closed"
	}
	c := theme.TextDim
	if selected || v.earlier.Hovered() {
		c = theme.Text
	}
	return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.earlier.Layout(gtx, labelled("history-earlier:"+state, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, chevron, 14, theme.TextFaint) }),
							hspace(4),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, c, "Earlier").Layout),
							hspace(6),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, plural(n, "notification", "notifications")).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if v.earlierFolded {
									return layout.Dimensions{}
								}
								return u.linkSized(gtx, &v.clearEarlier, "btn:history-clear-earlier", "Clear", theme.TextSizeNote)
							}),
						)
					})
				}))
			}),
		)
	})
}

func entryColour(e core.HistoryEntry) color.NRGBA {
	switch {
	case e.Kind == core.PingPR:
		return newsColour(e.News)
	case e.Kind == core.PingInput || e.Kind == core.PingApproval:
		return theme.StatusColor(core.Blocked)
	}
	return theme.TextDim
}

func (u *UI) notifCard(gtx layout.Context, card []core.HistoryEntry, b *notifButtons, selected bool) layout.Dimensions {
	e := card[0]
	hot := b.open.Hovered() || selected
	holds := cardHolds(card)
	place := u.state.PlaceOf(e)
	beside := ""
	switch {
	case !e.PR.IsZero():
		beside = prNumber(e.PR)
	case place.IsZero():
		beside = e.Where
	}
	title := u.label(theme.FontUIBold, theme.TextSize, theme.Text, e.Title)
	title.MaxLines = 1
	border := theme.BorderLight
	if lit := e.At.Add(notifLit); gtx.Now.Before(lit) {
		border = theme.Accent
		u.wakeAt(lit)
	}
	if hot {
		border = theme.Accent
	}
	var whats []core.HistoryEntry
	for _, c := range card {
		dup := false
		for _, w := range whats {
			dup = dup || w.What == c.What
		}
		if !dup && len(whats) < notifLines {
			whats = append(whats, c)
		}
	}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		lines := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.notifIcon(gtx, e, false) }),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(110), 0)
						return title.Layout(gtx)
					}),
					hspace(6),
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, beside).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						m := op.Record(gtx.Ops)
						age := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, notifAge(gtx.Now, e.At)).Layout(gtx)
						ageCall := m.Stop()
						if holds {
							ageCall.Add(gtx.Ops)
							return age
						}
						m = op.Record(gtx.Ops)
						btn := u.linkSized(gtx, &b.done, "history-done:"+string(e.Stack), "Dismiss", theme.TextSizeSmall)
						btnCall := m.Stop()
						slot := image.Pt(max(age.Size.X, btn.Size.X), max(age.Size.Y, btn.Size.Y))
						shown, call := age, ageCall
						if hot {
							shown, call = btn, btnCall
						}
						t := op.Offset(image.Pt(slot.X-shown.Size.X, (slot.Y-shown.Size.Y)/2)).Push(gtx.Ops)
						call.Add(gtx.Ops)
						t.Pop()
						return layout.Dimensions{Size: slot}
					}),
				)
			}),
		}
		if !place.IsZero() {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 22, Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.notifWhere(gtx, place) })
			}))
		}
		for i, w := range whats {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 22, Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					what := layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSizeNote, entryColour(w), w.What).Layout)
					if len(whats) == 1 || i == 0 {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, what)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, what,
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, notifAge(gtx.Now, w.At)).Layout))
				})
			}))
		}
		if e.Detail != "" {
			detail := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, e.Detail)
			detail.MaxLines = 1
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 22, Top: 1}.Layout(gtx, detail.Layout)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
	call := m.Stop()
	rect := image.Rectangle{Max: dims.Size}
	fillRoundRectAt(gtx, rect, theme.SurfaceRaised, gtx.Dp(8))
	u.strokes.rrect(gtx, rect, gtx.Dp(8), 1, border)
	call.Add(gtx.Ops)
	if e.At.After(dayStart(gtx.Now)) {
		u.wakeAt(gtx.Now.Add(time.Minute))
	}
	return dims
}

func (u *UI) notifWhere(gtx layout.Context, p core.HistoryPlace) layout.Dimensions {
	faint := func(s string) layout.Widget {
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, s).Layout
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.branch, 12, theme.TextFaint)
		}),
		hspace(4),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.Space).Layout),
	}
	switch {
	case p.Worktree != "":
		wt := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, p.Worktree)
		wt.MaxLines = 1
		children = append(children, hspace(4), layout.Rigid(faint("›")), hspace(4), layout.Flexed(1, wt.Layout))
	case p.Branch != "":
		tail := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+p.Branch+", no worktree")
		tail.MaxLines = 1
		children = append(children, layout.Flexed(1, tail.Layout))
	}
	id := "history-where:" + p.Space
	if p.Worktree != "" {
		id += "/" + p.Worktree
	} else if p.Branch != "" {
		id += "/" + p.Branch + ", no worktree"
	}
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) notifEntryWhere(gtx layout.Context, p core.HistoryPlace) layout.Dimensions {
	if p.IsZero() {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	space := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.Space)
	space.MaxLines = 1
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.branch, 11, theme.TextFaint)
		}),
		hspace(3),
	}
	id := "history-where:" + p.Space
	if p.Worktree == "" {
		children = append(children, layout.Rigid(space.Layout))
	} else {
		id += "/" + p.Worktree
		wt := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, p.Worktree)
		wt.MaxLines = 1
		m := op.Record(gtx.Ops)
		tail := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			hspace(4),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "›").Layout),
			hspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(140))
				return wt.Layout(gtx)
			}),
		)
		tailCall := m.Stop()
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-tail.Size.X, 0)
				return space.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tailCall.Add(gtx.Ops)
				return tail
			}),
		)
	}
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})(gtx)
}

func entryWhat(e core.HistoryEntry) string {
	if e.Gone == "" {
		return e.What
	}
	return e.What + " · " + strings.ToLower(e.Gone[:1]) + e.Gone[1:]
}

func (u *UI) notifEntry(gtx layout.Context, e core.HistoryEntry, b *notifButtons, selected bool) layout.Dimensions {
	if u.notifs.unfolded[e.ID] {
		return u.notifEntryOpen(gtx, e, b, selected)
	}
	hot := b.open.Hovered() || selected
	place := u.state.PlaceOf(e)
	id := string(e.ID)
	title := u.label(theme.FontUI, theme.TextSize, theme.Text, e.Title)
	title.MaxLines = 1
	what := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, entryWhat(e))
	what.MaxLines = 1
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 8, Right: 8, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.notifIcon(gtx, e, true) })
			}),
			hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				width := gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.titleAndNumber(gtx, title, e.PR) }),
							hspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								m := op.Record(gtx.Ops)
								when := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.At.Local().Format("15:04")).Layout(gtx)
								whenCall := m.Stop()
								m = op.Record(gtx.Ops)
								btns := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.linkSized(gtx, &b.goTo, "history-open:"+id, u.notifOpenWord(e), theme.TextSizeSmall)
									}),
									hspace(6),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.textButton(gtx, &b.done, "history-clear:"+id, "×")
									}),
								)
								btnsCall := m.Stop()
								slot := image.Pt(max(when.Size.X, btns.Size.X), max(when.Size.Y, btns.Size.Y))
								shown, call := when, whenCall
								if hot {
									shown, call = btns, btnsCall
								}
								t := op.Offset(image.Pt(slot.X-shown.Size.X, (slot.Y-shown.Size.Y)/2)).Push(gtx.Ops)
								call.Add(gtx.Ops)
								t.Pop()
								return layout.Dimensions{Size: slot}
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, what.Layout),
								hspace(10),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, width*3/5)
									return u.notifEntryWhere(gtx, place)
								}),
							)
						})
					}),
				)
			}),
		)
	})
	call := m.Stop()
	if hot {
		fillRoundRect(gtx, dims.Size, theme.Hover, gtx.Dp(6))
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) titleAndNumber(gtx layout.Context, title material.LabelStyle, pr core.PRKey) layout.Dimensions {
	if pr.IsZero() {
		return title.Layout(gtx)
	}
	ngtx := gtx
	ngtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	num := u.label(theme.FontUI, theme.TextSize, theme.TextDim, prNumber(pr)).Layout(ngtx)
	numCall := m.Stop()
	gap := gtx.Dp(5)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-num.Size.X-gap, 0)
			gtx.Constraints.Min.X = 0
			return title.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			t := op.Offset(image.Pt(gap, 0)).Push(gtx.Ops)
			numCall.Add(gtx.Ops)
			t.Pop()
			return layout.Dimensions{Size: image.Pt(num.Size.X+gap, num.Size.Y), Baseline: num.Baseline}
		}),
	)
}

func (u *UI) notifEntryOpen(gtx layout.Context, e core.HistoryEntry, b *notifButtons, selected bool) layout.Dimensions {
	place := u.state.PlaceOf(e)
	id := string(e.ID)
	name := e.Title
	if !e.PR.IsZero() {
		name += " " + prNumber(e.PR)
	}
	border := theme.BorderLight
	if selected {
		border = theme.Accent
	}
	text := func(c color.NRGBA, s string, top unit.Dp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: top}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeNote, c, s).Layout)
		})
	}
	return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 8, Right: 10, Top: 8, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.notifIcon(gtx, e, true) })
				}),
				hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					rows := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
								layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSize, theme.Text, name).Layout),
								hspace(10),
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.At.Local().Format("15:04")).Layout),
							)
						}),
					}
					if !place.IsZero() {
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.notifWhere(gtx, place) })
						}))
					} else if e.Where != "" {
						rows = append(rows, text(theme.TextDim, e.Where, 2))
					}
					rows = append(rows, text(theme.Text, entryWhat(e), 4))
					if e.Detail != "" {
						rows = append(rows, text(theme.TextDim, e.Detail, 2))
					}
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.smallButton(gtx, &b.goTo, "history-goto:"+id, u.notifOpenWord(e), false)
								}),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.quietLink(gtx, &b.done, "history-remove:"+id, "Remove")
								}),
							)
						})
					}))
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				}),
			)
		})
		call := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		fillRoundRectAt(gtx, rect, theme.SurfaceRaised, gtx.Dp(8))
		u.strokes.rrect(gtx, rect, gtx.Dp(8), 1, border)
		call.Add(gtx.Ops)
		return dims
	})
}

func (u *UI) notifIcon(gtx layout.Context, e core.HistoryEntry, dim bool) layout.Dimensions {
	switch {
	case e.Kind == core.PingPR && dim:
		return smallIconColour(gtx, u.newsGlyph(e.News), 14, theme.TextFaint)
	case e.Kind == core.PingPR:
		return u.newsIcon(gtx, e.News, 14)
	case e.Concierge || e.Kind == core.PingMessage:
		c := theme.Accent
		if dim {
			c = theme.TextFaint
		}
		return hatIcon(gtx, gtx.Dp(14), c)
	case e.Kind == core.PingUsage:
		c := theme.Batch
		if dim {
			c = theme.TextFaint
		}
		return smallIconColour(gtx, u.icons.usage(), 14, c)
	}
	status := core.Done
	if e.Kind == core.PingInput || e.Kind == core.PingApproval {
		status = core.Blocked
	}
	c := theme.StatusColor(status)
	if dim {
		c = theme.TextFaint
	}
	box, dot := gtx.Dp(14), gtx.Dp(theme.Dot)
	t := op.Offset(image.Pt((box-dot)/2, (box-dot)/2)).Push(gtx.Ops)
	filledDot(gtx, c, dot)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(box, box)}
}

func (u *UI) notifBell(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	n, waiting := u.state.HistoryNew()
	muted := u.state.Settings.Muted(gtx.Now)
	ic, state, fill := u.icons.bell, "", color.NRGBA{}
	if muted {
		ic = u.icons.bellPaused
	}
	switch {
	case waiting:
		state, fill = "waiting", theme.StatusColor(core.Blocked)
	case n > 0:
		state, fill = "news", theme.Accent
	}
	open := u.popup.kind == popupHistory
	dims := u.bellTip(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.iconButton(gtx, c, "btn:notifications", ic, open, 28)
	})
	if muted {
		labelledBox("notifications:muted", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
	}
	if state == "" {
		return dims
	}
	size, ring := gtx.Dp(7), gtx.Dp(1.5)
	t := op.Offset(image.Pt(dims.Size.X-size-gtx.Dp(4), gtx.Dp(4))).Push(gtx.Ops)
	labelledBox("notifications:"+state, func(gtx layout.Context) layout.Dimensions {
		r := op.Offset(image.Pt(-ring, -ring)).Push(gtx.Ops)
		filledDot(gtx, theme.Surface, size+2*ring)
		r.Pop()
		return filledDot(gtx, fill, size)
	})(gtx)
	t.Pop()
	return dims
}
