package ui

import (
	"fmt"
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

const startExamplesIndent = 12

const startBodyWidth = 920

const startLineHeight = 1.45

const startTwoColumns = 828

const (
	startCardGap  = 20
	startCardPadX = 20
	startCardPadY = 18
)

const startLeadWidth = 92

const (
	startTitle          = "Welcome to Bento!"
	startSub            = "Set up your agents and spaces."
	startConcierge      = "Tell it how you work, in your own words. It asks what it still needs to know and sets up Bento to match."
	startYouGet         = "your projects, how agents run, GitHub, notifications and keys set up for the way you work, one repo or ten."
	startYouApprove     = "every change before it happens. You see them in one list, and nothing changes until you press Approve."
	startCant           = "run commands, edit your files or change what it may do. It reads a folder only after you allow it."
	startExamplesLead   = "It handles setups like these:"
	startSetUpLabel     = "Set Up with the Concierge"
	startSetUpLine      = `Opens it and sends "` + core.SetUpMessage + `"`
	startGoOnLabel      = "Continue with the Concierge"
	startGoOnLine       = ""
	startHandTitle      = "Do it yourself"
	startConciergeTitle = "Let the Concierge set it up for you"
	startHandLine       = "Add your project as a space, then take a look at Settings."
	startWhyNone        = "The Concierge isn't available in this window."
)

var startWhyNoProgram = func() string {
	var names []string
	for _, k := range core.BuiltInAgents {
		if startSuggestsInstall(k) {
			names = append(names, k.Display())
		}
	}
	if len(names) > 1 {
		names = append(names[:len(names)-2], names[len(names)-2]+" or "+names[len(names)-1])
	}
	return "Needs " + strings.Join(names, ", ") + " installed on this Mac."
}()

var startExamples = []string{
	"One project, nothing special",
	"Several repos that one agent works across",
	"One AGENTS.md shared by every project",
	"Agents in a Docker sandbox",
	"Projects on a remote machine",
	"Claude Code for some projects, Codex for others",
}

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
		return name + " can't run the Concierge: pick Claude Code, Codex or OpenCode above."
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
		if r, builtIn := core.FactsOf(core.AgentKind(f.Word)); builtIn && r.RunsConcierge && f.Installed() {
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
	u.sink.Push(core.ConciergeType{Text: core.SetUpMessage, Submit: true, SetUp: true, Typed: core.TypedSetUp})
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
		u.sink.Push(core.ConciergeType{Text: core.SetUpSpaceMessage(space), Submit: true, Typed: core.TypedSpaceSetUp})
	}
}

func (u *UI) SetUpNewSpaceWithConcierge(words string) {
	if u.setUpReady(fromElsewhere) {
		u.sink.Push(core.ConciergeType{Text: words, Submit: true, Typed: core.TypedNewSpaceSetUp})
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
	if own, ok := core.OwnProviderSignIn(u.state.AgentWordKind(word)); ok {
		return u.SignInProblem(own) != ""
	}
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
	gtx = kit.OnPane(gtx)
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
		u.startNewSpace()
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
		if u.Modal() != "" || gtx.Now.Sub(v.shownAt) < startReturnGuard {
			continue
		}
		if u.conciergeSetUpWhy() == "" {
			u.setUpWithConcierge(fromStartScreen)
		} else {
			u.startNewSpace()
		}
	}
}

func (u *UI) startNewSpace() {
	u.CountUse(func(c *reportpb.Usage) { c.NewSpace.OpenedFrom.StartScreen++ })
	u.OpenNewSpaceSheet()
}

func (u *UI) startBody(gtx layout.Context, two bool) layout.Dimensions {
	kids := []layout.FlexChild{
		layout.Rigid(u.startScreenHead),
		kit.Vspace(28),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(20),
		layout.Rigid(u.startAgents),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(24),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startWays(gtx, two) }),
		kit.Vspace(24),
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

type startWay struct {
	id               string
	head, main, rest layout.Widget
}

func (u *UI) startWays(gtx layout.Context, two bool) layout.Dimensions {
	ways := []startWay{
		{"start:way:concierge", u.startConciergeHead, u.startConciergeMain, u.startConciergeRest},
		{"start:way:hand", u.startHandHead, u.startHandMain, u.startHandRest},
	}
	width, gap := gtx.Constraints.Max.X, gtx.Dp(startCardGap)
	padX, padY := gtx.Dp(startCardPadX), gtx.Dp(startCardPadY)
	cardW := width
	if two {
		cardW = (width - gap) / 2
	}
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(cardW-2*padX, 0))
	inner.Constraints.Max.Y = 1 << 24
	headH := 0
	if two {
		for _, w := range ways {
			m := op.Record(gtx.Ops)
			headH = max(headH, w.head(inner).Size.Y)
			m.Stop()
		}
	}
	calls := make([]op.CallOp, len(ways))
	heights := make([]int, len(ways))
	for i, w := range ways {
		w := w
		m := op.Record(gtx.Ops)
		heights[i] = layout.Flex{Axis: layout.Vertical}.Layout(inner,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := w.head(gtx)
				d.Size.Y = max(d.Size.Y, headH)
				return d
			}),
			kit.Vspace(14),
			layout.Rigid(w.main),
			kit.Vspace(16),
			layout.Rigid(kit.Hline(theme.Border)),
			kit.Vspace(14),
			layout.Rigid(w.rest),
		).Size.Y + 2*padY
		calls[i] = m.Stop()
	}
	tallest := max(heights[0], heights[1])
	x, y := 0, 0
	for i, w := range ways {
		h := heights[i]
		if two {
			h = tallest
		}
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		size := image.Pt(cardW, h)
		u.Area(w.id, func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, size)
			return layout.Dimensions{Size: size}
		})(gtx)
		in := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
		calls[i].Add(gtx.Ops)
		in.Pop()
		t.Pop()
		if two {
			x += cardW + gap
		} else {
			y += h + gap
		}
	}
	if two {
		return layout.Dimensions{Size: image.Pt(width, tallest)}
	}
	return layout.Dimensions{Size: image.Pt(width, y-gap)}
}

func (u *UI) startPara(id, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Dim(text)
		l.MaxLines, l.LineHeightScale = 0, startLineHeight
		return u.Area(id, l.Layout)(gtx)
	}
}

func (u *UI) startWayHead(gtx layout.Context, title layout.Widget, id, text string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(title),
		kit.Vspace(10),
		layout.Rigid(u.startPara(id, text)),
	)
}

func (u *UI) startConciergeHead(gtx layout.Context) layout.Dimensions {
	title := func(gtx layout.Context) layout.Dimensions {
		words := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, startConciergeTitle)
		words.MaxLines = 2
		m := op.Record(gtx.Ops)
		line := words
		line.MaxLines = 1
		side := line.Layout(gtx).Size.Y
		m.Stop()
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(u.Area("start:concierge-mark", func(gtx layout.Context) layout.Dimensions {
				return kit.ConciergeMark(gtx, side, theme.Text)
			})),
			kit.Hspace(8),
			layout.Flexed(1, u.Area("start:concierge-title", words.Layout)),
		)
	}
	return u.startWayHead(gtx, title, "start:concierge-what", startConcierge)
}

func (u *UI) startHandHead(gtx layout.Context) layout.Dimensions {
	title := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, startHandTitle).Layout
	return u.startWayHead(gtx, title, "start:hand-line", startHandLine)
}

func (u *UI) startConciergeMain(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	why := u.conciergeSetUpWhy()
	label, line, id := startSetUpLabel, startSetUpLine, "btn:set-up-concierge"
	if u.state.Concierge.SettingUp() {
		label, line, id = startGoOnLabel, startGoOnLine, "btn:go-on-concierge"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledButton(gtx, id, label, why)
			}
			return u.Button(gtx, &u.start.setUp, id, label, true)
		}),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.Area("start:why", u.NoteColour(why, uiview.SbAmber()))(gtx)
			}
			return u.Area("start:press-line", u.NoteColour(line, theme.TextDim))(gtx)
		}),
	)
}

func (u *UI) startConciergeRest(gtx layout.Context) layout.Dimensions {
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
		fact("start:you-get", "You get", startYouGet),
		fact("start:you-approve", "You approve", startYouApprove),
		fact("start:cant", "It can't", startCant),
		kit.Vspace(8),
		layout.Rigid(u.startExamples),
	}
	if runs := u.conciergeRunsLine(); runs != "" && u.conciergeRunsOwn() && u.conciergeSetUpWhy() == "" {
		kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, runs)
			l.MaxLines = 2
			return u.Area("start:runs-on", l.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startExamples(gtx layout.Context) layout.Dimensions {
	line := func(i int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Dim(startExamples[i])
			l.MaxLines, l.LineHeightScale = 0, startLineHeight
			return layout.Inset{Bottom: 2}.Layout(gtx, u.Area(fmt.Sprintf("start:example:%d", i), l.Layout))
		})
	}
	column := func(from, to int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			kids := make([]layout.FlexChild, 0, to-from)
			for i := from; i < to; i++ {
				kids = append(kids, line(i))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		}
	}
	widest, gap, indent := 0, gtx.Dp(16), gtx.Dp(startExamplesIndent)
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<24, 1<<24)}
	for _, e := range startExamples {
		m := op.Record(gtx.Ops)
		widest = max(widest, u.Dim(e).Layout(measure).Size.X)
		m.Stop()
	}
	lines := column(0, len(startExamples))
	if indent+2*widest+gap <= gtx.Constraints.Max.X {
		half := (len(startExamples) + 1) / 2
		lines = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, column(0, half)),
				layout.Rigid(func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(gap, 0)} }),
				layout.Flexed(1, column(half, len(startExamples))),
			)
		}
	}
	return u.Area("start:examples", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Dim(startExamplesLead).Layout),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: startExamplesIndent}.Layout(gtx, lines)
			}),
		)
	})(gtx)
}

func (u *UI) conciergeRunsOwn() bool {
	c := u.state.Settings.Concierge
	return !c.ConciergeFollows() || c.Account != ""
}

func (u *UI) startHandMain(gtx layout.Context) layout.Dimensions {
	return u.startHandAction(gtx, 0, false)
}

func (u *UI) startHandRest(gtx layout.Context) layout.Dimensions {
	kids := make([]layout.FlexChild, 0, 2*len(handWays))
	for i := 1; i < len(handWays); i++ {
		i := i
		if i > 1 {
			kids = append(kids, kit.Vspace(10))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startHandAction(gtx, i, true)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startHandAction(gtx layout.Context, i int, beside bool) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	v := &u.start
	clicks := []*widget.Clickable{&v.newSpace, &v.startWork, &v.signIn, &v.settings}
	w := handWays[i]
	button := func(gtx layout.Context) layout.Dimensions {
		hint := ""
		if w.action != "" {
			hint = u.Hint(w.action)
		}
		return u.ChordButton(gtx, clicks[i], w.id, w.label, hint, i == 0 && u.conciergeSetUpWhy() != "")
	}
	line := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.line)
		l.MaxLines = 2
		return u.Area(w.id+":line", l.Layout)(gtx)
	}
	if beside {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(button),
			kit.Hspace(10),
			layout.Flexed(1, line),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(button),
		kit.Vspace(6),
		layout.Rigid(line),
	)
}

func (u *UI) startFoot(gtx layout.Context) layout.Dimensions {
	return u.QuietLink(gtx, &u.start.watch, "btn:watch-demo", "Watch the demo")
}
