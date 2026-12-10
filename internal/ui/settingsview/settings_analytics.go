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
	share.Line = strings.TrimSpace(share.Line + "\n" + "How often you use each part of bento, and where it fails. It goes to Three Dots Labs, who make bento. It's fully anonymous: every value is a number, and nothing in it can tell us who you are.")
	b.Row(share, "")
	b.Row(LookRow{ID: "settings:analytics-why", Label: "Why we ask",
		Says: "Nobody likes it when the tool they use every day changes the thing they reach for most. These counts tell us what you actually use, so we improve it rather than move it or take it away, and where bento lets you down (a sign-in that won't go through, a sandbox that won't start), so we fix that first."}, "")
	ask := LookRow{ID: "settings:analytics-no-track", Label: "Ask agents not to track", Control: u.boolSwitch("settings:analytics-no-track", &s.askNotToTrack)}
	ask = u.macRow("analytics.ask_not_to_track", ask)
	ask.Line = strings.TrimSpace(ask.Line + "\n" + "Sets DO_NOT_TRACK=1 for the agents and terminals bento starts from now on, tells Codex analytics.enabled=false, and asks Copilot, Kiro, Qwen, Aider and Goose by their own variables. Claude Code then also turns off its feature flags: /\u2060ship, /\u2060steward, /\u2060restart, claude import and skills synced from claude.ai stop working there. Cursor, Amp, Gemini, droid and Cline can't be asked this way: turn their telemetry off in their own settings.")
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
	b.Row(LookRow{ID: "settings:analytics-anonymous", Label: "Anonymous",
		Says: oswords.Say("Nothing in a report can identify you: no names, paths or text, and what lasts (the Mac's sizes, versions) is rounded. The rows below say how, field by field.")}, "")
	openFormat := func() { u.Sink().Push(core.OpenURL{URL: reportFormatURL}) }
	b.Row(LookRow{ID: "settings:analytics-format", Label: "The format", Control: clickTo(&v.format, openFormat, u.smallButton(&v.format, "settings:analytics-format", "Open the Report Format…")),
		Says: oswords.Say("Counts in 26 areas (agents, sign-in, sandboxes, shipping…), the facts about this Mac (its environment), how long a new install took to its first working agent, bento's own crashes and how long things take to start: these fields and no others.")}, "")
	b.Row(LookRow{ID: "settings:analytics-numbers", Label: "Only numbers",
		Says: "Every value is a number: a count, a size, a time, a version, or a number standing for a name in bento's public list (2 is Linux). No field can hold text; a test in bento fails if one is added."}, "")
	b.Row(LookRow{ID: "settings:analytics-actions", Label: "How you reach things",
		Says: "For each of bento's actions, how often you ran it by its shortcut, from a menu, from Find Action or with a click. Never which keys you type or on what text: only that an action of bento's ran, and how. Copying, pasting and scrolling are not counted at all."}, "")
	b.Row(LookRow{ID: "settings:analytics-languages", Label: "Languages",
		Says: "How many files you edit, commit or review in each of the most used languages (Go, TypeScript, Markdown…), told from the file's name by GitHub's public list of languages. Every other file counts as other: its language, name or extension is never sent."}, "")
	b.Row(LookRow{ID: "settings:analytics-fingerprint", Label: "Not a fingerprint",
		Says: oswords.Say("Nothing that makes your Mac recognisable on its own: memory, cores, the CPU's speed and how many spaces you have go rounded down, the system's and the agents' versions without the patch, and of your settings only the ones that change how bento works, never fonts, sizes, colours, paths or names.")}, "")
	b.Row(LookRow{ID: "settings:analytics-code", Label: "bento's own code",
		Says: "When bento itself crashes or fails in a way it has no name for, it says where in its own source code: a file number and a line. The number is made from the file's path in bento's public repository (internal/app/sandbox_start.go is 2727410017), so you can check it; it can never point to a file of yours."}, "")
	b.Row(LookRow{ID: "settings:analytics-star", Label: "The star ask",
		Says: "How the ask for a star on bento's repository was answered: shown, Star, Already Starred, Not Now, No Thanks, the page opened, Undo, as counts. Never which GitHub account; bento never reads whether you starred."}, "")
	b.Row(LookRow{ID: "settings:analytics-never", Label: "Never counted",
		Says: "What you type, copy, paste or scroll; names, paths, prompts and code."}, "")

	b.Group("where", "Where it goes", nil)
	b.Row(LookRow{ID: "settings:analytics-id", Label: "The random id", Control: u.installID(rec.ID()),
		Line: oswords.Say("Made from random numbers on this Mac and from nothing else: not your accounts, not Claude's or Codex's sign-in files, not the Mac's name or serial number. We have no way to identify you from it; it only tells us that two reports came from the same bento. Turning sharing off deletes it.")}, cmpOr(rec.ID(), noID))
	b.Row(LookRow{ID: "settings:analytics-address", Label: "IP address",
		Says: "We keep only the country: our servers never see your IP. Cloudflare, in front of them, sees it as it sees every website's visitors, to stop floods of requests, and passes on only the country."}, "")
	openServer := func() { u.Sink().Push(core.OpenURL{URL: reportServerURL}) }
	b.Row(LookRow{ID: "settings:analytics-server", Label: "Our server", Control: clickTo(&v.server, openServer, u.smallButton(&v.server, "settings:analytics-server", "Open the Server's Code…")),
		Says: "Its code is in bento's repository next to the app's: what it keeps and what it drops, line by line."}, "")
	b.Row(LookRow{ID: "settings:analytics-when", Label: "When",
		Says: "When you quit, once a day, after something fails, and when your first agent finishes its first turn. If bento crashed or was force-quit, what it had counted goes at the next start. Each says when it was sent, to the second. Nothing else travels with it: no account, token or cookie. DO_NOT_TRACK=1 where bento starts turns sharing off; turning it off changes nothing else in bento."}, "")
	dir := u.AnalyticsDir()
	reveal := func() { u.Sink().Push(core.OpenLink{Target: dir, Kind: core.LinkURL}) }
	folder := oswords.Say("Show in Finder")
	b.Row(LookRow{ID: "settings:analytics-folder", Label: "What was sent", Control: clickTo(&v.folder, reveal, u.smallButton(&v.folder, "settings:analytics-folder", folder)),
		Says: "Every report of the last 7 days in " + dir + "/reports: as it was sent (.binpb), and as text to read (.txt)."}, "")
	b.Entry("settings:analytics-folder", folder)
}

const noID = "none: sharing is off"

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
	next := "goes in the next report"
	if reports > 0 {
		next = "what's new goes in the next one"
	}
	return fmt.Sprintf("%s · %s: when you quit, once a day, or after something fails · %d bytes so far", from, next, proto.Size(rec.Counts()))
}

func sentLine(m analytics.Made) string {
	at := m.At.Local().Format("15:04 Jan 2")
	if why := triggerWords(m.Trigger); why != "" {
		return fmt.Sprintf("Sent %s, %s · %d bytes", at, why, m.Bytes)
	}
	return fmt.Sprintf("Sent %s · %d bytes", at, m.Bytes)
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
		return "after something failed"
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
