package shipview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type checkList struct {
	key   string
	check string
	folds string
}

var (
	prCheckList   = checkList{key: "pr", check: "pr-check", folds: "pr-checks"}
	mainCheckList = checkList{key: "main", check: "pr-merge-check", folds: "pr-merge-checks"}
)

var checkSections = []struct{ word, outcome string }{{"passed", "SUCCESS"}, {"skipped", ""}, {"cancelled", "CANCELLED"}}

const (
	checkRowHeight  unit.Dp = 32
	checkTreeIndent         = theme.IconInline + theme.Pad
	checkWhyHeight  unit.Dp = 22
	checkWhyPad     unit.Dp = 4
	checkTimeWidth  unit.Dp = 56
	checkNarrow     unit.Dp = 560
)

func (v *mergeBox) foldOpen(key string, byDefault bool) bool {
	if open, ok := v.checkFolds[key]; ok {
		return open
	}
	return byDefault
}

func (v *mergeBox) toggleFold(gtx layout.Context, key string, byDefault bool) bool {
	open := v.foldOpen(key, byDefault)
	if v.link(key).Clicked(gtx) {
		open = !open
		if v.checkFolds == nil {
			v.checkFolds = map[string]bool{}
		}
		v.checkFolds[key] = open
	}
	return open
}

func needsYou(outcome string) bool { return outcome == "FAILURE" || outcome == "PENDING" }

type checkTreeMemo struct {
	first    *forge.Check
	n        int
	tops     []checkTop
	stages   bool
	sections []checkFold
	leaves   map[string][]forge.Check
	rows     map[*forge.Check]*checkRowState
	built    uint64
}

type checkTop struct {
	node     forge.CheckNode
	outcome  string
	required bool
	need     []checkNeed
	others   checkFold
}

type checkNeed struct {
	c    *forge.Check
	name string
}

type checkFold struct {
	key, id, words, took string
	outcome              string
	top                  bool
	nodes                []forge.CheckNode
}

func (v *mergeBox) checkTreeOf(l checkList, cs []forge.Check) *checkTreeMemo {
	return v.checkTreeWith(l, l.key, cs, false)
}

func (v *mergeBox) checkTreeWith(l checkList, key string, cs []forge.Check, stages bool) *checkTreeMemo {
	var first *forge.Check
	if len(cs) > 0 {
		first = &cs[0]
	}
	if m := v.checkTrees[key]; m != nil && m.first == first && m.n == len(cs) {
		return m
	}
	tree := forge.CheckTree(cs)
	if stages {
		tree = stageTree(cs)
	}
	m := &checkTreeMemo{first: first, n: len(cs), stages: stages, leaves: map[string][]forge.Check{}, rows: map[*forge.Check]*checkRowState{}}
	for _, n := range tree {
		m.keepLeaves(n)
		t := checkTop{node: n, outcome: n.Outcome()}
		for _, c := range n.Leaves() {
			t.required = t.required || c.Required
		}
		if n.Check == nil && needsYou(t.outcome) {
			t.need = checkNeeds(n, stages)
			t.others = m.othersOf(l, n, stages)
		}
		m.tops = append(m.tops, t)
	}
	for _, s := range checkSections {
		f := checkFold{key: l.key + ":" + s.word, id: l.folds + ":fold:" + s.word, outcome: s.outcome, top: true}
		var held, others []forge.Check
		for _, t := range m.tops {
			if t.outcome != s.outcome {
				continue
			}
			f.nodes = append(f.nodes, t.node)
			for _, c := range t.node.Leaves() {
				if forge.CheckOutcome(c) == s.outcome {
					held = append(held, c)
				} else {
					others = append(others, c)
				}
			}
		}
		if len(held) > 0 {
			f.words = strings.Join(append([]string{kit.Plural(len(held), "check", "checks") + " " + s.word}, cameTo(forge.TallyOf(others))...), ", ")
			if s.outcome == "SUCCESS" {
				f.took = groupTime(time.Time{}, held)
			}
			m.sections = append(m.sections, f)
		}
	}
	if v.checkTrees == nil {
		v.checkTrees = map[string]*checkTreeMemo{}
	}
	v.treesBuilt++
	m.built = v.treesBuilt
	v.checkTrees[key] = m
	return m
}

func (m *checkTreeMemo) keepLeaves(n forge.CheckNode) {
	if n.Check != nil {
		return
	}
	m.leaves[n.Path] = n.Leaves()
	for _, c := range n.Children {
		m.keepLeaves(c)
	}
}

func checkNeeds(n forge.CheckNode, stage bool) []checkNeed {
	var out []checkNeed
	for _, want := range []string{"FAILURE", "PENDING"} {
		var walk func(of forge.CheckNode, depth int)
		walk = func(of forge.CheckNode, depth int) {
			for _, c := range of.Children {
				switch {
				case c.Check == nil:
					walk(c, depth+1)
				case forge.CheckOutcome(*c.Check) == want && depth == 0:
					out = append(out, checkNeed{c: c.Check, name: c.Name})
				case forge.CheckOutcome(*c.Check) == want:
					out = append(out, checkNeed{c: c.Check, name: strings.TrimPrefix(c.Check.Name, n.Name+" / ")})
				}
			}
		}
		walk(n, 0)
	}
	if len(out) == 1 && !stage {
		out[0].name = out[0].c.Name
	}
	return out
}

func (m *checkTreeMemo) othersOf(l checkList, n forge.CheckNode, stage bool) checkFold {
	var rest []forge.Check
	for _, c := range n.Leaves() {
		if !needsYou(forge.CheckOutcome(c)) {
			rest = append(rest, c)
		}
	}
	if len(rest) == 0 {
		return checkFold{}
	}
	of, nodes := n.Name, forge.CheckTree(rest)
	if len(nodes) == 1 && nodes[0].Check == nil {
		of, nodes = nodes[0].Name[strings.LastIndex(nodes[0].Name, "/ ")+1:], nodes[0].Children
		of = strings.TrimSpace(of)
	}
	if stage {
		under := forge.CheckNode{Path: n.Path, Children: nodes}
		underStage(&under)
	}
	for _, c := range nodes {
		m.keepLeaves(c)
	}
	came := forge.TallyOf(rest)
	f := checkFold{key: l.key + ":others:" + n.Path, id: l.folds + ":fold:others:" + n.Path, words: othersWords(came, of), nodes: nodes}
	if came.Passed == len(rest) {
		f.took = groupTime(time.Time{}, rest)
	}
	return f
}

func othersWords(t forge.ChecksTally, of string) string {
	said := kit.Plural(t.Total(), "other job", "other jobs") + " of " + of
	came := cameTo(t)
	if len(came) == 1 {
		_, word, _ := strings.Cut(came[0], " ")
		return said + " " + word
	}
	return said + ": " + strings.Join(came, ", ")
}

func cameTo(t forge.ChecksTally) []string {
	var came []string
	for _, p := range []struct {
		n    int
		word string
	}{{t.Passed, "passed"}, {t.Skipped, "skipped"}, {t.Cancelled, "cancelled"}} {
		if p.n > 0 {
			came = append(came, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	return came
}

func (v *mergeBox) checkRows(u *ShipView, gtx layout.Context, l checkList, cs []forge.Check) []layout.FlexChild {
	m := v.checkTreeOf(l, cs)
	rows := make([]layout.FlexChild, 0, len(m.tops)+len(checkSections))
	quiet := true
	for _, want := range []string{"FAILURE", "PENDING"} {
		for _, required := range []bool{true, false} {
			for i := range m.tops {
				if t := &m.tops[i]; t.outcome == want && t.required == required {
					quiet = false
					rows = v.appendTopRows(rows, u, gtx, l, m, t)
				}
			}
		}
	}
	for i := range m.sections {
		f := &m.sections[i]
		rows = v.appendFoldRows(rows, u, gtx, l, m, f, 0, quiet && f.outcome == "SUCCESS")
	}
	return rows
}

func (v *mergeBox) appendTopRows(rows []layout.FlexChild, u *ShipView, gtx layout.Context, l checkList, m *checkTreeMemo, t *checkTop) []layout.FlexChild {
	if t.node.Check != nil {
		return v.appendCheckRow(rows, u, l, t.node.Check, t.node.Name, 0, true)
	}
	depth := 0
	if m.stages || len(t.need) > 1 {
		open := false
		if rows, open = v.appendGroupRow(rows, u, gtx, l, m, t.node, 0, true, true); !open {
			return rows
		}
		depth = 1
	}
	for _, n := range t.need {
		rows = v.appendCheckRow(rows, u, l, n.c, n.name, depth, depth == 0)
	}
	if t.others.words == "" {
		return rows
	}
	return v.appendFoldRows(rows, u, gtx, l, m, &t.others, depth, false)
}

func (v *mergeBox) appendFoldRows(rows []layout.FlexChild, u *ShipView, gtx layout.Context, l checkList, m *checkTreeMemo, f *checkFold, depth int, byDefault bool) []layout.FlexChild {
	open := v.toggleFold(gtx, f.key, byDefault)
	click := v.link(f.key)
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.checkFoldRow(gtx, f, depth, open, click)
	}))
	if open {
		for _, n := range f.nodes {
			rows = v.appendNodeRows(rows, u, gtx, l, m, n, depth+1, f.top, false)
		}
	}
	return rows
}

func (v *mergeBox) appendNodeRows(rows []layout.FlexChild, u *ShipView, gtx layout.Context, l checkList, m *checkTreeMemo, n forge.CheckNode, depth int, top, byDefault bool) []layout.FlexChild {
	if n.Check != nil {
		return v.appendCheckRow(rows, u, l, n.Check, n.Name, depth, top)
	}
	rows, open := v.appendGroupRow(rows, u, gtx, l, m, n, depth, top, byDefault)
	if open {
		for _, ch := range n.Children {
			rows = v.appendNodeRows(rows, u, gtx, l, m, ch, depth+1, false, false)
		}
	}
	return rows
}

func (v *mergeBox) appendCheckRow(rows []layout.FlexChild, u *ShipView, l checkList, c *forge.Check, name string, depth int, top bool) []layout.FlexChild {
	return append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return v.checkRow(u, gtx, l, c, name, depth, top)
	}))
}

func (v *mergeBox) appendGroupRow(rows []layout.FlexChild, u *ShipView, gtx layout.Context, l checkList, m *checkTreeMemo, n forge.CheckNode, depth int, top, byDefault bool) ([]layout.FlexChild, bool) {
	key := l.key + ":node:" + n.Path
	open := v.toggleFold(gtx, key, byDefault)
	click := v.link(key)
	stage := m.stages && depth == 0
	return append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.checkGroupRow(gtx, l, n, m.leaves[n.Path], depth, top, open, stage, click)
	})), open
}

func checkLead(depth int) unit.Dp { return unit.Dp(depth+1) * checkTreeIndent }

func midAt(gtx layout.Context, x, h int, end bool, w layout.Widget) int {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	if end {
		x -= d.Size.X
	}
	at := op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	return d.Size.X
}

func (u *ShipView) checkMark(gtx layout.Context, outcome string) layout.Dimensions {
	switch outcome {
	case "SUCCESS":
		return kit.DrawStepMark(gtx, kit.StepDone, theme.IconInline)
	case "FAILURE":
		return kit.DrawStepMark(gtx, kit.StepFailed, theme.IconInline)
	case "PENDING":
		return u.ChecksIcon(gtx, u.Icons().CheckPending, theme.IconInline, theme.CheckPending)
	}
	return kit.DrawStepMark(gtx, kit.StepSkipped, theme.IconInline)
}

func (u *ShipView) checkName(gtx layout.Context, room int, name string) layout.Dimensions {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	m := op.Record(gtx.Ops)
	d := u.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout(gtx)
	call := m.Stop()
	if d.Size.X > room {
		gtx.Constraints.Max.X = max(room, 0)
		return u.MiddleCutLabel(gtx, theme.FontUI, theme.TextSize, theme.Text, name)
	}
	call.Add(gtx.Ops)
	return d
}

func (u *ShipView) checkTook(gtx layout.Context, h int, id, took string) {
	if took == "" {
		return
	}
	midAt(gtx, gtx.Constraints.Max.X, h, true, kit.LabelledBox(id, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, took).Layout))
}

func (u *ShipView) checkFoldRow(gtx layout.Context, f *checkFold, depth int, open bool, click *widget.Clickable) layout.Dimensions {
	return layout.Inset{Left: checkLead(depth)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.RingedFold(gtx, click, kit.Labelled(f.id, func(gtx layout.Context) layout.Dimensions {
			w, h := gtx.Constraints.Max.X, gtx.Dp(checkRowHeight)
			ink := kit.StateFill(theme.TextDim, theme.Text, theme.Text, u.Held(click, f.id), click.Hovered())
			x := u.checkChevron(gtx, 0, h, open, ink)
			u.checkTook(gtx, h, f.id+":time", f.took)
			lb := u.Label(theme.FontUI, theme.TextSize, ink, f.words)
			lb.MaxLines = 1
			gtx.Constraints.Max.X = max(w-x-gtx.Dp(checkTimeWidth), 0)
			midAt(gtx, x, h, false, lb.Layout)
			return layout.Dimensions{Size: image.Pt(w, h)}
		}))
	})
}

func (u *ShipView) checkChevron(gtx layout.Context, x, h int, open bool, ink color.NRGBA) int {
	ic := u.Icons().Collapsed
	if open {
		ic = u.Icons().Expanded
	}
	side := gtx.Dp(theme.IconInline)
	midAt(gtx, x+(side-gtx.Dp(theme.IconChevron))/2, h, false, func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, ic, theme.IconChevron, ink)
	})
	return x + side + gtx.Dp(theme.Pad)
}

func (v *mergeBox) checkRow(u *ShipView, gtx layout.Context, l checkList, c *forge.Check, name string, depth int, top bool) layout.Dimensions {
	rs := v.rowState(l, c)
	rs.u, rs.link = u, v.link(rs.linkKey)
	if rs.link.Clicked(gtx) {
		u.Pulls().OpenURL(c.URL)
	}
	rs.took = ""
	if !c.Manual {
		if rs.outcome == "PENDING" {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
		}
		rs.took = strings.TrimPrefix(CheckTime(gtx.Now, *c), "failed · ")
	}
	rs.workflow = ""
	if top {
		rs.workflow = c.Workflow
	}
	rs.name, rs.lead = name, checkLead(depth)
	rs.field, rs.refused = v.sendField(u, l, c, rs.outcome), v.ciRefusal(rs)
	return u.Area(rs.rowID, rs.framed)(gtx)
}

func (v *mergeBox) checkRowBody(gtx layout.Context, rs *checkRowState) layout.Dimensions {
	u, c, lead := rs.u, rs.c, gtx.Dp(rs.lead)
	width := gtx.Constraints.Max.X
	gtx.Constraints = layout.Constraints{Max: image.Pt(width-lead, gtx.Constraints.Max.Y)}
	defer op.Offset(image.Pt(lead, 0)).Push(gtx.Ops).Pop()
	why := c.Why != "" && rs.outcome == "FAILURE"
	under := needsYou(rs.outcome) && !c.Manual && gtx.Constraints.Max.X < gtx.Dp(checkNarrow)
	h, y := gtx.Dp(checkRowHeight), 0
	if why || under {
		h, y = gtx.Dp(checkWhyHeight), gtx.Dp(checkWhyPad)
	}
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	v.checkRowLine(gtx, rs, h, !under)
	at.Pop()
	y += h
	x := gtx.Dp(checkTreeIndent)
	gtx.Constraints.Max.X -= x
	below := func(w layout.Widget) {
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		y += w(gtx).Size.Y
		at.Pop()
	}
	if why {
		below(kit.LabelledBox(rs.whyID, func(gtx layout.Context) layout.Dimensions {
			lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Why)
			lb.MaxLines = 2
			return lb.Layout(gtx)
		}))
	}
	if under {
		if why {
			y += gtx.Dp(checkWhyPad)
		}
		below(rs.actions)
	}
	if rs.refused != nil {
		below(rs.refused)
	}
	if rs.field != nil {
		y += gtx.Dp(theme.Pad)
		below(rs.field)
		y += gtx.Dp(theme.Pad)
	}
	if why || under {
		y += gtx.Dp(checkWhyPad)
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

type prCheckSend struct {
	wt     core.Worktree
	ok     bool
	agent  core.ID
	number int
	title  string
}

func (u *ShipView) prCheckSendOf(wt core.Worktree, d forge.Detail) prCheckSend {
	if !d.PR.Open() {
		return prCheckSend{}
	}
	w, ok := wt, wt.Branch == d.PR.HeadRef
	if !ok {
		w, ok = u.worktreeFor(d.PR.HeadRef)
	}
	if !ok {
		return prCheckSend{}
	}
	s := prCheckSend{wt: w, ok: true, number: d.PR.Number, title: d.PR.Title}
	if ag, ok := u.shipAgentOf(w.ID); ok {
		s.agent = ag.ID
	}
	return s
}

func (v *mergeBox) sendField(u *ShipView, l checkList, c *forge.Check, outcome string) layout.Widget {
	if l.key != prCheckList.key || outcome != "FAILURE" || !v.sendTo.ok {
		return nil
	}
	ps, ok := u.PrSends()[v.sendTo.wt.ID]
	if !ok || !ps.Open || !ps.From.One || ps.From.Number != v.sendTo.number || len(ps.From.Failed) != 1 || ps.From.Failed[0] != c.Name {
		return nil
	}
	wt := v.sendTo.wt
	return func(gtx layout.Context) layout.Dimensions { return u.PrSendBody(gtx, wt, ps, true) }
}

func (v *mergeBox) checkRowLine(gtx layout.Context, rs *checkRowState, h int, actions bool) {
	u, c := rs.u, rs.c
	gap := gtx.Dp(theme.Pad)
	right := gtx.Constraints.Max.X
	if !c.Manual {
		u.checkTook(gtx, h, rs.timeID, rs.took)
		right -= gtx.Dp(checkTimeWidth)
	}
	if actions {
		if w := midAt(gtx, right, h, true, rs.actions); w > 0 {
			right -= w + gap
		}
	}
	midAt(gtx, 0, h, false, func(gtx layout.Context) layout.Dimensions {
		if c.Manual {
			return u.ChecksIcon(gtx, u.Icons().Todo, theme.IconInline, theme.TextDim)
		}
		return u.checkMark(gtx, rs.outcome)
	})
	x := gtx.Dp(checkTreeIndent)
	required := 0
	if c.Required {
		m := op.Record(gtx.Ops)
		required = gap + midAt(gtx, 0, h, false, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Required").Layout)
		say := m.Stop()
		x += midAt(gtx, x, h, false, func(gtx layout.Context) layout.Dimensions {
			return u.checkName(gtx, right-x-required, rs.shown())
		})
		at := op.Offset(image.Pt(x+gap, 0)).Push(gtx.Ops)
		say.Add(gtx.Ops)
		at.Pop()
		x += required
	} else {
		x += midAt(gtx, x, h, false, func(gtx layout.Context) layout.Dimensions { return u.checkName(gtx, right-x, rs.shown()) })
	}
	u.checkSummary(gtx, x+gap, right, h, rs.manualID, rs.about())
}

func (u *ShipView) checkSummary(gtx layout.Context, x, right, h int, id, words string) {
	if words == "" || right-x < gtx.Dp(checkTimeWidth) {
		return
	}
	gtx.Constraints.Max.X = right - x
	lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
	lb.MaxLines = 1
	if id == "" {
		midAt(gtx, x, h, false, lb.Layout)
		return
	}
	midAt(gtx, x, h, false, kit.LabelledBox(id, lb.Layout))
}

func shownCheckName(name, workflow string) string {
	if !strings.Contains(name, "${{") {
		return name
	}
	var parts []string
	for _, part := range strings.Split(name, " / ") {
		part = templateExpr.ReplaceAllString(part, "")
		part = strings.Join(strings.FieldsFunc(part, func(r rune) bool { return r == '/' }), "/")
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		if workflow != "" {
			return workflow + " job, not expanded"
		}
		return "a matrix job, not expanded"
	}
	return strings.Join(parts, " / ")
}

func NoWidget(layout.Context) layout.Dimensions { return layout.Dimensions{} }

func (v *mergeBox) sendLinkOf(u *ShipView, l checkList, c *forge.Check, outcome string) layout.Widget {
	if l.key != prCheckList.key || outcome != "FAILURE" || !v.sendTo.ok {
		return NoWidget
	}
	return func(gtx layout.Context) layout.Dimensions { return v.sendLink(u, gtx, l, c) }
}

func (v *mergeBox) sendLink(u *ShipView, gtx layout.Context, l checkList, c *forge.Check) layout.Dimensions {
	to := v.sendTo
	click := v.link(l.key + ":send:" + c.Name)
	if click.Clicked(gtx) {
		ps := u.PrSendOf(to.wt.ID)
		if ps.Open && ps.From.One && ps.From.Number == to.number && len(ps.From.Failed) == 1 && ps.From.Failed[0] == c.Name {
			ps.Open = false
		} else {
			u.OpenPRSend(to.wt.ID, "", uiview.PrSendFrom{Number: to.number, Title: to.title, Failed: []string{c.Name}, One: true})
		}
	}
	label := "Send to Agent…"
	if to.agent == "" {
		label = "Start claude on It…"
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, click, l.check+"-send:"+c.Name, label)
	})
}

func groupTime(now time.Time, leaves []forge.Check) string {
	var from, to time.Time
	running := false
	for _, c := range leaves {
		if c.Started.IsZero() {
			continue
		}
		if from.IsZero() || c.Started.Before(from) {
			from = c.Started
		}
		if forge.CheckOutcome(c) == "PENDING" {
			running = true
		}
		if c.Completed.After(to) {
			to = c.Completed
		}
	}
	if running {
		to = now
	}
	if from.IsZero() || !to.After(from) {
		return ""
	}
	return uiview.ShortDuration(to.Sub(from))
}

func sharedWorkflow(leaves []forge.Check) string {
	w := ""
	for i, c := range leaves {
		if i == 0 {
			w = c.Workflow
		} else if c.Workflow != w {
			return ""
		}
	}
	return w
}

func (u *ShipView) checkGroupRow(gtx layout.Context, l checkList, n forge.CheckNode, leaves []forge.Check, depth int, top, open, stage bool, click *widget.Clickable) layout.Dimensions {
	outcome := n.Outcome()
	if outcome == "PENDING" {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}
	summary := forge.GroupSummary(leaves)
	if stage {
		summary = stageSummary(leaves)
	}
	if top && !stage {
		if w := sharedWorkflow(leaves); w != "" {
			summary += " · " + w
		}
	}
	took := groupTime(gtx.Now, leaves)
	state := "closed"
	if open {
		state = "open"
	}
	label := l.check + "-group:" + n.Path + ":" + strings.ToLower(outcome) + ":" + state
	return layout.Inset{Left: checkLead(depth)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.RingedFold(gtx, click, kit.Labelled(label, func(gtx layout.Context) layout.Dimensions {
			w, h := gtx.Constraints.Max.X, gtx.Dp(checkRowHeight)
			ink := kit.StateFill(theme.TextDim, theme.Text, theme.Text, u.Held(click, label), click.Hovered())
			x := u.checkChevron(gtx, 0, h, open, ink)
			midAt(gtx, x, h, false, func(gtx layout.Context) layout.Dimensions { return u.checkMark(gtx, outcome) })
			x += gtx.Dp(checkTreeIndent)
			right := w - gtx.Dp(checkTimeWidth)
			x += midAt(gtx, x, h, false, func(gtx layout.Context) layout.Dimensions {
				return u.checkName(gtx, right-x, shownCheckName(n.Name, sharedWorkflow(leaves)))
			})
			u.checkSummary(gtx, x+gtx.Dp(theme.Pad), right, h, "", summary)
			u.checkTook(gtx, h, label+":time", took)
			return layout.Dimensions{Size: image.Pt(w, h)}
		}))
	})
}
