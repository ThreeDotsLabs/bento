package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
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
	SignInUnread(id core.ID) string
	SignInLooked(id core.ID) bool
	ReadsSignIns() bool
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

func (u *UI) SignInUnread(id core.ID) string {
	if u.signIns == nil {
		return ""
	}
	return u.signIns.SignInUnread(id)
}

func (u *UI) SignInLooked(id core.ID) bool {
	return u.signIns == nil || u.signIns.SignInLooked(id)
}

func (u *UI) ReadsSignIns() bool { return u.signIns != nil && u.signIns.ReadsSignIns() }

const SignInRefusedWhy = core.SignInFirst

type signInSheetState struct {
	tag                 bool
	left, cancel, start widget.Clickable
	code                widget.Editor
	frame               asksheet.Sheet
	parts               signInPartsState
	shown               core.ID
	from                event.Tag
	live                bool
	primary             string
	since               time.Time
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

func signInPage(program string) string {
	switch program {
	case "Codex":
		return "auth.openai.com"
	case opencodeProgram:
		return "the provider's page"
	}
	return "claude.ai"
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
	Quiet     bool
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
	page := signInPage(prog)
	cancel := signInButton{ID: "btn:sign-in-cancel", Label: "Cancel", Chord: keymap.Spell("Esc"), Do: do(SignIns.CancelSignInSheet)}
	if u.signInTermLive() {
		cancel.Chord = ""
	}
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
		b = u.signInWaitingBody(v, acc, cmd, page, cancel, startLeft)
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

func (u *UI) signInWaitingBody(v core.SignInView, acc, cmd, page string, cancel, start signInButton) SignInBody {
	b := SignInBody{Mark: markWait, Screen: true, Live: v.Running, Buttons: []signInButton{start, cancel}}
	switch v.Phase {
	case core.PhaseStarting:
		b.Title, b.Line = "Starting "+cmd+"…", "bento runs "+cmd+"'s own login, which opens your browser itself."
		b.Buttons[0].Off = cmd + " is starting."
	case core.PhasePasted:
		b.Title, b.Line, b.Live = "Checking the code…", cmd+" is asking "+page+".", false
	case core.PhaseBadCode:
		b.Mark, b.Title, b.ClaudeLine = markBad, cmd+" didn't take the code", v.ClaudeLine
		b.Line = "Copy the full code from " + page + " and paste it again."
	case core.PhaseStopping:
		b.Title, b.Line, b.Live, b.Grey = "Stopping the old "+cmd+" login…", "Both use port 1455, so the old one ends first. Its browser tab stops working.", false, true
		b.Buttons[0].Off = "The old " + cmd + " login is stopping."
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
		b.Screen, b.Fold = false, true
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

const (
	signInSheetWidth         = confirmSheetWidth
	signInTermWidth  unit.Dp = asksheet.MaxWidth
)

const signInFlashFor = 600 * time.Millisecond

func (u *UI) layoutSignInSheet(gtx layout.Context) {
	st := &u.signInSheet
	v, ok := u.SignInSheetOf()
	if !ok {
		if st.shown != "" {
			st.shown, st.parts.turned = "", false
			st.code.SetText("")
			u.keysBackTo(gtx, &st.from)
		}
		return
	}
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	body := u.SignInBodyOf(v)
	focus := st.shown != v.Account.ID || st.live != body.Live
	if st.shown == "" {
		st.from = u.FocusedTag(gtx)
	}
	st.shown, st.live = v.Account.ID, body.Live
	if id := signInPrimaryID(body); focus || id != st.primary {
		st.primary, st.since = id, gtx.Now
	}
	u.signInSheetKeys(gtx, v, body)
	u.NoTabStop(&st.tag)
	if focus {
		switch {
		case body.Term && body.Live:
			u.Term.Refocus = core.SignInTermID
		case body.Live:
			gtx.Execute(key.FocusCmd{Tag: &st.code})
		default:
			gtx.Execute(key.FocusCmd{Tag: &st.tag})
		}
	}
	a := asksheet.Ask{ID: "sign-in", Body: u.signInBodyView(v, body), Answers: u.signInFoot(body)}
	var points [][2]string
	a.Title, a.Fact, points = SignInHead(v.Program)
	if v.Terminal {
		a.Title, a.Fact = ownSignInHead(v)
		points = nil
	}
	a.Words = u.signInHeadWords(a.Fact, points)
	if v.State == core.SignInDone && !v.Terminal {
		a.Fact, a.Words = "", nil
	}
	width := signInSheetWidth
	if v.Terminal {
		width = signInTermWidth
	}
	asksheet.Scrim(&u.Kit, gtx, "sheet:sign-in")
	b := asksheet.Box{ID: "sheet:sign-in", Width: width, Place: asksheet.Hung, Tag: &st.tag}
	win := gtx.Constraints.Max
	dims := u.TabScoped(gtx, "sheet:sign-in", func(gtx layout.Context) layout.Dimensions {
		return u.layoutBox(gtx, b, &st.frame, &a)
	})
	if !v.FlashAt.IsZero() && u.now.Before(v.FlashAt.Add(signInFlashFor)) {
		r := min(gtx.Dp(theme.RadiusWindow), min(dims.Size.X, dims.Size.Y)/2)
		at := op.Offset(b.At(gtx, win, dims.Size)).Push(gtx.Ops)
		u.Strokes.Band(gtx, image.Rectangle{Max: dims.Size}, r, max(1, gtx.Dp(kit.RingWidth)), theme.Accent)
		at.Pop()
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

func (u *UI) signInPara(id, s string, ink kit.Colour, size unit.Sp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, size, ink, s)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return u.Area(id, l.Layout)(gtx)
	}
}

func (u *UI) signInHeadWords(lead string, points [][2]string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.Area("sign-in:lead", u.wrapText(theme.FontUI, theme.TextSize, theme.TextDim, lead)))}
		for i, p := range points {
			id := "sign-in:point-" + uiview.Itoa(i+1)
			children = append(children, kit.Vspace(8),
				layout.Rigid(u.Area(id, u.wrapText(theme.FontUIMedium, theme.TextSizeNote, theme.Text, p[0]))),
				layout.Rigid(u.signInPara(id+"-line", p[1], theme.TextDim, theme.TextSizeNote)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) signInBodyView(v core.SignInView, b SignInBody) layout.Widget {
	st := &u.signInSheet
	st.code.SingleLine, st.code.Submit = true, true
	return func(gtx layout.Context) layout.Dimensions {
		u.signInCodeSubmitted(gtx)
		screen := ""
		if u.signIns != nil {
			screen = said.Tail(u.signIns.SignInScreen(), 12)
		}
		p := signInParts{ids: ownSignInIDs, cmd: signInCommand(v.Program), screen: screen, link: v.Link, state: &st.parts, code: &st.code,
			openLink: func() {
				if u.signIns != nil {
					u.signIns.OpenSignInLink()
				}
			}}
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.signInGroup(gtx, p, b) })}
		if b.Term {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				top := unit.Dp(12)
				if b.Title == "" {
					top = 0
				}
				return layout.Inset{Top: top}.Layout(gtx, u.signInTermView(b))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

type signInParts struct {
	ids          signInIDs
	cmd          string
	screen, link string
	state        *signInPartsState
	code         *widget.Editor
	openLink     func()
}

type signInIDs struct {
	state, line, screen, link, code, fold string
}

var ownSignInIDs = signInIDs{state: "sign-in:state", line: "sign-in:line", screen: "sign-in:screen", link: "sign-in:link", code: "sign-in:type",
	fold: "btn:sign-in-screen"}

type signInPartsState struct {
	fold, link widget.Clickable
	turned     bool
}

func (u *UI) signInGroup(gtx layout.Context, p signInParts, b SignInBody) layout.Dimensions {
	st := p.state
	if st.fold.Clicked(gtx) {
		st.turned = !st.turned
	}
	if st.link.Clicked(gtx) && p.link != "" {
		p.openLink()
	}
	var parts []layout.Widget
	grouped := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return asksheet.RowGroups(gtx, 1, false, nil, func(gtx layout.Context, _ int) layout.Dimensions { return w(gtx) })
		}
	}
	switch {
	case b.Title == "":
	case b.Mark == markWait:
		parts = append(parts, grouped(func(gtx layout.Context) layout.Dimensions { return u.signInWaits(gtx, p, b) }))
	default:
		kind := map[signInMark]kit.NoticeKind{markOK: kit.NoticeDone, markBad: kit.NoticeBad, markWarn: kit.NoticeWaits}[b.Mark]
		n := kit.Notice{ID: p.ids.state + ":notice", TitleID: p.ids.state, TextID: p.ids.line, Kind: kind, Title: b.Title, Text: b.Line,
			Raw: uiview.JoinNonEmpty("\n", b.ClaudeLine, b.Command)}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.NoticeView(gtx, n) })
	}
	types := b.Live && !b.Term
	shown := types
	if (b.Screen || b.Fold) && !b.Term && p.screen != "" {
		shown = b.Screen != st.turned || b.Screen && b.Live
		words := "Show " + p.cmd + "'s own output"
		if shown {
			words = "Hide " + p.cmd + "'s own output"
		}
		if !b.Screen || !b.Live {
			parts = append(parts, grouped(func(gtx layout.Context) layout.Dimensions {
				return asksheet.FoldRow(u.MenusOf(), gtx, &st.fold, p.ids.fold, words, "", shown)
			}))
		}
	}
	if shown {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.signInTerminal(gtx, p, b.Grey, types) })
	}
	children := make([]layout.FlexChild, 0, 2*len(parts))
	for i, w := range parts {
		if i > 0 {
			children = append(children, kit.Vspace(12))
		}
		children = append(children, layout.Rigid(w))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) signInWaits(gtx layout.Context, p signInParts, b SignInBody) layout.Dimensions {
	return layout.Inset{Top: 10, Bottom: 10, Left: asksheet.RowPadX(), Right: asksheet.RowPadX()}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(18)
				return u.Spinner(theme.Accent)(gtx)
			}),
			kit.Hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Area(p.ids.state, u.wrapText(theme.FontUIMedium, theme.TextSize, theme.Text, b.Title))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if b.Line == "" {
							return layout.Dimensions{}
						}
						return u.signInPara(p.ids.line, b.Line, theme.TextDim, theme.TextSizeNote)(gtx)
					}),
				)
			}),
		)
	})
}

func (u *UI) signInTerminal(gtx layout.Context, p signInParts, ended, types bool) layout.Dimensions {
	ink := theme.Text
	if ended {
		ink = theme.TextDim
	}
	var lines []string
	if p.screen != "" {
		lines = strings.Split(p.screen, "\n")
	}
	block := func(lines []string, ink kit.Colour) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.TermLabel(strings.Join(lines, "\n"))
			l.Color = ink
			return l.Layout(gtx)
		}
	}
	var rows []layout.FlexChild
	if len(lines) > 0 {
		if cmd, ok := strings.CutPrefix(lines[0], "$ "); ok {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TermPrompt(gtx, p.ids.screen+":cmd", cmd) }))
			lines = lines[1:]
		}
	}
	from, to := 0, 0
	if p.link != "" && !ended {
		from, to = linkLines(lines, p.link)
	}
	if to == 0 {
		from = len(lines)
	}
	if from > 0 {
		rows = append(rows, layout.Rigid(block(lines[:from], ink)))
	}
	if to > from {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.RingedLine(gtx, &p.state.link, func(gtx layout.Context) layout.Dimensions {
				return p.state.link.Layout(gtx, kit.Labelled(p.ids.link, block(lines[from:to], theme.Accent)))
			})
		}))
	}
	if to > 0 && to < len(lines) {
		rows = append(rows, layout.Rigid(block(lines[to:], ink)))
	}
	if types {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.signInTyped(gtx, p) }))
	}
	return u.TermBlock(gtx, kit.Term{ID: p.ids.screen, Lines: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}})
}

func (u *UI) signInTyped(gtx layout.Context, p signInParts) layout.Dimensions {
	return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := u.fieldEditor(p.ids.code, p.code, " type or paste here, then "+keymap.KeyWord(key.NameReturn), theme.TextSizeNote, kit.FieldCode)(gtx)
		call := m.Stop()
		if gtx.Focused(p.code) {
			at := p.code.CaretCoords()
			h := gtx.Dp(15)
			cursor := theme.Accent
			cursor.A = 0x90
			kit.FillRectAt(gtx, image.Rect(int(at.X), (dims.Size.Y-h)/2, int(at.X)+gtx.Dp(7), (dims.Size.Y+h)/2), cursor)
		}
		call.Add(gtx.Ops)
		return dims
	})
}

func linkLines(lines []string, link string) (from, to int) {
	for i, line := range lines {
		at := strings.Index(line, "http")
		if at < 0 {
			continue
		}
		part := strings.TrimSpace(line[at:])
		if !strings.HasPrefix(link, part) && !strings.HasPrefix(part, link) {
			continue
		}
		to = i + 1
		for got := len(part); to < len(lines) && got < len(link); to++ {
			t := strings.TrimSpace(lines[to])
			if t == "" || strings.Contains(t, " ") {
				break
			}
			got += len(t)
		}
		return i, to
	}
	return 0, 0
}

func (u *UI) signInFoot(b SignInBody) layout.Widget {
	st := &u.signInSheet
	return u.signInButtons(u.FootRoom("sign-in"), b.Buttons, func(btn signInButton) *widget.Clickable {
		switch {
		case btn.Left:
			return &st.left
		case btn.ID == "btn:sign-in-cancel":
			return &st.cancel
		}
		return &st.start
	})
}

func (u *UI) signInButtons(words layout.Widget, buttons []signInButton, pick func(signInButton) *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var left layout.Widget
		var right []layout.Widget
		for _, btn := range buttons {
			c := pick(btn)
			if c.Clicked(gtx) && btn.Off == "" && btn.Do != nil {
				btn.Do()
			}
			face := asksheet.Button{Click: c, ID: btn.ID, Label: btn.Label, Chord: btn.Chord, Off: btn.Off}
			if btn.Primary && !btn.Quiet {
				face.Kind = kit.ButtonPrimary
			}
			if btn.Left {
				left = u.boxAnswer(face)
				continue
			}
			right = append(right, u.boxAnswer(face))
		}
		return asksheet.FootRow(gtx, left, words, right...)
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
