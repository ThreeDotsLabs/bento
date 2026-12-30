package settingsview

import (
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

var PerfRanges = []struct {
	Name string
	D    time.Duration
}{
	{"1 min", time.Minute},
	{"5 min", 5 * time.Minute},
	{"15 min", 15 * time.Minute},
	{"1 h", time.Hour},
}

type PerfView struct {
	RangeBtns []widget.Clickable
	RangeIdx  int
	Pause     widget.Clickable
	Paused    bool
	FrozenAt  time.Time

	CopyText     widget.Clickable
	Profile      widget.Clickable
	OpenTab      widget.Clickable
	Gear         widget.Clickable
	GearOpen     bool
	Meter        widget.Bool
	ScrollAtOnce widget.Bool
	meterItem    map[string]*widget.Bool
	KeepBtns     []widget.Clickable
	Heat         widget.Bool
	HeatBtns     []widget.Clickable
	Busy         widget.Bool
	Reveal       string
	TerminalsY   int
	InTab        bool
	Sandboxes    widget.Clickable

	List     widget.List
	Hover    time.Time
	hands    []*kit.Pointed
	Hovering bool
	HoverIn  int
	tags     []*int
	Plots    []*chartPlot

	rows             map[string]*widget.Clickable
	Expanded         map[string]bool
	Hidden           map[string]bool
	startCharts      map[string]*flameChart
	ZoomFrom, ZoomTo time.Time
	DragFrom, DragTo time.Time
	Dragging         bool
	ResetZoom        widget.Clickable
}

func (v *PerfView) Init() {
	if v.rows == nil {
		v.rows = map[string]*widget.Clickable{}
		v.Expanded = map[string]bool{}
		v.Hidden = map[string]bool{}
		v.meterItem = map[string]*widget.Bool{}
		v.List.Axis = layout.Vertical
		v.RangeBtns = make([]widget.Clickable, len(PerfRanges))
		v.KeepBtns = make([]widget.Clickable, len(PerfKeeps))
		v.HeatBtns = make([]widget.Clickable, len(core.HeatChoices))
		v.RangeIdx = 1
	}
}

var PerfKeeps = []struct {
	Name string
	Mins int
}{
	{"15 min", 15},
	{"1 h", 60},
	{"4 h", 240},
}

func (v *PerfView) MeterBool(item string, on bool) *widget.Bool {
	b, ok := v.meterItem[item]
	if !ok {
		b = &widget.Bool{Value: on}
		v.meterItem[item] = b
	}
	return b
}

func (v *PerfView) Row(id string) *widget.Clickable {
	if c, ok := v.rows[id]; ok {
		return c
	}
	c := &widget.Clickable{}
	v.rows[id] = c
	return c
}

func (v *PerfView) Tag(n int) *int {
	for len(v.tags) <= n {
		v.tags = append(v.tags, new(int))
	}
	return v.tags[n]
}

func (v *PerfView) Hand(n int) *kit.Pointed {
	for len(v.hands) <= n {
		v.hands = append(v.hands, &kit.Pointed{})
	}
	return v.hands[n]
}

func (v *PerfView) Chart(n int) *chartPlot {
	for len(v.Plots) <= n {
		v.Plots = append(v.Plots, &chartPlot{})
	}
	return v.Plots[n]
}

func (v *PerfView) Window(now time.Time) (time.Duration, time.Time) {
	if v.Zoomed() {
		return v.ZoomTo.Sub(v.ZoomFrom), v.ZoomTo
	}
	d := PerfRanges[v.RangeIdx].D
	if v.Paused && !v.FrozenAt.IsZero() {
		return d, v.FrozenAt
	}
	return d, now.Truncate(time.Second)
}

func (v *PerfView) Zoomed() bool {
	return !v.ZoomFrom.IsZero() && v.ZoomTo.After(v.ZoomFrom)
}

func (v *PerfView) HoverSample(samples []perf.Sample) (perf.Sample, bool) {
	if len(samples) == 0 {
		return perf.Sample{}, false
	}
	if !v.Hovering {
		return samples[len(samples)-1], true
	}
	best, bestGap := samples[0], time.Duration(math.MaxInt64)
	for _, s := range samples {
		if gap := Abs(s.At.Sub(v.Hover)); gap < bestGap {
			best, bestGap = s, gap
		}
	}
	return best, true
}

func Abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func (v *PerfView) SeedSettings(p core.PerfSettings) {
	v.Meter.Value = p.Meter
	v.ScrollAtOnce.Value = !p.ScrollOnTick
	v.Heat.Value = p.HeatShare != core.HeatOff
	v.Busy.Value = !p.BusyOff
	for _, item := range PerfMeterItems {
		v.MeterBool(item.ID, p.Shows(item.ID)).Value = p.Shows(item.ID)
	}
}

var PerfMeterItems = []struct{ ID, Name string }{
	{core.MeterCPU, "CPU"},
	{core.MeterMemory, "Memory"},
	{core.MeterGPU, "GPU"},
	{core.MeterTerminals, "Terminals"},
	{core.MeterThread, "Busiest thread"},
}

func (v *PerfView) ChosenItems(cur core.PerfSettings) []string {
	out := make([]string, 0, len(PerfMeterItems))
	for _, item := range PerfMeterItems {
		if v.MeterBool(item.ID, cur.Shows(item.ID)).Value {
			out = append(out, item.ID)
		}
	}
	return out
}
