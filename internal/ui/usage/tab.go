package usage

import (
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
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
	read     kit.ReadingList
	ranges   [3]widget.Clickable
	weekBtns []widget.Clickable
	tiles    []widget.Clickable
	while    widget.Clickable
	more     widget.Clickable
	moreMenu menus.Menu
	copyPath widget.Clickable
	rows     []widget.Clickable
	menus    []menus.Menu
	chart    chartState
}

const tabNarrow unit.Dp = 760

type tabElem int

const (
	elemHead tabElem = iota
	elemMissing
	elemTiles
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

func (t *Tab) ReadKey(e key.Event) bool { return t.view.read.Key(&t.view.list.List, e) }

func (t *Tab) ListPosition() layout.Position { return t.view.list.List.Position }

func (t *Tab) LayoutTab(gtx layout.Context) layout.Dimensions {
	v := &t.view
	now := gtx.Now
	m := t.Model(now)
	t.tabClicks(gtx, m)
	m = t.Model(now)
	v.list.Axis = layout.Vertical
	n := int(elemRow) + len(m.Tree) + 1
	kit.Fill(gtx, theme.Bg)
	gtx = kit.OnPane(gtx)
	v.read.Laid(gtx, n)
	return t.MaterialList(gtx, &v.list, n, func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
	if v.while.Clicked(gtx) {
		t.OpenWhileSheet()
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
	if row := i - int(elemRow); row >= len(m.Tree) {
		return t.foot(gtx, m)
	} else if row >= 0 {
		return t.treeRow(gtx, m, row)
	}
	picked := m.Picked >= 0 && !m.Accounts[m.Picked].PerToken
	switch tabElem(i) {
	case elemHead:
		return layout.Inset{Top: kit.TabTop, Bottom: kit.TabHeadGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return t.TabHeadView(gtx, kit.TabHead{ID: "usage", Title: "Usage", Lead: m.Lead, LeadInk: inkOf(m.LeadInk), Actions: t.headButtons(m)})
		})
	case elemMissing:
		if !m.MissingOK {
			return layout.Dimensions{}
		}
		return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.missingBar(gtx, m, now) })
	case elemTiles:
		switch len(m.Accounts) {
		case 0:
			return t.Area("usage:no-accounts", t.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No usage data yet; updates as agents respond.").Layout)(gtx)
		case 1:
			return layout.Dimensions{}
		}
		return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.tiles(gtx, m) })
	case elemAccount:
		if !picked {
			return layout.Dimensions{}
		}
		a := m.Accounts[m.Picked]
		return t.section(gtx, "usage:account-head", a.Name, accountSays(m, a))
	case elemWindows:
		if !picked {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: kit.TabSectionFoot, Bottom: kit.TabSectionGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.windows(gtx, m) })
	case elemChartHead:
		if m.Picked < 0 {
			return layout.Dimensions{}
		}
		return t.chartHead(gtx, m, now)
	case elemChart:
		if !picked {
			return t.perTokenNote(gtx, m)
		}
		if noChart(m) {
			return t.noRecordBox(gtx)
		}
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.chart(gtx, m) })
	case elemLegend:
		if !picked || noChart(m) {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 6, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return t.legend(gtx, m) })
	case elemTreeHead:
		if !picked || len(m.Tree) == 0 {
			return layout.Dimensions{}
		}
		return t.treeHead(gtx, m)
	case elemEmpty:
		if !picked || len(m.Tree) > 0 {
			return layout.Dimensions{}
		}
		return layout.Inset{Bottom: 10}.Layout(gtx, t.Area("usage:tree-empty", t.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No agent ran on it "+rangeWords(m.key.rng)+".").Layout))
	}
	return layout.Dimensions{}
}

func accountSays(m *tabModel, a tileModel) string {
	var parts []string
	if len(m.Accounts) == 1 {
		parts = append(parts, a.Plan)
	}
	if m.Ran > 0 {
		parts = append(parts, kit.Plural(m.Ran, "agent", "agents")+" ran on it "+rangeWords(m.key.rng))
	}
	if len(m.Accounts) == 1 && a.Age != "" {
		parts = append(parts, a.Age)
	}
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ", ")
}

func (t *Tab) foot(gtx layout.Context, m *tabModel) layout.Dimensions {
	words := upperFirst(strings.TrimPrefix(core.LimitsFoot(), "Usage · "))
	if len(m.Tree) > 0 {
		words += " Who used it is " + sharesSplit + "."
	}
	return layout.Inset{Top: 12, Bottom: kit.TabFoot}.Layout(gtx, t.Area("usage:foot", t.NoteColour(words, theme.TextDim)))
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
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(t.Area(id, t.Label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout)),
		kit.Hspace(10),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if sub == "" {
				return layout.Dimensions{}
			}
			l := t.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sub)
			l.MaxLines = 1
			return t.Area(id+":sub", l.Layout)(gtx)
		}),
	)
}

const noWeekWhy = "Your accounts are billed per token: " + core.BudgetWhyPerToken + "."

func (t *Tab) headButtons(m *tabModel) layout.Widget {
	v := &t.view
	codex := slices.ContainsFunc(m.Accounts, func(a tileModel) bool { return a.Codex })
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if m.NoWeek {
					return t.offButton(gtx, "btn:usage-budget-while", "Budget for a While…", noWeekWhy)
				}
				return t.ButtonWith(gtx, &v.while, "btn:usage-budget-while", kit.ButtonPlain, kit.ButtonRegular, t.ButtonLabel(kit.ButtonRegular, "Budget for a While…"))
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.moreMenu.MoreButton(t.TabMenus(), gtx, &v.more, "btn:usage-more", kit.ButtonRegular, func() []menus.MenuItem {
					items := []menus.MenuItem{{Id: "usage-alerts", Label: "Alerts and Budgets…", Action: func() { t.OpenSettingsOn(uiview.PageUsage, "") }}}
					if codex {
						items = append(items, menus.MenuItem{Id: "usage-refresh", Label: "Refresh Codex", Action: func() { t.PushCmd(core.RefreshUsage{}) }})
					}
					return items
				})
			}),
		)
	}
}

func (t *Tab) offButton(gtx layout.Context, id, label, why string) layout.Dimensions {
	face := t.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.PlainFace(gtx, gtx.Constraints.Min, false, false)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, t.ButtonLabel(kit.ButtonRegular, label)(theme.TextFaint))
		})
	})
	return t.Tipped(gtx, "tooltip:"+id, why, func(gtx layout.Context) layout.Dimensions { return t.GreyedStop(gtx, id, face) })
}

func (t *Tab) chartHead(gtx layout.Context, m *tabModel, now time.Time) layout.Dimensions {
	of := "it"
	if !m.Accounts[m.Picked].PerToken {
		of = weekName(m.Week)
	}
	head := layout.Rigid(t.Area("usage:chart-head", t.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Who used "+of).Layout))
	left := []layout.FlexChild{head}
	if len(m.Weeks) >= 2 {
		left = append(left, kit.Hspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.weekControl(gtx, m) }))
	}
	if !m.PastFrom.IsZero() {
		left = append(left, kit.Hspace(12), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := t.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Past weeks show from "+m.PastFrom.In(now.Location()).Format("Mon 2 Jan")+".")
			l.MaxLines = 1
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 12}.Layout(gtx, t.Area("usage:range-note", l.Layout))
			})
		}))
	} else {
		left = append(left, layout.Flexed(1, layout.Spacer{}.Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(left, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.rangeControl(gtx, m) }))...)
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
	trackH := gtx.Dp(kit.ControlBar.Height())
	h := trackH - 2*gtx.Dp(kit.ControlInset)
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		kit.SegThumbFace(gtx, size, trackH, on, !off && hovered, false)
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		c, f := theme.TextDim, theme.FontUIMedium
		switch {
		case off:
			c = theme.TextFaint
		case on:
			c, f = theme.Text, theme.FontUIBold
		}
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = h
			gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y, h)
			return layout.Center.Layout(gtx, t.Label(f, kit.ControlBar.Words(), c, name).Layout)
		})
	})
}

func (t *Tab) segments(gtx layout.Context, children []layout.FlexChild) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kit.WellFace(gtx, gtx.Constraints.Min)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(kit.ControlInset).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
				return t.Tipped(gtx, "tooltip:"+id, "Data starts "+m.PastFrom.In(gtx.Now.Location()).Format("Mon 2 Jan")+" (usage tracking began this week)", kit.LabelledBox(id, seg))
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
	line := func(id string, size unit.Sp, ink color.NRGBA, words string) layout.Widget {
		l := t.Label(theme.FontUI, size, ink, words)
		l.MaxLines = 1
		if id == "" {
			return l.Layout
		}
		return t.Area(id, l.Layout)
	}
	face := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		fill := kit.GroupFillOn(gtx)
		switch {
		case on:
			fill = theme.SelectedInactive
		case v.tiles[i].Hovered():
			fill = kit.PaneRowOver(false)
		}
		kit.FillRoundRect(gtx, size, fill, min(gtx.Dp(theme.RadiusGroup), size.Y/2))
		return layout.Dimensions{Size: size}
	}
	unit := a.Unit
	if a.Outside != "" {
		unit += ", " + a.Outside
	}
	words := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					name := t.Label(theme.FontUIMedium, theme.TextSize, theme.Text, a.Name)
					name.MaxLines = 1
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(name.Layout),
						kit.Hspace(8),
						layout.Flexed(1, line("", theme.TextSizeNote, theme.TextDim, a.Plan)),
					)
				}),
				kit.Vspace(5),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(t.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, a.Big).Layout),
						kit.Hspace(6),
						layout.Flexed(1, line("", theme.TextSizeNote, theme.TextDim, unit)),
					)
				}),
				kit.Vspace(3),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, line("usage-tile-foot:"+string(a.ID), theme.TextSizeNote, inkOf(a.FootInk), a.Foot)),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if a.Age == "" {
								return layout.Dimensions{}
							}
							return line("usage-tile-age:"+string(a.ID), theme.TextSizeNote, theme.TextDim, a.Age)(gtx)
						}),
					)
				}),
			)
		})
	}
	return v.tiles[i].Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, face, words)
	}))
}

const (
	limitNameCol  unit.Dp = 150
	limitPartCol  unit.Dp = 48
	limitResetCol unit.Dp = 128
)

func (t *Tab) windows(gtx layout.Context, m *tabModel) layout.Dimensions {
	return t.Area("usage:windows", func(gtx layout.Context) layout.Dimensions {
		return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
			rows := make([]layout.FlexChild, 0, len(m.Windows)*2)
			for i, w := range m.Windows {
				if i > 0 {
					rows = append(rows, layout.Rigid(paneHair))
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.window(gtx, w) }))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})(gtx)
}

func paneHair(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: 16, Right: 16}.Layout(gtx, kit.Hline(kit.PaneRowHair()))
}

func (t *Tab) window(gtx layout.Context, w windowModel) layout.Dimensions {
	fill := theme.Accent
	switch {
	case w.Percent >= 100:
		fill = theme.Danger
	case w.Ink == inkAmber:
		fill = inkOf(inkAmber)
	}
	fixed := func(width unit.Dp, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(width)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
			d := w(gtx)
			d.Size.X = px
			return d
		})
	}
	one := func(ink color.NRGBA, words string) layout.Widget {
		l := t.Label(theme.FontUI, theme.TextSize, ink, words)
		l.MaxLines = 1
		return l.Layout
	}
	bar := func(gtx layout.Context) layout.Dimensions {
		return UsageBar(gtx, unit.Dp(float32(gtx.Constraints.Max.X)/gtx.Metric.PxPerDp), w.Percent, fill)
	}
	percent := func(gtx layout.Context) layout.Dimensions {
		return t.Tipped(gtx, "tooltip:usage-window-percent:"+w.Name, w.Name+": "+core.UsedPercent(w.Percent)+" used", func(gtx layout.Context) layout.Dimensions {
			return t.Area("usage-window-percent:"+w.Name, func(gtx layout.Context) layout.Dimensions {
				if w.ResetSince {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}
				return layout.E.Layout(gtx, t.Label(theme.FontUIMedium, theme.TextSize, theme.Text, core.UsedPercent(w.Percent)).Layout)
			})(gtx)
		})
	}
	forecast := func(gtx layout.Context) layout.Dimensions {
		if w.Forecast == "" {
			return layout.Dimensions{}
		}
		likely, sure, _ := strings.Cut(w.Forecast, ", ")
		first := t.Label(theme.FontUI, theme.TextSize, inkOf(w.Ink), likely)
		first.MaxLines = 2
		return t.Area("usage-window-forecast:"+w.Name, func(gtx layout.Context) layout.Dimensions {
			if sure == "" {
				return first.Layout(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(first.Layout), kit.Vspace(1), layout.Rigid(t.NoteColour(upperFirst(sure), theme.TextDim)))
		})(gtx)
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(tabNarrow)
	return layout.Inset{Left: 16, Right: 16, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := []layout.FlexChild{
			fixed(limitNameCol, one(theme.Text, w.Name)),
			layout.Flexed(1, bar),
			fixed(limitPartCol, percent),
			kit.Hspace(16),
			fixed(limitResetCol, one(theme.TextDim, w.Reset)),
		}
		if !narrow {
			row = append(row, fixed(unit.Dp(float32(gtx.Constraints.Max.X)/gtx.Metric.PxPerDp*0.36), forecast))
		}
		line := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		}
		if !narrow || w.Forecast == "" {
			return line(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(line), kit.Vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: limitNameCol}.Layout(gtx, forecast)
		}))
	})
}

func (t *Tab) missingBar(gtx layout.Context, m *tabModel, now time.Time) layout.Dimensions {
	head := "bento can't read its record of usage since " + core.UsageClock(m.Missing.Since, now)
	if m.MissingWhy != "" {
		head += ": " + m.MissingWhy
	}
	return t.NoticeView(gtx, kit.Notice{
		ID: "usage:record-missing", Kind: kit.NoticeBad, Title: head + ".",
		Text: "Budgets and rules still track current usage, but past weeks and the forecast are unavailable.",
		Path: m.Missing.Path,
		Actions: func(gtx layout.Context) layout.Dimensions {
			return t.ButtonWith(gtx, &t.view.copyPath, "btn:usage-copy-record-path", kit.ButtonPlain, kit.ButtonRegular, t.ButtonLabel(kit.ButtonRegular, "Copy Path"))
		},
	})
}

func (t *Tab) noRecordBox(gtx layout.Context) layout.Dimensions {
	return t.emptyBox(gtx, "usage:no-record", "No usage history for this week", "The plan's own readings above are current. A new record starts with the next reading.")
}

func (t *Tab) emptyBox(gtx layout.Context, id, head, body string) layout.Dimensions {
	return layout.Inset{Top: 6, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUIMedium, theme.TextSize, theme.Text, head)
						l.Alignment = text.Middle
						return t.Area(id, l.Layout)(gtx)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, body)
						l.MaxLines, l.LineHeightScale = 0, theme.Leading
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
