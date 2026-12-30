package uiview

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type GetsCol struct {
	Head, Title string
	Items       []GetsItem
}

type GetsItem struct {
	ID, Text, Why string
	Caution       bool
	New, Gone     bool
}

func GetsItems(prefix string, items []spacesettings.TldrItem, mark func(spacesettings.TldrItem) bool) []GetsItem {
	out := make([]GetsItem, 0, len(items))
	for _, it := range items {
		out = append(out, GetsItem{ID: prefix + it.Text, Text: it.Text, Why: it.Why, Caution: mark != nil && mark(it)})
	}
	return out
}

const getsNarrow unit.Dp = 460

func GetsColumns(k *kit.Kit, gtx layout.Context, cols []GetsCol, greyed bool) layout.Dimensions {
	narrow := gtx.Constraints.Max.X < gtx.Dp(getsNarrow)
	children := make([]layout.FlexChild, 0, 2*len(cols))
	for i, c := range cols {
		w := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return getsColumn(k, gtx, c, greyed)
		}
		if narrow {
			if i > 0 {
				children = append(children, kit.Vspace(8))
			}
			children = append(children, layout.Rigid(w))
			continue
		}
		if i > 0 {
			children = append(children, kit.Hspace(24))
		}
		children = append(children, layout.Flexed(1, w))
	}
	if narrow {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, children...)
}

func getsColumn(k *kit.Kit, gtx layout.Context, c GetsCol, greyed bool) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(k.Area(c.Head, k.Label(theme.FontUIBold, theme.TextSize, theme.Text, c.Title).Layout)),
		kit.Vspace(6),
	}
	if len(c.Items) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return afterGetsMark(gtx, nil, k.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Nothing").Layout)
		}))
	}
	for _, it := range c.Items {
		children = append(children, layout.Rigid(k.Area(it.ID, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return getsItem(k, gtx, it, greyed) })
		})))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const (
	getsMark            = kit.CautionSizeSmall + 2
	getsMarkGap         = unit.Dp(6)
	getsLine    unit.Dp = 16
	getsDot     unit.Dp = 4
)

func afterGetsMark(gtx layout.Context, mark, w layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(getsMark), gtx.Dp(getsLine)))
			if mark == nil {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return layout.Center.Layout(gtx, mark)
		}),
		kit.Hspace(getsMarkGap),
		layout.Flexed(1, w),
	)
}

func getsPlainMark(gtx layout.Context) layout.Dimensions {
	return FilledDot(gtx, theme.TextFaint, gtx.Dp(getsDot))
}

func getsItem(k *kit.Kit, gtx layout.Context, it GetsItem, greyed bool) layout.Dimensions {
	ink := theme.Text
	if greyed || it.Gone {
		ink = theme.TextDim
	}
	f := theme.FontUI
	if it.New {
		f = theme.FontUIMedium
	}
	words := func(gtx layout.Context) layout.Dimensions {
		name := func(gtx layout.Context) layout.Dimensions {
			l := k.Label(f, theme.TextSize, ink, it.Text)
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return l.Layout(gtx)
		}
		why := whySentences(it.Why)
		switch {
		case it.New && why != "":
			why = "New. " + why
		case it.New:
			why = "New"
		case it.Gone:
			why = "No longer"
		}
		if why == "" {
			return name(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name), layout.Rigid(k.NoteColour(why, theme.TextDim)))
	}
	mark := layout.Widget(getsPlainMark)
	if it.Caution {
		mark = func(gtx layout.Context) layout.Dimensions { return k.Caution(gtx, it.ID, kit.CautionSizeSmall) }
	}
	return afterGetsMark(gtx, mark, words)
}

func whySentences(why string) string {
	if why == "" {
		return ""
	}
	parts := strings.Split(why, " · ")
	for i, p := range parts {
		parts[i] = UpperFirst(p)
	}
	return strings.Join(parts, ". ")
}
