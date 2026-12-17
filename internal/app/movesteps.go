package app

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type moveSteps struct {
	send func(core.ContinueGoing)
	wait func(name string) (what, who string)
}

func (m moveSteps) plan(names ...string) {
	if m.send != nil {
		m.send(core.ContinueGoing{Plan: names})
	}
}

func (m moveSteps) step(name, detail string) {
	m.stepSent(name, detail, 0, 0)
}

func (m moveSteps) stepSent(name, detail string, sent, size int64) {
	if m.send == nil {
		return
	}
	words := name
	if detail != "" {
		words += " · " + detail
	}
	g := core.ContinueGoing{Words: words, Step: name, Detail: detail, Sent: sent, Size: size}
	if m.wait != nil {
		g.Wait, g.Who = m.wait(name)
	}
	m.send(g)
}

const stepFiles = "Uncommitted files"

func stepConversationFrom(s continueSide) string {
	return "Conversation from " + s.fromRemEnv.remEnv.Name
}

func stepCommitsFrom(s continueSide) string { return "Commits from " + s.fromRemEnv.remEnv.Name }

func stepCommitsTo(s continueSide) string { return "Commits to " + s.to }

func stepIgnored(s continueSide) string { return "Files git ignores to " + s.to }

func continuePlan(s continueSide, commits bool) []string {
	var out []string
	if s.fromRemEnv != nil {
		if !s.fresh {
			out = append(out, stepConversationFrom(s))
		}
		if commits {
			out = append(out, stepCommitsFrom(s))
		}
	}
	if s.onRemEnv && commits {
		out = append(out, stepCommitsTo(s))
	}
	if len(s.ignored) > 0 {
		out = append(out, stepIgnored(s))
	}
	if s.moves || len(s.files) > 0 {
		out = append(out, stepFiles)
	}
	if s.startStep != "" {
		out = append(out, s.startStep)
	}
	return out
}

func stepAhead(h, agent string) string {
	return "Preparing " + h + whileItsTurn(agent)
}

func whileItsTurn(agent string) string {
	if agent == "" {
		return ""
	}
	return " while " + agent + " finishes its turn"
}

func moveStepWait(s continueSide, agent, name string) (what, who string) {
	there, thereWho := core.ThisMac, ""
	if s.onRemEnv {
		there, thereWho = s.toRemEnv, s.toRemEnv
	}
	if s.fromRemEnv != nil {
		from := s.fromRemEnv.remEnv.Name
		switch name {
		case stepConversationFrom(s):
			return from + " is sending " + agent + "'s conversation to This Mac", from
		case stepCommitsFrom(s):
			return "git is bringing the commits from " + from + " to This Mac", from
		}
	}
	switch name {
	case stepCommitsTo(s):
		return "git is sending the commits to " + there, thereWho
	case stepIgnored(s):
		return "bento is copying the files git ignores to " + s.to + " on " + there, thereWho
	case stepFiles:
		return "bento is copying the uncommitted files to " + s.to + " on " + there, thereWho
	case s.startStep:
		return agent + " is starting in " + s.to + " on " + there, thereWho
	case stepAhead(s.toRemEnv, agent):
		return aheadWait(s.toRemEnv, agent)
	case stepAhead(s.toRemEnv, ""):
		return aheadWait(s.toRemEnv, "")
	}
	if s.fromRemEnv != nil {
		switch from := s.fromRemEnv.remEnv.Name; name {
		case stepBringAhead(from, agent):
			return bringWait(from, agent)
		case stepBringAhead(from, ""):
			return bringWait(from, "")
		}
	}
	return "", ""
}

func stepBringAhead(h, agent string) string {
	return "Fetching from " + h + whileItsTurn(agent)
}

func bringWait(h, agent string) (what, who string) {
	return h + " sends This Mac what it can now" + soItIsShort(agent), h
}

func aheadWait(h, agent string) (what, who string) {
	return "bento sends " + h + " what it can now" + soItIsShort(agent), h
}

func soItIsShort(agent string) string {
	if agent == "" {
		return ""
	}
	return ", so the move is short once the turn ends"
}

func moveStepsWords(steps []core.StartStep, now time.Time) []string {
	var out []string
	for _, s := range steps {
		line := s.Name
		if s.Detail != "" {
			line += " · " + s.Detail
		}
		switch s.State {
		case core.StepDone:
			out = append(out, "done: "+line+" ("+s.Took.Round(time.Second).String()+")")
		case core.StepNow:
			out = append(out, "now: "+line+" ("+now.Sub(s.Began).Round(time.Second).String()+")")
		case core.StepFailed:
			out = append(out, "failed: "+line)
		case core.StepNotHere:
			out = append(out, "not here: "+line)
		default:
			out = append(out, "next: "+line)
		}
	}
	return out
}

func moveContext() (context.Context, context.CancelFunc) {
	return context.WithCancel(git.Urgent(context.Background()))
}
