package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type SignInTabs interface {
	SignInTab(paneID core.ID) (core.SignInTabView, bool)
	CancelSignInTab(paneID core.ID)
	RetrySignInTab(paneID core.ID)
	KeepSignInTabOpen(paneID core.ID)
}

func (u *UI) SetSignInTabs(s SignInTabs) { u.signInTabs = s }

func (u *UI) signInTabOf(paneID core.ID) (core.SignInTabView, bool) {
	if u.signInTabs == nil {
		return core.SignInTabView{}, false
	}
	return u.signInTabs.SignInTab(paneID)
}

func signInTabWords(v core.SignInTabView, now time.Time) (title, line string) {
	acc := v.Account.Name
	switch v.State {
	case core.SignInWaiting:
		title = "Sign in to " + acc + " with your browser"
		line = v.Program + "'s own sign-in, on this Mac."
		if v.Mac {
			line = v.Program + "'s own sign-in, on this Mac: it signs in the terminal's " + programWord(v) + " too."
		}
		if v.Adding {
			line += " " + acc + " is added to Settings › Accounts once you're signed in."
		}
		line += " Three steps below; this tab closes by itself when it's done."
	case core.SignInDone:
		done := " works again"
		if v.Adding {
			done = " added"
		}
		title = "Signed in · " + acc + done
		if v.Email != "" {
			title = "Signed in as " + v.Email + " · " + acc + done
		}
		line = "Its agents go on with their next message. Nothing restarted."
		if v.Adding {
			line = "It's in Settings › Accounts. No agent moved to it: pick it there for new agents, or in the usage popup for one."
		}
		switch len(v.Agents) {
		case 0:
		case 1:
			line = v.Agents[0] + " goes on with its next message. Nothing restarted."
		default:
			line = andWords(v.Agents) + " go on with their next message. Nothing restarted."
		}
		if !v.CloseAt.IsZero() {
			line += " This tab closes in " + secondsLeft(v.CloseAt.Sub(now)) + "."
		}
	case core.SignInOther:
		who := v.Email
		if v.Org != "" {
			who += " (" + v.Org + ")"
		}
		title = "You signed in as " + who + ", not " + acc
		line = "Nothing was kept: " + acc + " still needs its own sign-in. Sign in with " + acc + "'s login, or add " + cmpOr(v.Email, "that account") + " as an account of its own."
	case core.SignInStopped:
		title = v.Why
		line = acc + " still needs a new sign-in; its balloon is back."
		if v.Adding {
			line = "No account was added: " + acc + " comes only with its sign-in. Try Again signs in once more."
		}
	case core.SignInUnread:
		title = v.Program + " signed in, but bento couldn't read the sign-in"
		line = upperFirst(v.Why) + " · nothing kept: " + acc + " still needs a new sign-in."
		if v.Adding {
			line = upperFirst(v.Why) + " · nothing kept: no account was added."
		}
	}
	return title, line
}

func programWord(v core.SignInTabView) string {
	if v.Account.Agent.Name() == string(core.AgentCodex) {
		return "codex"
	}
	return "claude"
}

func secondsLeft(d time.Duration) string {
	s := int((d + time.Second - 1) / time.Second)
	if s < 0 {
		s = 0
	}
	return itoa(s) + " s"
}

func (u *UI) signInTabBar(pane core.Pane) slotView {
	v, _ := u.signInTabOf(pane.ID)
	id := "sign-in-tab-bar:" + string(pane.ID)
	title, _ := signInTabWords(v, u.now)
	bar := slotView{strip: id, accent: theme.Batch, icon: u.icons.lock, iconInk: theme.Batch, textID: id, text: title, ink: theme.Text, bold: true}
	tabs := u.signInTabs
	retry := stripAction{id: "btn:sign-in-tab-retry", label: "Try Again", primary: true, chord: u.barChord(),
		tip: "The sign-in starts over in this tab, in a new throwaway folder.", do: func() { tabs.RetrySignInTab(pane.ID); u.wakeAt(u.now) }}
	switch v.State {
	case core.SignInWaiting:
		bar.loading, bar.keeps = true, true
		bar.note = clock(u.now.Sub(v.Started))
		u.wakeAt(v.Started.Add(u.now.Sub(v.Started).Truncate(time.Second) + time.Second))
		tip := "The sign-in stops: nothing is kept, and " + v.Account.Name + "'s balloon comes back."
		if v.Adding {
			tip = "The sign-in stops: nothing is kept, and no account is added."
		}
		cancel := stripAction{id: "btn:sign-in-tab-cancel", label: cancelSignInLabel, tip: tip,
			do: func() { tabs.CancelSignInTab(pane.ID); u.wakeAt(u.now) }}
		bar.actions = []stripAction{cancel}
		if v.Link != "" {
			ctl := u.signInControlsOf("sign-in-tab:" + string(pane.ID))
			link := v.Link
			bar.actions = []stripAction{{id: "btn:sign-in-tab-copy-link", label: u.copyLinkWords(ctl, u.now), keeps: true,
				tip: "Paste it into a browser on this Mac: the sign-in comes back to this tab.", do: func() {
					u.pendingCopy, ctl.copied = link, u.now
					u.wakeAt(u.now)
				}}, cancel}
		}
	case core.SignInDone:
		bar.icon, bar.iconInk, bar.accent = u.icons.checkOK, sbGreen(), sbGreen()
		if !v.CloseAt.IsZero() {
			u.wakeAt(v.CloseAt)
			bar.actions = []stripAction{{id: "btn:sign-in-tab-keep", label: "Keep Open", tip: "This tab stays open; close it when you're done.",
				do: func() { tabs.KeepSignInTabOpen(pane.ID); u.wakeAt(u.now) }}}
		}
	case core.SignInOther:
		bar.iconInk, bar.accent = sbAmber(), sbAmber()
		add := stripAction{id: "btn:sign-in-tab-add", label: "Add " + cmpOr(v.Email, "Account") + "…",
			tip: "Settings › Accounts, to add it as an account of its own: nothing of this sign-in was kept.", do: func() { u.openSettingsAt(pageAccounts) }}
		if v.Email != "" {
			email := v.Email
			add.tip = "Signs " + email + " in as a Claude plan of its own, named " + u.freeAccountName(email) + ", in a sign-in tab like this one: nothing of this sign-in was kept, so the browser asks once more. " + v.Account.Name + " still needs its own sign-in."
			add.do = func() { u.addEmailSignIn(email) }
		}
		bar.actions = []stripAction{add, retry}
	case core.SignInStopped:
		bar.iconInk, bar.accent = theme.TextDim, theme.BorderLight
		bar.bold = false
		bar.actions = []stripAction{retry}
	case core.SignInUnread:
		bar.iconInk, bar.accent = sbRed(), sbRed()
		details := v.Details
		copyDetails := stripAction{id: "btn:sign-in-tab-details", label: "Copy Details", keeps: true,
			tip: "What bento couldn't read, for a bug report: no token is in it.", do: func() { u.pendingCopy = details; u.wakeAt(u.now) }}
		bar.actions = []stripAction{copyDetails, retry}
	}
	return bar
}

func (u *UI) freeAccountName(email string) string {
	name := email
	for i := 2; ; i++ {
		if _, taken := u.state.AccountNamed("", core.AgentClaude, name); !taken {
			return name
		}
		name = email + " " + itoa(i)
	}
}

func (u *UI) addEmailSignIn(email string) {
	if u.accountsSrc == nil {
		u.openSettingsAt(pageAccounts)
		return
	}
	acc := core.Account{Name: u.freeAccountName(email), Agent: core.AgentClaude, Kind: core.AccountPlan, Way: core.WayBrowser}
	if err := u.accountsSrc.AddAccountSignIn(u.now, acc, email); err != nil {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "bento couldn't add " + email, Body: err.Error(), Info: true}})
	}
	u.wakeAt(u.now)
}

func signInGuideWords(v core.SignInTabView) (steps []string, why string, points []string) {
	acc := v.Account.Name
	codex := v.Account.Agent.Name() == string(core.AgentCodex)
	page := "claude.ai"
	if codex {
		page = "OpenAI's page"
	}
	first := "Sign in on the page that opened in your browser"
	if v.Email != "" {
		first += " (" + v.Email + " is filled in)"
	}
	steps = []string{
		first + ". No page? Copy Link and open it in a browser on this Mac.",
		"If the page shows a code, paste it at the bottom of this tab and press Return.",
		"Wait: bento takes it from here.",
	}
	if codex {
		steps[1] = "If this tab shows a code instead, enter it on the page it names."
	}
	switch {
	case v.Mac:
		why = "This is the terminal's own sign-in: this tab runs " + programWord(v) + "'s normal login, and it signs in the " + programWord(v) + " you use in a terminal too. bento reads it afterwards and adds it to its agents' requests."
		points = []string{
			"No agent can read or copy it: agents get a placeholder, bento adds the sign-in on the way out.",
			"One sign-in for every agent on " + acc + ".",
			"You type your password only on " + page + ".",
			"The terminal's " + programWord(v) + " is signed in with it, as a login in a terminal would.",
			"Take it back with " + programWord(v) + "'s own sign-out in a terminal.",
		}
	case codex:
		why = "Agents never hold the sign-in: bento keeps it in " + acc + "'s own Codex folder and adds it to their requests. This tab runs Codex's normal login into that folder."
		points = []string{
			"No agent can read or copy it.",
			"One sign-in for every agent on " + acc + ", renewed by bento.",
			"You type your password only on " + page + ".",
			"The terminal's own codex isn't touched.",
			"Take it back in Settings › Accounts › " + acc + ".",
		}
	default:
		why = "Agents never hold the sign-in: bento keeps it in the Keychain and adds it to their requests. This tab is Claude Code's normal login; Anthropic's answer passes through bento, which keeps it, and the claude here gets a placeholder."
		points = []string{
			"No agent can read or copy it.",
			"One sign-in for every agent on " + acc + ", renewed by bento.",
			"You type your password only on " + page + "; bento sees what Anthropic sends back.",
			"The terminal's own claude isn't touched.",
			"Take it back in Settings › Accounts › " + acc + ".",
		}
	}
	return steps, why, points
}

func (u *UI) signInGuide(gtx layout.Context, pane core.Pane) layout.Dimensions {
	v, ok := u.signInTabOf(pane.ID)
	if !ok {
		return layout.Dimensions{}
	}
	_, line := signInTabWords(v, u.now)
	para := func(id, s string, ink colour, size unit.Sp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, size, ink, s)
			l.MaxLines, l.LineHeightScale = 0, 1.4
			return u.area(id, l.Layout)(gtx)
		})
	}
	item := func(id, mark, s string, ink colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, mark).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, ink, s)
					l.MaxLines, l.LineHeightScale = 0, 1.4
					return u.area(id, l.Layout)(gtx)
				}),
			)
		})
	}
	head := func(id, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.area(id, u.label(theme.FontUIBold, theme.TextSize, theme.Text, s).Layout)(gtx)
		})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		if v.State != core.SignInWaiting {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, para("sign-in-tab-line", line, theme.TextDim, theme.TextSizeNote))
		}
		steps, why, points := signInGuideWords(v)
		todo := []layout.FlexChild{head("sign-in-guide-todo", "What to do"), vspace(6)}
		for i, s := range steps {
			todo = append(todo, item("sign-in-guide-step-"+itoa(i+1), itoa(i+1), s, theme.Text), vspace(2))
		}
		kept := []layout.FlexChild{head("sign-in-guide-why", "Why the sign-in runs here, and what bento keeps"), vspace(6),
			para("sign-in-guide-tldr", why, theme.TextDim, theme.TextSizeNote), vspace(4)}
		for i, s := range points {
			kept = append(kept, item("sign-in-guide-point-"+itoa(i+1), "·", s, theme.TextDim))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			para("sign-in-tab-line", line, theme.TextDim, theme.TextSizeNote),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Flexed(0.42, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, todo...)
					}),
					hspace(24),
					layout.Flexed(0.58, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kept...)
					}),
				)
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, body)
				})
		}),
		layout.Rigid(hline(theme.Border)),
	)
}
