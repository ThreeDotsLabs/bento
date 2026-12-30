package machelper

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

type desk struct {
	port             helper.Desk
	endTerms         func(ids []string)
	looks            func() map[string]int
	quit             func(ended []string)
	now              func() time.Time
	after            func(d time.Duration, f func())
	wait, checkAfter time.Duration
	since            time.Time
	folder, system   string

	mu                   sync.Mutex
	attached             bool
	retired              bool
	gone                 time.Time
	gen                  int
	states               map[string]helper.KeptState
	asked                map[string]bool
	openAgent            string
	ended                []string
	shown                bool
	terms                map[string]bool
	looked               bool
	fronts               map[string]int
	running              map[string]bool
	stopping             bool
	failed               map[string]helper.KeptState
	firstQuit, firstSaid bool
	group                *deskGroup
}

type deskGroup struct {
	opened time.Time
	parts  []deskPart
}

type deskPart struct {
	part    notify.Part
	note    helper.Note
	agentID string
}

const markWait = 3 * time.Second

const stopCheck = 3 * time.Second

func newDesk(port helper.Desk, endTerms func([]string)) *desk {
	return &desk{port: port, endTerms: endTerms, now: time.Now, after: func(d time.Duration, f func()) { time.AfterFunc(d, f) },
		wait: markWait, checkAfter: stopCheck, system: runtime.GOOS,
		states: map[string]helper.KeptState{}, asked: map[string]bool{}}
}

func (d *desk) begin() {
	d.mu.Lock()
	if d.since.IsZero() {
		d.since = d.now()
	}
	d.gone = d.now()
	d.gen++
	gen := d.gen
	d.mu.Unlock()
	d.waitThenShow(gen)
}

func (d *desk) waitThenShow(gen int) {
	if d.after == nil {
		return
	}
	d.after(d.wait, func() {
		d.mu.Lock()
		stale := gen != d.gen || d.attached
		d.mu.Unlock()
		if stale {
			return
		}
		d.lookNow()
		d.show()
		d.sayFirstQuit(gen)
	})
}

const shellsEvery = time.Second

func (d *desk) watchShells(ctx context.Context) {
	tick := time.NewTicker(shellsEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			d.mu.Lock()
			attached := d.attached
			d.mu.Unlock()
			if !attached {
				d.lookNow()
			}
		}
	}
}

func (d *desk) lookNow() {
	if d.looks == nil {
		return
	}
	d.look(d.looks())
}

func (d *desk) look(looks map[string]int) {
	d.mu.Lock()
	terms := map[string]bool{}
	fronts := map[string]int{}
	running := map[string]bool{}
	for term, pgrp := range looks {
		terms[term] = true
		if pgrp <= 0 {
			continue
		}
		fronts[term] = pgrp
		if d.fronts[term] == pgrp {
			running[term] = true
		}
	}
	for term := range d.failed {
		if !terms[term] {
			delete(d.failed, term)
		}
	}
	changed := !d.looked || !maps.Equal(terms, d.terms) || !maps.Equal(running, d.running)
	d.terms, d.fronts, d.running, d.looked = terms, fronts, running, true
	attached := d.attached
	d.mu.Unlock()
	if changed && !attached {
		d.show()
	}
}

func (d *desk) tell(states []helper.KeptState) {
	d.mu.Lock()
	d.states = map[string]helper.KeptState{}
	for _, st := range states {
		d.states[st.Term] = st
	}
	d.mu.Unlock()
	d.show()
}

func (d *desk) attach(on bool) (openAgent string, ended []string, firstSaid bool) {
	d.mu.Lock()
	d.attached = on || d.retired
	d.gen++
	gen := d.gen
	if on {
		openAgent, ended, firstSaid = d.openAgent, d.ended, d.firstSaid
		d.openAgent, d.ended, d.firstSaid = "", nil, false
		d.asked = map[string]bool{}
		d.failed = nil
		d.firstQuit = false
		d.fronts, d.running = nil, nil
	} else {
		d.gone = d.now()
	}
	d.mu.Unlock()
	if !on {
		d.lookNow()
	}
	d.show()
	if !on {
		d.waitThenShow(gen)
	}
	return openAgent, ended, firstSaid
}

func (d *desk) quitting(first bool) {
	d.mu.Lock()
	d.firstQuit = first
	d.mu.Unlock()
}

func (d *desk) handBack(openAgent string, ended []string, firstSaid bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.openAgent == "" {
		d.openAgent = openAgent
	}
	d.ended = append(slices.Clone(ended), d.ended...)
	d.firstSaid = d.firstSaid || firstSaid
}

func (d *desk) heard(term, event string, body []byte, held bool) {
	d.mu.Lock()
	st, ok := d.states[term]
	if !ok || d.attached {
		d.mu.Unlock()
		return
	}
	var note *helper.Note
	asks := false
	switch {
	case event == agent.HookPermissionRequest && held:
		st.Status = helper.StatusWaiting
		if !d.asked[term] {
			d.asked[term] = true
			if d.notifies(st) {
				note, asks = d.note(st, body), true
			}
		}
	case event == agent.HookStop || event == agent.HookStopFailure:
		ev, err := agent.ParseHook(event, body)
		if err == nil && len(ev.Running) > 0 {
			break
		}
		if st.Status != helper.StatusDone && d.notifies(st) {
			note = d.finished(st, ev)
		}
		st.Status = helper.StatusDone
		delete(d.asked, term)
	case event == agent.HookSessionEnd:
		st.Status = helper.StatusIdle
		delete(d.asked, term)
	case event == agent.HookUserPromptSubmit || event == agent.HookPreToolUse || event == agent.HookPostToolUse || event == agent.HookPostToolUseFailure || event == agent.HookSubagentStart:
		st.Status = helper.StatusWorking
		delete(d.asked, term)
	}
	d.states[term] = st
	if note != nil {
		*note = d.gather(st, *note, asks)
	}
	d.mu.Unlock()
	if note != nil && d.port != nil {
		_ = d.port.Notify(*note)
	}
	d.show()
}

func (d *desk) gather(st helper.KeptState, n helper.Note, asks bool) helper.Note {
	now := d.now()
	space, _, _ := strings.Cut(st.Place, " · ")
	p := deskPart{note: n, agentID: st.AgentID, part: notify.Part{Key: st.Term, Asks: asks, Space: space, Name: st.Name,
		Count: notify.Count{One: "finished", Many: "finished"}, Detail: "finished", Plain: true}}
	if asks {
		_, detail, _ := strings.Cut(n.Body, "\n")
		p.part.Count, p.part.Detail, p.part.Plain = notify.Count{One: "needs permission", Many: "need permission"}, detail, false
	}
	g := d.group
	if g == nil || now.Before(g.opened) || !now.Before(g.opened.Add(notify.GroupWindow)) {
		d.group = &deskGroup{opened: now, parts: []deskPart{p}}
		return n
	}
	if i := slices.IndexFunc(g.parts, func(o deskPart) bool { return o.part.Key == p.part.Key }); i >= 0 {
		g.parts[i] = p
	} else {
		g.parts = append(g.parts, p)
	}
	var live []deskPart
	for _, o := range g.parts {
		st := d.states[o.part.Key]
		if o.part.Asks && d.asked[o.part.Key] || !o.part.Asks && st.Status == helper.StatusDone {
			live = append(live, o)
		}
	}
	if len(live) == 1 {
		n := live[0].note
		n.Replace = true
		return n
	}
	parts := make([]notify.Part, len(live))
	var agents []core.ID
	for i, o := range live {
		parts[i] = o.part
	}
	for _, p := range notify.Ordered(parts) {
		i := slices.IndexFunc(live, func(o deskPart) bool { return o.part.Key == p.Key })
		agents = append(agents, core.ID(live[i].agentID))
	}
	title, subtitle, body := notify.GroupWords(parts)
	return helper.Note{Title: title, Subtitle: subtitle, Body: body, Replace: true, Click: d.openerOf(core.NotificationsClick(agents))}
}

func (d *desk) note(st helper.KeptState, body []byte) *helper.Note {
	detail := "Waiting for your approval"
	if ev, err := agent.ParseHook(agent.HookPermissionRequest, body); err == nil {
		if w, ok := agent.Waiting(ev); ok && w.Detail != "" {
			detail = w.Detail
		}
	}
	return d.noteOf(st, detail)
}

func (d *desk) notifies(st helper.KeptState) bool {
	return st.Notifies && !d.now().Before(st.QuietUntil)
}

func (d *desk) finished(st helper.KeptState, ev agent.Event) *helper.Note {
	n := d.noteOf(st, "")
	n.Title, n.Body = "Finished", st.Place
	if reply, ok := agent.Reply(ev); ok && reply != "" {
		n.Body += "\n" + reply
	}
	return n
}

func (d *desk) waiting(term, detail string) {
	d.mu.Lock()
	st, ok := d.states[term]
	if !ok || d.attached {
		d.mu.Unlock()
		return
	}
	st.Status = helper.StatusWaiting
	var note *helper.Note
	if !d.asked[term] {
		d.asked[term] = true
		if d.notifies(st) {
			note = d.noteOf(st, detail)
		}
	}
	d.states[term] = st
	if note != nil {
		*note = d.gather(st, *note, true)
	}
	d.mu.Unlock()
	if note != nil && d.port != nil {
		_ = d.port.Notify(*note)
	}
	d.show()
}

func (d *desk) noteOf(st helper.KeptState, detail string) *helper.Note {
	return &helper.Note{Title: "Needs permission", Subtitle: st.Name, Body: st.Place + "\n" + detail, Click: d.opener(st.AgentID)}
}

const markNamed = 5

type keeps struct {
	waiting                []helper.KeptState
	working, idle          int
	running, prompt        int
	agentTerms, shellTerms []string
	failedAgents           []helper.KeptState
	failedShells           int
}

func (k keeps) agents() int { return len(k.waiting) + k.working + k.idle }
func (k keeps) shells() int { return k.running + k.prompt }
func (k keeps) any() bool   { return k.agents()+k.shells()+len(k.failedAgents)+k.failedShells > 0 }

func (d *desk) keepsLocked() keeps {
	var k keeps
	for term := range d.terms {
		if f, ok := d.failed[term]; ok {
			if f.Term != "" {
				k.failedAgents = append(k.failedAgents, f)
			} else {
				k.failedShells++
			}
			continue
		}
		st, agent := d.states[term]
		if !agent {
			k.shellTerms = append(k.shellTerms, term)
			if d.running[term] {
				k.running++
			} else {
				k.prompt++
			}
			continue
		}
		k.agentTerms = append(k.agentTerms, term)
		switch st.Status {
		case helper.StatusWorking:
			k.working++
		case helper.StatusWaiting:
			k.waiting = append(k.waiting, st)
		default:
			k.idle++
		}
	}
	return k
}

func (d *desk) show() {
	if d.port == nil {
		return
	}
	d.mu.Lock()
	k := d.keepsLocked()
	up := !d.attached && !d.stopping && d.looked && !d.now().Before(d.gone.Add(d.wait)) && k.any()
	var m helper.Mark
	if up {
		m = d.markLocked(k)
	}
	was := d.shown
	d.shown = up
	d.mu.Unlock()
	if !up {
		if was {
			d.port.HideMark()
		}
		return
	}
	d.port.ShowMark(m)
}

func (d *desk) markLocked(k keeps) helper.Mark {
	m := helper.Mark{Head: d.headLocked(k), Open: d.port.OpenBento}
	if line := core.AgentsStopWords(k.working, d.system); line != "" {
		m.Rows = append(m.Rows, helper.MarkRow{Text: line})
	}
	byRow := func(a, b helper.KeptState) int { return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.Term, b.Term)) }
	slices.SortFunc(k.failedAgents, byRow)
	for _, st := range k.failedAgents {
		m.Rows = append(m.Rows, helper.MarkRow{Text: cmp.Or(st.Row, st.Name) + " · " + statusWords(st.Status), Open: d.opener(st.AgentID)})
	}
	slices.SortFunc(k.waiting, byRow)
	for i, st := range k.waiting {
		if i == markNamed {
			m.Rows = append(m.Rows, helper.MarkRow{Text: fmt.Sprintf("and %d more waiting", len(k.waiting)-markNamed)})
			break
		}
		m.Rows = append(m.Rows, helper.MarkRow{Text: cmp.Or(st.Row, st.Name) + " · waiting for you", Open: d.opener(st.AgentID)})
	}
	if line := agentsLine(k.working, k.idle); line != "" {
		m.Rows = append(m.Rows, helper.MarkRow{Text: line})
	}
	if line := shellsLine(k.running, k.prompt); line != "" {
		m.Rows = append(m.Rows, helper.MarkRow{Text: line})
	}
	agents := k.agents() + len(k.failedAgents)
	shells := k.shells() + k.failedShells
	if agents > 0 {
		stop := agentsStop(agents, k.working+workingOf(k.failedAgents), shells)
		stop.Do = d.stopAgents
		m.StopAgents = &stop
	}
	m.StopAll = allStop(agents, shells)
	m.StopAll.Do = d.stopAll
	return m
}

func (d *desk) headLocked(k keeps) string {
	if len(k.failedAgents)+k.failedShells > 0 {
		return keptWords(len(k.failedAgents), k.failedShells) + " didn't stop"
	}
	who := "Bento"
	if d.folder != "" {
		who = "Bento (" + d.folder + ")"
	}
	return who + " runs in the background · since " + sinceWords(d.since, d.now())
}

func sinceWords(t, now time.Time) string { return core.SinceWords(t, now) }

func statusWords(status string) string {
	switch status {
	case helper.StatusWorking:
		return "working"
	case helper.StatusWaiting:
		return "waiting for you"
	}
	return "idle"
}

func workingOf(sts []helper.KeptState) int {
	n := 0
	for _, st := range sts {
		if st.Status == helper.StatusWorking {
			n++
		}
	}
	return n
}

func agentsLine(working, idle int) string {
	switch {
	case working > 0 && idle > 0:
		return fmt.Sprintf("%s working · %d idle", countAgents(working), idle)
	case working > 0:
		return countAgents(working) + " working"
	case idle > 0:
		return countAgents(idle) + " idle"
	}
	return ""
}

func shellsLine(running, prompt int) string {
	atPrompt := func(n int) string {
		if n == 1 {
			return "at its prompt"
		}
		return "at their prompt"
	}
	switch {
	case running > 0 && prompt > 0:
		return fmt.Sprintf("%s running · %d %s", countShells(running), prompt, atPrompt(prompt))
	case running > 0:
		return countShells(running) + " running"
	case prompt > 0:
		return countShells(prompt) + " " + atPrompt(prompt)
	}
	return ""
}

func agentsStop(agents, working, shells int) helper.MarkStop {
	var msg []string
	switch {
	case working == 1 && agents == 1:
		msg = append(msg, "It is working: its turn stops and can't be brought back.")
	case working == 1:
		msg = append(msg, "1 is working: its turn stops and can't be brought back.")
	case working > 1:
		msg = append(msg, fmt.Sprintf("%d are working: their turns stop and can't be brought back.", working))
	}
	if shells > 0 {
		verb := " go on."
		if shells == 1 {
			verb = " goes on."
		}
		msg = append(msg, countShells(shells)+verb)
	} else {
		msg = append(msg, "Nothing goes on in the background after.")
	}
	confirm := "Stop Agents"
	if agents == 1 {
		confirm = "Stop Agent"
	}
	return helper.MarkStop{
		Name:  helper.MarkStopAgents,
		Alert: helper.Alert{Title: "Stop " + countAgents(agents) + "?", Message: strings.Join(msg, " "), Confirm: confirm},
		Step:  "Stop " + titleCount(agents, "Agent", "Agents"),
		Note:  "Turns in progress stop too",
	}
}

func allStop(agents, shells int) helper.MarkStop {
	with := "them"
	if agents+shells == 1 {
		with = "it"
	}
	var lost, note string
	switch {
	case agents > 0 && shells > 0:
		lost, note = "A turn in progress and a running command stop with "+with, "Turns and commands in progress stop too"
	case agents > 0:
		lost, note = "A turn in progress stops with "+with, "Turns in progress stop too"
	default:
		lost, note = "A running command stops with "+with, "Commands in progress stop too"
	}
	var step []string
	if agents > 0 {
		step = append(step, titleCount(agents, "Agent", "Agents"))
	}
	if shells > 0 {
		step = append(step, titleCount(shells, "Shell Tab", "Shell Tabs"))
	}
	return helper.MarkStop{
		Name:  helper.MarkStopAll,
		Alert: helper.Alert{Title: "Stop " + keptWords(agents, shells) + "?", Message: lost + " and can't be brought back. Nothing goes on in the background after.", Confirm: "Stop Everything"},
		Step:  "Stop " + strings.Join(step, " and "),
		Note:  note,
	}
}

func titleCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func keptWords(agents, shells int) string {
	switch {
	case agents > 0 && shells > 0:
		return countAgents(agents) + " and " + countShells(shells)
	case shells > 0:
		return countShells(shells)
	}
	return countAgents(agents)
}

func (d *desk) opener(agentID string) func() { return d.openerOf(agentID) }

func (d *desk) openerOf(click string) func() {
	return func() {
		d.mu.Lock()
		d.openAgent = click
		d.mu.Unlock()
		d.port.OpenBento()
	}
}

func (d *desk) stopAgents() {
	d.mu.Lock()
	k := d.keepsLocked()
	terms := slices.Clone(k.agentTerms)
	for _, f := range k.failedAgents {
		terms = append(terms, f.Term)
	}
	d.mu.Unlock()
	d.stop(terms, false)
}

func (d *desk) stopAll() {
	d.mu.Lock()
	terms := slices.Collect(maps.Keys(d.terms))
	d.stopping = true
	d.mu.Unlock()
	d.show()
	d.stop(terms, true)
}

func (d *desk) stop(terms []string, all bool) {
	if len(terms) == 0 && !all {
		return
	}
	slices.Sort(terms)
	d.endTerms(terms)
	d.mu.Lock()
	before := maps.Clone(d.states)
	for _, term := range terms {
		delete(d.states, term)
		delete(d.asked, term)
		delete(d.failed, term)
	}
	d.ended = append(d.ended, terms...)
	gen := d.gen
	d.mu.Unlock()
	d.show()
	check := func() {
		d.lookNow()
		d.mu.Lock()
		if gen != d.gen || d.attached {
			d.stopping = false
			d.mu.Unlock()
			return
		}
		var left []string
		for _, term := range terms {
			if d.terms[term] {
				left = append(left, term)
				if d.failed == nil {
					d.failed = map[string]helper.KeptState{}
				}
				d.failed[term] = before[term]
			}
		}
		d.stopping = false
		ended := slices.Clone(d.ended)
		nothing := len(d.terms) == 0
		d.mu.Unlock()
		if all && len(left) == 0 && nothing && d.quit != nil {
			d.quit(ended)
			return
		}
		d.show()
	}
	if d.after == nil {
		check()
		return
	}
	d.after(d.checkAfter, check)
}

func (d *desk) sayFirstQuit(gen int) {
	d.mu.Lock()
	k := d.keepsLocked()
	due := d.firstQuit && gen == d.gen && !d.attached && k.any() && d.port != nil
	d.firstQuit = false
	agents, shells := k.agents()+len(k.failedAgents), k.shells()+k.failedShells
	d.mu.Unlock()
	if !due {
		return
	}
	n := firstQuitNote(agents, shells, d.system, d.port.Seen())
	n.Click = d.port.OpenBento
	if d.port.Notify(n) != nil {
		return
	}
	d.mu.Lock()
	d.firstSaid = true
	d.mu.Unlock()
}

func firstQuitNote(agents, shells int, system string, seen bool) helper.Note {
	they, them := "They go", "them"
	if agents+shells == 1 {
		they, them = "It goes", "it"
	}
	body := they + " on in the background; Bento's mark is in the menu bar. Quit and Stop All Agents (⌥⌘Q) stops " + them + "."
	if system != "darwin" {
		body = they + " on in the background; Bento's mark is in the tray. Stop Everything there stops " + them + "."
		if !seen {
			body = they + " on in the background. This desktop shows no tray marks: Settings › Agents in Bento says what goes on."
		}
	}
	return helper.Note{Title: "Still running", Subtitle: keptWords(agents, shells), Body: body}
}

func countAgents(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}

func countShells(n int) string {
	if n == 1 {
		return "1 shell tab"
	}
	return fmt.Sprintf("%d shell tabs", n)
}

type deskHand struct {
	States    []helper.KeptState `json:"states,omitempty"`
	Asked     []string           `json:"asked,omitempty"`
	OpenAgent string             `json:"openAgent,omitempty"`
	Ended     []string           `json:"ended,omitempty"`
	Since     time.Time          `json:"since,omitzero"`
	FirstSaid bool               `json:"firstSaid,omitempty"`
}

func (d *desk) hand() *deskHand {
	d.mu.Lock()
	defer d.mu.Unlock()
	h := &deskHand{OpenAgent: d.openAgent, Ended: slices.Clone(d.ended), Since: d.since, FirstSaid: d.firstSaid}
	for _, st := range d.states {
		h.States = append(h.States, st)
	}
	for term := range d.asked {
		h.Asked = append(h.Asked, term)
	}
	return h
}

func (d *desk) retire() {
	d.mu.Lock()
	d.attached = true
	d.retired = true
	d.mu.Unlock()
	d.show()
}

func (d *desk) take(h *deskHand) {
	if h == nil {
		return
	}
	d.mu.Lock()
	for _, st := range h.States {
		d.states[st.Term] = st
	}
	for _, term := range h.Asked {
		d.asked[term] = true
	}
	d.openAgent, d.ended = h.OpenAgent, h.Ended
	d.firstSaid = h.FirstSaid
	if !h.Since.IsZero() {
		d.since = h.Since
	}
	d.mu.Unlock()
	d.show()
}

func (d *desk) noTray() bool {
	if d == nil || d.port == nil {
		return false
	}
	return d.system == "linux" && !d.port.Seen()
}
