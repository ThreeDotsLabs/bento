package core

import (
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type RollingRestart struct {
	Place      ID             `json:"place,omitempty"`
	Version    semver.Version `json:"version"`
	Words      string         `json:"words,omitempty"`
	Gets       string         `json:"gets,omitempty"`
	Without    string         `json:"without,omitempty"`
	MCP        bool           `json:"mcp,omitempty"`
	StartedAt  time.Time      `json:"startedAt"`
	Waiting    []ID           `json:"waiting,omitempty"`
	Done       []RollingDone  `json:"done,omitempty"`
	Told       []ID           `json:"told,omitempty"`
	EndTold    bool           `json:"endTold,omitempty"`
	Restarting []ID           `json:"restarting,omitempty"`
	AllAsked   bool           `json:"allAsked,omitempty"`
	Retried    []ID           `json:"retried,omitempty"`
	Shown      int            `json:"shown,omitempty"`
	Since      []RollingDone  `json:"since,omitempty"`
	Slow       []ID           `json:"slow,omitempty"`
}

type RollingDone struct {
	PaneID ID        `json:"paneId"`
	At     time.Time `json:"at"`
}

type RollWait uint8

const (
	RollsNow RollWait = iota
	RollWaitsTurn
	RollWaitsAnswer
	RollWaitsProgram
	RollWaitsStart
	RollWaitsWork
	RollWaitsUnsent
	RollWaitsReach
	RollCant
	RollDidntStart
	RollWaitsQueue
)

const RollAtOnce = 4

const StartGivesUp = 30 * time.Second

var MacCores int

func (s *State) rollLimit(r *RollingRestart) int {
	if len(r.Done) == 0 {
		return RollAtOnce
	}
	cores := MacCores
	if r.Place != "" {
		cores = 0
		if h := s.remEnv(r.Place); h != nil {
			cores = h.Facts.Cores
		}
	}
	return max(RollAtOnce, cores/2)
}

func (s *State) RollLimit(place ID) int {
	for i := range s.Rolling {
		if s.Rolling[i].Place == place {
			return s.rollLimit(&s.Rolling[i])
		}
	}
	return RollAtOnce
}

type RollWay uint8

const (
	RollWayNone RollWay = iota
	RollWayReview
	RollWayStartEngine
	RollWayOutput
	RollWayTab
)

type RollCantWhy struct {
	Key        string
	Why, Until string
	Way        RollWay
	Label      string
	Space      ID
	Pane       ID
	Engine     string
}

type RollingPane struct {
	PaneID  ID
	Agent   bool
	Typed   bool
	Waits   RollWait
	Program string
	Work    string
	Later   string
	Words   string
	Major   bool
	Cant    RollCantWhy
}

func (p RollingPane) ForceSkips() bool {
	switch p.Waits {
	case RollWaitsAnswer, RollWaitsUnsent, RollWaitsStart, RollWaitsReach, RollCant, RollDidntStart:
		return true
	}
	return false
}

func (p RollingPane) NeedsYou() bool { return p.Waits == RollCant || p.Waits == RollDidntStart }

func (p RollingPane) left() bool {
	switch {
	case p.NeedsYou(), p.Waits == RollWaitsAnswer, p.Waits == RollWaitsUnsent, p.Major:
		return true
	}
	return false
}

func (p RollingPane) ForceCuts() bool {
	return p.Waits == RollWaitsTurn || p.Waits == RollWaitsProgram || p.Waits == RollWaitsWork
}

func (s *State) RollHolds(p RollingPane) bool {
	switch p.Waits {
	case RollsNow:
		return p.Major
	case RollWaitsStart, RollWaitsQueue:
		return false
	case RollWaitsProgram:
		pane := s.pane(p.PaneID)
		return p.Program != "" || pane != nil && pane.Front.Unknown
	}
	return true
}

type RollingView struct {
	Place     ID
	Version   semver.Version
	Words     string
	Gets      string
	Without   string
	MCP       bool
	StartedAt time.Time
	Waiting   []RollingPane
	Done      []RollingDone
}

func (v RollingView) Finished() bool { return len(v.Waiting) == 0 }

func (v RollingView) Major() bool {
	return slices.ContainsFunc(v.Waiting, func(p RollingPane) bool { return p.Major })
}

type RollLagging struct {
	Place ID
	From  semver.Version
}

type ForceRolling struct {
	Place  ID
	PaneID ID
}

type AskForceRolling struct {
	Place  ID
	PaneID ID
}

type SetShellFront struct {
	PaneID  ID
	Argv    []string
	Unknown bool
}

type ShellFront struct {
	Seen    bool
	Line    string
	Unknown bool
}

type RetryRollingStarts struct{ Place ID }

type RestartLaggingNow struct{ Place ID }

type DismissRolling struct{ Place ID }

type RollSlowStarts struct{}

func (RollLagging) isCommand()        {}
func (ForceRolling) isCommand()       {}
func (AskForceRolling) isCommand()    {}
func (SetShellFront) isCommand()      {}
func (RestartLaggingNow) isCommand()  {}
func (DismissRolling) isCommand()     {}
func (RetryRollingStarts) isCommand() {}
func (RollSlowStarts) isCommand()     {}

type RollingChanged struct{ Place ID }

type ShellRestartRequested struct {
	PaneID     ID
	RemEnv     ID
	HelperTerm string
	RemEnvTerm string
}

func (RollingChanged) isEvent()        {}
func (ShellRestartRequested) isEvent() {}

func TypedRestartLine(kind AgentKind, session string) string {
	if !PlainSessionID(session) {
		return kind.Name()
	}
	f, _ := FactsOf(kind)
	return kind.Name() + " " + f.ResumeArgs + " " + session
}

func (s *State) PlaceVersionNow(place ID) semver.Version {
	if place == "" {
		return MacVersion
	}
	if h := s.remEnv(place); h != nil {
		return h.ServerVersion()
	}
	return semver.Version{}
}

func (s *State) Rollings() []RollingView {
	out := make([]RollingView, 0, len(s.Rolling))
	for _, r := range s.Rolling {
		out = append(out, s.rollingView(r))
	}
	return out
}

func (s *State) RollingAt(place ID) (RollingView, bool) {
	for _, r := range s.Rolling {
		if r.Place == place {
			return s.rollingView(r), true
		}
	}
	return RollingView{}, false
}

func (s *State) PaneRolling(pane ID) (RollingPane, RollingView, bool) {
	for _, r := range s.Rolling {
		if slices.Contains(r.Waiting, pane) {
			v := s.rollingView(r)
			for _, p := range v.Waiting {
				if p.PaneID == pane {
					return p, v, true
				}
			}
		}
	}
	return RollingPane{}, RollingView{}, false
}

func (s *State) Lagging(place ID) []RollingPane {
	now := s.PlaceVersionNow(place)
	var out []RollingPane
	s.eachPaneAt(place, func(p *Pane) {
		if rp, ok := s.paneLags(p, place, now); ok {
			out = append(out, rp)
		}
	})
	return out
}

func (s *State) rollingView(r RollingRestart) RollingView {
	v := RollingView{Place: r.Place, Version: r.Version, Words: r.Words, Gets: r.Gets, Without: r.Without, MCP: r.MCP, StartedAt: r.StartedAt, Done: slices.Clone(r.Done)}
	now := s.PlaceVersionNow(r.Place)
	for _, id := range r.Waiting {
		p := s.pane(id)
		if p == nil {
			continue
		}
		if rp, ok := s.paneLags(p, r.Place, now); ok {
			v.Waiting = append(v.Waiting, rp)
		}
	}
	return v
}

func (s *State) eachPaneAt(place ID, f func(*Pane)) {
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			wt := &s.Spaces[i].Worktrees[j]
			if wt.RemEnv != place {
				continue
			}
			for k := range wt.Tabs {
				for n := range wt.Tabs[k].Panes {
					f(&wt.Tabs[k].Panes[n])
				}
			}
		}
	}
}

func (s *State) paneLags(p *Pane, place ID, now semver.Version) (RollingPane, bool) {
	return s.paneLagsBy(p, place, laggingBy{now: now, table: ChangesOf(place)})
}

type laggingBy struct {
	now, from semver.Version
	table     []Change
	all       bool
	update    bool
}

func (s *State) paneLagsBy(p *Pane, place ID, by laggingBy) (RollingPane, bool) {
	rp := RollingPane{PaneID: p.ID}
	ag := s.agentByPane(p.ID)
	switch p.Kind {
	case PaneAgent:
		if ag == nil || ag.Asleep {
			return rp, false
		}
		rp.Agent = true
	case PaneShell:
		rp.Agent, rp.Typed = ag != nil, ag != nil
	default:
		return rp, false
	}
	lacks, major, lags := s.paneLacks(p, ag, place, by)
	switch {
	case by.all:
		rp.Major = true
	case !lags:
		return rp, false
	default:
		rp.Words, rp.Major = ChangeWords(lacks), major
		if rp.Words == "" && major {
			rp.Words = MajorWords
		}
	}
	rp.Waits, rp.Program, rp.Work = s.rollWait(p, ag, rp.Agent)
	if rp.Waits == RollWaitsWork && ag != nil && rp.Work == scheduledWorkOf(ag.Schedule) {
		rp.Later = ag.Schedule.Named()
	}
	if rp.Waits == RollCant {
		rp.Cant, _ = s.rollCant(p, place)
	}
	return rp, true
}

const MajorWords = "what runs there can't go on under it"

func (s *State) paneLacks(p *Pane, ag *Agent, place ID, by laggingBy) (lacks []Change, major, lags bool) {
	type start struct {
		at  PlaceVersion
		who ChangeFor
	}
	at := p.StartedUnder
	if at.Version.IsZero() && !by.from.IsZero() {
		at = PlaceVersion{Place: place, Version: by.from}
	}
	starts := []start{{at, ForShells}}
	if p.Kind == PaneAgent {
		starts[0].who = ForAgents
	} else if ag != nil && !p.TypedUnder.Version.IsZero() {
		starts = append(starts, start{p.TypedUnder, ForAgents})
	}
	for _, st := range starts {
		table := by.table
		if s.startedInContainer(p, st.at) {
			table = withoutOutside(table)
		}
		if st.at.Place != place || !lagsBy(st.at.Version, by.now, table, st.who) {
			continue
		}
		lags = true
		major = major || st.at.Version.MajorBelow(by.now)
		for _, c := range Lacks(table, st.at.Version, by.now, st.who) {
			if !slices.Contains(lacks, c) {
				lacks = append(lacks, c)
			}
		}
	}
	slices.SortStableFunc(lacks, func(x, y Change) int { return x.Version.Compare(y.Version) })
	if len(p.MCPLacks) > 0 && ag != nil && !by.update {
		lags = true
		lacks = append(lacks, mcpLacks(p)...)
	}
	return lacks, major, lags
}

func (s *State) startedInContainer(p *Pane, at PlaceVersion) bool {
	switch {
	case at.Place != "":
		return false
	case at.Where != "":
		return at.Where == StartedInContainer
	case p.Sandbox.Type != "":
		return p.Sandbox.Type.Containers() && !p.Sandbox.Unsandboxed
	case p.Kind != PaneAgent || !s.RunsSandboxed(p.ID):
		return false
	case p.SandboxPick != nil:
		return p.SandboxPick.Containers()
	}
	sp, _, _, _ := s.Pane(p.ID)
	return sp.Sandbox.Type.Containers()
}

func (s *State) rollWait(p *Pane, ag *Agent, agent bool) (wait RollWait, program, work string) {
	restarting := s.rollRestarting(p.ID)
	switch {
	case restarting && rollStartFailed(p) && !s.rollRetried(p.ID):
		return RollDidntStart, "", ""
	case s.paneUnreached(p):
		return RollWaitsReach, "", ""
	case restarting || p.StartUnderway() || p.ContinueNext != nil:
		return RollWaitsStart, "", ""
	case p.EngineWait != "" && !s.engineDown(p.EngineWait):
		return RollWaitsStart, "", ""
	case p.EngineWait != "":
		return RollCant, "", ""
	}
	wait, program, work = s.rollIdle(p, ag, agent)
	if wait != RollsNow {
		return wait, program, work
	}
	if _, cant := s.rollCant(p, s.placeOfPane(p.ID)); cant {
		return RollCant, "", ""
	}
	if s.rollBusy(s.placeOfPane(p.ID)) {
		return RollWaitsQueue, "", ""
	}
	return RollsNow, "", ""
}

func (s *State) rollBusy(place ID) bool {
	for i := range s.Rolling {
		r := &s.Rolling[i]
		if r.Place != place {
			continue
		}
		n := 0
		for _, id := range r.Restarting {
			if s.rollCounts(r, id) {
				n++
			}
		}
		return n >= s.rollLimit(r)
	}
	return false
}

func (s *State) rollCounts(r *RollingRestart, id ID) bool {
	p := s.pane(id)
	return p != nil && !s.rollFailed(r, p) && !slices.Contains(r.Slow, id)
}

func rollSince(r *RollingRestart, id ID) time.Time {
	for _, d := range r.Since {
		if d.PaneID == id {
			return d.At
		}
	}
	return r.StartedAt
}

func (s *State) NextRollSlow() (time.Time, bool) {
	var at time.Time
	for i := range s.Rolling {
		r := &s.Rolling[i]
		for _, id := range r.Restarting {
			if !s.rollCounts(r, id) {
				continue
			}
			if due := rollSince(r, id).Add(StartGivesUp); at.IsZero() || due.Before(at) {
				at = due
			}
		}
	}
	return at, !at.IsZero()
}

func (s *State) RollSlowDue(now time.Time) bool {
	at, ok := s.NextRollSlow()
	return ok && !now.Before(at)
}

func (s *State) rollFailed(r *RollingRestart, p *Pane) bool {
	return rollStartFailed(p) && !slices.Contains(r.Retried, p.ID)
}

func (s *State) rollRetried(pane ID) bool {
	return slices.ContainsFunc(s.Rolling, func(r RollingRestart) bool { return slices.Contains(r.Retried, pane) })
}

func (s *State) rollPlaceUnreached(place ID) bool {
	if place == "" {
		return s.HelperSilent != nil
	}
	if s.remEnv(place) == nil {
		return true
	}
	f, ok := s.Reached(place)
	return ok && f.Down()
}

func (s *State) RetryOff(place ID) string {
	if s.rollPlaceUnreached(place) {
		return s.placeName(place) + " doesn't answer."
	}
	return ""
}

func (s *State) rollIdle(p *Pane, ag *Agent, agent bool) (wait RollWait, program, work string) {
	switch {
	case !agent:
		if prog, known := shellFront(p); !known || prog != "" {
			return RollWaitsProgram, prog, ""
		}
		return RollsNow, "", ""
	case ag.Held() || ag.Status == Interrupted:
		return RollWaitsAnswer, "", ""
	case ag.InTurn() || p.RestartNext != nil:
		return RollWaitsTurn, "", ""
	case BackgroundWork(*ag) != "":
		return RollWaitsWork, "", BackgroundWork(*ag)
	case ag.Unsent:
		return RollWaitsUnsent, "", ""
	}
	return RollsNow, "", ""
}

func (s *State) paneUnreached(p *Pane) bool {
	at, ok := s.idxPane(p.ID)
	if !ok {
		return false
	}
	if wt := &s.Spaces[at.sp].Worktrees[at.wt]; s.WorktreePlace(*wt).remote() {
		return p.RemEnvLinkDown || s.RemEnvUnreached(*wt)
	}
	return p.HelperTerm != "" && s.HelperSilent != nil
}

func (s *State) rollRestarting(pane ID) bool {
	return slices.ContainsFunc(s.Rolling, func(r RollingRestart) bool { return slices.Contains(r.Restarting, pane) })
}

func shellFront(p *Pane) (prog string, known bool) {
	if p.Front.Seen && p.Front.Line != "" {
		return p.Front.Line, true
	}
	if prog := shellProgram(p); prog != "" {
		return prog, true
	}
	return "", p.Front.Seen
}

func lagsBy(started, now semver.Version, table []Change, who ChangeFor) bool {
	if started.IsZero() || now.IsZero() {
		return false
	}
	return started.MajorBelow(now) || len(Lacks(table, started, now, who)) > 0
}

func shellProgram(p *Pane) string {
	switch {
	case !p.Running.None():
		return p.Running.Line()
	case p.Cmd != nil:
		return p.Cmd.Line
	case p.KeptCmd != nil:
		return p.KeptCmd.Line
	}
	return ""
}

func (a *applier) applyRolling(cmd Command) error {
	switch c := cmd.(type) {
	case RollLagging:
		if c.Place != "" && a.s.remEnv(c.Place) == nil {
			return NotFoundError{"remote environment", c.Place}
		}
		from := c.From
		if c.Place == "" {
			if from.IsZero() {
				from = a.s.MacVersionRan
			}
			defer func() { a.s.MacVersionRan = MacVersion }()
		}
		a.rollLagging(c.Place, from)
		return nil
	case ForceRolling:
		r := a.rolling(c.Place)
		if r == nil || c.PaneID != "" && !slices.Contains(r.Waiting, c.PaneID) {
			return ValidationError{"nothing waits to restart on " + a.s.placeName(c.Place)}
		}
		if slices.Contains(r.Restarting, c.PaneID) {
			return ValidationError{"it is starting again: it is done once it has started"}
		}
		a.rollNow(r, false, c.PaneID)
		return nil
	case AskForceRolling:
		return ValidationError{"a Restart Now is confirmed in the view"}
	case SetShellFront:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell {
			return nil
		}
		front := ShellFront{Seen: !c.Unknown, Unknown: c.Unknown}
		if len(c.Argv) > 0 && !c.Unknown {
			front.Line = ShellRun{Argv: c.Argv}.Line()
		}
		if p.Front == front {
			return nil
		}
		p.Front = front
		if _, _, waits := a.s.PaneRolling(p.ID); waits {
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case RestartLaggingNow:
		if c.Place != "" && a.s.remEnv(c.Place) == nil {
			return NotFoundError{"remote environment", c.Place}
		}
		if a.rolling(c.Place) == nil {
			a.rollLagging(c.Place, semver.Version{})
		}
		if r := a.rolling(c.Place); r != nil {
			a.rollNow(r, true, "")
		}
		return nil
	case RetryRollingStarts:
		return a.retryRollingStarts(c.Place)
	case RollSlowStarts:
		a.rollSlow()
		return nil
	case DismissRolling:
		n := len(a.s.Rolling)
		a.s.Rolling = slices.DeleteFunc(a.s.Rolling, func(r RollingRestart) bool { return r.Place == c.Place && len(r.Waiting) == 0 })
		if len(a.s.Rolling) != n {
			a.emit(RollingChanged{c.Place})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) rolling(place ID) *RollingRestart {
	for i := range a.s.Rolling {
		if a.s.Rolling[i].Place == place {
			return &a.s.Rolling[i]
		}
	}
	return nil
}

func (a *applier) retryRollingStarts(place ID) error {
	r := a.rolling(place)
	if r == nil {
		return ValidationError{"nothing waits to restart on " + a.s.placeName(place)}
	}
	if a.s.rollPlaceUnreached(place) {
		return ValidationError{a.s.placeName(place) + " doesn't answer: its starts can't be tried again until it does"}
	}
	var failed []ID
	for _, p := range a.s.rollingView(*r).Waiting {
		if p.Waits == RollDidntStart {
			failed = append(failed, p.PaneID)
		}
	}
	if len(failed) == 0 {
		return ValidationError{"no start failed on " + a.s.placeName(place) + ": nothing to try again"}
	}
	var retried []ID
	for _, id := range failed {
		if err := a.apply(RestartPane{PaneID: id}); err != nil {
			continue
		}
		retried = append(retried, id)
	}
	if r = a.rolling(place); r == nil {
		return nil
	}
	r.Retried = append(r.Retried, retried...)
	for _, id := range retried {
		a.rollStarting(r, id)
	}
	r.Told = slices.DeleteFunc(r.Told, func(k ID) bool {
		return slices.ContainsFunc(retried, func(id ID) bool { return k == "didnt:"+id })
	})
	a.emit(RollingChanged{place})
	return nil
}

func (a *applier) unretry(cmd Command) {
	var pane ID
	switch c := cmd.(type) {
	case SetPaneStart:
		if c.Error != "" {
			pane = c.PaneID
		}
	case SetPaneSandbox:
		if c.Sandbox.Phase == PhaseBlocked {
			pane = c.PaneID
		}
	}
	if pane == "" {
		return
	}
	for i := range a.s.Rolling {
		a.s.Rolling[i].Retried = slices.DeleteFunc(a.s.Rolling[i].Retried, func(id ID) bool { return id == pane })
	}
}

func (a *applier) rollLagging(place ID, from semver.Version) {
	now := a.s.PlaceVersionNow(place)
	by := laggingBy{now: now, table: ChangesOf(place)}
	var waiting []ID
	var lacks []Change
	a.s.eachPaneAt(place, func(p *Pane) {
		if place == "" && p.HelperTerm == "" {
			return
		}
		if !from.IsZero() && p.StartedUnder.Version.IsZero() && (p.Kind == PaneAgent || p.Kind == PaneShell) {
			p.StartedUnder = PlaceVersion{Place: place, Version: from}
		}
		if _, ok := a.s.paneLagsBy(p, place, by); !ok {
			return
		}
		waiting = append(waiting, p.ID)
		l, _, _ := a.s.paneLacks(p, a.s.agentByPane(p.ID), place, by)
		lacks = append(lacks, l...)
		a.emit(PaneChanged{p.ID})
	})
	slices.SortStableFunc(lacks, func(x, y Change) int { return x.Version.Compare(y.Version) })
	if r := a.rolling(place); r != nil && r.Version == now {
		grew := false
		for _, id := range waiting {
			if !slices.Contains(r.Waiting, id) {
				r.Waiting = append(r.Waiting, id)
				grew = true
			}
		}
		if r.Words == "" {
			r.Words = ChangeWords(lacks)
			r.Gets, r.Without = changeGets(lacks)
			r.MCP = mcpOnly(lacks)
		} else if grew {
			joins := slices.DeleteFunc(lacks, func(c Change) bool { return strings.Contains(r.Words, c.Words) })
			r.Words = ChangeWords(append([]Change{{Words: r.Words}}, joins...))
			gets, without := changeGets(joins)
			r.Gets = ChangeWords([]Change{{Words: r.Gets}, {Words: gets}})
			r.Without = joinWords(slices.DeleteFunc([]string{r.Without, without}, func(w string) bool { return w == "" }))
			r.MCP = r.MCP && mcpOnly(joins)
		}
		if grew {
			a.emit(RollingChanged{place})
		}
		return
	}
	had := a.rolling(place) != nil
	a.s.Rolling = slices.DeleteFunc(a.s.Rolling, func(r RollingRestart) bool { return r.Place == place })
	if len(waiting) == 0 {
		if had {
			a.emit(RollingChanged{place})
		}
		return
	}
	gets, without := changeGets(lacks)
	a.s.Rolling = append(a.s.Rolling, RollingRestart{Place: place, Version: now, Words: ChangeWords(lacks), Gets: gets, Without: without,
		MCP: mcpOnly(lacks), StartedAt: a.now, Waiting: waiting})
	a.emit(RollingChanged{place})
}

func changeGets(changes []Change) (gets, without string) {
	var g []Change
	var w []string
	for _, c := range changes {
		switch {
		case c.Without == "":
			g = append(g, c)
		case !slices.Contains(w, c.Without):
			w = append(w, c.Without)
		}
	}
	return ChangeWords(g), joinWords(w)
}

func mcpOnly(changes []Change) bool {
	return len(changes) > 0 && !slices.ContainsFunc(changes, func(c Change) bool { return !c.Version.IsZero() })
}

func (a *applier) settleRolling(cmd Command) {
	defer a.syncRollingNotices()
	if len(a.s.Rolling) == 0 {
		return
	}
	a.unretry(cmd)
	a.s.Rolling = slices.DeleteFunc(a.s.Rolling, func(r RollingRestart) bool {
		gone := r.Place != "" && a.s.remEnv(r.Place) == nil
		if gone {
			a.emit(RollingChanged{r.Place})
		}
		return gone
	})
	for i := range a.s.Rolling {
		a.rollOn(&a.s.Rolling[i])
	}
}

func (a *applier) rollOn(r *RollingRestart) {
	now := a.s.PlaceVersionNow(r.Place)
	changed := false
	waiting := r.Waiting[:0:0]
	for _, id := range r.Waiting {
		p := a.s.pane(id)
		switch {
		case p == nil:
			r.Restarting = slices.DeleteFunc(r.Restarting, func(x ID) bool { return x == id })
			r.Retried = slices.DeleteFunc(r.Retried, func(x ID) bool { return x == id })
			changed = true
		case !a.s.lags(p, r.Place, now):
			a.rollDone(r, id)
			changed = true
		default:
			waiting = append(waiting, id)
		}
	}
	r.Waiting = waiting
	for _, id := range r.Waiting {
		p := a.s.pane(id)
		rp, _ := a.s.paneLags(p, r.Place, now)
		if rp.Waits == RollsNow && (!rp.Major || r.AllAsked) && a.rollPane(p, rp, false) {
			r.Restarting = append(r.Restarting, id)
			a.rollStarting(r, id)
			changed = true
		}
	}
	if changed {
		a.emit(RollingChanged{r.Place})
	}
}

func (a *applier) rollStarting(r *RollingRestart, id ID) {
	keep := func(x ID) bool { return x != id && slices.Contains(r.Restarting, x) }
	r.Since = slices.DeleteFunc(r.Since, func(d RollingDone) bool { return !keep(d.PaneID) })
	r.Slow = slices.DeleteFunc(r.Slow, func(x ID) bool { return !keep(x) })
	r.Since = append(r.Since, RollingDone{PaneID: id, At: a.now})
}

func (a *applier) rollSlow() {
	for i := range a.s.Rolling {
		r := &a.s.Rolling[i]
		slow := false
		for _, id := range r.Restarting {
			if a.s.rollCounts(r, id) && !a.now.Before(rollSince(r, id).Add(StartGivesUp)) {
				r.Slow = append(r.Slow, id)
				slow = true
			}
		}
		if slow {
			a.emit(RollingChanged{r.Place})
		}
	}
}

func (s *State) lags(p *Pane, place ID, now semver.Version) bool {
	_, ok := s.paneLags(p, place, now)
	return ok
}

func (a *applier) rollDone(r *RollingRestart, id ID) {
	r.Done = append(r.Done, RollingDone{PaneID: id, At: a.now})
	r.Restarting = slices.DeleteFunc(r.Restarting, func(x ID) bool { return x == id })
	r.Retried = slices.DeleteFunc(r.Retried, func(x ID) bool { return x == id })
}

func (a *applier) rollNow(r *RollingRestart, all bool, only ID) {
	now := a.s.PlaceVersionNow(r.Place)
	waiting := r.Waiting[:0:0]
	for _, id := range r.Waiting {
		p := a.s.pane(id)
		if p == nil {
			r.Restarting = slices.DeleteFunc(r.Restarting, func(x ID) bool { return x == id })
			r.Retried = slices.DeleteFunc(r.Retried, func(x ID) bool { return x == id })
			continue
		}
		rp, ok := a.s.paneLags(p, r.Place, now)
		switch {
		case only != "" && id != only:
			waiting = append(waiting, id)
		case !ok:
			a.rollDone(r, id)
		case rp.ForceSkips() && !(all && rp.Waits == RollWaitsAnswer):
			waiting = append(waiting, id)
		case a.rollPane(p, rp, rp.Agent && (rp.Waits == RollWaitsTurn || rp.Waits == RollWaitsAnswer)):
			r.Restarting = append(r.Restarting, id)
			a.rollStarting(r, id)
			waiting = append(waiting, id)
		default:
			waiting = append(waiting, id)
		}
	}
	r.Waiting = waiting
	if all {
		r.AllAsked = true
	}
	a.emit(RollingChanged{r.Place})
}

func (a *applier) rollPane(p *Pane, rp RollingPane, cut bool) bool {
	if a.s.MoveRefusesRestart(p.ID, a.now) != "" {
		return false
	}
	ag := a.s.agentByPane(p.ID)
	switch {
	case p.Kind == PaneAgent:
		a.restartNow(p, ag, PendingRestart{Resumed: cut})
		if cut {
			a.interrupt(ag, "a restart for its place's update was forced mid-turn (Restart Now)")
			a.resumeAgent(ag, true)
		}
	case rp.Typed:
		kind, session := AgentKindOfName(ag.Name), p.SessionID
		_ = a.apply(DetachAgent{PaneID: p.ID})
		carry := &TypedCarry{Program: kind.Name(), Session: session, Saved: p.Saved, Line: TypedRestartLine(kind, session)}
		if _, wt, _, ok := a.s.Pane(p.ID); ok {
			carry.FromRemEnv, carry.FromPath = wt.RemEnv, wt.Path
		}
		p.Carry = carry
		p.ResumeTyped = cut
		a.restartShell(p)
	default:
		a.restartShell(p)
	}
	return true
}

func (a *applier) restartShell(p *Pane) {
	ev := ShellRestartRequested{PaneID: p.ID, RemEnv: a.s.placeOfPane(p.ID), HelperTerm: p.HelperTerm, RemEnvTerm: p.RemEnvTerm}
	p.HelperTerm, p.RemEnvTerm = "", ""
	p.Front = ShellFront{}
	a.shellIsNew(p)
	p.Cmd, p.KeptCmd, p.Waiting = nil, nil, nil
	a.emit(PaneChanged{p.ID})
	a.emit(ev)
}

func (a *applier) resumeTypedAttached(p *Pane, ag *Agent) {
	if !p.ResumeTyped {
		return
	}
	p.ResumeTyped = false
	a.interrupt(ag, "a restart for its place's update was forced mid-turn (Restart Now)")
	a.resumeInterrupted(ag.ID, false)
}
