package ui

import (
	"fmt"
	"slices"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) clearMultiSelection() bool {
	switch u.focusArea {
	case uiview.AreaCommit:
		return u.Commit.Sel.Clear()
	case uiview.AreaPulls, uiview.AreaBranch:
		return u.Review().Sel.Clear()
	case uiview.AreaSpaces:
		had := u.SpacesSel.Active(uiview.SpacesSelOwner)
		u.DropSpacesSelection()
		return had
	case uiview.AreaAgents:
		had := u.AgentsSel.Active(windowview.AgentsSelOwner)
		u.DropAgentsSelection()
		return had
	}
	return false
}

func (u *UI) TreeRowFill(gtx layout.Context, c *widget.Clickable, id string, lead, multi bool, area uiview.FocusArea, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.TreeRowQuiet(gtx, c, id, lead, multi, area, kit.Colour{}, height, content)
}

func (u *UI) TreeRowQuiet(gtx layout.Context, c *widget.Clickable, id string, lead, multi bool, area uiview.FocusArea, quiet kit.Colour, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.TreeRowQuietAt(gtx, c, id, lead, multi, u.focusArea == area, quiet, height, content)
}

func (u *UI) MarkMany(wt core.Worktree, targets []uiview.MarkTarget, on bool) {
	listed := map[string]bool{}
	cmd := core.SetMarks{WorktreeID: wt.ID}
	files := 0
	list := func(key string) {
		if !listed[key] {
			listed[key] = true
			cmd.Paths = append(cmd.Paths, key)
		}
	}
	for _, t := range targets {
		if listed[t.Key] {
			continue
		}
		files++
		list(t.Key)
		if on {
			hunks := u.DiffPaneHere().HunksFor(wt.ID, t.Key)
			cmd.Marks = append(cmd.Marks, core.ReviewMark{Path: t.Key, Hash: t.Hash, Hunks: hunks, Content: t.Content})
			for _, m := range u.sameDiffMarks(wt, t) {
				if !listed[m.Path] {
					list(m.Path)
					m.Hunks = hunks
					cmd.Marks = append(cmd.Marks, m)
				}
			}
			continue
		}
		for _, k := range slices.Concat(t.Also, sameDiffKeys(wt, t)) {
			list(k)
		}
	}
	if files == 0 {
		return
	}
	if on {
		u.CountUse(func(c *reportpb.Usage) { c.Review.FileMarkedReviewed += uint32(files) })
	}
	if len(cmd.Paths) == 1 {
		t := targets[0]
		mr := core.MarkReviewed{WorktreeID: wt.ID, Path: t.Key, Hash: t.Hash, On: on, Content: t.Content}
		if on {
			mr.Hunks = u.DiffPaneHere().HunksFor(wt.ID, t.Key)
		}
		u.sink.Push(mr)
		return
	}
	undo := core.SetMarks{WorktreeID: wt.ID, Paths: cmd.Paths}
	for _, m := range wt.Review.Marks {
		if listed[m.Path] {
			undo.Marks = append(undo.Marks, m)
		}
	}
	u.sink.Push(cmd)
	if files < 2 {
		return
	}
	what := "reviewed"
	if !on {
		what = "not reviewed"
	}
	u.sink.Push(core.AddNotice{Notice: core.Notice{
		Title:     fmt.Sprintf("Marked %s as %s", kit.Plural(files, "file", "files"), what),
		Info:      true,
		Open:      undo,
		OpenLabel: "Undo",
	}})
}

func (u *UI) HeaderEye(gtx layout.Context, c *widget.Clickable, id string, state uiview.MarkState, hovered bool) layout.Dimensions {
	colour := theme.TextFaint
	switch {
	case state == uiview.MarksAll:
		colour = theme.StatusColor(core.Done)
	case state == uiview.MarksSome || hovered:
		colour = theme.TextDim
	}
	return u.Ringed(gtx, c, kit.ButtonRadius(gtx)/2, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id+state.Suffix(), func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.icons.Eye, theme.IconInline, colour)
		}))
	})
}
