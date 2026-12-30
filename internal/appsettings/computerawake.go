package appsettings

import "github.com/ThreeDotsLabs/bento/internal/core"

const ComputerAwakeKey = "computer.keep_awake"

func computerAwakeRows() []Row {
	row := func(key, label, help, agentHelp string, get func(core.ComputerAwakeSettings) bool, set func(*bool) core.SetComputerAwake) Row {
		r := switchRow(key, pageAgents, label, help, AtOnce, switchNeutral,
			func(st core.Settings) bool { return get(st.ComputerAwake) },
			func(_ *core.State, b bool) core.Command { return set(&b) })
		r.AgentHelp, r.AlwaysAsks, r.Group = agentHelp, true, "This Mac"
		return r
	}
	return []Row{
		row(ComputerAwakeKey, core.ComputerAwakeLabel, "The display can still turn off and lock. Quitting Bento ends it.",
			"Holds off the computer's idle sleep while an agent that runs on it works or left a command running, on power. Agents on a remote environment never count.",
			func(c core.ComputerAwakeSettings) bool { return c.On },
			func(b *bool) core.SetComputerAwake { return core.SetComputerAwake{On: b} }),
		row("computer.awake_on_battery", "On battery too", "Until the battery is down to 20%.",
			"Only while "+ComputerAwakeKey+" is on. It covers the closed lid too.",
			func(c core.ComputerAwakeSettings) bool { return c.Battery },
			func(b *bool) core.SetComputerAwake { return core.SetComputerAwake{Battery: b} }),
		row("computer.awake_lid_closed", "Also with the lid closed", "",
			"Only while "+ComputerAwakeKey+" is on: on power, and on battery where computer.awake_on_battery is on.",
			func(c core.ComputerAwakeSettings) bool { return !c.LidOff },
			func(b *bool) core.SetComputerAwake { return core.SetComputerAwake{Lid: b} }),
		row("computer.awake_while_waiting", "Also while an agent waits for you", "",
			"Only while "+ComputerAwakeKey+" is on. Off, an agent that waits for a permission, a question or a card doesn't keep the computer awake; a command it left running does.",
			func(c core.ComputerAwakeSettings) bool { return c.Waiting },
			func(b *bool) core.SetComputerAwake { return core.SetComputerAwake{Waiting: b} }),
		row("computer.keep_display_on", "Keep the display on too", "For when a locked screen stops an agent, like a password manager that locks its SSH agent. The screen won't lock by itself then.",
			"Only while "+ComputerAwakeKey+" is on.",
			func(c core.ComputerAwakeSettings) bool { return c.Display },
			func(b *bool) core.SetComputerAwake { return core.SetComputerAwake{Display: b} }),
	}
}
