package shipview

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const shipOriginStep = "ship:origin"

type stepDisc uint8

const (
	discNumber stepDisc = iota
	discReply
	discContext
)

type stepListRow struct {
	key, id                  string
	n                        int
	ref                      shipStepRef
	disc                     stepDisc
	name, tip                string
	added, deleted           int
	when                     time.Time
	commits, nfiles          int
	word                     string
	who                      string
	why                      string
	files, leaves, dim, warn bool
	room                     string
}

type stepRowMark struct{ reviewed, unread bool }

const (
	stepListRowH unit.Dp = 28
	stepEdgeH    unit.Dp = 20
)

func leavesTheMac(k core.ApprovalKind) bool {
	switch k.LeavesApp() {
	case "leaves the Mac", "posts to code host", "goes to an MCP server":
		return true
	}
	return false
}

func firstStepWithFiles(steps []stepListRow) string {
	for _, r := range steps {
		if r.files {
			return r.id
		}
	}
	return ""
}

func firstStepHome(steps []stepListRow) string {
	if id := firstStepWithFiles(steps); id != "" {
		return id
	}
	for _, r := range steps {
		if r.n > 0 {
			return r.id
		}
	}
	return ""
}

func shipOwnerOf(group, leftHome string) string {
	switch {
	case group == "ship:left":
		return leftHome
	case strings.HasPrefix(group, "ship:brings:"):
		return "ship:commit:" + strings.TrimPrefix(group, "ship:brings:")
	}
	return group
}

func shipOriginRef(card core.ApprovalCard, wt core.Worktree) string {
	remote := shipRemote(card)
	branch := wt.Branch
	if it, ok := shipRow(card, core.RefPush); ok && it.Step != nil && it.Step.Target.Branch != "" {
		branch = it.Step.Target.Branch
	}
	if branch == "" {
		return remote
	}
	return remote + "/" + branch
}

func stepRowTip(v *CommitView, rows []changeRow, gid, title string) string {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Id == gid {
			if who := v.shipOf(&rows[i]).who; who != "" {
				return title + " · " + who
			}
			break
		}
	}
	return title
}

func stepLeafTip(v *CommitView, r *changeRow) (tip, word string, warn bool) {
	info := v.shipOf(r)
	tip, word = r.count, info.who
	if info.who != "" {
		tip += " · " + info.who
	}
	if word == "" && strings.HasPrefix(r.count, "in ") {
		word = r.count
	}
	return tip, word, info.warn
}

func stepRowWord(v *CommitView, rows []changeRow, gid string) string {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Id == gid {
			return v.shipOf(&rows[i]).who
		}
	}
	return ""
}

func (sc *ShipChanges) stepMarks(c *ShipCtx) []stepRowMark {
	t := &sc.Ship
	gen, readGen := sc.tree.shipGen, -1
	if t.read != nil {
		readGen = t.read.gen
	}
	if sc.marksGen == gen && sc.marksRead == readGen && len(sc.marks) == len(t.steps) && sc.marksCard == c.Card.ID {
		return sc.marks
	}
	sc.marksGen, sc.marksRead, sc.marksCard = gen, readGen, c.Card.ID
	sc.marks = sc.marks[:0]
	for _, r := range t.steps {
		var m stepRowMark
		switch {
		case r.disc == discReply:
			m.unread = !t.reply.Read
		case r.n > 0 && r.ref.runs():
			m.reviewed = shipStepReviewed(r.ref, t.read)
			if t.read != nil && r.files {
				m.unread = t.read.groups[r.id] > 0
			}
		}
		sc.marks = append(sc.marks, m)
	}
	return sc.marks
}

func stepsReviewed(steps []stepListRow, marks []stepRowMark) (reviewed, total int) {
	for i, r := range steps {
		if r.n == 0 || !r.ref.runs() {
			continue
		}
		total++
		if i < len(marks) && marks[i].reviewed {
			reviewed++
		}
	}
	return reviewed, total
}

func (sc *ShipChanges) chosenRow() *stepListRow {
	t := &sc.Ship
	for i := range t.steps {
		if t.steps[i].id == t.chosen {
			return &t.steps[i]
		}
	}
	return nil
}

func (sc *ShipChanges) chosenOf() string {
	t := &sc.Ship
	switch {
	case sc.StepSel == ShipReplyRow || sc.StepSel == shipOriginStep:
		return sc.StepSel
	case sc.StepSel != "":
		for _, r := range t.steps {
			if r.key == sc.StepSel {
				return r.id
			}
		}
		return t.chosen
	case t.cur != "":
		g, _, _ := strings.Cut(t.cur, "\x00")
		return shipOwnerOf(g, t.leftHome)
	}
	return t.chosen
}

func (sc *ShipChanges) chooseStep(r stepListRow) {
	t := &sc.Ship
	if r.files {
		for pass := range 2 {
			for _, f := range t.Order {
				if shipOwnerOf(f.Group, t.leftHome) != r.id || pass == 0 && t.hiddenSegs[f.Seg] {
					continue
				}
				if t.jump != nil && t.jump(f.Seg) {
					t.litID, t.litFor = "", f.Seg
					return
				}
			}
		}
	}
	if t.pick != nil {
		t.pick(r.key)
		t.litID, t.litFor = "", ""
	}
}

func (sc *ShipChanges) stepListInput(u *ShipView, gtx layout.Context) {
	t := &sc.Ship
	for i := range min(len(t.steps), len(sc.stepClicks)) {
		click := &sc.stepClicks[i]
		clicked := click.Clicked(gtx)
		if _, pressed := u.PressedNow(gtx, click); pressed || clicked && !uiview.EndedPress(gtx, click) {
			if pressed {
				u.FocusPressed(gtx, click)
			}
			sc.chooseStep(t.steps[i])
		}
	}
}

func (sc *ShipChanges) layoutStepList(u *ShipView, gtx layout.Context, c *ShipCtx) layout.Dimensions {
	t := &sc.Ship
	if len(t.steps) == 0 {
		return layout.Dimensions{}
	}
	marks := sc.stepMarks(c)
	for len(sc.stepClicks) < len(t.steps) {
		sc.stepClicks = append(sc.stepClicks, widget.Clickable{})
	}
	for len(sc.stepMenus) < len(t.steps) {
		sc.stepMenus = append(sc.stepMenus, menus.Menu{})
	}
	reviewed, total := stepsReviewed(t.steps, marks)
	rowH, edgeH := gtx.Dp(stepListRowH), gtx.Dp(stepEdgeH)
	listH := 0
	for _, r := range t.steps {
		listH += rowH
		if r.leaves {
			listH += edgeH
		}
		if r.why != "" {
			m := op.Record(gtx.Ops)
			listH += u.stepWhy(gtx, r).Size.Y
			m.Stop()
		}
	}
	listH = min(listH+gtx.Dp(4), gtx.Constraints.Max.Y/2)
	if t.chosen != sc.listShown {
		sc.listShown = t.chosen
		for i, r := range t.steps {
			if r.id == t.chosen {
				pos := sc.stepList.Position
				if i < pos.First || pos.Count > 0 && i >= pos.First+pos.Count-1 {
					sc.stepList.ScrollTo(max(i-1, 0))
				}
			}
		}
	}
	sc.stepList.Axis = layout.Vertical
	return u.Area("step-list", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return sc.stepListHead(u, gtx, reviewed, total)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, listH))
				return u.TabList(gtx, stepListIDs[sc.home], func(gtx layout.Context) layout.Dimensions {
					return sc.stepRows(u, gtx, c, marks)
				})
			}),
			layout.Rigid(kit.Hline(theme.Border)),
		)
	})(gtx)
}

var stepListIDs = func() (ids [uiview.HomeKinds]string) {
	for k := range ids {
		ids[k] = fmt.Sprintf("step-list:%d", k)
	}
	return ids
}()

func (sc *ShipChanges) stepRows(u *ShipView, gtx layout.Context, c *ShipCtx, marks []stepRowMark) layout.Dimensions {
	t := &sc.Ship
	return kit.LayoutList(gtx, &sc.stepList, len(t.steps), func(gtx layout.Context, i int) layout.Dimensions {
		r := t.steps[i]
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !r.leaves {
					return layout.Dimensions{}
				}
				return u.leavesTheMacLine(gtx, c)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return sc.stepRow(u, gtx, c, i, marks[i])
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepWhy(gtx, r) }),
		)
	})
}

func (u *ShipView) stepWhy(gtx layout.Context, r stepListRow) layout.Dimensions {
	if r.why == "" {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min.Y = 0
	left := theme.PadSmall + gtx.Metric.PxToDp(kit.RowContentInset(gtx)) + 12 + StepNumberSide + theme.PadSmall + 2
	return layout.Inset{Left: left, Right: theme.Pad, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.why)
		l.MaxLines = 6
		return u.Area("step-why:"+r.id, l.Layout)(gtx)
	})
}

func (sc *ShipChanges) stepListHead(u *ShipView, gtx layout.Context, reviewed, total int) layout.Dimensions {
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Area("steps-head", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Steps").Layout)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if total == 0 {
					return layout.Dimensions{}
				}
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.Itoa(reviewed)+" of "+kit.Plural(total, "step", "steps")+" reviewed")
					l.MaxLines = 1
					return u.Area("steps-reviewed", l.Layout)(gtx)
				})
			}),
		)
	})
}

func (u *ShipView) leavesWords(c *ShipCtx) string {
	place := u.State().PlaceName(c.Wt.RemEnv)
	if place == core.ThisMac {
		place = "the Mac"
	}
	return oswords.Say("leaves " + place)
}

func (u *ShipView) leavesTheMacLine(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	h := gtx.Dp(stepEdgeH)
	w := gtx.Constraints.Max.X
	return u.Area("steps-leave-mac", func(gtx layout.Context) layout.Dimensions {
		disc := gtx.Dp(theme.PadSmall) + kit.RowContentInset(gtx) + gtx.Dp(12)
		left := disc + gtx.Dp(StepNumberSide)/2 - gtx.Dp(6)
		st := op.Offset(image.Pt(left, (h-gtx.Dp(12))/2)).Push(gtx.Ops)
		kit.SmallIconColour(gtx, u.Icons().Up, 12, theme.TextDim)
		st.Pop()
		x := disc + gtx.Dp(StepNumberSide) + gtx.Dp(theme.PadSmall+2)
		m := op.Record(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Min = image.Point{}
		d := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, u.leavesWords(c)).Layout(lgtx)
		call := m.Stop()
		st = op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		y := h / 2
		dash, gap := gtx.Dp(4), gtx.Dp(3)
		for dx := x + d.Size.X + gtx.Dp(8); dx < w-gtx.Dp(theme.Pad); dx += dash + gap {
			kit.FillRectAt(gtx, image.Rect(dx, y, min(dx+dash, w-gtx.Dp(theme.Pad)), y+max(gtx.Dp(1), 1)), theme.TextFaint)
		}
		return layout.Dimensions{Size: image.Pt(w, h)}
	})(gtx)
}

func (sc *ShipChanges) stepRow(u *ShipView, gtx layout.Context, c *ShipCtx, i int, m stepRowMark) layout.Dimensions {
	t := &sc.Ship
	r := t.steps[i]
	selected := r.id == t.chosen
	row := func(gtx layout.Context) layout.Dimensions { return sc.stepRowBody(u, gtx, i, r, selected, m) }
	if !r.files {
		return row(gtx)
	}
	return sc.stepMenus[i].LayoutLazy(u.MenusOf(), gtx, row, func() []menus.MenuItem {
		return sc.tree.shipRowMenu(u, c.Wt, changeRow{Id: r.id, Kind: rowGroup})
	})
}

func (sc *ShipChanges) stepRowBody(u *ShipView, gtx layout.Context, i int, r stepListRow, selected bool, m stepRowMark) layout.Dimensions {
	t := &sc.Ship
	return u.ClickRowInAt(gtx, &sc.stepClicks[i], "change:"+r.id, selected, u.FocusArea() == t.area, stepListRowH, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(12), gtx.Dp(StepNumberSide))
					if m.unread {
						px := gtx.Dp(6)
						at := image.Pt((size.X-px)/2-gtx.Dp(1), (size.Y-px)/2)
						kit.FillEllipse(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(px, px))}, theme.Accent)
						id := "step-unread:" + r.id
						if r.disc == discReply {
							id = "ship-reply:unread"
						}
						return u.Area(id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
					}
					return layout.Dimensions{Size: size}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepDiscOf(gtx, r, m) }),
				kit.Hspace(theme.PadSmall+2),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.stepNameThenEnd(gtx, r, t, selected)
				}),
			)
		})
	})
}

func (u *ShipView) stepDiscOf(gtx layout.Context, r stepListRow, m stepRowMark) layout.Dimensions {
	px := gtx.Dp(StepNumberSide)
	size := image.Pt(px, px)
	switch {
	case r.disc == discReply:
		return u.ReplyMark(gtx, StepNumberSide)
	case r.disc == discContext:
		return u.contextRing(gtx)
	case m.reviewed:
		kit.FillEllipse(gtx, image.Rectangle{Max: size}, theme.StatusColor(core.Done))
		ic := gtx.Dp(11)
		st := op.Offset(image.Pt((px-ic)/2, (px-ic)/2)).Push(gtx.Ops)
		kit.SmallIconColour(gtx, u.Icons().Tick, 11, theme.TextOnAccent)
		st.Pop()
		return u.Area("step-reviewed:"+r.id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	}
	ink := theme.TextDim
	if r.warn {
		ink = theme.Batch
	}
	return u.StepNumber(gtx, r.n, ink)
}

func (u *ShipView) contextRing(gtx layout.Context) layout.Dimensions {
	px := gtx.Dp(StepNumberSide)
	dot := max(gtx.Dp(2), 2)
	rad := float64(px-dot) / 2
	for k := 0; k < 12; k++ {
		a := float64(k) * math.Pi / 6
		x := int(math.Round(rad + rad*math.Cos(a)))
		y := int(math.Round(rad + rad*math.Sin(a)))
		kit.FillEllipse(gtx, image.Rect(x, y, x+dot, y+dot), theme.TextFaint)
	}
	return u.Area("step-disc:context", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(px, px), Baseline: px / 4}
	})(gtx)
}

func (u *ShipView) stepNameThenEnd(gtx layout.Context, r stepListRow, t *ShipTree, selected bool) layout.Dimensions {
	w := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	ink, face := theme.Text, theme.FontUIMedium
	if r.dim {
		ink, face = theme.TextDim, theme.FontUI
	}
	var end layout.Dimensions
	m := op.Record(gtx.Ops)
	switch {
	case r.disc == discReply:
		end = layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(cgtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !t.replyAsks {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Area("ship-reply:asks", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Batch, "asks 1 thing").Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.AgoWords(gtx.Now.Sub(r.when)))
				l.MaxLines = 1
				return u.Area("ship-reply:when", l.Layout)(gtx)
			}),
		)
	default:
		wordInk := theme.TextDim
		if r.warn {
			wordInk = theme.Batch
		}
		end = layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(cgtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.word == "" {
					return layout.Dimensions{}
				}
				l := u.Label(theme.FontUI, theme.TextSizeSmall, wordInk, r.word)
				l.MaxLines = 1
				return u.Area("step-word:"+r.id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.added == 0 && r.deleted == 0 {
					return layout.Dimensions{}
				}
				in := unit.Dp(0)
				if r.word != "" {
					in = theme.PadSmall
				}
				return layout.Inset{Left: in}.Layout(gtx, u.Stats(r.added, r.deleted))
			}),
		)
	}
	endCall := m.Stop()
	gap := gtx.Dp(theme.PadSmall)
	name := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(face, theme.TextSize, ink, r.name)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	m = op.Record(gtx.Ops)
	nd := name(cgtx)
	m.Stop()
	showEnd := end.Size.X > 0 && (nd.Size.X+gap+end.Size.X <= w || r.warn && w-gap-end.Size.X >= gtx.Dp(stepNameMin))
	ngtx := cgtx
	ngtx.Constraints.Max.X = w
	if showEnd {
		ngtx.Constraints.Max.X = w - gap - end.Size.X
	} else if r.room != "" && end.Size.X == 0 {
		m := op.Record(gtx.Ops)
		room := w - gap - u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.room).Layout(cgtx).Size.X
		m.Stop()
		if room >= gtx.Dp(stepNameMin) {
			ngtx.Constraints.Max.X = room
		}
	}
	tip := r.name
	if r.tip != "" {
		tip = r.name + "\n" + r.tip
	}
	m = op.Record(gtx.Ops)
	nd = u.titleTip(ngtx, "step:"+r.id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.Area("step-name:"+r.id, name)(gtx)
	})
	nameCall := m.Stop()
	h := max(nd.Size.Y, end.Size.Y)
	st := op.Offset(image.Pt(0, (h-nd.Size.Y)/2)).Push(gtx.Ops)
	nameCall.Add(gtx.Ops)
	st.Pop()
	if showEnd {
		st := op.Offset(image.Pt(w-end.Size.X, (h-end.Size.Y)/2)).Push(gtx.Ops)
		endCall.Add(gtx.Ops)
		st.Pop()
	}
	return layout.Dimensions{Size: image.Pt(w, h), Baseline: nd.Baseline}
}

const stepNameMin unit.Dp = 60

func (u *ShipView) nameThenWords(gtx layout.Context, id, name, words string) layout.Dimensions {
	w := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	nameW := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
		l.MaxLines = 1
		return u.Area("files-head:"+id, l.Layout)(gtx)
	}
	m := op.Record(gtx.Ops)
	nd := nameW(cgtx)
	nameCall := m.Stop()
	var wd layout.Dimensions
	var wordsCall op.CallOp
	gap := gtx.Dp(theme.PadSmall)
	if words != "" {
		m = op.Record(gtx.Ops)
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
		l.MaxLines = 1
		wd = u.Area("files-head-who:"+id, l.Layout)(cgtx)
		wordsCall = m.Stop()
	}
	if nd.Size.X > w || words == "" || nd.Size.X+gap+wd.Size.X > w {
		ngtx := cgtx
		ngtx.Constraints.Max.X = w
		return nameW(ngtx)
	}
	h := max(nd.Size.Y, wd.Size.Y)
	nameCall.Add(gtx.Ops)
	st := op.Offset(image.Pt(nd.Size.X+gap, nd.Baseline-wd.Baseline)).Push(gtx.Ops)
	wordsCall.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(nd.Size.X+gap+wd.Size.X, h), Baseline: nd.Baseline}
}

func stepNoFilesWords(r *stepListRow, callee string) string {
	switch {
	case r == nil:
		return ""
	case r.disc == discReply:
		return callee + "'s terminal is on the right. Choose a commit to see its files here."
	case r.key == shipOriginStep:
		return kit.Plural(r.commits, "commit is", "commits are") + " already on " + strings.TrimPrefix(r.name, "Already on ") + ", not in this approval."
	case r.files:
		return "Reading its files…"
	}
	return ""
}

func (u *ShipView) layoutNoFiles(gtx layout.Context, words string) layout.Dimensions {
	if words == "" {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
		l.MaxLines = 4
		l.Alignment = text.Start
		return u.Area("step-no-files", l.Layout)(gtx)
	})
}
