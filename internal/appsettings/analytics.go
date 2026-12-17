package appsettings

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pageAnalytics = "Analytics"

func analyticsRows() []Row {
	share := switchRow("analytics.share", pageAnalytics, "Share usage counts",
		"Sends anonymous usage counts and error summaries to Three Dots Labs. Off deletes stored reports.",
		AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.AnalyticsOff },
		func(_ *core.State, on bool) core.Command { return core.SetAnalytics{On: on} })
	share.AgentHelp = "Every value is a number; Settings › Analytics shows each report."
	share.AlwaysAsks = true
	ask := switchRow("analytics.ask_not_to_track", pageAnalytics, "Ask agents not to track",
		"Sets DO_NOT_TRACK=1 and agent telemetry opt-outs for new sessions (disables some Claude Code features like /ship and synced skills).",
		NewTabs, switchNeutral,
		func(st core.Settings) bool { return st.AskNotToTrack },
		func(_ *core.State, on bool) core.Command { return core.SetAskNotToTrack{On: on} })
	ask.AgentHelp = "Also sets Copilot, Kiro, Qwen, Aider, and Goose opt-out variables and Codex analytics.enabled=false; disables Claude Code /ship, /steward, /restart, claude import, and synced skills. Cursor, Amp, Gemini, droid, and Cline ignore these."
	ask.AlwaysAsks = true
	ask.cardLine = func(v string) string {
		if on, err := strconv.ParseBool(v); err == nil && !on {
			return "Agents started from now on may send their own telemetry again."
		}
		return "Claude Code then turns off /ship, /steward, /restart and synced skills."
	}
	return []Row{share, ask}
}
