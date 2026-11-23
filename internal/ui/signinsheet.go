package ui

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SignIns interface {
	SignInSheet() (core.SignInView, bool)
	SignInScreen() string
	CancelSignInSheet()
	CloseSignInSheet()
	RetrySignIn()
	OpenSignInLink()
	SignInCode(code string)
	SignInProblem(id core.ID) string
}

func (u *UI) SetSignIns(s SignIns) { u.signIns = s }

func (u *UI) SignInsSet() bool { return u.signIns != nil }

func (u *UI) SignInProblem(id core.ID) string {
	if u.signIns == nil {
		return ""
	}
	return u.signIns.SignInProblem(id)
}

const SignInRefusedWhy = "Sign in first: the agent would be refused."

type signInSheetState struct {
	tag                         bool
	copyLink, cancel, open, alt widget.Clickable
	copied                      widget.Clickable
	fold                        widget.Clickable
	folded                      bool
	code                        widget.Editor
	shown                       core.ID
}

func (u *UI) SignInSheetOf() (core.SignInView, bool) {
	if u.signIns == nil || u.state.SignIn == "" {
		return core.SignInView{}, false
	}
	return u.signIns.SignInSheet()
}

func (u *UI) signInSheetOpen() bool {
	_, ok := u.SignInSheetOf()
	return ok
}

func SignInHead(program string) (title, lead string, points [][2]string) {
	return "Sign in to " + signInBrand(program) + " through bento",
		"Not with /login in " + signInCommand(program) + ", because bento does two things for you with it:",
		[][2]string{
			{"The sign-in never goes into a sandbox.", "Agents' requests go out through bento, which adds it on the way; an agent can't read or leak it."},
			{"Switch accounts in one click.", "Move an agent, a space or all of bento to another " + signInBrand(program) + " account, with no logging in and out."},
		}
}

func signInBrand(program string) string {
	if program == "Codex" {
		return "ChatGPT"
	}
	return "Claude"
}

func signInCommand(program string) string {
	if program == "Codex" {
		return "codex"
	}
	return "claude"
}

type signInMark int

const (
	markWait signInMark = iota
	markOK
	markBad
)

type signInButton struct {
	ID, Label string
	Chord     string
	Primary   bool
	Off       string
	Left      bool
	Do        func()
}

type SignInBody struct {
	Title, Line string
	Mark        signInMark
	Command     string
	Paste, Fold bool
	Buttons     []signInButton
}

func (u *UI) SignInBodyOf(v core.SignInView) SignInBody {
	s := u.signIns
	do := func(f func(SignIns)) func() {
		return func() {
			if s != nil {
				f(s)
			}
			u.WakeAt(u.now)
		}
	}
	acc, prog, cmd := v.Account.Name, v.Program, signInCommand(v.Program)
	page := "claude.ai"
	if prog == "Codex" {
		page = "OpenAI's page"
	}
	cancel := signInButton{ID: "btn:sign-in-cancel", Label: "Cancel", Do: do(SignIns.CancelSignInSheet)}
	retry := signInButton{ID: "btn:sign-in-retry", Label: "Try Again", Chord: "⌘↩", Primary: true, Do: do(SignIns.RetrySignIn)}
	var b SignInBody
	switch v.State {
	case core.SignInChecking:
		b = SignInBody{Title: "Looking at " + acc + "'s sign-in", Mark: markWait, Buttons: []signInButton{cancel}}
	case core.SignInWaiting:
		b = SignInBody{Title: "Waiting for your sign-in in the browser", Mark: markWait,
			Line: page + " opened in your browser. Finish there; this closes by itself.", Paste: prog != "Codex", Fold: true}
		if v.Adding {
			b.Line += " " + acc + " is added to Settings › Accounts then."
		}
		noLink := "The sign-in page's link shows once " + cmd + " prints it."
		link := v.Link
		copyLink := signInButton{ID: "btn:sign-in-copy-link", Label: "Copy Link", Left: true, Do: func() {
			u.pendingCopy = link
			u.WakeAt(u.now)
		}}
		open := signInButton{ID: "btn:sign-in-open", Label: "Open Again", Chord: "⌘↩", Primary: true, Do: do(SignIns.OpenSignInLink)}
		if link == "" {
			copyLink.Off, open.Off = noLink, noLink
		}
		b.Buttons = []signInButton{copyLink, cancel, open}
	case core.SignInDone:
		b = SignInBody{Title: signedInAs(v), Mark: markOK, Line: signInDoneLine(v),
			Buttons: []signInButton{{ID: "btn:sign-in-done", Label: "Done", Chord: "⌘↩", Primary: true, Do: do(SignIns.CloseSignInSheet)}}}
	case core.SignInAlready:
		line := acc + " works. Sign In Again signs it in afresh."
		if v.Mac {
			line = acc + " works. Sign In Again to use another account behind it: every agent on " + acc + " moves with it."
		}
		b = SignInBody{Title: signedInAs(v), Mark: markOK, Line: line, Buttons: []signInButton{
			{ID: "btn:sign-in-close", Label: "Close", Do: do(SignIns.CloseSignInSheet)},
			{ID: "btn:sign-in-again", Label: "Sign In Again", Chord: "⌘↩", Primary: true, Do: do(SignIns.RetrySignIn)}}}
	case core.SignInTimedOut:
		b = SignInBody{Title: "Nothing came in 10 minutes.", Mark: markBad, Fold: true,
			Line: "The sign-in page may still be open in your browser; Try Again opens a new one.", Buttons: []signInButton{cancel, retry}}
	case core.SignInNoProgram:
		b = SignInBody{Title: prog + " isn't installed on this Mac.", Mark: markBad,
			Line: "bento signs in with " + cmd + "'s own login. Install it, then Try Again:", Command: installCommand(prog)}
		command := b.Command
		b.Buttons = []signInButton{{ID: "btn:sign-in-copy-command", Label: "Copy Command", Left: true, Do: func() {
			u.pendingCopy = command
			u.WakeAt(u.now)
		}}, cancel, retry}
	case core.SignInKeychain:
		b = SignInBody{Title: "bento couldn't read " + prog + "'s sign-in: the Keychain said no.", Mark: markBad,
			Line: cmd + " signed in, but macOS didn't let bento read it. Try Again asks the Keychain again; choose Always Allow.", Buttons: []signInButton{cancel, retry}}
	case core.SignInOther:
		who := kit.CmpOr(v.Email, "another account")
		if v.Org != "" {
			who += " (" + v.Org + ")"
		}
		b = SignInBody{Title: "You signed in as " + who + ", not " + acc, Mark: markBad, Fold: true,
			Line: "Nothing was kept: " + acc + " still needs its own sign-in. Sign in with " + acc + "'s login, or add " + kit.CmpOr(v.Email, "that account") + " as an account of its own."}
		add := signInButton{ID: "btn:sign-in-add", Label: "Add " + kit.CmpOr(v.Email, "Account") + "…", Left: true, Do: func() { u.OpenSettingsAt(uiview.PageAccounts) }}
		if v.Email != "" {
			email := v.Email
			add.Do = func() { u.addEmailSignIn(email) }
		}
		b.Buttons = []signInButton{add, cancel, retry}
	case core.SignInUnread:
		b = SignInBody{Title: prog + " signed in, but bento couldn't read the sign-in", Mark: markBad,
			Line: uiview.UpperFirst(v.Why) + " · nothing kept: " + acc + " still needs a new sign-in."}
		if v.Adding {
			b.Line = uiview.UpperFirst(v.Why) + " · nothing kept: no account was added."
		}
		details := v.Details
		b.Buttons = []signInButton{{ID: "btn:sign-in-details", Label: "Copy Details", Left: true, Do: func() {
			u.pendingCopy = details
			u.WakeAt(u.now)
		}}, cancel, retry}
	default:
		b = SignInBody{Title: kit.CmpOr(v.Why, "The sign-in stopped"), Mark: markBad, Fold: true,
			Line: "Nothing was kept: " + acc + " still needs a new sign-in."}
		if v.Adding {
			b.Line = "No account was added: " + acc + " comes only with its sign-in."
		}
		b.Buttons = []signInButton{cancel, retry}
	}
	return b
}

func signedInAs(v core.SignInView) string {
	parts := []string{}
	if v.Email != "" {
		parts = append(parts, v.Email)
	}
	if v.Plan != "" {
		parts = append(parts, v.Plan)
	}
	if len(parts) == 0 {
		return "Signed in to " + v.Account.Name
	}
	return "Signed in as " + strings.Join(parts, " · ")
}

func signInDoneLine(v core.SignInView) string {
	switch {
	case v.Outside:
		return "Signed in from your terminal: bento took it from there."
	case v.Adding:
		return v.Account.Name + " is in Settings › Accounts: pick it there for new agents."
	case v.Concierge:
		return "The Concierge and new agents work again."
	case len(v.Agents) > 0:
		return "Every agent on " + v.Account.Name + " works again."
	}
	return "New agents on " + v.Account.Name + " work again."
}

func installCommand(program string) string {
	if program == "Codex" {
		return "npm install -g @openai/codex"
	}
	return "curl -fsSL https://claude.ai/install.sh | bash"
}

const signInSheetWidth unit.Dp = asksheet.MaxWidth

func (u *UI) layoutSignInSheet(gtx layout.Context) {
	st := &u.signInSheet
	v, ok := u.SignInSheetOf()
	if !ok {
		if st.shown != "" {
			st.shown, st.folded = "", false
			st.code.SetText("")
			u.refocus = true
		}
		return
	}
	focus := st.shown != v.Account.ID
	st.shown = v.Account.ID
	body := u.SignInBodyOf(v)
	u.signInSheetKeys(gtx, v, body)
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	u.Area("sheet:sign-in:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
	w := min(gtx.Dp(signInSheetWidth), win.X-gtx.Dp(32))
	top := gtx.Dp(asksheet.SheetTop)
	defer op.Offset(image.Pt((win.X-w)/2, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(win.Y-top-gtx.Dp(20), gtx.Dp(160)))}
	asksheet.Frame(&u.Kit, gtx, kit.Labelled("sheet:sign-in", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.tag)
		if focus {
			gtx.Execute(key.FocusCmd{Tag: &st.tag})
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.signInHeadView(v)),
			kit.Vspace(10),
			layout.Rigid(u.signInStateBox(v, body)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !body.Paste {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 10}.Layout(gtx, u.signInPasteRow())
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !body.Fold {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 10}.Layout(gtx, u.signInFold(v))
			}),
			kit.Vspace(14),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			kit.Vspace(10),
			layout.Rigid(u.signInFoot(body)),
		)
	}))
}

func (u *UI) signInSheetKeys(gtx layout.Context, v core.SignInView, body SignInBody) {
	st := &u.signInSheet
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &st.tag}, key.Filter{Focus: &st.tag, Name: key.NameReturn, Required: key.ModShortcut},
			key.Filter{Focus: &st.code, Name: key.NameReturn, Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			for _, b := range body.Buttons {
				if b.Primary && b.Off == "" && b.Do != nil {
					b.Do()
				}
			}
		}
	}
	for {
		ev, ok := st.code.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && u.signIns != nil {
			u.signIns.SignInCode(st.code.Text())
			st.code.SetText("")
		}
	}
}

func (u *UI) signInEscape() bool {
	if !u.signInSheetOpen() || u.signIns == nil {
		return false
	}
	u.signIns.CancelSignInSheet()
	return true
}

func (u *UI) signInHeadView(v core.SignInView) layout.Widget {
	title, lead, points := SignInHead(v.Program)
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.Area("sign-in:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
			kit.Vspace(4),
			layout.Rigid(u.signInPara("sign-in:lead", lead, theme.TextDim, theme.TextSizeNote)),
			kit.Vspace(4),
		}
		for i, p := range points {
			bold, rest := p[0], p[1]
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(16)
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "•").Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Area("sign-in:point-"+uiview.Itoa(i+1), u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, bold).Layout)),
							layout.Rigid(u.signInPara("sign-in:point-"+uiview.Itoa(i+1)+"-line", rest, theme.Text, theme.TextSizeNote)),
						)
					}),
				)
			}), kit.Vspace(3))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) signInPara(id, s string, ink kit.Colour, size unit.Sp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, size, ink, s)
		l.MaxLines, l.LineHeightScale = 0, 1.35
		return u.Area(id, l.Layout)(gtx)
	}
}

func (u *UI) signInStateBox(v core.SignInView, b SignInBody) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := image.Rectangle{Max: gtx.Constraints.Min}
				kit.FillRoundRectAt(gtx, r, theme.Surface, gtx.Dp(8))
				u.Strokes.Rrect(gtx, r, gtx.Dp(8), 1, theme.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(26)
							switch b.Mark {
							case markOK:
								return u.Area("sign-in:mark-ok", u.Label(theme.FontUIBold, theme.TextSize, uiview.SbGreen(), "✓").Layout)(gtx)
							case markBad:
								return u.Area("sign-in:mark-bad", u.Label(theme.FontUI, theme.TextSize, theme.Danger, "●").Layout)(gtx)
							}
							return u.Spinner(theme.Accent)(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, b.Title)
									l.MaxLines = 0
									return u.Area("sign-in:state", l.Layout)(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if b.Line == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 2}.Layout(gtx, u.signInPara("sign-in:line", b.Line, theme.TextDim, theme.TextSizeNote))
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if b.Command == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 6}.Layout(gtx, u.Area("sign-in:command", u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, b.Command).Layout))
								}),
							)
						}),
					)
				})
			})
	}
}

func (u *UI) signInPasteRow() layout.Widget {
	st := &u.signInSheet
	st.code.SingleLine, st.code.Submit = true, true
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Area("sign-in:paste", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Signing in on another computer? Paste the code it shows here").Layout)),
			kit.Hspace(8),
			layout.Flexed(1, u.Field("sign-in:code", "", &st.code, "code", false)),
		)
	}
}

func (u *UI) signInFold(v core.SignInView) layout.Widget {
	st := &u.signInSheet
	return func(gtx layout.Context) layout.Dimensions {
		if st.fold.Clicked(gtx) {
			st.folded = !st.folded
		}
		label := "▸ Show " + v.Program + "'s screen"
		if st.folded {
			label = "▾ Hide " + v.Program + "'s screen"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.fold.Layout(gtx, kit.Labelled("btn:sign-in-screen", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !st.folded {
					return layout.Dimensions{}
				}
				screen := ""
				if u.signIns != nil {
					screen = lastLines(u.signIns.SignInScreen(), 12)
				}
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							r := image.Rectangle{Max: gtx.Constraints.Min}
							kit.FillRoundRectAt(gtx, r, theme.Bg, gtx.Dp(6))
							u.Strokes.Rrect(gtx, r, gtx.Dp(6), 1, theme.Border)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, screen)
								l.MaxLines, l.LineHeightScale = 0, 1.4
								return u.Area("sign-in:screen", l.Layout)(gtx)
							})
						})
				})
			}),
		)
	}
}

func (u *UI) signInFoot(b SignInBody) layout.Widget {
	st := &u.signInSheet
	clicks := map[string]*widget.Clickable{}
	pick := func(btn signInButton) *widget.Clickable {
		switch {
		case btn.Left:
			return &st.copyLink
		case btn.Primary:
			return &st.open
		case btn.ID == "btn:sign-in-cancel":
			return &st.cancel
		}
		return &st.alt
	}
	return func(gtx layout.Context) layout.Dimensions {
		for _, btn := range b.Buttons {
			c := pick(btn)
			clicks[btn.ID] = c
			if c.Clicked(gtx) && btn.Off == "" && btn.Do != nil {
				btn.Do()
			}
		}
		button := func(btn signInButton) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				if btn.Off != "" {
					return u.DisabledButton(gtx, btn.ID, btn.Label, btn.Off)
				}
				kind := kit.ButtonPlain
				if btn.Primary {
					kind = kit.ButtonPrimary
				}
				return u.ButtonWith(gtx, clicks[btn.ID], btn.ID, kind, kit.ButtonRegular, chordContent(u, btn.Label, btn.Chord, kind))
			}
		}
		children := []layout.FlexChild{}
		for _, btn := range b.Buttons {
			if btn.Left {
				children = append(children, layout.Rigid(button(btn)))
			}
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}))
		for _, btn := range b.Buttons {
			if !btn.Left {
				children = append(children, kit.Hspace(8), layout.Rigid(button(btn)))
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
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
