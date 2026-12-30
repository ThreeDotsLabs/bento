package shipview

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	linesPad             unit.Dp = 12
	linesPadEdge         unit.Dp = 6
	linesHeadPad         unit.Dp = 1
	linesHeadGap         unit.Dp = 10
	linesKindRow         unit.Dp = 26
	linesKindBar         unit.Dp = 6
	linesRowHeight       unit.Dp = 22
	linesBarHeight       unit.Dp = 10
	linesBarNarrow       unit.Dp = 6
	linesPartGap         unit.Dp = 2
	linesPartMin         unit.Dp = 2
	linesNameMin         unit.Dp = 140
	linesNameMax         unit.Dp = 400
	linesStatsWidth      unit.Dp = 112
	linesIndent                  = 2
	linesNarrow          unit.Dp = 560
	linesRowBleed        unit.Dp = 6
	linesHatchStep       unit.Dp = 5
	linesHatchWide       unit.Dp = 1.5
	linesPartRadius      unit.Dp = 2
	linesFigureGap       unit.Dp = 24
	linesFigureGapNarrow unit.Dp = 16
	linesColumnGap       unit.Dp = 10
	linesNarrowAbove     unit.Dp = 4
	linesNarrowBelow     unit.Dp = 5
	linesNarrowBar       unit.Dp = 2
)

const (
	linesButtonGap   unit.Dp = 6
	linesButtonUnder unit.Dp = 6
)

const (
	linesOther     = -1
	linesGenerated = -2
)

type LinesIn struct {
	ID        string
	Files     []gitdiff.File
	Scores    map[string]review.Score
	Order     []string
	Gen       int
	Read      bool
	Count     int
	Load      kit.Load
	Err       string
	Retry     func()
	Folded    bool
	SetFolded func(folded bool)
	FoldOf    keymap.Action
	Figures   bool
	Size      LinesSize
	Counted   bool
	Open      func(gtx layout.Context, dir string)
	On        string
	Bare      bool
	Still     bool
	Language  func(path string) string
	Of        LinesOf
}

type LinesSize struct{ Added, Deleted, Files int }

type LinesOf struct {
	Worktree core.ID
	Number   int
	Card     core.ID
}

type ChangedLines struct {
	retry       widget.Clickable
	fold        kit.ActionClick
	more, fewer gesture.Click
	of          LinesOf
	all         bool
	clicks      map[string]*gesture.Click
	keys        bool
	cursor      string
	tips        map[string]*kit.Tooltip

	key      linesKey
	counted  bool
	failed   bool
	sum      review.Summary
	rows     []linesRow
	builtAll bool
	built    bool
	letters  int
	figures  []linesFigure
	also     string
	longest  int
	none     string
	head     linesHead
	ids      linesIDs

	shown map[string]float64
	at    time.Time

	monoFor unit.Metric
	monoW   int
}

type linesKey struct {
	files, scores, order       int
	filesAt, scoresAt, orderAt unsafe.Pointer
	gen                        int
	language                   bool
}

type linesRow struct {
	id                string
	row               review.SummaryRow
	rest, fewer       bool
	head              bool
	depth             int
	lead, last, tail  string
	dir               string
	tip               string
	tipID, statsTipID string
	parts             []linesPart
	spans             []barSpan
	lines             []int
}

type linesPart struct {
	slot  int
	lines int
	tipID string
	tip   string
}

type linesFigure struct {
	label, number  string
	id, tipID      string
	tip            string
	added, deleted int
	share          float32
}

func (b *ChangedLines) LanguageSlots() map[string]int {
	out := map[string]int{}
	for _, l := range b.sum.Languages {
		out[l.Name] = l.Slot
	}
	return out
}

func (b *ChangedLines) FoldTag() event.Tag { return &b.fold.Clickable }

func (b *ChangedLines) BarLengths() map[string]float64 {
	out := make(map[string]float64, len(b.shown))
	for id, v := range b.shown {
		if b.hasRow(id) {
			out[id] = v
		}
	}
	return out
}

func (b *ChangedLines) count(in LinesIn) (review.Summary, bool) {
	if in.Of != b.of {
		b.of, b.all, b.clicks, b.at, b.built, b.cursor = in.Of, false, nil, time.Time{}, false, ""
		clear(b.shown)
	}
	k := linesKey{files: len(in.Files), filesAt: SliceAt(in.Files), scores: len(in.Scores), scoresAt: mapAt(in.Scores),
		order: len(in.Order), orderAt: SliceAt(in.Order), gen: in.Gen, language: in.Language != nil}
	if b.counted && b.key == k {
		return b.sum, !b.failed
	}
	language := in.Language
	if language == nil {
		language = lang.CountedAs
	}
	var s review.Summary
	_, ok := crash.Catch("count a change's lines", func() {
		s = review.Summarize(in.Files, in.Scores, language, in.Order)
	})
	b.key, b.counted, b.failed, b.sum, b.built = k, true, !ok, s, false
	b.none = ""
	if ok && s.Files > 0 && s.Lines() == 0 {
		b.none = linesNone(s)
	}
	return s, ok
}

func (b *ChangedLines) build(in LinesIn) {
	if b.built && b.builtAll == b.all {
		return
	}
	s := b.sum
	b.built, b.builtAll = true, b.all
	b.figures = linesFigures(in.ID, s)
	b.also = linesAlso(s)
	b.rows = b.rowsFor(in, s, b.all)
	b.letters = linesLetters(b.rows)
	if len(s.Rest) > 0 {
		b.letters = max(b.letters, linesLetters(b.rowsFor(in, s, !b.all)))
	}
	b.longest = max(1, s.RestRow().Lines())
	for _, r := range s.Rows {
		b.longest = max(b.longest, r.Lines())
	}
	for id := range b.shown {
		if !b.hasRow(id) {
			delete(b.shown, id)
		}
	}
}

func (b *ChangedLines) rowsFor(in LinesIn, s review.Summary, all bool) []linesRow {
	var rows []linesRow
	leaf := func(r review.SummaryRow, said string, depth int) {
		name := r.Name(s.Start)
		row := linesRow{id: in.ID + ":row:" + name, row: r, depth: depth, tip: linesRowTip(linesWhere(r, s), r)}
		row.tipID, row.statsTipID = "tooltip:"+row.id, "tooltip:"+row.id+":stats"
		row.lead, row.last, row.tail = linesNameParts(said)
		if r.Path != "" && r.Path+"/" != s.Start {
			row.dir = r.Path + "/"
		}
		row.parts = linesParts("tooltip:"+in.ID+":part:"+name+":", r, s)
		for _, p := range row.parts {
			row.lines = append(row.lines, p.lines)
		}
		rows = append(rows, row)
	}
	named := s.Rows
	if all {
		named = append(append([]review.SummaryRow{}, s.Rows...), s.Rest...)
	}
	for _, it := range linesTree(named).flat(0, nil) {
		n := it.node
		if n.row != nil {
			leaf(*n.row, n.name, it.depth)
			continue
		}
		row := linesRow{id: in.ID + ":dir:" + n.path, head: true, depth: it.depth, lead: n.name, tip: n.path, tipID: "tooltip:" + in.ID + ":dir:" + n.path}
		if n.path+"/" != s.Start {
			row.dir = n.path + "/"
		}
		rows = append(rows, row)
	}
	switch {
	case len(s.Rest) == 0:
	case all:
		rows = append(rows, linesRow{id: in.ID + ":fewer", fewer: true})
	default:
		r := s.RestRow()
		where := counted(len(s.Rest), "smaller directory", "smaller directories")
		row := linesRow{id: in.ID + ":more", row: r, rest: true, last: counted(len(s.Rest), "more directory", "more directories"),
			tip: linesRowTip(where, r), tipID: "tooltip:" + in.ID + ":more", statsTipID: "tooltip:" + in.ID + ":more:stats", parts: linesParts("tooltip:"+in.ID+":part:more:", r, s)}
		for _, p := range row.parts {
			row.lines = append(row.lines, p.lines)
		}
		rows = append(rows, row)
	}
	return rows
}

func linesLetters(rows []linesRow) int {
	n := 0
	for i := range rows {
		r := &rows[i]
		if r.fewer {
			continue
		}
		n = max(n, r.depth*linesIndent+utf8.RuneCountInString(r.lead)+utf8.RuneCountInString(r.last)+utf8.RuneCountInString(r.tail))
	}
	return n
}

type linesNode struct {
	name, path     string
	row            *review.SummaryRow
	kids           []*linesNode
	written, lines int
}

type linesItem struct {
	node  *linesNode
	depth int
}

func linesTree(rows []review.SummaryRow) *linesNode {
	root := &linesNode{}
	for i := range rows {
		r := &rows[i]
		at := root
		if r.Path != "" {
			for _, seg := range strings.Split(r.Path, "/") {
				at = at.kid(seg, seg)
			}
		}
		if r.Own || at == root {
			at = at.kid("./", "")
		}
		at.row = r
	}
	root.settle()
	return root
}

func (n *linesNode) kid(name, seg string) *linesNode {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	k := &linesNode{name: name, path: n.path}
	if seg != "" {
		k.path = strings.TrimPrefix(n.path+"/"+seg, "/")
	}
	n.kids = append(n.kids, k)
	return k
}

func (n *linesNode) settle() {
	if n.row != nil {
		n.written, n.lines = n.row.Written(), n.row.Lines()
	}
	for _, k := range n.kids {
		for k.row == nil && len(k.kids) == 1 {
			only := k.kids[0]
			if only.name == "./" {
				k.name += "/"
			} else {
				k.name += "/" + only.name
			}
			k.path, k.row, k.kids = only.path, only.row, only.kids
		}
		k.settle()
		n.written, n.lines = n.written+k.written, n.lines+k.lines
	}
	slices.SortStableFunc(n.kids, func(a, b *linesNode) int {
		return cmp.Or(cmp.Compare(b.written, a.written), cmp.Compare(b.lines, a.lines))
	})
}

func (n *linesNode) flat(depth int, into []linesItem) []linesItem {
	for _, k := range n.kids {
		into = append(into, linesItem{node: k, depth: depth})
		into = k.flat(depth+1, into)
	}
	return into
}

func linesFigures(id string, s review.Summary) []linesFigure {
	var out []linesFigure
	add := func(key, label string, n, deleted int, tip string) {
		if n > 0 {
			out = append(out, linesFigure{label: label, number: Thousands(n), id: id + ":" + key, tipID: "tooltip:" + id + ":" + key, tip: tip,
				added: n - deleted, deleted: deleted, share: float32(n) / float32(s.Lines())})
		}
	}
	add("code", "Code", s.Code, s.CodeDeleted, "Written, and not a test: "+counted(s.Code, "line", "lines"))
	add("tests", "Tests", s.Tests, s.TestsDeleted, "Tests and fixtures: "+counted(s.Tests, "line", "lines"))
	add("generated", "Generated", s.Generated, s.GeneratedDeleted, "Generated, lock files and vendored: "+counted(s.Generated, "line", "lines")+" in "+counted(s.GeneratedFiles, "file", "files"))
	return out
}

func linesAlso(s review.Summary) string {
	if s.Binary == 0 || s.Lines() == 0 {
		return ""
	}
	return "and " + linesBinaryWords(s)
}

func linesBinaryWords(s review.Summary) string {
	if s.Images == s.Binary {
		return counted(s.Binary, "image", "images")
	}
	return counted(s.Binary, "binary file", "binary files")
}

func linesNone(s review.Summary) string {
	switch {
	case s.Binary == s.Files:
		return linesBinaryWords(s) + ", no lines"
	case s.Moved == s.Files:
		return counted(s.Files, "file moved", "files moved") + ", no lines changed"
	}
	return counted(s.Files, "file", "files") + ", no lines changed"
}

func linesWhere(r review.SummaryRow, s review.Summary) string {
	name := strings.TrimSuffix(r.Name(s.Start), "/")
	if name == "." {
		name = strings.TrimSuffix(s.Start, "/")
		if name == "" {
			name = "the repository's top"
		}
	}
	if r.Own {
		return name + " (its own files)"
	}
	return name
}

func linesRowTip(where string, r review.SummaryRow) string {
	s := where + ": " + counted(r.Lines(), "changed line", "changed lines") + " in " + counted(r.Files, "file", "files") +
		" (" + linesPlusMinus(r.Added, r.Deleted) + ")"
	switch {
	case r.Generated == 0:
	case r.Generated == r.Lines():
		s += ", all of them " + linesMadeWords(r.Made)
	default:
		s += ", " + Thousands(r.Generated) + " of them " + linesMadeWords(r.Made)
	}
	return s
}

func linesPlusMinus(added, deleted int) string {
	switch {
	case deleted == 0:
		return "+" + Thousands(added)
	case added == 0:
		return "−" + Thousands(deleted)
	}
	return "+" + Thousands(added) + " −" + Thousands(deleted)
}

func linesMadeWords(m review.SummaryMade) string {
	var kinds []string
	if m.Generated > 0 {
		kinds = append(kinds, "generated")
	}
	if m.Lock > 0 {
		kinds = append(kinds, "in lock files")
	}
	if m.Vendored > 0 {
		kinds = append(kinds, "vendored")
	}
	switch len(kinds) {
	case 0:
		return "generated"
	case 1:
		return kinds[0]
	}
	return strings.Join(kinds[:len(kinds)-1], ", ") + " or " + kinds[len(kinds)-1]
}

func linesShare(lines, total int) string {
	if total <= 0 {
		return ""
	}
	pct := (lines*100 + total/2) / total
	if pct < 1 {
		return ""
	}
	return ", " + uiview.Itoa(pct) + "% of the change"
}

func linesParts(at string, r review.SummaryRow, s review.Summary) []linesPart {
	total := s.Lines()
	parts := make([]linesPart, 0, len(r.Parts)+1)
	for _, p := range r.Parts {
		what, key := p.Language, p.Language
		if p.Slot < 0 {
			what, key = linesOtherNames(s), "other"
		}
		parts = append(parts, linesPart{slot: p.Slot, lines: p.Lines, tipID: at + key,
			tip: what + ": " + counted(p.Lines, "line", "lines") + linesShare(p.Lines, total)})
	}
	if r.Generated > 0 {
		parts = append(parts, linesPart{slot: linesGenerated, lines: r.Generated, tipID: at + "generated",
			tip: linesMadeTitle(r.Made) + ": " + counted(r.Generated, "line", "lines") + linesShare(r.Generated, total) + linesMadeSplit(r.Made)})
	}
	return parts
}

func linesMadeTitle(m review.SummaryMade) string {
	switch {
	case m.Lock == 0 && m.Vendored == 0:
		return "Generated"
	case m.Generated == 0 && m.Vendored == 0:
		return "Lock files"
	case m.Generated == 0 && m.Lock == 0:
		return "Vendored"
	}
	var kinds []string
	if m.Generated > 0 {
		kinds = append(kinds, "generated")
	}
	if m.Lock > 0 {
		kinds = append(kinds, "lock files")
	}
	if m.Vendored > 0 {
		kinds = append(kinds, "vendored")
	}
	said := strings.Join(kinds[:len(kinds)-1], ", ") + " and " + kinds[len(kinds)-1]
	return strings.ToUpper(said[:1]) + said[1:]
}

func linesMadeSplit(m review.SummaryMade) string {
	var kinds []string
	if m.Generated > 0 {
		kinds = append(kinds, counted(m.Generated, "line", "lines")+" generated")
	}
	if m.Lock > 0 {
		kinds = append(kinds, counted(m.Lock, "line", "lines")+" in lock files")
	}
	if m.Vendored > 0 {
		kinds = append(kinds, counted(m.Vendored, "line", "lines")+" vendored")
	}
	if len(kinds) < 2 {
		return ""
	}
	return "; " + strings.Join(kinds, ", ")
}

func linesOtherNames(s review.Summary) string {
	names := strings.Join(s.OtherNames, ", ")
	if len(s.OtherEndings) == 0 {
		if names == "" {
			return "Other"
		}
		return names
	}
	ends := strings.Join(s.OtherEndings[:min(len(s.OtherEndings), 4)], ", ")
	if len(s.OtherEndings) > 4 {
		ends += ", …"
	}
	if names == "" {
		return "Files of no known language (" + ends + ")"
	}
	return names + " and files of no known language (" + ends + ")"
}

func linesNameParts(name string) (lead, last, tail string) {
	if name == "./" {
		return "", name, ""
	}
	if strings.HasSuffix(name, "/") {
		name, tail = strings.TrimSuffix(name, "/"), "/"
	}
	i := strings.LastIndexByte(name, '/')
	return name[:i+1], name[i+1:], tail
}

func midCut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 3 {
		return "…"
	}
	tail := max(2, (n-1)*6/10)
	head := max(1, n-1-tail)
	tail = n - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

func segCut(lead string, n int) string {
	count := utf8.RuneCountInString
	if count(lead) <= n {
		return lead
	}
	segs := strings.Split(strings.TrimSuffix(lead, "/"), "/")
	fit := func(head string) string {
		room, tail := n-count(head), ""
		for i := len(segs) - 1; i >= 1; i-- {
			next := segs[i] + "/" + tail
			if count(next) > room {
				break
			}
			tail = next
		}
		if tail == "" {
			return ""
		}
		return head + tail
	}
	if s := fit(segs[0] + "/…/"); s != "" {
		return s
	}
	if s := fit("…/"); s != "" {
		return s
	}
	return "…/"
}

func fitSegs(lead, last, tail string, n int) (string, string) {
	count := utf8.RuneCountInString
	if count(lead)+count(last)+count(tail) <= n {
		return lead, last
	}
	room := n - count(last) - count(tail)
	switch {
	case lead == "":
		return "", midCut(last, n-count(tail))
	case room >= 2:
		return segCut(lead, room), last
	}
	return "…/", midCut(last, max(n-2-count(tail), 1))
}

type barSpan struct{ X0, X1 int }

func barSpans(into []barSpan, lines []int, length, gap, floor int) []barSpan {
	n := len(lines)
	out := into[:0]
	if n == 0 {
		return out
	}
	avail := max(length-gap*(n-1), n*floor)
	var fixed [16]bool
	if n > len(fixed) {
		n = len(fixed)
		lines = lines[:n]
	}
	rest, sum := avail, 0
	for again := true; again; {
		again = false
		rest, sum = avail, 0
		for i, l := range lines {
			if fixed[i] {
				rest -= floor
			} else {
				sum += l
			}
		}
		for i, l := range lines {
			if !fixed[i] && (sum <= 0 || rest*l < floor*sum) {
				fixed[i], again = true, true
			}
		}
	}
	x, acc, taken := 0, 0, 0
	for i, l := range lines {
		w := floor
		if !fixed[i] {
			acc += l
			w = rest*acc/sum - taken
			taken += w
		}
		out = append(out, barSpan{X0: x, X1: x + w})
		x += w + gap
	}
	return out
}

func partFill(slot int) color.NRGBA {
	switch {
	case slot == linesGenerated:
		return theme.FlameNeutral
	case slot < 0 || slot >= len(theme.PerfSeries):
		return theme.PerfOther
	}
	return theme.PerfSeries[slot]
}

func linesIsNarrow(gtx layout.Context) bool {
	return gtx.Constraints.Max.X < gtx.Dp(linesNarrow)
}

func (b *ChangedLines) Layout(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	if b.retry.Clicked(gtx) && in.Retry != nil {
		in.Retry()
	}
	gtx.Constraints.Min = image.Point{}
	switch {
	case !in.Read && in.Err != "":
		return b.framed(u, gtx, in, linesPad, func(gtx layout.Context) layout.Dimensions { return b.failedRead(u, gtx, in) })
	case in.Folded && !in.Figures:
		return layout.Dimensions{}
	case !in.Read:
		return b.framed(u, gtx, in, linesPad, func(gtx layout.Context) layout.Dimensions { return b.counting(u, gtx, in) })
	}
	s, ok := b.count(in)
	if !ok || s.Files == 0 {
		return layout.Dimensions{}
	}
	if s.Lines() == 0 {
		if !in.Figures {
			return layout.Dimensions{}
		}
		return b.framed(u, gtx, in, linesPad, func(gtx layout.Context) layout.Dimensions {
			return u.Area(in.ID+":no-lines", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, b.none).Layout)(gtx)
		})
	}
	b.build(in)
	if in.Figures {
		return b.framed(u, gtx, in, linesPadEdge, func(gtx layout.Context) layout.Dimensions { return b.figuresOf(u, gtx, in) })
	}
	return b.framed(u, gtx, in, linesPadEdge, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.first(u, gtx, in) }),
			kit.Vspace(linesHeadGap),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.rowsOf(u, gtx, in) }),
		)
	})
}

func linesGround() color.NRGBA { return theme.Surface }

func (b *ChangedLines) framed(u *ShipView, gtx layout.Context, in LinesIn, edge unit.Dp, w layout.Widget) layout.Dimensions {
	return u.Area(in.ID, func(gtx layout.Context) layout.Dimensions {
		wide := func(gtx layout.Context) layout.Dimensions {
			d := w(gtx)
			d.Size.X = gtx.Constraints.Max.X
			return d
		}
		if in.Bare {
			return wide(gtx)
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.BoxFace(gtx, gtx.Constraints.Min, theme.Border, linesGround())
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: edge, Bottom: edge, Left: linesPad, Right: linesPad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return wide(gtx)
				})
			},
		)
	})(gtx)
}

func (b *ChangedLines) counting(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	words := "Counting the files…"
	if in.Count > 0 {
		words = "Counting " + counted(in.Count, "file", "files") + "…"
	}
	return u.UnderLoad(gtx, in.ID+":wait", in.Load, layout.Inset{}, u.Area(in.ID+":counting", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, words).Layout))
}

func (b *ChangedLines) failedRead(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	why := strings.TrimRight(strings.TrimSpace(in.Err), ".")
	return kit.WordsThen(gtx, theme.Pad,
		func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Couldn't read the files: "+why+".")
			l.MaxLines = 3
			return u.Area(in.ID+":failed", l.Layout)(gtx)
		},
		func(gtx layout.Context) layout.Dimensions {
			if in.Retry == nil {
				return layout.Dimensions{}
			}
			return u.Link(gtx, &b.retry, in.ID+":retry", "Retry")
		},
	)
}

func (b *ChangedLines) first(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	width, y := gtx.Constraints.Max.X, gtx.Dp(linesHeadPad)
	narrow := linesIsNarrow(gtx)
	return u.Area(b.idsOf(in.ID).figures, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		for i := range b.figures {
			at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			y += b.kind(u, gtx, &b.figures[i], width, narrow)
			at.Pop()
		}
		if b.also != "" {
			at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			y += u.Area(in.ID+":also", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, b.also).Layout)(gtx).Size.Y
			at.Pop()
		}
		return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(linesHeadPad))}
	})(gtx)
}

func (b *ChangedLines) kind(u *ShipView, gtx layout.Context, f *linesFigure, width int, narrow bool) int {
	h, barH := gtx.Dp(linesKindRow), gtx.Dp(linesKindBar)
	gap := gtx.Dp(linesColumnGap)
	nameW, statsW := b.nameWidth(u, gtx, width), gtx.Dp(linesStatsWidth)
	x, track, barY := nameW+gap, width-nameW-statsW-2*gap, (h-barH)/2
	line := h
	if narrow {
		x, track, barY = 0, width, h-gtx.Dp(linesNarrowBar)
		h = barY + barH + gtx.Dp(linesNarrowBelow)
	}
	gtx.Constraints = layout.Exact(image.Pt(width, h))
	u.Tipped(gtx, f.tipID, f.tip, u.Area(f.id, func(gtx layout.Context) layout.Dimensions {
		midAt(gtx, 0, line, false, u.Label(theme.FontUI, theme.TextSize, theme.Text, f.label).Layout)
		midAt(gtx, width, line, true, func(gtx layout.Context) layout.Dimensions { return u.linesStats(gtx, f.added, f.deleted) })
		if track > 0 {
			r, bar := gtx.Dp(linesPartRadius), image.Rect(x, barY, x+track, barY+barH)
			kit.FillRoundRectAt(gtx, bar, theme.Mix(linesGround(), theme.Text, 0.07), r)
			bar.Max.X = x + min(max(int(float32(track)*f.share), 2*r), track)
			kit.FillRoundRectAt(gtx, bar, theme.TextDim, r)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}))
	return h
}

func (u *ShipView) linesStats(gtx layout.Context, added, deleted int) layout.Dimensions {
	x, h, base := 0, 0, 0
	say := func(n int, sign string, ink color.NRGBA) {
		if n == 0 {
			return
		}
		if x > 0 {
			x += gtx.Dp(theme.PadSmall)
		}
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, ink, sign+Thousands(n)).Layout(gtx)
		at.Pop()
		x, h, base = x+d.Size.X, d.Size.Y, d.Baseline
	}
	say(added, "+", theme.StatusColor(core.Done))
	say(deleted, "−", theme.Danger)
	return layout.Dimensions{Size: image.Pt(x, h), Baseline: base}
}

func (b *ChangedLines) figuresOf(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	gap := gtx.Dp(linesFigureGap)
	if linesIsNarrow(gtx) {
		gap = gtx.Dp(linesFigureGapNarrow)
	}
	gtx.Constraints.Min = image.Point{}
	x, h := 0, 0
	for i := range b.figures {
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := b.figure(u, gtx, &b.figures[i])
		at.Pop()
		x, h = x+d.Size.X+gap, max(h, d.Size.Y)
	}
	if b.also != "" {
		m := op.Record(gtx.Ops)
		d := u.Area(in.ID+":also", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, b.also).Layout)(gtx)
		call := m.Stop()
		at := op.Offset(image.Pt(x, max(h-d.Size.Y, 0))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		at.Pop()
		x += d.Size.X + gap
	}
	return layout.Dimensions{Size: image.Pt(max(x-gap, 0), h)}
}

func LinesFoldLabel(folded bool) string {
	if folded {
		return "Show Changed Lines"
	}
	return "Hide Changed Lines"
}

type linesIDs struct {
	of, fold, size, figures string
}

func (b *ChangedLines) idsOf(id string) *linesIDs {
	if b.ids.of != id || b.ids.fold == "" {
		b.ids = linesIDs{of: id, fold: id + ":fold", size: id + ":size", figures: id + ":figures"}
	}
	return &b.ids
}

type linesHead struct {
	size           LinesSize
	none           string
	added, deleted string
	files          string
	words          string
	made           bool
}

func (h *linesHead) say(size LinesSize, none string) {
	if h.made && h.size == size && h.none == none {
		return
	}
	*h = linesHead{size: size, none: none, made: true, added: "+" + Thousands(size.Added), deleted: "−" + Thousands(size.Deleted),
		files: "in " + kit.Plural(size.Files, "file", "files")}
	if none != "" {
		h.files += " · " + none
	}
	h.words = h.added + " " + h.deleted + " " + h.files
}

func (h *linesHead) draw(u *ShipView, gtx layout.Context, ink color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.LabelledBox(h.words, func(gtx layout.Context) layout.Dimensions {
		added, deleted := theme.StatusColor(core.Done), theme.Danger
		if h.size.Added == 0 {
			added = theme.TextDim
		}
		if h.size.Deleted == 0 {
			deleted = theme.TextDim
		}
		x, gap := 0, gtx.Dp(5)
		var d layout.Dimensions
		say := func(ink color.NRGBA, words string) {
			at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			d = u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, ink, words).Layout(gtx)
			at.Pop()
			x += d.Size.X + gap
		}
		say(added, h.added)
		say(deleted, h.deleted)
		say(ink, h.files)
		d.Size.X = x - gap
		return d
	})(gtx)
}

func (b *ChangedLines) Head(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	if b.fold.Clicked(gtx) && in.SetFolded != nil {
		in.SetFolded(!in.Folded)
	}
	gtx.Constraints.Min = image.Point{}
	if in.Figures {
		return layout.Dimensions{}
	}
	size, none, button := in.Size, "", in.SetFolded != nil
	if in.Read {
		s, ok := b.count(in)
		if in.Counted {
			if !ok || s.Files == 0 {
				return layout.Dimensions{}
			}
			size = LinesSize{Added: s.Added, Deleted: s.Deleted, Files: s.Files}
		}
		switch {
		case !ok || s.Files == 0:
			button = false
		case s.Lines() == 0:
			button, none = false, b.none
		default:
			b.build(in)
		}
	}
	b.head.say(size, none)
	if !button {
		return u.Area(b.idsOf(in.ID).size, func(gtx layout.Context) layout.Dimensions { return b.head.draw(u, gtx, theme.TextDim) })(gtx)
	}
	return b.button(u, gtx, in)
}

func (b *ChangedLines) button(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	ids := b.idsOf(in.ID)
	c, open := u.For(&b.fold, in.FoldOf), !in.Folded
	r := kit.ButtonRadius(gtx)
	return u.Ringed(gtx, c, r, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(ids.fold, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(open).Add(gtx.Ops)
			held, over := u.Held(c, ids.fold), c.Hovered()
			ink := theme.TextDim
			if over || open {
				ink = theme.Text
			}
			t := u.Tip(ids.fold)
			m := op.Record(gtx.Ops)
			d := u.HoverArea(gtx, t, func(gtx layout.Context) layout.Dimensions {
				return kit.ButtonInset(kit.ButtonSmall).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return b.buttonBody(u, gtx, in, ink) })
			})
			call := m.Stop()
			kit.PlainFace(gtx, d.Size, over, held)
			call.Add(gtx.Ops)
			if t.Showing(gtx.Now) {
				u.TipWithBox(gtx, ids.fold, LinesFoldLabel(in.Folded), u.KeyOf(in.FoldOf), kit.TipBelow, d.Size)
			}
			return d
		}))
	})
}

func (b *ChangedLines) buttonBody(u *ShipView, gtx layout.Context, in LinesIn, ink color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	wd := b.head.draw(u, gtx, ink)
	said := m.Stop()
	side, gap := gtx.Dp(theme.IconChevron), gtx.Dp(linesButtonGap)
	h := max(wd.Size.Y, side)
	ic := u.Icons().Expanded
	if in.Folded {
		ic = u.Icons().Collapsed
	}
	room := side / 4
	at := op.Offset(image.Pt(-room, (h-side)/2)).Push(gtx.Ops)
	kit.SmallIconColour(gtx, ic, theme.IconChevron, ink)
	at.Pop()
	x := side - 2*room + gap
	top := (h - wd.Size.Y) / 2
	at = op.Offset(image.Pt(x, top)).Push(gtx.Ops)
	said.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: image.Pt(x+wd.Size.X, h), Baseline: h - top - wd.Size.Y + wd.Baseline}
}

func (b *ChangedLines) press(u *ShipView, gtx layout.Context, c *gesture.Click, id string, door, on, keyed bool, pressed func(), body layout.Widget) layout.Dimensions {
	for {
		e, ok := c.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			pressed()
		}
	}
	m := op.Record(gtx.Ops)
	inner := op.Record(gtx.Ops)
	d := body(gtx)
	drawn := inner.Stop()
	area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	semantic.LabelOp(id).Add(gtx.Ops)
	if door {
		semantic.SelectedOp(on).Add(gtx.Ops)
	}
	c.Add(gtx.Ops)
	drawn.Add(gtx.Ops)
	area.Pop()
	call := m.Stop()
	held, over := c.Pressed() && c.Hovered(), c.Hovered()
	if held {
		u.PressedIDs = append(u.PressedIDs, id)
	}
	fill := linesRowFill(on, held, over)
	if keyed {
		fill = theme.Selected
		u.RowFilled()
	}
	if fill.A > 0 {
		bleed := gtx.Dp(linesRowBleed)
		kit.FillRoundRectAt(gtx, image.Rect(-bleed, 0, d.Size.X+bleed, d.Size.Y), fill, gtx.Dp(theme.Radius))
	}
	call.Add(gtx.Ops)
	return d
}

func (b *ChangedLines) figure(u *ShipView, gtx layout.Context, f *linesFigure) layout.Dimensions {
	return u.Tipped(gtx, f.tipID, f.tip, u.Area(f.id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.label).Layout),
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, f.number).Layout),
		)
	}))
}

func drawPart(gtx layout.Context, r image.Rectangle, slot int) {
	kit.FillRoundRectAt(gtx, r, partFill(slot), gtx.Dp(linesPartRadius))
	if slot != linesGenerated || !theme.MoreContrast() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	h := r.Dy()
	origin := f32.Pt(float32(r.Min.X), float32(r.Max.Y))
	defer op.Affine(f32.Affine2D{}.Shear(origin, -math.Pi/4, 0)).Push(gtx.Ops).Pop()
	step, wide := gtx.Dp(linesHatchStep), max(gtx.Dp(linesHatchWide), 1)
	for x := r.Min.X - h; x < r.Max.X; x += step {
		kit.FillRectAt(gtx, image.Rect(x, r.Min.Y, x+wide, r.Max.Y), theme.TextDim)
	}
}

func (b *ChangedLines) letter(u *ShipView, gtx layout.Context) int {
	if b.monoW > 0 && b.monoFor == gtx.Metric {
		return b.monoW
	}
	const sample = "0000000000"
	m := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(1<<16, 1<<16)}
	w := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, sample).Layout(mgtx).Size.X
	m.Stop()
	b.monoFor, b.monoW = gtx.Metric, max((w+len(sample)-1)/len(sample), 1)
	return b.monoW
}

func (b *ChangedLines) rowsOf(u *ShipView, gtx layout.Context, in LinesIn) layout.Dimensions {
	narrow := linesIsNarrow(gtx)
	width := gtx.Constraints.Max.X
	dt := gtx.Now.Sub(b.at)
	if b.at.IsZero() || dt < 0 {
		dt = 0
	}
	b.at = gtx.Now
	if b.shown == nil {
		b.shown = map[string]float64{}
	}
	b.rowKeys(gtx, in)
	keyed := gtx.Source.Focused(&b.keys) && u.Modal() == ""
	if keyed {
		u.LinesKeys, u.linesBox, u.linesKeysIn = &b.keys, b, in
	}
	moving := false
	y := 0
	for i := range b.rows {
		r := &b.rows[i]
		target := float64(r.row.Lines()) * 1000 / float64(b.longest)
		shown, seen := b.shown[r.id]
		still := r.fewer || r.head
		switch {
		case still:
		case !seen || in.Still || uiview.StillFrames:
			shown = target
		default:
			shown = uiview.Chase(shown, target, dt, uiview.TauCalm)
		}
		if !still {
			b.shown[r.id] = shown
			moving = moving || shown != target
		}
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		rgtx := gtx
		rgtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		d := b.rowOf(u, rgtx, in, r, shown/1000, narrow, keyed && r.id == b.cursor)
		st.Pop()
		y += d.Size.Y
	}
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	} else {
		b.at = time.Time{}
	}
	size := image.Pt(width, y)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &b.keys)
	area.Pop()
	pass.Pop()
	return layout.Dimensions{Size: size}
}

func (b *ChangedLines) pressable(in LinesIn, r *linesRow) bool {
	return r.fewer || r.rest || r.dir != "" && in.Open != nil
}

func (b *ChangedLines) cursorAt(in LinesIn) int {
	first, on := -1, -1
	for i := range b.rows {
		r := &b.rows[i]
		if !b.pressable(in, r) {
			continue
		}
		if r.id == b.cursor {
			return i
		}
		if first < 0 {
			first = i
		}
		if on < 0 && r.dir != "" && in.On != "" && in.On == LinesFilterOf(r.dir) {
			on = i
		}
	}
	if on >= 0 {
		return on
	}
	return first
}

func (b *ChangedLines) rowKeys(gtx layout.Context, in LinesIn) {
	tag := &b.keys
	if at := b.cursorAt(in); at >= 0 {
		b.cursor = b.rows[at].id
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameReturn},
			key.Filter{Focus: tag, Name: key.NameEnter},
			key.Filter{Focus: tag, Name: key.NameSpace},
		)
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			b.listKey(gtx, in, e.Name)
		}
	}
}

func (b *ChangedLines) listKey(gtx layout.Context, in LinesIn, k key.Name) {
	at := b.cursorAt(in)
	if at < 0 {
		return
	}
	switch k {
	case key.NameUpArrow, key.NameDownArrow:
		step := 1
		if k == key.NameUpArrow {
			step = -1
		}
		for i := at + step; i >= 0 && i < len(b.rows); i += step {
			if b.pressable(in, &b.rows[i]) {
				b.cursor = b.rows[i].id
				return
			}
		}
	default:
		b.pressRow(gtx, in, &b.rows[at])
	}
}

func (u *ShipView) PressLinesKey(gtx layout.Context, k key.Name) {
	if u.linesBox != nil {
		u.linesBox.listKey(gtx, u.linesKeysIn, k)
	}
}

func (b *ChangedLines) pressRow(gtx layout.Context, in LinesIn, r *linesRow) {
	switch {
	case r.fewer:
		b.all, b.cursor = false, in.ID+":more"
	case r.rest:
		b.all, b.cursor = true, in.ID+":fewer"
	case r.dir != "" && in.Open != nil:
		in.Open(gtx, r.dir)
	}
}

func (b *ChangedLines) hasRow(id string) bool {
	for i := range b.rows {
		if b.rows[i].id == id {
			return true
		}
	}
	return false
}

func (b *ChangedLines) click(id string) *gesture.Click {
	if b.clicks == nil {
		b.clicks = map[string]*gesture.Click{}
	}
	c, ok := b.clicks[id]
	if !ok {
		c = &gesture.Click{}
		b.clicks[id] = c
	}
	return c
}

func (b *ChangedLines) tip(id string) *kit.Tooltip {
	if b.tips == nil {
		b.tips = map[string]*kit.Tooltip{}
	}
	t, ok := b.tips[id]
	if !ok {
		t = &kit.Tooltip{}
		b.tips[id] = t
	}
	return t
}

func (b *ChangedLines) rowOf(u *ShipView, gtx layout.Context, in LinesIn, r *linesRow, frac float64, narrow, keyed bool) layout.Dimensions {
	var c *gesture.Click
	door := false
	switch {
	case r.fewer:
		c = &b.fewer
	case r.rest:
		c = &b.more
	case r.dir != "" && in.Open != nil:
		c, door = b.click(r.id), true
	}
	body := func(gtx layout.Context) layout.Dimensions {
		if narrow {
			return b.rowNarrow(u, gtx, r, frac)
		}
		return b.rowWide(u, gtx, r, frac)
	}
	if c == nil {
		return u.Area(r.id, body)(gtx)
	}
	on := door && in.On != "" && in.On == LinesFilterOf(r.dir)
	return b.rowKeyBox(u, gtx, r, keyed, func(gtx layout.Context) layout.Dimensions {
		return b.press(u, gtx, c, r.id, door, on, keyed, func() { b.pressRow(gtx, in, r) }, body)
	})
}

func (b *ChangedLines) rowKeyBox(u *ShipView, gtx layout.Context, r *linesRow, keyed bool, w layout.Widget) layout.Dimensions {
	if r.tip == "" || !keyed {
		return w(gtx)
	}
	t := b.tip(r.id)
	dims := u.KeyRowArea(gtx, t, keyed, w)
	if !t.RingShowing(gtx.Now) {
		return dims
	}
	u.TooltipBox(gtx, r.tipID+":keys", dims.Size, kit.TipBelow, 320, func(gtx layout.Context) layout.Dimensions {
		lines := make([]layout.FlexChild, 0, 1+len(r.parts))
		lines = append(lines, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, r.tip).Layout))
		for i := range r.parts {
			p := &r.parts[i]
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							sz := image.Pt(gtx.Dp(10), gtx.Dp(6))
							drawPart(gtx, image.Rectangle{Max: sz}, p.slot)
							return layout.Dimensions{Size: sz}
						}),
						kit.Hspace(6),
						layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.tip).Layout),
					)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
	return dims
}

func linesRowFill(on, held, over bool) color.NRGBA {
	switch {
	case held:
		return theme.Pressed
	case on:
		return theme.SelectedInactive
	case over:
		return theme.Hover
	}
	return color.NRGBA{}
}

func (b *ChangedLines) rowWide(u *ShipView, gtx layout.Context, r *linesRow, frac float64) layout.Dimensions {
	width, h := gtx.Constraints.Max.X, gtx.Dp(linesRowHeight)
	gap := gtx.Dp(linesColumnGap)
	nameW := b.nameWidth(u, gtx, width)
	statsW := gtx.Dp(linesStatsWidth)
	if r.head {
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Tipped(gtx, r.tipID, r.tip, func(gtx layout.Context) layout.Dimensions { return b.name(u, gtx, r, width-statsW) })
		})
	}
	if r.fewer {
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		return layout.W.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Show fewer").Layout)
	}
	track := max(width-nameW-statsW-2*gap, 0)
	at := op.Offset(image.Pt(0, 0)).Push(gtx.Ops)
	ngtx := gtx
	ngtx.Constraints = layout.Exact(image.Pt(nameW, h))
	u.Tipped(ngtx, r.tipID, r.tip, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return b.name(u, gtx, r, nameW) })
	})
	at.Pop()

	barH := gtx.Dp(linesBarHeight)
	at = op.Offset(image.Pt(nameW+gap, (h-barH)/2)).Push(gtx.Ops)
	b.bar(u, gtx, r, track, barH, frac)
	at.Pop()

	at = op.Offset(image.Pt(width-statsW, 0)).Push(gtx.Ops)
	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(statsW, h))
	u.Tipped(sgtx, r.statsTipID, r.tip, func(gtx layout.Context) layout.Dimensions {
		return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return u.linesStats(gtx, r.row.Added, r.row.Deleted)
		})
	})
	at.Pop()
	return layout.Dimensions{Size: image.Pt(width, h)}
}

func (b *ChangedLines) nameWidth(u *ShipView, gtx layout.Context, width int) int {
	need := b.letters * b.letter(u, gtx)
	return min(max(need, gtx.Dp(linesNameMin)), gtx.Dp(linesNameMax), width*2/5)
}

func (b *ChangedLines) rowNarrow(u *ShipView, gtx layout.Context, r *linesRow, frac float64) layout.Dimensions {
	width := gtx.Constraints.Max.X
	if r.head {
		return layout.Inset{Top: linesNarrowAbove}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			d := u.Tipped(gtx, r.tipID, r.tip, func(gtx layout.Context) layout.Dimensions { return b.name(u, gtx, r, width) })
			d.Size.X = width
			return d
		})
	}
	if r.fewer {
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = width
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Show fewer").Layout(gtx)
		})
	}
	top, bottom := gtx.Dp(linesNarrowAbove), gtx.Dp(linesNarrowBelow)
	m := op.Record(gtx.Ops)
	sgtx := gtx
	sgtx.Constraints.Min = image.Point{}
	stats := u.linesStats(sgtx, r.row.Added, r.row.Deleted)
	call := m.Stop()
	nameW := max(width-stats.Size.X-gtx.Dp(theme.Pad), 0)

	at := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	ngtx := gtx
	ngtx.Constraints = layout.Constraints{Max: image.Pt(nameW, gtx.Constraints.Max.Y)}
	name := u.Tipped(ngtx, r.tipID, r.tip, func(gtx layout.Context) layout.Dimensions { return b.name(u, gtx, r, nameW) })
	at.Pop()
	line := max(name.Size.Y, stats.Size.Y)
	at = op.Offset(image.Pt(width-stats.Size.X, top+(line-stats.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()

	barH := gtx.Dp(linesBarNarrow)
	y := top + line + gtx.Dp(linesNarrowBar)
	at = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	b.bar(u, gtx, r, width, barH, frac)
	at.Pop()
	return layout.Dimensions{Size: image.Pt(width, y+barH+bottom)}
}

func (b *ChangedLines) name(u *ShipView, gtx layout.Context, r *linesRow, width int) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	if r.rest {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.last)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	letter := b.letter(u, gtx)
	indent := r.depth * linesIndent * letter
	n := max((width-indent)/letter, 4)
	mono := func(c color.NRGBA, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s == "" {
				return layout.Dimensions{}
			}
			return u.Label(theme.FontMono, theme.TextSizeMono, c, s).Layout(gtx)
		})
	}
	lead, last, tail := r.lead, r.last, r.tail
	if r.head {
		lead = strings.TrimSuffix(segCut(lead+"/", n+1), "/")
	} else {
		lead, last = fitSegs(lead, last, tail, n)
	}
	at := op.Offset(image.Pt(indent, 0)).Push(gtx.Ops)
	d := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, mono(theme.TextDim, lead), mono(theme.Text, last), mono(theme.TextDim, tail))
	at.Pop()
	d.Size.X += indent
	return d
}

func (b *ChangedLines) bar(u *ShipView, gtx layout.Context, r *linesRow, track, height int, frac float64) {
	if track <= 0 || len(r.parts) == 0 {
		return
	}
	length := int(float64(track)*frac + 0.5)
	r.spans = barSpans(r.spans, r.lines, length, gtx.Dp(linesPartGap), gtx.Dp(linesPartMin))
	for i, sp := range r.spans {
		p := &r.parts[i]
		if sp.X0 >= track {
			break
		}
		rect := image.Rect(0, 0, min(sp.X1, track)-sp.X0, height)
		at := op.Offset(image.Pt(sp.X0, 0)).Push(gtx.Ops)
		pgtx := gtx
		pgtx.Constraints = layout.Exact(rect.Max)
		u.TippedNow(pgtx, p.tipID, p.tip, func(gtx layout.Context) layout.Dimensions {
			drawPart(gtx, rect, p.slot)
			return layout.Dimensions{Size: rect.Max}
		})
		at.Pop()
	}
}

func (u *ShipView) LinesCursorForTest() string {
	if u.linesBox == nil {
		return ""
	}
	return u.linesBox.cursor
}
