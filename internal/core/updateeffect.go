package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type UpdateEffect struct {
	Place    ID
	From, To semver.Version
	AtOnce   bool
	Panes    []RollingPane
	Words    string
	Without  string
}

func (s *State) UpdateEffectOf(place ID, from, to semver.Version, table []Change, handsOver bool) UpdateEffect {
	e := UpdateEffect{Place: place, From: from, To: to, AtOnce: !handsOver || from.MajorBelow(to)}
	by := laggingBy{now: to, from: from, table: table, all: e.AtOnce, update: true}
	var lacks []Change
	s.eachPaneAt(place, func(p *Pane) {
		if place == "" && p.HelperTerm == "" {
			return
		}
		rp, ok := s.paneLagsBy(p, place, by)
		if !ok {
			return
		}
		e.Panes = append(e.Panes, rp)
		if !e.AtOnce {
			l, _, _ := s.paneLacks(p, s.agentByPane(p.ID), place, by)
			for _, c := range l {
				if !slices.Contains(lacks, c) {
					lacks = append(lacks, c)
				}
			}
		}
	})
	slices.SortStableFunc(lacks, func(x, y Change) int { return x.Version.Compare(y.Version) })
	var gives, takes []Change
	for _, c := range lacks {
		if c.Without != "" {
			takes = append(takes, Change{Words: c.Without})
			continue
		}
		gives = append(gives, c)
	}
	e.Words, e.Without = ChangeWords(gives), ChangeWords(takes)
	return e
}

func (e UpdateEffect) KeepsEverything() bool {
	return !e.AtOnce && len(e.Panes) == 0
}

func (e UpdateEffect) Agents() int {
	n := 0
	for _, p := range e.Panes {
		if p.Agent {
			n++
		}
	}
	return n
}

func (e UpdateEffect) Shells() int { return len(e.Panes) - e.Agents() }

func (e UpdateEffect) Ends() []string {
	if !e.AtOnce {
		return nil
	}
	var out []string
	for _, p := range e.Panes {
		if !p.Agent && p.Program != "" {
			out = append(out, p.Program)
		}
	}
	return out
}

func (e UpdateEffect) EndsSomething() bool { return e.AtOnce && len(e.Panes) > 0 }

func (e UpdateEffect) Sentence(lead, where string) string {
	switch {
	case e.AtOnce && len(e.Panes) == 0:
		return lead + " ends nothing: nothing runs " + where + " now."
	case e.AtOnce:
		return RestartAllWords(where, e.Agents(), e.Shells(), e.Ends())
	case len(e.Panes) == 0:
		return lead + " keeps everything working."
	}
	n := len(e.Panes)
	then, starts := "restart one by one when idle", "start"
	if n == 1 {
		then, starts = "restarts when idle", "starts"
	}
	if e.Words != "" {
		then += ", to get " + e.Words
	}
	if e.Without != "" {
		then += ", and " + starts + " without " + e.Without
	}
	return fmt.Sprintf("%s keeps everything working; then the %s %s %s.", lead, panesWords(e.Agents(), e.Shells(), false), where, then)
}

func RestartAllWords(where string, agents, shells int, ends []string) string {
	s := "It restarts everything " + where + " at once: " + panesWords(agents, shells, true)
	if len(ends) > 0 {
		verb := " ends"
		if len(ends) > 1 {
			verb = " end"
		}
		s += ", where " + joinWords(ends) + verb
	}
	return s + "."
}

func panesWords(agents, shells int, conversations bool) string {
	var parts []string
	if agents > 0 {
		a := fmt.Sprintf("%d agents", agents)
		if conversations {
			a += " (their conversations go on)"
		}
		if agents == 1 {
			a = "1 agent"
			if conversations {
				a += " (its conversation goes on)"
			}
		}
		parts = append(parts, a)
	}
	if shells > 0 {
		sh := fmt.Sprintf("%d shell tabs", shells)
		if shells == 1 {
			sh = "1 shell tab"
		}
		parts = append(parts, sh)
	}
	return strings.Join(parts, " and ")
}

func joinWords(w []string) string {
	if len(w) < 2 {
		return strings.Join(w, "")
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

func (w RollingWords) RestartAllSheet(where string) string {
	out := []string{"It restarts everything " + where + " at once."}
	for _, p := range w.View.Waiting {
		if p.Agent && p.Waits == RollWaitsAnswer {
			out = append(out, w.Who(p.PaneID)+" waits for your answer: its question is dropped; it starts again with its conversation and gets the Resume prompt at once.")
			continue
		}
		out = append(out, w.forceSentence(p))
	}
	return strings.Join(out, " ")
}

type AskUpdateRemEnvNow struct{ ID ID }

func (AskUpdateRemEnvNow) isCommand() {}

func (a *applier) applyUpdateEffect(cmd Command) error {
	switch cmd.(type) {
	case AskUpdateRemEnvNow:
		return ValidationError{"an update that restarts everything is confirmed in the view"}
	}
	return ErrUnknownCommand
}

func (w RollingWords) WhoAll() []string {
	out := make([]string, 0, len(w.View.Waiting))
	for _, p := range w.View.Waiting {
		out = append(out, w.Who(p.PaneID))
	}
	return out
}

func (w RollingWords) ThenRestart() string {
	var parts []string
	agent, prompt := false, false
	for _, p := range w.View.Waiting {
		switch {
		case p.Agent:
			if !agent {
				parts = append(parts, "an agent at its turn's end")
			}
			agent = true
		case p.Program != "":
			parts = append(parts, p.Program+" in "+w.where(p.PaneID)+" when it ends")
		default:
			if !prompt {
				parts = append(parts, "a shell at its prompt")
			}
			prompt = true
		}
	}
	return "each when it is idle: " + strings.Join(parts, ", ")
}
