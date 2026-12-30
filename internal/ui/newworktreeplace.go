package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) taskPlaceShown(f *taskField) bool {
	return len(u.state.Settings.RemEnvs) > 0
}

func (u *UI) taskPickedRemEnv(f *taskField) (core.RemEnv, bool) {
	if f.remEnv == "" || !u.taskPlaceShown(f) {
		return core.RemEnv{}, false
	}
	return u.state.RemEnv(f.remEnv)
}

func (u *UI) taskPlaceName(f *taskField) string {
	if h, ok := u.taskPickedRemEnv(f); ok {
		return h.Name
	}
	return "This Mac"
}

func (u *UI) taskPlaces(sp core.Space) []core.ID {
	ids := []core.ID{""}
	if sp.NoGit {
		return ids
	}
	for _, h := range u.state.Settings.RemEnvs {
		if u.state.RemEnvPlaceWhy(h, sp.ID, u.now) == "" {
			ids = append(ids, h.ID)
		}
	}
	return ids
}

func (u *UI) taskPickPlace(f *taskField, sp core.Space, remEnv core.ID) {
	f.placePicked = true
	u.taskSetPlace(f, sp, remEnv)
}

func (u *UI) taskSetPlace(f *taskField, sp core.Space, remEnv core.ID) {
	f.remEnv, f.hostName, f.fellBack, f.gone = remEnv, "", "", ""
	if remEnv == "" {
		return
	}
	h, _ := u.state.RemEnv(remEnv)
	f.hostName = h.Name
	if _, ok := u.taskPickedAccount(f); !ok {
		f.account = ""
	}
}

func (u *UI) taskDefaultPlace(f *taskField, sp core.Space) {
	if sp.NoGit {
		u.taskSetPlace(f, sp, "")
		f.placePicked, f.fellBackLast = false, false
		return
	}
	if f.from.ID != "" || f.placePicked {
		return
	}
	u.taskSetPlace(f, sp, "")
	_, f.fellBackLast = u.state.LastPlace(sp.ID)
	switch h, why, ok := u.state.SheetPlace(sp.ID, u.now); {
	case ok:
		u.taskSetPlace(f, sp, h.ID)
	case why != "":
		f.fellBack = h.ID
	}
}

func defaultPlaceWords(sp core.Space) string { return sp.Name + "'s default" }

func lastPlaceWords(sp core.Space) string { return "where you last started in " + sp.Name }

const lastUsedWord = "last used"

func (u *UI) keepTaskPlace(f *taskField) {
	if !f.placePicked || !u.taskPlaceShown(f) || u.state.Settings.LastPlaceOff || f.from.ID != "" {
		return
	}
	if sp, ok := u.state.Space(f.space); ok && sp.TaskPlaceKept && sp.TaskPlace == f.remEnv {
		return
	}
	u.sink.Push(core.SetTaskPlace{SpaceID: f.space, RemEnv: f.remEnv})
}

func (u *UI) taskPlaceFellBack(f *taskField, sp core.Space) (words, way string, remEnv core.ID) {
	if f.remEnv != "" {
		if _, ok := u.state.RemEnv(f.remEnv); !ok {
			f.remEnv, f.gone = "", f.hostName
		}
	}
	if f.gone != "" {
		return f.gone + " was removed from bento: this one starts on This Mac.", "", ""
	}
	if f.fellBack == "" || f.remEnv != "" || f.cont != nil {
		return "", "", ""
	}
	h, ok := u.state.RemEnv(f.fellBack)
	if !ok {
		return "", "", ""
	}
	why := u.state.RemEnvPlaceWhy(h, sp.ID, u.now)
	if why == "" {
		return "", "", ""
	}
	whose := defaultPlaceWords(sp)
	if f.fellBackLast {
		whose = lastPlaceWords(sp)
	}
	return h.Name + ", " + whose + ", " + placeWhyWords(why) + ": this one starts on This Mac", placeWayWords(h, u.now), h.ID
}

func (u *UI) taskPlaceFellBackLine(f *taskField, sp core.Space) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		words, way, remEnv := u.taskPlaceFellBack(f, sp)
		if words == "" {
			return layout.Dimensions{}
		}
		if f.placeWay.Clicked(gtx) && remEnv != "" {
			u.ClosePopup()
			u.sink.Push(core.OpenRemEnv{ID: remEnv})
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Caution, words)
					l.MaxLines = 3
					return kit.LabelledBox("task-place-fell-back", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if way == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.placeWay, "task-place-way", way)
					})
				}),
			)
		})
	}
}

func (u *UI) taskPlaceItems(f *taskField, sp core.Space) []menus.MenuItem {
	items := u.PlaceItems("task-place", sp, f.remEnv, func(remEnv core.ID) {
		u.taskPickPlace(f, sp, remEnv)
		f.focus, f.focusNow = taskFocusPlace, true
	})
	if f.remEnv != f.usualPlace {
		for i := range items {
			if items[i].Radio && (items[i].Id == "task-place:This Mac" && f.usualPlace == "" || f.usualPlace != "" && items[i].Id == "task-place:"+u.remEnvName(f.usualPlace)) {
				items[i].Hint = "usual"
			}
		}
	}
	if len(u.state.Settings.RemEnvs) == 0 || sp.NoGit {
		return items
	}
	name := core.ThisMac
	def, _, _ := u.state.DefaultPlace(sp.ID, u.now)
	if def.ID != "" {
		name = def.Name
	}
	if last, kept := u.state.LastPlace(sp.ID); kept && last != def.ID {
		row := "task-place:" + core.ThisMac
		if last != "" {
			row = "task-place:" + u.remEnvName(last)
		}
		for i := range items {
			if items[i].Radio && items[i].Id == row && !items[i].Faint {
				items[i].Line = joinDot(items[i].Line, lastUsedWord)
			}
		}
	}
	id := sp.ID
	on := !u.state.Settings.LastPlaceOff
	foot := []menus.MenuItem{menus.Separator(),
		{Id: "task-place:last", Label: core.LastPlaceLabel, TickSlot: true, Ticked: on, Stays: true,
			Action: func() { u.sink.Push(core.SetLastPlace{On: !on}) }},
		{Id: "task-place:default", Label: defaultPlaceWords(sp) + ": " + name, TickSlot: true, Hint: "Change…",
			Action: func() { u.ClosePopup(); u.ShowSettingRow(core.SettingChange{SpaceID: id, Key: core.NewWorktreesOnKey}) }}}
	return slices.Concat(items[:len(items)-2], foot, items[len(items)-2:])
}

func (u *UI) PlaceItems(id string, sp core.Space, ticked core.ID, pick func(core.ID)) []menus.MenuItem {
	mac := menus.MenuItem{Id: id + ":This Mac", Label: core.ThisMac, Radio: true, TickSlot: true, Ticked: ticked == "",
		Line:   joinDot(sandboxCap(sandboxWords(sp)), placeAgentsWords(u.state.AgentsOnRemEnv(""))),
		Action: func() { pick("") }}
	if p, ok := u.macLoadOf(); ok {
		mac.Aside = u.placeLoadWidget(p)
	}
	def, _, _ := u.state.DefaultPlace(sp.ID, u.now)
	if def.ID == "" && len(u.state.Settings.RemEnvs) > 0 {
		mac.Line = joinDot(mac.Line, defaultPlaceWords(sp))
	}
	items := []menus.MenuItem{mac}
	for _, h := range u.state.Settings.RemEnvs {
		it := menus.MenuItem{Id: id + ":" + h.Name, Label: h.Name, Radio: true, TickSlot: true, Ticked: ticked == h.ID}
		if sp.NoGit {
			it.Disabled, it.Line = true, core.NoGitWhy(sp.Name)
			items = append(items, it)
			continue
		}
		open := func() { u.ClosePopup(); u.sink.Push(core.OpenRemEnv{ID: h.ID}) }
		if why := u.state.RemEnvPlaceWhy(h, sp.ID, u.now); why != "" {
			it.Faint, it.Line, it.LineLink, it.Action = true, placeWhyWords(why), placeWayWords(h, u.now), open
			items = append(items, it)
			continue
		}
		if f, ok := u.state.Reached(h.ID); ok && f.Shown() {
			it.Faint, it.Line, it.LineLink, it.Action = true, core.ReachToolWords(f), "Open…", open
			items = append(items, it)
			continue
		}
		it.Line = "Docker"
		if l, ok := u.remEnvLive(h); ok {
			if l.Problem != "" {
				it.Faint, it.Line, it.LineLink, it.Action = true, "doesn't answer", "Open…", open
				items = append(items, it)
				continue
			}
			it.Line = joinDot("Docker", placeAgentsWords(l.Stats.Agents))
			it.LineRuns = pingRuns(h.Name, l)
			if p, ok := u.remEnvLoadOf(h.Name, l); ok {
				it.Aside = u.placeLoadWidget(p)
			}
		}
		if h.ID == def.ID {
			it.Line = joinDot(it.Line, defaultPlaceWords(sp))
		}
		it.Action = func() { pick(h.ID) }
		items = append(items, it)
	}
	return append(items, menus.Separator(), menus.MenuItem{Id: id + ":add-remenv", Label: "Add a Remote Environment…", Accent: true,
		Action: func() { u.ClosePopup(); u.OpenAddRemEnv() }})
}

func placeAgentsWords(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}

func placeWhyWords(why string) string {
	w, _, _ := strings.Cut(why, ":")
	return strings.TrimSpace(w)
}

func placeWayWords(h core.RemEnv, now time.Time) string {
	switch {
	case h.Setup.State != core.SetupDone || h.Revision == 0:
		return "Set Up…"
	case h.Revision < core.RemEnvAgentsSince:
		return "Update…"
	case h.Revision < core.RemEnvPlanSignInSince:
		return "Update…"
	}
	return "Open…"
}

func (u *UI) remEnvLive(h core.RemEnv) (remenv.Live, bool) {
	if u.remEnvSrc == nil {
		return remenv.Live{}, false
	}
	l, ok := u.remEnvSrc.RemEnvLive(h.ID)
	if !ok || !l.Reading && u.now.Sub(l.At) > 30*time.Second {
		u.remEnvSrc.RefreshRemEnv(h.ID)
	}
	return l, ok
}

func (u *UI) taskAgentRowsFor(f *taskField, sp core.Space) []taskAgentRow {
	rows := u.taskAgentRows(sp)
	if _, ok := u.taskPickedRemEnv(f); !ok {
		return rows
	}
	for i := range rows {
		if rows[i].why != core.AgentNotInstalled {
			rows[i].why = ""
		}
	}
	return rows
}

func (u *UI) taskPlaceProblem(f *taskField) string {
	h, ok := u.taskPickedRemEnv(f)
	if !ok {
		return ""
	}
	if why := u.state.RemEnvPlaceWhy(h, f.space, u.now); why != "" {
		return h.Name + " " + why
	}
	switch state, _ := u.taskBranch(f); {
	case f.cont != nil:
	case state == branchExists:
		return h.StartWhy("a branch that exists")
	case f.from.ID != "" && strings.TrimSpace(f.base.Ed.Text()) == f.from.Branch:
		return h.StartWhy("another worktree")
	}
	return ""
}

func sandboxCap(w string) string {
	if w == "" {
		return w
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

func (u *UI) remEnvName(id core.ID) string {
	h, _ := u.state.RemEnv(id)
	return h.Name
}
