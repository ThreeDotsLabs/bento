package shipview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func linesFoldAction(folded bool) keymap.Action {
	if folded {
		return keymap.ShowChangedLines
	}
	return keymap.HideChangedLines
}

func (u *ShipView) LinesFoldItem() menus.MenuItem {
	folded := !u.State().Settings.ChangedLinesShown
	act := linesFoldAction(folded)
	return menus.MenuItem{Id: "changed-lines-fold", Label: LinesFoldLabel(folded), Hint: u.Hint(act), Of: act,
		Action: func() { u.Sink().Push(core.SetChangedLinesShown{Shown: folded}) }}
}

const (
	linesAbove      unit.Dp = 12
	linesWindowLeft unit.Dp = 12
)

func linesLine(gtx layout.Context, sentence, size layout.Widget) layout.Dimensions {
	mgtx := gtx
	mgtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	sd := sentence(mgtx)
	said := m.Stop()
	m = op.Record(gtx.Ops)
	zd := size(mgtx)
	sized := m.Stop()
	if zd.Size.X == 0 {
		said.Add(gtx.Ops)
		return sd
	}
	gap := gtx.Dp(theme.Pad)
	if sd.Size.X+gap+zd.Size.X <= gtx.Constraints.Max.X {
		h := max(sd.Size.Y, zd.Size.Y)
		at := op.Offset(image.Pt(0, (h-sd.Size.Y)/2)).Push(gtx.Ops)
		said.Add(gtx.Ops)
		at.Pop()
		at = op.Offset(image.Pt(sd.Size.X+gap, (h-zd.Size.Y)/2)).Push(gtx.Ops)
		sized.Add(gtx.Ops)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(sd.Size.X+gap+zd.Size.X, h)}
	}
	said.Add(gtx.Ops)
	y := sd.Size.Y + gtx.Dp(linesButtonUnder)
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	sized.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: image.Pt(max(sd.Size.X, zd.Size.X), y+zd.Size.Y)}
}

func LinesFilterOf(dir string) string { return "^" + dir }

func (u *ShipView) linesIn(id string, wt core.Worktree, src uiview.FileSource) LinesIn {
	in := u.linesFold(id, wt.ID)
	if f := u.PullsFilter(wt, src); f.Active() {
		in.On = f.Query()
	}
	return in
}

func (u *ShipView) linesFold(id string, wt core.ID) LinesIn {
	folded := !u.State().Settings.ChangedLinesShown
	in := LinesIn{ID: id, Folded: folded, FoldOf: linesFoldAction(folded), Still: u.MorphHost().ReduceMotion(), Order: u.SpaceLanguages(wt)}
	in.SetFolded = func(folded bool) {
		u.ShareClick(linesFoldAction(!folded))
		u.Sink().Push(core.SetChangedLinesShown{Shown: !folded})
	}
	return in
}

func (b *ChangedLines) under(u *ShipView, gtx layout.Context, top unit.Dp, in LinesIn) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := b.Layout(u, gtx, in)
	call := m.Stop()
	if d.Size.Y == 0 {
		return layout.Dimensions{}
	}
	t := gtx.Dp(top)
	defer op.Offset(image.Pt(0, t)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(d.Size.X, d.Size.Y+t)}
}

func (u *ShipView) filterTreeTo(wt core.Worktree, src uiview.FileSource, dir string) {
	f := u.PullsFilter(wt, src)
	f.Ed.SetText(LinesFilterOf(dir))
	f.Ed.SetCaret(f.Ed.Len(), f.Ed.Len())
	f.Open, f.Focus = true, true
}

func (u *ShipView) showPRFilesUnder(gtx layout.Context, wtID core.ID, number int, title, dir string) {
	wt, ok := u.WorktreeByID(wtID)
	if !ok {
		return
	}
	as := core.TabPR
	if pr, ok := u.Pulls().PRForBranch(wt.ID); ok && pr.Number == number {
		as = core.TabBranch
	}
	tab := wt.PR.Tab
	if tab == core.TabAuto || tab == core.TabPR && wt.PR.Other == 0 {
		tab = core.TabBranch
	}
	switch {
	case wt.PR.Number != number || tab != as:
		u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: number, Title: title, As: as, Quiet: true})
	case !wt.PR.Scope.All():
		u.Sink().Push(core.SetCommitScope{WorktreeID: wt.ID})
	}
	u.ShowToolWindow(uiview.TwPulls)
	u.FocusToolWindow(gtx, uiview.TwPulls)
	u.filterTreeTo(wt, uiview.FileSource{Number: number}, dir)
}

func (v *PullsView) changedLines(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) layout.Dimensions {
	ch, read := u.Branches().BranchChanges(wt.ID)
	ins, _ := u.Branches().BranchInsights(wt.ID)
	in := LinesIn{ID: "branch-lines", Figures: true, Bare: true, Still: u.MorphHost().ReduceMotion(), Order: u.SpaceLanguages(wt.ID)}
	in.Files, in.Scores, in.Read, in.Count = ch.Files, ins.Scores, read, info.Files
	in.Of = LinesOf{Worktree: wt.ID}
	if !read {
		in.Load = u.readLoad(wt.ID, "git is reading", "the branch", "load/branch")
	}
	left, right, width := gtx.Dp(linesWindowLeft), gtx.Dp(theme.Pad), gtx.Constraints.Max.X
	m := op.Record(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints.Max.X = max(width-left-right, 0)
	d := v.lines.Layout(u, bgtx, in)
	call := m.Stop()
	if d.Size.Y == 0 {
		return layout.Dimensions{}
	}
	at := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	y, line := d.Size.Y+gtx.Dp(theme.Pad), gtx.Dp(1)
	kit.FillRectAt(gtx, image.Rect(0, y, width, y+line), theme.Border)
	return layout.Dimensions{Size: image.Pt(width, y+line+gtx.Dp(theme.Pad))}
}

func (u *ShipView) shipLinesIn(f *PrForm, c *ShipCtx) bool {
	if c.Tab == "" {
		return false
	}
	r := u.shipRead(c)
	in := u.linesFold("ship-lines", c.Wt.ID)
	in.Read, in.Files, in.Scores, in.Gen, in.Counted = true, r.lines, r.lineScores, r.gen, true
	in.Of = LinesOf{Card: c.Card.ID}
	u.shipLinesSync(c.Card.ID)
	for i, gid := range r.lineGroups {
		ft := u.TreeFilterFor(shipStepFilterKey(c.Card.ID, gid))
		if !ft.Active() || i > 0 && ft.Query() != in.On {
			in.On = ""
			break
		}
		in.On = ft.Query()
	}
	card := c.Card.ID
	in.Open = func(_ layout.Context, dir string) {
		for _, gid := range r.lineGroups {
			ft := u.TreeFilterFor(shipStepFilterKey(card, gid))
			ft.Ed.SetText(LinesFilterOf(dir))
			ft.Ed.SetCaret(ft.Ed.Len(), ft.Ed.Len())
			ft.Open = true
		}
		st := u.ShipOf(card)
		st.linesFilled, st.linesSteps = LinesFilterOf(dir), st.linesSteps[:0]
		for _, gid := range r.lineGroups {
			st.linesSteps = append(st.linesSteps, shipStepFilterKey(card, gid))
		}
		if sc := u.ShipChangesOf(uiview.HomeShip); sc.Card == card {
			sc.StepSel = ""
		}
	}
	f.Ship.page.in = in
	return true
}

func (u *ShipView) shipLinesSync(card core.ID) {
	st, ok := u.Ships[card]
	if !ok || st.linesFilled == "" {
		return
	}
	cleared := false
	for _, key := range st.linesSteps {
		if !u.TreeFilterFor(key).Active() {
			cleared = true
		}
	}
	if !cleared {
		return
	}
	for _, key := range st.linesSteps {
		if ft := u.TreeFilterFor(key); ft.Active() && ft.Query() == st.linesFilled {
			ft.Close()
		}
	}
	st.linesFilled, st.linesSteps = "", st.linesSteps[:0]
}

func (v *PrTabView) Lines() *ChangedLines { return &v.lines }
