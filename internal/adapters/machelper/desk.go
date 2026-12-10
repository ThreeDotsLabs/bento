package machelper

import (
	"cmp"
	"context"
	"fmt"
	"maps"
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
	port     helper.Desk
	endTerms func(ids []string)
	now      func() time.Time

	mu        sync.Mutex
	attached  bool
	retired   bool
	states    map[string]helper.KeptState
	asked     map[string]bool
	openAgent string
	ended     []string
	shown     bool
	fronts    map[string]int
	running   map[string]bool
	group     *deskGroup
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

func newDesk(port helper.Desk, endTerms func([]string)) *desk {
	return &desk{port: port, endTerms: endTerms, now: time.Now, states: map[string]helper.KeptState{}, asked: map[string]bool{}}
}

const shellsEvery = time.Second

func (d *desk) watchShells(ctx context.Context, fronts func() map[string]int) {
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
				d.looked(fronts())
			}
		}
	}
}

func (d *desk) looked(fronts map[string]int) {
	d.mu.Lock()
	running := map[string]bool{}
	for term, pgrp := range fronts {
		if d.fronts[term] == pgrp {
			running[term] = true
		}
	}
	changed := !maps.Equal(running, d.running)
	d.fronts, d.running = fronts, running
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

func (d *desk) attach(on bool) (openAgent string, ended []string) {
	d.mu.Lock()
	d.attached = on || d.retired
	if on {
		openAgent, ended = d.openAgent, d.ended
		d.openAgent, d.ended = "", nil
		d.asked = map[string]bool{}
		d.fronts, d.running = nil, nil
	}
	d.mu.Unlock()
	d.show()
	return openAgent, ended
}

func (d *desk) handBack(openAgent string, ended []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.openAgent == "" {
		d.openAgent = openAgent
	}
	d.ended = append(slices.Clone(ended), d.ended...)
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
		d.port.Notify(*note)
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
		d.port.Notify(*note)
	}
	d.show()
}

func (d *desk) noteOf(st helper.KeptState, detail string) *helper.Note {
	return &helper.Note{Title: "Needs permission", Subtitle: st.Name, Body: st.Place + "\n" + detail, Click: d.opener(st.AgentID)}
}

const markNamed = 5

func (d *desk) show() {
	if d.port == nil {
		return
	}
	d.mu.Lock()
	var waiting []helper.KeptState
	working := 0
	for _, st := range d.states {
		switch st.Status {
		case helper.StatusWorking:
			working++
		case helper.StatusWaiting:
			waiting = append(waiting, st)
		}
	}
	shells := 0
	for term := range d.running {
		if _, agent := d.states[term]; !agent {
			shells++
		}
	}
	agents := len(d.states) > 0
	up := !d.attached && working+len(waiting)+shells > 0
	was := d.shown
	d.shown = up
	d.mu.Unlock()
	if !up {
		if was {
			d.port.HideMark()
		}
		return
	}
	slices.SortFunc(waiting, func(a, b helper.KeptState) int { return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.Term, b.Term)) })
	var rows []helper.MarkRow
	for i, st := range waiting {
		if i == markNamed {
			rows = append(rows, helper.MarkRow{Text: fmt.Sprintf("and %d more waiting", len(waiting)-markNamed)})
			break
		}
		rows = append(rows, helper.MarkRow{Text: cmp.Or(st.Row, st.Name) + " · waiting for you", Open: d.opener(st.AgentID)})
	}
	if working > 0 {
		rows = append(rows, helper.MarkRow{Text: countAgents(working) + " working"})
	}
	if shells > 0 {
		rows = append(rows, helper.MarkRow{Text: countShells(shells) + " running"})
	}
	m := helper.Mark{Rows: rows, Open: d.port.OpenBento}
	if agents {
		m.EndAll = d.endAll
	}
	d.port.ShowMark(m)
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

func (d *desk) endAll() {
	d.mu.Lock()
	var terms []string
	for term := range d.states {
		terms = append(terms, term)
	}
	d.mu.Unlock()
	if len(terms) == 0 {
		return
	}
	if !d.port.Confirm(helper.Alert{
		Title:   "Stop " + countAgents(len(terms)) + "?",
		Message: "They run in bento's helper while bento is closed. A turn in progress stops with them and can't be brought back.",
		Confirm: "Stop All Agents",
	}) {
		return
	}
	d.endTerms(terms)
	d.mu.Lock()
	for _, term := range terms {
		delete(d.states, term)
		delete(d.asked, term)
	}
	d.ended = append(d.ended, terms...)
	d.mu.Unlock()
	d.show()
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
}

func (d *desk) hand() *deskHand {
	d.mu.Lock()
	defer d.mu.Unlock()
	h := &deskHand{OpenAgent: d.openAgent, Ended: slices.Clone(d.ended)}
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
	d.mu.Unlock()
	d.show()
}
