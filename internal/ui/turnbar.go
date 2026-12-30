package ui

import (
	"image"
	"path"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/shipleft"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const turnBarDocs = "/docs/use-cases/review-and-ship/"

const nothingPushed = "Nothing is pushed until you approve it."

type TurnBarLine struct {
	Agent, Sends string
	Left         shipleft.Left
	AtOnce       bool
	Cant         string
	ByHand       shipview.ByHand
	SignsIn      string
}

func (l TurnBarLine) Words() string {
	if l.Cant != "" && l.ByHand.PR {
		if l.SignsIn != "" {
			return l.Cant + ". " + l.ByHand.Label + " signs you in to " + l.SignsIn + " first."
		}
		return l.Cant + ". " + l.ByHand.Label + " opens a window for its title and description."
	}
	var parts []string
	until := "No " + l.Left.PR + " is opened until you approve it."
	if l.Left.Commit {
		parts, until = append(parts, "the commit"), "Nothing is committed until you approve it."
	}
	if l.Left.Push {
		parts, until = append(parts, "the push"), nothingPushed
	}
	if l.Left.PR != "" {
		parts = append(parts, "the "+l.Left.PR)
	}
	puts := strings.Join(parts, ", ") + " on a card."
	if n := len(parts); n > 1 {
		puts = strings.Join(parts[:n-1], ", ") + " and " + parts[n-1] + " on one card."
	}
	words := "This sends " + l.Agent + ": “" + l.Sends + "”"
	if l.Cant != "" {
		words = l.Cant + ". Ship… puts " + puts
	}
	if l.AtOnce {
		return words
	}
	return words + " " + until
}

func (u *UI) turnBarLine(ag core.Agent) TurnBarLine {
	l := TurnBarLine{Agent: ag.Name, Cant: u.CantAskToShip(ag)}
	if wt, ok := u.WorktreeByID(ag.WorktreeID); ok {
		l.Sends = u.ShipRequestOf(wt, ag).Text
		l.ByHand = u.ShipByHand(wt)
		if !u.HostAuthOf(wt.ID).LoggedIn {
			l.SignsIn = u.WordsOf(wt.ID).Site
		}
	}
	l.Left = l.ByHand.Left
	if l.Cant == "" {
		l.Left = u.ShipLeftFor(ag.WorktreeID, ag)
	}
	l.AtOnce = u.state.ShipsAtOnce(ag.PaneID, l.Left.Push || l.Left.PR != "")
	return l
}

func (u *UI) turnBarLineTrue(ag core.Agent) bool {
	if u.TakesNoAsk(ag) != "" || u.NothingToAsk(ag.WorktreeID, ag) != "" {
		return false
	}
	wt, ok := u.WorktreeByID(ag.WorktreeID)
	return ok && (u.CantAskToShip(ag) != "" || u.AskToShipWhy(wt, ag.ID) == "")
}

const turnBarHowLabel = "How shipping works ›"

type turnBarState struct {
	shut, how widget.Clickable
	counted   time.Time
	room      int
	roomFrame uint64
	roomAt    image.Point
	main      event.Tag
	comes     bool
}

func (u *UI) turnBarOf(ag core.ID) *turnBarState {
	if u.turnBars == nil {
		u.turnBars = map[core.ID]*turnBarState{}
	}
	st, ok := u.turnBars[ag]
	if !ok {
		st = &turnBarState{}
		u.turnBars[ag] = st
	}
	return st
}

func (u *UI) TurnBarOf(ag core.Agent) (core.TurnBar, bool) {
	if ag.WorktreeID == "" {
		return core.TurnBar{}, false
	}
	var left core.WorkLeft
	if d, ok := u.DirtyRead(ag.WorktreeID); ok {
		files, out := shipleft.ToCommit(u.state, ag.WorktreeID, d)
		left.Files, left.Out = files, shipleft.Paths(out)
	}
	if f, ok := u.FreshnessOf(ag.WorktreeID); ok && f.Known && f.Err == "" {
		left.Commits = f.Unpushed()
	}
	if ag.TurnWork != nil {
		left.NoPR, left.PRUnread = u.CommitsWithNoPR(ag.WorktreeID, ag)
	}
	return u.state.TurnBarOf(ag, left)
}

func (u *UI) TurnBarWords(ag core.Agent) string {
	bar, _ := u.TurnBarOf(ag)
	return u.turnBarSays(ag, bar)
}

func (u *UI) turnBarSays(ag core.Agent, bar core.TurnBar) string {
	if bar.Fact {
		return u.turnBarFact(ag, bar)
	}
	return turnBarWords(ag.Name, u.turnBarPlace(ag), u.WordsOf(ag.WorktreeID).PR, bar)
}

func (u *UI) turnBarFact(ag core.Agent, bar core.TurnBar) string {
	in := core.Placed(" in ", u.turnBarPlace(ag))
	if c := bar.Committed; c != nil {
		return ag.Name + " committed " + kit.Plural(c.Files, "file", "files") + in + shipleft.AndLeftOut(len(bar.Out))
	}
	if len(bar.Out) == 0 {
		return ""
	}
	d, _ := u.DirtyRead(ag.WorktreeID)
	_, out := shipleft.ToCommit(u.state, ag.WorktreeID, d)
	out = slices.DeleteFunc(out, func(f review.Out) bool { return !slices.Contains(bar.Out, f.Path) })
	what := path.Base(bar.Out[0])
	if more := len(bar.Out) - 1; more > 0 {
		what += " and " + kit.Plural(more, "more file", "more files")
	}
	return ag.Name + " changed " + what + in + " · " + review.WhoLeavesOut(out)
}

func turnBarWords(agent, place, pr string, bar core.TurnBar) string {
	switch {
	case bar.Running:
		return shipview.YourShip(place, "running")
	case bar.Yours:
		return shipview.YourShip(place, "open")
	case bar.Asked.Open():
		return "Asked " + agent + " to ship" + core.Placed(" ", place)
	case bar.Asked == core.ShipAskExited:
		return agent + " ended before it proposed a card" + core.Placed(" for ", place)
	case bar.Asked == core.ShipAskCut:
		return agent + " was cut off before it proposed a card" + core.Placed(" for ", place)
	case bar.Asked == core.ShipAskNoCard:
		return agent + " proposed no card" + core.Placed(" for ", place)
	case bar.Files == 0 && bar.Commits > 0 && place == "":
		return kit.Plural(bar.Commits, "commit", "commits") + " not pushed"
	case bar.Files == 0 && bar.Commits > 0:
		return place + " has " + kit.Plural(bar.Commits, "commit", "commits") + " not pushed"
	case bar.Files == 0:
		says := kit.CmpOr(place, kit.Plural(bar.NoPR, "commit", "commits")) + " on origin"
		if bar.PRUnread {
			return says
		}
		return says + ", no " + pr + " yet"
	}
	return agent + " changed " + kit.Plural(bar.Files, "file", "files") + core.Placed(" in ", place) + shipleft.AndLeftOut(len(bar.Out))
}

func (u *UI) turnBarNote(ag core.Agent, bar core.TurnBar) string {
	switch {
	case bar.Fact:
		return ""
	case bar.Yours:
		if bar.Asked.Open() {
			return ag.Name + " can't propose its card while yours is open"
		}
		return ""
	case bar.Asked.Open():
		return u.turnBarAskNote(ag, bar)
	case bar.Asked == core.ShipAskNoCard && ag.TurnStopped:
		return "you stopped its turn"
	case bar.Asked == core.ShipAskExited, bar.Asked == core.ShipAskCut:
		return ""
	}
	return uiview.JoinNonEmpty(" · ", commitsNotPushed(bar), kit.CmpOr(u.TakesNoAsk(ag), u.askedForLess(ag)))
}

func commitsNotPushed(bar core.TurnBar) string {
	if bar.Files <= 0 || bar.Commits <= 0 {
		return ""
	}
	return kit.Plural(bar.Commits, "commit", "commits") + " not pushed"
}

func (u *UI) askedForLess(ag core.Agent) string {
	if u.CantAskToShip(ag) != "" {
		return ""
	}
	return u.ShipLeftFor(ag.WorktreeID, ag).Less
}

const turnBarStarts = 30 * time.Second

func (u *UI) turnBarAskNote(ag core.Agent, bar core.TurnBar) string {
	switch bar.Asked {
	case core.ShipAskNeedsYou:
		return ag.Name + " asks you something first"
	case core.ShipAskWaits, core.ShipAskHeld:
		if ag.InTurn() && !ag.Held() {
			return ag.Name + " gets it when its turn ends"
		}
		return u.AskSays(ag)
	}
	if ask, _, _ := u.state.ShipAskOf(ag.WorktreeID); !ask.Began {
		if late := ask.OutSince().Add(turnBarStarts); u.now.Before(late) {
			u.WakeAt(late)
		} else {
			return ag.Name + " hasn't started on it"
		}
	}
	if _, remote := u.ShipGoes(ag.WorktreeID); u.state.ShipsAtOnce(ag.PaneID, remote) {
		return ""
	}
	return "its card opens here"
}

func (u *UI) turnBarPlace(ag core.Agent) string {
	if wt, ok := u.WorktreeByID(ag.WorktreeID); ok {
		return wt.WorkPlace()
	}
	return ""
}

func (u *UI) TurnBarView(gtx layout.Context, pane core.Pane, ag core.Agent) uiview.SlotView {
	bar, _ := u.TurnBarOf(ag)
	st := u.turnBarOf(ag.ID)
	if bar.Acts() && !bar.Yours && !st.counted.Equal(ag.TurnBarAt) {
		st.counted = ag.TurnBarAt
		u.CountUse(func(c *reportpb.Usage) { c.Shipping.TurnBar.Shown++ })
	}
	id := "turn-bar:" + string(pane.ID)
	if st.shut.Clicked(gtx) {
		u.CountUse(func(c *reportpb.Usage) { c.Shipping.TurnBar.Closed++ })
		u.sink.Push(core.CloseTurnBar{AgentID: ag.ID})
	}
	v := uiview.SlotView{Strip: id, TextID: id, Accent: theme.Accent, Icon: u.icons.Pr, IconInk: theme.TextDim, Ink: theme.Text,
		Text: u.turnBarSays(ag, bar), Note: u.turnBarNote(ag, bar), Shut: &st.shut, ShutID: id + ":close",
		MenuID: id + ":more", FoldsActions: true}
	if bar.Committed != nil {
		v.Icon = u.icons.Commit
	}
	if bar.Asked == core.ShipAskWaits || bar.Asked == core.ShipAskHeld || bar.Yours && ag.TurnBarAt.IsZero() {
		v.Shut, v.ShutID = nil, ""
	}
	v.Actions = u.turnBarActions(id, ag, bar)
	why := slices.ContainsFunc(v.Actions, func(a uiview.StripAction) bool { return a.Off != "" })
	if fixed := ag.Name + " changed " + kit.Plural(bar.Files, "file", "files") + " in "; strings.HasPrefix(v.Text, fixed) && v.Note == commitsNotPushed(bar) && len(bar.Out) == 0 && !why {
		v.Fixed = fixed
	} else {
		v.Wraps = true
	}
	st.main = nil
	goes := slices.IndexFunc(v.Actions, func(a uiview.StripAction) bool { return a.Keyed })
	if goes < 0 {
		goes = slices.IndexFunc(v.Actions, func(a uiview.StripAction) bool { return a.Off == "" })
	}
	switch {
	case goes >= 0:
		st.main = &u.StripButton(id, v.Actions[goes].Id).Clickable
		if at, ok := u.keyboardPane(); ok && at == pane.ID && u.turnBarWouldTake(pane.ID) {
			v.Actions[goes].Goes = keymap.PromptKeys
		}
	case len(v.Actions) > 0:
		st.main = u.GreyedTag(v.Actions[0].Id)
	}
	return v
}

func (u *UI) turnBarActions(id string, ag core.Agent, bar core.TurnBar) []uiview.StripAction {
	wtID := ag.WorktreeID
	withWorktree := func(do func(wt core.Worktree)) func() {
		return func() {
			if wt, ok := u.WorktreeByID(wtID); ok {
				do(wt)
			}
		}
	}
	if bar.Yours {
		return []uiview.StripAction{{Id: id + ":yours", Label: "Show It", Of: keymap.ShipShow, Primary: true, Keyed: true, Do: func() {
			u.sink.Push(core.OpenShip{WorktreeID: wtID})
		}}}
	}
	if !bar.Acts() {
		return nil
	}
	show := uiview.StripAction{Id: id + ":show", Label: "Show Changes", Do: withWorktree(func(wt core.Worktree) {
		u.CountUse(func(c *reportpb.Usage) { c.Shipping.TurnBar.ShowChanges++ })
		u.OpenCommitWindow(wt)
	})}
	if bar.Fact {
		if c := bar.Committed; c != nil {
			show = uiview.StripAction{Id: id + ":show", Label: "Show Commit", Do: func() {
				u.sink.Push(core.OpenCommit{WorktreeID: wtID, OID: c.OID, Short: c.Short, Subject: c.Subject})
			}}
		}
		show.Keyed = true
		return []uiview.StripAction{show}
	}
	if u.CantAskToShip(ag) != "" || u.NothingToAsk(wtID, ag) != "" {
		by := shipview.ByHand{Label: "Ship…"}
		if wt, ok := u.WorktreeByID(wtID); ok {
			by = u.DrawnByHand("bar", wt)
		}
		return []uiview.StripAction{show, {Id: id + ":ship", Label: by.Label, Of: keymap.ShipStart, Primary: by.Why == "" && bar.Leads, Keyed: by.Why == "", Off: by.Why, Beside: by.Why, Do: withWorktree(func(wt core.Worktree) {
			u.CountUse(func(c *reportpb.Usage) { c.Shipping.TurnBar.Ship++ })
			u.ShipStart(wt)
		})}}
	}
	why, req := "", shipleft.Request{}
	if wt, ok := u.WorktreeByID(wtID); ok {
		req = u.ShipRequestOf(wt, ag)
		why = u.AskToShipWhy(wt, ag.ID)
	}
	return []uiview.StripAction{show, {Id: id + ":ask", Label: req.Label, Short: req.Short, Of: keymap.ShipAsk, Primary: why == "" && bar.Leads, Keyed: why == "", Off: why, Beside: why, Do: withWorktree(func(wt core.Worktree) {
		u.CountUse(func(c *reportpb.Usage) { c.Shipping.TurnBar.AskAgent++ })
		u.AskToShip(wt, ag.ID)
	})}}
}

const (
	turnBarLineH   = 30
	turnBarLinePad = 7
)

func (u *UI) layoutTurnBarLine(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, size image.Point) layout.Dimensions {
	if !hasAgent || pane.Kind != core.PaneAgent {
		return layout.Dimensions{}
	}
	st, ok := u.turnBars[ag.ID]
	bar, stands := u.TurnBarOf(ag)
	if !stands || !bar.Offers() || !u.turnBarLineTrue(ag) || u.Term.State(pane.ID).Slot.Front != uiview.SlotTurnBar || len(u.PaneAsksOf(pane.ID, uiview.PromptPane).Items) > 0 {
		if !ok || st.room == 0 {
			return layout.Dimensions{}
		}
		if st.roomFrame+1 != u.frameN || st.roomAt != size {
			st.room = 0
			return layout.Dimensions{}
		}
		st.roomFrame = u.frameN
		return layout.Dimensions{Size: image.Pt(size.X, st.room)}
	}
	st = u.turnBarOf(ag.ID)
	if st.how.Clicked(gtx) {
		u.CountUse(func(c *reportpb.Usage) { c.Shipping.TurnBar.HowItWorks++ })
		u.sink.Push(core.OpenDocs{Path: turnBarDocs})
	}
	if !u.state.Settings.Freshness.DirtyHintDone {
		u.sink.Push(core.DismissDirtyHint{})
	}
	id, width := "turn-bar-line:"+string(pane.ID), size.X
	left, right := gtx.Dp(theme.TabLead+12.5+theme.IconInline+5.5), gtx.Dp(16)
	record := func(w int, draw layout.Widget) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(max(w, 0), gtx.Constraints.Max.Y)}
		dims := draw(g)
		return m.Stop(), dims
	}
	link, linkDims := record(width-left-right, func(gtx layout.Context) layout.Dimensions {
		return u.LinkSized(gtx, &st.how, id+":how", turnBarHowLabel, theme.TextSizeSmall)
	})
	says := func(w int) (op.CallOp, layout.Dimensions) {
		return record(w, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.turnBarLine(ag).Words())
			l.MaxLines = 0
			return kit.LabelledBox(id+":words", l.Layout)(gtx)
		})
	}
	room := width - left - right
	beside := room - linkDims.Size.X - gtx.Dp(theme.Pad)
	under := 2*beside < 3*linkDims.Size.X
	if !under {
		room = beside
	}
	words, wordsDims := says(room)
	inner := wordsDims.Size.Y
	if under {
		inner += gtx.Dp(theme.PadSmall) + linkDims.Size.Y
	}
	h := max(gtx.Dp(turnBarLineH), inner+2*gtx.Dp(turnBarLinePad))
	if row := u.Term.CellH; row > 0 {
		h = (h + row - 1) / row * row
	}
	if st.roomFrame+1 == u.frameN && st.roomAt == size {
		h = max(h, st.room)
	}
	st.room, st.roomFrame, st.roomAt = h, u.frameN, size
	box := image.Pt(width, h)
	defer clip.Rect{Max: box}.Push(gtx.Ops).Pop()
	return u.TabPart(gtx, turnBarLinePart(pane.ID), func(gtx layout.Context) layout.Dimensions {
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, box, theme.Surface)
			kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), h), theme.Accent)
			kit.FillRectAt(gtx, image.Rect(0, h-gtx.Dp(1), width, h), theme.BorderLight)
			y := (h - inner) / 2
			first := wordsDims.Size.Y - wordsDims.Baseline
			linkY := y + first - (linkDims.Size.Y - linkDims.Baseline)
			at := func(p image.Point, c op.CallOp) {
				defer op.Offset(p).Push(gtx.Ops).Pop()
				c.Add(gtx.Ops)
			}
			at(image.Pt(left, y), words)
			if under {
				at(image.Pt(left, y+inner-linkDims.Size.Y), link)
			} else {
				at(image.Pt(width-right-linkDims.Size.X, linkY), link)
			}
			return layout.Dimensions{Size: box}
		})(gtx)
	})
}
