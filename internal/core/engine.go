package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type EnginePhase string

const (
	EnginePhaseRunning    EnginePhase = ""
	EnginePhaseStopped    EnginePhase = "stopped"
	EnginePhaseStarting   EnginePhase = "starting"
	EnginePhaseDidntStart EnginePhase = "didnt-start"
	EnginePhaseBack       EnginePhase = "back"
	EnginePhaseWentOn     EnginePhase = "went-on"
)

const EngineStartWait = 60 * time.Second

const EngineStopsWindow = 10 * time.Minute

const (
	EngineAloneAsked  = "dont-start"
	EngineAloneSecond = "second"
	EngineAloneThird  = "third"
)

type EngineFact struct {
	Key         string         `json:"key"`
	Name        string         `json:"name"`
	App         string         `json:"app,omitempty"`
	RemEnv      ID             `json:"remoteEnvironment,omitempty"`
	Phase       EnginePhase    `json:"phase,omitempty"`
	StoppedAt   time.Time      `json:"stoppedAt,omitzero"`
	Restarted   bool           `json:"restarted,omitempty"`
	StartingAt  time.Time      `json:"startingAt,omitzero"`
	ByBento     bool           `json:"byBento,omitempty"`
	Error       string         `json:"error,omitempty"`
	BackAt      time.Time      `json:"backAt,omitzero"`
	Alone       string         `json:"alone,omitempty"`
	NoTyping    bool           `json:"noTyping,omitempty"`
	Total       int            `json:"total,omitempty"`
	WentOn      []ID           `json:"wentOn,omitempty"`
	Stops       []time.Time    `json:"stops,omitempty"`
	BentoStarts []time.Time    `json:"bentoStarts,omitempty"`
	Usual       time.Duration  `json:"usual,omitempty"`
	SeenTab     ID             `json:"-"`
	Silent      *EngineSilence `json:"-"`
}

func (f EngineFact) Down() bool {
	switch f.Phase {
	case EnginePhaseStopped, EnginePhaseStarting, EnginePhaseDidntStart:
		return true
	}
	return false
}

func (f EngineFact) OnThisMac() bool { return f.RemEnv == "" }

func (f EngineFact) CanStart() bool { return f.App != "" && f.OnThisMac() }

func RemEnvEngineKey(id ID) string { return "remenv:" + string(id) }

func RemEnvEngineName(name string) string { return "Docker on " + name }

func (s *State) Engine(key string) (EngineFact, bool) {
	for _, f := range s.Engines {
		if f.Key == key {
			return f, true
		}
	}
	return EngineFact{}, false
}

func (s *State) engine(key string) *EngineFact {
	for i := range s.Engines {
		if s.Engines[i].Key == key {
			return &s.Engines[i]
		}
	}
	return nil
}

func (s *State) EngineOfPane(paneID ID) (EngineFact, bool) {
	p := s.spacePane(paneID)
	if p == nil || p.EngineWait == "" {
		return EngineFact{}, false
	}
	return s.Engine(p.EngineWait)
}

func (s *State) StoppedWith(ag *Agent) (EngineFact, bool) {
	if ag == nil {
		return EngineFact{}, false
	}
	return s.EngineOfPane(ag.PaneID)
}

func (s *State) EngineFaint(ag *Agent) bool {
	_, ok := s.StoppedWith(ag)
	return ok && ag.Status != Interrupted
}

func (s *State) paneEngineWaits(paneID ID) bool {
	p := s.pane(paneID)
	return p != nil && p.EngineWait != ""
}

func (s *State) EngineWaiting(key string) (agents, shells []ID) {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.EngineWait != key {
						continue
					}
					if p.Kind == PaneAgent {
						agents = append(agents, p.ID)
					} else {
						shells = append(shells, p.ID)
					}
				}
			}
		}
	}
	return agents, shells
}

type EngineSeen struct {
	Key, Name, App string
	RemEnv         ID
}

type EngineStopped struct {
	Key, Name, App string
	RemEnv         ID
	At             time.Time
	Restarted      bool
	ByRestart      bool
	PaneIDs        []ID
}

type EngineDidntStart struct {
	Key   string
	Error string
}

type EngineRunsAgain struct {
	Key string
	At  time.Time
}

type StartEngine struct{ Key string }

type DontStartEngine struct{ Key string }

type OpenEngineApp struct{ Key string }

type DismissEngineLine struct{ Key string }

type EnginePaneBack struct{ PaneID ID }

type InterruptEngineAgents struct{ Key string }

func (EngineSeen) isCommand()            {}
func (EngineStopped) isCommand()         {}
func (EngineDidntStart) isCommand()      {}
func (EngineRunsAgain) isCommand()       {}
func (StartEngine) isCommand()           {}
func (DontStartEngine) isCommand()       {}
func (OpenEngineApp) isCommand()         {}
func (DismissEngineLine) isCommand()     {}
func (InterruptEngineAgents) isCommand() {}
func (EnginePaneBack) isCommand()        {}

type EnginesChanged struct{}

type EngineStartAsked struct {
	Key, App string
	ByBento  bool
}

type EngineCheckAsked struct{ Key string }

type EngineOpenAsked struct{ Key, App string }

type EngineBackAsked struct {
	Key     string
	PaneIDs []ID
}

type EngineRang struct{ Key, Title, Body string }

type EngineLogged struct {
	Event, Key, Name, Detail string
}

type EngineInterruptAsked struct{ AgentIDs []ID }

func (EnginesChanged) isEvent()       {}
func (EngineStartAsked) isEvent()     {}
func (EngineCheckAsked) isEvent()     {}
func (EngineOpenAsked) isEvent()      {}
func (EngineBackAsked) isEvent()      {}
func (EngineRang) isEvent()           {}
func (EngineLogged) isEvent()         {}
func (EngineInterruptAsked) isEvent() {}

func EngineNoticeKind(key string) string { return "engine:" + key }

func (a *applier) applyEngine(cmd Command) error {
	switch c := cmd.(type) {
	case EngineSeen:
		f := a.s.engine(c.Key)
		if f == nil {
			a.s.Engines = append(a.s.Engines, EngineFact{Key: c.Key, Name: c.Name, App: c.App, RemEnv: c.RemEnv})
			return nil
		}
		if c.Name != "" {
			f.Name = c.Name
		}
		f.App, f.RemEnv = c.App, c.RemEnv
		return nil
	case EngineStopped:
		return a.engineStopped(c)
	case EngineDidntStart:
		f := a.s.engine(c.Key)
		if f == nil || f.Phase != EnginePhaseStarting {
			return nil
		}
		f.Phase, f.Error = EnginePhaseDidntStart, strings.TrimSpace(c.Error)
		a.engineSaid(f)
		return nil
	case EngineRunsAgain:
		return a.engineRunsAgain(c)
	case StartEngine:
		f := a.s.engine(c.Key)
		if f == nil || !f.Down() {
			return ValidationError{"that engine runs: there is nothing to start"}
		}
		if !f.CanStart() {
			a.emit(EngineCheckAsked{Key: f.Key})
			return nil
		}
		if f.Phase == EnginePhaseStarting {
			return nil
		}
		f.Phase, f.StartingAt, f.ByBento, f.Error, f.Alone = EnginePhaseStarting, a.now, false, "", ""
		a.emit(EngineStartAsked{Key: f.Key, App: f.App})
		a.emit(EngineLogged{Event: "engine-start", Key: f.Key, Name: f.Name, Detail: "Start " + f.Name})
		a.engineSaid(f)
		return nil
	case DontStartEngine:
		f := a.s.engine(c.Key)
		if f == nil || !f.Down() {
			return ValidationError{"that engine runs: there is nothing to leave alone"}
		}
		f.Alone = EngineAloneAsked
		if f.Phase == EnginePhaseStarting {
			f.Phase = EnginePhaseStopped
		}
		a.engineSaid(f)
		return nil
	case OpenEngineApp:
		f := a.s.engine(c.Key)
		if f == nil || !f.CanStart() {
			return ValidationError{"bento can't open that engine"}
		}
		a.emit(EngineOpenAsked{Key: f.Key, App: f.App})
		return nil
	case DismissEngineLine:
		f := a.s.engine(c.Key)
		if f == nil || f.Phase != EnginePhaseWentOn {
			return nil
		}
		a.engineQuiet(f)
		return nil
	case EnginePaneBack:
		a.engineLetGo(c.PaneID)
		return nil
	case InterruptEngineAgents:
		f := a.s.engine(c.Key)
		if f == nil {
			return NotFoundError{"engine", ID(c.Key)}
		}
		var ids []ID
		for _, id := range f.WentOn {
			if ag := a.s.agent(id); ag != nil && (ag.Status == Working || ag.Resuming) {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			a.emit(EngineInterruptAsked{AgentIDs: ids})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) engineStopped(c EngineStopped) error {
	f := a.s.engine(c.Key)
	if f == nil {
		a.s.Engines = append(a.s.Engines, EngineFact{Key: c.Key})
		f = &a.s.Engines[len(a.s.Engines)-1]
	}
	if c.Name != "" {
		f.Name = c.Name
	}
	if c.App != "" || c.RemEnv != "" {
		f.App, f.RemEnv = c.App, c.RemEnv
	}
	var panes []ID
	for _, id := range c.PaneIDs {
		if a.s.pane(id) != nil && !slices.Contains(panes, id) {
			panes = append(panes, id)
		}
	}
	a.engineQuietSilence(f)
	if f.Down() {
		a.engineMark(f, panes)
		a.engineSaid(f)
		return nil
	}
	if f.Phase == EnginePhaseBack || f.Phase == EnginePhaseWentOn {
		waiting, shells := a.s.EngineWaiting(f.Key)
		for _, id := range append(waiting, shells...) {
			if !slices.Contains(panes, id) {
				panes = append(panes, id)
			}
		}
	}
	if len(panes) == 0 {
		a.engineQuiet(f)
		return nil
	}
	a.dropEngineNotice(f.Key)
	f.Stops = append(recentTimes(f.Stops, a.now), a.now)
	f.BentoStarts = recentTimes(f.BentoStarts, a.now)
	f.Phase, f.StoppedAt, f.Restarted, f.Error, f.Alone, f.NoTyping = EnginePhaseStopped, c.At, c.Restarted, "", "", false
	f.StartingAt, f.ByBento, f.BackAt, f.Total, f.WentOn = time.Time{}, false, time.Time{}, 0, nil
	switch {
	case c.ByRestart:
	case len(f.Stops) >= 3:
		f.Alone, f.NoTyping = EngineAloneThird, true
	case len(f.BentoStarts) > 0:
		f.Alone = EngineAloneSecond
	}
	a.engineMark(f, panes)
	switch {
	case c.ByRestart:
		f.Phase, f.StartingAt, f.ByBento = EnginePhaseStarting, a.now, false
		a.emit(EngineStartAsked{Key: f.Key, App: f.App})
	case f.CanStart() && f.Alone == "":
		f.Phase, f.StartingAt, f.ByBento = EnginePhaseStarting, a.now, true
		f.BentoStarts = append(f.BentoStarts, a.now)
		a.emit(EngineStartAsked{Key: f.Key, App: f.App, ByBento: true})
	}
	title, lines := a.s.EngineLineWords(*f, a.now)
	if !c.ByRestart {
		a.emit(EngineRang{Key: f.Key, Title: title, Body: strings.Join(lines, "\n")})
	}
	a.emit(EngineLogged{Event: "engine-stopped", Key: f.Key, Name: f.Name, Detail: title + " · " + strings.Join(lines, " · ")})
	if f.Phase == EnginePhaseStarting {
		a.emit(EngineLogged{Event: "engine-start", Key: f.Key, Name: f.Name, Detail: "bento starts " + f.Name})
	}
	a.engineSaid(f)
	return nil
}

func recentTimes(ts []time.Time, now time.Time) []time.Time {
	return slices.DeleteFunc(slices.Clone(ts), func(t time.Time) bool { return now.Sub(t) >= EngineStopsWindow })
}

func (a *applier) engineMark(f *EngineFact, panes []ID) {
	for _, id := range panes {
		p := a.s.pane(id)
		if p == nil {
			continue
		}
		p.EngineWait = f.Key
		a.emit(PaneChanged{id})
		ag := a.s.agentByPane(id)
		if ag == nil {
			continue
		}
		ag.Ready, ag.Running, ag.Shells, ag.ShellCommands, ag.Subagents, ag.SubagentList, ag.Calls = false, nil, 0, nil, 0, nil, nil
		if ag.Status == Working || ag.Status == Blocked || ag.Status == Interrupted && ag.CutByEngine != "" {
			cmd := ag.Command
			if ag.Status != Interrupted {
				a.interrupt(ag, f.Name+" stopped while it worked")
			}
			ag.CutByHelper, ag.CutReply, ag.Resuming = false, false, false
			ag.CutByEngine = f.Name
			a.dropResumeWake(ag)
			if cmd != "" {
				ag.CutCommand = cmd
			}
			if f.NoTyping {
				n := len(ag.Outbox)
				ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool { return it.Resume })
				if len(ag.Outbox) != n {
					a.emit(OutboxChanged{ag.ID})
				}
			}
			a.emit(PaneChanged{id})
		}
	}
}

func (a *applier) engineRunsAgain(c EngineRunsAgain) error {
	f := a.s.engine(c.Key)
	if f == nil || !f.Down() {
		return nil
	}
	at := c.At
	if at.IsZero() {
		at = a.now
	}
	if f.ByBento && !f.StartingAt.IsZero() && at.After(f.StartingAt) {
		f.Usual = at.Sub(f.StartingAt).Round(time.Second)
	}
	f.Phase, f.BackAt, f.StartingAt, f.Error = EnginePhaseBack, at, time.Time{}, ""
	a.dropEngineNotice(f.Key)
	agents, _ := a.s.EngineWaiting(f.Key)
	order := a.s.engineOrder(agents)
	f.Total = len(order)
	a.emit(EngineLogged{Event: "engine-back", Key: f.Key, Name: f.Name, Detail: fmt.Sprintf("%s runs again · %d agents come back", f.Name, len(order))})
	if len(order) == 0 {
		a.engineDone(f)
		return nil
	}
	for _, id := range order {
		if ag := a.s.agentByPane(id); ag != nil && ag.Status == Interrupted && ag.CutByEngine != "" && !f.NoTyping && !ag.Resuming {
			a.resumeAgent(ag, true)
			ag.Resuming = false
		}
	}
	a.emit(EngineBackAsked{Key: f.Key, PaneIDs: order})
	a.engineSaid(f)
	return nil
}

func (s *State) engineOrder(panes []ID) []ID {
	shown := s.ShownTab()
	rank := func(id ID) int {
		ag, _ := s.AgentForPane(id)
		switch {
		case ag.TabID == shown && shown != "":
			return 0
		case ag.CutByEngine != "":
			return 1
		}
		return 2
	}
	out := slices.Clone(panes)
	slices.SortStableFunc(out, func(x, y ID) int {
		if d := rank(x) - rank(y); d != 0 {
			return d
		}
		ax, _ := s.AgentForPane(x)
		ay, _ := s.AgentForPane(y)
		return ay.OrderAt().Compare(ax.OrderAt())
	})
	return out
}

func (a *applier) engineAgentUp(ag *Agent) {
	p := a.s.pane(ag.PaneID)
	if p == nil || p.EngineWait == "" {
		return
	}
	f := a.s.engine(p.EngineWait)
	p.EngineWait = ""
	a.emit(PaneChanged{p.ID})
	if f == nil {
		return
	}
	if f.Down() {
		a.engineSaid(f)
		return
	}
	a.noteAgent(ag, EngineNote(*f, ag.CutCommand), "", a.now)
	cut := ag.Status == Interrupted && ag.CutByEngine != ""
	if cut && !f.NoTyping {
		a.resumeInterrupted(ag.ID, false)
		if !slices.Contains(f.WentOn, ag.ID) {
			f.WentOn = append(f.WentOn, ag.ID)
		}
	}
	ag.CutCommand = ""
	a.emit(EngineLogged{Event: "agent-back", Key: f.Key, Name: f.Name, Detail: a.s.agentTitle(ag)})
	a.engineCheckDone(f)
}

func (a *applier) engineLetGo(paneID ID) {
	p := a.s.pane(paneID)
	if p == nil || p.EngineWait == "" {
		return
	}
	f := a.s.engine(p.EngineWait)
	p.EngineWait = ""
	a.emit(PaneChanged{paneID})
	if f != nil {
		a.engineCheckDone(f)
	}
}

func (a *applier) engineCheckDone(f *EngineFact) {
	agents, _ := a.s.EngineWaiting(f.Key)
	if f.Phase != EnginePhaseBack || len(agents) > 0 {
		if f.Down() && len(agents) == 0 {
			if _, shells := a.s.EngineWaiting(f.Key); len(shells) == 0 {
				a.engineQuiet(f)
				return
			}
		}
		a.engineSaid(f)
		return
	}
	a.engineDone(f)
}

func (a *applier) engineDone(f *EngineFact) {
	if len(f.WentOn) > 0 {
		f.Phase, f.SeenTab = EnginePhaseWentOn, a.s.ShownTab()
		a.engineSaid(f)
		return
	}
	a.engineQuiet(f)
}

func (a *applier) engineQuiet(f *EngineFact) {
	f.Phase, f.WentOn, f.Total, f.Error = EnginePhaseRunning, nil, 0, ""
	a.dropEngineNotice(f.Key)
	a.emit(EnginesChanged{})
}

func (a *applier) engineSaid(f *EngineFact) {
	a.emit(EnginesChanged{})
	if a.s.agentsWindowOpen() {
		a.dropEngineNotice(f.Key)
		return
	}
	a.engineNotice(f)
}

func (a *applier) engineNotice(f *EngineFact) {
	line, ok := a.s.EngineLineOf(f.Key, a.now)
	if !ok {
		a.dropEngineNotice(f.Key)
		return
	}
	kind := EngineNoticeKind(f.Key)
	n := Notice{Kind: kind, Title: line.Title, Body: strings.Join(line.Lines, " · ")}
	if line.Error != "" {
		n.Body += " · " + line.Error
	}
	for _, act := range line.Actions {
		n.Actions = append(n.Actions, NoticeAction{Label: act.Label, Cmd: act.Cmd, Plain: !act.Primary})
	}
	if i := slices.IndexFunc(a.s.Notices, func(o Notice) bool { return o.Kind == kind }); i >= 0 {
		n.ID = a.s.Notices[i].ID
		a.s.Notices[i] = n
	} else {
		n.ID = a.s.newID("notice")
		a.s.Notices = append(a.s.Notices, n)
	}
	a.emit(NoticesChanged{})
}

func (a *applier) dropEngineNotice(key string) {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == EngineNoticeKind(key) })
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) enginesWindowShown(open bool) {
	for i := range a.s.Engines {
		f := &a.s.Engines[i]
		if open || f.Phase == EnginePhaseRunning && f.Silent == nil {
			a.dropEngineNotice(f.Key)
			continue
		}
		a.engineNotice(f)
	}
}

func (a *applier) settleEngines() {
	busy := false
	for _, f := range a.s.Engines {
		if f.Phase != EnginePhaseRunning {
			busy = true
			break
		}
	}
	if !busy {
		return
	}
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if !ag.Asleep {
			continue
		}
		if p := a.s.pane(ag.PaneID); p != nil && p.EngineWait != "" {
			p.EngineWait = ""
			a.emit(PaneChanged{p.ID})
		}
	}
	for i := range a.s.Engines {
		f := &a.s.Engines[i]
		switch {
		case f.Phase == EnginePhaseBack:
			if agents, _ := a.s.EngineWaiting(f.Key); len(agents) == 0 {
				a.engineDone(f)
			}
		case f.Down():
			if agents, shells := a.s.EngineWaiting(f.Key); len(agents)+len(shells) == 0 {
				a.engineQuiet(f)
			}
		}
	}
	a.engineLooked()
}

func (a *applier) engineLooked() {
	shown := a.s.ShownTab()
	for i := range a.s.Engines {
		f := &a.s.Engines[i]
		if f.Phase != EnginePhaseWentOn || shown == f.SeenTab {
			continue
		}
		f.SeenTab = shown
		for _, id := range f.WentOn {
			if ag := a.s.agent(id); ag != nil && ag.TabID == shown {
				a.engineQuiet(f)
				break
			}
		}
	}
}

type EngineLine struct {
	Key                         string
	Title                       string
	Lines                       []string
	Error                       string
	Amber, Busy, WentOn, Silent bool
	Actions                     []EngineAction
	Hover                       string
	Ticks                       bool
}

type EngineAction struct {
	ID, Label string
	Primary   bool
	Cmd       Command
}

func (s *State) EngineLines(now time.Time) []EngineLine {
	var out []EngineLine
	for _, f := range s.Engines {
		if l, ok := s.EngineLineOf(f.Key, now); ok {
			out = append(out, l)
		}
	}
	return out
}

func (s *State) EngineLineOf(key string, now time.Time) (EngineLine, bool) {
	f, ok := s.Engine(key)
	if ok && !f.Down() && f.Silent != nil {
		return s.engineSilentLine(f, now), true
	}
	if !ok || f.Phase == EnginePhaseRunning {
		return EngineLine{}, false
	}
	title, lines := s.EngineLineWords(f, now)
	l := EngineLine{Key: key, Title: title, Lines: lines}
	start := EngineAction{ID: "engine-start", Label: "Start " + f.Name, Primary: true, Cmd: StartEngine{Key: key}}
	try := EngineAction{ID: "engine-try-again", Label: "Try Again", Primary: true, Cmd: StartEngine{Key: key}}
	switch f.Phase {
	case EnginePhaseStarting:
		l.Busy = true
		l.Actions = []EngineAction{{ID: "engine-dont-start", Label: "Don't Start", Cmd: DontStartEngine{Key: key}}}
	case EnginePhaseStopped:
		if f.CanStart() {
			l.Actions = []EngineAction{start}
		} else {
			l.Actions = []EngineAction{try}
		}
	case EnginePhaseDidntStart:
		l.Amber, l.Error = true, f.Error
		l.Actions = []EngineAction{try}
		if f.CanStart() {
			l.Actions = append(l.Actions, EngineAction{ID: "engine-open", Label: "Open " + f.Name, Cmd: OpenEngineApp{Key: key}})
		}
	case EnginePhaseBack:
		l.Busy = true
	case EnginePhaseWentOn:
		l.WentOn = true
		l.Actions = []EngineAction{{ID: "engine-interrupt-all", Label: "Interrupt All", Cmd: InterruptEngineAgents{Key: key}}}
	}
	return l, true
}

func (s *State) EngineLineWords(f EngineFact, now time.Time) (string, []string) {
	agents, shells := s.EngineWaiting(f.Key)
	waits := EngineWaitWords(len(agents), len(shells))
	if !f.CanStart() && f.OnThisMac() && waits != "" {
		waits += " · they come back when it runs"
	}
	switch f.Phase {
	case EnginePhaseStarting:
		var lines []string
		lines = append(lines, EngineStartingWords(now.Sub(f.StartingAt), f.Usual))
		if waits != "" {
			lines = append(lines, waits)
		}
		return EngineStoppedTitle(f), lines
	case EnginePhaseStopped:
		var lines []string
		if waits != "" {
			lines = append(lines, waits)
		}
		if f.Alone == EngineAloneThird {
			lines = append(lines, "third stop in 10 minutes: bento starts and types nothing by itself")
		}
		return EngineStoppedTitle(f), lines
	case EnginePhaseDidntStart:
		var lines []string
		if waits != "" {
			lines = append(lines, waits)
		}
		return f.Name + " didn't start", lines
	case EnginePhaseBack:
		back := f.Total - len(agents)
		return f.Name + " is back", []string{fmt.Sprintf("starting %s · %d of %d", pluralWord(f.Total, "agent", "agents"), back, f.Total)}
	case EnginePhaseWentOn:
		return pluralWord(len(f.WentOn), "agent", "agents") + " went on", nil
	}
	return "", nil
}

func EngineStoppedTitle(f EngineFact) string {
	switch {
	case f.StoppedAt.IsZero():
		return f.Name + " isn't running"
	case f.Restarted:
		return f.Name + " restarted at " + EngineStopClock(f)
	}
	return f.Name + " stopped at " + EngineStopClock(f)
}

func EngineStopClock(f EngineFact) string {
	t := f.StoppedAt.Local()
	for _, at := range f.Stops {
		at = at.Local()
		if !at.Equal(t) && at.Truncate(time.Minute).Equal(t.Truncate(time.Minute)) {
			return t.Format("15:04:05")
		}
	}
	return t.Format("15:04")
}

func EngineWaitWords(agents, shells int) string {
	if agents+shells == 0 {
		return ""
	}
	if agents+shells == 1 {
		return keptCount(agents, shells) + " waits for it"
	}
	return keptCount(agents, shells) + " wait for it"
}

func EngineStartingWords(took, usual time.Duration) string {
	took = max(took, 0)
	s := fmt.Sprintf("starting it again… %d:%02d", int(took/time.Minute), int(took%time.Minute/time.Second))
	var began time.Time
	began = began.Add(time.Hour)
	if when := WaitWhen(StepWait{Since: began, Typical: usual}, began.Add(took)); when != "" {
		s += " · " + when
	}
	return s
}

func EngineTabBarWords(f EngineFact, program string, agent bool) string {
	head := EngineStoppedTitle(f)
	switch {
	case f.Phase == EnginePhaseBack:
		head = f.Name + " is back"
	case f.Phase == EnginePhaseDidntStart && !f.StoppedAt.IsZero():
		head = f.Name + " stopped at " + EngineStopClock(f)
	}
	if !agent {
		return head + " · " + program + " starts again when you restart it; its command is not run again"
	}
	if f.Phase == EnginePhaseBack {
		return head + " · " + program + " starts again with its conversation in its turn"
	}
	return head + " · " + program + " comes back with its conversation when it runs"
}

func EngineTabNote(f EngineFact) string {
	if f.RemEnv != "" {
		return "Waits for Docker"
	}
	return "Waits for " + f.Name
}

func EngineHover(f EngineFact) string {
	if f.StoppedAt.IsZero() {
		return "Waits for " + f.Name + ", which isn't running"
	}
	return "Stopped with " + f.Name + " at " + EngineStopClock(f)
}

func EngineNote(f EngineFact, command string) string {
	when := ""
	if !f.StoppedAt.IsZero() {
		when = " at " + EngineStopClock(f)
	}
	verb := "stopped"
	if f.Restarted {
		verb = "restarted"
	}
	note := f.Name + ", which ran your sandbox, " + verb + when + " and runs again."
	if cmd := strings.TrimSpace(command); cmd != "" {
		return note + " Your command `" + cmd + "` was cut; background jobs and anything outside the worktree's files are gone."
	}
	return note + " Background jobs and anything outside the worktree's files are gone."
}

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
