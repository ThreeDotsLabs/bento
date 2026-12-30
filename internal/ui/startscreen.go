package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type startScreen struct {
	draft                                 *dialogState
	add                                   widget.Clickable
	concierge, watch, settings, startWork widget.Clickable
	installs                              agentInstalls
	list                                  widget.List
	shownAt                               time.Time
	lastFrame                             uint64
	checked                               bool
	takesKeys                             bool
	gaveKeys                              event.Tag
	kept                                  bool
}

func (u *UI) StartScreenArrives(now time.Time) { u.start.shownAt, u.start.takesKeys = now, true }

func (u *UI) SetIcon(plain paint.ImageOp) { u.icon = plain }

const startReturnGuard = 600 * time.Millisecond

const startBodyWidth = settingsview.NewSpaceCardWidth

const (
	startMargin     = 24
	startRestHeight = 300
)

func startTop(gtx layout.Context, paneH int) int {
	whole := gtx.Dp(startRestHeight + startMargin + projectRowsMost*projectRowHeight)
	return max(min(paneH/5, paneH-whole), gtx.Dp(startMargin))
}

const (
	projectTitle        = "Which project?"
	projectConcierge    = "Or describe your setup to the Concierge…"
	firstAgentTitle     = "First, an agent"
	firstAgentLine      = "No agent found on this Mac. bento runs Claude Code, Codex or OpenCode: install one."
	startWhyNone        = "The Concierge isn't available in this window."
	startWhyLooking     = "Looking for agents on this Mac…"
	projectWatchDemo    = "Watch the demo"
	projectStartWork    = "Start Work from a Link…"
	projectSettingsWord = "Settings…"
)

func startSuggestsInstall(k core.AgentKind) bool {
	return k.RunsConcierge() && core.AgentInstallLine(k.Name()) != ""
}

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
		if !slices.ContainsFunc(s.AgentsFound, core.FoundAgent.Installed) {
			return startWhyNoProgram
		}
		return ""
	}
	name := s.AgentWordName(pick.Word)
	if f, known := s.FoundAgentOf(pick.Word); known && !f.Installed() {
		return name + " isn't on this Mac: install it, or pick another agent in Settings › Accounts."
	}
	if _, ok := s.ConciergeRuns(); !ok {
		return name + " can't run the Concierge: pick Claude Code, Codex or OpenCode in Settings › Accounts."
	}
	if u.pickSignedOut(pick.Word) {
		return "Sign in to " + name + " first, in Settings › Accounts."
	}
	return ""
}

func (u *UI) conciergeStuckWhy() string {
	pick := u.state.NewSpaceAgentNow()
	if u.ConciergeSrc == nil || u.noAgentProgram() || !u.state.Settings.Concierge.ConciergeFollows() {
		return u.conciergeSetUpWhy()
	}
	if pick.Why == core.AgentPickLooking || pick.Known() && u.pickSignedOut(pick.Word) {
		return ""
	}
	return u.conciergeSetUpWhy()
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
	if why := u.conciergeStuckWhy(); why != "" {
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

func (u *UI) AskSuggested(id string, ask core.ConciergeType) {
	if u.setUpReady(fromElsewhere) {
		u.AskInNewChat(id, ask)
	}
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

func (u *UI) SetUpWhy() string {
	if u.ConciergeSrc != nil {
		if why := settingsview.ConciergeFailedWords(u.state, u.ConciergeSrc.Concierge()); why != "" {
			return why
		}
	}
	return u.conciergeSetUpWhy()
}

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

func (u *UI) agentSignedIn(word string) bool {
	id, own := core.OwnProviderSignIn(u.state.AgentWordKind(word))
	if !own {
		acc, ok := u.state.DefaultAccount(u.state.AgentWordKind(word))
		if !ok {
			return false
		}
		id = acc.ID
	}
	return u.SignInProblem(id) == "" && u.SignInLooked(id)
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

func (u *UI) startDraft() *dialogState {
	if u.start.draft == nil {
		u.start.draft = u.NewProjectDraft().(*dialogState)
	}
	return u.start.draft
}

func (u *UI) layoutStartScreen(gtx layout.Context) layout.Dimensions {
	v := &u.start
	u.startDraft()
	if v.shownAt.IsZero() || v.lastFrame+1 != u.frameN {
		v.shownAt = gtx.Now
		v.checked = false
		v.draft.project.place = 0
		v.takesKeys = true
		v.kept = false
	}
	v.lastFrame = u.frameN
	v.kept = v.kept || !u.noAgentProgram() && u.projectTouched(v.draft)
	if !v.checked {
		v.checked = true
		u.checkAgents(false)
		u.refreshProjectFolders()
		u.projectCountShown()
	}
	u.startInput(gtx)
	if u.startNoAgent() {
		v.takesKeys = true
		u.firstAgentKeys(gtx)
	} else if v.takesKeys && u.Modal() == "" && u.focusArea == uiview.AreaPane {
		v.takesKeys = false
		gtx.Execute(key.FocusCmd{Tag: &v.draft.path})
	}
	kit.Fill(gtx, theme.Bg)
	gtx = kit.OnPane(gtx)
	v.list.Axis = layout.Vertical
	body := func(gtx layout.Context) layout.Dimensions {
		paneH := gtx.Constraints.Max.Y
		return u.MaterialList(gtx, &v.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			inner := gtx
			inner.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(startBodyWidth))
			inner.Constraints.Min.X = inner.Constraints.Max.X
			m := op.Record(gtx.Ops)
			dims := u.startBody(inner, paneH)
			call := m.Stop()
			top := startTop(gtx, paneH)
			h := max(top+dims.Size.Y+gtx.Dp(startMargin), paneH)
			at := image.Pt((gtx.Constraints.Max.X-dims.Size.X)/2, top)
			t := op.Offset(at).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		})
	}
	return u.Area("start-screen", func(gtx layout.Context) layout.Dimensions {
		return u.projectDropArea(gtx, v.draft, body)
	})(gtx)
}

func (u *UI) startNoAgent() bool { return u.noAgentProgram() && !u.start.kept }

func (u *UI) projectTouched(d *dialogState) bool {
	return d.path.Text() != "" || d.project.from != projectFromNone || u.pathStateOf(&d.path).pick.waiting()
}

func (u *UI) firstAgentKeys(gtx layout.Context) {
	v := &u.start
	tags := u.agentInstallTags(&v.installs)
	var first event.Tag
	if len(tags) > 0 {
		first = tags[0]
	}
	for _, t := range tags {
		if t == event.Tag(&v.installs.check) {
			first = t
		}
	}
	if _, busy := u.state.AgentInstallRunning(); busy {
		first = nil
	}
	if first == v.gaveKeys {
		return
	}
	if first == nil {
		v.gaveKeys = nil
		return
	}
	left := u.FocusedTag(gtx) == event.Tag(&v.draft.path)
	if u.Modal() != "" || u.focusArea != uiview.AreaPane || !left && !u.noControlHasKeys(gtx) {
		return
	}
	v.gaveKeys = first
	gtx.Execute(key.FocusCmd{Tag: first})
}

func (u *UI) noControlHasKeys(gtx layout.Context) bool {
	at := u.FocusedTag(gtx)
	return at == nil || at == event.Tag(&u.rootTag)
}

func (u *UI) startInput(gtx layout.Context) {
	v := &u.start
	for v.gaveKeys != nil && gtx.Now.Sub(v.shownAt) < startReturnGuard {
		if _, ok := gtx.Event(key.Filter{Focus: v.gaveKeys, Name: key.NameReturn}, key.Filter{Focus: v.gaveKeys, Name: key.NameSpace}); !ok {
			break
		}
	}
	u.projectListKeys(gtx, v.draft)
	if v.concierge.Clicked(gtx) {
		u.setUpWithConcierge(fromStartScreen)
	}
	if v.startWork.Clicked(gtx) {
		u.openStartAsk()
	}
	if v.settings.Clicked(gtx) {
		u.OpenSettings()
	}
	if v.watch.Clicked(gtx) && u.demoOffered() {
		u.watchDemo()
	}
	if v.add.Clicked(gtx) {
		u.projectAdd(v.draft)
	}
	u.agentInstallsInput(gtx, &v.installs)
	for u.Modal() == "" && u.noControlHasKeys(gtx) {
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
		u.startReturn()
	}
	for {
		ev, ok := v.draft.path.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && gtx.Now.Sub(v.shownAt) >= startReturnGuard {
			u.startReturn()
		}
	}
}

func (u *UI) startReturn() {
	if u.startNoAgent() {
		if first := u.firstInstallable(); first != "" {
			u.startInstall(first)
		}
		return
	}
	u.projectAdd(u.start.draft)
}

func (u *UI) newSpaceSheet() {
	if u.startShows() && !u.dialog.IsDraft() {
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.OpenedFrom.StartScreen++ })
	}
	u.OpenNewSpaceSheet()
}

const startFootGap = 24

const startContentLeast = 400

func startContent(kids ...layout.FlexChild) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		dims.Size.Y = max(dims.Size.Y, gtx.Dp(startContentLeast))
		return dims
	})
}

func (u *UI) startBody(gtx layout.Context, paneH int) layout.Dimensions {
	if u.startNoAgent() {
		return u.firstAgentBody(gtx)
	}
	d := u.start.draft
	rows := max(3, min(projectRowsMost, (paneH-startTop(gtx, paneH)-gtx.Dp(startRestHeight+startMargin))/max(gtx.Dp(projectRowHeight), 1)))
	u.projectUpdate(gtx, d)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		startContent(
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startScreenHead(gtx, projectTitle) }),
			kit.Vspace(20),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.NewSpaceFolderCard(gtx, d, u.projectCard(d, rows))
			}),
			kit.Vspace(16),
			layout.Rigid(u.startAddRow),
		),
		kit.Vspace(startFootGap),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(14),
		layout.Rigid(u.startFoot),
	)
}

func (u *UI) startAddRow(gtx layout.Context) layout.Dimensions {
	d := u.start.draft
	label := u.projectAddLabel(d)
	create := func(gtx layout.Context) layout.Dimensions {
		if why := u.projectAddWhy(d); why != "" {
			return u.DisabledButton(gtx, "btn:project-add", label, uiview.UpperFirst(why))
		}
		return u.ChordButton(gtx, &u.start.add, "btn:project-add", label, keymap.Spell("↩"), true)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			full := gtx.Constraints.Max.X
			gtx.Constraints.Min.X = 0
			dims := create(gtx)
			u.startAddWhy(gtx, d, dims.Size)
			dims.Size.X = full
			return dims
		}),
		kit.Hspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			const id = "btn:set-up-concierge"
			if why := u.conciergeStuckWhy(); why != "" {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Tipped(gtx, "tooltip:"+id, uiview.UpperFirst(why), func(gtx layout.Context) layout.Dimensions {
							return u.GreyedStop(gtx, id, u.Area(id+":disabled", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, projectConcierge).Layout))
						})
					}),
					layout.Rigid(u.Area(id+":why", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, uiview.UpperFirst(why)).Layout)),
				)
			}
			return u.QuietLink(gtx, &u.start.concierge, id, projectConcierge)
		}),
	)
}

func (u *UI) startAddWhy(gtx layout.Context, d *dialogState, button image.Point) {
	why := u.projectAddBeside(d)
	if why == "" || why == u.projectAddLabel(d) {
		return
	}
	left := button.X + gtx.Dp(10)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-left, 0), gtx.Constraints.Max.Y)}
	l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, uiview.UpperFirst(why))
	l.MaxLines = 2
	m := op.Record(gtx.Ops)
	dims := u.Area("project-add:why", l.Layout)(gtx)
	words := m.Stop()
	defer op.Offset(image.Pt(left, (button.Y-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
	words.Add(gtx.Ops)
}

func (u *UI) startScreenHead(gtx layout.Context, title string) layout.Dimensions {
	head := layout.Flexed(1, u.Area("start:title", u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, title).Layout))
	sz := u.icon.Size()
	if sz.X == 0 {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, head)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Area("start:icon", func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(40)
			sc := float32(side) / float32(sz.X)
			t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
			u.icon.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			t.Pop()
			iconDetails(gtx, float32(side), [6]float32{1, 1, 1, 1, 1, 1})
			return layout.Dimensions{Size: image.Pt(side, side)}
		})),
		kit.Hspace(14),
		head,
	)
}

func (u *UI) firstAgentBody(gtx layout.Context) layout.Dimensions {
	kids := []layout.FlexChild{
		startContent(
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startScreenHead(gtx, firstAgentTitle) }),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Dim(oswords.Say(firstAgentLine))
				l.MaxLines = 0
				return u.Area("start:sub", l.Layout)(gtx)
			}),
			kit.Vspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.agentInstallsList(gtx, &u.start.installs, keymap.Spell("↩"))
			}),
		),
		kit.Vspace(startFootGap),
	}
	kids = append(kids, layout.Rigid(kit.Hline(theme.Border)), kit.Vspace(14), layout.Rigid(u.startFoot))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *UI) startFoot(gtx layout.Context) layout.Dimensions {
	v := &u.start
	var kids []layout.FlexChild
	if u.demoOffered() {
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.QuietLink(gtx, &v.watch, "btn:watch-demo", projectWatchDemo)
		}), kit.Hspace(18))
	}
	kids = append(kids,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.QuietLink(gtx, &v.settings, "btn:settings-start", projectSettingsWord+" "+u.Hint(keymap.Settings))
		}), kit.Hspace(18),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.QuietLink(gtx, &v.startWork, "btn:start-work-empty", projectStartWork)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, kids...)
}
