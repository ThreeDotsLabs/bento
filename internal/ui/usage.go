package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	usageBarWidth   unit.Dp = 40
	usageBarHeight  unit.Dp = 6
	usagePopupWidth unit.Dp = 580
	usageNarrow     unit.Dp = 900
)

type usageView struct {
	clicks []widget.Clickable
	tip    tooltip
}

func usageColour(level core.UsageLevel) color.NRGBA {
	switch level {
	case core.UsageLevelWarn:
		return theme.StatusColor(core.Working)
	case core.UsageLevelAlert, core.UsageLevelReached:
		return theme.Danger
	}
	return theme.TextDim
}

func (v *usageView) layout(u *UI, gtx layout.Context, narrow bool) layout.Dimensions {
	prefs := u.state.Settings.UsagePrefs()
	if !prefs.Show {
		return layout.Dimensions{}
	}
	acc, us, named := u.usageInView()
	now := gtx.Now
	limits := us.Visible(prefs, now)
	for len(v.clicks) < len(limits)+1 {
		v.clicks = append(v.clicks, widget.Clickable{})
	}
	for i := range v.clicks {
		if v.clicks[i].Clicked(gtx) {
			u.openUsagePopup()
		}
	}
	terminal := acc.ID == core.TerminalAccountID(core.AgentClaude)
	dims := u.hoverArea(gtx, &v.tip, func(gtx layout.Context) layout.Dimensions {
		if us.Snapshot.At.IsZero() {
			text := u.usageProviderName() + " usage —"
			if named {
				text = acc.Name + " · " + u.state.AccountSummary(acc.ID, now)
			}
			return u.quietControl(gtx, &v.clicks[0], "usage:none", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
		}
		children := make([]layout.FlexChild, 0, len(limits)*2+3)
		if named {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quietControl(gtx, &v.clicks[len(limits)], "usage:account", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, acc.Name).Layout)
			}), hspace(10))
		}
		for i, lim := range limits {
			if i > 0 {
				children = append(children, hspace(12))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quietControl(gtx, &v.clicks[i], "usage:"+lim.Key(), func(gtx layout.Context) layout.Dimensions {
					return u.usageSegment(gtx, lim, prefs.Level(lim.Percent), narrow, now)
				})
			}))
		}
		if us.Stale(now) || us.Error != "" && terminal {
			age := "· " + core.FormatAge(us.Snapshot.At, now)
			children = append(children, hspace(8), layout.Rigid(labelled("usage:stale", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, age).Layout)))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
	if v.tip.showing(now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:usage", dims.Size, tipAbove, 320, func(gtx layout.Context) layout.Dimensions {
			return u.usageTooltip(gtx, us, prefs)
		})
	}
	return dims
}

func (u *UI) usageSegment(gtx layout.Context, lim core.UsageLimit, level core.UsageLevel, narrow bool, now time.Time) layout.Dimensions {
	if level == core.UsageLevelReached {
		return u.pill(gtx, theme.Danger, theme.TextOnAccent, lim.Label()+" limit · resets "+core.FormatReset(lim.ResetsAt, now))
	}
	c := usageColour(level)
	children := []layout.FlexChild{
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, lim.Label()).Layout),
	}
	if !narrow {
		children = append(children, hspace(5), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return usageBar(gtx, usageBarWidth, lim.Percent, c)
		}))
	}
	children = append(children, hspace(5), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, fmt.Sprintf("%d%%", int(lim.Percent))).Layout))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func usageBar(gtx layout.Context, width unit.Dp, percent float64, fill color.NRGBA) layout.Dimensions {
	size := image.Pt(gtx.Dp(width), gtx.Dp(usageBarHeight))
	r := gtx.Dp(usageBarHeight) / 2
	fillRoundRect(gtx, size, theme.BorderLight, r)
	if w := usageFillWidth(size.X, size.Y, percent); w > 0 {
		fillRoundRect(gtx, image.Pt(w, size.Y), fill, r)
	}
	return layout.Dimensions{Size: size}
}

func usageFillWidth(track, height int, percent float64) int {
	if percent <= 0 {
		return 0
	}
	w := int(float64(track) * min(percent, 100) / 100)
	return min(max(w, height), track)
}

func (u *UI) usageTooltip(gtx layout.Context, us core.Usage, prefs core.UsagePrefs) layout.Dimensions {
	now := gtx.Now
	var children []layout.FlexChild
	if us.Snapshot.At.IsZero() {
		text := u.usageProviderName() + " usage has not been read yet."
		if us.Error != "" {
			text = us.Error
		}
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout(gtx)
	}
	for i, lim := range us.Snapshot.Limits {
		if i > 0 {
			children = append(children, vspace(3))
		}
		c := usageColour(prefs.Level(lim.Percent))
		if prefs.Level(lim.Percent) == core.UsageLevelNormal {
			c = theme.TextDim
		}
		text := fmt.Sprintf("%d%% · resets %s", int(lim.Percent), core.FormatReset(lim.ResetsAt, now))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(120)
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, lim.Name()).Layout(gtx)
				}),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, text).Layout),
			)
		}))
	}
	foot := []string{}
	if us.Snapshot.Plan != "" {
		foot = append(foot, us.Snapshot.Plan)
	}
	foot = append(foot, "as of "+core.FormatAge(us.Snapshot.At, now), "click for details")
	children = append(children, vspace(4), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(foot, " · ")).Layout))
	if us.Error != "" {
		children = append(children, vspace(2), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, us.Error).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) openUsagePopup() {
	if _, _, named := u.usageInView(); named {
		u.popup = popupState{kind: popupUsage, entries: u.usageAccountEntries(), selected: -1}
		return
	}
	var entries []switcherEntry
	entries = append(entries,
		switcherEntry{id: "refresh", label: "Refresh", detail: "fetch now"},
		switcherEntry{id: "alerts", label: "Alerts…", detail: "Settings › Usage"},
	)
	u.popup = popupState{kind: popupUsage, entries: entries}
}

func (u *UI) layoutUsagePopup(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	n := len(p.entries)
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameReturn},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.escape()
			return
		case key.NameDownArrow:
			p.selected = (p.selected + 1) % n
		case key.NameUpArrow:
			p.selected = (max(p.selected, 0) - 1 + n) % n
		case key.NameReturn:
			u.activateUsagePopup()
			if u.popup.kind != popupUsage {
				return
			}
		}
	}
	for i := range p.entries {
		for len(p.clicks) <= i {
			p.clicks = append(p.clicks, widget.Clickable{})
		}
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			u.activateUsagePopup()
			if u.popup.kind != popupUsage {
				return
			}
			break
		}
	}
	acc, us, named := u.usageInView()
	prefs := u.state.Settings.UsagePrefs()
	inset := layout.Inset{Bottom: theme.StatusBarHeight + 6, Right: 120}
	if named {
		u.syncUsageEntries()
		u.overlayAt(gtx, layout.SE, inset, int(usagePopupWidth), "popup:usage", func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &p.tag)
			return u.usageAccountsBody(gtx)
		})
		return
	}
	u.overlayAt(gtx, layout.SE, inset, int(usagePopupWidth), "popup:usage", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.usagePopupBody(gtx, acc, us, prefs, named)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.popupColumn(gtx, "usage:", "", idx)
			}),
		)
	})
}

func (u *UI) activateUsagePopup() {
	p := &u.popup
	id := ""
	if p.selected >= 0 && p.selected < len(p.entries) {
		id = p.entries[p.selected].id
	}
	if acc, ok := strings.CutPrefix(id, "acc:"); ok {
		u.pickAccount(core.ID(acc))
		return
	}
	u.closePopup()
	switch id {
	case "move":
		if _, cmd, ok := u.strayMove(); ok {
			u.sink.Push(cmd)
		}
		return
	case "accounts":
		u.openSettingsAt(pageAccounts)
		return
	case "refresh":
		u.sink.Push(core.RefreshUsage{})
	case "alerts":
		u.openSettingsOn(pageUsage, "alerts")
	}
	u.focusArea = areaPane
}

func (u *UI) usagePopupBody(gtx layout.Context, acc core.Account, us core.Usage, prefs core.UsagePrefs, named bool) layout.Dimensions {
	terminal := acc.ID == core.TerminalAccountID(core.AgentClaude) || acc.ID == ""
	now := gtx.Now
	row := func(l, r layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(l), layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(r))
			})
		})
	}
	section := func(title string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 2}.Layout(gtx,
				u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout)
		})
	}
	head := u.usageProviderName() + " usage"
	if named {
		head = acc.Name
	}
	if us.Snapshot.Plan != "" {
		head += " · " + us.Snapshot.Plan
	}
	age := "never read"
	if !us.Snapshot.At.IsZero() {
		age = "as of " + core.FormatAge(us.Snapshot.At, now)
	}
	children := []layout.FlexChild{
		vspace(6),
		row(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, head).Layout, u.area("usage:age", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, age).Layout)),
		vspace(4),
	}
	if us.Error != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Bottom: 4}.Layout(gtx, u.area("usage:error", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, us.Error).Layout))
		}))
	}
	if us.Snapshot.At.IsZero() && us.Error == "" {
		text := "Reading Claude Code's login from the Keychain… macOS may ask once."
		if acc.Agent == core.AgentCodex && acc.Kind == core.AccountPlan {
			text = "Reading Codex usage…"
		} else if !terminal {
			text = u.state.AccountSummary(acc.ID, now) + ": its agents' status line reports its limits, or what they spent."
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
			l.MaxLines = 0
			return layout.Inset{Left: 12, Right: 12, Bottom: 6}.Layout(gtx, u.area("usage:account-note", l.Layout))
		}))
	}
	for _, lim := range us.Snapshot.Limits {
		lim := lim
		level := prefs.Level(lim.Percent)
		c := usageColour(level)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(140)
						return u.label(theme.FontUI, theme.TextSize, theme.Text, lim.Name()).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return usageBar(gtx, 140, lim.Percent, c) }),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(40)
						return layout.E.Layout(gtx, u.label(theme.FontUI, theme.TextSize, c, fmt.Sprintf("%d%%", int(lim.Percent))).Layout)
					}),
					hspace(10),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resets "+core.FormatReset(lim.ResetsAt, now)).Layout),
				)
			})
		}))
	}
	todayOf := acc.ID
	if terminal {
		todayOf = core.TerminalAccountID(core.AgentClaude)
	}
	if today := u.state.AccountMeter(todayOf).Today.On(now).Words(); today != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.area("usage:today", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, today).Layout))
		}))
	}
	if tokens := u.state.AccountMeter(todayOf).TokenWords(); tokens != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.area("usage:tokens", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, tokens).Layout))
		}))
	}
	if detail := u.state.AccountMeter(todayOf).Today.On(now).TokenDetails(); detail != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.area("usage:token-details", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout))
		}))
	}
	if credits := u.state.AccountMeter(todayOf).Credits; credits != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.area("usage:credits", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, credits.Words()).Layout))
		}))
	}
	var surface []core.UsageRow
	for _, r := range us.Snapshot.Breakdown {
		if r.Percent > 0 {
			surface = append(surface, r)
		}
	}
	if len(surface) > 0 {
		children = append(children, vspace(4), layout.Rigid(hline(theme.BorderLight)), section("This week by surface"))
		for _, r := range surface {
			children = append(children, row(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Name).Layout, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d%%", int(r.Percent))).Layout))
		}
	}
	accID := acc.ID
	if terminal {
		accID = core.TerminalAccountID(core.AgentClaude)
	}
	if weekly, ok := us.TightestWeekly(); ok && acc.Agent != core.AgentCodex {
		if shares := u.state.Usage.SharesOf(accID, weekly); len(shares) > 0 {
			children = append(children, vspace(4), layout.Rigid(hline(theme.BorderLight)), section("This week by agent · estimated from status-line cost"))
			for i, sh := range shares {
				if i >= 6 {
					break
				}
				name, where := sh.Title, u.usageWhere(sh)
				c := theme.Text
				if sh.AgentID == "" {
					name, where, c = "other (chats, outside the app)", "", theme.TextDim
				}
				children = append(children, row(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, name).Layout),
						hspace(8),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where).Layout),
					)
				}, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("~%d%%", int(sh.Percent+0.5))).Layout))
			}
		}
	}
	children = append(children, vspace(6))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) usageWhere(sh core.UsageShare) string {
	sp, _ := u.state.Space(sh.SpaceID)
	for _, wt := range sp.Worktrees {
		if wt.ID == sh.WorktreeID {
			return sp.Name + "/" + wt.Branch
		}
	}
	return sp.Name
}

const usageShareAmber = 25.0

func (u *UI) shareLabel(id string, pct float64) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if pct < core.UsageShareNotable {
			return layout.Dimensions{}
		}
		c := theme.TextDim
		if pct >= usageShareAmber {
			c = theme.StatusColor(core.Working)
		}
		return u.area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(badgeGlyph)
					u.strokes.glyph(gtx, strokeTrend, px, badgeStrokeWidth(px), c)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(layout.Spacer{Width: 3}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, c, sharePercent(pct)).Layout),
			)
		})(gtx)
	}
}

func sharePercent(pct float64) string { return fmt.Sprintf("%d%%", int(pct+0.5)) }

func (u *UI) agentShareBox(gtx layout.Context, ag core.Agent) layout.Dimensions {
	how := "used by this agent, estimated from its cost"
	if ag.Cost > 0 {
		how += fmt.Sprintf(" ($%.2f)", ag.Cost)
	}
	return u.shareBox(gtx, core.UsageByAgent, ag.ID, how)
}

func (u *UI) spaceShare(gtx layout.Context, sp core.Space, share float64) layout.Dimensions {
	id := "usage:space-share:" + sp.Name
	t := u.tip(id)
	dims := u.hoverArea(gtx, t, u.shareLabel(id, share))
	if t.showing(gtx.Now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:"+id, dims.Size, tipAbove, 380, func(gtx layout.Context) layout.Dimensions {
			return u.shareBox(gtx, core.UsageBySpace, sp.ID, "used by the agents in "+sp.Name+", estimated from their cost")
		})
	}
	return dims
}

func (u *UI) shareBox(gtx layout.Context, by core.UsageBy, id core.ID, how string) layout.Dimensions {
	sh := u.state.WeeklyShare(by, id, u.now)
	limit := "all-models"
	if sh.Limit.Scope != "" {
		limit = sh.Limit.Scope
	}
	head := sharePercent(sh.Percent) + " of this week's " + limit + " limit"
	lines := []string{how, fmt.Sprintf("%s limit: %d%% used in all · resets %s", limit, int(sh.Limit.Percent+0.5), core.FormatReset(sh.Limit.ResetsAt, u.now))}
	for _, other := range u.state.WeeklyShares(by, id, u.now) {
		if other.AccountID == sh.AccountID && other.Limit.Key() == sh.Limit.Key() {
			continue
		}
		name := "all-models"
		if other.Limit.Scope != "" {
			name = other.Limit.Scope
		}
		line := "also " + sharePercent(other.Percent) + " of the " + name + " limit"
		if other.AccountID != sh.AccountID {
			if a, ok := u.state.Account(other.AccountID); ok {
				line += " on " + a.Name
			}
		}
		lines = append(lines, line)
	}
	return u.badgeTip(gtx, head, lines, false)
}

func (u *UI) shareLine(by core.UsageBy, id core.ID) string {
	shares := u.state.WeeklyShares(by, id, u.now)
	several := false
	for _, sh := range shares {
		several = several || sh.AccountID != shares[0].AccountID
	}
	var parts []string
	for _, sh := range shares {
		name := "all models"
		if sh.Limit.Scope != "" {
			name = sh.Limit.Scope
		}
		part := fmt.Sprintf("~%d%% of %s", int(sh.Percent+0.5), name)
		if several {
			if a, ok := u.state.Account(sh.AccountID); ok {
				part += " on " + a.Name
			}
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "nothing attributed yet"
	}
	return "This week: " + strings.Join(parts, " · ")
}

func (u *UI) agentTooltip(gtx layout.Context, ag core.Agent, title, where string) layout.Dimensions {
	lines := []struct {
		text string
		c    color.NRGBA
	}{
		{title, theme.Text},
	}
	if where != "" {
		lines = append(lines, struct {
			text string
			c    color.NRGBA
		}{where, theme.TextDim})
	}
	lines = append(lines, struct {
		text string
		c    color.NRGBA
	}{u.shareLine(core.UsageByAgent, ag.ID), theme.TextDim})
	if ag.CostKnown || ag.Cost > 0 {
		cost := fmt.Sprintf("Session cost $%.2f at list price", ag.Cost)
		if ag.APIDuration > 0 {
			cost += " · " + core.FormatDuration(ag.APIDuration) + " of API time"
		}
		lines = append(lines, struct {
			text string
			c    color.NRGBA
		}{cost, theme.TextDim})
	}
	lines = append(lines, struct {
		text string
		c    color.NRGBA
	}{"estimated: the account total is split by each agent's cost", theme.TextDim})
	return u.tooltipLines(gtx, lines)
}

func (u *UI) worktreeTooltip(gtx layout.Context, sp core.Space, wt core.Worktree) layout.Dimensions {
	type line = struct {
		text string
		c    color.NRGBA
	}
	lines := []line{
		{sp.Name + " / " + wt.DisplayName(), theme.Text},
		{u.shareLine(core.UsageByWorktree, wt.ID), theme.TextDim},
	}
	closed, closedShare := 0, 0.0
	top := u.state.WeeklyShare(core.UsageByWorktree, wt.ID, u.now)
	for _, sh := range u.state.Usage.SharesOf(top.AccountID, top.Limit) {
		if sh.WorktreeID != wt.ID {
			continue
		}
		if _, ok := u.state.Agent(sh.AgentID); !ok {
			closed++
			closedShare += sh.Percent
			continue
		}
		lines = append(lines, line{fmt.Sprintf("%s  ~%d%%", sh.Title, int(sh.Percent+0.5)), theme.TextDim})
	}
	if closed > 0 {
		noun := "closed session"
		if closed > 1 {
			noun += "s"
		}
		lines = append(lines, line{fmt.Sprintf("%d %s  ~%d%%", closed, noun, int(closedShare+0.5)), theme.TextDim})
	}
	lines = append(lines, line{"estimated: the account total is split by each agent's cost", theme.TextDim})
	return u.tooltipLines(gtx, lines)
}

func (u *UI) tooltipLines(gtx layout.Context, lines []struct {
	text string
	c    color.NRGBA
}) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(lines)*2)
	for i, l := range lines {
		if i > 0 {
			children = append(children, vspace(3))
		}
		children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, l.c, l.text).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) usageProviderName() string {
	if u.usageKind() == core.AgentCodex {
		return "Codex"
	}
	return "Claude"
}
