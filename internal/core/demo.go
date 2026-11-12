package core

type SetDemoUnfinished struct{ On bool }

type DemoUnfinishedChanged struct{ On bool }

func (SetDemoUnfinished) isCommand()   {}
func (DemoUnfinishedChanged) isEvent() {}

func (a *applier) applyDemo(cmd Command) error {
	switch c := cmd.(type) {
	case SetDemoUnfinished:
		if a.s.DemoUnfinished == c.On {
			return nil
		}
		a.s.DemoUnfinished = c.On
		a.emit(DemoUnfinishedChanged{On: c.On})
		return nil
	}
	return ErrUnknownCommand
}
