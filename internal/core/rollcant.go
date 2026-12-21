package core

import (
	"cmp"
	"strings"
)

func (s *State) rollCant(p *Pane, place ID) (RollCantWhy, bool) {
	at, ok := s.idxPane(p.ID)
	if !ok {
		return RollCantWhy{}, false
	}
	sp := &s.Spaces[at.sp]
	asks := p.Kind == PaneAgent || p.InSandbox || s.agentByPane(p.ID) != nil
	if w := s.StartStops(sp.ID); asks && w != nil {
		return RollCantWhy{Key: "file:" + string(sp.ID), Why: w.Space + "'s space.yml needs your review",
			Until: "you answer " + w.Space + "'s space.yml", Way: RollWayReview, Label: WayReview, Space: sp.ID}, true
	}
	if f, ok := s.rollEngine(p, place); ok {
		c := RollCantWhy{Key: "engine:" + f.Key, Engine: f.Key}
		if place == "" {
			name := cmp.Or(f.Name, "Docker")
			c.Why, c.Until = name+" isn't running on "+ThisMac, name+" runs"
		} else {
			c.Why, c.Until = "Docker isn't running on "+s.placeName(place), "Docker runs on "+s.placeName(place)
		}
		if f.CanStart() {
			c.Way, c.Label = RollWayStartEngine, "Start "+f.Name
		}
		return c, true
	}
	if q := s.rollFailedBeside(p.ID, sp.ID, place); q != nil {
		c := RollCantWhy{Key: "failed:" + string(sp.ID) + ":" + string(place), Pane: q.ID,
			Why: s.rollWho(q.ID) + " didn't start after its restart", Until: s.rollWho(q.ID) + " starts",
			Way: RollWayTab, Label: "Open Its Tab"}
		if imageFailed(q) {
			c.Why, c.Until = sp.Name+"'s sandbox image didn't build", sp.Name+"'s sandbox image builds"
		}
		if rollOutput(q) != "" {
			c.Way, c.Label = RollWayOutput, "Open Output"
		}
		return c, true
	}
	return RollCantWhy{}, false
}

func rollSandbox(p *Pane, sp *Space) SandboxType {
	switch {
	case p.Kind == PaneAgent && p.Sandbox.Unsandboxed:
		return SandboxNone
	case p.Kind == PaneAgent && p.SandboxPick != nil:
		return *p.SandboxPick
	case (p.Kind == PaneAgent || p.InSandbox) && sp.Sandbox.On():
		return sp.Sandbox.Type
	}
	return SandboxNone
}

func (s *State) rollEngine(p *Pane, place ID) (EngineFact, bool) {
	key := p.EngineWait
	if key == "" && place != "" {
		key = RemEnvEngineKey(place)
	}
	if key == "" {
		return EngineFact{}, false
	}
	f, ok := s.Engine(key)
	return f, ok && f.Down()
}

func (s *State) engineDown(key string) bool {
	f, ok := s.Engine(key)
	return ok && f.Down()
}

func rollStartFailed(p *Pane) bool {
	return p.DidntStart() || p.Sandbox.Phase == PhaseBlocked
}

func (s *State) rollFailedBeside(pane, space, place ID) *Pane {
	for _, r := range s.Rolling {
		if r.Place != place {
			continue
		}
		for _, id := range r.Restarting {
			if id == pane {
				continue
			}
			at, ok := s.idxPane(id)
			if !ok || s.Spaces[at.sp].ID != space {
				continue
			}
			if q := &s.Spaces[at.sp].Worktrees[at.wt].Tabs[at.tab].Panes[at.p]; s.rollFailed(&r, q) {
				return q
			}
		}
	}
	return nil
}

func imageFailed(p *Pane) bool {
	image := func(name string) bool { return name == "Image" || strings.HasPrefix(name, "Image ") }
	for _, st := range p.Sandbox.Steps {
		if st.State == StepFailed && image(st.Name) {
			return true
		}
	}
	return p.Sandbox.Stop != nil && image(p.Sandbox.Stop.Step)
}

func (s *State) rollStopStep(pane ID) string {
	p := s.pane(pane)
	if p == nil {
		return ""
	}
	if st := p.Sandbox.Stop; st != nil && st.Step != "" {
		return st.Step
	}
	for _, st := range p.Sandbox.Steps {
		if st.State == StepFailed {
			return st.Name
		}
	}
	before, _, _ := strings.Cut(p.StartError, ": ")
	return strings.TrimSuffix(before, ".")
}

func rollOutput(p *Pane) string {
	return cmp.Or(p.Sandbox.Log, p.StartErrorOutput)
}

func (s *State) RollOutput(pane ID) (worktree ID, name, text string) {
	_, wt, p, ok := s.Pane(pane)
	if !ok {
		return "", "", ""
	}
	return wt.ID, s.rollWho(pane) + " didn't start", rollOutput(&p)
}

func (s *State) rollWho(pane ID) string {
	at, ok := s.idxPane(pane)
	if !ok {
		name := "shell"
		if ag, ok := s.AgentForPane(pane); ok && ag.Name != "" {
			name = ag.Name
		}
		return name + " in a closed tab"
	}
	sp := &s.Spaces[at.sp]
	wt := &sp.Worktrees[at.wt]
	name := s.rollName(&wt.Tabs[at.tab].Panes[at.p])
	who := name + " in " + sp.Name + " / " + wt.DisplayName()
	for k := range wt.Tabs {
		if k == at.tab {
			continue
		}
		for n := range wt.Tabs[k].Panes {
			q := &wt.Tabs[k].Panes[n]
			if (q.Kind == PaneAgent || q.Kind == PaneShell) && s.rollName(q) == name {
				if title := wt.Tabs[at.tab].Title; title != "" && title != name {
					return who + " · " + title
				}
				return who
			}
		}
	}
	return who
}

func (s *State) rollName(p *Pane) string {
	if ag := s.agentByPane(p.ID); ag != nil && ag.Name != "" {
		return ag.Name
	}
	return "shell"
}
