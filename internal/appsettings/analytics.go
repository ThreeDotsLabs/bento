package appsettings

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pageAnalytics = "Analytics"

func analyticsRows() []Row {
	share := switchRow("analytics.share", pageAnalytics, "Share usage counts",
		"How often you use each part of bento, and where it fails, sent to Three Dots Labs, who make bento. Anonymous: every value is a number, and Settings › Analytics shows each report. Off deletes what bento kept of them.",
		AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.AnalyticsOff },
		func(_ *core.State, on bool) core.Command { return core.SetAnalytics{On: on} })
	share.AlwaysAsks = true
	ask := switchRow("analytics.ask_not_to_track", pageAnalytics, "Ask agents not to track",
		"Sets DO_NOT_TRACK=1 and each agent's own variable (Copilot, Kiro, Qwen, Aider, Goose) for the agents and terminals bento starts after the change, and tells Codex analytics.enabled=false. Claude Code then also turns off its feature flags: /ship, /steward, /restart, claude import and skills synced from claude.ai stop working in it. Cursor, Amp, Gemini, droid and Cline read none of these: their own settings turn theirs off. Off sets none of them, and leaves a DO_NOT_TRACK of your own environment as it is.",
		NewTabs, switchNeutral,
		func(st core.Settings) bool { return st.AskNotToTrack },
		func(_ *core.State, on bool) core.Command { return core.SetAskNotToTrack{On: on} })
	ask.AlwaysAsks = true
	ask.cardLine = func(v string) string {
		if on, err := strconv.ParseBool(v); err == nil && !on {
			return "Agents started from now on may send their own telemetry again."
		}
		return "Claude Code then turns off /ship, /steward, /restart and synced skills."
	}
	return []Row{share, ask}
}
