package usage

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type tabView struct {
	rng    TabRange
	picked core.ID
	weeks  map[core.ID]string
	folded map[string]bool
	folds  int

	model tabModel
	built bool

	list     widget.List
	ranges   [3]widget.Clickable
	weekBtns []widget.Clickable
	tiles    []widget.Clickable
	refresh  widget.Clickable
	while    widget.Clickable
	alerts   widget.Clickable
	copyPath widget.Clickable
	rows     []widget.Clickable
	menus    []menus.Menu
	chart    chartState
}

const tabNarrow unit.Dp = 760

type tabElem int

const (
	elemBar tabElem = iota
	elemTiles
	elemMissing
	elemAccount
	elemWindows
	elemChartHead
	elemChart
	elemLegend
	elemTreeHead
	elemEmpty
	elemRow
)

func (t *Tab) Model(now time.Time) *tabModel {
	v := &t.view
	key := modelKey{rev: t.State().UsageTabRev, picked: v.picked, week: v.weeks[v.picked], rng: v.rng, hour: now.Truncate(time.Hour), folds: v.folds}
	if !v.built || v.model.key != key {
		v.model = buildTabModel(t.State(), key, v.folded, now)
		v.built = true
	}
	return &v.model
}

func (t *Tab) LayoutTab(gtx layout.Context) layout.Dimensions {
	v := &t.view
	now := gtx.Now
	m := t.Model(now)
	t.tabClicks(gtx, m)
	m = t.Model(now)
	v.list.Axis = layout.Vertical
	n := int(elemRow) + len(m.Tree)
	kit.Fill(gtx, theme.Bg)
	return layout.Inset{Left: 20, Right: 20, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.MaterialList(gtx, &v.list, n, func(gtx layout.Context, i int) layout.Dimensions {
			return t.tabElem(gtx, m, i, now)
		})
	})
}

func (t *Tab) tabClicks(gtx layout.Context, m *tabModel) {
	v := &t.view
	for i := range v.ranges {
		if v.ranges[i].Clicked(gtx) && !m.NoWeek && (i == int(RangeThisWeek) || m.PastFrom.IsZero()) {
			v.rng = TabRange(i)
		}
	}
	for i := range v.tiles {
		if i < len(m.Accounts) && v.tiles[i].Clicked(gtx) {
			v.picked = m.Accounts[i].ID
		}
	}
	for i := range v.weekBtns {
		if i < len(m.Weeks) && m.Picked >= 0 && v.weekBtns[i].Clicked(gtx) {
			v.picked = m.Accounts[m.Picked].ID
			if v.weeks == nil {
				v.weeks = map[core.ID]string{}
			}
			v.weeks[v.picked] = m.Weeks[i].Key
		}
	}
	if v.refresh.Clicked(gtx) {
		t.PushCmd(core.RefreshUsage{})
	}
	if v.while.Clicked(gtx) {
		t.OpenWhileSheet()
	}
	if v.alerts.Clicked(gtx) {
		t.OpenSettingsOn(uiview.PageUsage, "")
	}
	if v.copyPath.Clicked(gtx) {
		t.CopyText(gtx, m.Missing.Path)
	}
	for i := range v.rows {
		if i >= len(m.Tree) || !v.rows[i].Clicked(gtx) {
			continue
		}
		r := m.Tree[i]
		switch {
		case r.Foldable:
			if v.folded == nil {
				v.folded = map[string]bool{}
			}
			v.folded[r.Fold] = !r.Folded
			v.folds++
		case r.Kind == rowAgent && r.AgentID != "":
			t.PushCmd(core.FocusAgent{ID: r.AgentID})
		}
	}
}

func (t *Tab) tabElem(gtx layout.Context, m *tabModel, i int, now time.Time) layout.Dimensions {
	if i >= int(elemRow) {
		return t.treeRow(gtx, m, i-int(elemRow))
	}
	picked := m.Picked >= 0 && !m.Accounts[m.Picked].PerToken
	switch tabElem(i) {
	case elemBar:
		return t.tabBar(gtx, m, now)
	case elemTiles:
		return layout.Inset{Top: 12, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.tiles(gtx, m) })
	case elemMissing:
		if !m.MissingOK {
			return layout.Dimensions{}
		}
		return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.missingBar(gtx, m, now) })
	case elemAccount:
		if !picked {
			return t.perTokenNote(gtx, m)
		}
		a := m.Accounts[m.Picked]
		sub := a.Plan
		if m.Ran > 0 {
			sub += " · " + kit.Plural(m.Ran, "agent", "agents") + " ran on it " + rangeWords(m.key.rng)
		}
		return t.section(gtx, "usage:account-head", a.Name, sub)
	case elemWindows:
		if !picked {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 6, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.windows(gtx, m) })
	case elemChartHead:
		if !picked {
			return layout.Dimensions{}
		}
		head, sub := rangeNames[m.key.rng], "part of the "+m.WeekWords+" used so far, by space, and where it is heading"
		if m.key.rng != RangeThisWeek {
			sub = "part of the " + m.WeekWords + " used, by space"
		}
		return t.chartHead(gtx, m, head, sub)
	case elemChart:
		if !picked {
			return layout.Dimensions{}
		}
		if noChart(m) {
			return t.noRecordBox(gtx)
		}
		return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.chart(gtx, m) })
	case elemLegend:
		if !picked || noChart(m) {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 6, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.legend(gtx, m) })
	case elemTreeHead:
		if !picked {
			return layout.Dimensions{}
		}
		return t.treeHead(gtx, m)
	case elemEmpty:
		if !picked || len(m.Tree) > 0 {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, t.Area("usage:tree-empty", t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No agent ran on it "+rangeWords(m.key.rng)+".").Layout))
	}
	return layout.Dimensions{}
}

func noChart(m *tabModel) bool {
	c := &m.Chart
	return m.MissingOK && (len(c.Weeks) == 0 || len(c.Weeks[len(c.Weeks)-1].Points) == 0 || !c.RecordFrom.IsZero())
}

func rangeWords(r TabRange) string {
	switch r {
	case RangeLastWeek:
		return "last week"
	case RangeFourWeeks:
		return "in 4 weeks"
	}
	return "this week"
}

func inkOf(i ink) color.NRGBA {
	switch i {
	case inkDim:
		return theme.TextDim
	case inkFaint:
		return theme.TextFaint
	case inkAmber:
		return theme.StatusColor(core.Working)
	case inkRed:
		return theme.Danger
	}
	return theme.Text
}

func (t *Tab) section(gtx layout.Context, id, head, sub string) layout.Dimensions {
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(t.Area(id, t.Label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout)),
			kit.Hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
		)
	})
}

func (t *Tab) tabBar(gtx layout.Context, m *tabModel, now time.Time) layout.Dimensions {
	asOf, stale := "", false
	if m.Picked >= 0 {
		if at := m.Accounts[m.Picked].At; !at.IsZero() {
			stale = now.Sub(at) > core.UsageStaleAfter
			asOf = "as of " + core.FormatAge(at, now)
			if stale {
				asOf = "as of " + core.UsageClock(at, now) + " · " + core.FormatAge(at, now)
			}
		}
	}
	note := ""
	if !m.PastFrom.IsZero() {
		note = "Last week and 4 weeks: from " + m.PastFrom.In(now.Location()).Format("Mon 2 Jan")
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(tabNarrow)
	noteW := func(gtx layout.Context) layout.Dimensions {
		if note == "" {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}
		l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
		l.MaxLines = 1
		return layout.Inset{Right: 16}.Layout(gtx, t.Area("usage:range-note", l.Layout))
	}
	right := t.barButtons(asOf, stale, m.NoWeek)
	if narrow {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.rangeControl(gtx, m) }),
					kit.Hspace(12),
					layout.Flexed(1, noteW),
				)
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, right...)
			}),
		)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.rangeControl(gtx, m) }),
		kit.Hspace(12),
		layout.Flexed(1, noteW),
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(children, right...)...)
}

const noWeekWhy = "Your accounts are billed per token: " + core.BudgetWhyPerToken + "."

func (t *Tab) barButtons(asOf string, stale, noWeek bool) []layout.FlexChild {
	v := &t.view
	return []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if asOf == "" {
				return layout.Dimensions{}
			}
			font, c := theme.FontUI, theme.TextDim
			id := "usage:as-of"
			if stale {
				font, c, id = theme.FontUIMedium, theme.StatusColor(core.Working), "usage:as-of:stale"
			}
			return layout.Inset{Right: 10}.Layout(gtx, t.Area(id, t.Label(font, theme.TextSizeSmall, c, asOf).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.ButtonWith(gtx, &v.refresh, "btn:usage-refresh", kit.ButtonPlain, kit.ButtonSmall, t.ButtonLabel(kit.ButtonSmall, "Refresh"))
		}),
		kit.Hspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if noWeek {
				return t.offButton(gtx, "btn:usage-budget-while", "Budget for a While…", noWeekWhy)
			}
			return t.ButtonWith(gtx, &v.while, "btn:usage-budget-while", kit.ButtonPlain, kit.ButtonSmall, t.ButtonLabel(kit.ButtonSmall, "Budget for a While…"))
		}),
		kit.Hspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.ButtonWith(gtx, &v.alerts, "btn:usage-alerts", kit.ButtonPlain, kit.ButtonSmall, t.ButtonLabel(kit.ButtonSmall, "Alerts and Budgets…"))
		}),
	}
}

func (t *Tab) offButton(gtx layout.Context, id, label, why string) layout.Dimensions {
	return t.Tipped(gtx, "tooltip:"+id, why, t.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			t.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, kit.ButtonRadius(gtx), 1, theme.Border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return kit.ButtonInset(kit.ButtonSmall).Layout(gtx, t.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonSmall), theme.TextFaint, label).Layout)
		})
	}))
}

func (t *Tab) chartHead(gtx layout.Context, m *tabModel, head, sub string) layout.Dimensions {
	if len(m.Weeks) < 2 {
		return t.section(gtx, "usage:chart-head", head, sub)
	}
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(t.Area("usage:chart-head", t.Label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout)),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.weekControl(gtx, m) }),
			kit.Hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
		)
	})
}

func (t *Tab) weekControl(gtx layout.Context, m *tabModel) layout.Dimensions {
	v := &t.view
	for len(v.weekBtns) < len(m.Weeks) {
		v.weekBtns = append(v.weekBtns, widget.Clickable{})
	}
	children := make([]layout.FlexChild, len(m.Weeks))
	for i, w := range m.Weeks {
		on := w.Key == m.Week.Key()
		id := "usage:week:" + strings.ReplaceAll(strings.ToLower(w.Name), " ", "-")
		if on {
			id += ":on"
		}
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.weekBtns[i].Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				return t.segment(gtx, w.Name, on, false, v.weekBtns[i].Hovered())
			}))
		})
	}
	return t.segments(gtx, children)
}

func (t *Tab) segment(gtx layout.Context, name string, on, off, hovered bool) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		switch {
		case on:
			kit.FillRoundRect(gtx, size, theme.Bg, gtx.Dp(4))
			t.Strokes.Rrect(gtx, image.Rectangle{Max: size}, gtx.Dp(4), 1, theme.BorderLight)
		case !off && hovered:
			kit.FillRoundRect(gtx, size, theme.Hover, gtx.Dp(4))
		}
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		c := theme.TextDim
		switch {
		case off:
			c = theme.TextFaint
		case on:
			c = theme.Text
		}
		return layout.Inset{Left: 10, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, t.Label(theme.FontUI, theme.TextSizeSmall, c, name).Layout)
	})
}

func (t *Tab) segments(gtx layout.Context, children []layout.FlexChild) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		kit.FillRoundRect(gtx, size, theme.SurfaceRaised, gtx.Dp(6))
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})
	})
}

func (t *Tab) rangeControl(gtx layout.Context, m *tabModel) layout.Dimensions {
	v := &t.view
	children := make([]layout.FlexChild, len(rangeNames))
	for i, name := range rangeNames {
		off := m.NoWeek || i != int(RangeThisWeek) && !m.PastFrom.IsZero()
		on := TabRange(i) == m.key.rng && !m.NoWeek
		id := "usage:range:" + strings.ReplaceAll(strings.ToLower(name), " ", "-")
		if off {
			id += ":off"
		}
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			seg := func(gtx layout.Context) layout.Dimensions {
				return t.segment(gtx, name, on, off, v.ranges[i].Hovered())
			}
			switch {
			case m.NoWeek:
				return t.Tipped(gtx, "tooltip:"+id, noWeekWhy, kit.LabelledBox(id, seg))
			case off:
				return t.Tipped(gtx, "tooltip:"+id, "Has something from "+m.PastFrom.In(gtx.Now.Location()).Format("Mon 2 Jan")+": bento's record of usage began this week.", kit.LabelledBox(id, seg))
			}
			return v.ranges[i].Layout(gtx, kit.Labelled(id, seg))
		})
	}
	return t.segments(gtx, children)
}

func (t *Tab) tiles(gtx layout.Context, m *tabModel) layout.Dimensions {
	v := &t.view
	for len(v.tiles) < len(m.Accounts) {
		v.tiles = append(v.tiles, widget.Clickable{})
	}
	if len(m.Accounts) == 0 {
		return t.Area("usage:no-accounts", t.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No account has been read yet: its agents' answers read it.").Layout)(gtx)
	}
	perRow := 4
	if gtx.Constraints.Max.X < gtx.Dp(tabNarrow) {
		perRow = 2
	}
	perRow = min(perRow, max(len(m.Accounts), 2))
	gap := gtx.Dp(12)
	w := (gtx.Constraints.Max.X - gap*(perRow-1)) / perRow
	var rows []layout.FlexChild
	for start := 0; start < len(m.Accounts); start += perRow {
		var cells []layout.FlexChild
		for i := start; i < min(start+perRow, len(m.Accounts)); i++ {
			if i > start {
				cells = append(cells, layout.Rigid(layout.Spacer{Width: unit.Dp(float32(gap) / gtx.Metric.PxPerDp)}.Layout))
			}
			cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				return t.tile(gtx, m, i)
			}))
		}
		if start > 0 {
			rows = append(rows, kit.Vspace(12))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (t *Tab) tile(gtx layout.Context, m *tabModel, i int) layout.Dimensions {
	v := &t.view
	a := m.Accounts[i]
	on := i == m.Picked
	id := "usage-tile:" + string(a.ID)
	if on {
		id += ":picked"
	}
	return v.tiles[i].Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			r := gtx.Dp(theme.Radius) + gtx.Dp(2)
			fill, edge, width := theme.Surface, theme.Border, float32(1)
			switch {
			case on:
				edge, width = theme.Accent, 2
			case v.tiles[i].Hovered():
				fill = theme.Hover
			}
			kit.FillRoundRect(gtx, size, fill, r)
			t.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, width, edge)
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			ownLine := false
			return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(t.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, a.Name).Layout),
							kit.Hspace(6),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, a.Plan)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(t.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, a.Big).Layout),
							kit.Hspace(6),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								text := a.Unit
								if a.Outside != "" {
									whole := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, a.Unit+" "+a.Outside)
									ownLine = !t.fitsWhole(gtx, whole)
									if !ownLine {
										text = whole.Text
									}
								}
								l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !ownLine {
							return layout.Dimensions{}
						}
						l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.TrimPrefix(a.Outside, "· "))
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUI, theme.TextSizeSmall, inkOf(a.FootInk), a.Foot)
						l.MaxLines = 1
						return t.Area("usage-tile-foot:"+string(a.ID), l.Layout)(gtx)
					}),
				)
			})
		})
	}))
}

func (t *Tab) windows(gtx layout.Context, m *tabModel) layout.Dimensions {
	rows := make([]layout.FlexChild, 0, len(m.Windows)*2)
	narrow := gtx.Constraints.Max.X < gtx.Dp(tabNarrow)
	for i, w := range m.Windows {
		if i > 0 {
			rows = append(rows, kit.Vspace(6))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			c := theme.Accent
			if w.Percent >= 100 {
				c = theme.Danger
			}
			name := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(140)
				return t.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, w.Name).Layout(gtx)
			}
			bar := func(gtx layout.Context) layout.Dimensions {
				return UsageBar(gtx, 160, w.Percent, c)
			}
			pc := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(44)
				return t.Tipped(gtx, "tooltip:usage-window-percent:"+w.Name, w.Name+": "+core.UsedPercent(w.Percent)+" used, as the plan reads it", func(gtx layout.Context) layout.Dimensions {
					return t.Area("usage-window-percent:"+w.Name, func(gtx layout.Context) layout.Dimensions {
						return layout.E.Layout(gtx, t.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, core.UsedPercent(w.Percent)).Layout)
					})(gtx)
				})
			}
			reset := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(130)
				return t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, w.Reset).Layout(gtx)
			}
			forecast := func(gtx layout.Context) layout.Dimensions {
				l := t.Label(theme.FontUI, theme.TextSizeSmall, inkOf(w.Ink), w.Forecast)
				l.MaxLines = 2
				return t.Area("usage-window-forecast:"+w.Name, l.Layout)(gtx)
			}
			if narrow {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(name), layout.Rigid(bar), layout.Rigid(pc), kit.Hspace(12), layout.Rigid(reset))
					}),
					kit.Vspace(2),
					layout.Rigid(forecast),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(name), layout.Rigid(bar), layout.Rigid(pc), kit.Hspace(16), layout.Rigid(reset), kit.Hspace(8), layout.Flexed(1, forecast))
		}))
	}
	return t.Area("usage:windows", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func (t *Tab) missingBar(gtx layout.Context, m *tabModel, now time.Time) layout.Dimensions {
	v := &t.view
	amber := theme.StatusColor(core.Working)
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		kit.FillRoundRect(gtx, size, theme.WarnTint, gtx.Dp(6))
		t.Strokes.Rrect(gtx, image.Rectangle{Max: size}, gtx.Dp(6), 1, amber)
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							head := "bento can't read its record of usage since " + core.UsageClock(m.Missing.Since, now)
							if m.MissingWhy != "" {
								head += ": " + m.MissingWhy
							}
							l := t.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, head+".")
							l.MaxLines = 0
							return t.Area("usage:record-missing", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Budgets and rules go on from what bento counts now; the past weeks and the forecast are missing.")
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						kit.Vspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := t.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, m.Missing.Path)
							l.MaxLines = 1
							return t.Area("usage:record-path", l.Layout)(gtx)
						}),
					)
				}),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.ButtonWith(gtx, &v.copyPath, "btn:usage-copy-record-path", kit.ButtonPlain, kit.ButtonSmall, t.ButtonLabel(kit.ButtonSmall, "Copy Path"))
				}),
			)
		})
	})
}

func (t *Tab) noRecordBox(gtx layout.Context) layout.Dimensions {
	return t.emptyBox(gtx, "usage:no-record", "No record to draw this week from", "The plan's own readings above are current. A new record starts with the next reading.")
}

func (t *Tab) emptyBox(gtx layout.Context, id, head, body string) layout.Dimensions {
	return layout.Inset{Top: 6, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			t.Strokes.Rrect(gtx, image.Rectangle{Max: size}, gtx.Dp(6), 1, theme.BorderLight)
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUIMedium, theme.TextSize, theme.Text, head)
						l.Alignment = text.Middle
						return t.Area(id, l.Layout)(gtx)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, body)
						l.MaxLines = 0
						l.Alignment = text.Middle
						return l.Layout(gtx)
					}),
				)
			})
		})
	})
}

func (t *Tab) perTokenNote(gtx layout.Context, m *tabModel) layout.Dimensions {
	if m.Picked < 0 {
		return layout.Dimensions{}
	}
	a := m.Accounts[m.Picked]
	head := a.Name + " is billed per token"
	if len(m.Accounts) == 1 {
		head = "Your only account is billed per token"
	}
	return t.emptyBox(gtx, "usage:per-token", head, a.Body)
}
