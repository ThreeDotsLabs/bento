package usage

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	usageBarWidth   unit.Dp = 40
	usageBarHeight  unit.Dp = 6
	usagePopupWidth unit.Dp = 580
	UsageNarrow     unit.Dp = 900
)

type UsageView struct {
	clicks []widget.Clickable
	tip    kit.Tooltip
}

func UsageColour(level core.UsageLevel) color.NRGBA {
	switch level {
	case core.UsageLevelWarn:
		return theme.StatusColor(core.Working)
	case core.UsageLevelAlert, core.UsageLevelReached:
		return theme.Danger
	}
	return theme.TextDim
}

func (u *Usage) LayoutUsageView(v *UsageView, gtx layout.Context, narrow bool) layout.Dimensions {
	prefs := u.State().Settings.UsagePrefs()
	if !prefs.Show || u.usageKind() == "" {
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
			u.OpenUsagePopup()
		}
	}
	terminal := acc.ID == core.TerminalAccountID(core.AgentClaude)
	dims := u.HoverArea(gtx, &v.tip, func(gtx layout.Context) layout.Dimensions {
		if us.Snapshot.At.IsZero() {
			text := u.usageProviderName() + " usage —"
			if named {
				text = acc.Name + " · " + u.State().AccountSummary(acc.ID, now)
			}
			return u.QuietControl(gtx, &v.clicks[0], "usage:none", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
		}
		children := make([]layout.FlexChild, 0, len(limits)*2+3)
		if named {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, &v.clicks[len(limits)], "usage:account", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, acc.Name).Layout)
			}), kit.Hspace(10))
		}
		for i, lim := range limits {
			if i > 0 {
				children = append(children, kit.Hspace(12))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, &v.clicks[i], "usage:"+lim.Key(), func(gtx layout.Context) layout.Dimensions {
					return u.usageSegment(gtx, lim, prefs.Level(lim.Percent), narrow, now)
				})
			}))
		}
		if us.Stale(now) || us.Error != "" && terminal {
			age := "· " + core.FormatAge(us.Snapshot.At, now)
			children = append(children, kit.Hspace(8), layout.Rigid(kit.Labelled("usage:stale", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, age).Layout)))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
	if v.tip.Showing(now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:usage", dims.Size, kit.TipAbove, 320, func(gtx layout.Context) layout.Dimensions {
			return u.usageTooltip(gtx, us, prefs)
		})
	}
	return dims
}

func (u *Usage) usageSegment(gtx layout.Context, lim core.UsageLimit, level core.UsageLevel, narrow bool, now time.Time) layout.Dimensions {
	if level == core.UsageLevelReached {
		return u.Pill(gtx, theme.Danger, theme.TextOnAccent, lim.Label()+" limit · resets "+core.FormatReset(lim.ResetsAt, now))
	}
	c := UsageColour(level)
	children := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, lim.Label()).Layout),
	}
	if !narrow {
		children = append(children, kit.Hspace(5), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return UsageBar(gtx, usageBarWidth, lim.Percent, c)
		}))
	}
	children = append(children, kit.Hspace(5), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, fmt.Sprintf("%d%%", int(lim.Percent))).Layout))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func UsageBar(gtx layout.Context, width unit.Dp, percent float64, fill color.NRGBA) layout.Dimensions {
	size := image.Pt(gtx.Dp(width), gtx.Dp(usageBarHeight))
	r := gtx.Dp(usageBarHeight) / 2
	kit.FillRoundRect(gtx, size, theme.BorderLight, r)
	if w := UsageFillWidth(size.X, size.Y, percent); w > 0 {
		kit.FillRoundRect(gtx, image.Pt(w, size.Y), fill, r)
	}
	return layout.Dimensions{Size: size}
}

func UsageFillWidth(track, height int, percent float64) int {
	if percent <= 0 {
		return 0
	}
	w := int(float64(track) * min(percent, 100) / 100)
	return min(max(w, height), track)
}

func (u *Usage) usageTooltip(gtx layout.Context, us core.Usage, prefs core.UsagePrefs) layout.Dimensions {
	now := gtx.Now
	var children []layout.FlexChild
	if us.Snapshot.At.IsZero() {
		text := u.usageProviderName() + " usage has not been read yet."
		if us.Error != "" {
			text = us.Error
		}
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout(gtx)
	}
	for i, lim := range us.Snapshot.Limits {
		if i > 0 {
			children = append(children, kit.Vspace(3))
		}
		c := UsageColour(prefs.Level(lim.Percent))
		if prefs.Level(lim.Percent) == core.UsageLevelNormal {
			c = theme.TextDim
		}
		text := fmt.Sprintf("%d%% · resets %s", int(lim.Percent), core.FormatReset(lim.ResetsAt, now))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(120)
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, lim.Name()).Layout(gtx)
				}),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, text).Layout),
			)
		}))
	}
	foot := []string{}
	if us.Snapshot.Plan != "" {
		foot = append(foot, us.Snapshot.Plan)
	}
	foot = append(foot, "as of "+core.FormatAge(us.Snapshot.At, now), "click for details")
	children = append(children, kit.Vspace(4), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(foot, " · ")).Layout))
	if us.Error != "" {
		children = append(children, kit.Vspace(2), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, us.Error).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *Usage) OpenUsagePopup() {
	if _, _, named := u.usageInView(); named {
		u.SetPopupList(uiview.PopupList{Kind: uiview.PopupUsage, Entries: u.usageAccountEntries(), Selected: -1})
		return
	}
	var entries []uiview.SwitcherEntry
	entries = append(entries, usageTabEntries...)
	entries = append(entries,
		uiview.SwitcherEntry{Id: "refresh", Label: "Refresh", Detail: "fetch now"},
		uiview.SwitcherEntry{Id: "alerts", Label: "Alerts and Budgets…", Detail: "Settings › Usage"},
	)
	u.SetPopupList(uiview.PopupList{Kind: uiview.PopupUsage, Entries: entries})
}

func (u *Usage) LayoutUsagePopup(gtx layout.Context) {
	p := u.PopupList()
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	n := len(p.Entries)
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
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
			u.Escape()
			return
		case key.NameDownArrow:
			p.Selected = (p.Selected + 1) % n
		case key.NameUpArrow:
			p.Selected = (max(p.Selected, 0) - 1 + n) % n
		case key.NameReturn:
			u.activateUsagePopup()
			if u.PopupList().Kind != uiview.PopupUsage {
				return
			}
		}
	}
	for i := range p.Entries {
		for len(p.Clicks) <= i {
			p.Clicks = append(p.Clicks, widget.Clickable{})
		}
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			u.activateUsagePopup()
			if u.PopupList().Kind != uiview.PopupUsage {
				return
			}
			break
		}
	}
	acc, us, named := u.usageInView()
	prefs := u.State().Settings.UsagePrefs()
	inset := layout.Inset{Bottom: theme.StatusBarHeight + 6, Right: 120}
	if named {
		u.syncUsageEntries()
		u.OverlayAt(gtx, layout.SE, inset, int(usagePopupWidth), "popup:usage", func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &p.Tag)
			return u.usageAccountsBody(gtx)
		})
		return
	}
	u.OverlayAt(gtx, layout.SE, inset, int(usagePopupWidth), "popup:usage", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.usagePopupBody(gtx, acc, us, prefs, named)
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.PopupColumn(gtx, "usage:", "", idx)
			}),
		)
	})
}

func (u *Usage) activateUsagePopup() {
	p := u.PopupList()
	id := ""
	if p.Selected >= 0 && p.Selected < len(p.Entries) {
		id = p.Entries[p.Selected].Id
	}
	if acc, ok := strings.CutPrefix(id, "acc:"); ok {
		u.pickAccount(core.ID(acc))
		return
	}
	u.ClosePopup()
	switch id {
	case "open-usage":
		u.PushCmd(core.OpenUsageTab{})
		return
	case "budget-while":
		u.OpenWhileSheet()
		return
	case "move":
		if _, cmd, ok := u.strayMove(); ok {
			u.PushCmd(cmd)
		}
		return
	case "accounts":
		u.OpenSettingsAt(uiview.PageAccounts)
		return
	case "refresh":
		u.PushCmd(core.RefreshUsage{})
	case "alerts":
		u.OpenSettingsOn(uiview.PageUsage, "alerts")
	}
	u.SetFocusArea(uiview.AreaPane)
}

func (u *Usage) usagePopupBody(gtx layout.Context, acc core.Account, us core.Usage, prefs core.UsagePrefs, named bool) layout.Dimensions {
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
				u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout)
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
		kit.Vspace(6),
		row(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, head).Layout, u.Area("usage:age", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, age).Layout)),
		kit.Vspace(4),
	}
	if us.Error != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Bottom: 4}.Layout(gtx, u.Area("usage:error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, us.Error).Layout))
		}))
	}
	if us.Snapshot.At.IsZero() && us.Error == "" {
		text := "Reading Claude Code's login from the Keychain… macOS may ask once."
		if acc.Agent == core.AgentCodex && acc.Kind == core.AccountPlan {
			text = "Reading Codex usage…"
		} else if !terminal {
			text = u.State().AccountSummary(acc.ID, now) + ": its agents' status line reports its limits, or what they spent."
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
			l.MaxLines = 0
			return layout.Inset{Left: 12, Right: 12, Bottom: 6}.Layout(gtx, u.Area("usage:account-note", l.Layout))
		}))
	}
	for _, lim := range us.Snapshot.Limits {
		lim := lim
		level := prefs.Level(lim.Percent)
		c := UsageColour(level)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(140)
						return u.Label(theme.FontUI, theme.TextSize, theme.Text, lim.Name()).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return UsageBar(gtx, 140, lim.Percent, c) }),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(40)
						return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, c, fmt.Sprintf("%d%%", int(lim.Percent))).Layout)
					}),
					kit.Hspace(10),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resets "+core.FormatReset(lim.ResetsAt, now)).Layout),
				)
			})
		}))
	}
	todayOf := acc.ID
	if terminal {
		todayOf = core.TerminalAccountID(core.AgentClaude)
	}
	children = append(children, u.forecastLine(todayOf, us.Snapshot.Limits, now, layout.Inset{Left: 12, Right: 12, Top: 3, Bottom: 2}))
	if today := u.State().AccountMeter(todayOf).Today.On(now).Words(); today != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.Area("usage:today", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, today).Layout))
		}))
	}
	if tokens := u.State().AccountMeter(todayOf).TokenWords(); tokens != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.Area("usage:tokens", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, tokens).Layout))
		}))
	}
	if detail := u.State().AccountMeter(todayOf).Today.On(now).TokenDetails(); detail != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.Area("usage:token-details", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout))
		}))
	}
	if credits := u.State().AccountMeter(todayOf).Credits; credits != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 2}.Layout(gtx, u.Area("usage:credits", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, credits.Words()).Layout))
		}))
	}
	var surface []core.UsageRow
	for _, r := range us.Snapshot.Breakdown {
		if r.Percent > 0 {
			surface = append(surface, r)
		}
	}
	if len(surface) > 0 {
		children = append(children, kit.Vspace(4), layout.Rigid(kit.Hline(theme.BorderLight)), section("This week by surface"))
		for _, r := range surface {
			children = append(children, row(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Name).Layout, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d%%", int(r.Percent))).Layout))
		}
	}
	accID := acc.ID
	if terminal {
		accID = core.TerminalAccountID(core.AgentClaude)
	}
	if weekly, ok := us.TightestWeekly(); ok {
		var agents []core.UsageShare
		for _, sh := range u.State().Usage.SharesOf(accID, weekly) {
			if sh.AgentID != "" && len(agents) < 6 {
				agents = append(agents, sh)
			}
		}
		from := u.popupFrom(accID, weekly, now)
		if len(agents) > 0 || len(from) > 0 {
			children = append(children, kit.Vspace(4), layout.Rigid(kit.Hline(theme.BorderLight)), section("This week by agent · "+sharesSplit))
		}
		line := func(name, where string, c color.NRGBA, indent unit.Dp, pct float64) layout.FlexChild {
			return row(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, name).Layout),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
					)
				})
			}, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sharePercentAbout(pct)).Layout)
		}
		for _, sh := range agents {
			children = append(children, line(sh.Title, u.usageWhere(sh), theme.Text, 0, sh.Percent))
		}
		for _, r := range from {
			c, indent := theme.Text, unit.Dp(0)
			switch r.Kind {
			case fromLegacy:
				c = theme.TextDim
			case fromSource:
				indent = popupSourceIndent
			}
			children = append(children, line(r.Label, r.Sub, c, indent, r.Part))
		}
	}
	children = append(children, kit.Vspace(6))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const popupSourceIndent unit.Dp = 12

func sharePercentAbout(pct float64) string { return fmt.Sprintf("~%d%%", int(pct+0.5)) }

func (u *Usage) popupFrom(account core.ID, week core.UsageLimit, now time.Time) []fromRow {
	s := u.State()
	c := &u.split
	if c.rev != s.UsageTabRev || c.account != account || c.limit != week.Key() || !c.end.Equal(week.ResetsAt) {
		end := week.ResetsAt
		*c = popupSplit{rev: s.UsageTabRev, account: account, limit: week.Key(), end: end,
			split: core.SplitUsageWeek(s.UsageHours(account, end.Add(-usageWeekLength), end), week.Key(), end)}
	}
	acc, ok := s.Account(account)
	if !ok {
		acc = core.Account{ID: account}
	}
	var out []fromRow
	for _, r := range fromRows(s.UsageFrom(account, week, c.split, now), fromWordsOf(s, acc, now)) {
		if sharePercentAbout(r.Part) != "~0%" {
			out = append(out, r)
		}
	}
	return out
}

func (u *Usage) usageWhere(sh core.UsageShare) string {
	sp, _ := u.State().Space(sh.SpaceID)
	for _, wt := range sp.Worktrees {
		if wt.ID == sh.WorktreeID {
			return sp.Name + "/" + wt.Branch
		}
	}
	return sp.Name
}

const usageShareAmber = 25.0

func (u *Usage) ShareLabel(id string, pct float64) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if pct < core.UsageShareNotable {
			return layout.Dimensions{}
		}
		c := theme.TextDim
		if pct >= usageShareAmber {
			c = theme.StatusColor(core.Working)
		}
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(kit.BadgeGlyph)
					u.Strokes.Glyph(gtx, kit.StrokeTrend, px, kit.BadgeStrokeWidth(px), c)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(layout.Spacer{Width: 3}.Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, c, sharePercent(pct)).Layout),
			)
		})(gtx)
	}
}

func sharePercent(pct float64) string { return fmt.Sprintf("%d%%", int(pct+0.5)) }

const sharesSplit = "the account's reading, split by the tokens bento counted"

const sharesSplitLine = "bento's count: the account's reading, split by tokens"

func (u *Usage) AgentShareBox(gtx layout.Context, ag core.Agent) layout.Dimensions {
	return u.shareBox(gtx, core.UsageByAgent, ag.ID, "used by this agent, by bento's count")
}

func (u *Usage) SpaceShare(gtx layout.Context, sp core.Space, share float64) layout.Dimensions {
	id := "usage:space-share:" + sp.Name
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, u.ShareLabel(id, share))
	if t.Showing(gtx.Now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipAbove, 380, func(gtx layout.Context) layout.Dimensions {
			return u.shareBox(gtx, core.UsageBySpace, sp.ID, "used by the agents in "+sp.Name+", by bento's count")
		})
	}
	return dims
}

func (u *Usage) shareBox(gtx layout.Context, by core.UsageBy, id core.ID, how string) layout.Dimensions {
	sh := u.State().WeeklyShare(by, id, u.Now())
	limit := "all-models"
	if sh.Limit.Scope != "" {
		limit = sh.Limit.Scope
	}
	head := sharePercent(sh.Percent) + " of this week's " + limit + " limit"
	lines := []string{how, sharesSplit, fmt.Sprintf("%s limit: %d%% used in all · resets %s", limit, int(sh.Limit.Percent+0.5), core.FormatReset(sh.Limit.ResetsAt, u.Now()))}
	for _, other := range u.State().WeeklyShares(by, id, u.Now()) {
		if other.AccountID == sh.AccountID && other.Limit.Key() == sh.Limit.Key() {
			continue
		}
		name := "all-models"
		if other.Limit.Scope != "" {
			name = other.Limit.Scope
		}
		line := "also " + sharePercent(other.Percent) + " of the " + name + " limit"
		if other.AccountID != sh.AccountID {
			if a, ok := u.State().Account(other.AccountID); ok {
				line += " on " + a.Name
			}
		}
		lines = append(lines, line)
	}
	if by == core.UsageByAgent {
		switch n := u.State().AgentUncounted(id); {
		case n == 1:
			lines = append(lines, "1 answer bento couldn't read this week: not counted")
		case n > 1:
			lines = append(lines, fmt.Sprintf("%d answers bento couldn't read this week: not counted", n))
		}
	}
	return u.BadgeTip(gtx, head, lines, false)
}

func (u *Usage) shareLine(by core.UsageBy, id core.ID) string {
	shares := u.State().WeeklyShares(by, id, u.Now())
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
			if a, ok := u.State().Account(sh.AccountID); ok {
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

func (u *Usage) AgentTooltip(gtx layout.Context, ag core.Agent, title, where string) layout.Dimensions {
	lines := []kit.TipLine{
		{Text: title, C: theme.Text},
	}
	if where != "" {
		lines = append(lines, kit.TipLine{Text: where, C: theme.TextDim})
	}
	lines = append(lines, kit.TipLine{Text: u.shareLine(core.UsageByAgent, ag.ID), C: theme.TextDim})
	if ag.CostKnown || ag.Cost > 0 {
		cost := fmt.Sprintf("Session cost $%.2f at list price", ag.Cost)
		if ag.APIDuration > 0 {
			cost += " · " + core.FormatDuration(ag.APIDuration) + " of API time"
		}
		lines = append(lines, kit.TipLine{Text: cost, C: theme.TextDim})
	}
	lines = append(lines, kit.TipLine{Text: sharesSplitLine, C: theme.TextDim})
	return u.TooltipLines(gtx, lines)
}

func (u *Usage) WorktreeTooltip(gtx layout.Context, sp core.Space, wt core.Worktree) layout.Dimensions {
	type line = kit.TipLine
	lines := []line{
		{Text: sp.Name + " / " + wt.DisplayName(), C: theme.Text},
		{Text: u.shareLine(core.UsageByWorktree, wt.ID), C: theme.TextDim},
	}
	closed, closedShare := 0, 0.0
	top := u.State().WeeklyShare(core.UsageByWorktree, wt.ID, u.Now())
	for _, sh := range u.State().Usage.SharesOf(top.AccountID, top.Limit) {
		if sh.WorktreeID != wt.ID {
			continue
		}
		if _, ok := u.State().Agent(sh.AgentID); !ok {
			closed++
			closedShare += sh.Percent
			continue
		}
		lines = append(lines, line{Text: fmt.Sprintf("%s  ~%d%%", sh.Title, int(sh.Percent+0.5)), C: theme.TextDim})
	}
	if closed > 0 {
		noun := "closed session"
		if closed > 1 {
			noun += "s"
		}
		lines = append(lines, line{Text: fmt.Sprintf("%d %s  ~%d%%", closed, noun, int(closedShare+0.5)), C: theme.TextDim})
	}
	lines = append(lines, line{Text: sharesSplitLine, C: theme.TextDim})
	return u.TooltipLines(gtx, lines)
}

func (u *Usage) usageProviderName() string {
	switch k := u.usageKind(); k {
	case core.AgentCodex:
		return "Codex"
	case core.AgentClaude:
		return "Claude"
	default:
		return u.State().AgentTypeName(k)
	}
}

var usageTabEntries = []uiview.SwitcherEntry{
	{Id: "open-usage", Label: "Open Usage", Detail: "the week, who used it, budgets"},
	{Id: "budget-while", Label: "Budget for a While…", Detail: "for all agents together, until a time"},
}

func (u *Usage) forecastLine(account core.ID, limits []core.UsageLimit, now time.Time, inset layout.Inset) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		week, ok := core.TightestWeek(limits)
		if !ok {
			return layout.Dimensions{}
		}
		words, in := forecastOf(u.State(), account, week, core.UsageSplit{}, now)
		return inset.Layout(gtx, u.Area("usage-forecast:"+string(account), u.Label(theme.FontUI, theme.TextSizeSmall, inkOf(in), upperFirst(words)).Layout))
	})
}
