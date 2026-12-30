package search

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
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
	SearchTwoLineRow unit.Dp = 48
	SearchIconSlot   unit.Dp = 18
	SearchKeyColumn  unit.Dp = 28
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
	case localcmd.SpanPick:
		return theme.Pick, true
	}
	return color.NRGBA{}, false
}

func MarkPads(parts []QueryPart, i int) (left, right float32) {
	marked := func(k int) bool {
		if k < 0 || k >= len(parts) {
			return false
		}
		_, ok := QueryChip(parts[k].Kind)
		return ok
	}
	near := func(step int) bool {
		if marked(i + step) {
			return true
		}
		k := i + step
		return k >= 0 && k < len(parts) && parts[k].Text == " " && marked(k+step)
	}
	left, right = 3, 3
	if near(-1) {
		left = 1
	}
	if near(1) {
		right = 1
	}
	return left, right
}

func QueryInk(kind string) color.NRGBA {
	switch kind {
	case localcmd.SpanJoin:
		return theme.Accent
	case localcmd.SpanTask, localcmd.SpanAge:
		return theme.TextDim
	case localcmd.SpanPick:
		return theme.PickText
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
		for i, part := range parts {
			fill, ok := QueryChip(part.Kind)
			if !ok {
				continue
			}
			left, right := MarkPads(parts, i)
			regions = p.Query.Regions(part.From, part.To, regions)
			for _, r := range regions {
				b := r.Bounds
				b.Min.X -= gtx.Dp(unit.Dp(left))
				b.Max.X += gtx.Dp(unit.Dp(right))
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
	p.Selected = FirstPick(p.Results)
}

func FirstPick(rows []SearchItem) int {
	refused := false
	for i, it := range rows {
		switch {
		case !Runs(it):
			refused = refused || it.Id != "command:set-list"
		case refused && it.Kind == SearchCommand:
		case it.Id == "command:agents" && i+1 < len(rows) && rows[i+1].Agent != nil:
			return i + 1
		default:
			return i
		}
	}
	return 0
}

func StepRow(rows []SearchItem, at, delta int) int {
	n := len(rows)
	for i := 1; i <= n; i++ {
		if next := ((at+delta*i)%n + n) % n; Runs(rows[next]) {
			return next
		}
	}
	return at
}

func SearchRowHeight(it SearchItem) unit.Dp {
	if it.Kind == SearchCommand && it.Agent == nil && (len(it.Said) > 0 || it.Task != "" || it.Opens != "") {
		return SearchTwoLineRow
	}
	return theme.MenuRowHeight
}

func (u *Search) SearchRow(gtx layout.Context, it SearchItem, selected bool) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	if it.Agent != nil {
		return u.SearchAgentRow(gtx, it)
	}
	if it.Kind == SearchHost {
		return u.SearchHostRow(gtx, it)
	}
	return u.SearchCommandRow(gtx, it, selected)
}

func Runs(it SearchItem) bool {
	switch it.Id {
	case "command:problem", "command:not-run", "command:set-list", "command:more-titles":
		return false
	}
	if strings.HasPrefix(it.Id, "command:problem:") {
		return false
	}
	return it.Kind != SearchSetting || it.Setting == nil || it.Setting.Old != it.Setting.Value
}

func RowIcon(ic *widget.Icon, c color.NRGBA) layout.FlexChild {
	return rowMark(func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, ic, theme.IconInline, kit.RowInk(gtx, c))
	})
}

func rowMark(w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 1, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(SearchIconSlot)
			gtx.Constraints.Min.Y = 0
			return layout.N.Layout(gtx, w)
		})
	})
}

func (u *Search) SearchCommandRow(gtx layout.Context, it SearchItem, selected bool) layout.Dimensions {
	key := func(k string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, k) })
	}
	note := func(s string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), s).Layout)
	}
	title := layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, kit.RowWords(gtx), it.Title).Layout)
	spring := layout.Flexed(1, layout.Spacer{}.Layout)
	mark := RowIcon(u.Icons().Bolt, theme.Accent)
	var line []layout.FlexChild
	switch it.Id {
	case "command:agents":
		mark = RowIcon(u.Icons().Filter, theme.Accent)
		fill := theme.Selected
		if selected {
			fill = theme.Popup
		}
		line = []layout.FlexChild{
			title, spring,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Pill(gtx, fill, theme.Accent, it.Detail) }),
			kit.Hspace(theme.Pad), note("in Agents"), kit.Hspace(theme.PadSmall), key("Tab"),
		}
	case "command:count":
		mark = RowIcon(u.Icons().Filter, theme.Accent)
		for _, c := range it.Counts {
			line = append(line,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Dot(gtx, c.Status, false) }),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, kit.RowWords(gtx), fmt.Sprintf("%d", c.N)).Layout),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, kit.RowWords(gtx), AgentCountWord(c.Status, c.N)).Layout),
				kit.Hspace(theme.Pad),
			)
		}
		if len(it.Counts) == 0 {
			line = append(line, title)
			break
		}
		line = append(line, spring, note("show them"), kit.Hspace(theme.PadSmall), key(keymap.Spell("↩")))
	case "command:not-run":
		mark = RowIcon(u.Icons().Info, theme.TextDim)
		line = []layout.FlexChild{title}
	case "command:problem":
		mark = RowIcon(u.Icons().Info, theme.TextDim)
		line = []layout.FlexChild{layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, it.Title).Layout)}
		line = append(line, u.CommandNames(it.Names)...)
		line = append(line, layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, ":").Layout), kit.Hspace(6),
			layout.Flexed(1, u.Area("search:command-why", u.Label(theme.FontUI, theme.TextSize, theme.Text, it.Detail).Layout)))
	case "command:several":
		line = []layout.FlexChild{title, spring, note(it.Detail), kit.Hspace(theme.PadSmall), key(keymap.Spell("↩"))}
	default:
		line = []layout.FlexChild{
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.commandWords(gtx, it, title) }),
			kit.Hspace(theme.PadSmall), key(keymap.Spell("↩")),
		}
		if it.Right != "" {
			line = append(line[:1], kit.Hspace(theme.Pad), note(it.Right))
		}
	}
	first := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, line...)
	}
	second := u.commandSecond(gtx, it)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, mark, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		if len(second) == 0 {
			return first(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(first),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, second...)
			}),
		)
	}))
}

func (u *Search) commandWords(gtx layout.Context, it SearchItem, title layout.FlexChild) layout.Dimensions {
	room := gtx.Constraints.Max.X
	gtx.Constraints.Min.X = 0
	names := append([]layout.FlexChild{title}, u.CommandNames(it.Names)...)
	row := func(gtx layout.Context, children ...layout.FlexChild) layout.Dimensions {
		dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		dims.Size.X = room
		return dims
	}
	said := it.Files != "" || slices.ContainsFunc(it.Uses, func(n CommandName) bool { return n.Kind == ChipUnread })
	if said || slices.ContainsFunc(it.Names, func(n CommandName) bool { return n.Gives }) {
		tail := u.CommandNames(it.Uses)
		if it.Files != "" {
			tail = append([]layout.FlexChild{kit.Hspace(theme.Pad), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), it.Files).Layout)}, tail...)
		}
		return row(gtx, append([]layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, names...)
		})}, tail...)...)
	}
	return row(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, names...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.commandUses(gtx, it.Uses) }),
	)
}

var usesGive = []string{"model", "program", "where"}

func (u *Search) commandUses(gtx layout.Context, uses []CommandName) layout.Dimensions {
	room := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = QueryPartMax
	draw := func(uses []CommandName) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		children := []layout.FlexChild{kit.Hspace(theme.Pad)}
		for i, n := range uses {
			if i > 0 {
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), ", ").Layout))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startWord(gtx, n) }))
		}
		dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		return m.Stop(), dims
	}
	call, dims := draw(uses)
	for _, what := range usesGive {
		if dims.Size.X <= room {
			break
		}
		uses = slices.DeleteFunc(slices.Clone(uses), func(n CommandName) bool { return n.What == what })
		call, dims = draw(uses)
	}
	if len(uses) == 0 {
		return layout.Dimensions{}
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *Search) commandSecond(gtx layout.Context, it SearchItem) []layout.FlexChild {
	if it.Task == "" && it.Opens == "" && len(it.Said) == 0 {
		return nil
	}
	dim := kit.RowInk(gtx, theme.TextDim)
	var second []layout.FlexChild
	for i, n := range it.Said {
		if i > 0 {
			second = append(second, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, dim, ", ").Layout))
		}
		second = append(second, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startWord(gtx, n) }))
	}
	if len(it.Said) > 0 && it.Task != "" {
		second = append(second, kit.Hspace(theme.Pad))
	}
	if it.Task != "" {
		second = append(second,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, kit.RowWords(gtx), "Task").Layout),
			kit.Hspace(theme.Pad),
			layout.Flexed(1, u.Area("search:command-task", u.Label(theme.FontUI, theme.TextSizeNote, dim, it.Task).Layout)))
	} else {
		second = append(second, layout.Flexed(1, layout.Spacer{}.Layout))
	}
	if it.Opens != "" {
		second = append(second, kit.Hspace(theme.Pad),
			layout.Rigid(u.Area("search:command-opens", u.Label(theme.FontUI, theme.TextSizeNote, kit.RowWords(gtx), it.Opens).Layout)))
	}
	return second
}

func (u *Search) CommandNames(names []CommandName) []layout.FlexChild {
	word := func(gap unit.Dp, ink color.NRGBA, s string) []layout.FlexChild {
		return []layout.FlexChild{kit.Hspace(gap), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, ink), s).Layout(gtx)
		})}
	}
	const gap = 5
	var out []layout.FlexChild
	for i, n := range names {
		switch {
		case n.Before != "":
			out = append(out, word(gap, theme.TextDim, n.Before)...)
		case i > 0:
			out = append(out, word(0, theme.TextDim, ",")...)
		}
		if n.Kind == localcmd.SpanPick || n.Kind == ChipPicked || n.Kind == ChipUnread {
			out = append(out, kit.Hspace(gap), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.startWord(gtx, n) }))
			continue
		}
		name := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Label(theme.FontUI, theme.TextSize, kit.RowWords(gtx), n.Text).Layout(gtx)
		}
		child := layout.Rigid(name)
		if n.Gives {
			child = layout.Flexed(1, name)
		}
		out = append(out, kit.Hspace(gap), child)
		if n.Typed != "" {
			out = append(out, kit.Hspace(gap), layout.Rigid(u.Area("search:command-typed:"+n.Typed, func(gtx layout.Context) layout.Dimensions {
				return u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), "typed “"+n.Typed+"”").Layout(gtx)
			})))
		}
	}
	return out
}

const emptyChip unit.Dp = 48

func (u *Search) startWord(gtx layout.Context, n CommandName) layout.Dimensions {
	look, ink := "said", theme.PickText
	switch n.Kind {
	case ChipPicked:
		look, ink = "picked", theme.TextDim
	case ChipUnread:
		look, ink = "unread", theme.Caution
	}
	if n.What != "" {
		look = n.What + ":" + look
	}
	text := n.Text
	if n.What == "model" && n.Kind == ChipPicked && strings.HasSuffix(text, "'s own") {
		text += " model"
	}
	return kit.LabelledBox("search:chip:"+look+":"+n.Text, func(gtx layout.Context) layout.Dimensions {
		if text == "" {
			text = "\u00a0"
			gtx.Constraints.Min.X = gtx.Dp(emptyChip)
		}
		return u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, ink), text).Layout(gtx)
	})(gtx)
}

func (u *Search) SearchAgentRow(gtx layout.Context, it SearchItem) layout.Dimensions {
	dim := kit.RowInk(gtx, theme.TextDim)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		rowMark(func(gtx layout.Context) layout.Dimensions { return u.Dot(gtx, it.Agent.Status, false) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return kit.ListWords(gtx, u.Label(theme.FontUI, theme.TextSize, kit.RowWords(gtx), it.Title).Layout,
				u.Label(theme.FontUI, theme.TextSizeNote, dim, it.Agent.Where).Layout)
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, dim, it.Agent.Age).Layout),
	)
}

func (u *Search) SearchCommandLine(gtx layout.Context, n int, line CommandLine, keyCol layout.FlexChild) layout.Dimensions {
	stopped := line.Why != ""
	ink := theme.Text
	if stopped {
		ink = theme.TextDim
	}
	return u.Area(fmt.Sprintf("search:command-line:%d", n), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(theme.MenuRowHeight)
		return layout.Inset{Left: kit.ListSide, Right: kit.ListSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				keyCol,
				rowMark(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d", n)).Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, ink, line.Text).Layout),
			}
			children = append(children, u.CommandNames(line.Names)...)
			if line.Task != "" {
				children = append(children, kit.Hspace(theme.Pad),
					layout.Flexed(1, u.Area(fmt.Sprintf("search:command-line-task:%d", n), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "“"+line.Task+"”").Layout)))
			}
			children = append(children,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.StatusColor(core.Blocked), line.Why).Layout),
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
		case it.Kind == SearchHost && Runs(it):
			keys = []kit.FootKey{ret("Open"), nextTab}
		case it.Id == "command:not-run" || !Runs(it) && it.Kind != SearchSetting:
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
		case it.Right == AsksFirst:
			keys = []kit.FootKey{ret("Ask First"), notMeant, nextTab}
		case it.Opens != "" || it.Right != "":
			keys = []kit.FootKey{ret("Open"), notMeant, nextTab}
		case it.Kind == SearchCommand:
			keys = []kit.FootKey{notMeant, nextTab}
		case it.Kind == SearchAsk && p.Results[0].Id == "command:not-run":
			keys = []kit.FootKey{ret("Ask the Concierge"), kit.FootSays("It shows an approval card")}
		case it.Kind == SearchAsk:
			keys = []kit.FootKey{ret("Ask the Concierge"), nextTab}
		}
	}
	if digits := SearchDigits(p.Results, p.Query.Text()); digits != "" {
		keys = append([]kit.FootKey{{ID: "digits", Keys: digits, Word: digitsDo(p.Results)}}, keys...)
	}
	return u.ListFoot(gtx, "search", keys)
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

func digitsDo(results []SearchItem) string {
	if slices.ContainsFunc(results, func(it SearchItem) bool {
		return it.Kind == SearchCommand && Runs(it) && it.Opens == "" && it.Right == ""
	}) {
		return "Run"
	}
	return "Open"
}

type SearchRef struct {
	*uiview.PopupList
	*SearchPopup
}
