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

const signInRowsFold unit.Dp = 440

const signInPlaceColumn unit.Dp = 190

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
		for i, r := range rows {
			if i > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12}.Layout(gtx, kit.Hline(theme.Hair))
				}))
			}
			children = append(children, layout.Rigid(u.planSignInRow(a, r)))
		}
		if len(rows) == 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, u.Area("account-sign-in:none", u.detailNote("Not signed in anywhere yet; claude signs in when its first agent starts, or you can sign in here.")))
			}))
		}
		if else_ := u.State().SignInSomewhereElse(a.ID); len(else_) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 9}.Layout(gtx, u.signInElsewhere(a, else_))
			}))
		}
		if t, tested := u.testOf(a.ID); tested || t.Running {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Bottom: 8}.Layout(gtx, u.accountState(a))
			}))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12}.Layout(gtx, kit.Hline(theme.Hair))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return buttonsThenEnd(gtx, 8, []layout.Widget{func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &p.whatGets, "btn:account-gets", "What the Agent Gets…", false)
					}}, func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &p.test, "btn:account-test", "Test", false)
					})
				})
			}),
		)
		return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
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
		place := func(gtx layout.Context) layout.Dimensions {
			lb := u.Label(theme.FontUI, theme.TextSize, theme.Text, r.Words)
			lb.MaxLines = 1
			return u.Area(id+":place", lb.Layout)(gtx)
		}
		who := u.signInWho(id, l)
		button := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			switch {
			case l.Button == "":
				return layout.Dimensions{}
			case l.Off != "":
				return u.DisabledRowButton(gtx, "btn:"+id, l.Button, l.Off)
			}
			return u.SmallButton(gtx, c, "btn:"+id, l.Button, l.Primary)
		}
		answers := u.signInAnswers(r.Place, l.Answers)
		narrow := gtx.Constraints.Max.X < gtx.Dp(signInRowsFold)
		return layout.Inset{Left: 12, Right: 10, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if narrow {
				lines := []layout.FlexChild{layout.Rigid(place), kit.Vspace(3), layout.Rigid(who)}
				if l.Button != "" {
					lines = append(lines, kit.Vspace(5), layout.Rigid(button))
				}
				if l.Sub != "" {
					lines = append(lines, kit.Vspace(3), layout.Rigid(u.Area(id+":sub", u.detailNote(l.Sub))))
				}
				lines = append(lines, layout.Rigid(answers))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := gtx.Dp(signInPlaceColumn)
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
							return place(gtx)
						}),
						kit.Hspace(8),
						layout.Flexed(1, who),
						kit.Hspace(8),
						layout.Rigid(button),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if l.Sub == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: signInPlaceColumn + 8, Top: 3}.Layout(gtx, u.Area(id+":sub", u.detailNote(l.Sub)))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: signInPlaceColumn + 8}.Layout(gtx, answers)
				}),
			)
		})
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
			lines = append(lines, kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.SmallButton(gtx, c, id, a.Label, false)
				}),
				kit.Vspace(3), layout.Rigid(u.Area(id+":line", u.detailNote(a.Line))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
}

func (u *SettingsView) signInWho(id string, l SignInRowLook) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ink, dot := theme.TextDim, theme.TextFaint
		switch l.Tone {
		case toneOK:
			ink, dot = theme.Text, uiview.SbGreen()
		case toneBad:
			ink, dot = SbRed(), SbRed()
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FilledDot(gtx, dot, gtx.Dp(dotLineDot))
			}),
			kit.Hspace(dotLineGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				rest := l.Words
				room := gtx.Constraints.Max.X
				restW := u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, rest)
				afterW := 0
				if l.After != "" {
					afterW = u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, " "+l.After)
				}
				email := ""
				if l.Email != "" {
					email = u.cutMiddleTo(gtx, theme.FontUI, theme.TextSizeSmall, l.Email, max(room-restW-afterW, gtx.Dp(60)))
				}
				parts := []layout.FlexChild{}
				if email != "" {
					parts = append(parts, layout.Rigid(u.Area(id+":email", u.Label(theme.FontUI, theme.TextSizeSmall, ink, email).Layout)))
				}
				if rest != "" {
					parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lb := u.Label(theme.FontUI, theme.TextSizeSmall, ink, rest)
						lb.MaxLines = 1
						return u.Area(id+":words", lb.Layout)(gtx)
					}))
				}
				if l.After != "" {
					parts = append(parts, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " "+l.After)
						lb.MaxLines = 1
						return u.Area(id+":after", lb.Layout)(gtx)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
			}),
		)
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
		var names []string
		for _, place := range places {
			names = append(names, SignInPlaceLabel(s, place))
		}
		if len(names) > 3 {
			names = append(names[:2], "+"+strconv.Itoa(len(names)-2)+" more")
		}
		p.elseMenu.Area.Activation = pointer.ButtonPrimary
		p.elseMenu.Area.AbsolutePosition = true
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return p.elseMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.LabelledBox("account-sign-in-else:more", func(gtx layout.Context) layout.Dimensions {
						return u.ButtonWith(gtx, &p.elseBtn, "btn:account-sign-in-else", kit.ButtonPlain, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
							return func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(u.ButtonLabel(kit.ButtonSmall, "Sign In Somewhere Else")(ink)),
									kit.Hspace(4),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
									}),
								)
							}
						})
					})(gtx)
				}, items)
			}),
			kit.Hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(names, " · "))
				lb.MaxLines = 1
				return u.Area("account-sign-in-else:places", lb.Layout)(gtx)
			}),
		)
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
		return u.SmallButton(gtx, c, "btn:start-sign-in:"+string(pane), "Sign In…", true)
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
						l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, " · it starts when you sign in")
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

func SignInCommand(acc core.Account, from core.SignInFrom) core.Command {
	if acc.SignsInItself() {
		asker := core.AskedInSettings
		if from == core.SignInFromBalloon {
			asker = core.AskedFromBalloon
		}
		return core.SignInPlan{Account: acc.ID, Place: core.SignInThisMac, Asker: asker}
	}
	return core.SignInAgain{AccountID: acc.ID, From: from}
}
