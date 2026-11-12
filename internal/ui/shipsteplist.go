package ui

import (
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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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
	files, leaves, dim, warn bool
}

type stepRowMark struct{ reviewed, unread bool }

const (
	stepListRowH unit.Dp = 28
	stepEdgeH    unit.Dp = 20
	stepDiscSize unit.Dp = 17
)

func leavesTheMac(k core.ApprovalKind) bool {
	switch k.LeavesApp() {
	case "leaves the Mac", "posts to GitHub", "goes to an MCP server":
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

func stepRowTip(v *commitView, rows []changeRow, gid, title string) string {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].id == gid {
			if who := v.shipOf(&rows[i]).who; who != "" {
				return title + " · " + who
			}
			break
		}
	}
	return title
}

func stepLeafTip(v *commitView, r *changeRow) (tip, word string, warn bool) {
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

func stepRowWord(v *commitView, rows []changeRow, gid string) string {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].id == gid {
			return v.shipOf(&rows[i]).who
		}
	}
	return ""
}

func (sc *shipChanges) stepMarks(c *shipCtx) []stepRowMark {
	t := &sc.ship
	gen, readGen := sc.tree.shipGen, -1
	if t.read != nil {
		readGen = t.read.gen
	}
	if sc.marksGen == gen && sc.marksRead == readGen && len(sc.marks) == len(t.steps) && sc.marksCard == c.card.ID {
		return sc.marks
	}
	sc.marksGen, sc.marksRead, sc.marksCard = gen, readGen, c.card.ID
	sc.marks = sc.marks[:0]
	for _, r := range t.steps {
		var m stepRowMark
		switch {
		case r.disc == discReply:
			m.unread = !t.reply.Read
		case r.n > 0:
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
		if r.n == 0 {
			continue
		}
		total++
		if i < len(marks) && marks[i].reviewed {
			reviewed++
		}
	}
	return reviewed, total
}

func (sc *shipChanges) chosenRow() *stepListRow {
	t := &sc.ship
	for i := range t.steps {
		if t.steps[i].id == t.chosen {
			return &t.steps[i]
		}
	}
	return nil
}

func (sc *shipChanges) chosenOf() string {
	t := &sc.ship
	switch {
	case sc.stepSel == shipReplyRow || sc.stepSel == shipOriginStep:
		return sc.stepSel
	case sc.stepSel != "":
		for _, r := range t.steps {
			if r.key == sc.stepSel {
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

func (sc *shipChanges) chooseStep(r stepListRow) {
	t := &sc.ship
	if r.files {
		for pass := range 2 {
			for _, f := range t.order {
				if shipOwnerOf(f.group, t.leftHome) != r.id || pass == 0 && t.hiddenSegs[f.seg] {
					continue
				}
				if t.jump != nil && t.jump(f.seg) {
					t.litID, t.litFor = "", f.seg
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

func (sc *shipChanges) stepListInput(u *UI, gtx layout.Context) {
	t := &sc.ship
	for i := range min(len(t.steps), len(sc.stepClicks)) {
		click := &sc.stepClicks[i]
		clicked := click.Clicked(gtx)
		if _, pressed := u.pressedNow(gtx, click); pressed || clicked && !endedPress(gtx, click) {
			sc.chooseStep(t.steps[i])
		}
	}
}

func (sc *shipChanges) layoutStepList(u *UI, gtx layout.Context, c *shipCtx) layout.Dimensions {
	t := &sc.ship
	if len(t.steps) == 0 {
		return layout.Dimensions{}
	}
	marks := sc.stepMarks(c)
	for len(sc.stepClicks) < len(t.steps) {
		sc.stepClicks = append(sc.stepClicks, widget.Clickable{})
	}
	for len(sc.stepMenus) < len(t.steps) {
		sc.stepMenus = append(sc.stepMenus, menu{})
	}
	reviewed, total := stepsReviewed(t.steps, marks)
	rowH, edgeH := gtx.Dp(stepListRowH), gtx.Dp(stepEdgeH)
	listH := 0
	for _, r := range t.steps {
		listH += rowH
		if r.leaves {
			listH += edgeH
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
	return u.area("step-list", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return sc.stepListHead(u, gtx, reviewed, total)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, listH))
				return layoutList(gtx, &sc.stepList, len(t.steps), func(gtx layout.Context, i int) layout.Dimensions {
					r := t.steps[i]
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !r.leaves {
								return layout.Dimensions{}
							}
							return u.leavesTheMacLine(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return sc.stepRow(u, gtx, c, i, marks[i])
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func (sc *shipChanges) stepListHead(u *UI, gtx layout.Context, reviewed, total int) layout.Dimensions {
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.area("steps-head", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Steps").Layout)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if total == 0 {
					return layout.Dimensions{}
				}
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, itoa(reviewed)+" of "+plural(total, "step", "steps")+" reviewed")
					l.MaxLines = 1
					return u.area("steps-reviewed", l.Layout)(gtx)
				})
			}),
		)
	})
}

func (u *UI) leavesTheMacLine(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(stepEdgeH)
	w := gtx.Constraints.Max.X
	return u.area("steps-leave-mac", func(gtx layout.Context) layout.Dimensions {
		left := gtx.Dp(theme.PadSmall) + gtx.Dp(12) + gtx.Dp(stepDiscSize)/2 - gtx.Dp(6)
		st := op.Offset(image.Pt(left, (h-gtx.Dp(12))/2)).Push(gtx.Ops)
		smallIconColour(gtx, u.icons.up, 12, theme.TextDim)
		st.Pop()
		x := left + gtx.Dp(18)
		m := op.Record(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Min = image.Point{}
		d := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "leaves the Mac").Layout(lgtx)
		call := m.Stop()
		st = op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		y := h / 2
		dash, gap := gtx.Dp(4), gtx.Dp(3)
		for dx := x + d.Size.X + gtx.Dp(8); dx < w-gtx.Dp(theme.Pad); dx += dash + gap {
			fillRectAt(gtx, image.Rect(dx, y, min(dx+dash, w-gtx.Dp(theme.Pad)), y+max(gtx.Dp(1), 1)), theme.TextFaint)
		}
		return layout.Dimensions{Size: image.Pt(w, h)}
	})(gtx)
}

func (sc *shipChanges) stepRow(u *UI, gtx layout.Context, c *shipCtx, i int, m stepRowMark) layout.Dimensions {
	t := &sc.ship
	r := t.steps[i]
	selected := r.id == t.chosen
	row := func(gtx layout.Context) layout.Dimensions { return sc.stepRowBody(u, gtx, i, r, selected, m) }
	if !r.files {
		return row(gtx)
	}
	return sc.stepMenus[i].layoutLazy(u, gtx, row, func() []menuItem {
		return sc.tree.shipRowMenu(u, c.wt, changeRow{id: r.id, kind: rowGroup})
	})
}

func (sc *shipChanges) stepRowBody(u *UI, gtx layout.Context, i int, r stepListRow, selected bool, m stepRowMark) layout.Dimensions {
	t := &sc.ship
	return u.clickRowIn(gtx, &sc.stepClicks[i], "change:"+r.id, selected, t.area, stepListRowH, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(12), gtx.Dp(stepDiscSize))
					if m.unread {
						px := gtx.Dp(6)
						at := image.Pt((size.X-px)/2-gtx.Dp(1), (size.Y-px)/2)
						fillEllipse(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(px, px))}, theme.Accent)
						id := "step-unread:" + r.id
						if r.disc == discReply {
							id = "ship-reply:unread"
						}
						return u.area(id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
					}
					return layout.Dimensions{Size: size}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepDiscOf(gtx, r, m) }),
				hspace(theme.PadSmall+2),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.stepNameThenEnd(gtx, r, t, selected)
				}),
			)
		})
	})
}

func (u *UI) stepDiscOf(gtx layout.Context, r stepListRow, m stepRowMark) layout.Dimensions {
	px := gtx.Dp(stepDiscSize)
	size := image.Pt(px, px)
	switch {
	case r.disc == discReply:
		return u.replyMark(gtx, stepDiscSize)
	case r.disc == discContext:
		dot := max(gtx.Dp(2), 2)
		rad := float64(px-dot) / 2
		for k := 0; k < 12; k++ {
			a := float64(k) * math.Pi / 6
			x := int(math.Round(rad + rad*math.Cos(a)))
			y := int(math.Round(rad + rad*math.Sin(a)))
			fillEllipse(gtx, image.Rect(x, y, x+dot, y+dot), theme.TextFaint)
		}
		return u.area("step-disc:context", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	case m.reviewed:
		fillEllipse(gtx, image.Rectangle{Max: size}, theme.StatusColor(core.Done))
		ic := gtx.Dp(11)
		st := op.Offset(image.Pt((px-ic)/2, (px-ic)/2)).Push(gtx.Ops)
		smallIconColour(gtx, u.icons.tick, 11, theme.TextOnAccent)
		st.Pop()
		return u.area("step-reviewed:"+r.id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	}
	ink := theme.TextDim
	if r.warn {
		ink = theme.Batch
	}
	return u.stepNumber(gtx, r.n, ink)
}

func (u *UI) stepNameThenEnd(gtx layout.Context, r stepListRow, t *shipTree, selected bool) layout.Dimensions {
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
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.area("ship-reply:asks", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Batch, "asks 1 thing").Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, agoWords(gtx.Now.Sub(r.when)))
				l.MaxLines = 1
				return u.area("ship-reply:when", l.Layout)(gtx)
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
				l := u.label(theme.FontUI, theme.TextSizeSmall, wordInk, r.word)
				l.MaxLines = 1
				return u.area("step-word:"+r.id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.added == 0 && r.deleted == 0 {
					return layout.Dimensions{}
				}
				in := unit.Dp(0)
				if r.word != "" {
					in = theme.PadSmall
				}
				return layout.Inset{Left: in}.Layout(gtx, u.stats(r.added, r.deleted))
			}),
		)
	}
	endCall := m.Stop()
	gap := gtx.Dp(theme.PadSmall)
	name := func(gtx layout.Context) layout.Dimensions {
		l := u.label(face, theme.TextSize, ink, r.name)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	m = op.Record(gtx.Ops)
	nd := name(cgtx)
	m.Stop()
	showEnd := end.Size.X > 0 && nd.Size.X+gap+end.Size.X <= w
	ngtx := cgtx
	ngtx.Constraints.Max.X = w
	if showEnd {
		ngtx.Constraints.Max.X = w - gap - end.Size.X
	}
	tip := r.name
	if r.tip != "" {
		tip = r.name + "\n" + r.tip
	}
	m = op.Record(gtx.Ops)
	nd = u.titleTip(ngtx, "step:"+r.id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.area("step-name:"+r.id, name)(gtx)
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

func (u *UI) nameThenWords(gtx layout.Context, id, name, words string) layout.Dimensions {
	w := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	nameW := func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
		l.MaxLines = 1
		return u.area("files-head:"+id, l.Layout)(gtx)
	}
	m := op.Record(gtx.Ops)
	nd := nameW(cgtx)
	nameCall := m.Stop()
	var wd layout.Dimensions
	var wordsCall op.CallOp
	gap := gtx.Dp(theme.PadSmall)
	if words != "" {
		m = op.Record(gtx.Ops)
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
		l.MaxLines = 1
		wd = u.area("files-head-who:"+id, l.Layout)(cgtx)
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

func stepNoFilesWords(r *stepListRow, steps []stepListRow, callee string) string {
	switch {
	case r == nil:
		return ""
	case r.disc == discReply:
		return callee + "'s terminal is on the right. Choose a commit to see its files here."
	case r.disc == discContext:
		return plural(r.commits, "commit is", "commits are") + " already on " + strings.TrimPrefix(r.name, "Already on ") + ", not in this approval."
	case r.files:
		return "Reading its files…"
	case r.ref.it == nil:
		return "This step has no files."
	}
	switch r.ref.it.Kind {
	case core.KindPush:
		var sent []string
		for _, s := range steps {
			if s.n > 0 && s.n < r.n && s.files {
				sent = append(sent, core.StepMark(s.n))
			}
		}
		to := "the remote"
		if st := r.ref.it.Step; st != nil && st.Target.Remote != "" {
			to = st.Target.Remote
		}
		if len(sent) == 0 {
			return "This step has no files: it pushes to " + to + "."
		}
		return "This step has no files: it sends " + strings.Join(sent, " ") + " to " + to + "."
	case core.KindOpenPR:
		return "This step has no files: it opens the pull request."
	case core.KindMergeOn:
		return "This step has no files: it sets the pull request's merge."
	case core.KindShipReply, core.KindComment, core.KindReply, core.KindReview:
		return "This step has no files: it posts to GitHub."
	}
	return "This step has no files: its view is on the right."
}

func (u *UI) layoutNoFiles(gtx layout.Context, words string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
		l.MaxLines = 4
		l.Alignment = text.Start
		return u.area("step-no-files", l.Layout)(gtx)
	})
}
