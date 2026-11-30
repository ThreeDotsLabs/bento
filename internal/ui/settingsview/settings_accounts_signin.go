package settingsview

import (
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) signInLastOf(a core.Account) (core.SignInLast, bool, bool) {
	if !a.BrowserSignIn() || !u.SignInsSet() || a.Agent.Name() != string(core.AgentClaude) {
		return core.SignInLast{}, false, false
	}
	l, ok := u.SignInLast(a.ID)
	return l, ok, true
}

func (u *SettingsView) signInLastLine(a core.Account, l core.SignInLast, used bool, now time.Time) (string, testResult) {
	switch {
	case !used:
		return "Not used yet", testNone
	case l.Works:
		return "Works · last request " + core.ClockOf(l.At), testDone
	case l.Trouble.Renewal != "":
		return "bento couldn't renew " + a.Name + " at " + core.ClockOf(l.At) + ": " + strings.TrimSuffix(l.Trouble.Renewal, "."), testFailed
	}
	return "Refused " + uiview.AgoWords(now.Sub(l.At)) + ": " + strings.TrimSuffix(l.Trouble.RefusedWhy(l.Why), "."), testFailed
}

func (u *SettingsView) signInLastRows(a core.Account, l core.SignInLast, used bool) []layout.FlexChild {
	var rows []layout.FlexChild
	note := func(id, text string) {
		rows = append(rows, kit.Vspace(3), layout.Rigid(u.Area(id, u.detailNote(text))))
	}
	switch {
	case !used:
		note("account-sign-in-unused", "No agent has made a request with it since bento started.")
	case !l.Works:
		var lines []string
		switch {
		case l.Trouble.TryAgain():
			lines = append(lines, l.Trouble.Step())
		case l.Trouble.Renewal != "" && !l.Trouble.RenewAgain.IsZero():
			lines = append(lines, "bento tries again on the next request after "+core.ClockOf(l.Trouble.RenewAgain)+".")
		}
		var who []string
		for _, id := range l.Waiting {
			if w := u.State().AgentWhere(id); w != "" {
				who = append(who, w)
			}
		}
		switch len(who) {
		case 0:
		case 1:
			lines = append(lines, who[0]+" waits for it.")
		default:
			lines = append(lines, andWords(who)+" wait for it.")
		}
		if len(lines) > 0 {
			note("account-sign-in-step", strings.Join(lines, " "))
		}
		if place := l.Trouble.Place; place != "" {
			note("account-sign-in-place", "bento reads it from "+place+".")
		}
	}
	if a.ID == core.TerminalAccountID(core.AgentClaude) {
		if how := u.claudeHow(); how != "" {
			note("account-sign-in-how", how)
		}
	}
	return rows
}

func (u *SettingsView) claudeHow() string {
	auth, ok := u.ClaudeAuth()
	if !ok {
		return ""
	}
	switch {
	case !auth.LoggedIn:
		return "claude in your terminal isn't signed in."
	case auth.KeySource != "" && auth.KeySource != "/login managed key":
		where := auth.KeySource
		switch auth.KeySource {
		case "ANTHROPIC_API_KEY":
			where = "ANTHROPIC_API_KEY in your shell"
		case "apiKeyHelper":
			where = "apiKeyHelper in its settings"
		}
		return "claude in your terminal uses a key from " + where + ": billed per token by the API Console, not your plan."
	}
	line := "claude in your terminal signs in with its " + kit.CmpOr(auth.Method, "claude.ai") + " sign-in"
	if auth.Email != "" {
		line += " (" + auth.Email + ")"
	}
	if auth.ConfigSet && auth.ConfigDir != "" {
		line += ", kept for the config folder " + auth.ConfigDir + " (CLAUDE_CONFIG_DIR in your shell)"
	}
	return line + "."
}

func (u *SettingsView) signInRefused(a core.Account) (refused, tryAgain bool) {
	l, used, ok := u.signInLastOf(a)
	if !ok || !used || l.Works {
		return false, false
	}
	return true, l.Trouble.TryAgain()
}

func (u *SettingsView) refusedLine(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 6}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Danger, "✕").Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
		)
	}
}
