package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const restartAskEvery = 30 * time.Second

const restartSettles = 5 * time.Second

type restartViews struct {
	asked          map[string]time.Time
	lines          map[string][]core.CommandLine
	mcpOn, mcpSeen bool
	frame          time.Time
	lacks          map[core.ID][]restart.Lack
	which          bool
	all            widget.Clickable
	show           widget.Clickable
	each           map[core.ID]*widget.Clickable
	cancel         map[core.ID]*widget.Clickable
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

func (u *UI) paneLacks(p core.Pane) []restart.Lack {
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
			lacks = restart.Diff(had, restart.Now(u.state, sp, wt, p, had, u.restartRead(sp, p, had)))
		}
	}
	v.lacks[p.ID] = lacks
	return lacks
}

func (u *UI) restartRead(sp core.Space, p core.Pane, had core.StartRecord) restart.Read {
	r := restart.Read{Usual: u.state.Sandboxing.UsualNetwork}
	if u.spaceConfig != nil && sp.Path != "" {
		cfg := u.spaceConfigOf(sp, u.now)
		if c, ok := u.spaceCfgCache[sp.Path]; ok && !c.at.IsZero() && cfg.Agent.Command != "" {
			r.Kind = u.state.AgentTypeOf(cfg.Agent.Command)
			r.Dir, r.DirRead = cfg.Agent.Dir, true
		}
	}
	if ag, ok := u.state.AgentForPane(p.ID); ok && u.now.Sub(ag.StartedAt) < restartSettles {
		u.wakeAt(ag.StartedAt.Add(restartSettles))
		return r
	}
	r.Command = u.restartCommand(sp, had.Kind)
	if u.mcpSrc != nil {
		if plan, ok := u.mcpPlan(sp.ID); ok {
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
	if on := u.beta(core.BetaMCP); !v.mcpSeen || v.mcpOn != on {
		v.mcpOn, v.mcpSeen = on, true
		clear(v.asked)
	}
	if u.settingsOpen() || u.now.Sub(v.asked[key]) > restartAskEvery || u.spaceJustStarted(sp) {
		if lines, ok := u.newAgentCommand(sp.ID, kind, core.CommandInputs{}); ok {
			v.lines[key] = lines
		}
		if u.mcpSrc != nil {
			if _, ok := u.mcpPlan(sp.ID); !ok || u.now.Sub(v.asked[key]) > restartAskEvery {
				u.mcpSrc.RefreshMCPSpacePlan(sp.ID)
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
				lacks := restart.Restartable(u.paneLacks(p))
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

func (u *UI) restartOfferAll() []restartAgent {
	var out []restartAgent
	for _, sp := range u.state.Spaces {
		for _, a := range u.restartOffer(sp) {
			a.space = sp.Name
			out = append(out, a)
		}
	}
	return out
}

func restartChanges(agents []restartAgent) int {
	var keys []string
	for _, a := range agents {
		for _, l := range a.lacks {
			if !slices.Contains(keys, l.Key) {
				keys = append(keys, l.Key)
			}
		}
	}
	return len(keys)
}

func restartCostWords(sp core.Space, agents []restartAgent) string {
	return restartCostIn(sp.Sandbox.Type, agents)
}

func (u *UI) restartCostAll(agents []restartAgent) string {
	var types []core.SandboxType
	for _, a := range agents {
		if sp, _, _, ok := u.state.Pane(a.pane.ID); ok && !slices.Contains(types, sp.Sandbox.Type) {
			types = append(types, sp.Sandbox.Type)
		}
	}
	if len(types) == 1 {
		return restartCostIn(types[0], agents)
	}
	return "a restart starts each agent again: in Docker or the Private VM a new container, where what sudo installed and servers it started go; each conversation resumes"
}

func restartCostIn(t core.SandboxType, agents []restartAgent) string {
	lacks := func(key string) bool {
		return slices.ContainsFunc(agents, func(a restartAgent) bool {
			return slices.ContainsFunc(a.lacks, func(l restart.Lack) bool { return l.Key == key })
		})
	}
	var s string
	switch t {
	case core.SandboxDocker:
		s = "in Docker a restart is a new container: what sudo installed and servers it started go"
	case core.SandboxVM:
		s = "in the Private VM a restart is a new container: what sudo installed and servers it started go"
		if lacks("sandbox:The Private VM's size") {
			s += "; the VM restarts for its new size, and every agent in it with it"
		}
	case core.SandboxMac:
		s = "in the Mac sandbox a restart starts the agent again: what it started in its terminal stops"
	default:
		s = "a restart starts the agent again: what it started in its terminal stops"
	}
	if lacks("sandbox:Image") {
		s += "; the image is built again first"
	}
	return s + "; each conversation resumes"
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
		case l.Now != "" && strings.Contains(strings.ToLower(l.Now), strings.ToLower(l.Label)):
			w = l.Now
		}
		a = append(a, w)
	}
	return joinNonEmpty(", ", a...)
}

func (u *UI) restartOfferBar(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	var agents []restartAgent
	var cost string
	switch {
	case d.kind == dialogSpaceSettings:
		sp, ok := u.state.Space(d.target)
		if !ok {
			return layout.Dimensions{}
		}
		agents = u.restartOffer(sp)
		cost = restartCostWords(sp, agents)
	case d.kind == dialogSettings && u.settings.page == pageBeta:
		agents = u.restartOfferAll()
		cost = u.restartCostAll(agents)
	default:
		return layout.Dimensions{}
	}
	v := &u.restarts
	if len(agents) == 0 {
		v.which = false
		return layout.Dimensions{}
	}
	var waiting, panes []core.ID
	for _, a := range agents {
		panes = append(panes, a.pane.ID)
		if a.pane.RestartNext == nil {
			waiting = append(waiting, a.pane.ID)
		}
		if clickOf(&v.each, a.pane.ID).Clicked(gtx) {
			u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{a.pane.ID}, Later: true})
		}
		if clickOf(&v.cancel, a.pane.ID).Clicked(gtx) {
			u.sink.Push(core.CancelRestart{PaneID: a.pane.ID})
		}
	}
	if v.show.Clicked(gtx) {
		v.which = !v.which
	}
	if v.all.Clicked(gtx) && len(waiting) > 0 {
		u.sink.Push(core.RestartAgents{PaneIDs: waiting, Later: true})
	}
	n := restartChanges(agents)
	head := plural(n, "change needs", "changes need") + " a restart · " + plural(len(agents), "running agent", "running agents")
	if len(waiting) == 0 {
		head = plural(n, "change", "changes") + " · " + plural(len(agents), "agent restarts", "agents restart") + " as " + map[bool]string{true: "its turn ends", false: "their turns end"}[len(agents) == 1]
	}
	show := "Show Which"
	if v.which {
		show = "Hide Which"
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, sbAmber(), "◆ ").Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.area("restart-offer:head", u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, head).Layout)),
					layout.Rigid(u.area("restart-offer:cost", u.noteColour(cost, theme.TextDim))),
				)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quietLink(gtx, &v.show, "btn:restart-offer-show", show)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(waiting) == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.smallButton(gtx, &v.all, "btn:restart-offer-all", restartLaterLabel(len(waiting)), true)
				})
			}),
		)
	}
	children := []layout.FlexChild{layout.Rigid(line)}
	if v.which {
		children = append(children, vspace(8), layout.Rigid(u.area("restart-offer:which", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Which agents lack what, and when each restarts").Layout)))
		for _, a := range agents {
			children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.restartOfferRow(gtx, a)
			}))
		}
	}
	return layout.Inset{Left: 16, Right: 24, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.area("restart-offer", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(theme.Radius))
					u.strokeRoundRect(gtx, gtx.Constraints.Min, sbAmber(), gtx.Dp(theme.Radius))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
					})
				},
			)
		})(gtx)
	})
}

func (u *UI) restartOfferRow(gtx layout.Context, a restartAgent) layout.Dimensions {
	v := &u.restarts
	id := string(a.pane.ID)
	cell := func(w int, ink colour, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = min(gtx.Dp(unitDp(w)), gtx.Constraints.Max.X)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	}
	return u.area("restart-offer:agent:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			hspace(16),
			cell(200, theme.Text, cmpOr(u.paneAgentName(a.pane), "agent")+" · "+restartPlace(a)),
			cell(96, theme.TextDim, agentDoing(a.ag)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				words := u.lackWords(a.lacks)
				if n := len(a.lacks); n > 3 {
					words = u.lackWords(a.lacks[:3]) + " and " + itoa(n-3) + " more"
				}
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "lacks "+words)
				l.MaxLines = 1
				return u.area("restart-offer:lacks:"+id, l.Layout)(gtx)
			}),
			hspace(theme.Pad),
			cell(170, theme.TextDim, restartWhen(a)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.pane.RestartNext != nil {
					return u.quietLink(gtx, clickOf(&v.cancel, a.pane.ID), "btn:restart-offer-cancel:"+id, "Cancel")
				}
				return u.smallButton(gtx, clickOf(&v.each, a.pane.ID), "btn:restart-offer:"+id, "Restart", false)
			}),
		)
	})(gtx)
}

func (u *UI) paneRestartBar(pane core.Pane, ag core.Agent) (slotView, bool) {
	lacks := restart.Restartable(u.paneLacks(pane))
	if pane.RestartNext == nil && len(lacks) == 0 {
		return slotView{}, false
	}
	if pane.RestartNext != nil {
		v := u.restartBar(pane)
		if len(lacks) > 0 {
			v.text = "Lacks " + restart.Names(lacks)
			v.textID = "restart-bar:lacks"
			v.note = "restarts when its turn ends · " + v.note
		}
		return v, true
	}
	label := "Restart"
	if ag.InTurn() {
		label = restartLaterLabel(1)
	}
	who := cmpOr(ag.Name, "the agent")
	return slotView{
		strip: "restart-lacks:" + string(pane.ID), accent: sbAmber(), icon: u.icons.history, iconInk: sbAmber(),
		textID: "restart-bar:lacks", text: "Lacks " + restart.Names(lacks), ink: theme.Text,
		note: "changed since " + who + " started · a restart resumes the conversation",
		actions: []stripAction{{id: "btn:restart-lacks", label: label,
			tip: "Restarts " + who + " with " + u.lackWords(lacks) + "; at its prompt at once, in a turn when it ends, waiting for you once you answer.",
			do:  func() { u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: true}) }}},
	}, true
}

func (u *UI) restartLacksAction(pane core.Pane, ag core.Agent) (stripAction, bool) {
	lacks := restart.Restartable(u.paneLacks(pane))
	if len(lacks) == 0 || pane.RestartNext != nil {
		return stripAction{}, false
	}
	label := "Restart"
	if ag.InTurn() {
		label = restartLaterLabel(1)
	}
	who := cmpOr(ag.Name, "the agent")
	return stripAction{id: "btn:block-restart", label: label, primary: true,
		tip: "Restarts " + who + " with " + u.lackWords(lacks) + "; the conversation resumes.",
		do:  func() { u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: true}) }}, true
}

func restartPlace(a restartAgent) string {
	if a.space != "" {
		return a.space + " › " + a.wt.DisplayName()
	}
	return a.wt.DisplayName()
}
