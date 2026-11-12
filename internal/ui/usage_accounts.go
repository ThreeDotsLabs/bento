package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	usageAccountWindow unit.Dp = 120
	usageAccountShare  unit.Dp = 36
	usageRadioColumn   unit.Dp = 24
)

type accountRow struct {
	acc              core.Account
	group            string
	current, waiting bool
	hint             string
	note             string
	noteInk          color.NRGBA
	off              bool
	restart          bool
}

func (u *UI) usageAgent() (core.Agent, bool) {
	if u.focusArea == areaConcierge {
		return core.Agent{}, false
	}
	ag, ok := u.state.AgentInView()
	if !ok {
		return core.Agent{}, false
	}
	return ag, true
}

func (u *UI) usageAccountRows() []accountRow {
	if u.focusArea == areaConcierge {
		ran, _ := u.conciergeUsageAccount()
		var rows []accountRow
		for _, acc := range u.state.MacAccounts(u.state.Settings.Concierge.AgentKind()) {
			row := accountRow{acc: acc, current: acc.ID == ran.ID, hint: "Move here · next request"}
			if row.current {
				row.off = true
			} else if u.accountSpent(acc) {
				row.note, row.noteInk = u.spentNote(acc), theme.Danger
			}
			rows = append(rows, row)
		}
		return rows
	}
	if ag, ok := u.usageAgent(); ok {
		ran, _ := u.state.PaneAccount(ag.PaneID)
		_, _, pane, _ := u.state.Pane(ag.PaneID)
		var rows []accountRow
		for _, a := range u.state.SwitchAccounts(ag.PaneID) {
			r := accountRow{acc: a, current: a.ID == ran.ID, waiting: a.ID == pane.AccountNext}
			switch {
			case r.current && pane.AccountNext != "":
				r.hint = "Stay here · cancels the move"
			case r.current:
				r.off = true
			case r.waiting:
				r.note, r.noteInk = "after this turn", theme.TextDim
				r.hint, r.restart = "Restart now · stops its turn", true
			case u.state.MovesAtOnce(ag.PaneID, a):
				r.hint = "Move here · no restart"
			case ag.InTurn():
				r.hint, r.restart = "Restart here when its turn ends", true
			default:
				r.hint, r.restart = "Restart here · conversation resumes", true
			}
			if !r.current && !r.waiting && u.accountSpent(a) {
				r.note, r.noteInk = u.spentNote(a), theme.Danger
			}
			rows = append(rows, r)
		}
		return rows
	}
	var rows []accountRow
	kinds := []core.AgentKind{core.AgentClaude, core.AgentCodex}
	for _, kind := range kinds {
		accts := u.state.MacAccounts(kind)
		if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
			for _, a := range sp.Accounts {
				if a.Agent.Name() == kind.Name() {
					accts = append(accts, a)
				}
			}
		}
		if kind == core.AgentCodex && !u.codexInUse(accts) {
			continue
		}
		def, _ := u.state.DefaultAccount(kind)
		for i, a := range accts {
			r := accountRow{acc: a, current: a.ID == def.ID, hint: "New agents start here · running ones stay"}
			if i == 0 {
				r.group = u.state.AgentTypeName(kind)
			}
			switch {
			case r.current:
				r.hint, r.off = "", true
			case a.Project():
				r.hint, r.off = "", true
				r.note, r.noteInk = "set in Space Settings", theme.TextDim
			}
			rows = append(rows, r)
		}
	}
	return rows
}

func (u *UI) accountSpent(a core.Account) bool {
	for _, l := range u.state.AccountMeter(a.ID).Limits {
		if liveLimit(l, u.now).Percent >= 100 {
			return true
		}
	}
	return false
}

func (u *UI) spentNote(a core.Account) string {
	var soonest core.UsageLimit
	for _, l := range u.state.AccountMeter(a.ID).Limits {
		if liveLimit(l, u.now).Percent < 100 || l.ResetsAt.IsZero() {
			continue
		}
		if soonest.ResetsAt.IsZero() || l.ResetsAt.Before(soonest.ResetsAt) {
			soonest = l
		}
	}
	if soonest.ResetsAt.IsZero() {
		return "limit reached"
	}
	return "limit reached · resets " + resetShort(soonest.ResetsAt, u.now)
}

func (u *UI) codexInUse(accts []core.Account) bool {
	if len(accts) > 1 {
		return true
	}
	for _, a := range accts {
		if len(u.state.AccountMeter(a.ID).Limits) > 0 || len(u.state.AgentsOn(a.ID)) > 0 {
			return true
		}
	}
	return false
}

func (u *UI) usageAccountEntries() []switcherEntry {
	var out []switcherEntry
	if label, _, ok := u.strayMove(); ok {
		out = append(out, switcherEntry{id: "move", label: label})
	}
	for _, r := range u.usageAccountRows() {
		if !r.off {
			out = append(out, switcherEntry{id: "acc:" + string(r.acc.ID), label: r.acc.Name})
		}
	}
	return append(out,
		switcherEntry{id: "refresh", label: "Refresh", detail: "fetch now"},
		switcherEntry{id: "accounts", label: "Accounts…", detail: "Settings › Accounts"},
		switcherEntry{id: "alerts", label: "Alerts…", detail: "Settings › Usage"},
	)
}

func (u *UI) syncUsageEntries() {
	p := &u.popup
	sel := ""
	if p.selected >= 0 && p.selected < len(p.entries) {
		sel = p.entries[p.selected].id
	}
	p.entries = u.usageAccountEntries()
	for len(p.clicks) < len(p.entries) {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	p.selected = -1
	for i, e := range p.entries {
		if e.id == sel {
			p.selected = i
		}
	}
}

func (u *UI) strayMove() (label string, cmd core.RestartOnAccount, ok bool) {
	if u.focusArea == areaConcierge {
		return "", core.RestartOnAccount{}, false
	}
	acc, found := u.state.SpaceAccountInView(u.usageKind())
	stray := u.agentsOffSpaceAccount(acc)
	if !found || len(stray) == 0 {
		return "", core.RestartOnAccount{}, false
	}
	label = "Restart Them on " + acc.Name
	if u.state.AllMoveAtOnce(stray, acc) {
		label = "Move Them to " + acc.Name
	}
	return label, core.RestartOnAccount{PaneIDs: stray, AccountID: acc.ID}, true
}

func (u *UI) agentsOffSpaceAccount(acc core.Account) []core.ID {
	var out []core.ID
	for _, ag := range u.state.Agents {
		if ag.SpaceID != u.state.ActiveSpaceID || core.AgentKindOfName(ag.Name) != acc.Agent {
			continue
		}
		if ran, ok := u.state.PaneAccount(ag.PaneID); ok && ran.ID != acc.ID {
			out = append(out, ag.PaneID)
		}
	}
	return out
}

func (u *UI) pickAccount(id core.ID) {
	var row accountRow
	found := false
	for _, r := range u.usageAccountRows() {
		if r.acc.ID == id {
			row, found = r, true
		}
	}
	if !found || row.off {
		return
	}
	if u.focusArea == areaConcierge {
		settings := u.state.Settings.Concierge
		settings.Account = row.acc.ID
		u.sink.Push(core.SetConciergeSettings{Settings: settings})
		return
	}
	ag, ok := u.usageAgent()
	switch {
	case !ok:
		u.sink.Push(core.SetDefaultAccount{Agent: row.acc.Agent, ID: row.acc.ID})
	case row.current:
		u.sink.Push(core.CancelAccountRestart{PaneID: ag.PaneID})
	case row.waiting:
		u.sink.Push(core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: row.acc.ID, Now: []core.ID{ag.PaneID}})
	default:
		u.sink.Push(core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: row.acc.ID})
	}
}

func (u *UI) usageEntryButton(id string) (*widget.Clickable, bool) {
	c, i := u.usageEntry(id)
	return c, c != nil && u.popup.selected == i
}

func (u *UI) usageEntry(id string) (*widget.Clickable, int) {
	p := &u.popup
	for i, e := range p.entries {
		if e.id == id {
			for len(p.clicks) <= i {
				p.clicks = append(p.clicks, widget.Clickable{})
			}
			return &p.clicks[i], i
		}
	}
	return nil, -1
}

func (u *UI) usageEntryLink(id, text string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		c, sel := u.usageEntryButton(id)
		if c == nil {
			return layout.Dimensions{}
		}
		return u.highlighted(gtx, sel, func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, c, "usage:"+id, text)
		})
	})
}

func (u *UI) highlighted(gtx layout.Context, on bool, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			if on {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(theme.Radius))
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, w)
}

func (u *UI) usageAccountsBody(gtx layout.Context) layout.Dimensions {
	age := "never read"
	_, usage, _ := u.usageInView()
	if at := usage.Snapshot.At; !at.IsZero() {
		age = "as of " + core.FormatAge(at, gtx.Now)
	}
	rows := u.usageAccountRows()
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
					layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSize, theme.Text, head).Layout),
					layout.Rigid(u.area("usage:age", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, age).Layout)),
				)
			})
		}),
	}
	if label, cmd, ok := u.strayMove(); ok {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 2, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%s of this space still run on another account", agentsWord(len(cmd.PaneIDs)))).Layout),
					u.usageEntryLink("move", label),
				)
			})
		}))
	}
	if ag, ok := u.usageAgent(); ok {
		children = append(children, section(u.area("usage:head", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, ag.Name+" · "+u.agentWorktree(ag)+" runs on").Layout)))
	} else if u.focusArea == areaConcierge {
		children = append(children, section(u.area("usage:head", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Concierge · "+u.usageKind().Display()+" runs on").Layout)))
	}
	for i, r := range rows {
		switch {
		case r.group != "":
			if i > 0 {
				children = append(children, vspace(4), layout.Rigid(hline(theme.BorderLight)))
			}
			children = append(children, section(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.group+" · new agents start on").Layout))
		case i > 0:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12 + usageRadioColumn}.Layout(gtx, hline(theme.BorderLight))
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.usageAccountRow(gtx, r)
		}))
	}
	var foot []int
	for i, e := range u.popup.entries {
		if e.id == "refresh" || e.id == "accounts" || e.id == "alerts" {
			foot = append(foot, i)
		}
	}
	children = append(children, vspace(2), layout.Rigid(hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.popupColumn(gtx, "usage:", "", foot)
	}), vspace(4))
	return u.area("usage:accounts", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) usageRowHovered(c *widget.Clickable, id string, i int) bool {
	p := &u.popup
	switch {
	case c.Hovered() && p.hovered != id:
		p.hovered, p.selected = id, i
	case !c.Hovered() && p.hovered == id:
		p.hovered = ""
	}
	return p.selected == i
}

func (u *UI) usageAccountRow(gtx layout.Context, r accountRow) layout.Dimensions {
	a := r.acc
	m := u.state.AccountMeter(a.ID)
	id := "usage-account:" + string(a.ID)
	c, i := u.usageEntry("acc:" + string(a.ID))
	sel := c != nil && u.usageRowHovered(c, "acc:"+string(a.ID), i)
	look := radioOff
	switch {
	case r.current:
		look = radioOn
	case r.waiting:
		look = radioWait
	case r.off:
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
					if r.current {
						u.area("usage-current:"+string(a.ID), radio)(gtx)
					} else {
						radio(gtx)
					}
					return layout.Dimensions{Size: image.Pt(gtx.Dp(usageRadioColumn), 0)}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lines := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.usageAccountName(gtx, r, sel) }),
						vspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.usageMeters(gtx, a, m) }),
					}
					if today := m.Today.On(gtx.Now).Words(); today != "" {
						lines = append(lines, vspace(2), layout.Rigid(u.area("usage-today:"+string(a.ID), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, today).Layout)))
					}
					for _, text := range []string{m.Today.On(gtx.Now).TokenDetails(), m.TokenWords()} {
						if text != "" {
							lines = append(lines, vspace(2), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
						}
					}
					if m.Credits != nil {
						lines = append(lines, vspace(2), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, m.Credits.Words()).Layout))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
			)
		})
	}
	if c == nil {
		return u.area(id, body)(gtx)
	}
	return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			switch {
			case u.held(c, id):
				fillRect(gtx, size, theme.Pressed)
			case c.Hovered():
				fillRect(gtx, size, theme.Hover)
			case sel:
				fillRect(gtx, size, theme.Selected)
			}
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return body(gtx)
		})
	}))
}

func (u *UI) usageAccountName(gtx layout.Context, r accountRow, sel bool) layout.Dimensions {
	a := r.acc
	ink := theme.Text
	if r.off && !r.current {
		ink = theme.TextDim
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIMedium, theme.TextSize, ink, a.Name)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, usageAccountPlanTag(u.accountKindTag(a), u.state.AccountMeter(a.ID).Plan))
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case sel && r.hint != "":
				return u.area("usage-hint:"+string(a.ID), u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, r.hint).Layout)(gtx)
			case r.note != "":
				return u.area("usage-note:"+string(a.ID), u.label(theme.FontUI, theme.TextSizeSmall, r.noteInk, r.note).Layout)(gtx)
			}
			return layout.Dimensions{}
		}),
	)
}

func (u *UI) usageMeters(gtx layout.Context, a core.Account, m core.AccountMeter) layout.Dimensions {
	if len(m.Limits) == 0 {
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.accountNoMeter(a, m, gtx.Now)).Layout(gtx)
	}
	prefs := u.state.Settings.UsagePrefs()
	stale := !m.At.IsZero() && gtx.Now.Sub(m.At) > core.UsageStaleAfter
	var rows []layout.FlexChild
	for _, l := range m.Limits {
		l := liveLimit(l, gtx.Now)
		level := prefs.Level(l.Percent)
		name, share := theme.Text, theme.Text
		if stale {
			name, share = theme.TextDim, theme.TextDim
		}
		if level != core.UsageLevelNormal {
			share = usageColour(level)
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(usageAccountWindow)
						return u.label(theme.FontUI, theme.TextSizeSmall, name, l.Name()).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return usageBar(gtx, usageAccountWindow, l.Percent, usageColour(level))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(usageAccountShare)
						return layout.E.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, share, fmt.Sprintf("%d%%", int(l.Percent))).Layout)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if l.ResetsAt.IsZero() || stale {
							return layout.Dimensions{}
						}
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resets "+core.FormatReset(l.ResetsAt, gtx.Now)).Layout(gtx)
					}),
				)
			})
		}))
	}
	if stale {
		rows = append(rows, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Numbers from "+core.FormatAge(m.At, gtx.Now)).Layout))
	}
	return u.area("usage-meters:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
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

func (u *UI) accountRadio(gtx layout.Context, look radioLook) layout.Dimensions {
	size := gtx.Dp(14)
	full := image.Rectangle{Max: image.Pt(size, size)}
	switch look {
	case radioOn:
		return u.radioDot(gtx, true)
	case radioHot:
		tint := theme.Accent
		tint.A = 0x30
		fillEllipse(gtx, full, tint)
		u.strokeRoundRect(gtx, full.Max, theme.Accent, size/2)
	case radioWait:
		const dots = 10
		d := float64(gtx.Dp(2.5))
		r := float64(size)/2 - d/2
		for k := range dots {
			t := 2 * math.Pi * float64(k) / dots
			x := float64(size)/2 + r*math.Cos(t) - d/2
			y := float64(size)/2 + r*math.Sin(t) - d/2
			fillEllipse(gtx, image.Rect(int(x), int(y), int(x+d), int(y+d)), theme.Accent)
		}
	case radioDisabled:
		u.strokeRoundRect(gtx, full.Max, theme.BorderLight, size/2)
	default:
		return u.radioDot(gtx, false)
	}
	return layout.Dimensions{Size: full.Max}
}

func (u *UI) usageKind() core.AgentKind {
	if u.focusArea == areaConcierge {
		return u.state.Settings.Concierge.AgentKind()
	}
	if ag, ok := u.state.AgentInView(); ok {
		return core.AgentKindOfName(ag.Name)
	}
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		return u.state.AgentTypeOf(u.spaceConfigOf(sp, u.now).Agent.Command)
	}
	return core.AgentClaude
}
func (u *UI) usageInView() (core.Account, core.Usage, bool) {
	if u.focusArea == areaConcierge {
		account, _ := u.conciergeUsageAccount()
		if account.ID == core.TerminalAccountID(core.AgentClaude) {
			return account, u.state.Usage, true
		}
		meter := u.state.AccountMeter(account.ID)
		return account, core.Usage{Snapshot: core.UsageSnapshot{At: meter.At, Limits: meter.Limits}}, true
	}
	return u.state.UsageInView(u.usageKind())
}

func (u *UI) conciergeUsageAccount() (core.Account, bool) {
	kind := u.state.Settings.Concierge.AgentKind()
	for _, id := range []core.ID{u.state.Concierge.AccountRan, u.state.Settings.Concierge.Account} {
		if account, ok := u.state.Account(id); ok && account.Agent == kind {
			return account, true
		}
	}
	return u.state.DefaultAccount(kind)
}

func usageAccountPlanTag(kind, plan string) string {
	if plan == "" {
		return kind
	}
	return kind + " · " + plan
}
