package findview

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func rowLabel(id string, several bool, wtName string, m grep.Match) string {
	if several {
		return fmt.Sprintf("%s:%s › %s:%d", id, wtName, m.Path, m.Line)
	}
	return fmt.Sprintf("%s:%s:%d", id, m.Path, m.Line)
}

func (u *FindView) flatRow(gtx layout.Context, s *Search, i int, row resultRow, c *widget.Clickable) layout.Dimensions {
	m := s.List.matches[row.match]
	several := s.several()
	name := u.name(m.Worktree)
	sel := i == s.List.sel
	return u.ClickRowKeyed(gtx, c, rowLabel(s.id, several, name, m), sel, theme.Popup, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(sel).Add(gtx.Ops)
		return layout.Inset{Left: 14, Right: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			most := gtx.Constraints.Max.X * 2 / 5
			wt := ""
			if several {
				wt = name
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.matchLine(gtx, m)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.pathLabel(gtx, wt, s.underFolder(path.Dir(m.Path)), path.Base(m.Path), "", most)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(44)
					return layout.E.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), fmt.Sprint(m.Line)).Layout)
				}),
			)
		})
	})
}

func (s *Search) underFolder(dir string) string {
	if len(s.lastQ.Dirs) != 1 {
		return dir
	}
	in := strings.Trim(s.lastQ.Dirs[0], "/")
	if dir == in {
		return ""
	}
	return strings.TrimPrefix(dir, in+"/")
}

func (u *FindView) fileRow(gtx layout.Context, s *Search, i int, row resultRow, c *widget.Clickable) layout.Dimensions {
	g := s.List.groups[row.group]
	several := s.several()
	label := s.id + ":file:" + g.path
	if several {
		label = s.id + ":file:" + u.name(g.wt) + " › " + g.path
	}
	gone := u.fileGone(s, g.wt, g.path)
	return u.ClickRow(gtx, c, label, false, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad + 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ic := u.Icons().Expanded
			if s.List.folded[g.key()] {
				ic = u.Icons().Collapsed
			}
			wt := ""
			if several {
				wt = u.name(g.wt)
			}
			ink := theme.Text
			if gone {
				ink = theme.TextFaint
			}
			right := s.counted(g.n)
			rightInk := theme.TextDim
			switch {
			case g.wt != "" && !u.worktreeThere(core.ID(g.wt)):
				right, rightInk = u.name(g.wt)+" was removed", warnInk()
			case gone:
				right, rightInk = path.Base(g.path)+" was deleted", warnInk()
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.FileIcon(s.id+":icon:"+g.path, g.path, theme.IconInline)),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, path.Base(g.path)).Layout),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					dir := path.Dir(g.path)
					if dir == "." {
						dir = ""
					}
					return u.pathLabel(gtx, wt, dir, "", "", gtx.Constraints.Max.X)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(kit.LabelledBox(s.id+":count:"+g.path, u.Label(theme.FontUI, theme.TextSizeSmall, rightInk, right).Layout)),
			)
		})
	})
}

func (u *FindView) hitRow(gtx layout.Context, s *Search, i int, row resultRow, c *widget.Clickable) layout.Dimensions {
	m := s.List.matches[row.match]
	gone := u.fileGone(s, m.Worktree, m.Path)
	focused := u.FocusArea() == uiview.AreaFind
	return u.TreeRowFillAt(gtx, c, rowLabel(s.id, s.several(), u.name(m.Worktree), m), i == s.List.sel, false, focused, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.Indent, Right: theme.Pad + 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(44)
					return u.Label(theme.FontMono, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextFaint), fmt.Sprint(m.Line)).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if s.problems() && row.match < len(s.severity) {
						return u.problemLine(gtx, m, s.severity[row.match])
					}
					return u.matchLine(gtx, m)
				}),
			}
			if gone {
				children[1] = layout.Flexed(1, u.Label(theme.FontMono, theme.TextSizeMono, kit.RowInk(gtx, theme.TextFaint), strings.TrimLeft(m.Text, " \t")).Layout)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *FindView) problemLine(gtx layout.Context, m grep.Match, s lang.Severity) layout.Dimensions {
	ink := theme.Caution
	if s == lang.Error {
		ink = theme.Danger
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, ink), s.String()).Layout(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, theme.Text), m.Text)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
	)
}

func (u *FindView) pathLabel(gtx layout.Context, wt, dir, name, line string, most int) layout.Dimensions {
	rest := func(dir string) string {
		var b strings.Builder
		if dir != "" && dir != "." {
			b.WriteString(dir)
			if name != "" {
				b.WriteString("/")
			}
		}
		b.WriteString(name)
		if line != "" {
			b.WriteString(" ")
			b.WriteString(line)
		}
		return b.String()
	}
	leadW := 0
	if wt != "" {
		leadW = u.widthOf(gtx, theme.FontUI, theme.TextSizeSmall, wt) + u.textWidth(gtx, " › ")
	}
	text := rest(dir)
	if leadW+u.textWidth(gtx, text) > most && dir != "" && dir != "." {
		parts := strings.Split(dir, "/")
		for k := 1; k <= len(parts); k++ {
			cut := "…"
			if k < len(parts) {
				cut = "…/" + strings.Join(parts[k:], "/")
			}
			text = rest(cut)
			if leadW+u.textWidth(gtx, text) <= most {
				break
			}
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if wt == "" {
				return layout.Dimensions{}
			}
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, wt).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s := text
			if wt != "" && text != "" {
				s = " › " + text
			}
			if s == "" {
				return layout.Dimensions{}
			}
			return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, s).Layout(gtx)
		}),
	)
}

func (u *FindView) textWidth(gtx layout.Context, s string) int {
	return u.widthOf(gtx, theme.FontMono, theme.TextSizeSmall, s)
}

func (u *FindView) widthOf(gtx layout.Context, f font.Font, size unit.Sp, s string) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	g.Constraints.Max.X = 1 << 20
	d := u.Label(f, size, theme.TextDim, s).Layout(g)
	m.Stop()
	return d.Size.X
}

func (u *FindView) fileGone(s *Search, wt, p string) bool {
	if wt != "" && !u.worktreeThere(core.ID(wt)) {
		return true
	}
	if _, ok := u.State().FileDeleted(core.ID(wt), p); ok {
		return true
	}
	if s.usages != "" {
		return false
	}
	if src := u.EditorSrc(); src != nil {
		if paths, _, ok := src.FileList(core.ID(wt)); ok {
			_, found := slices.BinarySearch(paths, p)
			return !found
		}
	}
	return false
}
