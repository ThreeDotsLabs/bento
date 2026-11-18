package uiview

import (
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type TreeFilter struct {
	Ed                 widget.Editor
	Open               bool
	Focus, Blur        bool
	SelectAll          bool
	Clear              widget.Clickable
	Contents, GotoFile widget.Clickable
	Project            *ProjectMatches
	Text               string
	m                  *fuzzy.Filter
	hits               map[string][]int
	miss               map[string]bool
	Hint, Noun         string
}

func (f *TreeFilter) Query() string { return strings.TrimSpace(f.Ed.Text()) }

func (f *TreeFilter) Active() bool { return f != nil && f.Open && f.Query() != "" }

func (f *TreeFilter) Sync() {
	if t := f.Ed.Text(); f.m == nil || t != f.Text {
		f.Text, f.m = t, fuzzy.NewFilter(t)
		f.hits, f.miss = map[string][]int{}, map[string]bool{}
	}
}

func (f *TreeFilter) Match(path string) bool {
	if !f.Active() {
		return true
	}
	f.Sync()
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

func (f *TreeFilter) Marks(path, text string) []int {
	if !f.Active() || !f.Match(path) || !strings.HasSuffix(path, text) {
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

func (f *TreeFilter) Show() {
	f.Open, f.Focus, f.SelectAll = true, true, true
}

func (f *TreeFilter) TypeText(s string) {
	if !f.Open {
		f.Ed.SetText("")
	}
	f.Open, f.Focus = true, true
	f.Ed.SetText(f.Ed.Text() + s)
	n := f.Ed.Len()
	f.Ed.SetCaret(n, n)
}

func (f *TreeFilter) Close() {
	f.Ed.SetText("")
	f.Open, f.Focus, f.SelectAll = false, false, false
	f.Blur = true
}

type TreeFilterNav struct {
	Step func(int)
	Open func()
}

func FilterCount(shown, total int, many string) string {
	return fmt.Sprintf("%d of %d %s", shown, total, many)
}

func DrawMarked(gtx layout.Context, l material.LabelStyle, marks []int) layout.Dimensions {
	if len(marks) == 0 {
		return l.Layout(gtx)
	}
	return MarkedLabel(l, marks)(gtx)
}

func MarkedLabel(l material.LabelStyle, marks []int) layout.Widget {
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
						kit.FillRoundRect(gtx, gtx.Constraints.Min, c, gtx.Dp(2))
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
