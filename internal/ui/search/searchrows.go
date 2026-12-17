package search

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	SearchCommandRow     unit.Dp = 32
	SearchCommandTaskRow unit.Dp = 52
	SearchRowIcon        unit.Dp = 7
	SearchRowIndent      unit.Dp = 20
	SearchKeyColumn      unit.Dp = 28
)

const QueryPartMax = 1 << 20

type QueryCaret struct {
	Text       string
	Start, End int
	At         time.Time
}

type QueryPart struct {
	From, To   int
	Text, Kind string
}

func QueryParts(text string, spans []localcmd.Span) []QueryPart {
	lead := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
	var out []QueryPart
	add := func(from, to int, kind string) {
		if to > from {
			out = append(out, QueryPart{From: utf8.RuneCountInString(text[:from]), To: utf8.RuneCountInString(text[:to]), Text: text[from:to], Kind: kind})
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

func QueryChip(kind string) (color.NRGBA, bool) {
	switch kind {
	case localcmd.SpanSpace:
		return theme.Selected, true
	case localcmd.SpanWorktree, localcmd.SpanBase:
		return theme.DiffAddSel, true
	}
	return color.NRGBA{}, false
}

func QueryInk(kind string) color.NRGBA {
	switch kind {
	case localcmd.SpanJoin:
		return theme.Accent
	case localcmd.SpanTask, localcmd.SpanAge:
		return theme.TextDim
	}
	return theme.Text
}

func (u *Search) SearchQuery(gtx layout.Context) layout.Dimensions {
	p := u.SearchRef()
	es := u.Editor(&p.Query, "Search, say what to do, or paste a link")
	es.Font = theme.FontUI
	es.TextSize = theme.TextSize
	es.Color = theme.Text
	es.HintColor = theme.TextFaint
	es.SelectionColor = theme.TextSelection
	text := p.Query.Text()
	var parts []QueryPart
	if read := &u.Command; p.Tab == FilterAll && len(read.Spans) > 0 && read.Query == strings.TrimSpace(text) {
		parts = QueryParts(text, read.Spans)
	}
	start, end := p.Query.Selection()
	if c := &p.Caret; c.At.IsZero() || c.Text != text || c.Start != start || c.End != end {
		*c = QueryCaret{Text: text, Start: start, End: end, At: gtx.Now}
	}
	if len(parts) == 0 {
		return u.Area("search:query", es.Layout)(gtx)
	}
	es.Color = color.NRGBA{}
	return u.Area("search:query", func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := es.Layout(gtx)
		call := macro.Stop()
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		var regions []widget.Region
		for _, part := range parts {
			fill, ok := QueryChip(part.Kind)
			if !ok {
				continue
			}
			regions = p.Query.Regions(part.From, part.To, regions)
			for _, r := range regions {
				b := r.Bounds
				b.Min.X -= gtx.Dp(3)
				b.Max.X += gtx.Dp(3)
				kit.FillRoundRectAt(gtx, b, fill, gtx.Dp(3))
			}
		}
		call.Add(gtx.Ops)
		for _, part := range parts {
			regions = p.Query.Regions(part.From, part.To, regions)
			if len(regions) == 0 {
				continue
			}
			stack := op.Offset(regions[0].Bounds.Min).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: image.Pt(QueryPartMax, dims.Size.Y)}
			l := u.Label(theme.FontUI, theme.TextSize, QueryInk(part.Kind), part.Text).Layout
			if part.Kind != "" {
				l = u.Area("search:read:"+part.Kind+":"+part.Text, l)
			}
			l(lgtx)
			stack.Pop()
		}
		u.SearchQueryCaret(gtx)
		return dims
	})(gtx)
}

func (u *Search) SearchQueryCaret(gtx layout.Context) {
	p := u.SearchRef()
	if !gtx.Focused(&p.Query) {
		return
	}
	const blink, blinks = time.Second, 10 * time.Second
	if dt := gtx.Now.Sub(p.Caret.At); dt < blinks && dt%blink >= blink/2 {
		return
	}
	regions := p.Query.Regions(p.Caret.Start, p.Caret.Start, nil)
	if len(regions) == 0 {
		return
	}
	x := int(math.Round(float64(p.Query.CaretCoords().X)))
	w := max(gtx.Dp(1)/2, 1)
	kit.FillRectAt(gtx, image.Rect(x-w, regions[0].Bounds.Min.Y, x+w, regions[0].Bounds.Max.Y), theme.Text)
}

func (u *Search) SearchFirstPick() {
	p := u.SearchRef()
	if len(p.Results) == 0 {
		return
	}
	switch p.Results[0].Id {
	case "command:set-list":
		if len(p.Results) > 1 {
			p.Selected = 1
		}
	case "command:agents":
		if len(p.Results) > 1 && p.Results[1].Agent != nil {
			p.Selected = 1
		}
	case "command:not-run":
		for i, it := range p.Results {
			if it.Id == "action:ask-concierge-text" {
				p.Selected = i
			}
		}
	}
}

func SearchRowHeight(it SearchItem) unit.Dp {
	switch {
	case it.Kind != SearchCommand || it.Agent != nil:
		return theme.MenuRowHeight
	case it.Task != "":
		return SearchCommandTaskRow
	}
	return SearchCommandRow
}

func (u *Search) SearchRow(gtx layout.Context, it SearchItem, selected bool) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	if it.Agent != nil {
		return u.SearchAgentRow(gtx, it)
	}
	return u.SearchCommandRow(gtx, it, selected)
}

func Runs(it SearchItem) bool {
	switch it.Id {
	case "command:problem", "command:not-run", "command:set-list":
		return false
	}
	return it.Kind != SearchSetting || it.Setting == nil || it.Setting.Old != it.Setting.Value
}

func RowIcon(ic *widget.Icon, c color.NRGBA) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, ic, theme.IconInline, c)
	})
}

func (u *Search) SearchCommandRow(gtx layout.Context, it SearchItem, selected bool) layout.Dimensions {
	key := func(k string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, k) })
	}
	note := func(s string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout)
	}
	title := layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, it.Title).Layout)
	spring := layout.Flexed(1, layout.Spacer{}.Layout)
	var line []layout.FlexChild
	switch it.Id {
	case "command:agents":
		fill := theme.Selected
		if selected {
			fill = theme.Popup
		}
		line = []layout.FlexChild{
			RowIcon(u.Icons().Filter, theme.Accent), kit.Hspace(SearchRowIcon), title, spring,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Pill(gtx, fill, theme.Accent, it.Detail) }),
			kit.Hspace(theme.Pad), note("in Agents"), kit.Hspace(theme.PadSmall), key("Tab"),
		}
	case "command:count":
		line = []layout.FlexChild{RowIcon(u.Icons().Filter, theme.Accent), kit.Hspace(SearchRowIcon)}
		for _, c := range it.Counts {
			line = append(line,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Dot(gtx, c.Status, false) }),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("%d", c.N)).Layout),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, AgentCountWord(c.Status, c.N)).Layout),
				kit.Hspace(theme.Pad),
			)
		}
		if len(it.Counts) == 0 {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(line, title)...)
		}
		line = append(line, spring, note("show them"), kit.Hspace(theme.PadSmall), key(keymap.Spell("↩")))
	case "command:not-run":
		line = []layout.FlexChild{
			RowIcon(u.Icons().Bolt, theme.TextFaint), kit.Hspace(SearchRowIcon),
			title,
		}
	case "command:problem":
		line = []layout.FlexChild{
			RowIcon(u.Icons().Bolt, theme.TextFaint), kit.Hspace(SearchRowIcon), title, kit.Hspace(theme.Pad),
			layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.StatusColor(core.Blocked), it.Detail).Layout),
		}
	case "command:several":
		line = []layout.FlexChild{
			RowIcon(u.Icons().Bolt, theme.Accent), kit.Hspace(SearchRowIcon), title, spring,
			note(it.Detail), kit.Hspace(theme.PadSmall), key(keymap.Spell("↩")),
		}
	default:
		line = []layout.FlexChild{RowIcon(u.Icons().Bolt, theme.Accent), kit.Hspace(SearchRowIcon), title}
		line = append(line, u.CommandNames(it.Names, true)...)
		line = append(line, spring, key(keymap.Spell("↩")))
	}
	first := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, line...)
	}
	if it.Task == "" {
		return first(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(first),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.IconInline + SearchRowIcon}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "Task").Layout),
					kit.Hspace(SearchRowIcon),
					layout.Flexed(1, u.Area("search:command-task", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, it.Task).Layout)),
				)
			})
		}),
	)
}

func (u *Search) CommandNames(names []CommandName, bright bool) []layout.FlexChild {
	ink := theme.Text
	if !bright {
		ink = theme.TextDim
	}
	var out []layout.FlexChild
	for _, n := range names {
		if n.Before != "" {
			out = append(out, kit.Hspace(SearchRowIcon), layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, n.Before).Layout))
		}
		out = append(out, kit.Hspace(SearchRowIcon), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					tone := theme.Text
					if n.Fresh {
						tone = theme.StatusColor(core.Done)
					}
					kit.TagFace(gtx, gtx.Constraints.Min, tone)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						var in []layout.FlexChild
						if n.Fresh {
							in = append(in, layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.StatusColor(core.Done), "new").Layout), kit.Hspace(theme.PadSmall))
						}
						in = append(in, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, ink, n.Text).Layout))
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, in...)
					})
				},
			)
		}))
		if n.Typed != "" {
			out = append(out, kit.Hspace(SearchRowIcon), layout.Rigid(u.Area("search:command-typed:"+n.Typed, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "typed “"+n.Typed+"”").Layout)))
		}
	}
	return out
}

func (u *Search) SearchAgentRow(gtx layout.Context, it SearchItem) layout.Dimensions {
	return layout.Inset{Left: SearchRowIndent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Dot(gtx, it.Agent.Status, false) }),
			kit.Hspace(theme.Pad),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, it.Title).Layout),
			kit.Hspace(theme.Pad),
			layout.Flexed(1, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, it.Agent.Where).Layout),
			kit.Hspace(theme.Pad),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.Agent.Age).Layout),
		)
	})
}

func (u *Search) SearchCommandLine(gtx layout.Context, n int, line CommandLine) layout.Dimensions {
	stopped := line.Why != ""
	ink := theme.Text
	if stopped {
		ink = theme.TextDim
	}
	return u.Area(fmt.Sprintf("search:command-line:%d", n), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(theme.MenuRowHeight)
		return layout.Inset{Left: 12 + SearchKeyColumn + SearchRowIndent, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			f := theme.FontUIBold
			if stopped {
				f = theme.FontUI
			}
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(theme.Pad)
					return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d", n)).Layout)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(f, theme.TextSize, ink, line.Text).Layout),
			}
			children = append(children, u.CommandNames(line.Names, true)...)
			if line.Task != "" {
				children = append(children, kit.Hspace(theme.Pad),
					layout.Flexed(1, u.Area(fmt.Sprintf("search:command-line-task:%d", n), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "“"+line.Task+"”").Layout)))
			}
			children = append(children,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Blocked), line.Why).Layout),
			)
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})
	})(gtx)
}

func (u *Search) SearchFoot(gtx layout.Context) layout.Dimensions {
	p := u.SearchRef()
	notMeant := kit.FootKey{ID: "alt-return", Keys: keymap.Spell("⌥↩"), Word: "Not What I Meant"}
	nextTab := kit.FootKey{ID: "tab", Keys: keymap.Spell("Tab"), Word: "Next Tab"}
	filter := func(keys string, word string) kit.FootKey {
		return kit.FootKey{ID: "tab", Keys: keys, Word: word}
	}
	ret := func(word string) kit.FootKey { return kit.FootKeyOf("act", word, key.NameReturn) }
	keys := []kit.FootKey{nextTab}
	if p.Selected >= 0 && p.Selected < len(p.Results) {
		switch it := p.Results[p.Selected]; {
		case it.Id == "command:several":
			keys = []kit.FootKey{ret("Run " + it.Detail + ", in This Order"), notMeant,
				kit.FootKey{ID: "esc", Keys: keymap.Spell("Esc"), Word: "Run None"}}
		case it.Id == "command:not-run" || it.Id == "command:problem":
			keys = []kit.FootKey{kit.FootSays("Nothing to run")}
		case it.Id == "command:agents":
			keys = []kit.FootKey{filter(keymap.Spell("Tab"), "Filter the Agents Window")}
		case it.Agent != nil:
			keys = []kit.FootKey{filter(keymap.Spell("Tab"), "Filter the Agents Window")}
		case it.Id == "command:count":
			keys = []kit.FootKey{ret("Show Them")}
		case it.Kind == SearchSetting && it.Setting != nil && it.Setting.Old == it.Setting.Value:
			keys = []kit.FootKey{kit.FootSays("Nothing to apply")}
		case it.Kind == SearchSetting:
			keys = []kit.FootKey{ret("Apply"), notMeant}
		case it.Kind == SearchCommit:
			keys = []kit.FootKey{ret("Show Commit"), nextTab}
		case it.Kind == SearchCommand:
			keys = []kit.FootKey{notMeant, nextTab}
		case it.Kind == SearchAsk && p.Results[0].Id == "command:not-run":
			keys = []kit.FootKey{ret("Ask the Concierge"), kit.FootSays("It shows an approval card")}
		case it.Kind == SearchAsk:
			keys = []kit.FootKey{ret("Ask the Concierge"), nextTab}
		}
	}
	if digits := SearchDigits(p.Results, p.Query.Text()); digits != "" {
		keys = append([]kit.FootKey{{ID: "digits", Keys: digits, Word: "Open"}}, keys...)
	}
	var right []layout.FlexChild
	if read := &u.Command; p.Tab == FilterAll && len(read.Items) > 0 && read.Query == strings.TrimSpace(p.Query.Text()) {
		ms := max(float64(read.Took.Microseconds())/1000, 0.1)
		right = []layout.FlexChild{
			RowIcon(u.Icons().OnMac, theme.TextDim), kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Area("search:read-here", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("read on this Mac · %.1f ms", ms)).Layout)),
		}
	}
	return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		min := u.FootHeight(gtx)
		children := append([]layout.FlexChild{
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				dims := u.FootKeysOf(gtx, "search", keys)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(dims.Size.Y, min)), Baseline: dims.Baseline}
			}),
			kit.Hspace(theme.Pad),
		}, right...)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func SearchDigits(results []SearchItem, query string) string {
	for _, it := range results {
		if !Runs(it) {
			continue
		}
		if query == "" {
			return "1–9"
		}
		return keymap.Chord{Mods: uiview.RecentNumberMods(), Name: "1"}.String() + "–9"
	}
	return ""
}

type SearchRef struct {
	*uiview.PopupList
	*SearchPopup
}
