package ui

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

var mdListRE = regexp.MustCompile(`^((?:[ \t]*>)*[ \t]*)([-*+]|(\d{1,9})([.)]))([ \t]+)(\[[ xX]\]([ \t]+|$))?`)

var mdBreakRE = regexp.MustCompile(`^[ \t]*(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,})$`)

var mdQuoteRE = regexp.MustCompile(`^(?:[ \t]*>)+[ \t]?`)

func mdOn(st *editorState) bool { return st.buf != nil && isMarkdownPath(st.path) }

func (v *editorPane) mdSmartLists(u *UI, st *editorState) bool {
	return mdOn(st) && !u.state.Settings.Editor.MarkdownNoSmartLists
}

func (v *editorPane) mdSmartPairs(u *UI, st *editorState) bool {
	return mdOn(st) && !u.state.Settings.Editor.MarkdownNoBracketPair
}

func mdListEnters(buf *buffer.Buffer, sels []buffer.Selection, renumber bool) ([]buffer.Edit, []bool) {
	onLine := map[int]int{}
	for _, s := range sels {
		r := s.Range()
		for l := r.Start.Line; l <= r.End.Line; l++ {
			onLine[l]++
		}
	}
	edits, ok := make([]buffer.Edit, len(sels)), make([]bool, len(sels))
	for i, s := range sels {
		edits[i], ok[i] = mdListEnter(buf, s, onLine[s.Range().Start.Line] == 1)
	}
	if renumber && len(sels) == 1 && ok[0] && edits[0].Text != "" {
		edits = append(edits, mdRenumberAfter(buf, sels[0].Range())...)
	}
	return edits, ok
}

func mdListEnter(buf *buffer.Buffer, s buffer.Selection, alone bool) (buffer.Edit, bool) {
	r := s.Range()
	line := buf.Line(r.Start.Line)
	if mdInFence(buf, r.Start.Line) {
		return buffer.Edit{}, false
	}
	whole := buffer.Range{Start: buffer.Pos{Line: r.Start.Line}, End: buffer.Pos{Line: r.Start.Line, Col: buf.LineLen(r.Start.Line)}}
	m := mdListRE.FindStringSubmatch(line)
	if m == nil || mdBreakRE.MatchString(line) {
		q := mdQuoteRE.FindString(line)
		if q == "" || r.Start.Col < len(q) {
			return buffer.Edit{}, false
		}
		if r.Empty() && strings.TrimSpace(line[len(q):]) == "" {
			return buffer.Edit{Range: whole}, alone
		}
		return buffer.Edit{Range: r, Text: "\n" + q}, true
	}
	if r.Start.Col < len(m[0]) {
		return buffer.Edit{}, false
	}
	if r.Empty() && strings.TrimSpace(line[len(m[0]):]) == "" {
		keep := ""
		if i := strings.LastIndex(m[1], ">"); i >= 0 {
			keep = m[1][:i+1] + " "
		}
		return buffer.Edit{Range: whole, Text: keep}, alone
	}
	marker := m[2]
	if m[3] != "" {
		marker = strconv.Itoa(mdNextNumber(buf, r.Start.Line, m)) + m[4]
	}
	text := "\n" + m[1] + marker + m[5]
	if m[6] != "" {
		gap := m[7]
		if gap == "" {
			gap = " "
		}
		text += "[ ]" + gap
	}
	return buffer.Edit{Range: r, Text: text}, true
}

func mdNextNumber(buf *buffer.Buffer, line int, m []string) int {
	n, _ := strconv.Atoi(m[3])
	for _, l := range []int{line - 1, line + 1} {
		if l < 0 || l >= buf.LineCount() {
			continue
		}
		if o := mdListRE.FindStringSubmatch(buf.Line(l)); o != nil && o[1] == m[1] && o[3] == m[3] && o[4] == m[4] {
			return n
		}
	}
	return n + 1
}

func mdRenumberAfter(buf *buffer.Buffer, r buffer.Range) []buffer.Edit {
	m := mdListRE.FindStringSubmatch(buf.Line(r.Start.Line))
	if m == nil || m[3] == "" || strings.Contains(m[1], ">") {
		return nil
	}
	n, _ := strconv.Atoi(m[3])
	cur := mdNextNumber(buf, r.Start.Line, m)
	if cur == n {
		return nil
	}
	var edits []buffer.Edit
	for l := r.End.Line + 1; l < buf.LineCount(); l++ {
		text := buf.Line(l)
		if strings.TrimSpace(text) == "" {
			continue
		}
		o := mdListRE.FindStringSubmatch(text)
		lead := len(text) - len(strings.TrimLeft(text, " \t"))
		if o == nil || len(o[1]) > len(m[1]) {
			if lead > len(m[1]) {
				continue
			}
			break
		}
		num, _ := strconv.Atoi(o[3])
		if len(o[1]) < len(m[1]) || o[3] == "" || o[4] != m[4] || num != cur {
			break
		}
		cur++
		from := buffer.Pos{Line: l, Col: len(o[1])}
		edits = append(edits, buffer.Edit{Range: buffer.Range{Start: from, End: buffer.Pos{Line: l, Col: len(o[1]) + len(o[3])}}, Text: strconv.Itoa(cur)})
	}
	return edits
}

func mdMarkerBack(buf *buffer.Buffer, p buffer.Pos) (buffer.Range, bool) {
	line := buf.Line(p.Line)
	m := mdListRE.FindStringSubmatch(line)
	if m == nil || p.Col != len(m[0]) || mdBreakRE.MatchString(line) || mdInFence(buf, p.Line) {
		return buffer.Range{}, false
	}
	from := len(m[1])
	if m[6] != "" {
		from = len(m[0]) - len(m[6])
	}
	return buffer.Range{Start: buffer.Pos{Line: p.Line, Col: from}, End: p}, true
}

func mdTaskLine(line string, create bool) (col, cut int, text string, ok bool) {
	m := mdListRE.FindStringSubmatch(line)
	if m != nil && mdBreakRE.MatchString(line) {
		m = nil
	}
	switch {
	case m != nil && m[6] != "":
		at := len(m[0]) - len(m[6]) + 1
		if line[at] == ' ' {
			return at, 1, "x", true
		}
		return at, 1, " ", true
	case !create:
		return 0, 0, "", false
	case m != nil:
		return len(m[0]), 0, "[ ] ", true
	}
	lead := len(mdQuoteRE.FindString(line))
	if lead == 0 {
		lead = len(line) - len(strings.TrimLeft(line, " \t"))
	}
	return lead, 0, "- [ ] ", true
}

func mdTaskEdits(buf *buffer.Buffer, sels []buffer.Selection) []buffer.Edit {
	var lines []int
	seen := map[int]bool{}
	for _, s := range sels {
		r := s.Range()
		last := r.End.Line
		if last > r.Start.Line && r.End.Col == 0 {
			last--
		}
		for l := r.Start.Line; l <= last; l++ {
			if !seen[l] {
				seen[l] = true
				lines = append(lines, l)
			}
		}
	}
	sort.Ints(lines)
	var edits []buffer.Edit
	for _, l := range lines {
		line := buf.Line(l)
		if mdInFence(buf, l) || len(lines) > 1 && strings.TrimSpace(line) == "" {
			continue
		}
		if col, cut, text, ok := mdTaskLine(line, true); ok {
			edits = append(edits, buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: l, Col: col}, End: buffer.Pos{Line: l, Col: col + cut}}, Text: text})
		}
	}
	return edits
}

func (v *editorPane) markdownTask(u *UI, st *editorState, now time.Time) {
	v.applyKeepingCarets(u, st, mdTaskEdits(st.buf, st.sels), now)
}

func (v *editorPane) tickTask(u *UI, st *editorState, line int, now time.Time) {
	if st.buf == nil || line < 0 || line >= st.buf.LineCount() {
		return
	}
	col, cut, text, ok := mdTaskLine(st.buf.Line(line), false)
	if !ok {
		return
	}
	v.applyKeepingCarets(u, st, []buffer.Edit{{Range: buffer.Range{Start: buffer.Pos{Line: line, Col: col}, End: buffer.Pos{Line: line, Col: col + cut}}, Text: text}}, now)
}

func (v *editorPane) applyKeepingCarets(u *UI, st *editorState, edits []buffer.Edit, now time.Time) {
	if len(edits) == 0 {
		return
	}
	before := append([]buffer.Selection(nil), st.sels...)
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range before {
		before[i].Anchor = st.buf.ClampPos(buffer.MapPos(before[i].Anchor, edits, buffer.Right))
		before[i].Head = st.buf.ClampPos(buffer.MapPos(before[i].Head, edits, buffer.Right))
	}
	st.setSelections(before)
	st.buf.SetSelectionsAfter(st.sels)
}

func mdIsURL(text string) bool {
	if strings.ContainsFunc(text, unicode.IsSpace) {
		return false
	}
	rest, ok := strings.CutPrefix(text, "https://")
	if !ok {
		rest, ok = strings.CutPrefix(text, "http://")
	}
	return ok && rest != ""
}

func mdPasteLinks(buf *buffer.Buffer, sels []buffer.Selection, text string) ([]buffer.Edit, bool) {
	url := strings.TrimSpace(text)
	if !mdIsURL(url) {
		return nil, false
	}
	edits := make([]buffer.Edit, len(sels))
	for i, s := range sels {
		r := s.Range()
		sel := buf.Slice(r)
		if r.Start.Line != r.End.Line || strings.TrimSpace(sel) == "" || mdIsURL(strings.TrimSpace(sel)) {
			return nil, false
		}
		edits[i] = buffer.Edit{Range: r, Text: "[" + sel + "](" + url + ")"}
	}
	return edits, true
}

func mdInFence(buf *buffer.Buffer, line int) bool {
	in, code := false, false
	for i := 0; i <= line; i++ {
		code, in = fenceState(buf.Line(i), in)
	}
	return code
}

func mdItemShift(line string, dir int) (add string, cut int, ok bool) {
	m := mdListRE.FindStringSubmatch(line)
	if m == nil || mdBreakRE.MatchString(line) || strings.Contains(m[1], ">") {
		return "", 0, false
	}
	indent := m[1]
	if dir > 0 {
		if strings.HasPrefix(indent, "\t") {
			return "\t", 0, true
		}
		return strings.Repeat(" ", len(m[2])+1), 0, true
	}
	if strings.HasPrefix(indent, "\t") {
		return "", 1, true
	}
	return "", min(len(m[2])+1, len(indent)-len(strings.TrimLeft(indent, " "))), true
}

func mdAllInItems(buf *buffer.Buffer, sels []buffer.Selection) bool {
	for _, s := range sels {
		line := s.Head.Line
		if _, _, ok := mdItemShift(buf.Line(line), 1); !ok || mdInFence(buf, line) {
			return false
		}
	}
	return true
}

func (v *editorPane) typeText(u *UI, st *editorState, text string, now time.Time) {
	var edits []buffer.Edit
	var land func(func(buffer.Pos, buffer.Bias) buffer.Pos) []buffer.Selection
	ok := false
	if v.mdSmartLists(u, st) {
		edits, land, ok = mdBoxBatch(st.buf, st.sels, text)
	}
	if !ok && mdOn(st) {
		set := u.state.Settings.Editor
		edits, land, ok = mdPairBatch(st.buf, st.sels, text, !set.MarkdownNoBracketPair, !set.MarkdownNoWrapSelection)
	}
	if !ok {
		v.insert(u, st, text, now)
		return
	}
	u.mdSmartHint()
	if len(edits) > 0 {
		v.applyEdits(u, st, edits, editKindOf(text), now)
	}
	st.setSelections(land(func(p buffer.Pos, b buffer.Bias) buffer.Pos {
		return st.buf.ClampPos(buffer.MapPos(p, edits, b))
	}))
	if len(edits) > 0 {
		st.buf.SetSelectionsAfter(st.sels)
	}
}

func mdTyped(r buffer.Range, text string) mdChange {
	return mdChange{
		edits: []buffer.Edit{{Range: r, Text: text}},
		land: func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
			return buffer.Caret(mapPos(r.Start, buffer.Right))
		},
	}
}

var mdBoxRE = regexp.MustCompile(`^[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+\[$`)

func mdBoxBatch(buf *buffer.Buffer, sels []buffer.Selection, text string) ([]buffer.Edit, func(func(buffer.Pos, buffer.Bias) buffer.Pos) []buffer.Selection, bool) {
	if text == "" || strings.Contains(text, "\n") {
		return nil, nil, false
	}
	changes := make([]mdChange, len(sels))
	smart := false
	for i, s := range sels {
		c, ok := mdBoxChange(buf, s.Range(), text)
		if !ok {
			c = mdTyped(s.Range(), text)
		}
		changes[i] = c
		smart = smart || ok
	}
	if !smart {
		return nil, nil, false
	}
	edits, land := mdBatch(sels, changes)
	return edits, land, true
}

func mdBoxChange(buf *buffer.Buffer, r buffer.Range, text string) (mdChange, bool) {
	if !r.Empty() || mdInFence(buf, r.Start.Line) {
		return mdChange{}, false
	}
	str := buf.Line(r.Start.Line)
	line := []rune(str)
	col := r.Start.Col
	rest := buffer.Range{Start: r.Start, End: buffer.Pos{Line: r.Start.Line, Col: len(line)}}
	blankAfter := func(from int) bool { return strings.TrimSpace(string(line[min(from, len(line)):])) == "" }
	after := func(n int) func(func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
		return func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
			at := mapPos(r.Start, buffer.Left)
			at.Col += n
			return buffer.Caret(at)
		}
	}
	m := mdListRE.FindStringSubmatch(str)
	if m == nil || mdBreakRE.MatchString(str) {
		return mdChange{}, false
	}
	if m[6] == "" {
		switch {
		case text == "[" && col == len(m[0]) && blankAfter(col):
			return mdChange{edits: []buffer.Edit{{Range: rest, Text: "[ ]"}}, land: after(1)}, true
		case text == " " && col < len(line) && line[col] == ']' && mdBoxRE.MatchString(string(line[:col])) && blankAfter(col+1):
			return mdTyped(rest, " ] "), true
		}
		return mdChange{}, false
	}
	end := len(m[0])
	box := end - len(m[6])
	if col != box+1 && col != box+2 {
		return mdChange{}, false
	}
	if text == " " || text == "x" || text == "X" {
		gap := m[7]
		if gap == "" {
			gap = " "
		}
		inside := buffer.Range{Start: buffer.Pos{Line: r.Start.Line, Col: box + 1}, End: buffer.Pos{Line: r.Start.Line, Col: end}}
		return mdTyped(inside, text+"]"+gap), true
	}
	if col != box+1 || line[box+1] != ' ' || !blankAfter(end) {
		return mdChange{}, false
	}
	if text == "]" {
		return mdChange{edits: []buffer.Edit{{Range: rest, Text: "]"}}, land: after(1)}, true
	}
	return mdChange{edits: []buffer.Edit{{Range: rest, Text: text + "]"}}, land: after(len([]rune(text)))}, true
}

func mdBoxBack(buf *buffer.Buffer, p buffer.Pos) (buffer.Range, bool) {
	str := buf.Line(p.Line)
	m := mdListRE.FindStringSubmatch(str)
	if m == nil || m[6] == "" || mdBreakRE.MatchString(str) || mdInFence(buf, p.Line) {
		return buffer.Range{}, false
	}
	box := len(m[0]) - len(m[6])
	if p.Col != box+1 || str[box+1] != ' ' || strings.TrimSpace(str[len(m[0]):]) != "" {
		return buffer.Range{}, false
	}
	return buffer.Range{Start: buffer.Pos{Line: p.Line, Col: box}, End: buffer.Pos{Line: p.Line, Col: len([]rune(str))}}, true
}

var mdClosers = map[string]string{"[": "]", "(": ")", `"`: `"`}

const mdWrappers = "*_`~"

func mdPairBatch(buf *buffer.Buffer, sels []buffer.Selection, text string, pairs, wrap bool) ([]buffer.Edit, func(func(buffer.Pos, buffer.Bias) buffer.Pos) []buffer.Selection, bool) {
	closer, steps := "", false
	if pairs {
		closer = mdClosers[text]
		steps = text == "]" || text == ")" || text == `"`
	}
	around := closer
	if wrap && len(text) == 1 && strings.Contains(mdWrappers, text) {
		around = text
	}
	if around == "" && !steps {
		return nil, nil, false
	}
	changes := make([]mdChange, len(sels))
	smart := false
	for i, s := range sels {
		r := s.Range()
		line := []rune(buf.Line(r.End.Line))
		switch {
		case around != "" && !r.Empty():
			changes[i] = mdChange{
				edits: []buffer.Edit{
					{Range: buffer.Range{Start: r.Start, End: r.Start}, Text: text},
					{Range: buffer.Range{Start: r.End, End: r.End}, Text: around},
				},
				land: mdLandInside(s, r),
			}
			smart = true
		case steps && r.Empty() && r.End.Col < len(line) && string(line[r.End.Col]) == text:
			changes[i] = mdChange{land: func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
				at := mapPos(r.End, buffer.Right)
				at.Col++
				return buffer.Caret(at)
			}}
			smart = true
		case closer != "" && mdPairFits(line, r.End.Col) && (text != `"` || mdQuoteOpens(line, r.Start.Col)):
			changes[i] = mdChange{
				edits: []buffer.Edit{{Range: r, Text: text + closer}},
				land: func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
					at := mapPos(r.Start, buffer.Left)
					at.Col++
					return buffer.Caret(at)
				},
			}
			smart = true
		default:
			changes[i] = mdTyped(r, text)
		}
	}
	if !smart {
		return nil, nil, false
	}
	edits, land := mdBatch(sels, changes)
	return edits, land, true
}

func mdPairFits(line []rune, col int) bool {
	if col >= len(line) {
		return true
	}
	return unicode.IsSpace(line[col]) || strings.ContainsRune(")]}>.,;:!?", line[col])
}

func mdQuoteOpens(line []rune, col int) bool {
	if strings.Count(string(line[:col]), `"`)%2 != 0 {
		return false
	}
	return col == 0 || unicode.IsSpace(line[col-1]) || strings.ContainsRune("([{", line[col-1])
}

func (u *UI) mdSmartHint() {
	if u.mdHinted || u.state.Settings.Editor.MarkdownSmartHintSeen {
		return
	}
	u.mdHinted = true
	seen := func(s *core.EditorSettings) { s.MarkdownSmartHintSeen = true }
	u.sink.Push(u.vimSetting(seen))
	u.sink.Push(core.AddNotice{Notice: core.Notice{
		Title: "Smart typing in Markdown",
		Body:  "Lists continue on ↩, brackets and quotes close, [ in a list item opens a task box. Each has its switch in Settings › Editor › Markdown.",
		Info:  true,
		Kind:  core.MarkdownSmartNoticeKind,
		Actions: []core.NoticeAction{{Label: "Turn Off", Plain: true, Cmd: u.vimSetting(func(s *core.EditorSettings) {
			seen(s)
			s.MarkdownNoSmartLists, s.MarkdownNoRenumber, s.MarkdownNoBracketPair = true, true, true
			s.MarkdownNoWrapSelection, s.MarkdownNoPasteLink = true, true
		})}},
	}})
}

func mdPairAt(buf *buffer.Buffer, p buffer.Pos) bool {
	line := []rune(buf.Line(p.Line))
	return p.Col > 0 && p.Col < len(line) && mdClosers[string(line[p.Col-1])] == string(line[p.Col])
}
