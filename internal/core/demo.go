package core

import "time"

type SetDemoUnfinished struct{ On bool }

type DemoUnfinishedChanged struct{ On bool }

func (SetDemoUnfinished) isCommand()   {}
func (DemoUnfinishedChanged) isEvent() {}

type SetFirstWindowUnanswered struct{ On bool }

type FirstWindowUnansweredChanged struct{ On bool }

func (SetFirstWindowUnanswered) isCommand()   {}
func (FirstWindowUnansweredChanged) isEvent() {}

type SetDemoPlaying struct {
	On bool
	At time.Time
}

func (SetDemoPlaying) isCommand() {}

func (a *applier) applyDemo(cmd Command) error {
	switch c := cmd.(type) {
	case SetDemoUnfinished:
		if a.s.DemoUnfinished == c.On {
			return nil
		}
		a.s.DemoUnfinished = c.On
		a.emit(DemoUnfinishedChanged{On: c.On})
		return nil
	case SetFirstWindowUnanswered:
		if a.s.FirstWindowUnanswered == c.On {
			return nil
		}
		a.s.FirstWindowUnanswered = c.On
		a.emit(FirstWindowUnansweredChanged{On: c.On})
		return nil
	case SetDemoPlaying:
		if a.s.DemoPlaying == c.On {
			return nil
		}
		a.s.DemoPlaying = c.On
		for i := range a.s.Notices {
			n := &a.s.Notices[i]
			switch {
			case n.Until.IsZero():
			case c.On && !n.Held:
				n.Held, n.Left = true, max(n.Until.Sub(c.At), 0)
			case !c.On && n.Held:
				n.Until, n.Left, n.Held = c.At.Add(max(n.Left, NoticeLinger)), 0, false
				a.moveCloseDeadline(*n)
			}
		}
		a.emit(NoticesChanged{})
		return nil
	}
	return ErrUnknownCommand
}
