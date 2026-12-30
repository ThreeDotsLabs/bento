package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const rowsByName = 6

func byKind(rows []uiview.ConfirmRow, first ...string) (out []uiview.ConfirmRow, folded bool) {
	if len(rows) <= rowsByName {
		return rows, false
	}
	at := map[string]int{}
	for _, r := range rows {
		key := r.What
		for _, c := range r.Cells {
			key += "\x00" + c.Text
		}
		i, seen := at[key]
		if !seen {
			i = len(out)
			at[key] = i
			cells := r.Cells
			if cells == nil {
				cells = []asksheet.Cell{}
			}
			out = append(out, uiview.ConfirmRow{Id: "kind:" + strconv.Itoa(i), Name: r.What, Prose: true, Cells: cells})
		}
		out[i].Names = append(out[i].Names, r.Name)
		out[i].Count = strconv.Itoa(len(out[i].Names))
	}
	if len(out) == len(rows) {
		return rows, false
	}
	rank := func(r uiview.ConfirmRow) int {
		if i := slices.Index(first, r.Name); i >= 0 {
			return i
		}
		return len(first)
	}
	slices.SortStableFunc(out, func(a, b uiview.ConfirmRow) int { return rank(a) - rank(b) })
	return out, true
}

func (d *dialogState) unfoldNames(id string) {
	if d.unfolded == nil {
		d.unfolded = map[string]bool{}
	}
	d.unfolded[id] = !d.unfolded[id]
}

func (u *UI) confirmNames(d *dialogState, row *asksheet.Row, rid string, r uiview.ConfirmRow) {
	link, open := d.rowLink(r.Id), d.unfolded[r.Id]
	switch {
	case r.What != "":
		row.Aside, row.AsideClick = "Show Names ›", link
		if open {
			row.Aside = "Hide Names"
		}
	case len(r.Names) == 1:
		row.Sub = r.Names[0]
		return
	case open:
		row.Sub, row.SubClick = "Hide Names", link
	default:
		row.SubField = func(gtx layout.Context) layout.Dimensions { return u.namesLine(gtx, link, rid, r.Names) }
	}
	if open {
		row.Below = func(gtx layout.Context) layout.Dimensions { return u.namesInColumns(gtx, rid, r.Names) }
	}
}

func (u *UI) namesLine(gtx layout.Context, link *widget.Clickable, rid string, names []string) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	words := func(text string) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
		l.MaxLines = 1
		return l.Layout
	}
	width := func(w layout.Widget) int {
		g := gtx
		g.Constraints.Max.X = 1 << 20
		rec := op.Record(gtx.Ops)
		dims := w(g)
		rec.Stop()
		return dims.Size.X
	}
	shown := min(3, len(names))
	if shown == len(names) && width(words(uiview.AndWords(names))) <= gtx.Constraints.Max.X {
		return u.Area(rid+":names", words(uiview.AndWords(names)))(gtx)
	}
	lead, more := "", fmt.Sprintf("Show all %d ›", len(names))
	for n := min(shown, len(names)-1); n > 0; n-- {
		l, m := strings.Join(names[:n], ", ")+" and ", fmt.Sprintf("%d more ›", len(names)-n)
		if width(words(l))+width(words(m)) <= gtx.Constraints.Max.X {
			lead, more = l, m
			break
		}
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if lead == "" {
				return layout.Dimensions{}
			}
			d := u.Area(rid+":names", words(strings.TrimSuffix(lead, " ")))(gtx)
			d.Size.X += gtx.Dp(4)
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, link, rid+":sub", more, theme.TextSizeNote)
		}),
	)
}

func (u *UI) namesInColumns(gtx layout.Context, rid string, names []string) layout.Dimensions {
	gap := gtx.Dp(16)
	w := (gtx.Constraints.Max.X - gap) / 2
	perCol := (len(names) + 1) / 2
	size := image.Pt(gtx.Constraints.Max.X, 0)
	for c := range 2 {
		y := 0
		for i := c * perCol; i < min((c+1)*perCol, len(names)); i++ {
			g := gtx
			g.Constraints = layout.Constraints{Max: image.Pt(w, gtx.Constraints.Max.Y)}
			at := op.Offset(image.Pt(c*(w+gap), y)).Push(gtx.Ops)
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, names[i])
			l.MaxLines = 1
			d := u.Area(rid+":name:"+strconv.Itoa(i), l.Layout)(g)
			at.Pop()
			y += d.Size.Y + gtx.Dp(2)
		}
		size.Y = max(size.Y, y)
	}
	return layout.Dimensions{Size: size}
}
