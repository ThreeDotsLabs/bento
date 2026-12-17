package ui

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetAppVersion(v string) { u.appVersion = v }

func (u *UI) rollingWords(v core.RollingView) core.RollingWords {
	return core.RollingWords{S: u.state, View: v, App: u.appVersion, Home: u.Home(), Now: u.now}
}

func (u *UI) tabRollingMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	waits := slices.ContainsFunc(tab.Panes, func(p core.Pane) bool {
		rp, _, ok := u.state.PaneRolling(p.ID)
		return ok && u.state.RollHolds(rp)
	})
	if !waits {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("tab-rolling:"+string(tab.ID),
		u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), core.RollingMark).Layout))
}

func (u *UI) RollingBar(pane core.Pane) uiview.SlotView {
	rp, v, ok := u.state.PaneRolling(pane.ID)
	if !ok || rp.Waits == core.RollDidntStart || !u.state.RollHolds(rp) {
		return uiview.SlotView{}
	}
	w := u.rollingWords(v)
	id := string(pane.ID)
	return uiview.SlotView{
		Strip: "rolling:" + id, Accent: uiview.SbAmber(), Icon: u.icons.History, IconInk: uiview.SbAmber(),
		TextID: "rolling-bar:" + id, Text: "Restarts when " + core.RollWaitWords(rp), Ink: theme.Text,
		Note: kit.CmpOr(u.remindsWords(core.RemindRolling, v.Place), w.BarNote(rp)),
		Actions: []uiview.StripAction{
			{Id: "btn:rolling-show:" + id, Label: "Show the Update",
				Do: func() { u.showRollingNotice(v.Place) }},
			{Id: "btn:rolling-restart:" + id, Label: core.RestartNowLabel,
				Do: func() { u.AskForceRolling(v.Place, pane.ID) }},
		},
	}
}

func (u *UI) rollingNotice(place core.ID) (core.Notice, bool) {
	i := slices.IndexFunc(u.state.Notices, func(n core.Notice) bool { return n.Kind == core.RollingNoticeKind && n.RemEnvID == place })
	if i < 0 {
		return core.Notice{}, false
	}
	return u.state.Notices[i], true
}

func (u *UI) showRollingNotice(place core.ID) {
	if n, ok := u.rollingNotice(place); ok && n.Hidden {
		u.sink.Push(core.SetNoticeHidden{ID: n.ID})
	}
}

func (u *UI) rollingAsShown(n core.Notice) core.Notice {
	if n.Kind != core.RollingNoticeKind {
		return n
	}
	v, ok := u.state.RollingAt(n.RemEnvID)
	if !ok {
		return n
	}
	w := u.rollingWords(v)
	n.Title, n.Body = w.Title(), w.Head()
	return n
}

type rollingRowState struct {
	unfold, way widget.Clickable
	open        bool
}

func (u *UI) rollingRow(place core.ID, key string) *rollingRowState {
	if u.rollingRowsAt == nil {
		u.rollingRowsAt = map[string]*rollingRowState{}
	}
	k := string(place) + "|" + key
	st, ok := u.rollingRowsAt[k]
	if !ok {
		st = &rollingRowState{}
		u.rollingRowsAt[k] = st
	}
	return st
}

func (u *UI) rollingHead(n core.Notice, id string) layout.Widget {
	v, _ := u.state.RollingAt(n.RemEnvID)
	figs := u.rollingWords(v).Figures()
	head := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, n.Body)
		l.MaxLines = 0
		return u.Area(id+":reason", l.Layout)(gtx)
	}
	if len(figs) == 0 {
		return head
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10}.Layout(gtx, u.rollingFigures(id, figs))
			}))
	}
}

func (u *UI) rollingFigures(id string, figs []core.RollingFigure) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(figs))
		for i, f := range figs {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				in := layout.Inset{}
				if i > 0 {
					in.Left = 22
				}
				return in.Layout(gtx, u.Area(id+":figure:"+f.Label, func(gtx layout.Context) layout.Dimensions {
					ink := theme.Text
					if f.Amber {
						ink = theme.Caution
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIBold, 16, ink, strconv.Itoa(f.N)).Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.Label).Layout),
					)
				}))
			}))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	}
}

func (u *UI) rollingRows(n core.Notice, ask string) []asksheet.Row {
	v, ok := u.state.RollingAt(n.RemEnvID)
	if !ok {
		return nil
	}
	w := u.rollingWords(v)
	groups := w.Groups()
	out := make([]asksheet.Row, 0, len(groups))
	for _, g := range groups {
		st := u.rollingRow(n.RemEnvID, g.Key)
		row := asksheet.Row{ID: "group:" + g.Key, Mark: asksheet.MarkWaits, Value: g.Title}
		switch {
		case g.DidntStart:
			row.Mark, row.Aside, row.AsideRed = asksheet.MarkFailed, g.Line, true
		case g.NeedsYou || len(g.PaneIDs) > 1:
			row.Sub = g.Line
			if g.NeedsYou {
				row.Mark = asksheet.MarkWarn
			}
		default:
			row.Aside = g.Line
		}
		if len(g.PaneIDs) > 1 {
			row.Aside, row.AsideClick = "Show Names ›", &st.unfold
			if st.open {
				row.Aside = "Hide Names"
			}
		}
		id := ask + ":row:" + row.ID
		var below []layout.Widget
		if st.open && len(g.PaneIDs) > 1 {
			names := make([]string, 0, len(g.PaneIDs))
			for _, p := range g.PaneIDs {
				names = append(names, w.Who(p))
			}
			below = append(below, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(names, "\n"))
				l.MaxLines = 0
				return u.Area(id+":names", l.Layout)(gtx)
			})
		}
		if g.NeedsYou && g.Way.Label != "" {
			label := g.Way.Label
			below = append(below, u.remEnvRowButtons(id, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &st.way, id+":way", label, false)
			}))
		}
		switch len(below) {
		case 0:
		case 1:
			row.Below = below[0]
		default:
			row.Below = vertical(below[0], below[1])
		}
		out = append(out, row)
	}
	return out
}

func (u *UI) rollingRowPresses(gtx layout.Context, n core.Notice) {
	v, ok := u.state.RollingAt(n.RemEnvID)
	if !ok {
		return
	}
	for _, g := range u.rollingWords(v).Groups() {
		st := u.rollingRow(n.RemEnvID, g.Key)
		if st.unfold.Clicked(gtx) {
			st.open = !st.open
		}
		if st.way.Clicked(gtx) {
			u.rollingWay(g.Way)
		}
	}
}

func (u *UI) rollingWay(c core.RollCantWhy) {
	switch c.Way {
	case core.RollWayReview, core.RollWayChoose:
		for i := range u.state.Spaces {
			sp := &u.state.Spaces[i]
			if sp.ID != c.Space {
				continue
			}
			if c.Way == core.RollWayReview {
				u.OpenSpaceSettingsOn(*sp, uiview.SpaceTabOverview)
			} else {
				u.OpenSpaceSettingsOn(*sp, uiview.SpaceTabSandbox)
			}
		}
	case core.RollWayStartEngine:
		u.sink.Push(core.StartEngine{Key: c.Engine})
	case core.RollWayOutput:
		if wt, name, text := u.state.RollOutput(c.Pane); text != "" {
			u.sink.Push(core.OpenOutputTab{WorktreeID: wt, Name: name, Text: text})
		}
	case core.RollWayTab:
		u.GoToPane(c.Pane)
	}
}

func rollingKeeps(n core.Notice) bool { return n.Kind == core.RollingNoticeKind && !n.Info }

func (u *UI) closeRolling(n core.Notice) {
	if rollingKeeps(n) {
		u.sink.Push(core.SetNoticeHidden{ID: n.ID, Hidden: true})
		return
	}
	u.sink.Push(core.DismissNotice{ID: n.ID})
	u.sink.Push(core.DismissRolling{Place: n.RemEnvID})
}

func (u *UI) rollingStatus(gtx layout.Context) layout.Dimensions {
	if len(u.state.Rolling) == 0 {
		return layout.Dimensions{}
	}
	var children []layout.FlexChild
	for _, r := range u.state.Rolling {
		if len(r.Waiting) == 0 {
			continue
		}
		v, ok := u.state.RollingAt(r.Place)
		if !ok || v.Finished() {
			continue
		}
		place := v.Place
		c := u.rollingStatusClick(place)
		if c.Clicked(gtx) {
			u.showRollingNotice(place)
		}
		text := u.rollingWords(v).StatusLine()
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, c, "status:rolling:"+string(place), func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							side := gtx.Dp(theme.IconStatus)
							gtx.Constraints = layout.Exact(image.Pt(side, side))
							return kit.DrawIcon(gtx, u.icons.History, theme.TextDim)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
					)
				})
			})
		}))
	}
	if len(children) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) rollingStatusClick(place core.ID) *widget.Clickable {
	return &u.rollingRow(place, "status").unfold
}

func (u *UI) AskForceRolling(place, pane core.ID) {
	v, ok := u.state.RollingAt(place)
	if !ok || v.Finished() {
		return
	}
	w := u.rollingWords(v)
	title := "Restart the rest now?"
	if pane != "" {
		title = "Restart this tab now?"
	}
	spec := uiview.ConfirmSpec{
		Title:   title,
		Message: w.Force(pane),
		Action:  "Restart Now",
		Cmd:     core.ForceRolling{Place: place, PaneID: pane},
		Plain:   true,
	}
	if !slices.ContainsFunc(v.Waiting, func(p core.RollingPane) bool {
		return (pane == "" || p.PaneID == pane) && !p.ForceSkips()
	}) {
		spec.Off, spec.None = true, "Each waits for you (an answer, what you typed), its start, its place to be reached, or what would stop its new start."
	}
	u.OpenConfirm(spec)
}

func (u *UI) RollingRowWords(place core.ID) (string, bool) {
	v, ok := u.state.RollingAt(place)
	if !ok || v.Finished() {
		return "", false
	}
	return u.rollingWords(v).Row(), true
}

func (u *UI) HelperWaitsWords() string {
	if r, ok := u.state.ReminderOf(core.RemindHelperUpdate, ""); ok && u.state.HelperWaits == "" {
		return core.BuildWords(kit.CmpOr(r.To, "bento")) + "'s daemon waits · " + core.RemindsWords(r.Due, u.now)
	}
	if u.state.HelperWaits == "" {
		return ""
	}
	return core.BuildWords(u.state.HelperWaits) + "'s daemon waits until no agent works"
}

func (u *UI) DaemonRow() core.DaemonRow { return u.state.DaemonRow(u.now) }
