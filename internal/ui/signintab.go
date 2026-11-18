package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type SignInTabs interface {
	SignInTab(paneID core.ID) (core.SignInTabView, bool)
	CancelSignInTab(paneID core.ID)
	RetrySignInTab(paneID core.ID)
	KeepSignInTabOpen(paneID core.ID)
}

func (u *UI) SetSignInTabs(s SignInTabs) { u.signInTabs = s }

func (u *UI) SignInTabOf(paneID core.ID) (core.SignInTabView, bool) {
	if u.signInTabs == nil {
		return core.SignInTabView{}, false
	}
	return u.signInTabs.SignInTab(paneID)
}

func (u *UI) SignInTabBar(pane core.Pane) uiview.SlotView {
	v, _ := u.SignInTabOf(pane.ID)
	id := "sign-in-tab-bar:" + string(pane.ID)
	title, _ := windowview.SignInTabWords(v, u.now)
	bar := uiview.SlotView{Strip: id, Accent: theme.Batch, Icon: u.icons.Lock, IconInk: theme.Batch, TextID: id, Text: title, Ink: theme.Text, Bold: true}
	tabs := u.signInTabs
	retry := uiview.StripAction{Id: "btn:sign-in-tab-retry", Label: "Try Again", Primary: true, Chord: u.BarChord(),
		Tip: "The sign-in starts over in this tab, in a new throwaway folder.", Do: func() { tabs.RetrySignInTab(pane.ID); u.WakeAt(u.now) }}
	switch v.State {
	case core.SignInWaiting:
		bar.Loading, bar.Keeps = true, true
		bar.Note = settingsview.Clock(u.now.Sub(v.Started))
		u.WakeAt(v.Started.Add(u.now.Sub(v.Started).Truncate(time.Second) + time.Second))
		tip := "The sign-in stops: nothing is kept, and " + v.Account.Name + "'s balloon comes back."
		if v.Adding {
			tip = "The sign-in stops: nothing is kept, and no account is added."
		}
		cancel := uiview.StripAction{Id: "btn:sign-in-tab-cancel", Label: uiview.CancelSignInLabel, Tip: tip,
			Do: func() { tabs.CancelSignInTab(pane.ID); u.WakeAt(u.now) }}
		bar.Actions = []uiview.StripAction{cancel}
		if v.Link != "" {
			ctl := u.SignInControlsOf("sign-in-tab:" + string(pane.ID))
			link := v.Link
			bar.Actions = []uiview.StripAction{{Id: "btn:sign-in-tab-copy-link", Label: u.CopyLinkWords(ctl, u.now), Keeps: true,
				Tip: "Paste it into a browser on this Mac: the sign-in comes back to this tab.", Do: func() {
					u.pendingCopy, ctl.Copied = link, u.now
					u.WakeAt(u.now)
				}}, cancel}
		}
	case core.SignInDone:
		bar.Icon, bar.IconInk, bar.Accent = u.icons.CheckOK, uiview.SbGreen(), uiview.SbGreen()
		if !v.CloseAt.IsZero() {
			u.WakeAt(v.CloseAt)
			bar.Actions = []uiview.StripAction{{Id: "btn:sign-in-tab-keep", Label: "Keep Open", Tip: "This tab stays open; close it when you're done.",
				Do: func() { tabs.KeepSignInTabOpen(pane.ID); u.WakeAt(u.now) }}}
		}
	case core.SignInOther:
		bar.IconInk, bar.Accent = uiview.SbAmber(), uiview.SbAmber()
		add := uiview.StripAction{Id: "btn:sign-in-tab-add", Label: "Add " + kit.CmpOr(v.Email, "Account") + "…",
			Tip: "Settings › Accounts, to add it as an account of its own: nothing of this sign-in was kept.", Do: func() { u.OpenSettingsAt(uiview.PageAccounts) }}
		if v.Email != "" {
			email := v.Email
			add.Tip = "Signs " + email + " in as a Claude plan of its own, named " + u.freeAccountName(email) + ", in a sign-in tab like this one: nothing of this sign-in was kept, so the browser asks once more. " + v.Account.Name + " still needs its own sign-in."
			add.Do = func() { u.addEmailSignIn(email) }
		}
		bar.Actions = []uiview.StripAction{add, retry}
	case core.SignInStopped:
		bar.IconInk, bar.Accent = theme.TextDim, theme.BorderLight
		bar.Bold = false
		bar.Actions = []uiview.StripAction{retry}
	case core.SignInUnread:
		bar.IconInk, bar.Accent = settingsview.SbRed(), settingsview.SbRed()
		details := v.Details
		copyDetails := uiview.StripAction{Id: "btn:sign-in-tab-details", Label: "Copy Details", Keeps: true,
			Tip: "What bento couldn't read, for a bug report: no token is in it.", Do: func() { u.pendingCopy = details; u.WakeAt(u.now) }}
		bar.Actions = []uiview.StripAction{copyDetails, retry}
	}
	return bar
}

func (u *UI) signInRow(pane core.Pane) (uiview.SlotView, bool) {
	if pane.Kind != core.PaneSignIn {
		return uiview.SlotView{}, false
	}
	v, ok := u.SignInTabOf(pane.ID)
	if !ok {
		v.Account, _ = u.state.Account(pane.SignIn)
		v.State = core.SignInStopped
	}
	id := "sign-in-row:" + string(pane.ID)
	row := uiview.SlotView{Strip: id, Accent: theme.Batch, Icon: u.icons.Lock, IconInk: theme.Batch, TextID: id, Text: "Signing in to " + v.Account.Name, Ink: theme.Text}
	switch v.State {
	case core.SignInWaiting:
		row.Note = "waiting for your browser"
	case core.SignInDone:
		row.Icon, row.IconInk, row.Accent = u.icons.CheckOK, uiview.SbGreen(), uiview.SbGreen()
		row.Note = "signed in"
		if v.Email != "" {
			row.Note = "signed in as " + v.Email
		}
	case core.SignInOther:
		row.IconInk, row.Accent = uiview.SbAmber(), uiview.SbAmber()
		row.Note = kit.CmpOr(v.Email, "another account") + " signed in, not " + v.Account.Name
	case core.SignInStopped:
		row.IconInk, row.Accent = theme.TextDim, theme.BorderLight
		row.Note = "stopped"
		if !ok {
			row.Note = u.PaneNotRunning(pane)
		}
	case core.SignInUnread:
		row.IconInk, row.Accent = settingsview.SbRed(), settingsview.SbRed()
		row.Note = "bento couldn't read the sign-in"
	}
	return row, true
}

func (u *UI) SignInTabAsk(pane core.Pane) (asksheet.Ask, bool) {
	v, ok := u.SignInTabOf(pane.ID)
	if !ok {
		return asksheet.Ask{}, false
	}
	bar := u.SignInTabBar(pane)
	title, line := windowview.SignInTabWords(v, u.now)
	a := asksheet.Ask{ID: "sign-in-tab:" + string(pane.ID), TitleID: bar.TextID, Title: title, Fact: line}
	for _, act := range bar.Actions {
		switch act.Id {
		case "btn:sign-in-tab-cancel":
			a.No = asksheet.Button{ID: act.Id, Label: "Cancel"}
		case "btn:sign-in-tab-add":
			a.No = asksheet.Button{ID: act.Id, Label: act.Label}
		case "btn:sign-in-tab-retry":
			a.Yes = asksheet.Button{ID: act.Id, Label: act.Label, Chord: act.Chord, Kind: kit.ButtonPrimary}
		case "btn:sign-in-tab-copy-link":
			a.Dots = append(a.Dots, asksheet.Item{ID: act.Id, Label: "Copy Sign-In Link", Line: act.Tip})
		default:
			a.Dots = append(a.Dots, asksheet.Item{ID: act.Id, Label: act.Label, Line: act.Tip})
		}
	}
	if v.State == core.SignInWaiting {
		a.Title = "Waiting for " + v.Account.Name + "'s sign-in in your browser"
		a.Fact = ""
	}
	return a, true
}

func (u *UI) SignInTabAnswer(pane core.Pane, p asksheet.Press) {
	a, ok := u.SignInTabAsk(pane)
	if !ok {
		return
	}
	id := p.ID
	switch p.Kind {
	case asksheet.PressYes:
		id = a.Yes.ID
	case asksheet.PressNo:
		id = a.No.ID
	}
	for _, act := range u.SignInTabBar(pane).Actions {
		if act.Id == id && id != "" {
			act.Do()
		}
	}
}

func (u *UI) freeAccountName(email string) string {
	name := email
	for i := 2; ; i++ {
		if _, taken := u.state.AccountNamed("", core.AgentClaude, name); !taken {
			return name
		}
		name = email + " " + uiview.Itoa(i)
	}
}

func (u *UI) addEmailSignIn(email string) {
	if u.accountsSrc == nil {
		u.OpenSettingsAt(uiview.PageAccounts)
		return
	}
	acc := core.Account{Name: u.freeAccountName(email), Agent: core.AgentClaude, Kind: core.AccountPlan, Way: core.WayBrowser}
	if err := u.accountsSrc.AddAccountSignIn(u.now, acc, email); err != nil {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "bento couldn't add " + email, Body: err.Error(), Info: true}})
	}
	u.WakeAt(u.now)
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
		first + ". No page? ⋯ › Copy Sign-In Link at the foot of this tab, and open it in a browser on this Mac.",
		"If the page shows a code, paste it at the bottom of this tab and press Return.",
		"Wait: bento takes it from here.",
	}
	if codex {
		steps[1] = "If this tab shows a code instead, enter it on the page it names."
	}
	switch {
	case v.Mac:
		why = "This is the terminal's own sign-in: this tab runs " + windowview.ProgramWord(v) + "'s normal login, and it signs in the " + windowview.ProgramWord(v) + " you use in a terminal too. bento reads it afterwards and adds it to its agents' requests."
		points = []string{
			"No agent can read or copy it: agents get a placeholder, bento adds the sign-in on the way out.",
			"One sign-in for every agent on " + acc + ".",
			"You type your password only on " + page + ".",
			"The terminal's " + windowview.ProgramWord(v) + " is signed in with it, as a login in a terminal would.",
			"Take it back with " + windowview.ProgramWord(v) + "'s own sign-out in a terminal.",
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
	v, ok := u.SignInTabOf(pane.ID)
	if !ok {
		return layout.Dimensions{}
	}
	_, line := windowview.SignInTabWords(v, u.now)
	para := func(id, s string, ink kit.Colour, size unit.Sp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, size, ink, s)
			l.MaxLines, l.LineHeightScale = 0, 1.4
			return u.Area(id, l.Layout)(gtx)
		})
	}
	item := func(id, mark, s string, ink kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, mark).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
					l.MaxLines, l.LineHeightScale = 0, 1.4
					return u.Area(id, l.Layout)(gtx)
				}),
			)
		})
	}
	head := func(id, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area(id, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, s).Layout)(gtx)
		})
	}
	if v.State != core.SignInWaiting {
		return layout.Dimensions{}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		steps, why, points := signInGuideWords(v)
		todo := []layout.FlexChild{head("sign-in-guide-todo", "What to do"), kit.Vspace(6)}
		for i, s := range steps {
			todo = append(todo, item("sign-in-guide-step-"+uiview.Itoa(i+1), uiview.Itoa(i+1), s, theme.Text), kit.Vspace(2))
		}
		kept := []layout.FlexChild{head("sign-in-guide-why", "Why the sign-in runs here, and what bento keeps"), kit.Vspace(6),
			para("sign-in-guide-tldr", why, theme.TextDim, theme.TextSizeNote), kit.Vspace(4)}
		for i, s := range points {
			kept = append(kept, item("sign-in-guide-point-"+uiview.Itoa(i+1), "·", s, theme.TextDim))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			para("sign-in-tab-line", line, theme.TextDim, theme.TextSizeNote),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Flexed(0.42, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, todo...)
					}),
					kit.Hspace(24),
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
					kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, body)
				})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
	)
}
