package ui

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

var engineActionIDs = map[keymap.Action][]string{
	keymap.EngineStart:        {"engine-start", "engine-try-again"},
	keymap.EngineDontStart:    {"engine-dont-start"},
	keymap.EngineOpen:         {"engine-open"},
	keymap.EngineInterruptAll: {"engine-interrupt-all"},
	keymap.EngineRestart:      {"engine-restart"},
	keymap.RemEnvTryAgain:     {"reach-try-again"},
}

func engineActionCmd(s *core.State, act keymap.Action, now time.Time) (core.Command, bool) {
	ids := engineActionIDs[act]
	for _, l := range append(s.EngineLines(now), s.ReachLines(now)...) {
		for _, a := range l.Actions {
			for _, id := range ids {
				if a.ID == id {
					return a.Cmd, true
				}
			}
		}
	}
	if act == keymap.RemEnvTryAgain {
		for _, f := range s.Reach {
			if f.Phase == core.ReachDown && f.Shown() {
				return core.TryRemEnvAgain{RemEnv: f.RemEnv}, true
			}
		}
	}
	return nil, false
}
