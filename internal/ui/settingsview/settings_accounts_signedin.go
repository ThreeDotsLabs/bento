package settingsview

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const PlanSignInNote = "A Claude plan signs in where it runs: claude stores and refreshes the session there. An API key doesn't need per-environment sign-ins."

type signInTone int

const (
	toneOff signInTone = iota
	toneOK
	toneBad
)

type SignInRowLook struct {
	Email, Words, After string
	Tone                signInTone
	Button              string
	Primary             bool
	Off                 string
	Sub                 string
	Answers             []core.SignInAnswer
}

func UnreachedSignInWords(r core.SignInRow) string {
	was := "not signed in"
	if r.SignedIn() {
		was = firstNonEmpty(r.Reading.Email, "signed in")
	}
	if !r.Read {
		return "can't reach it · not read yet"
	}
	return "can't reach it · was " + was + " at " + r.Reading.At.Local().Format("15:04")
}

func firstNonEmpty(ws ...string) string {
	for _, w := range ws {
		if w != "" {
			return w
		}
	}
	return ""
}

func sentenceEnd(line string) string {
	if strings.HasSuffix(line, "…") {
		return line
	}
	return strings.TrimSuffix(line, ".") + "."
}

func SignInRowLookOf(s *core.State, acc core.Account, r core.SignInRow) SignInRowLook {
	var l SignInRowLook
	switch {
	case r.Unreached:
		l.Words, l.Tone = UnreachedSignInWords(r), toneOff
		return l
	case r.SigningIn && r.SignIn.Running():
		l.Words, l.Tone = "signing in…", toneOff
	case r.HasTrouble && r.Trouble.Kind == core.SignInUnreadable:
		l.Words, l.Tone = r.Trouble.Words(), toneOff
	case r.HasTrouble && r.Trouble.Kind == core.SignInKeychainLocked:
		what, why, _ := strings.Cut(r.Trouble.Words(), ": ")
		l.Words, l.Tone, l.Button = what, toneBad, "Try Again"
		if why != "" {
			l.Sub = sentenceEnd(uiview.UpperFirst(why))
		}
	case r.HasTrouble:
		l.Words, l.Tone, l.Button, l.Primary = "not signed in", toneBad, "Sign In…", true
		l.Sub = "Its folder is gone: " + r.Trouble.Path
		if r.Trouble.Kind == core.SignInFolderUnreadable {
			l.Sub = "bento can't read its folder: " + r.Trouble.Path
		}
	case r.Differs:
		l.Email, l.Words, l.Tone, l.Button = r.Reading.Email, ", not "+r.Want, toneBad, "Sign In Again…"
		l.Answers = r.Answers
		if known, ok := s.Account(r.Known); ok {
			l.Sub = r.Reading.Email + " is the account of " + known.Name + "."
		}
	case r.SignedIn():
		l.Email, l.Tone, l.Button = r.Reading.Email, toneOK, "Sign Out"
		if l.Email == "" {
			l.Words = "signed in"
		}
		if r.Place == core.SignInSandboxes {
			l.Sub = "Used by every agent on " + acc.Name + " in Docker, VM, or Mac sandboxes on this Mac; stored in a folder readable by those sandboxes."
		}
		if _, remote := r.Place.RemEnv(); remote {
			l.Sub = "Used by every agent on " + acc.Name + " on " + r.Words + "; stored in a folder on " + r.Words + " readable by agents there."
		}
	default:
		l.Words, l.Button, l.Tone = "not signed in", "Sign In…", toneOff
		if len(r.Waiting) > 0 {
			l.Tone, l.Primary = toneBad, true
			l.After = "· " + waitingWords(s, r.Waiting)
		}
	}
	if l.Button != "" && l.Button != "Try Again" {
		why := s.SignInPlaceOff(r.Place)
		if why == "" && l.Button != "Sign Out" {
			why = s.SignInOff(acc, r.Place)
		}
		if why != "" {
			l.Off, l.Primary = why, false
			l.Sub = sentenceEnd(uiview.UpperFirst(why))
		}
	}
	return l
}

func (l SignInRowLook) State() (words, under string, ink kit.Colour) {
	ink = StateFine()
	if l.Tone == toneBad {
		ink = StateBad()
	}
	switch {
	case l.Email != "" && l.Words != "":
		return "Another account", l.Email + l.Words, ink
	case l.Email != "":
		return "Signed in", l.Email, ink
	}
	words, under, _ = strings.Cut(l.Words, " · ")
	under = strings.TrimPrefix(under+" "+l.After, " ")
	return uiview.UpperFirst(words), uiview.UpperFirst(strings.TrimPrefix(under, "· ")), ink
}

func waitingWords(s *core.State, panes []core.ID) string {
	first, ok := s.PaneWords(panes[0])
	if !ok {
		first = "an agent"
	}
	if len(panes) == 1 {
		return first + " waits"
	}
	return first + " and " + strconv.Itoa(len(panes)-1) + " more wait"
}

func (u *SettingsView) planSignedInBox(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		if p.signInLooked != a.ID {
			p.signInLooked = a.ID
			if l, ok := u.AccountsSrc().(uiview.SandboxSignInLooker); ok {
				l.LookForSandboxSignIn()
			}
		}
		rows := u.State().SignInRows(a.ID)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		var children []layout.FlexChild
		wells := make([]int, max(len(rows), 1))
		for i := range wells {
			wells[i] = 1
		}
		for i, r := range rows {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return InWellAt(gtx, wells, i, u.planSignInRow(a, r))
			}))
		}
		if len(rows) == 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return InWellAt(gtx, wells, 0, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.UniformInset(lookRowPadX).Layout(gtx, u.Area("account-sign-in:none", u.detailNote("Not signed in anywhere yet. claude signs in when its first agent starts, or you can sign in here.")))
				})
			}))
		}
		var somewhere layout.Widget
		if places := u.State().SignInSomewhereElse(a.ID); len(places) > 0 {
			somewhere = u.signInElsewhere(a, places)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return flowMiddle(gtx, 8, 8, somewhere,
					u.smallButton(&p.whatGets, "btn:account-gets", "What the Agent Gets…"),
					u.smallButton(&p.test, "btn:account-test", "Test"))
			})
		}))
		if t, tested := u.testOf(a.ID); (tested || t.Running) && !u.accountStandOf(a).test {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8}.Layout(gtx, u.accountState(a))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) planSignInRow(a core.Account, r core.SignInRow) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		l := SignInRowLookOf(u.State(), a, r)
		id := "account-sign-in:" + string(r.Place)
		c := p.signInButton(r.Place)
		if c.Clicked(gtx) && l.Button != "" && l.Off == "" && !u.HeldInProposal() {
			var cmd core.Command
			switch l.Button {
			case "Sign Out":
				cmd = core.SignOutPlan{Account: a.ID, Place: r.Place}
			case "Try Again":
				cmd = core.ReadPlanSignIn{Account: a.ID, Place: r.Place}
			default:
				cmd = core.SignInPlan{Account: a.ID, Place: r.Place, Asker: core.AskedInSettings}
			}
			if err := u.dispatchNow(cmd); err != nil {
				p.err = err.Error()
			}
		}
		words, _, _ := l.State()
		t := Thing{ID: id, Tile: u.signInTile(r.Place), Name: r.Words, State: words, StateW: u.signInWho(id, l)}
		if l.Button != "" {
			t.Actions = func(gtx layout.Context) layout.Dimensions {
				if l.Off != "" {
					return u.DisabledRowButton(gtx, "btn:"+id, l.Button, l.Off)
				}
				return u.rowButton(gtx, c, "btn:"+id, l.Button)
			}
		}
		if l.Sub != "" {
			t.LineW = u.Area(id+":sub", u.detailNote(l.Sub))
		}
		if len(l.Answers) > 0 {
			t.More = u.signInAnswers(r.Place, l.Answers)
		}
		return u.Area(id+":place", func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) })(gtx)
	}
}

func (u *SettingsView) signInAnswers(place core.SignInPlace, answers []core.SignInAnswer) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		var lines []layout.FlexChild
		for _, a := range answers {
			id := "btn:account-sign-in-keep:" + string(place)
			if _, split := a.Cmd.(core.SplitSignIn); split {
				id = "btn:account-sign-in-split:" + string(place)
			}
			c := p.signInAnswerButton(id)
			if c.Clicked(gtx) && !u.HeldInProposal() {
				if err := u.dispatchNow(a.Cmd); err != nil {
					p.err = err.Error()
				}
			}
			if len(lines) > 0 {
				lines = append(lines, kit.Vspace(10))
			}
			lines = append(lines,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.rowButton(gtx, c, id, a.Label)
				}),
				kit.Vspace(3), layout.Rigid(u.Area(id+":line", u.detailNote(a.Line))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
}

func (u *SettingsView) signInWho(id string, l SignInRowLook) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		ink := theme.TextDim
		if l.Tone == toneBad {
			ink = StateBad()
		}
		f, size := theme.FontUIMedium, theme.TextSizeNote
		one := func(id, text string, ink kit.Colour, f font.Font) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				lb := u.Label(f, size, ink, text)
				lb.MaxLines = 1
				if id == "" {
					return lb.Layout(gtx)
				}
				return u.Area(id, lb.Layout)(gtx)
			}
		}
		if l.Email == "" {
			parts := []layout.FlexChild{layout.Rigid(one(id+":words", uiview.UpperFirst(l.Words), ink, f))}
			if l.After != "" {
				parts = append(parts, layout.Flexed(1, one(id+":after", " "+l.After, theme.TextDim, theme.FontUI)))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
		}
		lead := "Signed in as "
		used := u.textWidth(gtx, f, size, lead) + u.textWidth(gtx, f, size, l.Words)
		email := u.cutMiddleTo(gtx, f, size, l.Email, max(gtx.Constraints.Max.X-used, gtx.Dp(60)))
		parts := []layout.FlexChild{layout.Rigid(one("", lead, ink, f)), layout.Rigid(one(id+":email", email, ink, f))}
		if l.Words != "" {
			parts = append(parts, layout.Rigid(one(id+":words", l.Words, ink, f)))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
	}
}

func (u *SettingsView) textWidth(gtx layout.Context, f font.Font, size unit.Sp, text string) int {
	if text == "" {
		return 0
	}
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	macro := op.Record(g.Ops)
	d := u.Label(f, size, theme.Text, text).Layout(g)
	macro.Stop()
	return d.Size.X
}

func (u *SettingsView) cutMiddleTo(gtx layout.Context, f font.Font, size unit.Sp, text string, room int) string {
	if u.textWidth(gtx, f, size, text) <= room {
		return text
	}
	rs := []rune(text)
	lo, hi := 0, len(rs)-1
	best := "…"
	for lo <= hi {
		keep := (lo + hi) / 2
		head := (keep + 1) / 2
		cut := string(rs[:head]) + "…" + string(rs[len(rs)-(keep-head):])
		if u.textWidth(gtx, f, size, cut) <= room {
			best, lo = cut, keep+1
		} else {
			hi = keep - 1
		}
	}
	return best
}

func (u *SettingsView) signInElsewhere(a core.Account, places []core.SignInPlace) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		s := u.State()
		items := func() []menus.MenuItem {
			var out []menus.MenuItem
			for _, place := range places {
				label := SignInPlaceLabel(s, place)
				it := menus.MenuItem{Id: "account-sign-in-else:" + string(place), Label: label}
				if why := s.SignInOff(a, place); why != "" {
					it.Disabled, it.Line = true, uiview.UpperFirst(why)
				} else {
					it.Action = func() {
						if err := u.dispatchNow(core.SignInPlan{Account: a.ID, Place: place, Asker: core.AskedInSettings}); err != nil {
							p.err = err.Error()
						}
					}
				}
				out = append(out, it)
			}
			return out
		}
		p.elseMenu.Area.Activation = pointer.ButtonPrimary
		p.elseMenu.Area.AbsolutePosition = true
		return p.elseMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.LabelledBox("account-sign-in-else:more", func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, &p.elseBtn, "btn:account-sign-in-else", kit.ButtonPlain, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
					return onRowLine(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.ButtonLabel(kit.ButtonRegular, "Sign In Somewhere Else")(ink)),
							kit.Hspace(4),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
							}),
						)
					})
				})
			})(gtx)
		}, items)
	}
}

func SignInPlaceLabel(s *core.State, place core.SignInPlace) string {
	switch place {
	case core.SignInThisMac:
		return "This Mac"
	case core.SignInSandboxes:
		return "Sandboxes on this Mac"
	}
	return strings.TrimPrefix(s.SignInPlaceWords(place), "on ")
}

func (p *accountsPage) signInButton(place core.SignInPlace) *widget.Clickable {
	if p.signInBtns == nil {
		p.signInBtns = map[core.SignInPlace]*widget.Clickable{}
	}
	c := p.signInBtns[place]
	if c == nil {
		c = &widget.Clickable{}
		p.signInBtns[place] = c
	}
	return c
}

func (p *accountsPage) signInAnswerButton(id string) *widget.Clickable {
	if p.signInAnswerBtns == nil {
		p.signInAnswerBtns = map[string]*widget.Clickable{}
	}
	c := p.signInAnswerBtns[id]
	if c == nil {
		c = &widget.Clickable{}
		p.signInAnswerBtns[id] = c
	}
	return c
}

func (u *SettingsView) signInForStartButton(pane core.ID) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := &u.SandboxTabOf(pane).SignIn
		if c.Clicked(gtx) {
			u.Sink().Push(core.SignInForStart{PaneID: pane})
		}
		return u.Button(gtx, c, "btn:start-sign-in:"+string(pane), "Sign In…", true)
	}
}

func (u *SettingsView) signInWaitLine(pane core.ID, line string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(kit.LabelledBox("start-sign-in:"+string(pane), u.Label(theme.FontUI, theme.TextSize, SbRed(), line).Layout)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, ".  It starts when you sign in.")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}),
			kit.Hspace(10),
			layout.Rigid(u.signInForStartButton(pane)),
		)
	}
}

type SignInNeed struct {
	Words   string
	Missing bool
	SignIn  core.Command
}

func (u *SettingsView) SignInNeedAt(acc core.Account, place core.SignInPlace, from core.SignInFrom) (SignInNeed, bool) {
	plan := acc.SignsInItself()
	if plan && place != core.SignInThisMac {
		need, ok := u.State().SignInNeedOf(acc, place)
		if !ok || !u.ReadsSignIns() {
			return SignInNeed{}, false
		}
		if place == core.SignInSandboxes && u.State().SandboxSignIn == (core.SandboxSignInWhere{}) {
			if l, ok := u.AccountsSrc().(uiview.SandboxSignInLooker); ok {
				l.LookForSandboxSignIn()
			}
		}
		line := SignInNeed{Words: need.Words}
		if need.Now {
			line.SignIn = SignInCommand(acc, place, from)
		}
		return line, true
	}
	if _, remote := place.RemEnv(); remote {
		return SignInNeed{}, false
	}
	why := u.SignInProblem(acc.ID)
	if unread := u.SignInUnread(acc.ID); why == "" && unread != "" {
		return SignInNeed{Words: unread + ".", SignIn: SignInCommand(acc, core.SignInThisMac, from)}, true
	}
	if why == "" {
		return SignInNeed{}, false
	}
	return SignInNeed{Words: uiview.UpperFirst(why), Missing: true, SignIn: SignInCommand(acc, core.SignInThisMac, from)}, true
}

func SignInCommand(acc core.Account, place core.SignInPlace, from core.SignInFrom) core.Command {
	if acc.SignsInItself() {
		asker := core.AskedInSettings
		if from == core.SignInFromBalloon {
			asker = core.AskedFromBalloon
		}
		return core.SignInPlan{Account: acc.ID, Place: place, Asker: asker}
	}
	return core.SignInAgain{AccountID: acc.ID, From: from}
}
