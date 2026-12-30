package ui

import (
	"cmp"
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) TreeFilterFor(key string) *uiview.TreeFilter {
	if u.treeFilters == nil {
		u.treeFilters = map[string]*uiview.TreeFilter{}
	}
	f, ok := u.treeFilters[key]
	if !ok {
		f = &uiview.TreeFilter{}
		f.Ed.SingleLine, f.Ed.Submit = true, true
		u.treeFilters[key] = f
	}
	return f
}

func (u *UI) focusedTreeFilter() (*uiview.TreeFilter, string, bool) {
	switch u.focusArea {
	case uiview.AreaCommit:
		if wt, ok := u.DockWorktree(); ok {
			return u.CommitFilter(wt.ID), "commit", true
		}
	case uiview.AreaPulls, uiview.AreaBranch:
		if v := u.Review(); v.FilesFrame == v.Frame {
			if wt, ok := u.DockWorktree(); ok {
				return u.PullsFilter(wt, v.Src), v.FilterID(), true
			}
		}
	case uiview.AreaFiles:
		if _, _, wt, ok := u.activeWorktreeRow(); ok {
			return u.projectFilter("files", wt.ID), "files", true
		}
	case uiview.AreaSpaces:
		if u.SpacesSelFile == "" || windowview.IsHiddenSel(u.SpacesSelFile) {
			return u.NamesFilter(), "spaces", true
		}
		if wt, ok := u.spacesFilterWorktree(); ok {
			return u.projectFilter("spaces", wt), "spaces", true
		}
	case uiview.AreaAgents:
		return u.AgentsFilter(), "agents", true
	case uiview.AreaOverview:
		if !u.OverviewInside() {
			return u.OverviewFilter(), "overview", true
		}
	}
	return nil, "", false
}

func (u *UI) openTreeFilter(gtx layout.Context) {
	if f, _, ok := u.focusedTreeFilter(); ok {
		u.showFilesForFilter()
		f.Show()
		return
	}
	if u.focusArea == uiview.AreaPulls && u.Prs.ListFrame == u.Prs.Frame {
		gtx.Execute(key.FocusCmd{Tag: &u.Prs.Search})
		u.Prs.Search.SetCaret(u.Prs.Search.Len(), 0)
	}
}

func (u *UI) typeIntoTree(gtx layout.Context, e key.Event) {
	if u.typesIntoAgent() {
		u.typeIntoAgent(agentText(e))
		return
	}
	if e.Modifiers&^key.ModShift != 0 || len(e.Name) != 1 {
		return
	}
	c := e.Name[0]
	switch {
	case c >= 'A' && c <= 'Z':
		if !e.Modifiers.Contain(key.ModShift) {
			c += 'a' - 'A'
		}
	case c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == '/':
	default:
		return
	}
	if u.focusArea == uiview.AreaOverview && u.VimOn() {
		return
	}
	if u.vimListHere() && (c < '0' || c > '9') {
		return
	}
	if f, _, ok := u.focusedTreeFilter(); ok {
		u.showFilesForFilter()
		f.TypeText(string(c))
	} else if u.pullsListKeys() {
		u.TypeIntoSearch(gtx, string(c))
	}
}

func (u *UI) pullsListKeys() bool {
	if u.focusArea != uiview.AreaPulls || !u.Prs.ListShown() {
		return false
	}
	_, ok := u.DockWorktree()
	return ok
}

func (u *UI) spacesFilterWorktree() (core.ID, bool) {
	if wt, _, ok := strings.Cut(u.SpacesSelFile, "\x00"); ok {
		return core.ID(wt), true
	}
	if u.state.ActiveWorktreeID == "" {
		return "", false
	}
	return u.state.ActiveWorktreeID, true
}

func (u *UI) showFilesForFilter() {
	if u.focusArea != uiview.AreaSpaces || u.SpacesSelFile == "" || windowview.IsHiddenSel(u.SpacesSelFile) {
		return
	}
	if wt, ok := u.spacesFilterWorktree(); ok && !u.filesOpen[wt] {
		u.ToggleFiles(wt)
	}
}

func (u *UI) closeTreeFilter() bool {
	f := u.filterKeysPrev
	if f == nil || !f.Open {
		return false
	}
	f.Close()
	u.filterKeysPrev = nil
	return true
}

func (u *UI) TreeFilterInput(gtx layout.Context, f *uiview.TreeFilter, nav uiview.TreeFilterNav) {
	if f.Clear.Clicked(gtx) {
		f.Close()
	}
	if f.Blur {
		f.Blur = false
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	}
	if !f.Open {
		return
	}
	if f.Focus {
		f.Focus = false
		gtx.Execute(key.FocusCmd{Tag: &f.Ed})
		if f.SelectAll {
			f.SelectAll = false
			f.Ed.SetCaret(f.Ed.Len(), 0)
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.Ed, Name: key.NameUpArrow},
			key.Filter{Focus: &f.Ed, Name: key.NameDownArrow},
			key.Filter{Focus: &f.Ed, Name: key.NameReturn},
			key.Filter{Focus: &f.Ed, Name: key.NameTab},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameUpArrow:
			nav.Step(-1)
		case key.NameDownArrow:
			nav.Step(1)
		case key.NameReturn:
			nav.Open()
		case key.NameTab:
			gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		}
	}
	for {
		if _, ok := f.Ed.Update(gtx); !ok {
			break
		}
	}
}

func (u *UI) LayoutTreeFilter(gtx layout.Context, f *uiview.TreeFilter, id string, area uiview.FocusArea, count string, none bool) layout.Dimensions {
	if !f.Open {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 2, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		focused := gtx.Source.Focused(&f.Ed)
		if focused {
			u.filterKeys = f
		}
		border := theme.BorderLight
		if focused {
			border = theme.Accent
		}
		return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					c := theme.TextDim
					if focused {
						c = theme.Accent
					}
					return kit.SmallIconColour(gtx, u.icons.Search, theme.IconInline, c)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					u.TextField(&f.Ed, area)
					es := u.Editor(&f.Ed, cmp.Or(f.Hint, "Filter files"))
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:tree-filter:"+id, u.FieldEditor(es, kit.FieldCodeAsked))(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if count == "" {
						return layout.Dimensions{}
					}
					c := theme.TextDim
					if none {
						c = theme.Danger
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("tree-filter-count:"+id+":"+windowview.CountID(count), u.Label(theme.FontUI, theme.TextSizeSmall, c, count).Layout))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.TipWith(gtx, "tree-filter-clear:"+id, "Clear Filter", "Esc", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &f.Clear, "btn:tree-filter-clear:"+id, u.icons.Close, false, 18)
						})
					})
				}),
			)
		})
	})
}

func countIDOf(s string, cut bool) string {
	if cut {
		return windowview.CountID(s)
	}
	return s
}

func (u *UI) TreeFilterFoot(gtx layout.Context, f *uiview.TreeFilter, id string) layout.Dimensions {
	if !f.Active() {
		return layout.Dimensions{}
	}
	if f.Contents.Clicked(gtx) {
		u.ShareClick(keymap.FindInFiles)
		u.OpenFindInFilesFor(f.Query())
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, u.For(&f.Contents, keymap.FindInFiles), "tree-filter-contents:"+id, "Search contents "+u.Hint(keymap.FindInFiles))
			}),
		)
	})
}

func (u *UI) TreeFilterEmpty(gtx layout.Context, f *uiview.TreeFilter, id string) layout.Dimensions {
	return layout.Inset{Top: theme.Pad * 2, Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.N.Layout(gtx, kit.LabelledBox("tree-filter-empty:"+id, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, fmt.Sprintf("No %s matches “%s”.", cmp.Or(f.Noun, "file"), f.Query())).Layout))
	})
}
