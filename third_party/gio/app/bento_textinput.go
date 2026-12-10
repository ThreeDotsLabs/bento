// SPDX-License-Identifier: Unlicense OR MIT

package app

// bento: an input method on Linux (BENTO.md, Input methods on Linux).
// What of Wayland's text-input-v3 and of X11's XIM is no wire lives
// here, in plain Go, so that tests can feed it what a Japanese, a
// Chinese and a Korean method send: the state a done event applies,
// bytes of UTF-8 against Gio's runes, the text around the caret, the
// caret's rectangle. os_wayland.go and os_x11.go only carry it.
//
// The protocol's words below are text-input-unstable-v3's, as
// wayland_text_input.h has them.

import (
	"image"
	"math"
	"unicode/utf8"

	"gioui.org/internal/f32"
	"gioui.org/io/key"
)

const (
	// tiSurroundingMax is the most text set_surrounding_text takes:
	// "There is a maximum length of wayland messages, so text can not
	// be longer than 4000 bytes."
	tiSurroundingMax = 4000
	// tiNear is how many runes before the selection the editor's
	// snippet has to reach before more is asked for, and tiAround how
	// many are asked for then on each side.
	tiNear   = 64
	tiAround = 512
)

// zwp_text_input_v3's content_hint and content_purpose.
const (
	tiHintNone        = 0x0
	tiHintCompletion  = 0x1
	tiHintSpellcheck  = 0x2
	tiHintAutoCapital = 0x4
	tiHintLowercase   = 0x8
	tiHintHiddenText  = 0x40
	tiHintSensitive   = 0x80

	tiPurposeNormal   = 0
	tiPurposeNumber   = 3
	tiPurposePhone    = 4
	tiPurposeURL      = 5
	tiPurposeEmail    = 6
	tiPurposePassword = 8
)

// tiChange is what an input method asked for between two done events:
// the pending state of preedit_string, commit_string and
// delete_surrounding_text.
type tiChange struct {
	preedit string
	// cursorBegin and cursorEnd are the method's caret in preedit, in
	// bytes: a line where they are equal, a highlight otherwise, hidden
	// when both are -1.
	cursorBegin, cursorEnd int
	commit                 string
	// before and after are the bytes to delete on each side of the
	// caret, counted in the text last told with set_surrounding_text.
	before, after int
}

// tiSurrounding is set_surrounding_text's: the text around the caret
// without what is being composed, the caret and the selection's other
// end in bytes.
type tiSurrounding struct {
	text           string
	cursor, anchor int
}

// tiState is what a commit request carries to the compositor.
type tiState struct {
	surr    tiSurrounding
	hasSurr bool
	// rect is the caret, in the surface's coordinates.
	rect          image.Rectangle
	hasRect       bool
	hint, purpose uint32
	hasType       bool
}

// tiEdit is a tiChange in Gio's words, for a handler that keeps its
// text for the method (widget.Editor): one replacement, then the
// composing range and the selection, as os_macos.go's setMarkedText and
// insertText send them.
type tiEdit struct {
	// replace says rng is replaced by text; without it only the
	// composing range and the selection move.
	replace bool
	rng     key.Range
	text    string
	// compose is the range of the preedit after the edit, -1 without.
	compose key.Range
	sel     key.Range
}

// textInput is the client's side of one zwp_text_input_v3.
type textInput struct {
	pending tiChange
	// commits counts the commit requests sent. "The value of the serial
	// argument [of done] must be equal to the number of commit requests
	// already issued on that object."
	commits uint32
	// enabled says an enable request was committed since the last
	// disable or leave.
	enabled bool
	// other says the text changed by something else than the method
	// since the last commit request (set_text_change_cause).
	other bool
	// preedit and cursor are the composing text as last applied; cursor
	// is in runes, its Start -1 when hidden.
	preedit string
	cursor  key.Range
	// sent is the state the last commit request carried.
	sent tiState
}

// preeditString, commitString and deleteSurrounding are the events of
// the same names: each sets its part of the pending state.
func (t *textInput) preeditString(text string, begin, end int) {
	t.pending.preedit, t.pending.cursorBegin, t.pending.cursorEnd = text, begin, end
}

func (t *textInput) commitString(text string) {
	t.pending.commit = text
}

func (t *textInput) deleteSurrounding(before, after uint32) {
	t.pending.before, t.pending.after = int(before), int(after)
}

// done is the done event: it returns the pending state to apply and
// starts the next one empty ("They must be applied and reset to initial
// on the next zwp_text_input_v3.done event"). current says the
// compositor had seen every commit request: only then is the state
// after the change sent back ("When the client receives a done event
// with a serial different than the number of past commit requests, it
// must proceed with evaluating and applying the changes as normal,
// except it should not change the current state").
func (t *textInput) done(serial uint32) (ch tiChange, current bool) {
	ch, t.pending = t.pending, tiChange{}
	return ch, serial == t.commits
}

// reset forgets everything an enable request resets: "This request
// resets all state associated with previous enable, disable,
// set_surrounding_text, set_text_change_cause, set_content_type, and
// set_cursor_rectangle requests, as well as the state associated with
// preedit_string, commit_string, and delete_surrounding_text events."
// The count of commit requests goes on: it is the object's.
func (t *textInput) reset() {
	*t = textInput{commits: t.commits, enabled: t.enabled}
}

// loose applies a change for a handler that keeps no text for the
// method (key.SelectionCmd.Preedit, a terminal): commit is typed, pre
// is what composes after it, and changed says pre differs from what
// the handler was last told. A request to delete text around the caret
// has nothing to delete in.
func (t *textInput) loose(ch tiChange) (commit string, pre key.PreeditEvent, changed bool) {
	pre = key.PreeditEvent{Text: ch.preedit, Cursor: tiCursor(ch)}
	if ch.preedit == "" {
		pre.Cursor = key.Range{}
	}
	changed = pre.Text != t.preedit || pre.Cursor != t.cursor
	t.preedit, t.cursor = pre.Text, pre.Cursor
	return ch.commit, pre, changed
}

// plan applies a change for a handler that keeps its text, in the
// order done gives: "1. Replace existing preedit string with the
// cursor. 2. Delete requested surrounding text. 3. Insert commit string
// with the cursor at its end. 4. Calculate surrounding text to send.
// 5. Insert new preedit text in cursor position. 6. Place cursor inside
// preedit text." Steps 1, 2, 3 and 5 are one replacement: of the old
// preedit (or the selection, when nothing composes) and the text to
// delete around it, by the commit followed by the new preedit.
func (t *textInput) plan(state editorState, ch tiChange) tiEdit {
	rng := imeRange(state)
	before, after := 0, 0
	if t.sent.hasSurr {
		before, after = tiDeleteRunes(t.sent.surr, ch.before, ch.after)
	}
	rng.Start = max(rng.Start-before, 0)
	rng.End += after
	committed := utf8.RuneCountInString(ch.commit)
	e := tiEdit{
		replace: true,
		rng:     rng,
		text:    ch.commit + ch.preedit,
		compose: key.Range{Start: -1, End: -1},
	}
	caret := rng.Start + committed
	e.sel = key.Range{Start: caret, End: caret}
	if ch.preedit != "" {
		e.compose = key.Range{Start: caret, End: caret + utf8.RuneCountInString(ch.preedit)}
		// A hidden caret stands after the preedit: Gio has no way to
		// hide an editor's.
		e.sel = key.Range{Start: e.compose.End, End: e.compose.End}
		if c := tiCursor(ch); c.Start != -1 {
			// The caret is the selection's Start in Gio (widget.Editor).
			e.sel = key.Range{Start: caret + c.End, End: caret + c.Start}
		}
	}
	switch {
	case rng.Start == rng.End && e.text == "":
		// Nothing composed and nothing to say: a done that only acks.
		e.replace = false
	case ch.commit == "" && before == 0 && after == 0 && state.compose.Start != -1 && ch.preedit == t.preedit:
		// The same preedit, its caret moved.
		e.replace = false
	}
	t.preedit, t.cursor = ch.preedit, tiCursor(ch)
	if ch.preedit == "" {
		t.cursor = key.Range{}
	}
	return e
}

// apply applies what the method asked for by a done event to the
// handler that has the keyboard, in Gio's words: as os_macos.go's
// setMarkedText and insertText do for one that keeps its text for the
// method (widget.Editor), and as a key.PreeditEvent beside the typed
// commit for one that keeps none (a terminal).
func (t *textInput) apply(c *callbacks, ch tiChange) {
	state := c.EditorState()
	if state.Selection.Preedit {
		commit, pre, changed := t.loose(ch)
		if commit != "" {
			c.EditorInsert(commit)
		}
		if changed {
			c.ProcessEvent(pre)
		}
		return
	}
	e := t.plan(state, ch)
	if e.replace {
		c.EditorReplace(e.rng, e.text)
	}
	// The replacement moved the window's own ranges with it.
	state = c.EditorState()
	if e.compose != state.compose {
		c.SetComposingRegion(e.compose)
	}
	if e.replace || e.sel != state.Selection.Range {
		c.SetEditorSelection(e.sel)
	}
}

// end forgets what the method composes, when text input ends for the
// handler: what was composing stays where it is as text, as on macOS;
// a handler that keeps no text is told the preedit is gone.
func (t *textInput) end(c *callbacks) {
	state := c.EditorState()
	if state.compose.Start != -1 {
		c.SetComposingRegion(key.Range{Start: -1, End: -1})
	}
	if t.preedit == "" {
		return
	}
	t.preedit, t.cursor = "", key.Range{}
	if state.Selection.Preedit {
		c.ProcessEvent(key.PreeditEvent{})
	}
}

// What to do when, after a frame, the focused handler's state came out
// other than this side had it (driver.EditorStateChanged).
type tiAfter uint8

const (
	// tiSync: tell the compositor what changed; the method goes on.
	tiSync tiAfter = iota
	// tiSyncOther: the same, and that it was not the method's doing
	// (set_text_change_cause).
	tiSyncOther
	// tiRestart: a composition was under way and can't go on: the
	// method starts over.
	tiRestart
)

// tiStateChanged decides it as os_macos.go does: a selection that
// moved or a text that changed where this side knew it ends a
// composition (shouldCancelComposition); a caret that only stands
// elsewhere, or more of the text known, does not. composing says the
// method has a preedit. A handler that keeps no text has only a caret
// to move.
func tiStateChanged(old, new editorState, composing bool) tiAfter {
	if new.Selection.Preedit || !shouldCancelComposition(old, new) {
		return tiSync
	}
	if composing || new.compose.Start != -1 {
		return tiRestart
	}
	return tiSyncOther
}

// tiCursor is a preedit's caret in runes, Start -1 when the method
// hides it ("Cursor should be hidden when both are equal to -1").
func tiCursor(ch tiChange) key.Range {
	if ch.cursorBegin < 0 || ch.cursorEnd < 0 {
		return key.Range{Start: -1, End: -1}
	}
	return key.Range{
		Start: tiRunes(ch.preedit, ch.cursorBegin),
		End:   tiRunes(ch.preedit, ch.cursorEnd),
	}
}

// tiRunes is the number of runes before byte b of s. A b inside a rune
// counts as that rune's start, one past the end as the end.
func tiRunes(s string, b int) int {
	b = tiRuneStart(s, min(max(b, 0), len(s)))
	return utf8.RuneCountInString(s[:b])
}

// tiRuneStart is b moved back to the start of the rune it is in.
func tiRuneStart(s string, b int) int {
	for b > 0 && b < len(s) && !utf8.RuneStart(s[b]) {
		b--
	}
	return b
}

// tiRuneEnd is b moved on to the end of the rune it is in.
func tiRuneEnd(s string, b int) int {
	for b < len(s) && !utf8.RuneStart(s[b]) {
		b++
	}
	return b
}

// tiDeleteRunes is delete_surrounding_text's before and after in
// runes: "before_length and after_length are the number of bytes
// before and after the current cursor index (excluding the selection)
// to delete", counted in the text the compositor was last told. A
// length that ends inside a rune takes the whole rune, one past the
// text's end takes what there is.
func tiDeleteRunes(s tiSurrounding, before, after int) (int, int) {
	lo, hi := min(s.cursor, s.anchor), max(s.cursor, s.anchor)
	lo = min(max(lo, 0), len(s.text))
	hi = min(max(hi, 0), len(s.text))
	from := tiRuneStart(s.text, max(lo-max(before, 0), 0))
	to := tiRuneEnd(s.text, min(hi+max(after, 0), len(s.text)))
	return utf8.RuneCountInString(s.text[from:lo]), utf8.RuneCountInString(s.text[hi:to])
}

// tiSurround is the text around the caret for set_surrounding_text,
// from the snippet the focused editor gave. "If any preedit text is
// present, it is replaced with a cursor for the purpose of this event."
// It reports false while the snippet does not hold the selection: "If
// the client is unaware of the text around the cursor, it should not
// issue this request."
func tiSurround(state editorState) (tiSurrounding, bool) {
	sn := state.Snippet
	text := []rune(sn.Text)
	if len(text) != sn.End-sn.Start {
		return tiSurrounding{}, false
	}
	cursor, anchor := state.Selection.Start, state.Selection.End
	if c := normRange(state.compose); c.Start != -1 {
		if c.Start < sn.Start || c.End > sn.End {
			return tiSurrounding{}, false
		}
		text = append(text[:c.Start-sn.Start:c.Start-sn.Start], text[c.End-sn.Start:]...)
		cut := func(pos int) int {
			switch {
			case pos > c.End:
				return pos - (c.End - c.Start)
			case pos > c.Start:
				return c.Start
			}
			return pos
		}
		cursor, anchor = cut(cursor), cut(anchor)
		sn.End -= c.End - c.Start
	}
	if min(cursor, anchor) < sn.Start || max(cursor, anchor) > sn.End {
		return tiSurrounding{}, false
	}
	s := tiSurrounding{
		text:   string(text),
		cursor: len(string(text[:cursor-sn.Start])),
		anchor: len(string(text[:anchor-sn.Start])),
	}
	return tiCut(s, tiSurroundingMax), true
}

// tiCut cuts s to at most limit bytes on runes' edges: "Text is UTF-8
// encoded, and should include the cursor position, the complete
// selection and additional characters before and after them." The
// selection stays in the middle; one longer than limit gives way to
// the caret, and its other end stands at the cut.
func tiCut(s tiSurrounding, limit int) tiSurrounding {
	if len(s.text) <= limit {
		return s
	}
	lo, hi := min(s.cursor, s.anchor), max(s.cursor, s.anchor)
	mid := lo + (hi-lo)/2
	if hi-lo > limit {
		mid = s.cursor
	}
	from := min(max(mid-limit/2, 0), len(s.text)-limit)
	to := from + limit
	// Inwards, to whole runes.
	from = tiRuneEnd(s.text, from)
	to = tiRuneStart(s.text, to)
	clamp := func(b int) int { return min(max(b, from), to) - from }
	return tiSurrounding{text: s.text[from:to], cursor: clamp(s.cursor), anchor: clamp(s.anchor)}
}

// tiSnippetWanted is the range of text to ask the focused editor for
// (callbacks.SetEditorSnippet), when what it gave does not reach the
// selection's end or far enough before its start.
func tiSnippetWanted(state editorState) (key.Range, bool) {
	sel := normRange(state.Selection.Range)
	sn := state.Snippet.Range
	if sn.Start <= max(sel.Start-tiNear, 0) && sn.End >= sel.End {
		return key.Range{}, false
	}
	return key.Range{Start: max(sel.Start-tiAround, 0), End: sel.End + tiAround}, true
}

// tiCaretRect is the caret's rectangle for set_cursor_rectangle and
// XIM's spot: "an area around the cursor as a x, y, width, height
// rectangle in surface local coordinates", so that the method's
// window stands at the caret. scale is the surface's pixels per
// coordinate. It reports false for a handler that told no caret.
func tiCaretRect(state editorState, scale float32) (image.Rectangle, bool) {
	sel := state.Selection
	if sel.Ascent == 0 && sel.Descent == 0 || scale <= 0 {
		return image.Rectangle{}, false
	}
	top := sel.Transform.Transform(sel.Pos.Sub(f32.Pt(0, sel.Ascent)))
	bottom := sel.Transform.Transform(sel.Pos.Add(f32.Pt(0, sel.Descent)))
	r := f32.Rectangle{Min: top, Max: bottom}.Canon()
	out := image.Rectangle{
		Min: image.Pt(int(math.Floor(float64(r.Min.X/scale))), int(math.Floor(float64(r.Min.Y/scale)))),
		Max: image.Pt(int(math.Ceil(float64(r.Max.X/scale))), int(math.Ceil(float64(r.Max.Y/scale)))),
	}
	if out.Dx() < 1 {
		out.Max.X = out.Min.X + 1
	}
	if out.Dy() < 1 {
		out.Max.Y = out.Min.Y + 1
	}
	return out, true
}

// tiMethodFor reports whether the focused handler gets an input method:
// one that takes text (wantText: driver.ShowTextInput), but no field
// that hides what is typed (key.HintPassword, which a masked
// widget.Editor says). GTK gives its password entries none either. So
// a pasted key or token is never told to the method as the text around
// the caret, and the method learns nothing typed there.
func tiMethodFor(wantText bool, hint key.InputHint) bool {
	return wantText && hint != key.HintPassword
}

// tiContentType is set_content_type's hint and purpose for the focused
// handler's key.InputHint.
func tiContentType(h key.InputHint) (hint, purpose uint32) {
	switch h {
	case key.HintText:
		return tiHintCompletion | tiHintSpellcheck | tiHintAutoCapital, tiPurposeNormal
	case key.HintNumeric:
		return tiHintNone, tiPurposeNumber
	case key.HintEmail:
		return tiHintLowercase, tiPurposeEmail
	case key.HintURL:
		return tiHintLowercase, tiPurposeURL
	case key.HintTelephone:
		return tiHintNone, tiPurposePhone
	case key.HintPassword:
		return tiHintHiddenText | tiHintSensitive, tiPurposePassword
	}
	return tiHintNone, tiPurposeNormal
}

// want is the state to tell the compositor for the focused handler
// now. A handler that keeps no text for the method tells its caret
// only.
func tiWant(state editorState, hint key.InputHint, scale float32) tiState {
	var s tiState
	if !state.Selection.Preedit {
		s.surr, s.hasSurr = tiSurround(state)
	}
	s.rect, s.hasRect = tiCaretRect(state, scale)
	s.hint, s.purpose = tiContentType(hint)
	s.hasType = true
	return s
}

// tiDiff is what of want differs from what was sent and has to go in
// the next commit request: the text around the caret, the caret's
// rectangle, the content type.
func tiDiff(sent, want tiState) (surr, rect, ctype bool) {
	surr = want.hasSurr && (!sent.hasSurr || want.surr != sent.surr)
	rect = want.hasRect && (!sent.hasRect || want.rect != sent.rect)
	ctype = want.hasType && (!sent.hasType || want.hint != sent.hint || want.purpose != sent.purpose)
	return surr, rect, ctype
}

// tiMerge is sent after a commit request that carried what tiDiff
// named: what want does not know stays as it was told.
func tiMerge(sent, want tiState) tiState {
	if want.hasSurr {
		sent.surr, sent.hasSurr = want.surr, true
	}
	if want.hasRect {
		sent.rect, sent.hasRect = want.rect, true
	}
	if want.hasType {
		sent.hint, sent.purpose, sent.hasType = want.hint, want.purpose, true
	}
	return sent
}

// ximPreedit is XIM's preedit on this side. With on-the-spot input
// (XIMPreeditCallbacks) the server sends it as changes, counted in
// characters (XIMPreeditDrawCallbackStruct: "chg_first", "chg_length",
// "text", "caret"), and the client keeps the string.
type ximPreedit struct {
	text  []rune
	caret int
	// committed says the preedit as it stands was just committed whole:
	// it is the text now, and no preedit, until the server changes it.
	committed bool
}

// draw is a PreeditDrawCallback: length characters from first are
// replaced by text, and the caret stands at caret. hasText is false
// when the callback carries no string: with a length it deletes, and
// with none it only restyles. It returns the whole preedit as a change
// to apply.
func (p *ximPreedit) draw(caret, first, length int, text string, hasText bool) tiChange {
	first = min(max(first, 0), len(p.text))
	length = min(max(length, 0), len(p.text)-first)
	if hasText || length > 0 {
		var repl []rune
		if hasText {
			repl = []rune(text)
		}
		next := make([]rune, 0, len(p.text)-length+len(repl))
		next = append(next, p.text[:first]...)
		next = append(next, repl...)
		next = append(next, p.text[first+length:]...)
		p.text = next
		p.committed = false
	}
	p.caret = min(max(caret, 0), len(p.text))
	return p.change("")
}

// moveCaret is a PreeditCaretCallback with an absolute position.
func (p *ximPreedit) moveCaret(caret int) tiChange {
	p.caret = min(max(caret, 0), len(p.text))
	return p.change("")
}

// clear is a PreeditDoneCallback, or a reset of the input context.
func (p *ximPreedit) clear() tiChange {
	p.text, p.caret, p.committed = p.text[:0], 0, false
	return tiChange{}
}

// change is the preedit as it stands, after commit. XIM commits text
// at the insertion point and takes the preedit away by its own
// callbacks, which a server may send before the commit or after it
// (Fcitx5: after). So a commit goes before the preedit that stands;
// but a commit of exactly that preedit is the preedit made text, and
// what the server still has to take away is not drawn a second time.
func (p *ximPreedit) change(commit string) tiChange {
	if commit != "" && commit == string(p.text) {
		p.committed = true
	}
	if p.committed {
		return tiChange{commit: commit}
	}
	pre := string(p.text)
	at := len(string(p.text[:p.caret]))
	return tiChange{commit: commit, preedit: pre, cursorBegin: at, cursorEnd: at}
}

// ximWanted reports whether XMODIFIERS names an input method server
// ("@im=fcitx", "@im=ibus"). Without one Xlib's own input method would
// compose dead keys a second time, beside xkbcommon: it is left closed
// and typing stays as it was.
func ximWanted(modifiers string) bool {
	const key = "@im="
	i := lastIndex(modifiers, key)
	if i < 0 {
		return false
	}
	name := modifiers[i+len(key):]
	for j := 0; j < len(name); j++ {
		if name[j] == '@' {
			name = name[:j]
			break
		}
	}
	return name != "" && name != "none" && name != "local"
}

func lastIndex(s, sub string) int {
	for i := len(s) - len(sub); i >= 0; i-- {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
