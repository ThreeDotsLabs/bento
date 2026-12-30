package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type DirtySource interface {
	Dirty(wt core.ID) (core.Dirty, bool)
	DirtyKnown(wt core.ID) (core.Dirty, bool)
}

func (u *UI) SetDirtySource(s DirtySource) { u.dirty = s }

type dirtyHint struct {
	ok, settings widget.Clickable
	drawn        bool
}

const dirtyCardFiles = 3

func (u *UI) DirtyOf(wt core.ID) (core.Dirty, bool) {
	if u.dirty == nil || !u.state.Settings.Freshness.ShowsDirty() {
		return core.Dirty{}, false
	}
	return u.dirty.Dirty(wt)
}

func (u *UI) DirtyRead(wt core.ID) (core.Dirty, bool) {
	if u.dirty == nil {
		return core.Dirty{}, false
	}
	d, ok := u.dirty.Dirty(wt)
	return d, ok && d.Known && d.Err == ""
}

type lookedAt struct{ frame, focus uint64 }

func (u *UI) LookAgain(at string, wt core.ID, greyed bool) {
	at += ":" + string(wt)
	was := u.looked[at]
	if u.looked == nil {
		u.looked = map[string]lookedAt{}
	}
	u.looked[at] = lookedAt{u.frameN, u.focused}
	if !greyed || was.frame != 0 && was.frame+1 >= u.frameN && was.focus == u.focused {
		return
	}
	if s, ok := u.dirty.(interface{ LookAgain(wt core.ID) }); ok {
		s.LookAgain(wt)
	}
}

func (u *UI) DirtyLabel(wt core.ID) string {
	if _, down := u.state.RowNotReachedID(wt); down {
		return ""
	}
	d, ok := u.DirtyOf(wt)
	if !ok {
		return ""
	}
	if u.state.Settings.Freshness.DirtyHideWorking && u.AgentWorking(wt) {
		return ""
	}
	return d.Label()
}

func (u *UI) dirtyCount(gtx layout.Context, id string) layout.Dimensions {
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, u.MarkInk(theme.TextDim), "±").Layout))
}

func (u *UI) DirtyCountTip(gtx layout.Context, id, sentence string) layout.Dimensions {
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TextTip(gtx, id, sentence, u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "±").Layout))
	})
}

func plusMinus(gtx layout.Context, size unit.Dp) layout.Dimensions {
	s := gtx.Dp(size)
	t := max(1, s/9)
	arm := s * 7 / 11
	if (arm-t)%2 != 0 {
		arm--
	}
	gap := max(2*t, s/5)
	y := (s - (arm + gap + t)) / 2
	fillRects(gtx, []image.Rectangle{
		image.Rect(0, y+(arm-t)/2, arm, y+(arm+t)/2),
		image.Rect((arm-t)/2, y, (arm+t)/2, y+arm),
	}, theme.StatusColor(core.Done))
	fillRects(gtx, []image.Rectangle{
		image.Rect(0, y+arm+gap, arm, y+arm+gap+t),
	}, theme.Danger)
	return layout.Dimensions{Size: image.Pt(arm, s)}
}

func (u *UI) CountFailed(wt core.ID) (line, whole string) {
	d, failed := u.countFailed(wt)
	if !failed {
		return "", ""
	}
	return d.Line, d.Said()
}

func (u *UI) countFailed(wt core.ID) (core.Dirty, bool) {
	if w, ok := u.state.Worktree(wt); ok && u.onRemEnvRow(w) {
		return core.Dirty{}, false
	}
	return u.countFailedAny(wt)
}

func (u *UI) countFailedAny(wt core.ID) (core.Dirty, bool) {
	if u.dirty == nil || !u.state.Settings.Freshness.ShowsDirty() {
		return core.Dirty{}, false
	}
	if _, down := u.state.RowNotReachedID(wt); down {
		return core.Dirty{}, false
	}
	d, ok := u.dirty.DirtyKnown(wt)
	if !ok || d.Err == "" {
		return core.Dirty{}, false
	}
	if u.state.Settings.Freshness.DirtyHideWorking && u.AgentWorking(wt) {
		return core.Dirty{}, false
	}
	return d, true
}

const cantCount = "can't count"

const cantCountLeaves unit.Dp = 80

func (u *UI) dirtyFailed(gtx layout.Context, id string) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, cantCount).Layout))
	call := m.Stop()
	if gtx.Constraints.Max.X-dims.Size.X < gtx.Dp(cantCountLeaves) {
		return layout.Dimensions{}
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) onRemEnvRow(wt core.Worktree) bool {
	if u.state.RemEnvGone(wt) {
		return false
	}
	_, ok := u.state.RemEnv(wt.RemEnv)
	return ok
}

func (u *UI) RemEnvRowFailed(wt core.Worktree) string {
	if !u.onRemEnvRow(wt) {
		return ""
	}
	if _, down := u.state.RowNotReached(wt); down {
		return ""
	}
	if d, bad := u.countFailedAny(wt.ID); bad {
		return sentenceLines(d.Said())
	}
	if f, ok := u.FreshnessOf(wt.ID); ok && f.Known && f.Err != "" {
		return sentenceLines("Couldn't read how far it is from its base. " + f.Err)
	}
	return ""
}

func sentenceLines(s string) string {
	return strings.ReplaceAll(s, ". ", ".\n")
}

func (u *UI) DirtyBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	text := u.DirtyLabel(wt.ID)
	if text == "" {
		if _, failed := u.countFailed(wt.ID); failed {
			return u.dirtyFailed(gtx, "dirty-failed:"+spaceName+"/"+wt.Branch)
		}
		return layout.Dimensions{}
	}
	dims := u.dirtyCount(gtx, "dirty:"+spaceName+"/"+wt.Branch)
	d, _ := u.DirtyOf(wt.ID)
	u.layoutDirtyHint(gtx, dims.Size, wt, d)
	return dims
}

func (u *UI) DirtyRollup(gtx layout.Context, sp core.Space) layout.Dimensions {
	n, failed := 0, 0
	var first *core.Worktree
	var why string
	away := map[core.ID]int{}
	var awayOrder []core.ID
	var failedRemote []string
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if _, down := u.state.RowNotReached(*wt); down {
			if away[wt.RemEnv] == 0 {
				awayOrder = append(awayOrder, wt.RemEnv)
			}
			away[wt.RemEnv]++
			continue
		}
		if u.DirtyLabel(wt.ID) == "" && u.RemEnvRowFailed(*wt) != "" {
			failedRemote = append(failedRemote, wt.DisplayName())
			continue
		}
		if u.DirtyLabel(wt.ID) == "" {
			if d, bad := u.countFailed(wt.ID); bad {
				if failed == 0 {
					first, why = wt, d.Err
				}
				failed++
			}
			continue
		}
		d, _ := u.DirtyOf(wt.ID)
		n += d.Files
	}
	sum := func(gtx layout.Context) layout.Dimensions {
		if n == 0 {
			return layout.Dimensions{}
		}
		tip := kit.Plural(n, "file", "files") + " not committed in " + sp.Name + "'s worktrees"
		for _, id := range awayOrder {
			h, _ := u.state.RemEnv(id)
			tip += "\n" + core.NotCountedOnWords(away[id], h.Name)
		}
		if len(failedRemote) > 0 {
			tip += "\nNot counted: " + strings.Join(failedRemote, ", ") + ": the mark on its row says why"
		}
		return u.DirtyCountTip(gtx, "dirty-rollup:"+sp.Name, tip)
	}
	if failed == 0 {
		return sum(gtx)
	}
	tip := "Couldn't count uncommitted files in " + first.DisplayName() + ". " + why
	if failed > 1 {
		tip = fmt.Sprintf("Couldn't count uncommitted files in %d of %s's worktrees: the line under each one's row says why.", failed, sp.Name)
	}
	id := "dirty-rollup-failed:" + sp.Name
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(sum),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TextTip(gtx, id, tip, func(gtx layout.Context) layout.Dimensions { return u.dirtyFailed(gtx, id) })
		}),
	)
}

func (u *UI) layoutDirtyHint(gtx layout.Context, anchor image.Point, wt core.Worktree, d core.Dirty) {
	h := &u.dirtyHint
	if u.state.Settings.Freshness.DirtyHintDone || h.drawn || u.freshHint.drawn || u.Modal() != "" || u.turnBarComes(wt.ID) {
		return
	}
	if _, up := u.shipCardInFront(); up {
		return
	}
	h.drawn = true
	if h.ok.Clicked(gtx) {
		u.sink.Push(core.DismissDirtyHint{})
		return
	}
	if h.settings.Clicked(gtx) {
		u.sink.Push(core.DismissDirtyHint{})
		u.OpenSettingsOn(uiview.PageWorktrees, "dirty")
		return
	}
	head := fmt.Sprintf("%s in %s %s not committed.", kit.Plural(d.Files, "file", "files"), wt.DisplayName(), isAre(d.Files))
	wrapped := func(text string, c color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, c, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	u.TooltipBox(gtx, "dirty:hint", anchor, kit.TipRight, 300, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			wrapped(head, theme.Text),
			kit.Vspace(3),
			wrapped("Hover a row for changed files; right-click › Commit… to commit. Includes untracked files.", theme.TextDim),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &h.ok, "dirty-hint:ok", "Got it") }),
					kit.Hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &h.settings, "dirty-hint:settings", "Settings…")
					}),
				)
			}),
		)
	})
}

func (u *UI) turnBarComes(wt core.ID) bool {
	return slices.ContainsFunc(u.state.Agents, func(ag core.Agent) bool {
		return ag.WorktreeID == wt && (ag.InTurn() || !ag.TurnBarAt.IsZero())
	})
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func (u *UI) DirtyCardShown(wt core.ID) (core.Dirty, bool) {
	d, ok := u.DirtyOf(wt)
	return d, ok && (d.Files > 0 || d.Err != "")
}

func (u *UI) DirtyCard(gtx layout.Context, sp core.Space, wt core.Worktree, d core.Dirty, links *windowview.DirtyLinks) layout.Dimensions {
	id := sp.Name + "/" + wt.Branch
	files, loaded := u.dirtyFiles(wt.ID)
	if links.Commit.Clicked(gtx) {
		u.OpenCommitWindow(wt)
	}
	if links.Show.Clicked(gtx) {
		u.OpenCommitWindow(wt)
		if len(files) > 0 {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: files[0].Path, Open: true})
		}
	}
	if d.Err != "" {
		return u.TooltipLines(gtx, []kit.TipLine{{Text: "Can't count uncommitted files", C: theme.Text}, {Text: kit.CmpOr(said.Why(d.Err), d.Err), C: theme.TextDim}})
	}
	added, deleted := 0, 0
	for _, f := range files {
		added += max(f.Added, 0)
		deleted += max(f.Deleted, 0)
	}
	var facts []string
	if d.Untracked > 0 {
		facts = append(facts, fmt.Sprintf("%d untracked", d.Untracked))
	}
	_, hasAgent := u.WorktreeAgent(wt.ID)
	switch {
	case u.AgentWorking(wt.ID):
		facts = append(facts, "an agent is editing here")
	case !d.Oldest.IsZero():
		facts = append(facts, "oldest change "+age(u.now, d.Oldest)+" ago")
	}
	if !hasAgent {
		facts = append(facts, "no agent here")
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return plusMinus(gtx, 12)
				}),
				kit.Hspace(4),
				layout.Rigid(u.Area("dirty-card:"+id, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, kit.Plural(d.Files, "file", "files")+" not committed").Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !loaded || added+deleted == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, "+"+core.Thousands(added)+" −"+core.Thousands(deleted)).Layout)
				}),
			)
		}),
	}
	if len(facts) > 0 {
		children = append(children, kit.Vspace(3), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(facts, " · ")).Layout))
	}
	if u.MergedShown(wt.ID) {
		children = append(children, kit.Vspace(3), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, "Removing this worktree would delete them.").Layout))
	}
	if loaded && len(files) > 0 {
		children = append(children, kit.Vspace(theme.PadSmall))
		for i, f := range files {
			if i == dirtyCardFiles {
				break
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.dirtyFileLine(gtx, f) }))
		}
		if more := len(files) - dirtyCardFiles; more > 0 {
			children = append(children, kit.Vspace(2), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("and %d more, in the Commit window's order", more)).Layout))
		}
	}
	children = append(children, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &links.Commit, "dirty-commit:"+id, "Commit…")
			}),
			kit.Hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &links.Show, "dirty-show:"+id, "Show Changes")
			}),
		)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) dirtyFileLine(gtx layout.Context, f gitdiff.File) layout.Dimensions {
	letter, c := string(f.Kind), theme.Accent
	switch f.Kind {
	case gitdiff.Added, gitdiff.Untracked:
		letter, c = "A", theme.StatusColor(core.Done)
	case gitdiff.Deleted:
		c = theme.Danger
	case gitdiff.Renamed, gitdiff.Unmerged:
		c = theme.TextDim
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(12)
			return u.Label(theme.FontMono, theme.TextSizeSmall, c, letter).Layout(gtx)
		}),
		kit.Hspace(4),
		layout.Flexed(1, u.Area("dirty-file:"+f.Path, u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, tailPath(f.Path, 44)).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if f.Binary || f.Added < 0 {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.StatusColor(core.Done), "+"+core.Thousands(f.Added)).Layout),
				kit.Hspace(4),
				layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.Danger, "−"+core.Thousands(max(f.Deleted, 0))).Layout),
			)
		}),
	)
}

func tailPath(p string, n int) string {
	r := []rune(p)
	if len(r) <= n {
		return p
	}
	return "…" + string(r[len(r)-n+1:])
}

func (u *UI) dirtyFiles(wt core.ID) ([]gitdiff.File, bool) {
	if u.changes == nil {
		return nil, false
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return nil, false
	}
	files := append([]gitdiff.File(nil), ch.Files...)
	ins, ranked := u.changes.Insights(wt)
	if ranked {
		sortByImportance(files, ins.Scores)
	}
	return files, true
}

func sortByImportance(files []gitdiff.File, scores map[string]review.Score) {
	sort.SliceStable(files, func(i, j int) bool {
		a, b := scores[files[i].Path], scores[files[j].Path]
		if (a.Fold != "") != (b.Fold != "") {
			return a.Fold == ""
		}
		if a.Tier != b.Tier {
			return a.Tier < b.Tier
		}
		return a.Order() > b.Order()
	})
}

func (u *UI) OpenCommitWindow(wt core.Worktree) {
	u.sink.Push(core.OpenWorktree{ID: wt.ID})
	u.ShowToolWindow(uiview.TwCommit)
	u.focusArea = uiview.AreaCommit
}
