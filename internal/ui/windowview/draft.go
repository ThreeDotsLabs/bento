package windowview

import (
	"strings"
	"time"
	"unicode"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type lineDraft struct {
	at    time.Time
	text  []rune
	guess bool
	chip  bool
}

const (
	draftRest = 30 * time.Second
	draftSeen = 4
	draftTail = 24
	chipFrom  = 150
)

func (d *lineDraft) clear() { *d = lineDraft{} }

func (d *lineDraft) typed(now time.Time, text string, paste bool) {
	d.at = now
	d.text = append(d.text, []rune(text)...)
	if paste && (strings.ContainsAny(text, "\r\n") || len(text) >= chipFrom) {
		d.chip = true
	}
}

func (d *lineDraft) cut(now time.Time, n int) {
	if d.at.IsZero() {
		return
	}
	d.at = now
	if d.guess || d.chip {
		d.guess = true
		return
	}
	if d.text = d.text[:max(n, 0)]; len(d.text) == 0 {
		d.clear()
	}
}

func (d *lineDraft) word(in func(rune) bool) int {
	n := len(d.text)
	for n > 0 && !in(d.text[n-1]) {
		n--
	}
	for n > 0 && in(d.text[n-1]) {
		n--
	}
	return n
}

func (d *lineDraft) wordBack(now time.Time) {
	d.cut(now, d.word(func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }))
}

func (d *lineDraft) lineBack(now time.Time) {
	n := len(d.text)
	for n > 0 && d.text[n-1] != '\n' {
		n--
	}
	d.cut(now, n)
}

func (d *lineDraft) unsure(now time.Time) { d.at, d.guess = now, true }

func (d *lineDraft) chord(now time.Time, sent string) {
	switch sent {
	case killLine:
		d.lineBack(now)
	case killWord:
		d.wordBack(now)
	case insertLast:
		d.unsure(now)
	default:
		if !d.at.IsZero() {
			d.unsure(now)
		}
	}
}

func (d *lineDraft) key(now time.Time, e key.Event) {
	ctrl, alt := e.Modifiers == key.ModCtrl, e.Modifiers == key.ModAlt
	switch {
	case ctrl && e.Name == "C":
		d.clear()
	case e.Name == key.NameReturn && e.Modifiers == 0:
		last := string(d.text[d.word(func(r rune) bool { return !unicode.IsSpace(r) }):])
		if strings.HasSuffix(last, `\`) || strings.HasPrefix(last, "@") {
			d.unsure(now)
			return
		}
		d.clear()
	case e.Name == key.NameReturn:
		if !d.at.IsZero() {
			d.typed(now, "\n", false)
		}
	case e.Name == key.NameDeleteBackward && (alt || ctrl):
		d.wordBack(now)
	case e.Name == key.NameDeleteBackward, ctrl && e.Name == "H":
		d.cut(now, len(d.text)-1)
	case ctrl && e.Name == "W":
		d.cut(now, d.word(func(r rune) bool { return !unicode.IsSpace(r) }))
	case ctrl && e.Name == "U":
		d.lineBack(now)
	case e.Name == key.NameUpArrow, e.Name == key.NameDownArrow,
		ctrl && (e.Name == "P" || e.Name == "N" || e.Name == "R" || e.Name == "V" || e.Name == "Y"):
		d.unsure(now)
	case !d.at.IsZero():
		d.unsure(now)
	}
}

func (d *lineDraft) holds(now time.Time, screen func() (term.Snapshot, bool)) bool {
	if d.at.IsZero() {
		return false
	}
	if now.Sub(d.at) < draftRest {
		return true
	}
	tail := bare(string(d.text))
	if len(tail) < draftSeen {
		return false
	}
	if d.chip && !d.guess {
		return true
	}
	snap, ok := screen()
	if !ok {
		return false
	}
	if snap.ScrollOffset > 0 {
		return true
	}
	var b strings.Builder
	for _, c := range snap.Cells {
		b.WriteString(c.Text)
	}
	return strings.Contains(string(bare(b.String())), string(tail[max(len(tail)-draftTail, 0):]))
}

func bare(s string) []rune {
	var out []rune
	for _, r := range s {
		if !unicode.IsSpace(r) && r != 0 && (r < 0x2500 || r > 0x259f) {
			out = append(out, r)
		}
	}
	return out
}

func (v *TermPane) Drafting(u *WindowView, gtx layout.Context) bool {
	tab, _ := u.State().ActiveTab()
	for _, st := range v.Tags {
		if st.draft.at.IsZero() {
			continue
		}
		p, inFront := tab.Pane(v.paneOf(st))
		agent := inFront && p.Kind == core.PaneAgent
		if !agent && !gtx.Source.Focused(&st.Tag) {
			continue
		}
		t := u.Shells()(v.paneOf(st))
		if st.draft.holds(gtx.Now, func() (term.Snapshot, bool) { return draftScreen(t, agent || v.paneOf(st) == core.CallerConcierge) }) {
			if end := st.draft.at.Add(draftRest); gtx.Now.Before(end) {
				u.WakeAt(end)
			}
			return true
		}
	}
	return false
}

func draftScreen(t uiview.Terminal, agent bool) (term.Snapshot, bool) {
	if t == nil || !agent && t.Modes().AltScreen {
		return term.Snapshot{}, false
	}
	return t.Snapshot(), true
}
