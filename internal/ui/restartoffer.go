package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const restartAskEvery = 30 * time.Second

const restartSettles = 5 * time.Second

type restartViews struct {
	kinds  map[string]*restartKind
	asked  map[string]time.Time
	lines  map[string][]core.CommandLine
	frame  time.Time
	lacks  map[core.ID][]restart.Lack
	sheet  bool
	show   widget.Clickable
	notNow widget.Clickable
	aside  string
	ticks  map[core.ID]*widget.Bool
	cancel map[core.ID]*widget.Clickable
}

func clickOf(m *map[core.ID]*widget.Clickable, id core.ID) *widget.Clickable {
	if *m == nil {
		*m = map[core.ID]*widget.Clickable{}
	}
	c := (*m)[id]
	if c == nil {
		c = &widget.Clickable{}
		(*m)[id] = c
	}
	return c
}

func (u *UI) PaneLacks(p core.Pane) []restart.Lack {
	v := &u.restarts
	if v.lacks == nil {
		v.lacks = map[core.ID][]restart.Lack{}
	}
	if !v.frame.Equal(u.now) {
		v.frame = u.now
		clear(v.lacks)
	}
	if l, ok := v.lacks[p.ID]; ok {
		return l
	}
	var lacks []restart.Lack
	if had, ok := p.StartRecord(); ok {
		if sp, wt, _, ok := u.state.Pane(p.ID); ok {
			lacks = restart.Meant(restart.Diff(had, restart.Now(u.state, sp, wt, p, had, u.restartRead(sp, p, had))), p.Bento != u.appVersion)
		}
	}
	v.lacks[p.ID] = lacks
	return lacks
}

func (u *UI) restartRead(sp core.Space, p core.Pane, had core.StartRecord) restart.Read {
	r := restart.Read{Usual: u.state.Sandboxing.UsualNetwork}
	if u.spaceConfig != nil && sp.Path != "" {
		cfg := u.SpaceConfigOf(sp, u.now)
		if c, ok := u.spaceCfgCache[sp.Path]; ok && !c.at.IsZero() && cfg.Agent.Command != "" {
			r.Kind = u.state.AgentTypeOf(cfg.Agent.Command)
			r.Dir, r.DirRead = cfg.Agent.Dir, true
		}
	}
	if ag, ok := u.state.AgentForPane(p.ID); ok && u.now.Sub(ag.StartedAt) < restartSettles {
		u.WakeAt(ag.StartedAt.Add(restartSettles))
		return r
	}
	r.Command = u.restartCommand(sp, had.Kind)
	if u.McpSrc != nil {
		if plan, ok := u.McpPlan(sp.ID); ok {
			r.Plan = &plan
		}
	}
	return r
}

func (u *UI) restartCommand(sp core.Space, kind core.AgentKind) []core.CommandLine {
	v := &u.restarts
	key := string(sp.ID) + "\x00" + kind.Name()
	if v.asked == nil {
		v.asked, v.lines = map[string]time.Time{}, map[string][]core.CommandLine{}
	}
	if u.SettingsOpen() || u.now.Sub(v.asked[key]) > restartAskEvery || u.spaceJustStarted(sp) {
		if lines, ok := u.NewAgentCommand(sp.ID, kind, core.CommandInputs{}); ok {
			v.lines[key] = lines
		}
		if u.McpSrc != nil {
			if _, ok := u.McpPlan(sp.ID); !ok || u.now.Sub(v.asked[key]) > restartAskEvery {
				u.McpSrc.RefreshMCPSpacePlan(sp.ID)
			}
		}
		v.asked[key] = u.now
	}
	return v.lines[key]
}

func (u *UI) spaceJustStarted(sp core.Space) bool {
	for _, ag := range u.state.Agents {
		if ag.SpaceID == sp.ID && u.now.Sub(ag.StartedAt) < 2*restartSettles {
			return true
		}
	}
	return false
}

type restartAgent struct {
	space string
	pane  core.Pane
	wt    core.Worktree
	ag    core.Agent
	lacks []restart.Lack
}

func (u *UI) restartOffer(sp core.Space) []restartAgent {
	var out []restartAgent
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.Kind != core.PaneAgent {
					continue
				}
				lacks := restart.Restartable(u.PaneLacks(p))
				if len(lacks) == 0 {
					continue
				}
				ag, _ := u.state.AgentForPane(p.ID)
				out = append(out, restartAgent{pane: p, wt: wt, ag: ag, lacks: lacks})
			}
		}
	}
	return out
}

func (u *UI) restartSheetLoses(agents []restartAgent) string {
	var types []core.SandboxType
	for _, a := range agents {
		if t := u.paneSandboxType(a.pane); !slices.Contains(types, t) {
			types = append(types, t)
		}
	}
	containers := !slices.ContainsFunc(types, func(t core.SandboxType) bool { return t != core.SandboxDocker && t != core.SandboxVM })
	terminals := !slices.ContainsFunc(types, func(t core.SandboxType) bool { return t == core.SandboxDocker || t == core.SandboxVM })
	one := len(agents) == 1
	var s string
	switch {
	case containers && one:
		s = "what sudo installed and servers it started: a restart is a new container"
	case containers:
		s = "what sudo installed and servers each started: each restart is a new container"
	case terminals && one:
		s = "what it started in its terminal"
	case terminals:
		s = "what each started in its terminal"
	default:
		s = "what each started: in a container what sudo installed and its servers, elsewhere what ran in its terminal"
	}
	if slices.ContainsFunc(agents, func(a restartAgent) bool {
		return slices.ContainsFunc(a.lacks, func(l restart.Lack) bool { return l.Key == "sandbox:The Private VM's size" })
	}) {
		s += "; the Private VM restarts for its new size, every agent in it with it"
	}
	return s
}

func restartWhen(a restartAgent) string {
	switch {
	case a.pane.RestartNext != nil:
		return "restarts when its turn ends"
	case a.ag.Status == core.Blocked:
		return "once you answer it"
	case a.ag.InTurn():
		return "when its turn ends"
	}
	return "at once"
}

func agentDoing(ag core.Agent) string {
	switch ag.Status {
	case core.Working:
		return "working"
	case core.Blocked:
		return "waits for you"
	case core.Interrupted:
		return "interrupted"
	}
	return "at its prompt"
}

func (u *UI) lackWords(lacks []restart.Lack) string {
	var a []string
	for _, l := range lacks {
		w := l.Words()
		switch {
		case l.Key == restart.KeyAccount:
			w = l.Label
			if acc, ok := u.state.Account(core.ID(l.Now)); ok {
				w = "Account " + acc.Name
			}
		case !l.Items && l.Now != "" && strings.Contains(strings.ToLower(l.Now), strings.ToLower(l.Label)):
			w = l.Now
		}
		if w != "" {
			a = append(a, w)
		}
	}
	return restart.AndWords(a)
}

func (u *UI) RestartWords(lacks []restart.Lack, who string) string {
	return restart.Sentence(lacks, who, func(id core.ID) string {
		acc, _ := u.state.Account(id)
		return acc.Name
	})
}

func (u *UI) restartNote(lacks []restart.Lack) string {
	const keeps = "A restart keeps the conversation."
	if len(lacks) == 1 && !lacks[0].Items {
		return keeps
	}
	if slices.ContainsFunc(lacks, func(l restart.Lack) bool { return strings.HasPrefix(l.Key, restart.KeyCommand) }) {
		return keeps
	}
	return "A restart gives it " + u.lackWords(lacks) + ", and keeps the conversation."
}

func (u *UI) RestartOfferBar(gtx layout.Context) layout.Dimensions {
	v := &u.restarts
	agents, space, ok := u.restartOfferAgents()
	if !ok || len(agents) == 0 {
		v.sheet = false
		return layout.Dimensions{}
	}
	key := offerKey(agents)
	if v.notNow.Clicked(gtx) {
		v.aside, v.sheet = key, false
	}
	if v.aside == key {
		return layout.Dimensions{}
	}
	if v.show.Clicked(gtx) && !v.sheet {
		v.sheet, v.ticks, v.kinds = true, nil, nil
	}
	var waiting int
	var lacks []restart.Lack
	for _, a := range agents {
		if a.pane.RestartNext == nil {
			waiting++
		}
		lacks = append(lacks, a.lacks...)
	}
	in := ""
	if space != "" {
		in = " in " + space
	}
	head := u.RestartWords(lacks, kit.Plural(len(agents), "agent", "agents")+in)
	line := map[bool]string{true: "A restart keeps its conversation.", false: "A restart keeps each one's conversation."}[len(agents) == 1]
	show := "Restart " + kit.Plural(waiting, "Agent", "Agents") + "…"
	if waiting == 1 {
		for _, a := range agents {
			if a.pane.RestartNext == nil {
				show = "Restart " + kit.CmpOr(u.PaneAgentName(a.pane), "the Agent") + "…"
			}
		}
	}
	if waiting == 0 {
		head = kit.Plural(len(agents), "agent restarts", "agents restart") + " as " + map[bool]string{true: "its turn ends", false: "their turns end"}[len(agents) == 1] + ": " + restart.Names(lacks)
		line, show = map[bool]string{true: "Its conversation resumes.", false: "Each one's conversation resumes."}[len(agents) == 1], "Show Which…"
	}
	foot := func(gtx layout.Context) layout.Dimensions {
		return kit.WordsThen(gtx, theme.Pad, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("restart-offer:head", u.Label(theme.FontUI, theme.TextSize, theme.Text, head).Layout)),
				layout.Rigid(u.Area("restart-offer:line", u.NoteColour(line, theme.TextDim))),
			)
		}, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if waiting == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &v.notNow, "btn:restart-offer-not-now", "Not Now", false)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.show, "btn:restart-offer-show", show, false)
				}),
			)
		})
	}
	return u.Area("restart-offer", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 16, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, foot)
			}),
			layout.Rigid(kit.Hline(theme.Border)),
		)
	})(gtx)
}

func (u *UI) restartOfferAgents() (agents []restartAgent, space string, ok bool) {
	d := u.dialog
	switch {
	case d.kind == uiview.DialogSpaceSettings:
		sp, found := u.state.Space(d.target)
		if !found {
			return nil, "", false
		}
		return u.restartOffer(sp), sp.Name, true
	}
	return nil, "", false
}

func offerKey(agents []restartAgent) string {
	var b strings.Builder
	for _, a := range agents {
		b.WriteString(string(a.pane.ID))
		for _, l := range a.lacks {
			b.WriteString("\x00" + l.Key + "=" + l.Now)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (u *UI) PaneRestartBar(pane core.Pane, ag core.Agent) (uiview.SlotView, bool) {
	lacks := u.RowLacks(pane)
	if pane.RestartNext == nil && len(lacks) == 0 {
		return uiview.SlotView{}, false
	}
	who := kit.CmpOr(ag.Name, "the agent")
	if pane.RestartNext != nil {
		v := u.RestartBar(pane)
		if len(lacks) > 0 {
			v.Text = u.RestartWords(lacks, who)
			v.TextID = "restart-bar:lacks"
			v.Note = "restarts when its turn ends · " + v.Note
		}
		return v, true
	}
	label := "Restart " + who
	if ag.InTurn() {
		label = windowview.RestartLaterLabel(1)
	}
	return uiview.SlotView{
		Strip: "restart-lacks:" + string(pane.ID), Accent: uiview.SbAmber(), Icon: u.icons.History, IconInk: uiview.SbAmber(),
		TextID: "restart-bar:lacks", Text: u.RestartWords(lacks, who), Ink: theme.Text,
		Note: u.restartNote(lacks),
		Actions: []uiview.StripAction{{Id: "btn:restart-lacks", Label: label,
			Tip: "Restarts " + who + " with " + u.lackWords(lacks) + ", after its turn if busy.",
			Do: func() {
				u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: true, From: core.RestartFromChange})
			}}},
	}, true
}

func (u *UI) RowLacks(pane core.Pane) []restart.Lack {
	lacks := restart.Restartable(u.PaneLacks(pane))
	for _, x := range u.McpReady(pane) {
		if !slices.ContainsFunc(lacks, func(l restart.Lack) bool { return l.Key == "mcp:"+x.Name }) {
			lacks = append(lacks, restart.Lack{Key: "mcp:" + x.Name, Label: x.Name, Keys: []string{"mcp.servers." + x.Name + ".through"}})
		}
	}
	return lacks
}

func (u *UI) ownServerAllowed(pane core.Pane, name string) bool {
	ag, _ := u.state.AgentForPane(pane.ID)
	return slices.ContainsFunc(u.state.MCP.Allowed, func(a core.MCPAllowed) bool {
		return a.Caller == pane.ID && a.Name == name && !a.At.Before(ag.StartedAt)
	})
}

func (u *UI) OwnRestart(pane core.Pane, lacks []restart.Lack) bool {
	ag, _ := u.state.AgentForPane(pane.ID)
	hist := u.state.SettingsHistory
	for i := len(hist) - 1; i >= 0; i-- {
		ch := hist[i]
		if ch.At.Before(ag.StartedAt) {
			break
		}
		if ch.Pane == pane.ID && lacksKey(lacks, ch.Key) {
			return true
		}
	}
	for _, l := range lacks {
		if name, ok := strings.CutPrefix(l.Key, "mcp:"); ok && u.ownServerAllowed(pane, name) {
			return true
		}
	}
	return false
}

func lacksKey(lacks []restart.Lack, key string) bool {
	for _, l := range lacks {
		for _, k := range l.Keys {
			if spacefile.MatchPath(k, key) || spacefile.MatchPath(key, k) {
				return true
			}
		}
	}
	return false
}

func (u *UI) RestartAsk(pane core.Pane, ag core.Agent) (asksheet.Ask, bool) {
	lacks := restart.Restartable(u.PaneLacks(pane))
	if pane.RestartNext != nil || len(lacks) == 0 {
		return asksheet.Ask{}, false
	}
	return u.restartSheet(restartSheetOf{id: "restart-ask:" + string(pane.ID), titleID: "restart-bar:lacks", yesID: restartLaterItem,
		agents: []restartAgent{u.restartAgentOf(pane, ag)}, chord: u.BarChord()}), true
}

func (u *UI) McpRestartAsk(pane core.Pane, ag core.Agent) (asksheet.Ask, bool) {
	ready := u.McpReady(pane)
	if pane.RestartNext != nil || !u.ownServerReady(pane, ready) {
		return asksheet.Ask{}, false
	}
	names := make([]string, 0, len(ready))
	for _, x := range ready {
		names = append(names, x.Name)
	}
	id := string(pane.ID)
	return u.restartSheet(restartSheetOf{id: "mcp-restart-ask:" + id, titleID: "mcp-restart:" + id, yesID: "btn:mcp-restart:" + id, noID: "btn:mcp-restart-not-now:" + id,
		agents: []restartAgent{u.restartAgentOf(pane, ag)}, gets: uiview.AndWords(names), chord: u.BarChord()}), true
}

func (u *UI) McpRestartAsks(pane core.Pane) (key string, ok bool) {
	ready := u.McpReady(pane)
	if pane.RestartNext != nil || !u.ownServerReady(pane, ready) {
		return "", false
	}
	names := make([]string, 0, len(ready))
	for _, x := range ready {
		names = append(names, x.Name+"@"+x.Hash)
	}
	return strings.Join(names, ","), true
}

func (u *UI) ownServerReady(pane core.Pane, ready []core.MCPServerUse) bool {
	return slices.ContainsFunc(ready, func(x core.MCPServerUse) bool { return u.ownServerAllowed(pane, x.Name) })
}

func (u *UI) McpRestartAnswer(pane core.Pane, p asksheet.Press) {
	if p.Kind == asksheet.PressNo {
		u.McpRestartNotNow(pane)
		u.WakeAt(u.now)
		return
	}
	u.RestartAnswer(pane, p)
}

func (u *UI) RestartAnswer(pane core.Pane, p asksheet.Press) {
	switch p.Kind {
	case asksheet.PressYes:
		ag, ok := u.state.AgentForPane(pane.ID)
		u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: !ok || !ag.InTurn(), From: core.RestartFromChange})
	case asksheet.PressOther:
		u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: true, From: core.RestartFromChange})
	}
}

func (u *UI) paneSandboxType(pane core.Pane) core.SandboxType {
	if sp, _, _, ok := u.state.Pane(pane.ID); ok {
		return sp.Sandbox.Type
	}
	return ""
}

func (u *UI) RestartLacksAction(pane core.Pane, ag core.Agent) (uiview.StripAction, bool) {
	lacks := restart.Restartable(u.PaneLacks(pane))
	if len(lacks) == 0 || pane.RestartNext != nil {
		return uiview.StripAction{}, false
	}
	label := "Restart"
	if ag.InTurn() {
		label = windowview.RestartLaterLabel(1)
	}
	who := kit.CmpOr(ag.Name, "the agent")
	return uiview.StripAction{Id: "btn:block-restart", Label: label, Primary: true,
		Tip: "Restarts " + who + " with " + u.lackWords(lacks) + " and resumes.",
		Do: func() {
			u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: true, From: core.RestartFromChange})
		}}, true
}

func restartPlace(a restartAgent) string {
	if a.space != "" {
		return a.space + " › " + a.wt.DisplayName()
	}
	return a.wt.DisplayName()
}
