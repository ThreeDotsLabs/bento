package ui

import (
	"image"
	"strings"
	"time"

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
	SignInAlone()
	SignInLast(id core.ID) (core.SignInLast, bool)
	ClaudeAuth() (core.ClaudeAuth, bool)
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

func (u *UI) SignInLast(id core.ID) (core.SignInLast, bool) {
	if u.signIns == nil {
		return core.SignInLast{}, false
	}
	return u.signIns.SignInLast(id)
}

func (u *UI) ClaudeAuth() (core.ClaudeAuth, bool) {
	if u.signIns == nil {
		return core.ClaudeAuth{}, false
	}
	return u.signIns.ClaudeAuth()
}

const SignInRefusedWhy = "Sign in first: the agent would be refused."

type signInSheetState struct {
	tag                         bool
	copyLink, cancel, open, alt widget.Clickable
	copied                      widget.Clickable
	fold, link, alone           widget.Clickable
	folded                      bool
	code                        widget.Editor
	shown                       core.ID
	live                        bool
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
	markWarn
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
	Title, Line              string
	Mark                     signInMark
	Command, ClaudeLine      string
	Screen, Live, Grey, Fold bool
	Alone                    string
	Buttons                  []signInButton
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
		page = "auth.openai.com"
	}
	cancel := signInButton{ID: "btn:sign-in-cancel", Label: "Cancel", Do: do(SignIns.CancelSignInSheet)}
	retry := signInButton{ID: "btn:sign-in-retry", Label: "Try Again", Chord: "⌘↩", Primary: true, Do: do(SignIns.RetrySignIn)}
	startLeft := signInButton{ID: "btn:sign-in-start-again", Label: "Start Again", Left: true, Do: do(SignIns.RetrySignIn)}
	startPrimary := signInButton{ID: "btn:sign-in-start-again", Label: "Start Again", Chord: "⌘↩", Primary: true, Do: do(SignIns.RetrySignIn)}
	copyText := func(id, label, text string) signInButton {
		return signInButton{ID: id, Label: label, Left: true, Do: func() {
			u.pendingCopy = text
			u.WakeAt(u.now)
		}}
	}
	var b SignInBody
	switch v.State {
	case core.SignInChecking:
		b = SignInBody{Title: "Checking " + acc + "…", Line: "This takes 3 seconds at most.", Mark: markWait, Buttons: []signInButton{cancel}}
	case core.SignInWaiting:
		b = u.signInWaitingBody(v, acc, prog, cmd, page, cancel, startLeft)
	case core.SignInVerifying:
		line := cmd + " signed you in. bento makes one request with it, as agents will."
		if prog == "Codex" {
			line = "codex signed you in. bento reads its usage with it, as it does for agents."
		}
		b = SignInBody{Title: "Checking it works…", Line: line, Mark: markWait, Screen: true, Buttons: []signInButton{cancel}}
	case core.SignInDone:
		done := signInButton{ID: "btn:sign-in-done", Label: "Done", Chord: "⌘↩", Primary: true, Do: do(SignIns.CloseSignInSheet)}
		b = SignInBody{Title: signedInAs(v), Mark: markOK, Line: signInDoneLine(v), Buttons: []signInButton{done}}
		switch v.Checked {
		case core.CheckCouldnt:
			b.Mark, b.Title, b.Line = markWarn, signedInAs(v)+", but bento couldn't check it: no network.", "Agents will try."
		case core.CheckAtLimit:
			b.Title = signedInWho(v) + " · at its " + v.Limit + " limit"
			if !v.LimitResets.IsZero() {
				b.Title += ", resets " + core.ClockOf(v.LimitResets)
			}
			b.Line = "The sign-in works; agents on " + acc + " wait for the limit, or move to another account."
		}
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
			Line: "The sign-in page may still be open in your browser; Start Again opens a new one.", Buttons: []signInButton{cancel, startPrimary}}
	case core.SignInNoProgram:
		b = SignInBody{Title: prog + " isn't installed on this Mac.", Mark: markBad,
			Line: "bento signs in with " + cmd + "'s own login. Install it, then Try Again:", Command: installCommand(prog)}
		b.Buttons = []signInButton{copyText("btn:sign-in-copy-command", "Copy Command", b.Command), cancel, retry}
	case core.SignInKeychain:
		b = signInKeychainBody(v, prog, cmd)
		b.Buttons = []signInButton{cancel, retry}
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
		b.Buttons = []signInButton{add, cancel, startPrimary}
	case core.SignInUnread:
		b = SignInBody{Title: prog + " signed in, but bento couldn't read the sign-in", Mark: markBad,
			Line: uiview.UpperFirst(v.Why) + " · nothing kept: " + acc + " still needs a new sign-in."}
		if v.Adding {
			b.Line = uiview.UpperFirst(v.Why) + " · nothing kept: no account was added."
		}
		b.Buttons = []signInButton{copyText("btn:sign-in-details", "Copy Details", v.Details), cancel, startPrimary}
	case core.SignInNotReached:
		b = u.signInNotReachedBody(v, cmd)
		b.Buttons = []signInButton{copyText("btn:sign-in-details", "Copy Details", v.Details), cancel,
			{ID: "btn:sign-in-retry", Label: "Try Again", Primary: b.Alone == "", Chord: chordIf(b.Alone == ""), Do: do(SignIns.RetrySignIn)}}
	default:
		b = signInStoppedBody(v, acc, cmd)
		b.Buttons = []signInButton{cancel, startPrimary}
	}
	return b
}

func chordIf(primary bool) string {
	if primary {
		return "⌘↩"
	}
	return ""
}

func (u *UI) signInWaitingBody(v core.SignInView, acc, prog, cmd, page string, cancel, start signInButton) SignInBody {
	b := SignInBody{Mark: markWait, Screen: true, Live: v.Running, Buttons: []signInButton{start, cancel}}
	switch v.Phase {
	case core.PhaseStarting:
		b.Title, b.Line = "Starting "+cmd+"…", "bento runs "+cmd+"'s own login; "+cmd+" opens your browser itself."
		b.Buttons[0].Off = cmd + " is starting"
	case core.PhasePasted:
		b.Title, b.Line, b.Live = "Checking the code…", "You pasted it into "+cmd+"'s screen; "+cmd+" is asking "+page+".", false
	case core.PhaseBadCode:
		b.Mark, b.Title, b.ClaudeLine = markBad, cmd+" didn't take the code", v.ClaudeLine
		b.Line = "Its own words are below. Copy the whole code from " + page + " and paste it again, or Start Again."
	case core.PhaseKeychainWait:
		b.Title, b.Line, b.Live = "Waiting for the Keychain", "macOS asks whether bento may read "+prog+"'s sign-in. Choose Always Allow, and it won't ask again.", false
		b.Buttons = []signInButton{cancel}
	case core.PhaseStopping:
		b.Title, b.Line, b.Live, b.Grey = "Stopping the old "+cmd+" login…", cmd+" login listens on port 1455, so the old one ends before the new one starts. Its browser tab stops working.", false, true
		b.Buttons[0].Off = "the old " + cmd + " login is stopping"
	default:
		b.Title = "Waiting for your sign-in in the browser"
		b.Line = cmd + " opened " + page + " in your browser: finish there. Browser didn't open? Use " + cmd + "'s link below."
		if v.Alone {
			b.Line = cmd + " opened " + page + " in your browser: finish there. bento keeps this sign-in itself; " + cmd + " in your terminal keeps its own."
		}
	}
	if v.Adding && !v.Alone && (v.Phase == core.PhaseOpened || v.Phase == core.PhaseStarting) {
		b.Line += " " + acc + " is added to Settings › Accounts then."
	}
	return b
}

func signInKeychainBody(v core.SignInView, prog, cmd string) SignInBody {
	b := SignInBody{Mark: markBad, Fold: !v.SignedAt.IsZero()}
	switch v.Trouble.Keychain {
	case core.KeychainLocked:
		b.Title = "The login Keychain is locked"
		b.Line = "bento couldn't read " + prog + "'s sign-in there. Unlock the login Keychain (Keychain Access, or log out and in again), then Try Again."
		if !v.SignedAt.IsZero() {
			b.Line = cmd + " couldn't keep a new sign-in there, and bento couldn't read it. Unlock the login Keychain (Keychain Access, or log out and in again), then Try Again."
		}
	case core.KeychainDenied:
		b.Title = "The Keychain was told Deny"
		b.Line = "The Keychain asked whether bento may read " + prog + "'s sign-in and was told Deny: Try Again and choose Always Allow."
	default:
		b.Title = "bento couldn't read " + prog + "'s sign-in from the Keychain"
		b.Line = "The Keychain said: " + strings.TrimSuffix(kit.CmpOr(v.Trouble.Words, v.Why), ".") + ". Try Again reads it again."
	}
	return b
}

func (u *UI) signInNotReachedBody(v core.SignInView, cmd string) SignInBody {
	b := SignInBody{Mark: markBad, Fold: true}
	b.Title = cmd + " signed in, but bento's request with the sign-in it reads was refused"
	if !v.Trouble.RanOut.IsZero() {
		b.Title = cmd + " signed in, but bento still reads a sign-in that ran out on " + core.DayOf(v.Trouble.RanOut)
	}
	where := ""
	if v.Email != "" {
		where = " " + cmd + " says it signed in as " + v.Email
		if v.ConfigDir != "" {
			where += ", in " + v.ConfigDir
		}
		where += "."
	}
	if v.Trouble.Place == "" {
		b.Line = cmd + ` said "Login successful", but nothing new reached bento.` + where
	} else {
		b.Line = "bento read " + v.Trouble.Place + "." + where
	}
	if v.Mac {
		moves := "New agents move to it"
		if len(v.Agents) > 0 {
			moves = andList(v.Agents) + " and new agents move to it"
		}
		b.Alone = "A new sign-in in the browser that bento keeps itself, as Add Account… makes one. " + moves + "; " + cmd + " in your terminal keeps its own."
	}
	return b
}

func signInStoppedBody(v core.SignInView, acc, cmd string) SignInBody {
	b := SignInBody{Mark: markBad, Screen: true, Grey: true}
	switch v.Ending {
	case core.EndedPlain:
		b.Title = "This login ended at " + core.ClockOf(v.EndedAt) + ": its codes don't work any more."
		b.Line = "Start Again for a new link."
	case core.EndedAnthropic:
		b.Title, b.ClaudeLine = "Anthropic's sign-in didn't answer", v.ClaudeLine
		b.Line = cmd + " reached claude.ai and got an error back. Nothing changed on this Mac; the sign-in bento had is as it was."
		if cmd == "codex" {
			b.Title, b.Line = "OpenAI's sign-in didn't answer", "codex reached auth.openai.com and got an error back. Nothing changed on this Mac; the sign-in bento had is as it was."
		}
	case core.EndedError:
		b.Title, b.Line = cmd+"'s login ended with an error", "Its last lines are below, as "+cmd+" printed them."
	default:
		b = SignInBody{Title: kit.CmpOr(v.Why, "The sign-in stopped"), Mark: markBad, Fold: true,
			Line: "Nothing was kept: " + acc + " still needs a new sign-in."}
		if v.Adding {
			b.Line = "No account was added: " + acc + " comes only with its sign-in."
		}
	}
	return b
}

func andList(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func signedInWho(v core.SignInView) string {
	if v.Email == "" {
		return "Signed in to " + v.Account.Name
	}
	return "Signed in as " + v.Email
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
	line := signInWorksLine(v)
	if v.Checked == core.CheckWorks && !v.Outside && !v.Adding && !v.Alone {
		return "bento's request with it went through: " + strings.ToLower(line[:1]) + line[1:]
	}
	return line
}

func signInWorksLine(v core.SignInView) string {
	switch {
	case v.Alone:
		moved := "New agents use it."
		if len(v.Agents) > 0 {
			moved = andList(v.Agents) + " moved to it; new agents use it."
		}
		return "bento keeps this sign-in itself, as the account \"" + v.Account.Name + "\". " + moved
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

const signInFlashFor = 600 * time.Millisecond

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
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	body := u.SignInBodyOf(v)
	focus := st.shown != v.Account.ID || st.live != body.Live
	st.shown, st.live = v.Account.ID, body.Live
	u.signInSheetKeys(gtx, v, body)
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	u.Area("sheet:sign-in:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
	w := min(gtx.Dp(signInSheetWidth), win.X-gtx.Dp(32))
	top := gtx.Dp(asksheet.SheetTop)
	defer op.Offset(image.Pt((win.X-w)/2, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(win.Y-top-gtx.Dp(20), gtx.Dp(160)))}
	dims := asksheet.Frame(&u.Kit, gtx, kit.Labelled("sheet:sign-in", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.tag)
		if focus {
			if body.Live {
				gtx.Execute(key.FocusCmd{Tag: &st.code})
			} else {
				gtx.Execute(key.FocusCmd{Tag: &st.tag})
			}
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.signInHeadView(v)),
			kit.Vspace(10),
			layout.Rigid(u.signInStateBox(v, body)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !body.Screen && !body.Fold {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 10}.Layout(gtx, u.signInScreenView(v, body))
			}),
			kit.Vspace(14),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			kit.Vspace(10),
			layout.Rigid(u.signInFoot(body)),
		)
	}))
	if !v.FlashAt.IsZero() && u.now.Before(v.FlashAt.Add(signInFlashFor)) {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(10), 2, theme.Accent)
		u.WakeAt(v.FlashAt.Add(signInFlashFor))
	}
}

func (u *UI) signInSheetKeys(gtx layout.Context, v core.SignInView, body SignInBody) {
	st := &u.signInSheet
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &st.tag}, key.Filter{Focus: &st.tag, Name: key.NameReturn, Required: key.ModShortcut}, key.Filter{Focus: &st.code, Name: key.NameReturn, Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if body.Alone != "" && u.signIns != nil {
				u.signIns.SignInAlone()
				continue
			}
			for _, b := range body.Buttons {
				if b.Primary && b.Off == "" && b.Do != nil {
					b.Do()
				}
			}
		}
	}
	u.signInCodeSubmitted(gtx)
}

func (u *UI) signInCodeSubmitted(gtx layout.Context) {
	st := &u.signInSheet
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
							case markWarn:
								return u.Area("sign-in:mark-warn", u.Label(theme.FontUI, theme.TextSize, theme.Caution, "●").Layout)(gtx)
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
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if b.ClaudeLine == "" {
										return layout.Dimensions{}
									}
									l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, b.ClaudeLine)
									l.MaxLines = 0
									return layout.Inset{Top: 6}.Layout(gtx, u.Area("sign-in:claude-line", l.Layout))
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if b.Alone == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 10}.Layout(gtx, u.signInAloneRow(b.Alone))
								}),
							)
						}),
					)
				})
			})
	}
}

func (u *UI) signInScreenView(v core.SignInView, b SignInBody) layout.Widget {
	st := &u.signInSheet
	st.code.SingleLine, st.code.Submit = true, true
	return func(gtx layout.Context) layout.Dimensions {
		if st.fold.Clicked(gtx) {
			st.folded = !st.folded
		}
		if st.link.Clicked(gtx) && u.signIns != nil {
			u.signIns.OpenSignInLink()
		}
		shown := b.Screen || st.folded
		children := []layout.FlexChild{}
		if !b.Screen {
			label := "▸ Show " + v.Program + "'s screen"
			if st.folded {
				label = "▾ Hide " + v.Program + "'s screen"
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.fold.Layout(gtx, kit.Labelled("btn:sign-in-screen", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout))
			}), kit.Vspace(6))
		}
		if shown {
			children = append(children, layout.Rigid(u.signInScreenBox(v, b)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) signInScreenBox(v core.SignInView, b SignInBody) layout.Widget {
	st := &u.signInSheet
	return func(gtx layout.Context) layout.Dimensions {
		screen := ""
		if u.signIns != nil {
			screen = lastLines(u.signIns.SignInScreen(), 12)
		}
		ink := theme.Text
		if b.Grey {
			ink = theme.TextDim
		}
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
					rows := []layout.FlexChild{}
					lines := strings.Split(screen, "\n")
					for i, line := range lines {
						line := line
						link := v.Link != "" && line != "" && linkPart(v.Link, line)
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if link && !b.Grey {
								l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, line)
								l.MaxLines = 0
								return st.link.Layout(gtx, kit.Labelled("sign-in:link", l.Layout))
							}
							l := u.Label(theme.FontMono, theme.TextSizeSmall, ink, line)
							l.MaxLines, l.LineHeightScale = 0, 1.4
							if i == 0 {
								return u.Area("sign-in:screen", l.Layout)(gtx)
							}
							return l.Layout(gtx)
						}))
					}
					if b.Live {
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							u.signInCodeSubmitted(gtx)
							return u.fieldEditor("sign-in:type", &st.code, "type or paste here, then Return", theme.TextSizeSmall)(gtx)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			})
	}
}

func linkPart(link, line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return false
	}
	if i := strings.Index(t, "http"); i >= 0 {
		return strings.HasPrefix(link, strings.TrimSpace(t[i:])) || strings.HasPrefix(strings.TrimSpace(t[i:]), link)
	}
	return len(t) > 8 && strings.Contains(link, t)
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

func (u *UI) signInAloneRow(line string) layout.Widget {
	st := &u.signInSheet
	return func(gtx layout.Context) layout.Dimensions {
		if st.alone.Clicked(gtx) && u.signIns != nil {
			u.signIns.SignInAlone()
			u.WakeAt(u.now)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, &st.alone, "btn:sign-in-alone", kit.ButtonPrimary, kit.ButtonRegular, chordContent(u, "Sign In for bento Alone…", "⌘↩", kit.ButtonPrimary))
			}),
			kit.Vspace(4),
			layout.Rigid(u.signInPara("sign-in:alone-line", line, theme.TextDim, theme.TextSizeNote)),
		)
	}
}
