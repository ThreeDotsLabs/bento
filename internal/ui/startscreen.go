package ui

import (
	"image"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type startScreen struct {
	setUp, newSpace, startWork, signIn, settings widget.Clickable
	watch, checkAgain                            widget.Clickable
	list                                         widget.List
	shownAt                                      time.Time
	lastFrame                                    uint64
	checked                                      bool
	cards                                        map[string]*startAgentCard
}

func (u *UI) StartScreenArrives(now time.Time) { u.start.shownAt = now }

func (u *UI) SetIcon(plain paint.ImageOp) { u.icon = plain }

const startReturnGuard = 600 * time.Millisecond

const startBodyWidth = 920

const startLineHeight = 1.45

const startTwoColumns = 828

const startLeadWidth = 84

const (
	startTitle        = "Welcome to Bento!"
	startSub          = "Set up your agents and spaces."
	startConcierge    = "An agent that sets up Bento for you. It asks about your projects and how you work."
	startCan          = "set up your project, how agents run, GitHub, notifications and keys."
	startAsksFirst    = "nothing changes until you press Approve."
	startCant         = "run commands, edit your files or change what it may do. It reads a folder only once you allow it."
	startSetUpLabel   = "Set Up Everything with the Concierge"
	startSetUpLine    = `Opens it and sends "` + core.SetUpMessage + `"`
	startGoOnLabel    = "Go On with the Concierge"
	startGoOnLine     = "Opens the conversation you started. Sends nothing."
	startHandTitle    = "Do it yourself"
	startHandLine     = "Add your project as a space, then take a look at Settings."
	startWhyNoProgram = "Needs Claude Code or Codex installed on this Mac."
	startWhyNone      = "The Concierge isn't available in this window."
)

var handWays = []struct {
	id, label, line string
	action          keymap.Action
}{
	{"btn:new-space-empty", "New Space…", "A folder on your Mac, or a git link to clone.", keymap.NewSpace},
	{"btn:start-work-empty", "Start Work from a Link…", "An issue or pull request link: Bento clones it and starts.", ""},
	{"btn:sign-in-github-start", core.GitHubSignInLabel, "So agents read issues and open pull requests. Optional.", ""},
	{"btn:settings-start", "Settings…", "Notifications, Keymap, Terminal, Review, Sandboxing, Accounts.", keymap.Settings},
}

func (u *UI) startShows() bool { return len(u.state.Spaces) == 0 }

func (u *UI) conciergeSetUpWhy() string {
	switch {
	case u.ConciergeSrc == nil:
		return startWhyNone
	case u.noAgentProgram():
		return startWhyNoProgram
	}
	s := u.state
	if !s.Settings.Concierge.ConciergeFollows() {
		return ""
	}
	pick := s.NewSpaceAgentNow()
	switch pick.Why {
	case core.AgentPickLooking:
		return startWhyLooking
	case core.AgentPickNone:
		return startWhyPick
	}
	name := s.AgentWordName(pick.Word)
	if f, known := s.FoundAgentOf(pick.Word); known && !f.Installed() {
		return name + " isn't on this Mac: pick another above, or install it."
	}
	if _, ok := s.ConciergeRuns(); !ok {
		return name + " can't run the Concierge: pick Claude Code or Codex above."
	}
	if u.pickSignedOut(pick.Word) {
		return "Sign in to " + name + " first: Sign In… on its card."
	}
	return ""
}

func (u *UI) noAgentProgram() bool {
	if u.agentSrc == nil {
		return false
	}
	found, known := u.agentSrc.InstalledAgents()
	if !known {
		return false
	}
	for _, f := range found {
		if (f.Word == core.AgentClaude.Name() || f.Word == core.AgentCodex.Name()) && f.Installed() {
			return false
		}
	}
	return true
}

type conciergeProgramChecker interface{ CheckConciergeProgram(again bool) }

func (u *UI) checkAgents(again bool) {
	if u.agentSrc != nil && again {
		u.agentSrc.RefreshInstalledAgents()
	}
	if c, ok := u.ConciergeSrc.(conciergeProgramChecker); ok {
		c.CheckConciergeProgram(again)
	}
}

func (u *UI) setUpWithConcierge(from setUpFrom) {
	if !u.setUpReady(from) || u.state.Concierge.SettingUp() {
		return
	}
	u.sink.Push(core.ConciergeType{Text: core.SetUpMessage, Submit: true, SetUp: true})
}

func (u *UI) setUpReady(from setUpFrom) bool {
	if why := u.conciergeSetUpWhy(); why != "" {
		u.notifyRefused(why)
		return false
	}
	if !u.ConciergeOpen() {
		if from == fromStartScreen {
			u.CountUse(func(c *reportpb.Usage) { c.Concierge.OpenedFrom.StartScreen++ })
		} else {
			u.CountUse(func(c *reportpb.Usage) { c.Concierge.OpenedFrom.SetUpWithConcierge++ })
		}
	}
	if pick := u.state.NewSpaceAgentNow(); pick.Why == core.AgentPickLone && u.state.Settings.Concierge.ConciergeFollows() {
		u.sink.Push(core.SetNewSpaceAgent{Word: pick.Word})
	}
	u.ShowConcierge()
	return true
}

type setUpFrom int

const (
	fromElsewhere setUpFrom = iota
	fromStartScreen
)

func (u *UI) SetUpWithConcierge() { u.setUpWithConcierge(fromElsewhere) }

func (u *UI) SetUpSpaceWithConcierge(space string) {
	if u.setUpReady(fromElsewhere) {
		u.sink.Push(core.ConciergeType{Text: core.SetUpSpaceMessage(space), Submit: true})
	}
}

func (u *UI) SetUpNewSpaceWithConcierge(words string) {
	if u.setUpReady(fromElsewhere) {
		u.sink.Push(core.ConciergeType{Text: words})
	}
}

func (u *UI) SetUpWhy() string { return u.conciergeSetUpWhy() }

func (u *UI) notifyRefused(why string) {
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: why}})
}

func (u *UI) conciergeRunsLine() string {
	program := u.state.ConciergeProduct()
	if program == "" {
		return ""
	}
	version := ""
	if st, ok := u.state.ConciergeRuns(); ok {
		if f, _ := u.state.FoundAgentOf(core.ConciergeProgram(st)); f.Version != "" {
			version = versionNumber(f.Version)
		}
	}
	if u.ConciergeSrc != nil && version == "" {
		if st := u.ConciergeSrc.Concierge(); st.Checked && !st.Missing {
			version = versionNumber(st.Version)
		}
	}
	line := "Runs on " + program + version + ", the agent you use"
	if !u.state.Settings.Concierge.ConciergeFollows() {
		line = "Runs on " + program + version + ", set in Settings › Concierge"
	}
	if account := u.conciergeAccountName(); account != "" {
		line += ", with " + account
	}
	return line + "."
}

func (u *UI) pickSignedOut(word string) bool {
	acc, ok := u.state.DefaultAccount(u.state.AgentWordKind(word))
	return ok && u.SignInProblem(acc.ID) != ""
}

func (u *UI) conciergeAccountName() string {
	st, _ := u.state.ConciergeRuns()
	for _, id := range []core.ID{st.Account, u.state.Concierge.AccountRan} {
		if id == "" {
			continue
		}
		if acc, ok := u.state.Account(id); ok && acc.Agent.Name() == st.AgentKind().Name() {
			return acc.Name
		}
		return ""
	}
	if acc, ok := u.state.DefaultAccount(st.AgentKind()); ok {
		return acc.Name
	}
	return ""
}

func versionNumber(v string) string {
	for _, w := range strings.Fields(v) {
		if w[0] >= '0' && w[0] <= '9' {
			return " " + w
		}
	}
	return ""
}

func (u *UI) layoutStartScreen(gtx layout.Context) layout.Dimensions {
	v := &u.start
	if v.shownAt.IsZero() || v.lastFrame+1 != u.frameN {
		v.shownAt = gtx.Now
	}
	v.lastFrame = u.frameN
	if !v.checked {
		v.checked = true
		u.checkAgents(false)
	}
	u.startInput(gtx)
	kit.Fill(gtx, theme.Bg)
	two := gtx.Constraints.Max.X >= gtx.Dp(startTwoColumns)
	v.list.Axis = layout.Vertical
	return u.Area("start-screen", func(gtx layout.Context) layout.Dimensions {
		paneH := gtx.Constraints.Max.Y
		return u.MaterialList(gtx, &v.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			body := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(startBodyWidth))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.startBody(gtx, two)
			}
			m := op.Record(gtx.Ops)
			inner := gtx
			inner.Constraints.Max.X -= gtx.Dp(32)
			dims := body(inner)
			call := m.Stop()
			h := max(dims.Size.Y+gtx.Dp(48), paneH)
			at := image.Pt((gtx.Constraints.Max.X-dims.Size.X)/2, (h-dims.Size.Y)/2)
			t := op.Offset(at).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		})
	})(gtx)
}

func (u *UI) startInput(gtx layout.Context) {
	v := &u.start
	if v.setUp.Clicked(gtx) {
		u.setUpWithConcierge(fromStartScreen)
	}
	if v.checkAgain.Clicked(gtx) {
		u.checkAgents(true)
		for _, c := range u.startCards() {
			if acc, ok := u.state.DefaultAccount(u.state.AgentWordKind(c.word)); ok {
				u.SignInProblem(acc.ID)
			}
		}
	}
	if v.newSpace.Clicked(gtx) {
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.OpenedFrom.StartScreen++ })
		u.OpenNewSpaceSheet()
	}
	if v.startWork.Clicked(gtx) {
		u.openStartAsk()
	}
	if v.signIn.Clicked(gtx) {
		u.StartLogin()
	}
	if v.settings.Clicked(gtx) {
		u.OpenSettings()
	}
	if v.watch.Clicked(gtx) && u.demoOffered() {
		u.watchDemo()
	}
	for u.Modal() == "" {
		ev, ok := gtx.Event(key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || e.Modifiers != 0 {
			continue
		}
		if u.Modal() != "" || gtx.Now.Sub(v.shownAt) < startReturnGuard || u.conciergeSetUpWhy() != "" {
			continue
		}
		u.setUpWithConcierge(fromStartScreen)
	}
}

func (u *UI) startBody(gtx layout.Context, two bool) layout.Dimensions {
	ways := func(gtx layout.Context) layout.Dimensions {
		if two {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 32, Top: 28, Bottom: 28}.Layout(gtx, u.startConciergeHalf)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 32, Top: 28, Bottom: 28}.Layout(gtx, u.startHandHalf)
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 28, Bottom: 28}.Layout(gtx, u.startConciergeHalf)
			}),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 28, Bottom: 28}.Layout(gtx, u.startHandHalf)
			}),
		)
	}
	kids := []layout.FlexChild{
		layout.Rigid(u.startScreenHead),
		kit.Vspace(28),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(20),
		layout.Rigid(u.startAgents),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !two {
				return ways(gtx)
			}
			m := op.Record(gtx.Ops)
			dims := ways(gtx)
			call := m.Stop()
			call.Add(gtx.Ops)
			x := dims.Size.X / 2
			kit.FillRectAt(gtx, image.Rect(x, 0, x+1, dims.Size.Y), theme.Border)
			return dims
		}),
	}
	if u.demoOffered() {
		kids = append(kids, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 16}.Layout(gtx, u.startFoot)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startScreenHead(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Area("start:icon", func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(48)
			if sz := u.icon.Size(); sz.X > 0 {
				sc := float32(side) / float32(sz.X)
				t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
				u.icon.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				t.Pop()
				iconDetails(gtx, float32(side), [6]float32{1, 1, 1, 1, 1, 1})
			}
			return layout.Dimensions{Size: image.Pt(side, side)}
		})),
		kit.Hspace(16),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("start:title", u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, startTitle).Layout)),
				kit.Vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Dim(startSub)
					l.MaxLines, l.LineHeightScale = 3, startLineHeight
					return u.Area("start:sub", l.Layout)(gtx)
				}),
			)
		}),
	)
}

func (u *UI) startConciergeHalf(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	v := &u.start
	why := u.conciergeSetUpWhy()
	label, line, id := startSetUpLabel, startSetUpLine, "btn:set-up-concierge"
	if u.state.Concierge.SettingUp() {
		label, line, id = startGoOnLabel, startGoOnLine, "btn:go-on-concierge"
	}
	para := func(id, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Dim(text)
			l.MaxLines, l.LineHeightScale = 0, startLineHeight
			return u.Area(id, l.Layout)(gtx)
		})
	}
	fact := func(id, lead, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(startLeadWidth)
						return u.Label(theme.FontUIBold, theme.TextSize, theme.Text, lead).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Dim(text)
						l.MaxLines, l.LineHeightScale = 0, startLineHeight
						return l.Layout(gtx)
					}),
				)
			}))
		})
	}
	kids := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Ask the Concierge").Layout),
		kit.Vspace(14),
		para("start:concierge-what", startConcierge),
		kit.Vspace(14),
		fact("start:can", "Can", startCan),
		fact("start:asks-first", "Asks first", startAsksFirst),
		fact("start:cant", "Can't", startCant),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledButton(gtx, id, label, why)
			}
			return u.Button(gtx, &v.setUp, id, label, true)
		}),
		kit.Vspace(6),
	}
	if why != "" {
		kids = append(kids, layout.Rigid(u.Area("start:why", u.NoteColour(why, uiview.SbAmber()))))
	} else {
		kids = append(kids, layout.Rigid(u.Area("start:press-line", u.NoteColour(line, theme.TextDim))))
	}
	if runs := u.conciergeRunsLine(); runs != "" && why == "" {
		kids = append(kids, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, runs)
			l.MaxLines = 2
			return u.Area("start:runs-on", l.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startHandHalf(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	v := &u.start
	clicks := []*widget.Clickable{&v.newSpace, &v.startWork, &v.signIn, &v.settings}
	kids := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, startHandTitle).Layout),
		kit.Vspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Dim(startHandLine)
			l.MaxLines, l.LineHeightScale = 0, startLineHeight
			return u.Area("start:hand-line", l.Layout)(gtx)
		}),
		kit.Vspace(4),
	}
	for i, w := range handWays {
		i, w := i, w
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						hint := ""
						if w.action != "" {
							hint = u.Hint(w.action)
						}
						return u.ChordButton(gtx, clicks[i], w.id, w.label, hint, false)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.line)
						l.MaxLines = 2
						return u.Area(w.id+":line", l.Layout)(gtx)
					}),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startFoot(gtx layout.Context) layout.Dimensions {
	return u.QuietLink(gtx, &u.start.watch, "btn:watch-demo", "Watch the demo")
}
