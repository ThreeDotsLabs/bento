package core

type CopyText struct{ Text string }

type ShowCrashLog struct{}

func (CopyText) isCommand()     {}
func (ShowCrashLog) isCommand() {}
