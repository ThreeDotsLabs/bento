package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const sleepCheckEvery = 30 * time.Second

type sleepState struct {
	seen    map[core.ID]time.Time
	checkAt time.Time
}

func (a *App) sawPane(paneID core.ID) {
	if a.sleep.seen == nil {
		a.sleep.seen = map[core.ID]time.Time{}
	}
	a.sleep.seen[paneID] = a.now()
}

func (a *App) idleSince(ag core.Agent) time.Time {
	t := ag.IdleSince()
	if s := a.sleep.seen[ag.PaneID]; s.After(t) {
		t = s
	}
	return t
}

func (a *App) tickSleep(now time.Time) {
	a.wakeSentTo()
	if now.Before(a.sleep.checkAt) {
		return
	}
	a.sleep.checkAt = now.Add(sleepCheckEvery)
	if slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.Schedule.Any() }) {
		a.apply(now, core.ExpireSchedules{})
		a.wakeScheduled(now)
	}
	after := a.State.Settings.SleepAfterFor()
	if slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.Asleep && ag.SleptByHelper }) {
		a.wakeHelperSlept(now, after)
	}
	if after <= 0 {
		return
	}
	var could []core.Agent
	for _, ag := range a.State.Agents {
		if a.mayAutoSleep(ag) {
			could = append(could, ag)
		}
	}
	slept := a.overKeepAwake(now, could, after, a.idleSince)
	ids := make([]core.ID, 0, len(slept))
	for _, ag := range slept {
		ids = append(ids, ag.PaneID)
	}
	if len(ids) > 0 {
		a.apply(now, core.SleepAgents{PaneIDs: ids, Auto: true})
		a.sleptAuto(now, len(ids))
	}
}

func (a *App) overKeepAwake(now time.Time, could []core.Agent, after time.Duration, since func(core.Agent) time.Time) []core.Agent {
	slices.SortStableFunc(could, func(x, y core.Agent) int {
		return since(x).Compare(since(y))
	})
	keep := a.KeepAwake
	if a.memoryPressure(now) == "critical" {
		keep = 0
	}
	var slept []core.Agent
	for _, ag := range could[:max(0, len(could)-keep)] {
		if now.Sub(since(ag)) >= after {
			slept = append(slept, ag)
		}
	}
	return slept
}

func (a *App) mayAutoSleep(ag core.Agent) bool {
	if ag.Asleep || !ag.Ready || !a.Running(ag.PaneID) {
		return false
	}
	if a.State.SleepBlocker(ag.PaneID) != "" {
		return false
	}
	if tab, ok := a.State.TabOfPane(ag.PaneID); ok && tab.ID == a.State.ShownTab() {
		return false
	}
	return true
}

func (a *App) wakeSentTo() {
	var ids []core.ID
	for _, ag := range a.State.Agents {
		if !ag.Asleep {
			continue
		}
		st, ok := a.boot.stills[ag.PaneID]
		typed := ok && st.HasTyped()
		if len(ag.Outbox) == 0 && !ag.ResumeWaits() && !typed {
			continue
		}
		if a.State.WakeRefused(ag.PaneID) != "" {
			continue
		}
		if typed {
			st.TakeTyped()
		}
		ids = append(ids, ag.PaneID)
	}
	if len(ids) > 0 {
		a.apply(a.now(), core.WakeAgents{PaneIDs: ids})
	}
}

func (a *App) wakeScheduled(now time.Time) {
	if a.State.HelperKeepsStopping(now) {
		return
	}
	var ids []core.ID
	for _, ag := range a.State.Agents {
		if ag.Asleep && ag.Schedule.Any() && a.State.WakeRefused(ag.PaneID) == "" {
			ids = append(ids, ag.PaneID)
		}
	}
	if len(ids) > 0 {
		a.apply(now, core.WakeAgents{PaneIDs: ids})
	}
}

func (a *App) wakeHelperSlept(now time.Time, after time.Duration) {
	if a.State.HelperKeepsStopping(now) {
		return
	}
	var ended, could []core.Agent
	for _, ag := range a.State.Agents {
		switch {
		case ag.Asleep && ag.SleptByHelper:
			ended = append(ended, ag)
		case a.mayAutoSleep(ag):
			could = append(could, ag)
		}
	}
	stays := map[core.ID]bool{}
	if after > 0 {
		for _, ag := range a.overKeepAwake(now, append(could, ended...), after, a.idleSince) {
			stays[ag.PaneID] = true
		}
	}
	shown := a.State.ShownTab()
	var wake, keep []core.ID
	for _, ag := range ended {
		switch {
		case stays[ag.PaneID] && ag.TabID != shown:
			keep = append(keep, ag.PaneID)
		case a.State.WakeRefused(ag.PaneID) == "":
			wake = append(wake, ag.PaneID)
		}
	}
	if len(keep) > 0 {
		a.apply(now, core.KeepAsleep{PaneIDs: keep})
	}
	if len(wake) > 0 {
		a.apply(now, core.WakeAgents{PaneIDs: wake})
	}
}

func (a *App) agentsSlept(now time.Time, ids []core.ID) {
	for _, id := range ids {
		a.unqueue(id)
		delete(a.boot.starting, id)
		if _, ok := a.boot.stills[id]; !ok {
			a.stillOf(id)
		}
		if st, ok := a.boot.stills[id]; ok {
			a.saveScreen(id, st.KeptScreen())
		}
		if a.hooks != nil {
			a.hooks.Unregister(id)
		}
		a.stopAgentProcess(id)
		a.endStart(now, id)
	}
}

func (a *App) stillOf(paneID core.ID) {
	if a.NewEmulator == nil {
		return
	}
	s, ok := a.sessions.lookup(paneID)
	if !ok || !(s.agent || a.agentPane(paneID)) {
		return
	}
	var sc term.Screen
	switch {
	case s.run != nil:
		sc = s.run.Terminal().KeptScreen()
	case s.term != nil:
		sc = s.term.KeptScreen()
	default:
		return
	}
	if a.startSaidByBento(s) {
		kept := a.loadScreen(paneID, a.keptTermOf(paneID))
		if kept == nil {
			return
		}
		sc = *kept
	}
	cols, rows := sc.Cols, sc.Rows
	if cols <= 0 || rows <= 0 {
		cols, rows = 80, 24
	}
	emu, err := a.NewEmulator(cols, rows)
	if err != nil {
		return
	}
	if a.boot.stills == nil {
		a.boot.stills = map[core.ID]*term.Session{}
	}
	a.boot.stills[paneID] = term.NewStill(emu, cols, rows, &sc)
}

func (a *App) startSaidByBento(s *session) bool {
	if s.term == nil {
		return false
	}
	_, said := a.saidByBento.Load(s.term)
	return said
}

func (a *App) leftAsleep(paneID core.ID) bool {
	ag, ok := a.State.AgentForPane(paneID)
	if !ok || !ag.Asleep || a.Helper != nil && a.keptByHelper(ag) {
		return false
	}
	a.unqueue(paneID)
	a.endStart(a.now(), paneID)
	if _, ok := a.boot.stills[paneID]; !ok {
		a.makeStills([]core.ID{paneID})
	}
	return true
}

func (a *App) agentsWoke(now time.Time, ids []core.ID) {
	a.count(func(u *reportpb.Usage) { u.Agents.WokeUp += uint32(len(ids)) })
	for _, id := range slices.Backward(ids) {
		if !a.boot.deferred {
			a.startAgent(now, id, true)
			continue
		}
		a.unqueue(id)
		a.boot.queue = slices.Insert(a.boot.queue, 0, id)
		a.queueStart(now, id, true)
	}
	a.boot.done = time.Time{}
	a.noteQueue(now)
}

func (a *App) sleepWake() (time.Time, bool) {
	if a.sleep.checkAt.IsZero() || a.State.Settings.SleepAfterFor() <= 0 {
		return time.Time{}, false
	}
	for _, ag := range a.State.Agents {
		if !ag.Asleep && a.Running(ag.PaneID) {
			return a.sleep.checkAt, true
		}
	}
	return time.Time{}, false
}

func (a *App) sleepAtLaunch(now time.Time) {
	after := a.State.Settings.SleepAfterFor()
	shown := a.State.ShownTab()
	var ids []core.ID
	var could []core.Agent
	for _, id := range slices.Clone(a.boot.queue) {
		ag, ok := a.State.AgentForPane(id)
		if !ok {
			continue
		}
		if tab, ok := a.State.TabOfPane(id); ok && tab.ID == shown {
			if ag.Asleep {
				a.apply(now, core.WakeAgents{PaneIDs: []core.ID{id}})
			}
			continue
		}
		switch {
		case ag.Asleep && a.Helper != nil && a.keptByHelper(ag):
		case ag.Asleep:
			ids = append(ids, id)
		case a.State.SleepBlocker(id) == "":
			could = append(could, ag)
		}
	}
	if after > 0 {
		for _, ag := range a.overKeepAwake(now, could, after, core.Agent.IdleSince) {
			ids = append(ids, ag.PaneID)
		}
	}
	for _, id := range ids {
		a.unqueue(id)
		a.endStart(now, id)
		if ag, ok := a.State.AgentForPane(id); ok && !ag.Asleep {
			a.apply(now, core.SleepAgents{PaneIDs: []core.ID{id}, Auto: true})
			a.sleptAuto(now, 1)
		}
	}
}

func (a *App) sleepAgentsTool(raw []byte) (any, error) {
	var args struct {
		Action string   `json:"action"`
		Agents []string `json:"agents"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if len(args.Agents) == 0 {
		return nil, errors.New("agents: name at least one, by id or tab name (list_agents)")
	}
	now := a.now()
	if args.Action == "wake" {
		return a.wakeAgentsTool(now, args.Agents)
	}
	var lines []string
	for _, ref := range args.Agents {
		ag, err := a.findAgent(allSpaces, ref)
		if err != nil {
			return nil, err
		}
		name := a.tabTitle(ag.TabID)
		switch args.Action {
		case "", "sleep":
			if why := a.State.SleepBlocker(ag.PaneID); why != "" {
				lines = append(lines, name+" can't sleep now: "+why+".")
				continue
			}
			if err := a.Dispatch(now, core.SleepAgents{PaneIDs: []core.ID{ag.PaneID}}); err != nil {
				return nil, err
			}
			lines = append(lines, name+" is asleep: its process ended, its tab keeps its last screen, and anything sent to it wakes it.")
		default:
			return nil, fmt.Errorf("action is sleep or wake, not %q", args.Action)
		}
	}
	return strings.Join(lines, "\n"), nil
}

func (a *App) wakeAgentsTool(now time.Time, refs []string) (any, error) {
	var lines []string
	var asleep []core.Agent
	for _, ref := range refs {
		ag, err := a.findAgent(allSpaces, ref)
		if err != nil {
			return nil, err
		}
		if !ag.Asleep {
			lines = append(lines, a.tabTitle(ag.TabID)+" is awake already.")
			continue
		}
		asleep = append(asleep, ag)
	}
	if len(asleep) == 0 {
		return strings.Join(lines, "\n"), nil
	}
	ids := make([]core.ID, 0, len(asleep))
	for _, ag := range asleep {
		ids = append(ids, ag.PaneID)
	}
	said := len(a.State.Notices)
	if err := a.Dispatch(now, core.WakeAgents{PaneIDs: ids}); err != nil {
		return nil, err
	}
	for _, ag := range asleep {
		if woke, ok := a.State.AgentForPane(ag.PaneID); ok && !woke.Asleep {
			lines = append(lines, a.tabTitle(ag.TabID)+" wakes: it starts again, its conversation resumed.")
		}
	}
	for _, n := range a.State.Notices[min(said, len(a.State.Notices)):] {
		lines = append(lines, n.Body)
	}
	return strings.Join(lines, "\n"), nil
}
