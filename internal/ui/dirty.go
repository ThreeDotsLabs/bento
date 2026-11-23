package ui

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type DirtySource interface {
	Dirty(wt core.ID) (core.Dirty, bool)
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

func (u *UI) DirtyLabel(wt core.ID) string {
	d, ok := u.DirtyOf(wt)
	if !ok {
		return ""
	}
	if u.state.Settings.Freshness.DirtyHideWorking && u.AgentWorking(wt) {
		return ""
	}
	return d.Label()
}

func (u *UI) dirtyCount(gtx layout.Context, id, text string) layout.Dimensions {
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "±"+text).Layout))
}

func (u *UI) DirtyCountTip(gtx layout.Context, id, text, sentence string) layout.Dimensions {
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TextTip(gtx, id, sentence, u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "±"+text).Layout))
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

func (u *UI) DirtyBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	text := u.DirtyLabel(wt.ID)
	if text == "" {
		return layout.Dimensions{}
	}
	dims := u.dirtyCount(gtx, "dirty:"+spaceName+"/"+wt.Branch, text)
	d, _ := u.DirtyOf(wt.ID)
	u.layoutDirtyHint(gtx, dims.Size, wt, d)
	return dims
}

func (u *UI) DirtyRollup(gtx layout.Context, sp core.Space) layout.Dimensions {
	n := 0
	for _, wt := range sp.Worktrees {
		if u.DirtyLabel(wt.ID) == "" {
			continue
		}
		d, _ := u.DirtyOf(wt.ID)
		n += d.Files
	}
	if n == 0 {
		return layout.Dimensions{}
	}
	return u.DirtyCountTip(gtx, "dirty-rollup:"+sp.Name, core.Dirty{Known: true, Files: n}.Label(), kit.Plural(n, "file", "files")+" not committed in "+sp.Name+"'s worktrees")
}

func (u *UI) layoutDirtyHint(gtx layout.Context, anchor image.Point, wt core.Worktree, d core.Dirty) {
	h := &u.dirtyHint
	if u.state.Settings.Freshness.DirtyHintDone || h.drawn || u.freshHint.drawn || u.Modal() != "" {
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
			wrapped("Hover the row for the list; right-click › Commit… to commit them. Untracked files count too.", theme.TextDim),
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
		return u.TooltipLines(gtx, []kit.TipLine{{Text: "Can't count uncommitted files", C: theme.Text}, {Text: uiview.FirstLineOf(d.Err), C: theme.TextDim}})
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
					return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("+%d −%d", added, deleted)).Layout)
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
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.StatusColor(core.Done), fmt.Sprintf("+%d", f.Added)).Layout),
				kit.Hspace(4),
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Danger, fmt.Sprintf("−%d", max(f.Deleted, 0))).Layout),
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
