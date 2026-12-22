package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	startAgentsTitle  = "Agents"
	startAgentsWhy    = "The Concierge and new spaces will use the one you pick."
	startAgentsNone   = "No agent found on this Mac. Bento runs Claude Code, Codex or OpenCode: install one."
	startWhyLooking   = "Looking for agents on this Mac…"
	startWhyPick      = "Pick the agent you use above."
	startCardLooking  = "Looking…"
	startCardNotHere  = "Not on this Mac"
	startCardSignedIn = "not signed in"
)

type startAgentCard struct {
	pick, signIn, copy widget.Clickable
	install, check     widget.Clickable
}

type startCard struct {
	word, name       string
	looking, missing bool
	version, account string
	signedOut        bool
	connected        []string
	picked           bool
	lone             bool
	install          string
}

func (u *UI) startCards() []startCard {
	s := u.state
	pick := s.NewSpaceAgentNow()
	var out []startCard
	for _, c := range s.AgentCandidates() {
		f, known := s.FoundAgentOf(c.Word)
		if (!c.BuiltIn || !startSuggestsInstall(s.AgentWordKind(c.Word))) && known && !f.Installed() {
			continue
		}
		card := startCard{word: c.Word, name: c.Name, looking: !known, missing: known && !f.Installed(),
			version: strings.TrimSpace(versionNumber(f.Version)), install: core.AgentInstallLine(c.Word),
			picked: pick.Known() && pick.Word == c.Word, lone: pick.Why == core.AgentPickLone && pick.Word == c.Word}
		if !card.looking && !card.missing {
			kind := s.AgentWordKind(c.Word)
			if own, ok := core.OwnProviderSignIn(kind); ok {
				card.signedOut = u.SignInProblem(own) != ""
				for _, c := range u.OwnSignIns(own) {
					card.connected = append(card.connected, c.Name)
				}
			} else if acc, ok := s.DefaultAccount(kind); ok {
				card.account = acc.Name
				card.signedOut = u.SignInProblem(acc.ID) != ""
			}
		}
		out = append(out, card)
	}
	return out
}

func startSuggestsInstall(k core.AgentKind) bool {
	return k.RunsConcierge() && core.AgentInstallLine(k.Name()) != ""
}

func startCardLine(c startCard) string {
	switch {
	case c.looking:
		return startCardLooking
	case c.missing:
		return startCardNotHere
	}
	parts := []string{}
	if c.version != "" {
		parts = append(parts, c.version)
	}
	if c.signedOut {
		return strings.Join(append(parts, startCardSignedIn), " · ")
	}
	if c.account != "" {
		parts = append(parts, c.account)
	}
	if len(c.connected) > 0 {
		parts = append(parts, connectedWords(c.connected))
	}
	if c.lone {
		parts = append(parts, core.LoneWords)
	}
	return strings.Join(parts, " · ")
}

const startCardConnectedShown = 2

func connectedWords(names []string) string {
	if len(names) <= startCardConnectedShown {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:startCardConnectedShown], ", ") + " +" + strconv.Itoa(len(names)-startCardConnectedShown)
}

func (u *UI) startAgentsInput(gtx layout.Context, cards []startCard) {
	v := &u.start
	if v.cards == nil {
		v.cards = map[string]*startAgentCard{}
	}
	for _, c := range cards {
		w := v.cardOf(c.word)
		if w.pick.Clicked(gtx) && !c.missing && !c.looking && u.state.Settings.NewSpaceAgent != c.word {
			u.sink.Push(core.SetNewSpaceAgent{Word: c.word})
		}
		if w.signIn.Clicked(gtx) {
			id := core.TerminalAccountID(u.state.AgentWordKind(c.word))
			cmd := core.Command(core.SignInAgain{AccountID: id, From: core.SignInFromStartScreen})
			if acc, ok := u.state.Account(id); ok {
				cmd = settingsview.SignInCommand(acc, core.SignInFromStartScreen)
			}
			u.sink.Push(cmd)
		}
		if w.install.Clicked(gtx) && c.missing && c.install != "" {
			if _, busy := u.state.AgentInstallRunning(); !busy {
				u.sink.Push(core.InstallAgent{Word: c.word, From: core.AgentInstallFromStartScreen})
			}
		}
		if w.check.Clicked(gtx) {
			u.checkAgentsAgain()
		}
	}
}

func (v *startScreen) cardOf(word string) *startAgentCard {
	if v.cards == nil {
		v.cards = map[string]*startAgentCard{}
	}
	w := v.cards[word]
	if w == nil {
		w = &startAgentCard{}
		v.cards[word] = w
	}
	return w
}

const startAgentsMinCard = 240

func (u *UI) startAgents(gtx layout.Context) layout.Dimensions {
	cards := u.startCards()
	u.startAgentsInput(gtx, cards)
	missing, found := false, false
	for _, c := range cards {
		missing = missing || c.missing
		found = found || !c.missing && !c.looking
	}
	why := startAgentsWhy
	if !found && missing {
		why = startAgentsNone
	}
	kids := []layout.FlexChild{
		layout.Rigid(u.Area("start:agents-title", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, startAgentsTitle).Layout)),
		kit.Vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Dim(why)
			l.MaxLines = 0
			return u.Area("start:agents-why", l.Layout)(gtx)
		}),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startCardsRow(gtx, cards) }),
	}
	for _, c := range cards {
		if in, ok := u.state.AgentInstallOf(c.word); ok && c.missing && in.End != core.AgentInstalled {
			kids = append(kids, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.startInstallEnd(gtx, c, in)
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startCardsRow(gtx layout.Context, cards []startCard) layout.Dimensions {
	n := len(cards)
	if n == 0 {
		return layout.Dimensions{}
	}
	gap := gtx.Dp(10)
	width := gtx.Constraints.Max.X
	side := (width-gap*(n-1))/n >= gtx.Dp(startAgentsMinCard)
	cardW := width
	if side {
		cardW = (width - gap*(n-1)) / n
	}
	hs := make([]int, n)
	tallest := 0
	for i, c := range cards {
		m := op.Record(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(cardW, 0))
		cg.Constraints.Max.Y = gtx.Constraints.Max.Y
		hs[i] = u.startCardBody(cg, c, false).Size.Y
		m.Stop()
		tallest = max(tallest, hs[i])
	}
	y, x := 0, 0
	for i, c := range cards {
		h := hs[i]
		if side {
			h = tallest
		}
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(cardW, h))
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		u.startCard(cg, c)
		t.Pop()
		if side {
			x += cardW + gap
		} else {
			y += h + gap
		}
	}
	if side {
		return layout.Dimensions{Size: image.Pt(width, tallest)}
	}
	return layout.Dimensions{Size: image.Pt(width, y-gap)}
}

func (u *UI) startCard(gtx layout.Context, c startCard) layout.Dimensions {
	w := u.start.cardOf(c.word)
	size := gtx.Constraints.Min
	r := min(gtx.Dp(theme.RadiusGroup), size.Y/2)
	id := "start:agent:" + c.word
	frame := func(gtx layout.Context) layout.Dimensions {
		kit.FillRoundRect(gtx, size, theme.Bg, r)
		switch {
		case c.picked:
			kit.FillRoundRect(gtx, size, theme.Selected, r)
		case !c.missing && !c.looking && w.pick.Hovered():
			kit.FillRoundRect(gtx, size, theme.Hover, r)
		}
		return layout.Dimensions{Size: size}
	}
	frame(gtx)
	if !c.missing && !c.looking {
		u.Ringed(gtx, &w.pick, r, func(gtx layout.Context) layout.Dimensions {
			return w.pick.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(c.picked).Add(gtx.Ops)
				return layout.Dimensions{Size: size}
			}))
		})
	} else {
		u.Area(id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	}
	return u.startCardBody(gtx, c, true)
}

func (u *UI) startCardBody(gtx layout.Context, c startCard, draw bool) layout.Dimensions {
	w := u.start.cardOf(c.word)
	least := gtx.Constraints.Min
	gtx.Constraints.Min = image.Point{X: gtx.Constraints.Max.X}
	nameInk, lineInk := theme.Text, theme.TextDim
	if c.missing {
		nameInk = theme.TextDim
	}
	if c.signedOut {
		lineInk = uiview.SbAmber()
	}
	kids := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if c.missing {
						return u.RadioFace(gtx, false, true)
					}
					return u.RadioDot(gtx, c.picked)
				}),
				kit.Hspace(7),
				layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, nameInk, c.name).Layout),
			)
		}),
		kit.Vspace(3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, lineInk, startCardLine(c))
			l.MaxLines = 2
			defer pointer.PassOp{}.Push(gtx.Ops).Pop()
			return u.Area("start:agent:"+c.word+":line", l.Layout)(gtx)
		}),
	}
	if c.signedOut {
		kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &w.signIn, "btn:start-sign-in:"+c.word, "Sign In…", false)
		}))
	}
	if c.missing && c.install != "" {
		kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.InstallLine(gtx, &w.copy, "start:agent:"+c.word+":install", c.install)
		}), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startInstallButton(gtx, w, c)
		}))
	}
	dims := layout.Inset{Top: 9, Bottom: 9, Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
	if draw {
		dims.Size = image.Pt(max(dims.Size.X, least.X), max(dims.Size.Y, least.Y))
	}
	return dims
}

func (u *UI) startInstallButton(gtx layout.Context, w *startAgentCard, c startCard) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	u.NoteAgentInstallDrawn(c.word)
	id := "btn:start-install:" + c.word
	in, ran := u.state.AgentInstallOf(c.word)
	other, busy := u.state.AgentInstallRunning()
	switch {
	case ran && in.Running:
		return u.SmallBusyButton(gtx, &w.install, id, "Installing…")
	case busy && other.Word != c.word:
		return u.SmallDisabledButton(gtx, id, "Install", "Wait for "+u.state.AgentWordName(other.Word)+" to finish installing")
	case ran && in.End == core.AgentInstallFailed:
		return u.SmallButton(gtx, &w.install, id, "Try Again", false)
	}
	return u.SmallButton(gtx, &w.install, id, "Install", false)
}

func (u *UI) startInstallEnd(gtx layout.Context, c startCard, in core.AgentInstall) layout.Dimensions {
	w := u.start.cardOf(c.word)
	output := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.InstallOutput(gtx, "start:install-output:"+c.word, in.Output)
	})
	why := func(ink color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, in.Why)
			l.MaxLines = 0
			return u.Area("start:install-why:"+c.word, l.Layout)(gtx)
		})
	}
	var kids []layout.FlexChild
	switch {
	case in.Running:
		kids = append(kids, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Installing "+c.name+"…").Layout), kit.Vspace(4), output)
	case in.End == core.AgentInstallFailed:
		kids = append(kids, why(theme.Danger))
		if strings.TrimSpace(in.Output) != "" {
			kids = append(kids, kit.Vspace(4), output)
		}
	case in.End == core.AgentInstallNotFound:
		kids = append(kids, why(uiview.SbAmber()), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &w.check, "btn:start-check-again", "Check Again", false)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}
