package core

import (
	"reflect"
	"time"
)

type ComputerAwakeStatus struct {
	Known            bool
	Rule             ComputerAwakeRule
	Power            ComputerPower
	Held             bool
	Since            time.Time
	Refused, Blocked bool
	Lid              ComputerLid
	Display          bool
	BySelf           []string
}

type ComputerLid string

const (
	ComputerLidOK        ComputerLid = ""
	ComputerLidOldDaemon ComputerLid = "daemon"
	ComputerLidRefused   ComputerLid = "refused"
)

type ComputerAwakeNow struct{ Status ComputerAwakeStatus }

type ComputerAwakeChanged struct{}

func (ComputerAwakeNow) isCommand()   {}
func (ComputerAwakeChanged) isEvent() {}

func OnlyComputerAwake(cmd Command) bool {
	_, ok := cmd.(ComputerAwakeNow)
	return ok
}

func (a *applier) computerAwakeNow(c ComputerAwakeNow) {
	if reflect.DeepEqual(a.s.ComputerAwake, c.Status) {
		return
	}
	a.s.ComputerAwake = c.Status
	a.emit(ComputerAwakeChanged{})
}
