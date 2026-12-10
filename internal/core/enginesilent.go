package core

import (
	"fmt"
	"slices"
	"time"
)

const EngineSilentAfter = 60 * time.Second

const EngineQuitWait = 20 * time.Second

type EngineSilence struct {
	Since                       time.Time
	Panes, Held                 []ID
	CanRestart                  bool
	Hand, QuitHand              string
	Asking, Quitting, DidntQuit bool
	QuitAt                      time.Time
}

type EngineSilent struct {
	Key, Name, App string
	RemEnv         ID
	Since          time.Time
	Panes, Held    []ID
	CanRestart     bool
	Hand, QuitHand string
}

type EngineAnswers struct{ Key string }

type CheckEngine struct{ Key string }

type AskRestartEngine struct {
	Key  string
	Open bool
}

type RestartEngine struct{ Key string }

type EngineDidntQuit struct{ Key string }

func (EngineSilent) isCommand()     {}
func (EngineAnswers) isCommand()    {}
func (CheckEngine) isCommand()      {}
func (AskRestartEngine) isCommand() {}
func (RestartEngine) isCommand()    {}
func (EngineDidntQuit) isCommand()  {}

type EngineRestartAsked struct{ Key string }

func (EngineRestartAsked) isEvent() {}

var errEngineAnswers = ValidationError{"that engine answers: there is nothing to try again or restart"}

func (a *applier) applyEngineSilent(cmd Command) error {
	switch c := cmd.(type) {
	case EngineSilent:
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
		if f.Down() {
			return nil
		}
		first := f.Silent == nil
		if first {
			f.Silent = &EngineSilence{Since: c.Since}
		}
		sl := f.Silent
		a.paneChanged(sl.Held)
		sl.Panes, sl.Held = a.livePanes(c.Panes), a.livePanes(c.Held)
		sl.CanRestart, sl.Hand, sl.QuitHand = c.CanRestart, c.Hand, c.QuitHand
		if !sl.CanRestart {
			sl.Asking = false
		}
		a.paneChanged(sl.Held)
		if first {
			title, lines := a.s.engineSilentWords(*f, a.now)
			a.emit(EngineLogged{Event: "engine-silent", Key: f.Key, Name: f.Name, Detail: title + " · " + lines[0]})
		}
		a.engineSaid(f)
		return nil
	case EngineAnswers:
		f := a.s.engine(c.Key)
		if f == nil || f.Silent == nil {
			return nil
		}
		a.engineQuietSilence(f)
		a.engineSaid(f)
		return nil
	case CheckEngine:
		f := a.s.engine(c.Key)
		if f == nil || f.Silent == nil && !f.Down() {
			return errEngineAnswers
		}
		a.emit(EngineCheckAsked{Key: f.Key})
		return nil
	case AskRestartEngine:
		f := a.s.engine(c.Key)
		if f == nil || f.Silent == nil {
			if !c.Open {
				return nil
			}
			return errEngineAnswers
		}
		if c.Open && !f.Silent.CanRestart {
			return ValidationError{"bento can't restart " + f.Name + ": " + f.Silent.Hand}
		}
		f.Silent.Asking = c.Open && !f.Silent.Quitting
		a.emit(EnginesChanged{})
		return nil
	case RestartEngine:
		f := a.s.engine(c.Key)
		if f == nil || f.Silent == nil {
			return errEngineAnswers
		}
		sl := f.Silent
		if !sl.CanRestart {
			return ValidationError{"bento can't restart " + f.Name + ": " + sl.Hand}
		}
		if sl.Quitting {
			return nil
		}
		sl.Quitting, sl.QuitAt, sl.DidntQuit, sl.Asking = true, a.now, false, false
		a.emit(EngineRestartAsked{Key: f.Key})
		a.emit(EngineLogged{Event: "engine-restart", Key: f.Key, Name: f.Name, Detail: "Restart " + f.Name})
		a.engineSaid(f)
		return nil
	case EngineDidntQuit:
		f := a.s.engine(c.Key)
		if f == nil || f.Silent == nil || !f.Silent.Quitting {
			return nil
		}
		f.Silent.Quitting, f.Silent.DidntQuit = false, true
		a.emit(EngineLogged{Event: "engine-didnt-quit", Key: f.Key, Name: f.Name, Detail: f.Name + " didn't quit"})
		a.engineSaid(f)
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) engineQuietSilence(f *EngineFact) {
	if f.Silent == nil {
		return
	}
	a.paneChanged(f.Silent.Held)
	f.Silent = nil
	a.emit(EnginesChanged{})
}

func (a *applier) livePanes(ids []ID) []ID {
	var out []ID
	for _, id := range ids {
		if a.s.pane(id) != nil && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (a *applier) paneChanged(ids []ID) {
	for _, id := range ids {
		a.emit(PaneChanged{id})
	}
}

func (s *State) EngineSilentOfPane(paneID ID) (EngineFact, bool) {
	for _, f := range s.Engines {
		if f.Silent != nil && !f.Down() && slices.Contains(f.Silent.Held, paneID) && s.pane(paneID) != nil {
			return f, true
		}
	}
	return EngineFact{}, false
}

func (s *State) EngineSilentWaiting(f EngineFact) (agents, shells int) {
	if f.Silent == nil {
		return 0, 0
	}
	for _, id := range f.Silent.Panes {
		p := s.pane(id)
		switch {
		case p == nil:
		case p.Kind == PaneAgent:
			agents++
		default:
			shells++
		}
	}
	return agents, shells
}

func EngineSilentTitle(f EngineFact) string {
	if f.Silent != nil && f.Silent.DidntQuit {
		return f.Name + " didn't quit"
	}
	since := ""
	if f.Silent != nil && !f.Silent.Since.IsZero() {
		since = " since " + f.Silent.Since.Local().Format("15:04")
	}
	return f.Name + " doesn't answer" + since
}

func EngineSilentBody(agents, shells int) string {
	if agents+shells == 0 {
		return "What bento starts in it waits for it."
	}
	return HelperSilentBody(agents, shells)
}

func EngineQuittingWords(took time.Duration) string {
	took = max(took, 0)
	return fmt.Sprintf("quitting it… %d:%02d", int(took/time.Minute), int(took%time.Minute/time.Second))
}

func (s *State) engineSilentWords(f EngineFact, now time.Time) (string, []string) {
	sl := f.Silent
	if sl.DidntQuit {
		return EngineSilentTitle(f), []string{sl.QuitHand}
	}
	agents, shells := s.EngineSilentWaiting(f)
	lines := []string{EngineSilentBody(agents, shells)}
	switch {
	case sl.Quitting:
		lines = append(lines, EngineQuittingWords(now.Sub(sl.QuitAt)))
	case !sl.CanRestart && sl.Hand != "":
		lines = append(lines, sl.Hand)
	}
	return EngineSilentTitle(f), lines
}

func (s *State) engineSilentLine(f EngineFact, now time.Time) EngineLine {
	title, lines := s.engineSilentWords(f, now)
	l := EngineLine{Key: f.Key, Title: title, Lines: lines, Silent: true}
	try := EngineAction{ID: "engine-try-again", Label: "Try Again", Primary: true, Cmd: CheckEngine{Key: f.Key}}
	switch sl := f.Silent; {
	case sl.Quitting:
		l.Busy, l.Ticks = true, true
	case sl.DidntQuit && f.CanStart():
		l.Actions = []EngineAction{try, {ID: "engine-open", Label: "Open " + f.Name, Cmd: OpenEngineApp{Key: f.Key}}}
	case sl.CanRestart && !sl.DidntQuit:
		l.Actions = []EngineAction{try, {ID: "engine-restart", Label: "Restart " + f.Name + "…", Cmd: AskRestartEngine{Key: f.Key, Open: true}}}
	default:
		l.Actions = []EngineAction{try}
	}
	return l
}

func EngineSilentTabBar(f EngineFact, program string) string {
	return "Waiting for " + f.Name + ", which doesn't answer. How " + program + " ended shows when it does."
}

func RestartEngineTitle(f EngineFact, agents, shells int) string {
	switch {
	case agents+shells == 0:
		return "Restart " + f.Name + "?"
	case agents > 0 && shells > 0:
		return "Restart " + f.Name + ", " + keptCount(agents, shells) + "?"
	}
	return "Restart " + f.Name + " and " + keptCount(agents, shells) + "?"
}

func RestartEngineMessage(f EngineFact) string {
	again := "starts it again"
	if f.CanStart() {
		again = "opens it again"
	}
	return "bento quits " + f.Name + " and " + again + ". Each agent comes back with its conversation; a command it ran is not run again."
}

func RestartEngineLabel(f EngineFact, agents, shells int) string {
	switch {
	case agents == 1:
		return "Restart " + f.Name + " and 1 Agent"
	case agents > 1:
		return fmt.Sprintf("Restart %s and %d Agents", f.Name, agents)
	case shells == 1:
		return "Restart " + f.Name + " and 1 Shell Tab"
	case shells > 1:
		return fmt.Sprintf("Restart %s and %d Shell Tabs", f.Name, shells)
	}
	return "Restart " + f.Name
}
