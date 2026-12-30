package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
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

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	first                 []core.ID
	more                  widget.Clickable
	moreMenu              menus.Menu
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

func (u *UI) OpenHistory() {
	v := &u.notifs
	v.first = nil
	v.selected = -1
	v.list.Axis = layout.Vertical
	v.list.Position = layout.Position{}
	u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.NotificationList++ })
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupHistory}}
}

func (u *UI) OpenHistoryOn(stacks []core.ID) {
	u.OpenHistory()
	u.notifs.first = stacks
}

func (u *UI) toggleHistory() {
	if u.popup.Kind == uiview.PopupHistory {
		u.ClosePopup()
		return
	}
	u.OpenHistory()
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
	var from []notifRow
	from, waiting = u.fromTheNotification(from, waiting)
	from, news = u.fromTheNotification(from, news)
	u.inBannersOrder(from)
	var rows []notifRow
	if len(from) > 0 {
		rows = append(append(rows, notifRow{label: "From the notification", count: len(from)}), from...)
	}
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
	day := settingsview.DayStart(now)
	for i := len(h) - 1; i >= 0; i-- {
		if !h[i].Dealt() {
			continue
		}
		if d := settingsview.DayStart(h[i].At); !d.Equal(day) {
			day = d
			rows = append(rows, notifRow{label: dayLabel(now, h[i].At)})
		}
		rows = append(rows, notifRow{line: &h[i]})
	}
	return rows
}

func (u *UI) fromTheNotification(from, rows []notifRow) ([]notifRow, []notifRow) {
	first := u.notifs.first
	if len(first) == 0 {
		return from, rows
	}
	rest := rows[:0:0]
	for _, r := range rows {
		if slices.Contains(first, r.card[0].Stack) {
			from = append(from, r)
		} else {
			rest = append(rest, r)
		}
	}
	return from, rest
}

func (u *UI) inBannersOrder(rows []notifRow) {
	first := u.notifs.first
	slices.SortStableFunc(rows, func(a, b notifRow) int {
		return slices.Index(first, a.card[0].Stack) - slices.Index(first, b.card[0].Stack)
	})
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
		reads := u.ReadsOf(core.CallerConcierge)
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
	e.Stack, e.Title = ag.ID, u.AgentTitle(&ag)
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

func dayLabel(now, t time.Time) string {
	switch days := int(settingsview.DayStart(now).Sub(settingsview.DayStart(t)).Hours()/24 + 0.5); days {
	case 0:
		return "Today"
	case 1:
		return "Yesterday"
	}
	return t.Local().Format("Mon 2 Jan")
}

func notifAge(now, t time.Time) string {
	if !settingsview.DayStart(now).Equal(settingsview.DayStart(t)) {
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
	if u.popup.Kind == uiview.PopupHistory {
		u.ClosePopup()
	}
	u.sink.Push(core.SeeHistoryOf{Stack: e.Stack})
	switch {
	case !e.PR.IsZero():
		u.OpenPRKey(e.PR, e.Title, e.Focus)
	case e.URL != "":
		u.OpenPage(e.URL)
	case e.CardID != "":
		if c, ok := u.state.Card(e.CardID); ok && c.Open() {
			u.GoToCard(c)
		} else if e.AgentID != "" {
			u.GoToAgent(e.AgentID)
		} else if e.Concierge {
			u.ShowConcierge()
		}
	case e.AgentID != "":
		u.GoToAgent(e.AgentID)
	case e.PaneID != "":
		u.GoToPane(e.PaneID)
	case e.Concierge || e.Kind == core.PingMessage:
		u.ShowConcierge()
	case e.Kind == core.PingUsage:
		u.OpenUsagePopup()
	}
}

func (u *UI) notifMenu(now time.Time) []menus.MenuItem {
	st := u.state.Settings
	set := func(change func(*core.SetPRNotify)) func() {
		return func() {
			c := settingsview.PrNotifyOf(st)
			change(&c)
			u.sink.Push(c)
		}
	}
	off := st.PRNotifyOff
	var allOff, noneShown, noneUnread, noEarlier string
	if off {
		allOff = "all are off"
	}
	if len(u.ShownPings()) == 0 {
		noneShown = "none showing"
	}
	if len(u.state.PRNews) == 0 {
		noneUnread = "none unread"
	}
	if !u.anyDealt() {
		noEarlier = "nothing earlier"
	}
	items := []menus.MenuItem{{Id: "history-mute", Label: "Mute Notifications", Sub: u.muteChoice(now)}}
	items = append(items, menus.Separator(),
		menus.MenuItem{Id: "history-pr", Label: "Notify Me About My Pull Requests", Ticked: !off, Action: set(func(c *core.SetPRNotify) { c.On = !c.On })},
		menus.MenuItem{Id: "history-pr-comments", Label: "Comments", Ticked: !st.PRCommentsOff, Action: set(func(c *core.SetPRNotify) { c.Comments = !c.Comments })}.Unless(allOff),
		menus.MenuItem{Id: "history-pr-reviews", Label: "Reviews", Ticked: !st.PRReviewsOff, Action: set(func(c *core.SetPRNotify) { c.Reviews = !c.Reviews })}.Unless(allOff),
		menus.MenuItem{Id: "history-pr-checks", Label: "Checks Failed on the Branch", Ticked: !st.PRChecksOff, Action: set(func(c *core.SetPRNotify) { c.Checks = !c.Checks })}.Unless(allOff),
		menus.MenuItem{Id: "history-pr-checks-pass", Label: "Checks Passed on the Branch", Ticked: !st.PRChecksPassOff, Action: set(func(c *core.SetPRNotify) { c.ChecksPass = !c.ChecksPass })}.Unless(allOff),
		menus.MenuItem{Id: "history-pr-after-merge", Label: "Checks After the Merge", Ticked: !st.PRAfterMergeOff, Action: set(func(c *core.SetPRNotify) { c.AfterMerge = !c.AfterMerge })}.Unless(allOff),
		menus.MenuItem{Id: "history-pr-after-push", Label: "Checks After a Push to the Default Branch", Ticked: !st.PRAfterPushOff, Action: set(func(c *core.SetPRNotify) { c.AfterPush = !c.AfterPush })}.Unless(allOff),
		menus.MenuItem{Id: "history-pr-review-requests", Label: "Review Requested from You", Ticked: !st.PRReviewAskOff, Action: set(func(c *core.SetPRNotify) { c.ReviewRequests = !c.ReviewRequests })}.Unless(allOff),
		menus.Separator(),
		menus.MenuItem{Id: "history-dismiss-notices", Label: "Dismiss All Notifications", Hint: u.Hint(keymap.DismissAllNotifications), Of: keymap.DismissAllNotifications, Action: func() { u.DismissAllPings(now) }}.Unless(noneShown),
		menus.MenuItem{Id: "history-read-all", Label: "Mark All Pull Requests as Read", Action: func() { u.sink.Push(core.ReadAllPRs{}) }}.Unless(noneUnread),
		menus.MenuItem{Id: "history-clear-earlier", Label: "Clear Earlier", Action: func() { u.sink.Push(core.ClearHistory{Dealt: true}) }}.Unless(noEarlier),
		menus.Separator(),
		menus.MenuItem{Id: "history-settings", Label: "Notification Settings…", Action: func() {
			u.ClosePopup()
			u.OpenSettingsAt(uiview.PageNotifications)
		}},
	)
	return items
}

func (u *UI) notifMuted(gtx layout.Context) layout.Dimensions {
	until, left := muteState(u.state.Settings, gtx.Now)
	return u.Area("history:muted", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.BellPaused, 14, theme.Batch)
				}),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Batch, until).Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if left == "" {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}
					return layout.Inset{Left: 5}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.Batch, "· "+left).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &u.notifs.unmute, "btn:history-unmute", "Unmute", theme.TextSizeNote)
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

const historyList = "history"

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
	if keymap.Dismisses(e) {
		if at >= 0 {
			u.notifDone(rows[v.selected])
		}
		return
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
	case key.NameRightArrow, key.NameLeftArrow:
		if at < 0 {
			return
		}
		right := e.Name == key.NameRightArrow
		switch r := rows[v.selected]; {
		case r.line != nil && right && v.unfolded[r.line.ID]:
			u.EnterRowButtons(historyList)
		case r.line != nil:
			u.notifUnfold(r.line.ID, right)
		case r.earlier && right && !v.earlierFolded:
			u.EnterRowButtons(historyList)
		case r.earlier:
			v.earlierFolded = !right
		case r.card != nil && right:
			u.EnterRowButtons(historyList)
		}
	}
}

func (u *UI) layoutHistory(gtx layout.Context) {
	p, v := &u.popup, &u.notifs
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	v.list.Axis = layout.Vertical
	rows := u.notifRows(gtx.Now)
	if v.selected >= len(rows) {
		v.selected = -1
	}
	u.popupRowButtonKeys(gtx, historyList, &p.Tag, func(dir int) {
		name := key.NameDownArrow
		if dir < 0 {
			name = key.NameUpArrow
		}
		u.notifKey(key.Event{Name: name, State: key.Press}, rows)
	})
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameRightArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn},
			key.Filter{Focus: &p.Tag, Name: key.NameDeleteBackward},
			key.Filter{Focus: &p.Tag, Name: key.NameDeleteForward},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || e.Modifiers != 0 {
			continue
		}
		if e.Name == key.NameEscape {
			u.Escape()
			return
		}
		u.notifKey(e, rows)
		if u.popup.Kind != uiview.PopupHistory {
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
		u.FocusAtFramesEnd(&p.Tag)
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
			u.FocusAtFramesEnd(&p.Tag)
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
	v.moreMenu.Area.Activation = pointer.ButtonPrimary
	v.moreMenu.Area.AbsolutePosition = true
	v.more.Clicked(gtx)

	px := func(n int) unit.Dp { return unit.Dp(float32(n) / gtx.Metric.PxPerDp) }
	inset := layout.Inset{Top: px(u.bodyTop) + 4, Right: 8, Bottom: 12}
	u.OverlayAt(gtx, layout.NE, inset, notifWidth, uiview.PopupIDs[uiview.PopupHistory], func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.notifHeader), layout.Rigid(kit.Hline(theme.Border))}
		if u.state.Settings.Muted(gtx.Now) {
			u.wakeForMute(gtx.Now)
			children = append(children, layout.Rigid(u.notifMuted))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.LayoutList(gtx, &v.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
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
		event.Op(gtx.Ops, &p.Tag)
		call.Add(gtx.Ops)
		return dims
	})
}

func (u *UI) notifHeader(gtx layout.Context) layout.Dimensions {
	v := &u.notifs
	some := u.anyDismissable()
	return layout.Inset{Left: 12, Right: 6, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Notifications").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !some {
					return layout.Dimensions{}
				}
				return u.LinkSized(gtx, &v.doneAll, "btn:history-done-all", "Dismiss All", theme.TextSizeNote)
			}),
			kit.Hspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.moreMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.IconButton(gtx, &v.more, "btn:history-more", u.icons.More, false, 24)
				}, func() []menus.MenuItem { return u.notifMenu(gtx.Now) })
			}),
		)
	})
}

func (u *UI) notifRow(gtx layout.Context, r notifRow, selected bool) layout.Dimensions {
	v := &u.notifs
	switch {
	case r.empty:
		return u.Area("history:empty", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 36, Bottom: 36}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox("history:empty-icon", func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.CheckOK, 28, theme.BorderLight)
					})),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return kit.LabelBox(gtx, "history:empty-line", u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, "Nothing waits for you").Layout)
					}),
				)
			})
		})(gtx)
	case r.earlier:
		return u.notifEarlierRow(gtx, r.count, selected)
	case r.card != nil:
		b := v.buttons(&v.cards, r.card[0].Stack)
		return b.open.Layout(gtx, kit.Labelled("history-card:"+string(r.card[0].Stack), func(gtx layout.Context) layout.Dimensions {
			return u.notifCard(gtx, r.card, b, selected)
		}))
	case r.line != nil:
		b := v.buttons(&v.lines, r.line.ID)
		return b.open.Layout(gtx, kit.Labelled("history-line:"+string(r.line.ID), func(gtx layout.Context) layout.Dimensions {
			return u.notifEntry(gtx, *r.line, b, selected)
		}))
	}
	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.label).Layout)}
		if r.count > 0 {
			children = append(children, kit.Hspace(6), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kit.Plural(r.count, "notification", "notifications")).Layout))
		}
		return u.Area("history-group:"+r.label, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		})(gtx)
	})
}

func (u *UI) notifEarlierRow(gtx layout.Context, n int, selected bool) layout.Dimensions {
	v := &u.notifs
	chevron, state := u.icons.Expanded, "open"
	if v.earlierFolded {
		chevron, state = u.icons.Collapsed, "closed"
	}
	c := theme.TextDim
	if selected || v.earlier.Hovered() {
		c = theme.Text
	}
	return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.earlier.Layout(gtx, kit.Labelled("history-earlier:"+state, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, chevron, 14, theme.TextFaint)
							}),
							kit.Hspace(4),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, c, "Earlier").Layout),
							kit.Hspace(6),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kit.Plural(n, "notification", "notifications")).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if v.earlierFolded {
									return layout.Dimensions{}
								}
								u.ListRowButton(historyList, &v.clearEarlier, "Clear", selected)
								return u.LinkSized(gtx, &v.clearEarlier, "btn:history-clear-earlier", "Clear", theme.TextSizeNote)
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
		return shipview.NewsColour(e.News)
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
		beside = shipview.PrNumber(e.PR)
	case place.IsZero():
		beside = e.Where
	}
	title := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, e.Title)
	title.MaxLines = 2
	litNow := false
	if lit := e.At.Add(notifLit); gtx.Now.Before(lit) {
		litNow = true
		u.WakeAt(lit)
	}
	var whats []core.HistoryEntry
	more := 0
	for _, c := range card {
		dup := false
		for _, w := range whats {
			dup = dup || w.What == c.What
		}
		switch {
		case !dup && len(whats) < notifLines:
			whats = append(whats, c)
		case e.Kind == core.PingChange:
			more++
		}
	}
	if e.Kind == core.PingChange {
		place, beside = core.HistoryPlace{}, ""
	}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		lines := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				first := u.firstLine(gtx)
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(first(func(gtx layout.Context) layout.Dimensions { return u.notifIcon(gtx, e, false) })),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(110), 0)
						return title.Layout(gtx)
					}),
					kit.Hspace(6),
					layout.Flexed(1, first(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, beside).Layout)),
					layout.Rigid(first(func(gtx layout.Context) layout.Dimensions {
						m := op.Record(gtx.Ops)
						age := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, notifAge(gtx.Now, e.At)).Layout(gtx)
						ageCall := m.Stop()
						if holds {
							ageCall.Add(gtx.Ops)
							return age
						}
						m = op.Record(gtx.Ops)
						u.ListRowButton(historyList, &b.done, "Dismiss", selected)
						btn := u.LinkSized(gtx, &b.done, "history-done:"+string(e.Stack), "Dismiss", theme.TextSizeSmall)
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
					})),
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
					what := layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeNote, entryColour(w), w.What).Layout)
					if len(whats) == 1 || i == 0 {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, what)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, what,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, notifAge(gtx.Now, w.At)).Layout))
				})
			}))
		}
		if more > 0 {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 22, Top: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "+"+strconv.Itoa(more)+" more").Layout)
			}))
		}
		if e.Detail != "" {
			detail := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, e.Detail)
			detail.MaxLines = 1
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 22, Top: 1}.Layout(gtx, detail.Layout)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
	call := m.Stop()
	rect := image.Rectangle{Max: dims.Size}
	u.notifSurface(gtx, rect, selected || litNow)
	call.Add(gtx.Ops)
	if e.At.After(settingsview.DayStart(gtx.Now)) {
		u.WakeAt(gtx.Now.Add(time.Minute))
	}
	return dims
}

func (u *UI) notifWhere(gtx layout.Context, p core.HistoryPlace) layout.Dimensions {
	faint := func(s string) layout.Widget {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, s).Layout
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.icons.Branch, 12, theme.TextFaint)
		}),
		kit.Hspace(4),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.Space).Layout),
	}
	switch {
	case p.Worktree != "":
		wt := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, p.Worktree)
		wt.MaxLines = 1
		children = append(children, kit.Hspace(4), layout.Rigid(faint("›")), kit.Hspace(4), layout.Flexed(1, wt.Layout))
	case p.Branch != "":
		tail := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+p.Branch+", no worktree")
		tail.MaxLines = 1
		children = append(children, layout.Flexed(1, tail.Layout))
	}
	id := "history-where:" + p.Space
	if p.Worktree != "" {
		id += "/" + p.Worktree
	} else if p.Branch != "" {
		id += "/" + p.Branch + ", no worktree"
	}
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) notifEntryWhere(gtx layout.Context, p core.HistoryPlace) layout.Dimensions {
	if p.IsZero() {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	space := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.Space)
	space.MaxLines = 1
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.icons.Branch, 11, theme.TextFaint)
		}),
		kit.Hspace(3),
	}
	id := "history-where:" + p.Space
	if p.Worktree == "" {
		children = append(children, layout.Rigid(space.Layout))
	} else {
		id += "/" + p.Worktree
		wt := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, p.Worktree)
		wt.MaxLines = 1
		m := op.Record(gtx.Ops)
		tail := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			kit.Hspace(4),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "›").Layout),
			kit.Hspace(4),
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
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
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
	title := u.Label(theme.FontUI, theme.TextSize, theme.Text, e.Title)
	title.MaxLines = 1
	what := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, entryWhat(e))
	what.MaxLines = 1
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 8, Right: 8, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.notifIcon(gtx, e, true) })
			}),
			kit.Hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				width := gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.titleAndNumber(gtx, title, e.PR) }),
							kit.Hspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								m := op.Record(gtx.Ops)
								when := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.At.Local().Format("15:04")).Layout(gtx)
								whenCall := m.Stop()
								m = op.Record(gtx.Ops)
								u.NoTabStop(&b.goTo)
								u.NoTabStop(&b.done)
								btns := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.LinkSized(gtx, &b.goTo, "history-open:"+id, u.notifOpenWord(e), theme.TextSizeSmall)
									}),
									kit.Hspace(6),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.TextButton(gtx, &b.done, "history-clear:"+id, "×")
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
								kit.Hspace(10),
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
		kit.RowFace(gtx, dims.Size, theme.Hover)
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) notifSurface(gtx layout.Context, rect image.Rectangle, ringed bool) {
	r := min(gtx.Dp(theme.RadiusWindow), min(rect.Dx(), rect.Dy())/2)
	kit.FillRoundRectAt(gtx, rect, theme.Popup, r)
	if ringed {
		u.Strokes.Band(gtx, rect, r, max(1, gtx.Dp(kit.RingWidth)), theme.Accent)
		return
	}
	u.Strokes.Rrect(gtx, rect, r, 1, kit.SurfaceEdge())
}

func (u *UI) titleAndNumber(gtx layout.Context, title material.LabelStyle, pr core.PRKey) layout.Dimensions {
	if pr.IsZero() {
		return title.Layout(gtx)
	}
	ngtx := gtx
	ngtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	num := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, shipview.PrNumber(pr)).Layout(ngtx)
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
		name += " " + shipview.PrNumber(e.PR)
	}
	text := func(c color.NRGBA, s string, top unit.Dp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: top}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, c, s).Layout)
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
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					rows := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
								layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, name).Layout),
								kit.Hspace(10),
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.At.Local().Format("15:04")).Layout),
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
							u.ListRowButton(historyList, &b.goTo, "Open", selected)
							u.ListRowButton(historyList, &b.done, "Remove", selected)
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.SmallButton(gtx, &b.goTo, "history-goto:"+id, u.notifOpenWord(e), false)
								}),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.QuietLink(gtx, &b.done, "history-remove:"+id, "Remove")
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
		u.notifSurface(gtx, rect, selected)
		call.Add(gtx.Ops)
		return dims
	})
}

func (u *UI) firstLine(gtx layout.Context) func(layout.Widget) layout.Widget {
	m := op.Record(gtx.Ops)
	line := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "X").Layout(gtx).Size.Y
	m.Stop()
	return func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			m := op.Record(gtx.Ops)
			dims := w(gtx)
			call := m.Stop()
			defer op.Offset(image.Pt(0, max(line-dims.Size.Y, 0)/2)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			dims.Size.Y = max(dims.Size.Y, line)
			return dims
		}
	}
}

func (u *UI) notifIcon(gtx layout.Context, e core.HistoryEntry, dim bool) layout.Dimensions {
	switch {
	case e.Kind == core.PingPR && dim:
		return kit.SmallIconColour(gtx, u.NewsGlyph(e.News), 14, theme.TextFaint)
	case e.Kind == core.PingPR:
		return u.NewsIcon(gtx, e.News, 14)
	case e.Concierge || e.Kind == core.PingMessage:
		c := theme.Accent
		if dim {
			c = theme.TextFaint
		}
		return kit.ConciergeMark(gtx, gtx.Dp(14), c)
	case e.Kind == core.PingUsage:
		c := theme.Batch
		if dim {
			c = theme.TextFaint
		}
		return kit.SmallIconColour(gtx, u.icons.Usage(), 14, c)
	}
	if e.Kind == core.PingChange {
		return kit.SmallIconColour(gtx, u.icons.Tick, 14, theme.TextDim)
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
	uiview.FilledDot(gtx, c, dot)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(box, box)}
}

func (u *UI) bellCount(gtx layout.Context, bell image.Point, n int) {
	m := op.Record(gtx.Ops)
	l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextOnAccent, strconv.Itoa(n))
	text := layout.Inset{Left: 4, Right: 4}.Layout(gtx, l.Layout)
	call := m.Stop()
	h := max(gtx.Dp(13), text.Size.Y)
	size := image.Pt(max(h, text.Size.X), h)
	ring := gtx.Dp(1.5)
	at := image.Pt(bell.X-size.X+gtx.Dp(3), 0)
	t := op.Offset(at).Push(gtx.Ops)
	defer t.Pop()
	kit.LabelledBox("notifications:balloons-waiting", func(gtx layout.Context) layout.Dimensions {
		kit.FillRoundRectAt(gtx, image.Rect(-ring, -ring, size.X+ring, size.Y+ring), theme.Surface, size.Y/2+ring)
		kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.Accent, size.Y/2)
		c := op.Offset(image.Pt((size.X-text.Size.X)/2, (size.Y-text.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		c.Pop()
		return layout.Dimensions{Size: size}
	})(gtx)
}

func (u *UI) notifBell(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	n, waiting := u.state.HistoryNew()
	muted := u.state.Settings.Muted(gtx.Now)
	ic, state, fill := u.icons.Bell, "", color.NRGBA{}
	if muted {
		ic = u.icons.BellPaused
	}
	switch {
	case waiting:
		state, fill = "waiting", theme.StatusColor(core.Blocked)
	case n > 0:
		state, fill = "news", theme.Accent
	}
	open := u.popup.Kind == uiview.PopupHistory
	dims := u.bellTip(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, c, "btn:notifications", ic, open, 28)
	})
	if u.KeysHeld {
		u.HeldKey(gtx, "btn:notifications", keymap.NotificationHistory, dims.Size, kit.KeyOnCorner)
	}
	if muted {
		kit.LabelledBox("notifications:muted", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
	}
	if u.waitWords() != "" {
		u.bellCount(gtx, dims.Size, u.balloonsWaiting)
		return dims
	}
	if state == "" {
		return dims
	}
	size, ring := gtx.Dp(7), gtx.Dp(1.5)
	t := op.Offset(image.Pt(dims.Size.X-size-gtx.Dp(4), gtx.Dp(4))).Push(gtx.Ops)
	kit.LabelledBox("notifications:"+state, func(gtx layout.Context) layout.Dimensions {
		r := op.Offset(image.Pt(-ring, -ring)).Push(gtx.Ops)
		uiview.FilledDot(gtx, theme.Surface, size+2*ring)
		r.Pop()
		return uiview.FilledDot(gtx, fill, size)
	})(gtx)
	t.Pop()
	return dims
}
