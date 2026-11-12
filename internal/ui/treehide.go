package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type hideKind int

const (
	hideNone hideKind = iota
	hideReviewed
	hideGenerated
	hideIdentical
	hideKinds
)

var hideChipKinds = [...]struct {
	kind     hideKind
	id, name string
}{
	{hideReviewed, "reviewed", "Reviewed"},
	{hideGenerated, "generated", "Generated"},
	{hideIdentical, "identical", "Identical"},
}

func hides(h core.TreeHide, k hideKind) bool {
	switch k {
	case hideReviewed:
		return h.Reviewed
	case hideGenerated:
		return h.Generated
	case hideIdentical:
		return h.Identical
	}
	return false
}

func kindOf(mark core.MarkState, auto bool, sc review.Score) hideKind {
	switch {
	case sc.Kind == review.KindGenerated:
		return hideGenerated
	case sc.CopyOf != "":
		return hideIdentical
	case mark == core.Reviewed && !auto:
		return hideReviewed
	}
	return hideNone
}

func hiddenAs(h core.TreeHide, mark core.MarkState, auto bool, sc review.Score, openThreads int) hideKind {
	k := kindOf(mark, auto, sc)
	if !hides(h, k) || (k != hideReviewed && openThreads > 0) {
		return hideNone
	}
	return k
}

type hiddenFiles [hideKinds]int

func (h *hiddenFiles) add(k hideKind) {
	if k != hideNone {
		h[k]++
	}
}

func (h hiddenFiles) total() int {
	n := 0
	for _, c := range h {
		n += c
	}
	return n
}

type hiddenUnder map[string]int

func (m hiddenUnder) add(p string) {
	for i := 0; i < len(p); i++ {
		if p[i] == '/' {
			m[p[:i+1]]++
		}
	}
}

func (m hiddenUnder) of(dir string) int {
	if dir == "" {
		return 0
	}
	if !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	return m[dir]
}

func hiddenReason(k hideKind, paths []string, scores map[string]review.Score) (label string, rule review.Rule, made string) {
	switch k {
	case hideGenerated:
		return review.RuleGenerated.Label(), review.RuleGenerated, madeOf(review.RuleGenerated, paths, scores)
	case hideIdentical:
		return "Identical", review.RuleIdentical, "repeat another file"
	}
	return "Reviewed", "", "marked by you"
}

func hiddenLabel(shown, total int, filtering bool, one, many string) string {
	if filtering {
		noun := many
		if total == 1 {
			noun = one
		}
		return fmt.Sprintf("%d of %d %s", shown, total, noun)
	}
	return plural(total, one, many)
}

func hiddenID(shown, total int, filtering bool) string {
	if filtering {
		return fmt.Sprintf("%d of %d", shown, total)
	}
	return itoa(total)
}

type hiddenChip struct {
	click widget.Clickable
	menu  menu
}

func (c *hiddenChip) layout(u *UI, gtx layout.Context, id string, h core.TreeHide, of, hidden hiddenFiles, set func(hideKind, bool)) layout.Dimensions {
	if of.total() == 0 {
		return layout.Dimensions{}
	}
	c.menu.area.Activation = pointer.ButtonPrimary
	c.menu.area.AbsolutePosition = true
	c.click.Clicked(gtx)
	n := hidden.total()
	label, tip := fmt.Sprintf("Hidden %d", n), fmt.Sprintf("%s hidden. Click to choose what the tree hides.", plural(n, "file is", "files are"))
	if n == 0 {
		label, tip = "Hide", "Nothing is hidden. Click to choose what the tree hides."
	}
	gtx.Constraints.Min.X = 0
	return c.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.textTip(gtx, id+":hidden", tip, func(gtx layout.Context) layout.Dimensions {
			return u.chipBox(gtx, &c.click, id+":hidden", c.menu.area.Active(), func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(labelledBox(fmt.Sprintf("%s:hidden:%d", id, n), u.label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout)),
					hspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.expanded, theme.IconChevron, colour)
					}),
				)
			})
		})
	}, func() []menuItem {
		var items []menuItem
		for _, k := range hideChipKinds {
			if k.kind == hideIdentical && of[k.kind] == 0 {
				continue
			}
			on := hides(h, k.kind)
			items = append(items, menuItem{id: "hide-" + k.id, label: k.name, hint: plural(of[k.kind], "file", "files"), ticked: on, action: func() { set(k.kind, !on) }})
		}
		return items
	})
}

type hideChips struct {
	clicks [hideKinds]widget.Clickable
}

type chipDetail int

const (
	chipNames chipDetail = iota
	chipCounts
	chipIcons
)

var (
	chipsAll   = []hideKind{hideReviewed, hideGenerated, hideIdentical}
	chipsMain  = []hideKind{hideReviewed, hideGenerated}
	chipsExtra = []hideKind{hideIdentical}
)

func (c *hideChips) layout(u *UI, gtx layout.Context, id string, h core.TreeHide, of hiddenFiles, set func(hideKind, bool), kinds []hideKind) layout.Dimensions {
	c.update(gtx, h, set)
	room := gtx.Constraints.Max.X
	gtx.Constraints.Min.X = 0
	detail := chipIcons
	for _, d := range []chipDetail{chipNames, chipCounts} {
		if c.measure(u, gtx, id, h, of, d, kinds) <= room {
			detail = d
			break
		}
	}
	return c.row(u, gtx, id, h, of, detail, kinds)
}

func (c *hideChips) spill(u *UI, gtx layout.Context, id string, h core.TreeHide, of hiddenFiles, room, above int) bool {
	if of[hideIdentical] == 0 || c.measure(u, gtx, id, h, of, chipNames, chipsAll) <= room {
		return false
	}
	return c.measure(u, gtx, id, h, of, chipNames, chipsExtra) <= above
}

func (c *hideChips) update(gtx layout.Context, h core.TreeHide, set func(hideKind, bool)) {
	for _, k := range hideChipKinds {
		if c.clicks[k.kind].Clicked(gtx) {
			set(k.kind, !hides(h, k.kind))
		}
	}
}

func (c *hideChips) width(u *UI, gtx layout.Context, id string, h core.TreeHide, of hiddenFiles, kinds []hideKind) int {
	return c.measure(u, gtx, id, h, of, chipNames, kinds)
}

func (c *hideChips) measure(u *UI, gtx layout.Context, id string, h core.TreeHide, of hiddenFiles, detail chipDetail, kinds []hideKind) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(gtx.Ops)
	dims := c.row(u, gtx, id, h, of, detail, kinds)
	rec.Stop()
	return dims.Size.X
}

func (c *hideChips) row(u *UI, gtx layout.Context, id string, h core.TreeHide, of hiddenFiles, detail chipDetail, kinds []hideKind) layout.Dimensions {
	var children []layout.FlexChild
	for _, k := range hideChipKinds {
		if !slices.Contains(kinds, k.kind) || (k.kind == hideIdentical && of[k.kind] == 0) {
			continue
		}
		if len(children) > 0 {
			children = append(children, hspace(theme.PadSmall))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.hideChip(gtx, &c.clicks[k.kind], id+":hide-"+k.id, k.name, u.hideIcon(k.kind), of[k.kind], hides(h, k.kind), detail)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) hideIcon(k hideKind) *widget.Icon {
	switch k {
	case hideGenerated:
		return u.icons.generated
	case hideIdentical:
		return u.icons.copies
	}
	return u.icons.tick
}

func (u *UI) fitText(gtx layout.Context, room int, texts ...string) string {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	for _, t := range texts[:len(texts)-1] {
		rec := op.Record(gtx.Ops)
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, t)
		l.MaxLines = 1
		dims := l.Layout(gtx)
		rec.Stop()
		if dims.Size.X <= room {
			return t
		}
	}
	return texts[len(texts)-1]
}

func (u *UI) hideChip(gtx layout.Context, c *widget.Clickable, id, name string, kind *widget.Icon, n int, hidden bool, detail chipDetail) layout.Dimensions {
	state, verb := "shown", "hide"
	if hidden {
		state, verb = "hidden", "show"
	}
	tip := fmt.Sprintf("%s files: %d %s. Click to %s.", name, n, state, verb)
	return u.textTip(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.chipBox(gtx, c, id, hidden, func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
			ic, eye, count := u.icons.eye, theme.TextFaint, theme.TextDim
			if hidden {
				ic, eye, count = u.icons.eyeOff, theme.Accent, theme.TextDim
			}
			if detail != chipNames {
				ic = kind
			}
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, ic, 12, eye) }),
			}
			if detail == chipNames {
				children = append(children, hspace(4), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, colour, name).Layout))
			}
			number := layout.Widget(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
			if detail != chipIcons {
				children = append(children, hspace(4))
				number = u.label(theme.FontUI, theme.TextSizeSmall, count, fmt.Sprint(n)).Layout
			}
			children = append(children, layout.Rigid(labelledBox(fmt.Sprintf("%s:%s:%d", id, state, n), number)))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *UI) textTip(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.tip(id)
	dims := u.hoverArea(gtx, t, w)
	if t.showing(gtx.Now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:"+id, dims.Size, tipAbove, 320, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout)
	}
	return dims
}

func (u *UI) hiddenHint(gtx layout.Context, id string, n int) layout.Dimensions {
	if n == 0 {
		return layout.Dimensions{}
	}
	full := fmt.Sprintf("%s:%d", id, n)
	sentence := plural(n, "file", "files") + " here hidden by the chips above: the Hidden row lists them"
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.textTip(gtx, full, sentence, labelledBox(full, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.filter, 11, theme.TextFaint)
				}),
				hspace(2),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, itoa(n)).Layout),
			)
		}))
	})
}
