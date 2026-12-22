package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type startScreen struct {
	setUp, newSpace, startWork, signIn, settings widget.Clickable
	watch                                        widget.Clickable
	list                                         widget.List
	shownAt                                      time.Time
	lastFrame                                    uint64
	checked                                      bool
	cards                                        map[string]*startAgentCard
	pics                                         *startPictures
}

func (u *UI) StartScreenArrives(now time.Time) { u.start.shownAt = now }

func (u *UI) SetIcon(plain paint.ImageOp) { u.icon = plain }

const startReturnGuard = 600 * time.Millisecond

const startBodyWidth = 920

const startLineHeight = 1.45

const startTwoColumns = 828

const (
	startCardPadX   = 20
	startCardPadY   = 18
	startColumnGap  = 32
	startWordsShare = 46
)

const (
	startTitle          = "Welcome to Bento!"
	startSub            = "Set up your agents and spaces."
	startConcierge      = "Tell it how you work, in your own words. It asks what it still needs to know and sets up Bento to match."
	startWaysTitle      = "Set up"
	startWaysSub        = "Pick one of two ways. The other stays on this screen."
	startOrWord         = "or"
	startYouGet         = "A space for your project and a sandbox worked out from its own files, so its tests and builds work for the first agent."
	startYouApprove     = "Every change before it happens. You see them in one list, and nothing changes until you press Approve."
	startCant           = "Run commands, edit your files or change what it may do. It reads a folder only after you allow it."
	startExamplesLead   = "It handles setups like these:"
	startSetUpLabel     = "Set Up with the Concierge"
	startSetUpLine      = `Opens it and sends "` + core.SetUpMessage + `"`
	startGoOnLabel      = "Continue with the Concierge"
	startGoOnLine       = ""
	startHandTitle      = "Do it manually"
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
	"A monorepo with several apps",
	"Several repos that change together",
	"Agents on a remote environment over ssh",
	"Agents in Docker, in a VM or with no sandbox",
	"A sandbox network limited to listed addresses",
	"Caches and extra folders shared with the sandbox",
	"Tests that need a database, a port or a secret",
}

const (
	startStoryAsk     = "Set up Bento with me."
	startStoryCheck   = "bento - check_mac (MCP)"
	startStoryChecked = "Docker is running · Claude Code 2.1.274"
	startStoryWhere   = "Which projects should I set up? Name one project's folder, or a few."
	startStoryHere    = "shop and api, in ~/src"
	startStoryOnCard  = "~/src is on the card above. I can't read anything until you press Allow there."
	startStoryAllow   = "Press Allow on the card above."
	startStoryWhereDo = "Say which projects to set up."
	startStoryAllowed = "Allowed: read ~/src."
	startStoryFolder  = "bento - check_folder (MCP)"
	startStoryRead    = "~/src: 3 git repositories · shop, api, blog"
	startStoryFound   = "shop's tests need Postgres on port 5432. api needs nothing outside its folder. I can go two ways from here:"
	startStoryA1      = "1. I ask you, one question at a time."
	startStoryA2      = "2. I propose the whole setup now and mark what I assumed."
	startStoryPick    = "Reply 1 or 2."
	startStoryYou     = "2"
	startStoryThen    = "shop and api become spaces. Their agents run in Docker sandboxes and reach the internet and shop's Postgres on your Mac."
	startStoryOK      = `Reply "ok" for the card with every setting, or tell me what to change.`

	startStoryName          = "shop"
	startStoryFolderShown   = "~/src/shop"
	startStoryFolderPath    = "/Users/you/src/shop"
	startStoryAPIName       = "api"
	startStoryAPIShown      = "~/src/api"
	startStoryAPIPath       = "/Users/you/src/api"
	startStoryProjectsShown = "~/src"
	startStoryProjectsPath  = "/Users/you/src"
	startStoryReadWhy       = "to set up your projects"
	startStoryWhy           = "you asked: set up Bento with me"
	startStoryNetworkWhy    = "Bento's usual for Docker: the internet, nothing on your Mac"
	startStoryPostgresWhy   = "assumed: starts shop's Postgres when an agent first needs it"
	startStoryCacheWhy      = "Go modules download once for every agent"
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

func (u *UI) checkAgentsAgain() {
	u.checkAgents(true)
	for _, c := range u.startCards() {
		if acc, ok := u.state.DefaultAccount(u.state.AgentWordKind(c.word)); ok {
			u.SignInProblem(acc.ID)
		}
	}
}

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

func (u *UI) startWays(gtx layout.Context, two bool) layout.Dimensions {
	W := gtx.Constraints.Max.X
	concierge, hand := u.startConciergeStacked, u.startHandStacked
	if two {
		concierge = u.startConciergeWide
		hand = u.startTwoColumnsOf(u.startHandWords, u.startSheetPicture, nil)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startWaysHead),
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startCardBox(gtx, "start:way:hand", W, false, hand)
		}),
		kit.Vspace(16),
		layout.Rigid(u.startOrDivider),
		kit.Vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startCardBox(gtx, "start:way:concierge", W, true, concierge)
		}),
	)
}

func (u *UI) startWaysHead(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area("start:ways-title", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, startWaysTitle).Layout)),
		kit.Vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Dim(startWaysSub)
			l.MaxLines = 0
			return u.Area("start:ways-sub", l.Layout)(gtx)
		}),
	)
}

func (u *UI) startOrDivider(gtx layout.Context) layout.Dimensions {
	W := gtx.Constraints.Max.X
	l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, startOrWord)
	word := gtx
	word.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := u.Area("start:or", l.Layout)(word)
	call := m.Stop()
	air := gtx.Dp(12)
	y := d.Size.Y / 2
	lineW := (W - d.Size.X - 2*air) / 2
	kit.FillRectAt(gtx, image.Rect(0, y, lineW, y+gtx.Dp(1)), theme.Border)
	kit.FillRectAt(gtx, image.Rect(W-lineW, y, W, y+gtx.Dp(1)), theme.Border)
	t := op.Offset(image.Pt(lineW+air, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(W, d.Size.Y)}
}

func (u *UI) startCardBox(gtx layout.Context, id string, w int, main bool, content layout.Widget) layout.Dimensions {
	padX, padY := gtx.Dp(startCardPadX), gtx.Dp(startCardPadY)
	inner := gtx
	inner.Constraints = layout.Constraints{Min: image.Pt(w-2*padX, 0), Max: image.Pt(w-2*padX, 1<<24)}
	m := op.Record(gtx.Ops)
	d := content(inner)
	call := m.Stop()
	size := image.Pt(w, d.Size.Y+2*padY)
	u.Area(id, func(gtx layout.Context) layout.Dimensions {
		if main {
			r := min(gtx.Dp(theme.RadiusGroup), size.Y/2)
			kit.FillRoundRect(gtx, size, theme.Mix(kit.GroupFill(), theme.Accent, 0.035), r)
			border := theme.Accent
			border.A = uint8(int(border.A) * 38 / 100)
			u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, float32(gtx.Dp(1)), border)
		} else {
			kit.GroupFace(gtx, size)
		}
		return layout.Dimensions{Size: size}
	})(gtx)
	t := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: size}
}

func (u *UI) startTwoColumnsOf(words, picture layout.Widget, foot func(gtx layout.Context, split int) layout.Dimensions) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		gap := gtx.Dp(startColumnGap)
		leftW := W * startWordsShare / 100
		kids := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(fixedWidth(leftW, words)),
					layout.Rigid(func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(gap, 0)} }),
					layout.Rigid(fixedWidth(W-leftW-gap, picture)),
				)
			}),
		}
		if foot != nil {
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return foot(gtx, leftW+gap) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}
}

func fixedWidth(px int, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
		d := w(gtx)
		d.Size.X = px
		return d
	}
}

func measureHeight(gtx layout.Context, w layout.Widget) int {
	m := op.Record(gtx.Ops)
	h := w(gtx).Size.Y
	m.Stop()
	return h
}

func measureWidth(gtx layout.Context, w layout.Widget) int {
	m := op.Record(gtx.Ops)
	x := w(gtx).Size.X
	m.Stop()
	return x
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

func (u *UI) startConciergeWide(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startConciergeHead),
		kit.Vspace(20),
		layout.Rigid(u.startAgents),
		kit.Vspace(20),
		layout.Rigid(u.startTwoColumnsOf(u.startConciergeWords, u.startConciergePicture, u.startConciergeFoot)),
	)
}

func (u *UI) startConciergeWords(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startConciergeMain),
		kit.Vspace(20),
		layout.Rigid(u.startFacts),
	)
}

func (u *UI) startConciergeFoot(gtx layout.Context, split int) layout.Dimensions {
	kids := []layout.FlexChild{
		kit.Vspace(20),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startExamples(gtx, split) }),
	}
	kids = append(kids, u.startRunsOn()...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startConciergeStacked(gtx layout.Context) layout.Dimensions {
	kids := []layout.FlexChild{
		layout.Rigid(u.startConciergeTop),
		kit.Vspace(20),
		layout.Rigid(u.startConciergePicture),
		kit.Vspace(20),
		layout.Rigid(u.startFacts),
		kit.Vspace(20),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startExamples(gtx, 0) }),
	}
	kids = append(kids, u.startRunsOn()...)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startConciergeTop(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startConciergeHead),
		kit.Vspace(20),
		layout.Rigid(u.startAgents),
		kit.Vspace(20),
		layout.Rigid(u.startConciergeMain),
	)
}

func (u *UI) startFacts(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startWayFact("start:you-get", u.icons.Tick, "You get", startYouGet)),
		kit.Vspace(12),
		layout.Rigid(u.startWayFact("start:you-approve", u.icons.Eye, "You approve", startYouApprove)),
		kit.Vspace(12),
		layout.Rigid(u.startWayFact("start:cant", u.icons.Lock, "It can't", startCant)),
	)
}

func (u *UI) startWayFact(id string, ic *widget.Icon, lead, text string) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		const markDp, gapDp = 16, 10
		col := gtx.Dp(markDp + gapDp)
		leadL := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, lead)
		startMarkAt(gtx, ic, markDp, measureHeight(gtx, leadL.Layout), theme.Accent)
		in := gtx
		in.Constraints.Min.X = 0
		in.Constraints.Max.X -= col
		t := op.Offset(image.Pt(col, 0)).Push(gtx.Ops)
		d := layout.Flex{Axis: layout.Vertical}.Layout(in,
			layout.Rigid(leadL.Layout),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Dim(text)
				l.MaxLines, l.LineHeightScale = 0, startLineHeight
				return l.Layout(gtx)
			}),
		)
		t.Pop()
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
	})
}

func startMarkAt(gtx layout.Context, ic *widget.Icon, side unit.Dp, lineH int, c color.NRGBA) {
	s := gtx.Dp(side)
	t := op.Offset(image.Pt(0, (lineH-s)/2)).Push(gtx.Ops)
	kit.SmallIconColour(gtx, ic, side, c)
	t.Pop()
}

func (u *UI) startExamples(gtx layout.Context, split int) layout.Dimensions {
	markPx, markGap, colGap, rowGap := gtx.Dp(12), gtx.Dp(8), gtx.Dp(24), gtx.Dp(8)
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<24, 1<<24)}
	widest, lineH := 0, 0
	for _, e := range startExamples {
		m := op.Record(gtx.Ops)
		d := u.Dim(e).Layout(measure)
		m.Stop()
		widest, lineH = max(widest, d.Size.X), max(lineH, d.Size.Y)
	}
	W := gtx.Constraints.Max.X
	cw := markPx + markGap + widest
	cols, colW, x2 := 1, W, 0
	if 2*cw+colGap <= W {
		cols = 2
		colW = (W - colGap) / 2
		x2 = colW + colGap
		if split >= cw && W-split >= cw {
			colW, x2 = min(split, W-split), split
		}
	}
	rows := (len(startExamples) + cols - 1) / cols
	line := func(gtx layout.Context, i int, w int) layout.Dimensions {
		startMarkAt(gtx, u.icons.Tick, 12, lineH, theme.TextDim)
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(max(w-markPx-markGap, 0), 1<<24)}
		t := op.Offset(image.Pt(markPx+markGap, 0)).Push(gtx.Ops)
		l := u.Dim(startExamples[i])
		l.MaxLines = 0
		d := u.Area(fmt.Sprintf("start:example:%d", i), l.Layout)(lg)
		t.Pop()
		return layout.Dimensions{Size: image.Pt(w, d.Size.Y)}
	}
	grid := func(gtx layout.Context) layout.Dimensions {
		y, h := 0, 0
		for i := range startExamples {
			x := 0
			if i >= rows {
				x = x2
			}
			if i == rows {
				y = 0
			}
			t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			d := line(gtx, i, colW)
			t.Pop()
			y += d.Size.Y + rowGap
			h = max(h, y-rowGap)
		}
		return layout.Dimensions{Size: image.Pt(W, h)}
	}
	return u.Area("start:examples", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, startExamplesLead).Layout),
			kit.Vspace(10),
			layout.Rigid(grid),
		)
	})(gtx)
}

func (u *UI) startRunsOn() []layout.FlexChild {
	runs := u.conciergeRunsLine()
	if runs == "" || !u.conciergeRunsOwn() || u.conciergeSetUpWhy() != "" {
		return nil
	}
	return []layout.FlexChild{kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, runs)
		l.MaxLines = 2
		return u.Area("start:runs-on", l.Layout)(gtx)
	})}
}

func (u *UI) conciergeRunsOwn() bool {
	c := u.state.Settings.Concierge
	return !c.ConciergeFollows() || c.Account != ""
}

func (u *UI) startHandWords(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startHandHead),
		kit.Vspace(20),
		layout.Rigid(u.startHandActions),
	)
}

func (u *UI) startHandStacked(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.startHandWords),
		kit.Vspace(20),
		layout.Rigid(u.startSheetPicture),
	)
}

func (u *UI) startHandActions(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	W := gtx.Constraints.Max.X
	v := &u.start
	clicks := []*widget.Clickable{&v.newSpace, &v.startWork, &v.signIn, &v.settings}
	button := func(i int, measured bool) layout.Widget {
		w := handWays[i]
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			hint := ""
			if w.action != "" {
				hint = u.Hint(w.action)
			}
			primary := !measured && i == 0 && u.conciergeSetUpWhy() != ""
			return u.ChordButton(gtx, clicks[i], w.id, w.label, hint, primary)
		}
	}
	line := func(i int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, handWays[i].line)
			l.MaxLines = 0
			return u.Area(handWays[i].id+":line", l.Layout)(gtx)
		}
	}
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(W, 1<<24)}
	bw := 0
	for i := range handWays {
		bw = max(bw, measureWidth(measure, button(i, true)))
	}
	col := gtx.Dp(12)
	lineW := W - bw - col
	oneLine := measureHeight(measure, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "A").Layout)
	y := 0
	for i := range handWays {
		if i > 0 {
			y += gtx.Dp(12)
		}
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(max(lineW, 0), 1<<24)}
		lh := measureHeight(lg, line(i))
		t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		bd := button(i, false)(gtx)
		t.Pop()
		if lineW > gtx.Dp(120) && lh <= 2*oneLine+1 {
			t := op.Offset(image.Pt(bw+col, y+(bd.Size.Y-lh)/2)).Push(gtx.Ops)
			line(i)(lg)
			t.Pop()
			y += max(bd.Size.Y, lh)
			continue
		}
		ug := gtx
		ug.Constraints = layout.Constraints{Max: image.Pt(W, 1<<24)}
		t = op.Offset(image.Pt(0, y+bd.Size.Y+gtx.Dp(6))).Push(gtx.Ops)
		ld := line(i)(ug)
		t.Pop()
		y += bd.Size.Y + gtx.Dp(6) + ld.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(W, y)}
}

func (u *UI) startFoot(gtx layout.Context) layout.Dimensions {
	return u.QuietLink(gtx, &u.start.watch, "btn:watch-demo", "Watch the demo")
}
