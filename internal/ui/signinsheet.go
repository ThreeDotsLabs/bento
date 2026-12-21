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
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/said"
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
	OwnSignIns(id core.ID) []core.ProviderConnection
	SignInProblem(id core.ID) string
}

func (u *UI) SetSignIns(s SignIns) { u.signIns = s }

func (u *UI) OwnSignIns(id core.ID) []core.ProviderConnection {
	if u.signIns == nil {
		return nil
	}
	return u.signIns.OwnSignIns(id)
}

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
	fold, link                  widget.Clickable
	folded                      bool
	code                        widget.Editor
	shown                       core.ID
	live                        bool
	primary                     string
	since                       time.Time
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
	switch program {
	case "Codex":
		return "ChatGPT"
	case opencodeProgram:
		return opencodeProgram
	}
	return "Claude"
}

func signInCommand(program string) string {
	switch program {
	case "Codex":
		return "codex"
	case opencodeProgram:
		return "opencode"
	}
	return "claude"
}

const opencodeProgram = "OpenCode"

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
	Term                     bool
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
	switch prog {
	case "Codex":
		page = "auth.openai.com"
	case opencodeProgram:
		page = "the provider's page"
	}
	cancel := signInButton{ID: "btn:sign-in-cancel", Label: "Cancel", Do: do(SignIns.CancelSignInSheet)}
	retry := signInButton{ID: "btn:sign-in-retry", Label: "Try Again", Chord: keymap.Spell("⌘↩"), Primary: true, Do: do(SignIns.RetrySignIn)}
	startLeft := signInButton{ID: "btn:sign-in-start-again", Label: "Start Again", Left: true, Do: do(SignIns.RetrySignIn)}
	startPrimary := signInButton{ID: "btn:sign-in-start-again", Label: "Start Again", Chord: keymap.Spell("⌘↩"), Primary: true, Do: do(SignIns.RetrySignIn)}
	copyText := func(id, label, text string) signInButton {
		return signInButton{ID: id, Label: label, Left: true, Do: func() {
			u.pendingCopy = text
			u.WakeAt(u.now)
		}}
	}
	if v.Terminal {
		if b, ok := ownSignInBody(v, cancel, startPrimary, do); ok {
			return b
		}
	}
	var b SignInBody
	switch v.State {
	case core.SignInWaiting:
		b = u.signInWaitingBody(v, acc, prog, cmd, page, cancel, startLeft)
	case core.SignInDone:
		done := signInButton{ID: "btn:sign-in-done", Label: "Done", Chord: keymap.Spell("⌘↩"), Primary: true, Do: do(SignIns.CloseSignInSheet)}
		b = SignInBody{Title: signedInAs(v), Mark: markOK, Line: signInWorksLine(v), Buttons: []signInButton{done}}
	case core.SignInTimedOut:
		b = SignInBody{Title: "Sign-in timed out after 10 minutes.", Mark: markBad, Fold: true,
			Line: "The browser sign-in page may still be open.", Buttons: []signInButton{cancel, startPrimary}}
	case core.SignInNoProgram:
		b = SignInBody{Title: prog + " isn't installed on this Mac.", Mark: markBad,
			Line: "bento signs in with " + cmd + "'s own login. Install it, then Try Again:", Command: installCommand(prog)}
		b.Buttons = []signInButton{copyText("btn:sign-in-copy-command", "Copy Command", b.Command), cancel, retry}
	default:
		b = signInStoppedBody(v, acc, cmd)
		b.Buttons = []signInButton{cancel, startPrimary}
	}
	return b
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
		b.Line = "Copy the full code from " + page + " and paste it again."
	case core.PhaseStopping:
		b.Title, b.Line, b.Live, b.Grey = "Stopping the old "+cmd+" login…", cmd+" login listens on port 1455, so the old one ends before the new one starts. Its browser tab stops working.", false, true
		b.Buttons[0].Off = "the old " + cmd + " login is stopping"
	default:
		b.Title = "Waiting for your sign-in in the browser"
		b.Line = cmd + " opened " + page + " in your browser: finish there. Browser didn't open? Use " + cmd + "'s link below."
	}
	if v.Adding && (v.Phase == core.PhaseOpened || v.Phase == core.PhaseStarting) {
		b.Line += " " + acc + " is added to Settings › Accounts then."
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
		b.Title, b.ClaudeLine = "Anthropic sign-in returned an error", v.ClaudeLine
		b.Line = cmd + " got an error from claude.ai. Your existing sign-in wasn't changed."
		if cmd == "codex" {
			b.Title, b.Line = "OpenAI sign-in returned an error", "codex got an error from auth.openai.com. Your existing sign-in wasn't changed."
		}
	case core.EndedError:
		b.Title, b.Line = cmd+"'s login ended with an error", "Its last lines are below, as "+cmd+" printed them."
	default:
		b = SignInBody{Title: kit.CmpOr(v.Why, "The sign-in stopped"), Mark: markBad, Fold: true,
			Line: "Nothing was kept: " + acc + " still needs a new sign-in."}
		if v.Adding {
			b.Line = "No account was added without signing in."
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

func signedInAs(v core.SignInView) string {
	if v.Email == "" {
		return "Signed in to " + v.Account.Name
	}
	return "Signed in as " + v.Email
}

func signInWorksLine(v core.SignInView) string {
	switch {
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
	for _, k := range core.BuiltInAgents {
		if f, _ := core.FactsOf(k); f.Display == program {
			return f.InstallLine
		}
	}
	f, _ := core.FactsOf(core.DefaultAgent)
	return f.InstallLine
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
			u.askRefocus()
		}
		return
	}
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	body := u.SignInBodyOf(v)
	focus := st.shown != v.Account.ID || st.live != body.Live
	st.shown, st.live = v.Account.ID, body.Live
	if id := signInPrimaryID(body); focus || id != st.primary {
		st.primary, st.since = id, gtx.Now
	}
	u.signInSheetKeys(gtx, v, body)
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	u.Area("sheet:sign-in:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
	w := min(gtx.Dp(signInSheetWidth), win.X-gtx.Dp(32))
	top := gtx.Dp(asksheet.SheetTop)
	defer op.Offset(image.Pt((win.X-w)/2, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(win.Y-top-gtx.Dp(20), gtx.Dp(160)))}
	content := kit.Labelled("sheet:sign-in", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.tag)
		u.NoTabStop(&st.tag)
		if focus {
			if body.Term && body.Live {
				u.Term.Refocus = core.SignInTermID
			} else if body.Live {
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
				if body.Term {
					return layout.Inset{Top: 10}.Layout(gtx, u.signInTermView(body))
				}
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
	})
	dims := u.TabScoped(gtx, "sheet:sign-in", func(gtx layout.Context) layout.Dimensions {
		return asksheet.Frame(&u.Kit, gtx, content)
	})
	if !v.FlashAt.IsZero() && u.now.Before(v.FlashAt.Add(signInFlashFor)) {
		r := min(gtx.Dp(theme.RadiusWindow), min(dims.Size.X, dims.Size.Y)/2)
		u.Strokes.Band(gtx, image.Rectangle{Max: dims.Size}, r, max(1, gtx.Dp(kit.RingWidth)), theme.Accent)
		u.WakeAt(v.FlashAt.Add(signInFlashFor))
	}
}

func signInPrimaryID(body SignInBody) string {
	for _, b := range body.Buttons {
		if b.Primary && b.Off == "" && b.Do != nil {
			return b.ID
		}
	}
	return ""
}

func (u *UI) signInSheetKeys(gtx layout.Context, v core.SignInView, body SignInBody) {
	st := &u.signInSheet
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &st.tag}, key.Filter{Name: key.NameReturn, Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && !e.Repeat && gtx.Now.Sub(st.since) >= uiview.SwapGuard {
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
	if v.Terminal {
		title, lead, points = ownSignInHead(v)
	}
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
		if b.Title == "" {
			return layout.Dimensions{}
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.GroupFace(gtx, gtx.Constraints.Min)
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
			screen = said.Tail(u.signIns.SignInScreen(), 12)
		}
		ink := theme.Text
		if b.Grey {
			ink = theme.TextDim
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.GroupFace(gtx, gtx.Constraints.Min)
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
							return u.fieldEditor("sign-in:type", &st.code, "type or paste here, then "+keymap.KeyWord(key.NameReturn), theme.TextSizeSmall)(gtx)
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
		children = append(children, layout.Flexed(1, u.FootRoom("sign-in")))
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
