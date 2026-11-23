package ui

import (
	"image"
	"slices"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const restartSheetID = "restart-offer"

const (
	restartLaterItem = "btn:restart-lacks"
	restartNowItem   = "restart-now"
)

type restartSheetOf struct {
	id, titleID, yesID, noID string
	agents                   []restartAgent
	rows                     bool
	gets                     string
	chord                    string
}

func (u *UI) restartSheet(s restartSheetOf) asksheet.Ask {
	v := &u.restarts
	ticked := s.agents
	if s.rows {
		ticked = u.restartTicked(s.agents)
	}
	from := ticked
	if len(from) == 0 {
		from = s.agents
	}
	var lacks []restart.Lack
	for _, a := range from {
		for _, l := range a.lacks {
			if !containsLack(lacks, l) {
				lacks = append(lacks, l)
			}
		}
	}
	gets := kit.CmpOr(s.gets, u.lackWords(lacks))
	a := asksheet.Ask{ID: s.id, TitleID: s.titleID, Title: "Restart " + kit.Plural(len(ticked), "agent", "agents") + " to give them " + gets}
	if len(ticked) == 1 {
		a.Title = "Restart " + u.restartWho(ticked[0]) + " to give it " + gets
	}
	if !s.rows {
		a.Rows = append(a.Rows, asksheet.Row{ID: "gets", Kind: "Gets", Value: gets})
	}
	for _, ag := range s.agents {
		if !s.rows {
			break
		}
		id := ag.pane.ID
		r := asksheet.Row{ID: "agent:" + string(id), Value: kit.CmpOr(u.PaneAgentName(ag.pane), "agent"), Aside: "in " + restartPlace(ag) + " · " + restartSheetDoing(ag)}
		switch {
		case ag.pane.RestartNext != nil:
			r.Sub, r.SubClick = "Cancel Its Restart", clickOf(&v.cancel, id)
		case len(s.agents) > 1 && restart.Names(ag.lacks) != restart.Names(lacks):
			r.Sub = "lacks " + u.lackWords(ag.lacks)
		}
		if ag.pane.RestartNext == nil {
			r.Tick = u.restartTick(id)
		}
		a.Rows = append(a.Rows, r)
	}
	one := len(s.agents) == 1
	resumes := "each one's conversation"
	if one {
		resumes = "its conversation"
	}
	a.Rows = append(a.Rows,
		asksheet.Row{ID: "resumes", Kind: "Resumes", Value: resumes},
		asksheet.Row{ID: "loses", Kind: "Loses", KindLost: true, Value: u.restartSheetLoses(s.agents)})
	a.No = asksheet.Button{ID: s.noID, Label: "Not Now"}
	if s.rows && len(ticked) == 0 && len(u.restartWaiting(s.agents)) == 0 {
		a.No.Label = "Done"
		return a
	}
	inTurn := false
	for _, t := range ticked {
		inTurn = inTurn || t.ag.InTurn()
	}
	yes := "Restart"
	if len(ticked) > 1 {
		yes = "Restart " + kit.Plural(len(ticked), "Agent", "Agents")
	}
	if inTurn {
		yes = windowview.RestartLaterLabel(len(ticked))
		later, now := "Each finishes what it is doing first; one waiting for you, once you answer.", "Stops their turns now; each conversation resumes from the last message."
		if len(ticked) == 1 {
			later, now = u.restartWho(ticked[0])+" finishes what it is doing first.", "Stops its turn now; the conversation resumes from the last message."
		}
		a.More = []asksheet.Item{{ID: restartLaterItem, Label: yes, Line: later}, {ID: restartNowItem, Label: "Restart Now", Line: now}}
	}
	a.Yes = asksheet.Button{ID: s.yesID, Label: yes, Chord: s.chord, Kind: kit.ButtonPrimary}
	if len(ticked) == 0 {
		a.Yes.Off = "Tick an agent to restart it."
	}
	return a
}

func (u *UI) restartWho(a restartAgent) string {
	return kit.CmpOr(kit.CmpOr(a.ag.Name, u.PaneAgentName(a.pane)), "the agent")
}

func (u *UI) restartAgentOf(pane core.Pane, ag core.Agent) restartAgent {
	_, wt, _, _ := u.state.Pane(pane.ID)
	return restartAgent{pane: pane, wt: wt, ag: ag, lacks: restart.Restartable(u.PaneLacks(pane))}
}

func (u *UI) restartTick(id core.ID) *widget.Bool {
	v := &u.restarts
	if v.ticks == nil {
		v.ticks = map[core.ID]*widget.Bool{}
	}
	b := v.ticks[id]
	if b == nil {
		b = &widget.Bool{Value: true}
		v.ticks[id] = b
	}
	return b
}

func (u *UI) restartTicked(agents []restartAgent) []restartAgent {
	var out []restartAgent
	for _, a := range agents {
		if a.pane.RestartNext == nil && u.restartTick(a.pane.ID).Value {
			out = append(out, a)
		}
	}
	return out
}

func (u *UI) restartWaiting(agents []restartAgent) []restartAgent {
	var out []restartAgent
	for _, a := range agents {
		if a.pane.RestartNext == nil {
			out = append(out, a)
		}
	}
	return out
}

func restartSheetDoing(a restartAgent) string {
	switch when := restartWhen(a); when {
	case "at once":
		return agentDoing(a.ag)
	case "restarts when its turn ends":
		return when
	default:
		return agentDoing(a.ag) + ", restarts " + when
	}
}

func (u *UI) RestartOfferSheet(gtx layout.Context) layout.Dimensions {
	v := &u.restarts
	if !v.sheet {
		return layout.Dimensions{}
	}
	agents, _, ok := u.restartOfferAgents()
	if !ok || len(agents) == 0 || v.aside == offerKey(agents) {
		v.sheet = false
		return layout.Dimensions{}
	}
	for _, a := range agents {
		if clickOf(&v.cancel, a.pane.ID).Clicked(gtx) {
			u.sink.Push(core.CancelRestart{PaneID: a.pane.ID})
		}
	}
	a := u.restartSheet(restartSheetOf{id: restartSheetID, yesID: "btn:restart-offer-all", noID: "btn:restart-offer-no", agents: agents, rows: true, chord: keymap.Spell("⌘↩")})
	yes := u.restartSheetKeys(gtx) && a.Yes.Label != "" && a.Yes.Off == ""
	dims, press := u.AskSheet(gtx, &a)
	if yes {
		press = asksheet.Press{Kind: asksheet.PressYes}
	}
	ticked := u.restartTicked(agents)
	panes := make([]core.ID, len(ticked))
	for i, t := range ticked {
		panes[i] = t.pane.ID
	}
	switch {
	case press.Kind == asksheet.PressNo:
		v.sheet = false
	case press.Kind == asksheet.PressYes, press.Kind == asksheet.PressMore && press.ID == restartLaterItem:
		u.sink.Push(core.RestartAgents{PaneIDs: panes, Later: true})
		v.sheet = false
	case press.Kind == asksheet.PressMore && press.ID == restartNowItem:
		u.sink.Push(core.RestartAgents{PaneIDs: panes})
		v.sheet = false
	}
	return dims
}

func (u *UI) restartSheetKeys(gtx layout.Context) bool {
	find := &u.Settings.Find.Ed
	filters := []event.Filter{
		key.Filter{Name: key.NameReturn, Required: keymap.Shortcut()},
		key.Filter{Focus: find, Name: key.NameReturn, Required: keymap.Shortcut()},
	}
	pressed := false
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return pressed
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && !e.Modifiers.Contain(key.ModShift) {
			pressed = true
		}
	}
}

func (u *UI) RestartSheetAt(gtx layout.Context, size image.Point, footH int) {
	if !u.restarts.sheet {
		return
	}
	pad := gtx.Dp(14)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(max(min(size.X-2*pad, gtx.Dp(500)), 0), max(size.Y-footH-2*pad, 0))}
	d := u.RestartOfferSheet(g)
	call := m.Stop()
	st := op.Offset(image.Pt(size.X-pad-d.Size.X, size.Y-footH-gtx.Dp(8)-d.Size.Y)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
}

func containsLack(lacks []restart.Lack, l restart.Lack) bool {
	for _, x := range lacks {
		if x.Key == l.Key {
			return true
		}
	}
	return false
}

func (u *UI) restartsOf(changes []core.ID, except core.ID) (sp core.Space, key string, agents []restartAgent) {
	for _, id := range changes {
		ch, ok := u.state.SettingsChangeByID(id)
		if !ok || ch.ThisMac() {
			continue
		}
		space, ok := u.state.Space(ch.SpaceID)
		if !ok {
			continue
		}
		for _, a := range u.restartOffer(space) {
			if a.pane.ID != except && a.pane.RestartNext == nil && lacksKey(a.lacks, ch.Key) {
				agents = append(agents, a)
			}
		}
		if len(agents) > 0 {
			return space, ch.Key, agents
		}
	}
	return core.Space{}, "", nil
}

func (u *UI) restartsLabel(changes []core.ID, except core.ID) string {
	_, _, agents := u.restartsOf(changes, except)
	switch {
	case len(agents) == 0:
		return ""
	case len(agents) == 1 && except != "":
		return "Restart " + u.restartWho(agents[0]) + " in " + agents[0].wt.DisplayName() + "…"
	case len(agents) == 1:
		return "Restart " + u.restartWho(agents[0]) + "…"
	case except != "":
		return "Restart " + strconv.Itoa(len(agents)) + " Other Agents…"
	}
	return "Restart " + kit.Plural(len(agents), "Agent", "Agents") + "…"
}

func (u *UI) openRestarts(changes []core.ID, except core.ID) {
	sp, key, agents := u.restartsOf(changes, except)
	if len(agents) == 0 {
		return
	}
	u.OpenSpaceSettingsOn(sp, uiview.TabOfKey(key))
	v := &u.restarts
	v.sheet, v.aside = true, ""
	v.ticks = map[core.ID]*widget.Bool{}
	for _, a := range u.restartOffer(sp) {
		v.ticks[a.pane.ID] = &widget.Bool{Value: slices.ContainsFunc(agents, func(x restartAgent) bool { return x.pane.ID == a.pane.ID })}
	}
}

func cardChanges(card core.ApprovalCard) []core.ID {
	var out []core.ID
	for _, it := range card.Items {
		if id := it.Out[core.ChangeOutHistory]; id != "" {
			out = append(out, core.ID(id))
		}
	}
	return out
}

func (u *UI) RestartOthersLabel(card core.ApprovalCard) string {
	if card.Caller == core.CallerConcierge {
		return ""
	}
	return u.restartsLabel(cardChanges(card), card.Caller)
}

func (u *UI) OpenRestartOthers(card core.ApprovalCard) {
	u.openRestarts(cardChanges(card), card.Caller)
}
