package usage

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	usageAccountWindow unit.Dp = 120
	usageAccountShare  unit.Dp = 36
	usageRadioColumn   unit.Dp = 24
	usageMoveGap       unit.Dp = 4
	usageMoveTextMin   unit.Dp = 180
)

type AccountRow struct {
	Acc              core.Account
	group            string
	Current, Waiting bool
	Hint             string
	note             string
	noteInk          color.NRGBA
	Off              bool
	Restart          bool
	was              bool
	asks             bool
	say, small       string
	actions          []rowAction
	signIn           core.SignInPlace
	heading          string
	provider         core.Provider
	tag              string
	noMeter          bool
}

type rowAction struct {
	entry, label string
	primary      bool
}

const (
	askWait    = "ask-wait:"
	askNow     = "ask-now:"
	waitCancel = "wait-cancel:"
	waitNow    = "wait-now:"
)

func (u *Usage) UsageAgent() (core.Agent, bool) {
	if u.FocusArea() == uiview.AreaConcierge {
		return core.Agent{}, false
	}
	ag, ok := u.State().AgentInView()
	if !ok {
		return core.Agent{}, false
	}
	return ag, true
}

func (u *Usage) UsageAccountRows() []AccountRow {
	if u.FocusArea() == uiview.AreaConcierge {
		ran, _ := u.conciergeUsageAccount()
		var rows []AccountRow
		for _, acc := range u.State().MacAccounts(u.State().ConciergeKind()) {
			row := AccountRow{Acc: acc, Current: acc.ID == ran.ID, Hint: "Move here · next request"}
			if row.Current {
				row.Off = true
			} else if u.accountSpent(acc) {
				row.note, row.noteInk = u.spentNote(acc), theme.Danger
			}
			rows = append(rows, row)
		}
		return rows
	}
	if ag, ok := u.UsageAgent(); ok && u.State().OpencodePane(ag.PaneID) {
		return u.opencodeAccountRows(ag)
	}
	if ag, ok := u.UsageAgent(); ok {
		ran, _ := u.State().PaneAccount(ag.PaneID)
		_, _, pane, _ := u.State().Pane(ag.PaneID)
		var rows []AccountRow
		for _, a := range u.State().SwitchAccounts(ag.PaneID) {
			r := AccountRow{Acc: a, Current: a.ID == ran.ID, Waiting: a.ID == pane.AccountNext}
			switch {
			case r.Current && pane.AccountNext != "":
				r.Hint, r.was = "Stay here · cancels the move", true
				r.note, r.noteInk = "runs here until its turn ends", theme.TextDim
				if pane.AccountNextSignIn {
					r.note = "runs here until then"
				}
			case r.Current:
				r.Off = true
			case r.Waiting && pane.AccountNextSignIn:
				r.say = ag.Name + " moves here once " + a.Name + " is signed in there"
				r.actions = []rowAction{{entry: waitCancel + string(a.ID), label: "Cancel"}}
			case r.Waiting:
				r.say, r.small = ag.Name+" moves here when its turn ends", "Move Now stops its turn; its conversation resumes."
				r.actions = []rowAction{{entry: waitCancel + string(a.ID), label: "Cancel"}, {entry: waitNow + string(a.ID), label: "Move Now"}}
			case u.notSignedInWhereItRuns(ag.PaneID, a) != "":
				r.signIn = u.notSignedInWhereItRuns(ag.PaneID, a)
				r.note, r.noteInk = "not signed in "+u.State().SignInPlaceWords(r.signIn), theme.Danger
				r.Hint = "Sign In… · it moves after"
			case u.State().MovesAtOnce(ag.PaneID, a):
				r.Hint = "Move here · no restart"
			case u.State().MoveWaitsForTurn(ag.PaneID, a, u.Now()):
				r.asks, r.Restart, r.Hint = true, true, "Move here…"
				if u.asking == (moveAsk{pane: ag.PaneID, account: a.ID}) {
					r.Hint = ""
					r.say, r.small = ag.Name+" is in a turn. Move it to "+a.Name+":", "Now stops its turn; its conversation resumes."
					r.actions = []rowAction{{entry: askWait + string(a.ID), label: "After This Turn", primary: true}, {entry: askNow + string(a.ID), label: "Now"}}
				}
			default:
				r.Hint, r.Restart = "Move here · its conversation resumes", true
			}
			if !r.Current && !r.Waiting && u.accountSpent(a) {
				r.note, r.noteInk = u.spentNote(a), theme.Danger
			}
			rows = append(rows, r)
		}
		return rows
	}
	var rows []AccountRow
	kinds := []core.AgentKind{core.AgentClaude, core.AgentCodex}
	for _, kind := range kinds {
		accts := u.State().MacAccounts(kind)
		if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
			for _, a := range sp.Accounts {
				if a.Agent.Name() == kind.Name() {
					accts = append(accts, a)
				}
			}
		}
		if kind == core.AgentCodex && !u.codexInUse(accts) {
			continue
		}
		def, _ := u.State().DefaultAccount(kind)
		for i, a := range accts {
			r := AccountRow{Acc: a, Current: a.ID == def.ID, Hint: "New agents start here · running ones stay"}
			if i == 0 {
				r.group = u.State().AgentTypeName(kind)
			}
			switch {
			case r.Current:
				r.Hint, r.Off = "", true
			case a.Project():
				r.Hint, r.Off = "", true
				r.note, r.noteInk = "set in Space Settings", theme.TextDim
			}
			rows = append(rows, r)
		}
	}
	return rows
}

func (u *Usage) accountSpent(a core.Account) bool {
	for _, l := range u.State().AccountMeter(a.ID).Limits {
		if LiveLimit(l, u.Now()).Percent >= 100 {
			return true
		}
	}
	return false
}

func (u *Usage) spentNote(a core.Account) string {
	var soonest core.UsageLimit
	for _, l := range u.State().AccountMeter(a.ID).Limits {
		if LiveLimit(l, u.Now()).Percent < 100 || l.ResetsAt.IsZero() {
			continue
		}
		if soonest.ResetsAt.IsZero() || l.ResetsAt.Before(soonest.ResetsAt) {
			soonest = l
		}
	}
	if soonest.ResetsAt.IsZero() {
		return "limit reached"
	}
	return "limit reached · resets " + ResetShort(soonest.ResetsAt, u.Now())
}

func (u *Usage) codexInUse(accts []core.Account) bool {
	if len(accts) > 1 {
		return true
	}
	for _, a := range accts {
		if len(u.State().AccountMeter(a.ID).Limits) > 0 || len(u.State().AgentsOn(a.ID)) > 0 {
			return true
		}
	}
	return false
}

func (u *Usage) usageAccountEntries() []uiview.SwitcherEntry {
	var out []uiview.SwitcherEntry
	if label, _, ok := u.strayMove(); ok {
		out = append(out, uiview.SwitcherEntry{Id: "move", Label: label})
	}
	for _, r := range u.UsageAccountRows() {
		if !r.Off {
			out = append(out, uiview.SwitcherEntry{Id: "acc:" + string(r.Acc.ID), Label: r.Acc.Name})
		}
		for _, a := range r.actions {
			out = append(out, uiview.SwitcherEntry{Id: a.entry, Label: a.label})
		}
	}
	if _, ok := u.newAgentsKind(); ok {
		out = append(out, uiview.SwitcherEntry{Id: newAgentsEntry, Label: "New agents start on"})
	}
	out = append(out, usageTabEntries...)
	for _, r := range u.UsageAccountRows() {
		if r.Acc.Agent.Name() == core.AgentCodex.Name() {
			out = append(out, codexRefresh)
			break
		}
	}
	return append(out,
		uiview.SwitcherEntry{Id: "accounts", Label: "Accounts…", Detail: "Settings › Accounts"},
		uiview.SwitcherEntry{Id: "alerts", Label: "Alerts and Budgets…", Detail: "Settings › Usage"},
	)
}

func (u *Usage) syncUsageEntries() {
	u.dropStaleAsk()
	p := u.PopupList()
	sel := ""
	if p.Selected >= 0 && p.Selected < len(p.Entries) {
		sel = p.Entries[p.Selected].Id
	}
	p.Entries = u.usageAccountEntries()
	for len(p.Clicks) < len(p.Entries) {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	p.Selected = -1
	for i, e := range p.Entries {
		if e.Id == sel {
			p.Selected = i
		}
	}
}

func (u *Usage) DropMoveAsk() bool {
	if u.asking == (moveAsk{}) {
		return false
	}
	u.asking = moveAsk{}
	return true
}

func (u *Usage) dropStaleAsk() {
	if u.asking == (moveAsk{}) {
		return
	}
	for _, r := range u.UsageAccountRows() {
		if r.asks && len(r.actions) > 0 {
			return
		}
	}
	u.asking = moveAsk{}
}

func (u *Usage) strayMove() (label string, cmd core.RestartOnAccount, ok bool) {
	if u.FocusArea() == uiview.AreaConcierge {
		return "", core.RestartOnAccount{}, false
	}
	acc, found := u.State().SpaceAccountInView(u.usageKind())
	stray := u.agentsOffSpaceAccount(acc)
	if !found || len(stray) == 0 {
		return "", core.RestartOnAccount{}, false
	}
	label = "Restart Them on " + acc.Name
	if u.State().AllMoveAtOnce(stray, acc) {
		label = "Move Them to " + acc.Name
	}
	return label, core.RestartOnAccount{PaneIDs: stray, AccountID: acc.ID, From: core.ChoiceFromMoveThem}, true
}

func (u *Usage) agentsOffSpaceAccount(acc core.Account) []core.ID {
	var out []core.ID
	for _, ag := range u.State().Agents {
		if ag.SpaceID != u.State().ActiveSpaceID || core.AgentKindOfName(ag.Name) != acc.Agent {
			continue
		}
		if ran, ok := u.State().PaneAccount(ag.PaneID); ok && ran.ID != acc.ID {
			out = append(out, ag.PaneID)
		}
	}
	return out
}

func (u *Usage) pickAccount(id core.ID) {
	var row AccountRow
	found := false
	for _, r := range u.UsageAccountRows() {
		if r.Acc.ID == id {
			row, found = r, true
		}
	}
	if !found || row.Off {
		return
	}
	if u.FocusArea() == uiview.AreaConcierge {
		settings := u.State().Settings.Concierge
		settings.Account = row.Acc.ID
		u.PushCmd(core.SetConciergeSettings{Settings: settings, From: core.ChoiceFromUsagePopup})
		return
	}
	ag, ok := u.UsageAgent()
	if ok && row.provider != "" {
		if !row.Current {
			u.PushCmd(core.SetPaneAccount{PaneID: ag.PaneID, ID: opencodeRowAccount(row.Acc.ID), Provider: row.provider})
		}
		return
	}
	asked := row.asks && len(row.actions) > 0
	if !asked {
		u.asking = moveAsk{}
	}
	switch {
	case !ok:
		u.PushCmd(core.SetDefaultAccount{Agent: row.Acc.Agent, ID: row.Acc.ID, From: core.ChoiceFromUsagePopup})
	case row.Current:
		u.PushCmd(core.CancelAccountRestart{PaneID: ag.PaneID})
	case row.Waiting:
	case asked:
		u.answerMove(askWait + string(row.Acc.ID))
	case row.asks:
		u.asking = moveAsk{pane: ag.PaneID, account: row.Acc.ID}
		u.selectEntry(askWait + string(row.Acc.ID))
	case row.signIn != "":
		u.PushCmd(core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: row.Acc.ID, From: core.ChoiceFromUsagePopup})
		u.PushCmd(core.SignInPlan{Account: row.Acc.ID, Place: row.signIn, Asker: core.AskedInSettings})
	default:
		u.PushCmd(core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: row.Acc.ID, From: core.ChoiceFromUsagePopup})
	}
}

func (u *Usage) answerMove(entry string) {
	ag, ok := u.UsageAgent()
	if !ok {
		return
	}
	pane := []core.ID{ag.PaneID}
	kind, acc, _ := strings.Cut(entry, ":")
	to := core.ID(acc)
	switch kind + ":" {
	case askWait:
		u.asking = moveAsk{}
		u.PushCmd(core.RestartOnAccount{PaneIDs: pane, AccountID: to, From: core.ChoiceFromUsagePopup})
		u.selectEntry("acc:" + acc)
	case askNow:
		u.asking = moveAsk{}
		u.PushCmd(core.RestartOnAccount{PaneIDs: pane, AccountID: to, Now: pane, From: core.ChoiceFromUsagePopup})
		u.selectEntry("acc:" + acc)
	case waitCancel:
		u.PushCmd(core.CancelAccountRestart{PaneID: ag.PaneID})
	case waitNow:
		u.PushCmd(core.RestartOnAccount{PaneIDs: pane, AccountID: to, Now: pane, From: core.ChoiceFromUsagePopup, Waiting: true})
	}
}

func rowActionEntry(id string) bool {
	for _, k := range []string{askWait, askNow, waitCancel, waitNow} {
		if strings.HasPrefix(id, k) {
			return true
		}
	}
	return false
}

func (u *Usage) selectEntry(id string) {
	p := u.PopupList()
	p.Entries = u.usageAccountEntries()
	for len(p.Clicks) < len(p.Entries) {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	p.Selected = -1
	for i, e := range p.Entries {
		if e.Id == id {
			p.Selected = i
		}
	}
}

func (u *Usage) usageEntryButton(id string) (*widget.Clickable, bool) {
	c, i := u.usageEntry(id)
	return c, c != nil && u.PopupList().Selected == i
}

func (u *Usage) usageEntry(id string) (*widget.Clickable, int) {
	p := u.PopupList()
	for i, e := range p.Entries {
		if e.Id == id {
			for len(p.Clicks) <= i {
				p.Clicks = append(p.Clicks, widget.Clickable{})
			}
			return &p.Clicks[i], i
		}
	}
	return nil, -1
}

func (u *Usage) usageEntryLink(id, text string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		c, sel := u.usageEntryButton(id)
		if c == nil {
			return layout.Dimensions{}
		}
		return u.highlighted(gtx, sel, func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, c, "usage:"+id, text)
		})
	})
}

func (u *Usage) highlighted(gtx layout.Context, on bool, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			if on {
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(theme.Radius))
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, w)
}

func (u *Usage) usageAccountsBody(gtx layout.Context) layout.Dimensions {
	rows := u.UsageAccountRows()
	head := u.usageKind().Display() + " usage"
	groups := 0
	for _, r := range rows {
		if r.group != "" {
			groups++
		}
	}
	if groups > 1 {
		head = "Usage"
	}
	section := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: usageSide, Right: usageSide, Top: theme.Pad, Bottom: 2}.Layout(gtx, w)
		})
	}
	children := []layout.FlexChild{u.usageTitle(head)}
	if label, cmd, ok := u.strayMove(); ok {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: usageSide, Right: usageSide, Top: 2, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("%s of this space still run on another account", AgentsWord(len(cmd.PaneIDs)))).Layout),
					u.usageEntryLink("move", label),
				)
			})
		}))
	}
	if ag, ok := u.UsageAgent(); ok {
		children = append(children, section(u.pickHead("Run "+ag.Name+" in "+u.AgentWorktree(ag)+" on", "Choosing another account moves it there with its conversation.")))
	} else if u.FocusArea() == uiview.AreaConcierge {
		children = append(children, section(u.pickHead("Run the Concierge on", "It is on "+u.usageKind().Display()+". Choosing another account moves it there with its chat.")))
	} else if groups == 0 {
		children = append(children, section(u.pickHead("New agents start on", "Running ones stay where they are.")))
	}
	keysRow := -1
	for i, r := range rows {
		switch {
		case r.heading != "":
			if i > 0 {
				children = append(children, kit.Vspace(4), layout.Rigid(kit.Hline(theme.BorderLight)))
			}
			children = append(children, section(u.Area("usage-group:"+string(r.provider), u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, r.heading).Layout)))
		case r.group != "":
			if i > 0 {
				children = append(children, kit.Vspace(4), layout.Rigid(kit.Hline(theme.BorderLight)))
			}
			children = append(children, section(u.pickHead("New "+r.group+" agents start on", "Running ones stay where they are.")))
		case i > 0:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: usageSide + usageRadioColumn, Right: usageSide}.Layout(gtx, kit.Hline(theme.BorderLight))
			}))
		}
		if _, at := u.usageEntry("acc:" + string(r.Acc.ID)); at >= 0 && at == u.PopupList().Selected {
			keysRow = len(children)
		}
		for _, a := range r.actions {
			if _, at := u.usageEntry(a.entry); at >= 0 && at == u.PopupList().Selected {
				keysRow = len(children)
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.usageAccountRow(gtx, r)
		}))
	}
	if line := u.noMeterLine(rows, gtx.Now); line != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: usageSide, Right: usageSide, Top: 6, Bottom: 2}.Layout(gtx, u.Area("usage:no-limit", u.usageNote(line)))
		}))
	}
	var foot []int
	for i, e := range u.PopupList().Entries {
		if e.Id == "refresh" || e.Id == "accounts" || e.Id == "alerts" || e.Id == "open-usage" || e.Id == "budget-while" {
			foot = append(foot, i)
		}
	}
	children = append(children, u.limitsFootLine())
	footer := []layout.FlexChild{kit.Vspace(2), layout.Rigid(kit.Hline(theme.BorderLight)), layout.Rigid(u.newAgentsFoot), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.PopupColumn(gtx, "usage:", "", foot)
	}), kit.Vspace(4)}
	return u.Area("usage:accounts", func(gtx layout.Context) layout.Dimensions {
		return u.scrollAboveFoot(gtx, children, footer, keysRow)
	})(gtx)
}

func (u *Usage) scrollAboveFoot(gtx layout.Context, rows, foot []layout.FlexChild, keysRow int) layout.Dimensions {
	rec := op.Record(gtx.Ops)
	fgtx := gtx
	fgtx.Constraints.Min.Y = 0
	fd := layout.Flex{Axis: layout.Vertical}.Layout(fgtx, foot...)
	footCall := rec.Stop()
	lgtx := gtx
	lgtx.Constraints.Min.Y = 0
	lgtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-fd.Size.Y, 0)
	u.accounts.Axis = layout.Vertical
	pos := &u.accounts.Position
	if keysRow != u.accountsKeys && u.PopupList().Hovered == "" {
		u.accountsFollow = keysRow
	}
	u.accountsKeys = keysRow
	if at := u.accountsFollow; at >= 0 && at <= pos.First {
		pos.First, pos.Offset, pos.BeforeEnd = at, 0, true
		u.accountsFollow = -1
	}
	ld := u.MaterialList(lgtx, &u.accounts, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows[i])
	})
	if at, last := u.accountsFollow, pos.First+pos.Count-1; at >= 0 {
		switch {
		case at > last:
			pos.First += at - last
			pos.BeforeEnd = true
			gtx.Execute(op.InvalidateCmd{})
		case at == last && pos.OffsetLast < 0:
			pos.Offset -= pos.OffsetLast
			pos.BeforeEnd = true
			u.accountsFollow = -1
			gtx.Execute(op.InvalidateCmd{})
		default:
			u.accountsFollow = -1
		}
	}
	off := op.Offset(image.Pt(0, ld.Size.Y)).Push(gtx.Ops)
	footCall.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(max(ld.Size.X, fd.Size.X), ld.Size.Y+fd.Size.Y)}
}

func (u *Usage) usageRowHovered(c *widget.Clickable, id string, i int) bool {
	p := u.PopupList()
	switch {
	case c.Hovered() && p.Hovered != id:
		p.Hovered, p.Selected = id, i
	case !c.Hovered() && p.Hovered == id:
		p.Hovered = ""
	}
	return p.Selected == i
}

func (u *Usage) usageAccountRow(gtx layout.Context, r AccountRow) layout.Dimensions {
	a := r.Acc
	m := u.State().AccountMeter(a.ID)
	id := "usage-account:" + string(a.ID)
	c, i := u.usageEntry("acc:" + string(a.ID))
	sel := c != nil && u.usageRowHovered(c, "acc:"+string(a.ID), i)
	look := radioOff
	switch {
	case r.was:
		look = radioWas
	case r.Current, r.Waiting:
		look = radioOn
	case r.Off:
		look = radioDisabled
	case sel:
		look = radioHot
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: usageSide, Right: usageSide, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dims := layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.accountRadio(gtx, look) })
					mark := func(gtx layout.Context) layout.Dimensions { return dims }
					switch {
					case r.was:
						u.Area("usage-was:"+string(a.ID), mark)(gtx)
					case r.Current:
						u.Area("usage-current:"+string(a.ID), mark)(gtx)
					case r.Waiting:
						u.Area("usage-picked:"+string(a.ID), mark)(gtx)
					}
					return layout.Dimensions{Size: image.Pt(gtx.Dp(usageRadioColumn), 0)}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lines := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.usageAccountName(gtx, r, sel) }),
					}
					if r.say != "" {
						lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: usageMoveGap, Bottom: usageMoveGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.usageMoveLine(gtx, r)
							})
						}))
					}
					if !r.noMeter && !u.withoutLimit(r, gtx.Now) {
						lines = append(lines,
							kit.Vspace(theme.PadSmall),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.UsageMeters(gtx, a, m) }),
							u.forecastLine(a.ID, m.Limits, gtx.Now, layout.Inset{Top: 2}),
						)
					}
					if today := DayWords(u.State(), m.Today.On(gtx.Now)); today != "" {
						lines = append(lines, kit.Vspace(2), layout.Rigid(u.Area("usage-today:"+string(a.ID), u.usageNote(today))))
					}
					for _, text := range []string{m.Today.On(gtx.Now).TokenDetails(), m.TokenWords()} {
						if text != "" {
							lines = append(lines, kit.Vspace(2), layout.Rigid(u.usageNote(text)))
						}
					}
					if m.Credits != nil {
						lines = append(lines, kit.Vspace(2), layout.Rigid(u.usageNote(m.Credits.Words())))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
			)
		})
	}
	if c == nil {
		return u.Area(id, body)(gtx)
	}
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			in := gtx.Dp(theme.PadSmall)
			r := image.Rect(in, 0, size.X-in, size.Y)
			veil := theme.Text
			switch {
			case u.Held(c, id):
				veil.A = 0x1c
				kit.FillRoundRectAt(gtx, r, veil, gtx.Dp(6))
			case c.Hovered():
				veil.A = 0x10
				kit.FillRoundRectAt(gtx, r, veil, gtx.Dp(6))
			case sel:
				kit.FillRoundRectAt(gtx, r, theme.Selected, gtx.Dp(6))
			}
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return body(gtx)
		})
	}))
}

func (u *Usage) usageMoveLine(gtx layout.Context, r AccountRow) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		say := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, r.say)
		say.MaxLines, say.LineHeightScale = 0, theme.Leading
		lines := []layout.FlexChild{layout.Rigid(u.Area("usage-move:"+string(r.Acc.ID), say.Layout))}
		if r.small != "" {
			small := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.small)
			small.MaxLines, small.LineHeightScale = 0, theme.Leading
			lines = append(lines, layout.Rigid(small.Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	buttons := func(gtx layout.Context) layout.Dimensions {
		var row []layout.FlexChild
		for i, a := range r.actions {
			if i > 0 {
				row = append(row, kit.Hspace(usageMoveGap*2))
			}
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.usageRowButton(gtx, a) }))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
	m := op.Record(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints.Min = image.Point{}
	bw := buttons(bgtx).Size.X
	m.Stop()
	if gtx.Constraints.Max.X-bw-gtx.Dp(usageMoveGap*2) < gtx.Dp(usageMoveTextMin) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(words),
			kit.Vspace(usageMoveGap),
			layout.Rigid(buttons),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, words),
		kit.Hspace(usageMoveGap*2),
		layout.Rigid(buttons),
	)
}

func (u *Usage) usageRowButton(gtx layout.Context, a rowAction) layout.Dimensions {
	c, sel := u.usageEntryButton(a.entry)
	if c == nil {
		return layout.Dimensions{}
	}
	kind := kit.ButtonPlain
	if a.primary {
		kind = kit.ButtonPrimary
	}
	id := "btn:usage-" + a.entry
	dims := u.ButtonWith(gtx, c, id, kind, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, a.label))
	if sel {
		u.Ring(gtx, c, image.Rectangle{Max: dims.Size}, kit.ButtonRadius(gtx))
	}
	return dims
}

func (u *Usage) usageAccountName(gtx layout.Context, r AccountRow, sel bool) layout.Dimensions {
	a := r.Acc
	ink := theme.Text
	if r.Off && !r.Current {
		ink = theme.TextDim
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSize, ink, a.Name)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		u.newAgentsMark(r),
		kit.Hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			tag := r.tag
			if tag == "" {
				tag = usageAccountPlanTag(u.AccountKindTag(a), u.State().PlanName(a.ID))
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, tag)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case sel && r.Hint != "":
				return u.Area("usage-hint:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, r.Hint).Layout)(gtx)
			case r.note != "":
				return u.Area("usage-note:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeNote, r.noteInk, r.note).Layout)(gtx)
			}
			return layout.Dimensions{}
		}),
	)
}

func (u *Usage) UsageMeters(gtx layout.Context, a core.Account, m core.AccountMeter) layout.Dimensions {
	asking := u.State().AskingLimits(a.ID)
	if len(m.Limits) == 0 {
		text := u.AccountNoMeter(a, m, gtx.Now)
		if asking {
			text += ", asking…"
		}
		return u.Area("usage-meters:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)(gtx)
	}
	stale := core.ReadingStale(m.At, gtx.Now)
	var rows []layout.FlexChild
	for _, l := range m.Limits {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.usageMeter(gtx, l, stale, "usage-reset-since:"+string(a.ID)+":"+l.Key())
		}))
	}
	if age := readingAgeWords(m.At, stale, asking, gtx.Now); age != "" {
		rows = append(rows, layout.Rigid(u.Area("usage-age:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, age).Layout)))
	}
	return u.Area("usage-meters:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func (u *Usage) usageMeter(gtx layout.Context, l core.UsageLimit, stale bool, resetSince string) layout.Dimensions {
	past := !l.ResetsAt.IsZero() && !gtx.Now.Before(l.ResetsAt)
	l = LiveLimit(l, gtx.Now)
	level := u.State().Settings.UsagePrefs().Level(l.Percent)
	ink := theme.Text
	if stale {
		ink = theme.TextDim
	}
	share := ink
	if level != core.UsageLevelNormal {
		share = UsageColour(level)
	}
	note := func(c color.NRGBA, s string) layout.Widget {
		return u.Label(theme.FontUI, theme.TextSizeNote, c, s).Layout
	}
	column := func(w unit.Dp, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(w)
			return content(gtx)
		})
	}
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			column(usageAccountWindow, note(ink, l.Name())),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return UsageBar(gtx, usageAccountWindow, l.Percent, UsageColour(level))
			}),
			column(usageAccountShare, func(gtx layout.Context) layout.Dimensions {
				if past {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}
				return layout.E.Layout(gtx, u.Label(theme.Digits(theme.FontUIMedium), theme.TextSizeNote, share, fmt.Sprintf("%d%%", int(l.Percent))).Layout)
			}),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case past:
					return u.Area(resetSince, note(theme.TextDim, "reset since"))(gtx)
				case l.ResetsAt.IsZero() || stale:
					return layout.Dimensions{}
				}
				return note(theme.TextDim, "resets "+core.FormatReset(l.ResetsAt, gtx.Now))(gtx)
			}),
		)
	})
}

const usageSide = kit.ListSide

func (u *Usage) usageTitle(head string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: usageSide, Right: usageSide, Top: 12, Bottom: 4}.Layout(gtx,
			u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, head).Layout)
	})
}

func (u *Usage) pickHead(sets, does string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("usage:head", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, sets).Layout)),
			layout.Rigid(u.usageNote(does)),
		)
	}
}

func (u *Usage) usageNote(s string) layout.Widget {
	l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.ReplaceAll(s, " · ", ", "))
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l.Layout
}

func (u *Usage) withoutLimit(r AccountRow, now time.Time) bool {
	if r.noMeter || r.heading != "" && r.Acc.Name == "" {
		return false
	}
	m := u.State().AccountMeter(r.Acc.ID)
	return len(m.Limits) == 0 && !u.State().AskingLimits(r.Acc.ID) && strings.HasPrefix(u.AccountNoMeter(r.Acc, m, now), "No meter")
}

func (u *Usage) noMeterLine(rows []AccountRow, now time.Time) string {
	var names []string
	for _, r := range rows {
		if u.withoutLimit(r, now) && !slices.Contains(names, r.Acc.Name) {
			names = append(names, r.Acc.Name)
		}
	}
	switch n := len(names); n {
	case 0:
		return ""
	case 1:
		return names[0] + " has no limit bento can read."
	default:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1] + " have no limit bento can read."
	}
}

var codexRefresh = uiview.SwitcherEntry{Id: "refresh", Label: "Refresh Codex", Detail: "ask Codex's plans now"}

func (u *Usage) limitsFootLine() layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		words := "bento reads these limits from your agents' answers."
		if core.LimitsAsked() {
			words = "bento reads these limits from your agents' answers, and asks for an idle account's when you look."
		}
		if acc, _, _ := u.usageInView(); acc.ID == core.OpencodeOwnSignIn {
			words = "bento reads these limits from OpenCode while a Go agent is open."
		}
		return layout.Inset{Left: usageSide, Right: usageSide, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, u.Area("usage:foot", u.usageNote(words)))
	})
}

func readingAgeWords(at time.Time, stale, asking bool, now time.Time) string {
	var parts []string
	if stale {
		parts = append(parts, core.ReadingAge(at, now))
	}
	if asking {
		parts = append(parts, "asking…")
	}
	return strings.Join(parts, ", ")
}

type radioLook int

const (
	radioOff radioLook = iota
	radioHot
	radioOn
	radioWas
	radioDisabled
)

func (u *Usage) accountRadio(gtx layout.Context, look radioLook) layout.Dimensions {
	switch look {
	case radioOn:
		return u.RadioFace(gtx, true, false)
	case radioWas:
		return u.RadioFace(gtx, true, true)
	case radioDisabled:
		return u.RadioFace(gtx, false, true)
	case radioHot:
		return u.RadioFaceOver(gtx, false, true, false)
	}
	return u.RadioFace(gtx, false, false)
}

func (u *Usage) usageKind() core.AgentKind {
	if u.FocusArea() == uiview.AreaConcierge {
		return u.State().ConciergeKind()
	}
	if ag, ok := u.State().AgentInView(); ok {
		return core.AgentKindOfName(ag.Name)
	}
	if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
		return u.State().AgentTypeOf(u.SpaceConfigOf(sp, u.Now()).Agent.Command)
	}
	if pick := u.State().NewSpaceAgentNow(); pick.Known() {
		return u.State().AgentWordKind(pick.Word)
	}
	return ""
}

func (u *Usage) usageInView() (core.Account, core.UsageSnapshot, bool) {
	if u.FocusArea() == uiview.AreaConcierge {
		account, _ := u.conciergeUsageAccount()
		meter := u.State().AccountMeter(account.ID)
		return account, core.UsageSnapshot{At: meter.At, Limits: meter.Limits, Plan: meter.Plan}, true
	}
	return u.State().UsageInView(u.usageKind())
}

func (u *Usage) conciergeUsageAccount() (core.Account, bool) {
	kind := u.State().ConciergeKind()
	for _, id := range []core.ID{u.State().Concierge.AccountRan, u.State().Settings.Concierge.Account} {
		if account, ok := u.State().Account(id); ok && account.Agent == kind {
			return account, true
		}
	}
	return u.State().DefaultAccount(kind)
}

func usageAccountPlanTag(kind, plan string) string {
	if plan == "" || plan == kind {
		return kind
	}
	return kind + ", " + plan
}

func (u *Usage) notSignedInWhereItRuns(pane core.ID, acc core.Account) core.SignInPlace {
	if !acc.SignsInItself() {
		return ""
	}
	if pl, ok := u.State().PlaceOfPane(pane); !ok || !pl.PlansSignInHere() {
		return ""
	}
	place, ok := u.State().SignInPlaceOfPane(pane)
	if !ok || !u.State().SignInKnownOut(acc.ID, place) {
		return ""
	}
	return place
}
