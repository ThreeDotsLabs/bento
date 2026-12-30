package ui

import (
	"image/color"
	"path"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) searchEntry(it search.SearchItem, words []*fuzzy.Filter) uiview.SwitcherEntry {
	e := uiview.SwitcherEntry{Id: it.Id, Label: it.Title, Detail: it.Detail, End: it.Keys}
	switch it.Kind {
	case search.SearchTab:
		if c, ok := it.Cmd.(core.SelectTab); ok {
			if sp, wt, t, ok := u.tabPlace(c.ID); ok {
				e = u.tabEntry(sp, wt, t)
			}
		}
	case search.SearchAgent:
		e.Detail = "agent · " + it.Detail
		id := core.ID(strings.TrimPrefix(it.Id, "set:agent:"))
		if c, ok := it.Cmd.(core.FocusAgent); ok {
			id = c.ID
		}
		if ag, ok := u.state.Agent(id); ok {
			e.Dot, e.Status = true, u.state.AgentStatus(&ag)
			if _, _, pane, ok := u.state.Pane(ag.PaneID); ok {
				e.Tile = &uiview.TabTile{Agent: u.tabAgentKind(pane)}
			}
		}
	case search.SearchWorktree:
		e.Detail = "worktree · " + it.Detail
		g := u.branchGlyph()
		e.Glyph = &g
	case search.SearchSpace:
		e.Detail = "space · " + it.Detail
		if c, ok := it.Cmd.(core.SelectSpace); ok {
			if sp, ok := u.state.Space(c.ID); ok {
				e.Dot, e.Status, e.NoAgent = true, u.state.SpaceStatus(sp.ID), len(sp.Worktrees) == 0
			}
		}
	case search.SearchCommit:
		g := uiview.TabGlyph{Name: "commit", Icon: u.icons.Commit, Colour: theme.TextDim}
		e.Glyph = &g
	case search.SearchFile:
		e.Path, e.Detail = it.Title, ""
	case search.SearchAsk:
		e.Strip = func(_ *kit.IconSet, gtx layout.Context, c kit.Colour) layout.Dimensions {
			return kit.ConciergeMark(gtx, gtx.Constraints.Max.X, c)
		}
	}
	if how, ok := strings.CutPrefix(it.Id, "menu:bell:mute-"); ok && how != "settings" && how != "state" {
		e.Label, e.Detail = "Mute Notifications "+strings.ToLower(it.Title[:1])+it.Title[1:], ""
	}
	if it.Off {
		e.Dim = true
	}
	if it.Ticked {
		e.Strip = func(icons *kit.IconSet, gtx layout.Context, c color.NRGBA) layout.Dimensions {
			return kit.SmallIconColour(gtx, icons.Tick, theme.IconInline, theme.Accent)
		}
	}
	e.LabelMarks, e.DetailMarks = searchMarks(words, e)
	return e
}

func searchMarks(words []*fuzzy.Filter, e uiview.SwitcherEntry) (label, detail []int) {
	name := e.Label
	if e.Path != "" {
		name = e.Path
	}
	for _, w := range words {
		l, d := windowview.InOneWord(w, name), windowview.InOneWord(w, e.Detail)
		if len(l)+len(d) == 0 {
			return nil, nil
		}
		label, detail = append(label, l...), append(detail, d...)
	}
	return label, detail
}

func queryWords(query string) []*fuzzy.Filter {
	var words []*fuzzy.Filter
	for _, w := range strings.Fields(query) {
		words = append(words, fuzzy.NewFilter(w))
	}
	return words
}

func (u *UI) tabPlace(id core.ID) (core.Space, core.Worktree, core.Tab, bool) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == id {
					return sp, wt, t, true
				}
			}
		}
	}
	return core.Space{}, core.Worktree{}, core.Tab{}, false
}

func (u *UI) fileName(id, p string, marks []int) layout.Widget {
	dir, base := path.Split(p)
	var dirMarks, baseMarks []int
	for _, m := range marks {
		if m < len(dir) {
			dirMarks = append(dirMarks, m)
		} else {
			baseMarks = append(baseMarks, m-len(dir))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("mono:"+id, uiview.MarkedLabel(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, base), baseMarks))),
			kit.Hspace(theme.Pad),
			layout.Rigid(uiview.MarkedLabel(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, dir), dirMarks)),
		)
	}
}
