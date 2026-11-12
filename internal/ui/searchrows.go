package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	searchCommandRow     unit.Dp = 32
	searchCommandTaskRow unit.Dp = 52
	searchRowIcon        unit.Dp = 7
	searchRowIndent      unit.Dp = 20
)

const queryPartMax = 1 << 20

type queryCaret struct {
	text       string
	start, end int
	at         time.Time
}

type queryPart struct {
	from, to   int
	text, kind string
}

func queryParts(text string, spans []localcmd.Span) []queryPart {
	lead := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
	var out []queryPart
	add := func(from, to int, kind string) {
		if to > from {
			out = append(out, queryPart{from: utf8.RuneCountInString(text[:from]), to: utf8.RuneCountInString(text[:to]), text: text[from:to], kind: kind})
		}
	}
	at := 0
	for _, sp := range spans {
		from, to := lead+sp.Start, lead+sp.End
		if from < at || to > len(text) {
			continue
		}
		add(at, from, "")
		add(from, to, sp.Kind)
		at = to
	}
	add(at, len(text), "")
	return out
}

func queryChip(kind string) (color.NRGBA, bool) {
	switch kind {
	case localcmd.SpanSpace:
		return theme.Selected, true
	case localcmd.SpanWorktree, localcmd.SpanBase:
		return theme.DiffAddSel, true
	}
	return color.NRGBA{}, false
}

func queryInk(kind string) color.NRGBA {
	switch kind {
	case localcmd.SpanJoin:
		return theme.Accent
	case localcmd.SpanTask, localcmd.SpanAge:
		return theme.TextDim
	}
	return theme.Text
}

func (u *UI) searchQuery(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	es := u.editor(&p.query, "Search, say what to do, or paste a link")
	es.Font = theme.FontUI
	es.TextSize = theme.TextSizeTitle
	es.Color = theme.Text
	es.HintColor = theme.TextFaint
	es.SelectionColor = theme.TextSelection
	text := p.query.Text()
	var parts []queryPart
	if read := &u.command; p.tab == filterAll && len(read.spans) > 0 && read.query == strings.TrimSpace(text) {
		parts = queryParts(text, read.spans)
	}
	start, end := p.query.Selection()
	if c := &p.caret; c.at.IsZero() || c.text != text || c.start != start || c.end != end {
		*c = queryCaret{text: text, start: start, end: end, at: gtx.Now}
	}
	if len(parts) == 0 {
		return u.area("search:query", es.Layout)(gtx)
	}
	es.Color = color.NRGBA{}
	return u.area("search:query", func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := es.Layout(gtx)
		call := macro.Stop()
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		var regions []widget.Region
		for _, part := range parts {
			fill, ok := queryChip(part.kind)
			if !ok {
				continue
			}
			regions = p.query.Regions(part.from, part.to, regions)
			for _, r := range regions {
				b := r.Bounds
				b.Min.X -= gtx.Dp(3)
				b.Max.X += gtx.Dp(3)
				fillRoundRectAt(gtx, b, fill, gtx.Dp(3))
			}
		}
		call.Add(gtx.Ops)
		for _, part := range parts {
			regions = p.query.Regions(part.from, part.to, regions)
			if len(regions) == 0 {
				continue
			}
			stack := op.Offset(regions[0].Bounds.Min).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: image.Pt(queryPartMax, dims.Size.Y)}
			l := u.label(theme.FontUI, theme.TextSizeTitle, queryInk(part.kind), part.text).Layout
			if part.kind != "" {
				l = u.area("search:read:"+part.kind+":"+part.text, l)
			}
			l(lgtx)
			stack.Pop()
		}
		u.searchQueryCaret(gtx)
		return dims
	})(gtx)
}

func (u *UI) searchQueryCaret(gtx layout.Context) {
	p := &u.popup
	if !gtx.Focused(&p.query) {
		return
	}
	const blink, blinks = time.Second, 10 * time.Second
	if dt := gtx.Now.Sub(p.caret.at); dt < blinks && dt%blink >= blink/2 {
		return
	}
	regions := p.query.Regions(p.caret.start, p.caret.start, nil)
	if len(regions) == 0 {
		return
	}
	x := int(math.Round(float64(p.query.CaretCoords().X)))
	w := max(gtx.Dp(1)/2, 1)
	fillRectAt(gtx, image.Rect(x-w, regions[0].Bounds.Min.Y, x+w, regions[0].Bounds.Max.Y), theme.Text)
}

func (u *UI) searchFirstPick() {
	p := &u.popup
	if len(p.results) == 0 {
		return
	}
	switch p.results[0].id {
	case "command:set-list":
		if len(p.results) > 1 {
			p.selected = 1
		}
	case "command:agents":
		if len(p.results) > 1 && p.results[1].agent != nil {
			p.selected = 1
		}
	case "command:not-run":
		for i, it := range p.results {
			if it.id == "action:ask-concierge-text" {
				p.selected = i
			}
		}
	}
}

func searchRowHeight(it searchItem) unit.Dp {
	switch {
	case it.kind != searchCommand || it.agent != nil:
		return theme.MenuRowHeight
	case it.task != "":
		return searchCommandTaskRow
	}
	return searchCommandRow
}

func (u *UI) searchRow(gtx layout.Context, it searchItem, selected bool) layout.Dimensions {
	return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		switch {
		case it.agent != nil:
			return u.searchAgentRow(gtx, it)
		case it.kind == searchCommand:
			return u.searchCommandRow(gtx, it, selected)
		}
		f := theme.FontUI
		if it.kind != searchAction && it.kind != searchAsk && it.kind != searchLink {
			f = theme.FontMono
		}
		children := []layout.FlexChild{}
		if it.kind == searchAsk {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				px := gtx.Dp(theme.IconInline)
				gtx.Constraints = layout.Exact(image.Pt(px, px))
				return hatIcon(gtx, px, theme.TextDim)
			}), hspace(searchRowIcon))
		}
		children = append(children,
			layout.Rigid(u.label(f, theme.TextSize, theme.Text, it.title).Layout),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.detail).Layout),
		)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func rowIcon(ic *widget.Icon, c color.NRGBA) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return smallIconColour(gtx, ic, theme.IconInline, c)
	})
}

func (u *UI) searchCommandRow(gtx layout.Context, it searchItem, selected bool) layout.Dimensions {
	key := func(k string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, k) })
	}
	note := func(s string) layout.FlexChild {
		return layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout)
	}
	title := layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, it.title).Layout)
	spring := layout.Flexed(1, layout.Spacer{}.Layout)
	var line []layout.FlexChild
	switch it.id {
	case "command:agents":
		fill := theme.Selected
		if selected {
			fill = theme.Popup
		}
		line = []layout.FlexChild{
			rowIcon(u.icons.filter, theme.Accent), hspace(searchRowIcon), title, spring,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pill(gtx, fill, theme.Accent, it.detail) }),
			hspace(theme.Pad), note("in Agents"), hspace(theme.PadSmall), key("Tab"),
		}
	case "command:count":
		line = []layout.FlexChild{rowIcon(u.icons.filter, theme.Accent), hspace(searchRowIcon)}
		for _, c := range it.counts {
			line = append(line,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.dot(gtx, c.status, false) }),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("%d", c.n)).Layout),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, agentCountWord(c.status, c.n)).Layout),
				hspace(theme.Pad),
			)
		}
		if len(it.counts) == 0 {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(line, title)...)
		}
		line = append(line, spring, note("show them"), hspace(theme.PadSmall), key("↩"))
	case "command:not-run":
		line = []layout.FlexChild{
			rowIcon(u.icons.bolt, theme.TextFaint), hspace(searchRowIcon),
			title,
		}
	case "command:problem":
		line = []layout.FlexChild{
			rowIcon(u.icons.bolt, theme.TextFaint), hspace(searchRowIcon), title, hspace(theme.Pad),
			layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.StatusColor(core.Blocked), it.detail).Layout),
		}
	case "command:several":
		line = []layout.FlexChild{
			rowIcon(u.icons.bolt, theme.Accent), hspace(searchRowIcon), title, spring,
			note(it.detail), hspace(theme.PadSmall), key("↩"),
		}
	default:
		line = []layout.FlexChild{rowIcon(u.icons.bolt, theme.Accent), hspace(searchRowIcon), title}
		line = append(line, u.commandNames(it.names, true)...)
		line = append(line, spring, key("↩"))
	}
	first := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, line...)
	}
	if it.task == "" {
		return first(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(first),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.IconInline + searchRowIcon}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "Task").Layout),
					hspace(searchRowIcon),
					layout.Flexed(1, u.area("search:command-task", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, it.task).Layout)),
				)
			})
		}),
	)
}

func (u *UI) commandNames(names []commandName, bright bool) []layout.FlexChild {
	ink := theme.Text
	if !bright {
		ink = theme.TextDim
	}
	var out []layout.FlexChild
	for _, n := range names {
		if n.before != "" {
			out = append(out, hspace(searchRowIcon), layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, n.before).Layout))
		}
		out = append(out, hspace(searchRowIcon), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			fill := theme.Hover
			if n.fresh {
				fill = theme.DiffAddSel
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Dp(4))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						var in []layout.FlexChild
						if n.fresh {
							in = append(in, layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.StatusColor(core.Done), "new").Layout), hspace(theme.PadSmall))
						}
						in = append(in, layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, ink, n.text).Layout))
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, in...)
					})
				},
			)
		}))
		if n.typed != "" {
			out = append(out, hspace(searchRowIcon), layout.Rigid(u.area("search:command-typed:"+n.typed, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "typed “"+n.typed+"”").Layout)))
		}
	}
	return out
}

func (u *UI) searchAgentRow(gtx layout.Context, it searchItem) layout.Dimensions {
	return layout.Inset{Left: searchRowIndent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.dot(gtx, it.agent.status, false) }),
			hspace(theme.Pad),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, it.title).Layout),
			hspace(theme.Pad),
			layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, it.agent.where).Layout),
			hspace(theme.Pad),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.agent.age).Layout),
		)
	})
}

func (u *UI) searchCommandLine(gtx layout.Context, n int, line commandLine) layout.Dimensions {
	stopped := line.why != ""
	ink := theme.Text
	if stopped {
		ink = theme.TextDim
	}
	return u.area(fmt.Sprintf("search:command-line:%d", n), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(theme.MenuRowHeight)
		return layout.Inset{Left: 12 + searchRowIndent, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			f := theme.FontUIBold
			if stopped {
				f = theme.FontUI
			}
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(theme.Pad)
					return layout.E.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d", n)).Layout)
				}),
				hspace(theme.Pad),
				layout.Rigid(u.label(f, theme.TextSize, ink, line.text).Layout),
			}
			children = append(children, u.commandNames(line.names, true)...)
			if line.task != "" {
				children = append(children, hspace(theme.Pad),
					layout.Flexed(1, u.area(fmt.Sprintf("search:command-line-task:%d", n), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "“"+line.task+"”").Layout)))
			}
			children = append(children,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Blocked), line.why).Layout),
			)
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})
	})(gtx)
}

func (u *UI) searchFoot(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	keys := "↑↓ move · ↩ open or run · Tab next tab · Esc close"
	if p.selected >= 0 && p.selected < len(p.results) {
		switch it := p.results[p.selected]; {
		case it.id == "command:several":
			keys = "↩ run " + it.detail + ", in this order · ⌥↩ not what I meant · Esc none · ↑↓ move"
		case it.id == "command:not-run" || it.id == "command:problem":
			keys = "nothing to run · ↑↓ move · Esc close"
		case it.id == "command:agents":
			keys = "↩ or Tab put this filter on the Agents window · ↑↓ move · Esc close"
		case it.agent != nil:
			keys = "↩ go to the agent · Tab put this filter on the Agents window · Esc close"
		case it.id == "command:count":
			keys = "↩ show them · Esc close"
		case it.kind == searchSetting && it.setting != nil && it.setting.Old == it.setting.Value:
			keys = "nothing to apply · ↑↓ move · Esc close"
		case it.kind == searchSetting:
			keys = "↩ apply · ⌥↩ not what I meant · ↑↓ move · Esc close"
		case it.kind == searchCommand:
			keys = "↑↓ move · ↩ run · ⌥↩ not what I meant · Tab next tab · Esc close"
		case it.kind == searchAsk && p.results[0].id == "command:not-run":
			keys = "↩ ask the Concierge (it shows an approval card) · ↑↓ move · Esc close"
		case it.kind == searchAsk:
			keys = "↑↓ move · ↩ ask the Concierge · Tab next tab · Esc close"
		}
	}
	right := []layout.FlexChild{
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "opened with ⇧⇧ · Actions tab = "+u.hint(keymap.FindAction)).Layout),
	}
	if read := &u.command; p.tab == filterAll && len(read.items) > 0 && read.query == strings.TrimSpace(p.query.Text()) {
		ms := max(float64(read.took.Microseconds())/1000, 0.1)
		right = []layout.FlexChild{
			rowIcon(u.icons.onMac, theme.TextDim), hspace(theme.PadSmall),
			layout.Rigid(u.area("search:read-here", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("read on this Mac · %.1f ms", ms)).Layout)),
		}
	}
	return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := append([]layout.FlexChild{
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys).Layout),
			layout.Flexed(1, layout.Spacer{}.Layout),
		}, right...)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
