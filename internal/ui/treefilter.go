package ui

import (
	"cmp"
	"fmt"
	"image"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type treeFilter struct {
	ed                 widget.Editor
	open               bool
	focus, blur        bool
	selectAll          bool
	clear              widget.Clickable
	contents, gotoFile widget.Clickable
	project            *projectMatches
	text               string
	m                  *fuzzy.Filter
	hits               map[string][]int
	miss               map[string]bool
	hint, noun         string
}

func (u *UI) treeFilterFor(key string) *treeFilter {
	if u.treeFilters == nil {
		u.treeFilters = map[string]*treeFilter{}
	}
	f, ok := u.treeFilters[key]
	if !ok {
		f = &treeFilter{}
		f.ed.SingleLine, f.ed.Submit = true, true
		u.treeFilters[key] = f
	}
	return f
}

func (f *treeFilter) query() string { return strings.TrimSpace(f.ed.Text()) }

func (f *treeFilter) active() bool { return f != nil && f.open && f.query() != "" }

func (f *treeFilter) sync() {
	if t := f.ed.Text(); f.m == nil || t != f.text {
		f.text, f.m = t, fuzzy.NewFilter(t)
		f.hits, f.miss = map[string][]int{}, map[string]bool{}
	}
}

func (f *treeFilter) match(path string) bool {
	if !f.active() {
		return true
	}
	f.sync()
	if _, ok := f.hits[path]; ok {
		return true
	}
	if f.miss[path] {
		return false
	}
	pos, ok := f.m.Match(path)
	if ok {
		f.hits[path] = pos
	} else {
		f.miss[path] = true
	}
	return ok
}

func (f *treeFilter) marks(path, text string) []int {
	if !f.active() || !f.match(path) || !strings.HasSuffix(path, text) {
		return nil
	}
	off := len(path) - len(text)
	var out []int
	for _, p := range f.hits[path] {
		if p >= off {
			out = append(out, p-off)
		}
	}
	return out
}

func (f *treeFilter) show() {
	f.open, f.focus, f.selectAll = true, true, true
}

func (f *treeFilter) typeText(s string) {
	if !f.open {
		f.ed.SetText("")
	}
	f.open, f.focus = true, true
	f.ed.SetText(f.ed.Text() + s)
	n := f.ed.Len()
	f.ed.SetCaret(n, n)
}

func (f *treeFilter) close() {
	f.ed.SetText("")
	f.open, f.focus, f.selectAll = false, false, false
	f.blur = true
}

func (u *UI) focusedTreeFilter() (*treeFilter, string, bool) {
	switch u.focusArea {
	case areaCommit:
		if wt, ok := u.dockWorktree(); ok {
			return u.commitFilter(wt.ID), "commit", true
		}
	case areaPulls:
		if wt, ok := u.dockWorktree(); ok && u.prs.filesFrame == u.prs.frame {
			return u.pullsFilter(wt, u.prs.src), "pulls", true
		}
	case areaFiles:
		if _, _, wt, ok := u.activeWorktreeRow(); ok {
			return u.projectFilter("files", wt.ID), "files", true
		}
	case areaSpaces:
		if u.spacesSelFile == "" || isHiddenSel(u.spacesSelFile) {
			return u.namesFilter(), "spaces", true
		}
		if wt, ok := u.spacesFilterWorktree(); ok {
			return u.projectFilter("spaces", wt), "spaces", true
		}
	case areaAgents:
		return u.agentsFilter(), "agents", true
	case areaOverview:
		if !u.overviewInside() {
			return u.overviewFilter(), "overview", true
		}
	}
	return nil, "", false
}

func (u *UI) openTreeFilter(gtx layout.Context) {
	if f, _, ok := u.focusedTreeFilter(); ok {
		u.showFilesForFilter()
		f.show()
		return
	}
	if u.focusArea == areaPulls && u.prs.listFrame == u.prs.frame {
		gtx.Execute(key.FocusCmd{Tag: &u.prs.search})
		u.prs.search.SetCaret(u.prs.search.Len(), 0)
	}
}

func (u *UI) typeIntoTree(e key.Event) {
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
	if u.focusArea == areaOverview && u.vimOn() {
		return
	}
	if f, _, ok := u.focusedTreeFilter(); ok {
		u.showFilesForFilter()
		f.typeText(string(c))
	}
}

func (u *UI) spacesFilterWorktree() (core.ID, bool) {
	if wt, _, ok := strings.Cut(u.spacesSelFile, "\x00"); ok {
		return core.ID(wt), true
	}
	if u.state.ActiveWorktreeID == "" {
		return "", false
	}
	return u.state.ActiveWorktreeID, true
}

func (u *UI) showFilesForFilter() {
	if u.focusArea != areaSpaces || u.spacesSelFile == "" || isHiddenSel(u.spacesSelFile) {
		return
	}
	if wt, ok := u.spacesFilterWorktree(); ok && !u.filesOpen[wt] {
		u.toggleFiles(wt)
	}
}

func (u *UI) closeTreeFilter() bool {
	f := u.filterKeysPrev
	if f == nil || !f.open {
		return false
	}
	f.close()
	u.filterKeysPrev = nil
	return true
}

type treeFilterNav struct {
	step func(int)
	open func()
}

func (u *UI) treeFilterInput(gtx layout.Context, f *treeFilter, nav treeFilterNav) {
	if f.clear.Clicked(gtx) {
		f.close()
	}
	if f.blur {
		f.blur = false
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	}
	if !f.open {
		return
	}
	if f.focus {
		f.focus = false
		gtx.Execute(key.FocusCmd{Tag: &f.ed})
		if f.selectAll {
			f.selectAll = false
			f.ed.SetCaret(f.ed.Len(), 0)
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.ed, Name: key.NameUpArrow},
			key.Filter{Focus: &f.ed, Name: key.NameDownArrow},
			key.Filter{Focus: &f.ed, Name: key.NameReturn},
			key.Filter{Focus: &f.ed, Name: key.NameTab},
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
			nav.step(-1)
		case key.NameDownArrow:
			nav.step(1)
		case key.NameReturn:
			nav.open()
		case key.NameTab:
			gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		}
	}
	for {
		if _, ok := f.ed.Update(gtx); !ok {
			break
		}
	}
}

func (u *UI) layoutTreeFilter(gtx layout.Context, f *treeFilter, id string, area focusArea, count string, none bool) layout.Dimensions {
	if !f.open {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 2, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		focused := gtx.Source.Focused(&f.ed)
		if focused {
			u.filterKeys = f
		}
		border := theme.BorderLight
		if focused {
			border = theme.Accent
		}
		return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					c := theme.TextDim
					if focused {
						c = theme.Accent
					}
					return smallIconColour(gtx, u.icons.search, theme.IconInline, c)
				}),
				hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					u.textField(&f.ed, area)
					es := u.editor(&f.ed, cmp.Or(f.hint, "Filter files"))
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
					return u.area("field:tree-filter:"+id, es.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if count == "" {
						return layout.Dimensions{}
					}
					c := theme.TextDim
					if none {
						c = theme.Danger
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, labelledBox("tree-filter-count:"+id+":"+countID(count), u.label(theme.FontUI, theme.TextSizeSmall, c, count).Layout))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.tipWith(gtx, "tree-filter-clear:"+id, "Clear Filter", "Esc", tipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &f.clear, "btn:tree-filter-clear:"+id, u.icons.close, false, 18)
						})
					})
				}),
			)
		})
	})
}

func filterCount(shown, total int, many string) string {
	return fmt.Sprintf("%d of %d %s", shown, total, many)
}

func countID(s string) string {
	return s[:strings.LastIndexFunc(s, unicode.IsDigit)+1]
}

func countIDOf(s string, cut bool) string {
	if cut {
		return countID(s)
	}
	return s
}

func (u *UI) treeFilterFoot(gtx layout.Context, f *treeFilter, id string) layout.Dimensions {
	if !f.active() {
		return layout.Dimensions{}
	}
	if f.contents.Clicked(gtx) {
		setEditorText(&u.find.query, f.query())
		u.openFindInFiles()
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &f.contents, "tree-filter-contents:"+id, "Search contents "+u.hint(keymap.FindInFiles))
			}),
		)
	})
}

func (u *UI) treeFilterEmpty(gtx layout.Context, f *treeFilter, id string) layout.Dimensions {
	return layout.Inset{Top: theme.Pad * 2, Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.N.Layout(gtx, labelledBox("tree-filter-empty:"+id, u.label(theme.FontUI, theme.TextSize, theme.TextDim, fmt.Sprintf("No %s matches “%s”.", cmp.Or(f.noun, "file"), f.query())).Layout))
	})
}

func drawMarked(gtx layout.Context, l material.LabelStyle, marks []int) layout.Dimensions {
	if len(marks) == 0 {
		return l.Layout(gtx)
	}
	return markedLabel(l, marks)(gtx)
}

func markedLabel(l material.LabelStyle, marks []int) layout.Widget {
	if len(marks) == 0 {
		return l.Layout
	}
	type run struct {
		text string
		hit  bool
	}
	var runs []run
	in := map[int]bool{}
	for _, m := range marks {
		in[m] = true
	}
	start := 0
	for i := 0; i < len(l.Text); {
		_, size := utf8.DecodeRuneInString(l.Text[i:])
		if i > start && in[i] != in[start] {
			runs = append(runs, run{l.Text[start:i], in[start]})
			start = i
		}
		i += size
	}
	runs = append(runs, run{l.Text[start:], in[start]})
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(runs))
		for _, r := range runs {
			seg := l
			seg.Text = r.text
			if !r.hit {
				children = append(children, layout.Rigid(seg.Layout))
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						c := theme.StatusColor(core.Working)
						c.A = 0x60
						fillRoundRect(gtx, gtx.Constraints.Min, c, gtx.Dp(2))
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					seg.Layout,
				)
			}))
		}
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
}
