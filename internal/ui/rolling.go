package ui

import (
	"slices"

	"gioui.org/layout"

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
		_, _, ok := u.state.PaneRolling(p.ID)
		return ok
	})
	if !waits {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("tab-rolling:"+string(tab.ID),
		u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), core.RollingMark).Layout))
}

func (u *UI) RollingBar(pane core.Pane) uiview.SlotView {
	rp, v, ok := u.state.PaneRolling(pane.ID)
	if !ok {
		return uiview.SlotView{}
	}
	w := u.rollingWords(v)
	id := string(pane.ID)
	return uiview.SlotView{
		Strip: "rolling:" + id, Accent: uiview.SbAmber(), Icon: u.icons.History, IconInk: uiview.SbAmber(),
		TextID: "rolling-bar:" + id, Text: "Restarts when " + core.RollWaitWords(rp), Ink: theme.Text,
		Note: kit.CmpOr(u.remindsWords(core.RemindRolling, v.Place), w.BarNote(rp)),
		Actions: []uiview.StripAction{
			{Id: "btn:rolling-show:" + id, Label: "Show the Update", Tip: "Shows how the restart on " + u.state.PlaceName(v.Place) + " goes.",
				Do: func() { u.showRollingNotice(v.Place) }},
			{Id: "btn:rolling-restart:" + id, Label: "Restart Now…", Tip: "Asks first, with what ends.",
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
	if n.Info {
		n.Title, n.Body = w.DoneTitle(), w.DoneBody()
		return n
	}
	n.Title, n.Body = w.Title(), w.Body()
	return n
}

func (u *UI) rollingRows(n core.Notice) []asksheet.Row {
	v, ok := u.state.RollingAt(n.RemEnvID)
	if !ok {
		return nil
	}
	var out []asksheet.Row
	for _, r := range u.rollingWords(v).Rows() {
		mark := asksheet.MarkWaits
		if r.Done {
			mark = asksheet.MarkRan
		}
		out = append(out, asksheet.Row{ID: "pane:" + string(r.PaneID), Mark: mark, Value: r.Who, Aside: r.State})
	}
	return out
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
		spec.Off, spec.None = true, "Each waits for you (an answer, what you typed), its start or its place to be reached."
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
