package core

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (p Pane) DidntStart() bool {
	return p.Kind == PaneAgent && p.StartError != "" && !p.StartErrorAttach && !p.StartErrorStopped && p.StopLeft == nil
}

type DidntStart struct {
	Head string
	Why  string
	Said string
}

func (d DidntStart) Sentence() string {
	out := d.Head + "."
	for _, part := range []string{d.Why, d.Said} {
		if part != "" {
			out += " " + part
		}
	}
	return out
}

func DidntStartWords(display, startError string) DidntStart {
	d := DidntStart{Head: display + " didn't start"}
	why, programs := said.Split(startError)
	d.Said = programs
	for _, head := range []string{d.Head, "The agent didn't start"} {
		if why == head || why == head+"." {
			return d
		}
		for _, sep := range []string{": ", ". "} {
			if rest, ok := strings.CutPrefix(why, head+sep); ok {
				d.Why = upperFirst(rest)
				return d
			}
		}
	}
	d.Why = why
	return d
}

func (s *State) DidntStart(paneID ID) (DidntStart, bool) {
	p := s.pane(paneID)
	if p == nil || !p.DidntStart() {
		return DidntStart{}, false
	}
	name := ""
	if ag := s.agentByPane(paneID); ag != nil {
		name = ag.Name
	}
	d := DidntStartWords(AgentKindOfName(name).Display(), p.StartError)
	if p.StartTries > 1 {
		d.Head += " again"
	}
	return d, true
}

func TriesWords(n int) string {
	switch {
	case n < 2:
		return ""
	case n == 2:
		return "tried twice"
	}
	return "tried " + strconv.Itoa(n) + " times"
}
