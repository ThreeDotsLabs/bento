package shipview

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/prsend"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) prFactsOf(wt core.ID, from uiview.PrSendFrom) prsend.Facts {
	var d forge.Detail
	read := false
	if u.Pulls() != nil {
		d, read = u.Pulls().PRDetail(wt, from.Number)
	}
	need := prsend.Need{Number: from.Number, Failed: from.Failed, Weak: from.Weak, Unread: from.Unread, News: from.News, One: from.One}
	f := prsend.FactsOf(d, read, need, u.newsFrom(u.State().PRKeyOf(wt, from.Number)))
	if !f.Read && !from.One {
		f.WhyUnread, f.SignedOut = u.prSendWhyUnread(wt, from.Number)
	}
	return f
}

func (u *ShipView) prSendWhyUnread(wt core.ID, number int) (why string, signedOut bool) {
	if u.Pulls() == nil {
		return "", false
	}
	w := u.WordsOf(wt)
	if !u.HostAuthOf(wt).LoggedIn {
		return "not signed in to " + w.Site, true
	}
	read := u.Pulls().PRDetailRead(wt, number)
	err := kit.CmpOr(read.Err, u.Pulls().PRDetailError(wt, number))
	switch {
	case read.Reading:
		return "reading " + w.Ref(number) + " from " + w.Site, false
	case err != "":
		return err, false
	}
	return "", false
}

func (u *ShipView) PrSendFor(wt core.ID, from uiview.PrSendFrom) *uiview.PrSend {
	ps := u.PrSendOf(wt)
	ps.Point(from)
	return ps
}

func (u *ShipView) OpenPRSend(wt, bar core.ID, from uiview.PrSendFrom) *uiview.PrSend {
	ps := u.PrSendFor(wt, from)
	ps.Open, ps.Focus, ps.ToSet, ps.Bar = true, true, false, bar
	u.prSendTo(wt, ps)
	return ps
}

const prSendSwapGuard = 400 * time.Millisecond

func (u *ShipView) prSendTarget(wt core.ID, from uiview.PrSendFrom) uiview.ReviewTarget {
	return uiview.TargetOf(u.State().PRSendTarget(wt, from.Number, from.By, u.AgentExited))
}

func (u *ShipView) prSendTo(wt core.ID, ps *uiview.PrSend) uiview.ReviewTarget {
	t := u.prSendTarget(wt, ps.From)
	if ps.ToSet && t != ps.To {
		ps.DeafUntil = u.Now().Add(prSendSwapGuard)
	}
	ps.To, ps.ToSet = t, true
	switch {
	case t.Agent != "":
		ps.Bar = t.Agent
	case ps.Bar != "":
		if ag, ok := u.State().Agent(ps.Bar); !ok || ag.WorktreeID != wt {
			ps.Bar = ""
		}
	}
	return t
}

func (u *ShipView) prSendInTab(wt core.ID, number int) (*uiview.PrSend, bool) {
	ps, ok := u.PrSends()[wt]
	if !ok || !ps.Open || ps.From.One || ps.From.Number != number {
		return nil, false
	}
	u.prSendTo(wt, ps)
	return ps, ps.Bar == ""
}

func (u *ShipView) PrSendFill(wt core.ID, ps *uiview.PrSend) {
	k := u.prSendKeyOf(wt, ps)
	if ps.Made && k.Same(ps.Key) {
		return
	}
	ps.Key = k
	if ps.From.Text != "" {
		ps.Facts, ps.Items, ps.Running = prsend.Facts{}, nil, ""
		ps.Put(ps.From.Text)
		ps.Filled, ps.Made = ps.From.Text, true
		return
	}
	facts := u.prFactsOf(wt, ps.From)
	items, running := prsend.Items(facts), prsend.Running(facts)
	if !ps.Made {
		for i := range items {
			items[i].On = true
		}
		text := prsend.Compose(items, running)
		if !ps.Put(text) {
			prsend.TickWhatIsIn(ps.Ed.Text(), items)
			text = prsend.Compose(items, running)
		}
		ps.Facts, ps.Items, ps.Running, ps.Filled, ps.Made = facts, items, running, text, true
		return
	}
	passed := func(name string) bool {
		return slices.ContainsFunc(facts.Latest, func(c forge.Check) bool { return c.Name == name && forge.CheckOutcome(c) == "SUCCESS" })
	}
	text, merged := prsend.Merge(ps.Ed.Text(), ps.Items, ps.Running, items, running, ps.Facts.Read, passed)
	if text != ps.Ed.Text() {
		ps.DeafUntil = u.Now().Add(prSendSwapGuard)
	}
	ps.Facts, ps.Items, ps.Running = facts, merged, running
	ps.Edit(text)
}

func (u *ShipView) prSendKeyOf(wt core.ID, ps *uiview.PrSend) uiview.PrSendKey {
	k := uiview.PrSendKey{Number: ps.From.Number, News: ps.From.News, Failed: ps.From.Failed}
	if u.Pulls() != nil {
		read := u.Pulls().PRDetailRead(wt, ps.From.Number)
		k.Read, k.Reading, k.Err = read.At, read.Reading, read.Err
		k.SignedIn = u.HostAuthOf(wt).LoggedIn
	}
	return k
}

type prNow struct {
	head  string
	read  string
	state string
	at    time.Time
}

func (u *ShipView) prNowOf(wt core.ID, number int) prNow {
	var n prNow
	if u.Pulls() == nil || number <= 0 {
		return n
	}
	d, read := u.Pulls().PRDetail(wt, number)
	read = read && d.PR.Number == number
	readAt := u.Pulls().PRDetailRead(wt, number).At
	var listed forge.PR
	var listAt time.Time
	if l, ok := u.Pulls().PullRequests(wt); ok {
		listAt = l.ReadAt
		for _, pr := range l.PRs {
			if pr.Number == number {
				listed = pr
			}
		}
	}
	if listed.Number == 0 {
		if pr, ok := u.Pulls().PRForBranch(wt); ok && pr.Number == number {
			listed = pr
		}
	}
	if read {
		n.read = d.PR.HeadOID
	}
	if listed.Number == number && (!read || listAt.After(readAt)) {
		n.head = kit.CmpOr(listed.HeadOID, n.read)
	} else if read {
		n.head = n.read
		switch d.PR.State {
		case "MERGED":
			n.state, n.at = "merged", eventAt(d, "MergedEvent")
		case "CLOSED":
			n.state, n.at = "closed", eventAt(d, "ClosedEvent")
		}
	}
	if f, ok := u.FreshnessOf(wt); ok && f.State() == core.FreshMerged && f.PR != nil && f.PR.Number == number {
		n.state, n.at = "merged", f.PR.MergedAt
	}
	return n
}

func eventAt(d forge.Detail, kind string) time.Time {
	for i := len(d.Events) - 1; i >= 0; i-- {
		if d.Events[i].Kind == kind {
			return d.Events[i].At
		}
	}
	return time.Time{}
}

func (u *ShipView) prSendRefill(wt core.ID, ps *uiview.PrSend, head string) {
	if n, ok := u.State().PRNeedAsIs(wt); ok && n.Number == ps.From.Number {
		by := ps.From.By
		ps.Point(uiview.PrSendFromNeed(n))
		ps.From.By = by
	}
	facts := u.prFactsOf(wt, ps.From)
	items, running := prsend.Items(facts), prsend.Running(facts)
	for i := range items {
		items[i].On = true
	}
	text := prsend.Refill(ps.Ed.Text(), ps.Items, ps.Running, items, running)
	ps.Facts, ps.Items, ps.Running, ps.Key = facts, items, running, u.prSendKeyOf(wt, ps)
	ps.Head, ps.Refill = head, false
	ps.Edit(text)
}

func (u *ShipView) PrSendGo(wt core.ID, ps *uiview.PrSend) bool {
	text := strings.TrimSpace(ps.Ed.Text())
	if text == "" || ps.NothingTicked() {
		return false
	}
	t := u.prSendTo(wt, ps)
	if u.Now().Before(ps.DeafUntil) {
		return false
	}
	sent := uiview.PrSent{Text: text, At: u.Now(), Answered: !ps.From.One, Draft: ps.Ed.Text(), From: ps.From, Facts: ps.Facts, Key: ps.Key,
		Items: ps.Items, Running: ps.Running, Filled: ps.Filled}
	if h, ok := u.State().PRHandled[wt]; ok {
		sent.Was = &h
	}
	if t.NewAgent {
		u.Sink().Push(core.NewTab{WorktreeID: wt, Kind: core.PaneAgent, Prompt: text})
	} else {
		sent.Agent = t.Agent
		q := core.QueuePrompt{AgentID: t.Agent, Text: text, At: u.Now(), Now: u.SendMode() == core.SendNow}
		if !ps.From.One {
			q.PR = ps.From.Number
		}
		u.Sink().Push(q)
	}
	if !ps.From.One {
		u.Sink().Push(core.HandlePR{WorktreeID: wt, Sent: true, To: sent.Agent})
	}
	u.PickTarget(wt, t)
	ps.Sends++
	ps.Last = sent
	ps.Open, ps.Made, ps.Items, ps.Running, ps.ToSet = false, false, nil, "", false
	ps.Ed.SetText("")
	ps.Filled = ""
	return true
}

func (u *ShipView) UnsendPR(wt core.ID, send uiview.PrSent) (undone, copied bool) {
	ag, ok := u.State().Agent(send.Agent)
	if send.Agent == "" || !ok {
		return false, false
	}
	i := slices.IndexFunc(ag.Outbox, func(it core.OutboxItem) bool { return it.Text == send.Text && it.Created.Equal(send.At) })
	if i < 0 || ag.Outbox[i].Delivering {
		return false, false
	}
	u.Sink().Push(core.RemoveOutboxItem{AgentID: ag.ID, ItemID: ag.Outbox[i].ID})
	if send.Answered {
		u.Sink().Push(core.UnhandlePR{WorktreeID: wt, Was: send.Was})
	}
	ps := u.PrSendOf(wt)
	if t := ps.Ed.Text(); t != "" && t != ps.Filled {
		u.SetPendingCopy(send.Draft)
		return true, true
	}
	ps.From, ps.Facts, ps.Key, ps.Items, ps.Running, ps.Filled, ps.Made = send.From, send.Facts, send.Key, send.Items, send.Running, send.Filled, true
	ps.ToSet = false
	ps.Ed.SetText(send.Draft)
	ps.Ed.SetCaret(ps.Ed.Len(), ps.Ed.Len())
	return true, false
}

func (u *ShipView) MergeAnyway(wt core.ID, number int) {
	u.Sink().Push(core.OpenPR{WorktreeID: wt, Number: number, As: core.TabBranch})
	var d forge.Detail
	if u.Pulls() != nil {
		d, _ = u.Pulls().PRDetail(wt, number)
	}
	st := u.PrTab.stepOf(u.State().PRKeyOf(wt, number))
	st.start(false, d)
	st.anyway = true
	u.PrTab.scrollChecks = true
}

func (u *ShipView) prSendWho(wt core.ID, t uiview.ReviewTarget) string {
	if ag, ok := u.State().Agent(t.Agent); ok && !t.NewAgent {
		return ag.Name
	}
	word, _ := u.SpaceAgent(u.SpaceOfWorktree(wt))
	return word
}

func (u *ShipView) PrSendButton(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, id string, moves bool) layout.Dimensions {
	t := ps.To
	label := u.SendLabel(t)
	if t.NewAgent {
		label = "Start " + u.prSendWho(wt.ID, t) + " on It…"
	}
	if ps.NothingTicked() {
		return u.DisabledButton(gtx, id, label, "Nothing is ticked: tick what goes to the agent")
	}
	pick := func(agent core.ID, newAgent bool) {
		u.ChooseTarget(wt)(agent, newAgent)
		ps.To = uiview.ReviewTarget{Agent: agent, NewAgent: newAgent}
		if !moves || newAgent || ps.From.One || agent == ps.Bar {
			return
		}
		ps.Bar, ps.Focus = agent, true
		u.Sink().Push(core.FocusAgent{ID: agent})
	}
	ps.SendMenu.Width = uiview.SendMenuWidth
	items := u.SendNowItems(gtx, wt, t, pick)
	if !t.NewAgent {
		return u.SplitChordButton(gtx, &ps.Send, &ps.SendArrow, &ps.SendMenu, id, u.TargetLead(t), label, u.Hint(keymap.ShipApprove), items)
	}
	ps.SendMenu.Area.Activation = pointer.ButtonPrimary
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ChordButton(gtx, &ps.Send, id, label, u.Hint(keymap.ShipApprove), true)
		}),
		kit.Hspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ps.SendMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &ps.SendArrow, id+"-menu", u.Icons().Dropdown, ps.SendMenu.Area.Active(), 24)
			}, items)
		}),
	)
}

func (u *ShipView) prSendKeys(gtx layout.Context, wt core.ID, ps *uiview.PrSend, folds bool) {
	filters := []event.Filter{key.Filter{Focus: &ps.Ed, Name: key.NameReturn, Required: keymap.Shortcut()}}
	if folds {
		filters = append(filters, key.Filter{Focus: &ps.Ed, Name: key.NameEscape})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			if folds {
				ps.Open = false
				u.SetRefocus()
			}
			continue
		}
		u.PrSendGo(wt, ps)
	}
}

func (u *ShipView) PrSendBody(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, foot bool) layout.Dimensions {
	to := u.prSendTo(wt.ID, ps)
	sends := ps.Sends
	u.prSendKeys(gtx, wt.ID, ps, foot)
	if ps.Send.Clicked(gtx) {
		u.PrSendGo(wt.ID, ps)
	}
	if ps.Sends == sends {
		u.PrSendFill(wt.ID, ps)
	}
	f := ps.Facts
	if ps.Cancel.Clicked(gtx) {
		ps.Open = false
		u.SetRefocus()
	}
	if ps.Merge.Clicked(gtx) {
		u.MergeAnyway(wt.ID, f.Number)
	}
	if ps.Change.Clicked(gtx) {
		u.OpenSpaceSettingsOn(u.SpaceOfWorktree(wt.ID), uiview.SpaceTabSandbox)
	}
	if foot && !ps.Open {
		return layout.Dimensions{}
	}
	if ps.Focus {
		ps.Focus = false
		gtx.Execute(key.FocusCmd{Tag: &ps.Ed})
	}
	who := u.prSendWho(wt.ID, to)
	var rows []layout.FlexChild
	add := func(top unit.Dp, w layout.Widget) {
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(theme.PadSmall+top))
		}
		rows = append(rows, layout.Rigid(w))
	}
	dim := func(id, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s)
			l.MaxLines = 2
			return u.Area(id, l.Layout)(gtx)
		}
	}
	if line := u.prSendSince(gtx, wt.ID, ps); line != nil {
		add(0, line)
	}
	if f.WhyUnread != "" || f.Unnamed && f.Unread != "" {
		add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendUnread(gtx, wt.ID, ps, f) })
	}
	headed, postsHeaded := false, false
	for i := range ps.Items {
		it := ps.Items[i]
		switch it.Kind {
		case prsend.ItemCheck, prsend.ItemGroup, prsend.ItemUnnamed:
			if n := len(f.Checks); !headed && (n > 0 || f.Unnamed) {
				headed = true
				head := "Failed"
				if f.Total > 0 {
					head += fmt.Sprintf(" · %d of %d checks", max(n, 1), f.Total)
				}
				if len(f.PassedNames) > 0 {
					head += " · " + andList(f.PassedNames, 3) + " passed"
				}
				add(0, dim("pr-send:checks-head", head))
			}
		case prsend.ItemThread, prsend.ItemComment:
			if !postsHeaded {
				postsHeaded = true
				var parts []string
				if n := len(f.Threads); n > 0 {
					parts = append(parts, kit.Plural(n, "thread", "threads"))
				}
				if n := len(f.Comments); n > 0 {
					parts = append(parts, kit.Plural(n, "comment", "comments"))
				}
				add(4, dim("pr-send:news-head", "New on #"+strconv.Itoa(f.Number)+" · "+strings.Join(parts, ", ")))
			}
		case prsend.ItemNews:
			if !ps.Ticks() {
				add(4, dim("pr-send:news-head", "New on #"+strconv.Itoa(f.Number)+" · "+f.News))
				continue
			}
		}
		add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendItemRow(gtx, wt, ps, f.Number, i) })
	}
	goes := "Goes to " + who + "'s terminal as written here, when its turn allows"
	if to.NewAgent {
		goes = "Goes to a new " + who + " in " + wt.Branch + " as its first message"
	}
	add(4, dim("pr-send:goes", goes))
	add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendField(gtx, ps) })
	if to.NewAgent {
		add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendRunsIn(gtx, wt, ps) })
	}
	if foot {
		add(4, func(gtx layout.Context) layout.Dimensions { return u.prSendFoot(gtx, wt, ps, f) })
	}
	return u.Area("pr-send:"+string(wt.ID), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func andList(names []string, n int) string {
	if len(names) > n {
		return kit.Plural(len(names), "check", "checks")
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (u *ShipView) prSendItemRow(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, number, i int) layout.Dimensions {
	if i >= len(ps.Items) {
		return layout.Dimensions{}
	}
	it := ps.Items[i]
	ink := theme.Text
	if ps.Ticks() && !it.On {
		ink = theme.TextDim
	}
	fail := func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, u.Icons().CheckFail, theme.IconInline, theme.Danger)
	}
	switch it.Kind {
	case prsend.ItemCheck:
		c := it.Checks[0]
		name := kit.LabelledBox("pr-send:check:"+c.Name, u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, c.Name).Layout)
		return u.prSendCheck(gtx, ps, c, u.PrSendHead(ps, i, fail, name, true))
	case prsend.ItemGroup:
		name := kit.LabelledBox("pr-send:group:"+it.Label, u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, it.Label).Layout)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.PrSendHead(ps, i, fail, name, true)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ran := kit.CmpOr(it.Checks[0].Workflow, it.Checks[0].App)
				if ran == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ran).Layout)
			}),
		)
	case prsend.ItemThread, prsend.ItemComment:
		name := u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, it.Post.Author).Layout
		var note layout.Widget
		if ps.Ticks() {
			note = u.prSendNote(it)
		}
		return u.prSendPostRow(gtx, wt, ps, number, it.Post, u.PrSendHead(ps, i, nil, name, false), note)
	}
	words, id := it.Label, "pr-send:item:"+it.Key
	switch it.Kind {
	case prsend.ItemUnnamed:
		words, id = "Checks failed; which block the merge is unknown.", "pr-send:unread"
	case prsend.ItemNews:
		words = "New on #" + strconv.Itoa(number) + " · " + it.Label
	}
	name := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
		if it.Kind == prsend.ItemConflict {
			l = u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, words)
		}
		l.MaxLines = 2
		return kit.LabelledBox(id, l.Layout)(gtx)
	}
	var mark layout.Widget
	if it.Kind == prsend.ItemConflict {
		mark = fail
	}
	withNote := it.Kind != prsend.ItemUnnamed || it.State != prsend.ItemAsRead
	return u.PrSendHead(ps, i, mark, name, withNote)(gtx)
}

func (u *ShipView) PrSendHead(ps *uiview.PrSend, i int, mark, name layout.Widget, withNote bool) layout.Widget {
	if !ps.Ticks() {
		if mark == nil {
			return name
		}
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(mark), kit.Hspace(theme.PadSmall), layout.Rigid(name))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		key := ps.Items[i].Key
		b := ps.TickOf(key)
		if b.Update(gtx) {
			ps.SetTick(i, b.Value)
		}
		it := ps.Items[i]
		b.Value = it.On
		ic, ink, state := u.Th.Theme.Icon.CheckBoxUnchecked, theme.TextDim, "off"
		if it.On {
			ic, ink, state = u.Th.Theme.Icon.CheckBoxChecked, theme.Accent, "on"
		}
		id := "pr-send:tick:" + key
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return b.Layout(gtx, kit.LabelledBox(id+":"+state, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(uiview.SbIcon(ic, ink, 16)),
					kit.Hspace(6),
					layout.Rigid(name),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !withNote {
							return layout.Dimensions{}
						}
						return u.prSendNote(it)(gtx)
					}),
				)
			}))
		})(gtx)
	}
}

func (u *ShipView) prSendNote(it prsend.Item) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		note := it.ShownNote()
		if note == "" {
			return layout.Dimensions{}
		}
		tone := theme.TextDim
		switch it.State {
		case prsend.ItemNew:
			tone = uiview.SbAmber()
		case prsend.ItemPassed:
			tone = theme.PROpen
		}
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx,
			kit.LabelledBox("pr-send:note:"+it.Key, u.Label(theme.FontUI, theme.TextSizeSmall, tone, note).Layout))
	}
}

func (u *ShipView) prSendSince(gtx layout.Context, wt core.ID, ps *uiview.PrSend) layout.Widget {
	if ps.From.Text != "" || ps.From.One {
		return nil
	}
	now := u.prNowOf(wt, ps.From.Number)
	if ps.Head == "" {
		ps.Head = now.head
	}
	refill := ps.Link("refill")
	if refill.Clicked(gtx) && !ps.Refill && now.head != ps.Head {
		if now.read == now.head {
			u.prSendRefill(wt, ps, now.head)
		} else {
			ps.Refill = true
			u.Sink().Push(core.RefreshPRs{WorktreeID: wt, Number: ps.From.Number})
		}
	}
	number := u.WordsOf(wt).Ref(ps.From.Number)
	if now.state != "" {
		words, ink := number+" "+now.state, theme.PRClosed
		if now.state == "merged" {
			ink = theme.PRMerged
		}
		if s := u.AgoLive(now.at); s != "" {
			words += " " + s
		}
		return func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, words)
			l.MaxLines = 1
			return u.Area("pr-send:since", l.Layout)(gtx)
		}
	}
	if now.head == "" || now.head == ps.Head {
		ps.Refill = false
		return nil
	}
	if ps.Refill && now.read == now.head {
		u.prSendRefill(wt, ps, now.head)
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		words := number + " has a new commit; checks run again"
		if ps.Refill {
			words = number + " has a new commit; reading it from " + u.WordsOf(wt).Site
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), words)
				l.MaxLines = 2
				return u.Area("pr-send:since", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ps.Refill {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, refill, "pr-send:refill", "Refill", theme.TextSizeSmall)
				})
			}),
		)
	}
}

func (u *ShipView) prSendUnread(gtx layout.Context, wt core.ID, ps *uiview.PrSend, f prsend.Facts) layout.Dimensions {
	signIn := ps.Link("sign-in")
	if signIn.Clicked(gtx) {
		u.StartSignIn(wt)
	}
	why := f.WhyUnread + " · names only"
	if f.WhyUnread == "" {
		why = f.Unread
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), "Why unread: "+why)
			l.MaxLines = 2
			return u.Area("pr-send:why-unread", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !f.SignedOut {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, signIn, "pr-send:sign-in", u.signInLabel(wt), theme.TextSizeSmall)
			})
		}),
	)
}

func (u *ShipView) prSendCheck(gtx layout.Context, ps *uiview.PrSend, c forge.Check, head layout.Widget) layout.Dimensions {
	id := "pr-send:check:" + c.Name
	details := ps.Link("details:" + c.Name)
	if details.Clicked(gtx) && c.URL != "" && u.Pulls() != nil {
		u.Pulls().OpenURL(c.URL)
	}
	ran := kit.CmpOr(c.Workflow, c.App)
	if took := strings.TrimPrefix(CheckTime(gtx.Now, c), "failed · "); took != "" {
		ran = strings.TrimPrefix(ran+" · "+took, " · ")
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if ran == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ran).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if c.Why == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, c.Why)
				l.MaxLines = 1
				return u.Area(id+":why", l.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.URL == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, details, id+":details", "Details ↗", theme.TextSizeSmall)
			})
		}),
	)
}

func (u *ShipView) prSendPostRow(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, number int, p prsend.Post, head, note layout.Widget) layout.Dimensions {
	id := "pr-send:post:" + kit.CmpOr(p.Thread, p.Author+":"+p.At.Format(time.RFC3339))
	open := ps.Link("open:" + id)
	if open.Clicked(gtx) {
		switch {
		case p.Thread != "":
			u.openThread(wt.ID, number, p.Thread)
		case p.URL != "" && u.Pulls() != nil:
			u.Pulls().OpenURL(p.URL)
		}
	}
	where := "the conversation"
	if p.Where != "" {
		where = p.Where
	}
	quoteAt := unit.Dp(0)
	if note != nil {
		quoteAt = 16 + 6
	} else {
		note = func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(head),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " on ").Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					text := where
					if s := uiview.Ago(gtx.Now, p.At); s != "" && !p.At.IsZero() {
						text += " · " + s
					}
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 1
					return u.Area(id, l.Layout)(gtx)
				}),
				layout.Rigid(note),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case p.Thread != "":
						return u.LinkSized(gtx, open, id+":open", "Open Thread", theme.TextSizeSmall)
					case p.URL != "":
						return u.LinkSized(gtx, open, id+":open", "Open ↗", theme.TextSizeSmall)
					}
					return layout.Dimensions{}
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Left: quoteAt}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.TrimSpace(p.Body))
					l.MaxLines = 3
					return u.Area(id+":quote", l.Layout)(gtx)
				})
				call := m.Stop()
				kit.FillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
				call.Add(gtx.Ops)
				return dims
			})
		}),
	)
}

func (u *ShipView) prSendField(gtx layout.Context, ps *uiview.PrSend) layout.Dimensions {
	u.TextField(&ps.Ed, uiview.AreaPane)
	border := theme.BorderLight
	if gtx.Source.Focused(&ps.Ed) {
		border = theme.Accent
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(160))
	return u.BoxPadded(gtx, border, theme.Bg, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(56)
		es := material.Editor(u.Th.Theme, &ps.Ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
		return u.Area("pr-send:text", es.Layout)(gtx)
	})
}

func (u *ShipView) prSendRunsIn(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend) layout.Dimensions {
	sp := u.SpaceOfWorktree(wt.ID)
	words, amber := RunsInWords(sp.Sandbox, agent.SkipsPermissions(u.SpaceConfigOf(sp, u.Now()).Agent.Command))
	ink := theme.Text
	if amber {
		ink = uiview.SbAmber()
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Runs in ").Layout),
		layout.Rigid(u.Area("pr-send:runs-in", u.Label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout)),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &ps.Change, "pr-send:runs-in:change", "Change…", theme.TextSizeSmall)
		}),
	)
}

func (u *ShipView) prSendFoot(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, f prsend.Facts) layout.Dimensions {
	children := []layout.FlexChild{}
	if f.Bypass && f.Blocks() {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &ps.Merge, "pr-send:merge-anyway", "Merge Anyway…", false)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "you can bypass "+kit.CmpOr(f.Base, "the base")+"'s rules")
				l.MaxLines = 1
				return u.Area("pr-send:bypass", l.Layout)(gtx)
			}))
	} else {
		children = append(children, layout.Flexed(1, layout.Spacer{}.Layout))
	}
	if ps.NothingTicked() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: theme.Pad}.Layout(gtx, u.PrSendNothing)
		}))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &ps.Cancel, "pr-send:cancel", "Cancel", false)
		}),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.PrSendButton(gtx, wt, ps, "pr-send:send", true)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *ShipView) PrSendNothing(gtx layout.Context) layout.Dimensions {
	return u.Area("pr-send:nothing", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "nothing ticked").Layout)(gtx)
}

func (u *ShipView) openThread(wt core.ID, number int, thread string) {
	as := core.TabPR
	if u.Pulls() != nil {
		if pr, ok := u.Pulls().PRForBranch(wt); ok && pr.Number == number {
			as = core.TabBranch
		}
	}
	if f, ok := u.FreshnessOf(wt); ok && f.PR != nil && f.PR.Number == number {
		as = core.TabPR
	}
	u.Sink().Push(core.OpenPR{WorktreeID: wt, Number: number, As: as, At: core.ID(thread)})
	u.PrTab.scrollTo = core.ID(thread)
}
