package core

import (
	"fmt"
	"slices"
)

const PanePerf PaneKind = "perf"

const PerfTabTitle = "Performance"

type OpenPerformance struct{}

func (OpenPerformance) isCommand() {}

func perfTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PanePerf {
			return t
		}
	}
	return nil
}

type PerfSettings struct {
	Meter        bool     `json:"meter,omitempty"`
	MeterItems   []string `json:"meterItems,omitempty"`
	Keep         int      `json:"keep,omitempty"`
	ScrollOnTick bool     `json:"scrollOnTick,omitempty"`
	HeatShare    int      `json:"heatShare,omitempty"`
	BusyOff      bool     `json:"busyOff,omitempty"`
}

const HeatOff = -1

const HeatDefault = 25

var HeatChoices = []int{10, HeatDefault, 50}

func (p PerfSettings) HeatThreshold() float64 {
	switch p.HeatShare {
	case HeatOff:
		return 0
	case 0:
		return HeatDefault
	}
	return float64(p.HeatShare)
}

const (
	MeterCPU       = "cpu"
	MeterMemory    = "memory"
	MeterGPU       = "gpu"
	MeterTerminals = "terminals"
	MeterThread    = "thread"
)

func (p PerfSettings) MeterShown() []string {
	if len(p.MeterItems) == 0 {
		return []string{MeterCPU, MeterMemory}
	}
	return p.MeterItems
}

func (p PerfSettings) Shows(item string) bool {
	for _, i := range p.MeterShown() {
		if i == item {
			return true
		}
	}
	return false
}

type SetPerfSettings struct{ Settings PerfSettings }

func (SetPerfSettings) isCommand() {}

func (a *applier) applyPerf(cmd Command) error {
	switch c := cmd.(type) {
	case SetPerfSettings:
		n := c.Settings
		for _, item := range n.MeterItems {
			switch item {
			case MeterCPU, MeterMemory, MeterGPU, MeterTerminals, MeterThread:
			default:
				return ValidationError{fmt.Sprintf("unknown meter item %q", item)}
			}
		}
		if n.Keep < 0 {
			return ValidationError{"the history length must not be negative"}
		}
		if n.HeatShare != 0 && n.HeatShare != HeatOff && !slices.Contains(HeatChoices, n.HeatShare) {
			return ValidationError{fmt.Sprintf("marking from %d%% of the Mac is not one of the choices", n.HeatShare)}
		}
		a.s.Settings.Perf = n
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}
