package settingsview

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	reportFormatURL = "https://github.com/ThreeDotsLabs/bento/tree/main/proto/bento/reports/v1"
	reportServerURL = "https://github.com/ThreeDotsLabs/bento/tree/main/backend/analytics"
)

type analyticsView struct {
	showing                int
	format, server, folder widget.Clickable
	shown, lang, under     string
	notes                  map[int]uiview.LineNote
	list                   widget.List
	read                   time.Time
}

const reportHeight = 400

const (
	showCounted = iota
	showLast
)

func (u *SettingsView) analyticsPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageAnalytics)
	u.analyticsRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) analyticsRows(b *PageRows) {
	s := &u.Settings
	v := &s.analyticsView
	rec, offBy := u.AnalyticsRecorder(), u.AnalyticsOffBy()

	b.Group("sharing", "Sharing", nil)
	share := LookRow{ID: "settings:analytics", Label: "Share usage counts", Control: u.boolSwitch("settings:analytics", &s.analytics)}
	if offBy != "" {
		share.Grey = offBy + " is set where bento started: nothing is counted or sent while it is."
	}
	share = u.macRow("analytics.share", share)
	share.Line = strings.TrimSpace(share.Line + "\n" + "Anonymous counts of feature usage and errors sent to Three Dots Labs. Only numbers, nothing that identifies you.")
	b.Row(share, "")
	b.Row(LookRow{ID: "settings:analytics-why", Fact: true, Label: "Why we ask",
		Says: "Counts show which features you use and where setups fail (such as sign-in or sandbox errors)."}, "")
	ask := LookRow{ID: "settings:analytics-no-track", Label: "Ask agents not to track", Control: u.boolSwitch("settings:analytics-no-track", &s.askNotToTrack)}
	ask = u.macRow("analytics.ask_not_to_track", ask)
	ask.Line = strings.TrimSpace(ask.Line + "\n" + "Sets DO_NOT_TRACK=1 and agent telemetry opt-outs for new sessions (disables Claude Code feature flags like /\u2060ship, /\u2060steward, /\u2060restart, and synced skills). Tools like Cursor and Gemini must be disabled in their own settings.")
	b.Row(ask, "")

	b.StressedGroup("transparency", "Transparency", nil)
	const countsOnly = "Counts only: how many times since the report before, never in what order."
	b.OnPage(0, func(gtx layout.Context) layout.Dimensions {
		return flowMiddle(gtx, 12, 6, u.NoteColour(countsOnly, theme.TextDim), func(gtx layout.Context) layout.Dimensions {
			return u.LookTrack(gtx, "settings:analytics-show", []string{"counted", "last"}, []string{"Counted so far", "The last report sent"}, v.showing, kit.ArrowChooses,
				func(i int) { v.showing, v.read, v.list.Position = i, time.Time{}, layout.Position{} })
		})
	})
	b.found("settings:analytics-show", "Counted so far, The last report sent", countsOnly)
	b.OnPage(8, func(gtx layout.Context) layout.Dimensions { return u.analyticsText(gtx, rec) })

	b.Group("holds", "Everything a report can hold", nil)
	b.Row(LookRow{ID: "settings:analytics-anonymous", Fact: true, Label: "Anonymous",
		Says: oswords.Say("No names, paths, or text. Persistent facts about this Mac (sizes, versions) are rounded. Each field is explained below.")}, "")
	openFormat := func() { u.Sink().Push(core.OpenURL{URL: reportFormatURL}) }
	b.Row(LookRow{ID: "settings:analytics-format", Fact: true, Label: "The format", Control: clickTo(&v.format, openFormat, u.smallButton(&v.format, "settings:analytics-format", "Open the Report Format…")),
		Says: oswords.Say("Counts across 28 areas (agents, sign-in, sandboxes, shipping…), basic facts about this Mac, time to the first working agent and the first pull request on a new install, bento's own crashes, and startup times. Nothing else.")}, "")
	b.Row(LookRow{ID: "settings:analytics-numbers", Fact: true, Label: "Only numbers",
		Says: "Every value is a number (counts, sizes, durations, versions, or numeric IDs like 2 for Linux). No field can hold text."}, "")
	b.Row(LookRow{ID: "settings:analytics-actions", Fact: true, Label: "How you reach things",
		Says: "Which bento actions you use (shortcut, menu, Find Action, or click). Never typed text; copying, pasting, and scrolling aren't counted."}, "")
	b.Row(LookRow{ID: "settings:analytics-languages", Fact: true, Label: "Languages",
		Says: "File counts by common language (Go, TypeScript, Markdown…) inferred from file names. Unlisted languages count as other; no file names or extensions are sent."}, "")
	b.Row(LookRow{ID: "settings:analytics-fingerprint", Fact: true, Label: "Not a fingerprint",
		Says: oswords.Say("Nothing that uniquely identifies your Mac: memory, CPU cores, CPU speed, and space counts are rounded down; OS and agent versions omit patch numbers. Only behaviour-changing settings are included, never fonts, sizes, colours, paths, or names.")}, "")
	b.Row(LookRow{ID: "settings:analytics-code", Fact: true, Label: "bento's own code",
		Says: "Unexpected crashes report a bento source-file hash and line number (for example, internal/app/sandbox_start.go is 2727410017), never paths to your files."}, "")
	b.Row(LookRow{ID: "settings:analytics-star", Fact: true, Label: "The star ask",
		Says: "Counts how the GitHub star prompt was answered (Shown, Star, Already Starred, Not Now, No Thanks, Undo). Never records your GitHub account or star status."}, "")
	b.Row(LookRow{ID: "settings:analytics-never", Fact: true, Label: "Never counted",
		Says: "What you type, copy, paste or scroll; names, paths, prompts and code."}, "")

	b.Group("where", "Where it goes", nil)
	b.Row(LookRow{ID: "settings:analytics-id", Label: "The random id", Fact: true, Control: u.installID(rec.ID()),
		Line: oswords.Say("Random, made on this Mac. No account or machine identifiers. Groups reports from this install; deleted when sharing is off.")}, cmpOr(rec.ID(), noID))
	b.Row(LookRow{ID: "settings:analytics-address", Fact: true, Label: "IP address",
		Says: "bento's servers store only your country; Cloudflare forwards just the country for rate limiting."}, "")
	openServer := func() { u.Sink().Push(core.OpenURL{URL: reportServerURL}) }
	b.Row(LookRow{ID: "settings:analytics-server", Fact: true, Label: "The server", Control: clickTo(&v.server, openServer, u.smallButton(&v.server, "settings:analytics-server", "Open the Server's Code…")),
		Says: "The server code is in bento's repository."}, "")
	b.Row(LookRow{ID: "settings:analytics-when", Fact: true, Label: "When",
		Says: "Sent on quit, daily, after an error, when your first agent finishes its first turn, or at the next start after bento crashed or was force-quit. No account, token, or cookie is sent. Start bento with DO_NOT_TRACK=1 to turn sharing off."}, "")
	dir := u.AnalyticsDir()
	reveal := func() { u.Sink().Push(core.OpenLink{Target: dir, Kind: core.LinkURL}) }
	folder := oswords.Say("Show in Finder")
	b.Row(LookRow{ID: "settings:analytics-folder", Fact: true, Label: "What was sent", Control: clickTo(&v.folder, reveal, u.smallButton(&v.folder, "settings:analytics-folder", folder)),
		Says: "Every report of the last 7 days in " + dir + "/reports: as it was sent (.binpb), and as text to read (.txt)."}, "")
	b.Entry("settings:analytics-folder", folder)
}

const noID = "None: sharing is off."

func (u *SettingsView) installID(id string) layout.Widget {
	if strings.TrimSpace(id) == "" {
		return u.Area("settings:analytics-id-value", u.PlainValue(noID, true))
	}
	return u.Area("settings:analytics-id-value", u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, id).Layout)
}

func (u *SettingsView) analyticsText(gtx layout.Context, rec *analytics.Recorder) layout.Dimensions {
	v := &u.Settings.analyticsView
	if now := u.Now(); now.Sub(v.read) >= time.Second {
		v.read = now
		v.refresh(rec)
	}
	box := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.Area("settings:analytics-box", func(gtx layout.Context) layout.Dimensions {
			return u.CodeFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, gtx.Dp(reportHeight)
				v.list.Axis = layout.Vertical
				return u.MaterialList(gtx, &v.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return u.Area("settings:analytics-text", func(gtx layout.Context) layout.Dimensions {
						if v.lang == "" {
							return u.CodeText(gtx, "settings:analytics-text", "", v.shown, v.notes)
						}
						return u.ReportText(gtx, "settings:analytics-text", v.shown, v.notes)
					})(gtx)
				})
			})
		})(gtx)
	}
	if v.under == "" {
		return box(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(box),
		kit.Vspace(4),
		layout.Rigid(u.Area("settings:analytics-text-line", u.NoteColour(v.under, theme.TextDim))),
	)
}

func (v *analyticsView) refresh(rec *analytics.Recorder) {
	var shown analytics.Shown
	under := ""
	switch v.showing {
	case showCounted:
		shown = rec.Counted()
		if rec.Sharing() {
			under = countedLine(rec)
		}
	case showLast:
		if recent := rec.Recent(); len(recent) > 0 {
			shown, under = recent[0].Shown, sentLine(recent[0])
		}
	}
	v.shown, v.lang, v.under, v.notes = strings.TrimRight(shown.Text, "\n"), "textproto", under, nil
	if v.shown == "" {
		v.shown, v.lang = nothingYet(rec), ""
	}
	for i, b := range shown.Balloons {
		if v.notes == nil {
			v.notes = map[int]uiview.LineNote{}
		}
		v.notes[i] = uiview.LineNote{Column: b.Column, Text: oswords.Say(b.Says)}
	}
}

func countedLine(rec *analytics.Recorder) string {
	since, reports := rec.CountedSince()
	from := "Since " + since.Local().Format("15:04")
	switch reports {
	case 0:
	case 1:
		from += ", 1 report sent"
	default:
		from += fmt.Sprintf(", %d reports sent", reports)
	}
	next := "They go in the next report"
	if reports > 0 {
		next = "What's new goes in the next one"
	}
	return fmt.Sprintf("%s, %d bytes so far. %s: when you quit, once a day, or after an error.", from, proto.Size(rec.Counts()), next)
}

func sentLine(m analytics.Made) string {
	at := m.At.Local().Format("15:04 Jan 2")
	if why := triggerWords(m.Trigger); why != "" {
		return fmt.Sprintf("Sent %s, %s. %d bytes.", at, why, m.Bytes)
	}
	return fmt.Sprintf("Sent %s. %d bytes.", at, m.Bytes)
}

func nothingYet(rec *analytics.Recorder) string {
	if !rec.Sharing() {
		return "Nothing: sharing is off."
	}
	return "Nothing yet."
}

func triggerWords(t reportpb.Trigger) string {
	switch t {
	case reportpb.Trigger_TRIGGER_DAILY:
		return "as the daily report"
	case reportpb.Trigger_TRIGGER_QUIT:
		return "when bento quit"
	case reportpb.Trigger_TRIGGER_FAILURE:
		return "after an error"
	case reportpb.Trigger_TRIGGER_ONBOARDING_DONE:
		return "when your first agent finished its first turn"
	case reportpb.Trigger_TRIGGER_UNEXPECTED_QUIT:
		return "at the start after bento crashed or was force-quit"
	}
	return ""
}

func clickTo(c *widget.Clickable, do func(), button layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if c.Clicked(gtx) {
			do()
		}
		return button(gtx)
	}
}

func cmpOr(s, or string) string {
	if strings.TrimSpace(s) == "" {
		return or
	}
	return s
}
