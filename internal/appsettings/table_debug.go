package appsettings

import (
	"slices"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pageDebug = "Debug"

const meterGroup = "Show a meter in the status bar, left of Claude usage"

var meterItems = []Choice{
	{core.MeterCPU, "CPU"},
	{core.MeterMemory, "Memory"},
	{core.MeterGPU, "GPU"},
	{core.MeterTerminals, "Terminals"},
	{core.MeterThread, "Busiest thread"},
}

func debugRows() []Row {
	meter := switchRow("debug.meter", pageDebug, meterGroup, "", AtOnce, switchNeutral,
		func(st core.Settings) bool { return st.Perf.Meter },
		func(s *core.State, b bool) core.Command {
			p := s.Settings.Perf
			p.Meter = b
			return core.SetPerfSettings{Settings: p}
		})
	meter.AgentHelp = "Shows a compact meter of bento's own resource use in the status bar."
	out := []Row{
		choiceRow("debug.keep", pageDebug, "Keep", "How much Performance chart history to keep in memory.", AtOnce, choiceNeutral,
			choices("15", "15 min", "60", "1 h", "240", "4 h"),
			func(s *core.State) string { return strconv.Itoa(keepOf(s.Settings.Perf)) },
			func(s *core.State, v string) core.Command {
				p := s.Settings.Perf
				p.Keep, _ = strconv.Atoi(v)
				return core.SetPerfSettings{Settings: p}
			}),
		meter,
	}
	for _, item := range meterItems {
		r := grouped(meterGroup, switchRow("debug.meter_shows."+item.Value, pageDebug, item.Label, "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.Perf.Shows(item.Value) },
			func(s *core.State, b bool) core.Command { return meterShows(s.Settings.Perf, item.Value, b) }))
		r.AgentHelp = "Whether the status bar meter shows " + item.Label + "."
		out = append(out, r)
	}
	return append(out,
		choiceRow("debug.cpu_marks", pageDebug, "Mark agents and worktrees that use more than", "Shows an orange chip on rows exceeding this share of the whole Mac.", AtOnce, choiceNeutral,
			heatChoices(),
			func(s *core.State) string {
				switch h := s.Settings.Perf.HeatShare; h {
				case core.HeatOff:
					return "off"
				case 0:
					return strconv.Itoa(core.HeatDefault)
				default:
					return strconv.Itoa(h)
				}
			},
			func(s *core.State, v string) core.Command {
				p := s.Settings.Perf
				switch n, _ := strconv.Atoi(v); {
				case v == "off":
					p.HeatShare = core.HeatOff
				case n == core.HeatDefault:
					p.HeatShare = 0
				default:
					p.HeatShare = n
				}
				return core.SetPerfSettings{Settings: p}
			}),
		switchRow("debug.mac_busy", pageDebug, "Say in the status bar when the Mac is busy", "Shown while CPU cores are above 85%.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.Perf.BusyOff },
			func(s *core.State, b bool) core.Command {
				p := s.Settings.Perf
				p.BusyOff = !b
				return core.SetPerfSettings{Settings: p}
			}),
		switchRow("debug.scroll_at_once", pageDebug, "Draw a scroll the moment it arrives", "Instead of waiting for the display's next tick.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.Perf.ScrollOnTick },
			func(s *core.State, b bool) core.Command {
				p := s.Settings.Perf
				p.ScrollOnTick = !b
				return core.SetPerfSettings{Settings: p}
			}),
	)
}

func keepOf(p core.PerfSettings) int {
	if p.Keep <= 0 {
		return 60
	}
	return p.Keep
}

func heatChoices() []Choice {
	out := []Choice{{"off", "Off"}}
	for _, n := range core.HeatChoices {
		out = append(out, Choice{strconv.Itoa(n), strconv.Itoa(n) + "%"})
	}
	return out
}

func meterShows(p core.PerfSettings, item string, on bool) core.Command {
	var items []string
	for _, c := range meterItems {
		shown := p.Shows(c.Value)
		if c.Value == item {
			shown = on
		}
		if shown {
			items = append(items, c.Value)
		}
	}
	p.MeterItems = slices.Clip(items)
	if len(items) == 0 {
		p.Meter, p.MeterItems = false, nil
	}
	return core.SetPerfSettings{Settings: p}
}
