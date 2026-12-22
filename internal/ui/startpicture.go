package ui

import (
	"encoding/json"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	startPicConciergeH = 472
	startPicPaneW      = 522
	startPicSheetW     = 640
	startPicSheetH     = 288
	startPicRadius     = 8
)

const startStoryCount = 5

var startStoryFrames = [startStoryCount]struct {
	hold   time.Duration
	blocks []time.Duration
}{
	{2500 * time.Millisecond, []time.Duration{0, 400 * time.Millisecond, 800 * time.Millisecond, 1900 * time.Millisecond}},
	{1500 * time.Millisecond, []time.Duration{0}},
	{2500 * time.Millisecond, []time.Duration{0, 400 * time.Millisecond, 800 * time.Millisecond, 1200 * time.Millisecond, 1600 * time.Millisecond}},
	{2000 * time.Millisecond, []time.Duration{0, 500 * time.Millisecond, 1000 * time.Millisecond}},
	{3500 * time.Millisecond, []time.Duration{0}},
}

var startStoryRound = func() time.Duration {
	var d time.Duration
	for _, f := range startStoryFrames {
		d += f.hold
	}
	return d
}()

func storyAt(from, now time.Time) (frame, shown int, next time.Time) {
	elapsed := max(now.Sub(from), 0)
	base := from.Add(elapsed / startStoryRound * startStoryRound)
	pos := elapsed % startStoryRound
	for i, f := range startStoryFrames {
		if pos >= f.hold {
			pos -= f.hold
			base = base.Add(f.hold)
			continue
		}
		next = base.Add(f.hold)
		for _, at := range f.blocks {
			if at > pos {
				next = base.Add(at)
				break
			}
			shown++
		}
		return i + 1, shown, next
	}
	return len(startStoryFrames), len(startStoryFrames[len(startStoryFrames)-1].blocks), base
}

type startPictures struct {
	story [startStoryCount]*startPic
	chats [startStoryCount]*startStillTerm
	drawn int
	sheet *startPic
	from  time.Time
	held  int
	dots  [startStoryCount]widget.Clickable
}

type startPic struct {
	view *UI
	sink *uiview.Sink
}

func (p *startPictures) close() {
	for _, chat := range p.chats {
		if chat != nil {
			_ = chat.Close()
		}
	}
}

func (u *UI) dropStartPictures() {
	v := &u.start
	if v.pics != nil && v.lastFrame+1 < u.frameN {
		v.pics.close()
		v.pics = nil
	}
}

func (u *UI) startPictures() *startPictures {
	if u.start.pics == nil {
		u.start.pics = &startPictures{}
	}
	return u.start.pics
}

func (u *UI) storyPlays() bool {
	return !u.reduceMotion && u.Modal() == "" && !u.SettingsOpen() && !u.WindowOut()
}

func (u *UI) storyFrame(gtx layout.Context) (frame, shown int) {
	p := u.startPictures()
	u.storyDots(gtx)
	if p.held > 0 {
		return p.held, len(startStoryFrames[p.held-1].blocks)
	}
	if u.reduceMotion {
		p.from = time.Time{}
		return startStoryCount, len(startStoryFrames[startStoryCount-1].blocks)
	}
	if !u.storyPlays() {
		p.from = time.Time{}
		return 1, 1
	}
	if p.from.IsZero() {
		p.from = gtx.Now
	}
	frame, shown, next := storyAt(p.from, gtx.Now)
	gtx.Execute(op.InvalidateCmd{At: next})
	return frame, shown
}

func (u *UI) storyDots(gtx layout.Context) {
	p := u.startPictures()
	for i := range p.dots {
		for p.dots[i].Clicked(gtx) {
			if p.held != i+1 {
				p.held = i + 1
				continue
			}
			if u.reduceMotion {
				continue
			}
			p.held, p.from = 0, gtx.Now
			for _, f := range startStoryFrames[:i+1] {
				p.from = p.from.Add(-f.hold)
			}
		}
	}
}

type startPicConcierge struct{}

func (startPicConcierge) Concierge() concierge.Status {
	return concierge.Status{State: concierge.Running, Version: "2.1.274", Checked: true}
}
func (startPicConcierge) ConciergeLine(core.ConciergeSettings) string { return "claude" }

type startPicSandbox struct{ settingsview.SandboxSource }

func (startPicSandbox) SandboxDetection() (detect.Detection, bool) {
	return detect.Detection{Engines: []detect.Engine{{Name: "Docker", Endpoint: "unix:///var/run/docker.sock", Running: true}}}, true
}
func (startPicSandbox) RefreshSandboxDetection() {}

var startPicAgents = []core.FoundAgent{{Word: "claude", Name: "Claude Code", Path: "/opt/homebrew/bin/claude", BuiltIn: true, Version: "2.1.274 (Claude Code)"}}

func (u *UI) newStartPic(st *core.State, shells uiview.ShellLookup) *startPic {
	st.AgentsFound, st.AgentsFoundKnown = startPicAgents, true
	sink := &uiview.Sink{}
	view := New(u.Th, st, sink, shells)
	view.SetConciergeSource(startPicConcierge{})
	view.SetPresentation(uiview.Presentation{Hints: true, Account: true, Focus: true})
	return &startPic{view: view, sink: sink}
}

func (u *UI) storyPic(frame int, now time.Time) *startPic {
	p := u.startPictures()
	if pic := p.story[frame-1]; pic != nil {
		return pic
	}
	chat := newStartStillTerm()
	p.chats[frame-1] = chat
	st := core.NewState()
	st.Concierge.SessionID, st.Concierge.SetUpSession, st.Concierge.Prompted = "s1", "s1", true
	at := now.Add(-time.Hour)
	stage := func(items ...core.ApprovalItem) {
		_, _ = core.Apply(st, core.StageApproval{Caller: core.CallerConcierge, CallerName: "Concierge", Items: items, At: at})
		_, _ = core.Apply(st, core.AwaitApproval{Caller: core.CallerConcierge, At: at})
	}
	switch frame {
	case 2:
		row := core.FolderReadRow(startStoryProjectsShown, startStoryProjectsPath, startStoryReadWhy)
		row.Detail = core.FolderReadSub
		stage(row)
	case startStoryCount:
		stage(startStorySpaces()...)
	}
	pic := u.newStartPic(st, func(id core.ID) uiview.Terminal {
		if id == core.CallerConcierge && chat != nil {
			return chat
		}
		return nil
	})
	pic.view.SettingsView.Concierge.CardWhole = true
	p.story[frame-1] = pic
	return pic
}

func startStorySpaces() []core.ApprovalItem {
	return []core.ApprovalItem{
		startStorySpace(startStoryName, startStoryFolderShown, startStoryFolderPath,
			[3]string{"sandbox.services.db", "docker compose up -d db", startStoryPostgresWhy},
			[3]string{"sandbox.caches.go", "shared", startStoryCacheWhy}),
		startStorySpace(startStoryAPIName, startStoryAPIShown, startStoryAPIPath,
			[3]string{"sandbox.network", "no-local", startStoryNetworkWhy}),
	}
}

func startStorySpace(name, shown, path string, settings ...[3]string) core.ApprovalItem {
	sb := sandbox.Balanced(core.SandboxDocker)
	sb.Type, sb.Network = core.SandboxDocker, core.NetNoLocal
	facts, _ := json.Marshal(core.NewSpaceFacts{Folder: path, Root: path, Git: true, Branch: "main", Sandbox: sb, Command: "claude"})
	var changes []core.SettingChange
	for _, s := range settings {
		ch := spacesettings.NewSpaceChange(s[0], s[1])
		ch.SpaceID, ch.SpaceName, ch.Why = core.DraftSpaceID, name, s[2]
		changes = append(changes, ch)
	}
	list, _ := json.Marshal(changes)
	p := map[string]string{
		core.UseParamPick: "folder:" + shown, core.UseParamPath: shown, core.UseParamName: name,
		core.UseParamRuns: "docker", core.UseParamNewSpace: string(facts), core.UseParamWhy: startStoryWhy, core.UseParamSettings: string(list),
	}
	return core.ApprovalItem{Kind: core.KindUseSpace, Ref: "space:" + shown, Title: "Add " + shown, Params: p}
}

func (u *UI) sheetPic() *startPic {
	p := u.startPictures()
	if p.sheet != nil {
		return p.sheet
	}
	pic := u.newStartPic(core.NewState(), nil)
	pic.view.SetSandbox(startPicSandbox{})
	pic.view.OpenNewSpaceSheet()
	d := pic.view.dialog
	d.PathField().SetText(startStoryFolderShown)
	d.NameField().SetText(startStoryName)
	d.Sandbox().Sb, _ = sandbox.SwitchPreset(d.Sandbox().Sb, core.SandboxDocker)
	p.sheet = pic
	return pic
}

func (p *startPic) frame(gtx layout.Context) {
	v := p.view
	v.frameN++
	v.now = gtx.Now
	v.Strokes.NewFrame()
	v.TermWatch.NewFrame()
	v.md.Sweep()
	v.fieldsPrev, v.fields = v.fields, v.fieldsPrev
	clear(v.fields)
	v.filterKeysPrev, v.filterKeys = v.filterKeys, nil
	v.PressedIDs = v.PressedIDs[:0]
	v.dangerIDs = v.dangerIDs[:0]
	v.PrimaryIDs = v.PrimaryIDs[:0]
	v.Tinted = v.Tinted[:0]
	v.pressTaken = v.pressTaken[:0]
	v.openMenus = v.openMenus[:0]
	v.Kit.NextTabFrame()
	p.sink.Cmds = p.sink.Cmds[:0]
}

type startStillTerm struct {
	*term.Session
	emu                term.Emulator
	cols, rows         int
	frame, shown       int
	drawnCols, drawnAt int
	drawnFrame         int
}

func newStartStillTerm() *startStillTerm {
	emu, err := term.NewEmulator(60, 12)
	if err != nil {
		return nil
	}
	return &startStillTerm{Session: term.NewStill(emu, 60, 12, nil), emu: emu, cols: 60, rows: 12}
}

func (t *startStillTerm) Resize(cols, rows int) error {
	if cols == t.cols && rows == t.rows {
		return nil
	}
	t.cols, t.rows = cols, rows
	err := t.Session.Resize(cols, rows)
	t.redraw(true)
	return err
}

func (t *startStillTerm) show(frame, shown int) {
	if t == nil || frame == t.frame && shown == t.shown {
		return
	}
	t.frame, t.shown = frame, shown
	t.redraw(false)
}

func (t *startStillTerm) redraw(force bool) {
	if t.frame == 0 {
		return
	}
	if !force && t.drawnCols == t.cols && t.drawnFrame == t.frame && t.drawnAt == t.shown {
		return
	}
	t.drawnCols, t.drawnFrame, t.drawnAt = t.cols, t.frame, t.shown
	lines := startChatLines(t.cols, t.frame, t.shown)
	if len(lines) > t.rows {
		lines = lines[len(lines)-t.rows:]
	}
	_, _ = t.emu.Write([]byte("\x1b[?25l\x1b[H\x1b[2J\x1b[3J" + strings.Join(lines, "\r\n")))
}

func startChatLines(cols, frame, shown int) []string {
	var out []string
	wrap := func(first, rest, s string) {
		w := max(cols-2, 10)
		cur, lead := "", first
		for _, word := range strings.Fields(oswords.Say(s)) {
			if cur != "" && len(cur)+1+len(word) > w {
				out = append(out, lead+cur)
				lead, cur = rest, word
				continue
			}
			if cur == "" {
				cur = word
			} else {
				cur += " " + word
			}
		}
		out = append(out, lead+cur)
	}
	you := func(s string) func() { return func() { wrap("> ", "  ", s); out = append(out, "") } }
	tool := func(name, result string) func() {
		return func() {
			out = append(out, "\x1b[32m●\x1b[0m "+name, "  \x1b[2m⎿  "+oswords.Say(result)+"\x1b[0m", "")
		}
	}
	say := func(first, last bool, paras ...string) func() {
		return func() {
			for i, p := range paras {
				lead := "  "
				if first && i == 0 {
					lead = "● "
				}
				wrap(lead, "  ", p)
			}
			if last {
				out = append(out, "")
			}
		}
	}
	do := func(s string) func() {
		return func() {
			from := len(out)
			wrap("  ", "  ", s)
			for i := from; i < len(out); i++ {
				out[i] = "  \x1b[1m" + strings.TrimPrefix(out[i], "  ") + "\x1b[0m"
			}
			out = append(out, "")
		}
	}
	frames := [][]func(){
		{you(startStoryAsk), tool(startStoryCheck, startStoryChecked), both(say(true, true, startStoryWhere), do(startStoryWhereDo)), you(startStoryHere)},
		{both(say(true, true, startStoryOnCard), do(startStoryAllow))},
		{you(startStoryAllowed), tool(startStoryFolder, startStoryRead), say(true, false, startStoryFound), say(false, true, startStoryA1, startStoryA2), do(startStoryPick)},
		{you(startStoryYou), say(true, true, startStoryThen), do(startStoryOK)},
		{},
	}
	for i, blocks := range frames[:frame] {
		for j, b := range blocks {
			if i == frame-1 && j >= shown {
				break
			}
			b()
		}
	}
	rule := "\x1b[2m" + strings.Repeat("─", cols) + "\x1b[0m"
	return append(out, rule, "> ", rule)
}

func both(a, b func()) func() { return func() { a(); b() } }

func (u *UI) startPicFrame(gtx layout.Context, id string, size image.Point, face color.NRGBA, content layout.Widget) layout.Dimensions {
	r := gtx.Dp(startPicRadius)
	cl := clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops)
	kit.FillRoundRect(gtx, size, face, r)
	in := gtx.Disabled()
	in.Constraints = layout.Exact(size)
	content(in)
	cl.Pop()
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, float32(gtx.Dp(1)), theme.Border)
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		pointer.CursorDefault.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	})(gtx)
}

func startScaled(gtx layout.Context, s float32, w layout.Widget) layout.Dimensions {
	gtx.Metric.PxPerDp *= s
	gtx.Metric.PxPerSp *= s
	return w(gtx)
}

func (u *UI) startConciergePicture(gtx layout.Context) layout.Dimensions {
	frame, shown := u.storyFrame(gtx)
	W := gtx.Constraints.Max.X
	s := max(min(float32(W)/float32(gtx.Dp(startPicPaneW)), 1), 0.6)
	size := image.Pt(W, int(float32(gtx.Dp(startPicConciergeH))*s))
	panel := func(gtx layout.Context) layout.Dimensions {
		return u.startPicFrame(gtx, "start:preview", size, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			pic := u.storyPic(frame, gtx.Now)
			p := u.startPictures()
			p.chats[frame-1].show(frame, shown)
			p.drawn = frame
			pic.frame(gtx)
			return startScaled(gtx, s, func(gtx layout.Context) layout.Dimensions {
				return pic.view.ConciergeBody(kit.OnPane(gtx))
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(panel),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startDots(gtx, frame) }),
	)
}

const startDotRoom = 18

func (u *UI) startDots(gtx layout.Context, frame int) layout.Dimensions {
	p := u.startPictures()
	u.ChoicesIn(gtx, p.dots[:], frame-1, kit.ArrowChooses)
	var kids [startStoryCount]layout.FlexChild
	for i := range p.dots {
		kids[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startDot(gtx, i, i+1 == frame) })
	}
	return layout.Center.Layout(gtx, kit.LabelledBox("start:story-dots", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx, kids[:]...)
	}))
}

func (u *UI) startDot(gtx layout.Context, i int, lit bool) layout.Dimensions {
	c, id := &u.startPictures().dots[i], "start:story-dot:"+strconv.Itoa(i+1)
	room := gtx.Dp(startDotRoom)
	return u.Ringed(gtx, c, room/2, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			side, ink := gtx.Dp(6), theme.TextFaint
			if held := u.Held(c, id); held || c.Hovered() {
				side, ink = gtx.Dp(9), theme.TextDim
				if held {
					ink = theme.Text
				}
			}
			if lit {
				ink = theme.Accent
			}
			defer op.Offset(image.Pt((room-side)/2, (room-side)/2)).Push(gtx.Ops).Pop()
			kit.FillRoundRect(gtx, image.Pt(side, side), ink, side/2)
			return layout.Dimensions{Size: image.Pt(room, room)}
		}))
	})
}

func (u *UI) startSheetPicture(gtx layout.Context) layout.Dimensions {
	W := gtx.Constraints.Max.X
	s := float32(W) / float32(gtx.Dp(startPicSheetW))
	H := gtx.Dp(startPicSheetH)
	return u.startPicFrame(gtx, "start:sheet-picture", image.Pt(W, H), theme.Popup, func(gtx layout.Context) layout.Dimensions {
		pic := u.sheetPic()
		pic.frame(gtx)
		d := startScaled(gtx, s, func(gtx layout.Context) layout.Dimensions {
			gtx = kit.OnSurface(gtx)
			full := gtx.Dp(1400)
			gtx.Constraints = layout.Constraints{Min: image.Pt(W, 0), Max: image.Pt(W, full)}
			return pic.view.dialogAsAlert(gtx, pic.view.dialog, full)
		})
		fade := gtx.Dp(36)
		startFade(gtx, image.Rect(0, H-fade, W, H), theme.Popup)
		return d
	})
}

func startFade(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	none := c
	none.A = 0
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(r.Min.Y)), Color1: none, Stop2: f32.Pt(0, float32(r.Max.Y)), Color2: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
