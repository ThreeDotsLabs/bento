package usage

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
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
	heading          string
	provider         core.Provider
	tag              string
	noMeter          bool
}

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
				r.Hint = "Stay here · cancels the move"
			case r.Current:
				r.Off = true
			case r.Waiting:
				r.note, r.noteInk = "after this turn", theme.TextDim
				r.Hint, r.Restart = "Restart now · stops its turn", true
			case u.State().MovesAtOnce(ag.PaneID, a):
				r.Hint = "Move here · no restart"
			case ag.InTurn():
				r.Hint, r.Restart = "Restart here when its turn ends", true
			default:
				r.Hint, r.Restart = "Restart here · conversation resumes", true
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
	}
	out = append(out, usageTabEntries...)
	return append(out,
		uiview.SwitcherEntry{Id: "refresh", Label: "Refresh", Detail: "fetch now"},
		uiview.SwitcherEntry{Id: "accounts", Label: "Accounts…", Detail: "Settings › Accounts"},
		uiview.SwitcherEntry{Id: "alerts", Label: "Alerts and Budgets…", Detail: "Settings › Usage"},
	)
}

func (u *Usage) syncUsageEntries() {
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
	switch {
	case !ok:
		u.PushCmd(core.SetDefaultAccount{Agent: row.Acc.Agent, ID: row.Acc.ID, From: core.ChoiceFromUsagePopup})
	case row.Current:
		u.PushCmd(core.CancelAccountRestart{PaneID: ag.PaneID})
	case row.Waiting:
		u.PushCmd(core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: row.Acc.ID, Now: []core.ID{ag.PaneID}, From: core.ChoiceFromUsagePopup})
	default:
		u.PushCmd(core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: row.Acc.ID, From: core.ChoiceFromUsagePopup})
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
	age := "never read"
	_, usage, _ := u.usageInView()
	if at := usage.Snapshot.At; !at.IsZero() {
		age = "as of " + core.FormatAge(at, gtx.Now)
	}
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
			return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 2}.Layout(gtx, w)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, head).Layout),
					layout.Rigid(u.Area("usage:age", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, age).Layout)),
				)
			})
		}),
	}
	if label, cmd, ok := u.strayMove(); ok {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 2, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%s of this space still run on another account", AgentsWord(len(cmd.PaneIDs)))).Layout),
					u.usageEntryLink("move", label),
				)
			})
		}))
	}
	if ag, ok := u.UsageAgent(); ok {
		children = append(children, section(u.Area("usage:head", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, ag.Name+" · "+u.AgentWorktree(ag)+" runs on").Layout)))
	} else if u.FocusArea() == uiview.AreaConcierge {
		children = append(children, section(u.Area("usage:head", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Concierge · "+u.usageKind().Display()+" runs on").Layout)))
	}
	for i, r := range rows {
		switch {
		case r.heading != "":
			if i > 0 {
				children = append(children, kit.Vspace(4), layout.Rigid(kit.Hline(theme.BorderLight)))
			}
			children = append(children, section(u.Area("usage-group:"+string(r.provider), u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.heading).Layout)))
		case r.group != "":
			if i > 0 {
				children = append(children, kit.Vspace(4), layout.Rigid(kit.Hline(theme.BorderLight)))
			}
			children = append(children, section(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.group+" · new agents start on").Layout))
		case i > 0:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12 + usageRadioColumn}.Layout(gtx, kit.Hline(theme.BorderLight))
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.usageAccountRow(gtx, r)
		}))
	}
	var foot []int
	for i, e := range u.PopupList().Entries {
		if e.Id == "refresh" || e.Id == "accounts" || e.Id == "alerts" || e.Id == "open-usage" || e.Id == "budget-while" {
			foot = append(foot, i)
		}
	}
	children = append(children, kit.Vspace(2), layout.Rigid(kit.Hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.PopupColumn(gtx, "usage:", "", foot)
	}), kit.Vspace(4))
	return u.Area("usage:accounts", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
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
	case r.Current:
		look = radioOn
	case r.Waiting:
		look = radioWait
	case r.Off:
		look = radioDisabled
	case sel:
		look = radioHot
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					radio := func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.accountRadio(gtx, look) })
					}
					if r.Current {
						u.Area("usage-current:"+string(a.ID), radio)(gtx)
					} else {
						radio(gtx)
					}
					return layout.Dimensions{Size: image.Pt(gtx.Dp(usageRadioColumn), 0)}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lines := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.usageAccountName(gtx, r, sel) }),
					}
					if !r.noMeter {
						lines = append(lines,
							kit.Vspace(2),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.UsageMeters(gtx, a, m) }),
							u.forecastLine(a.ID, m.Limits, gtx.Now, layout.Inset{Top: 2}),
						)
					}
					if today := m.Today.On(gtx.Now).Words(); today != "" {
						lines = append(lines, kit.Vspace(2), layout.Rigid(u.Area("usage-today:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, today).Layout)))
					}
					for _, text := range []string{m.Today.On(gtx.Now).TokenDetails(), m.TokenWords()} {
						if text != "" {
							lines = append(lines, kit.Vspace(2), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
						}
					}
					if m.Credits != nil {
						lines = append(lines, kit.Vspace(2), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, m.Credits.Words()).Layout))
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
			switch {
			case u.Held(c, id):
				kit.FillRect(gtx, size, theme.Pressed)
			case c.Hovered():
				kit.FillRect(gtx, size, theme.Hover)
			case sel:
				kit.FillRect(gtx, size, theme.Selected)
			}
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return body(gtx)
		})
	}))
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
		kit.Hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			tag := r.tag
			if tag == "" {
				tag = usageAccountPlanTag(u.AccountKindTag(a), u.State().AccountMeter(a.ID).Plan)
			}
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, tag)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case sel && r.Hint != "":
				return u.Area("usage-hint:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, r.Hint).Layout)(gtx)
			case r.note != "":
				return u.Area("usage-note:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeSmall, r.noteInk, r.note).Layout)(gtx)
			}
			return layout.Dimensions{}
		}),
	)
}

func (u *Usage) UsageMeters(gtx layout.Context, a core.Account, m core.AccountMeter) layout.Dimensions {
	if len(m.Limits) == 0 {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.AccountNoMeter(a, m, gtx.Now)).Layout(gtx)
	}
	prefs := u.State().Settings.UsagePrefs()
	stale := !m.At.IsZero() && gtx.Now.Sub(m.At) > core.UsageStaleAfter
	var rows []layout.FlexChild
	for _, l := range m.Limits {
		l := LiveLimit(l, gtx.Now)
		level := prefs.Level(l.Percent)
		name, share := theme.Text, theme.Text
		if stale {
			name, share = theme.TextDim, theme.TextDim
		}
		if level != core.UsageLevelNormal {
			share = UsageColour(level)
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(usageAccountWindow)
						return u.Label(theme.FontUI, theme.TextSizeSmall, name, l.Name()).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return UsageBar(gtx, usageAccountWindow, l.Percent, UsageColour(level))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(usageAccountShare)
						return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, share, fmt.Sprintf("%d%%", int(l.Percent))).Layout)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if l.ResetsAt.IsZero() || stale {
							return layout.Dimensions{}
						}
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resets "+core.FormatReset(l.ResetsAt, gtx.Now)).Layout(gtx)
					}),
				)
			})
		}))
	}
	if stale {
		rows = append(rows, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Numbers from "+core.FormatAge(m.At, gtx.Now)).Layout))
	}
	return u.Area("usage-meters:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

type radioLook int

const (
	radioOff radioLook = iota
	radioHot
	radioOn
	radioWait
	radioDisabled
)

func (u *Usage) accountRadio(gtx layout.Context, look radioLook) layout.Dimensions {
	size := gtx.Dp(14)
	full := image.Rectangle{Max: image.Pt(size, size)}
	switch look {
	case radioOn:
		return u.RadioDot(gtx, true)
	case radioHot:
		tint := theme.Accent
		tint.A = 0x30
		kit.FillEllipse(gtx, full, tint)
		u.StrokeRoundRect(gtx, full.Max, theme.Accent, size/2)
	case radioWait:
		const dots = 10
		d := float64(gtx.Dp(2.5))
		r := float64(size)/2 - d/2
		for k := range dots {
			t := 2 * math.Pi * float64(k) / dots
			x := float64(size)/2 + r*math.Cos(t) - d/2
			y := float64(size)/2 + r*math.Sin(t) - d/2
			kit.FillEllipse(gtx, image.Rect(int(x), int(y), int(x+d), int(y+d)), theme.Accent)
		}
	case radioDisabled:
		u.StrokeRoundRect(gtx, full.Max, theme.BorderLight, size/2)
	default:
		return u.RadioDot(gtx, false)
	}
	return layout.Dimensions{Size: full.Max}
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

func (u *Usage) usageInView() (core.Account, core.Usage, bool) {
	if u.FocusArea() == uiview.AreaConcierge {
		account, _ := u.conciergeUsageAccount()
		if account.ID == core.TerminalAccountID(core.AgentClaude) {
			return account, u.State().Usage, true
		}
		meter := u.State().AccountMeter(account.ID)
		return account, core.Usage{Snapshot: core.UsageSnapshot{At: meter.At, Limits: meter.Limits}}, true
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
	if plan == "" {
		return kind
	}
	return kind + " · " + plan
}
