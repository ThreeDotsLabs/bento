package ui

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
)

func countsWords(p string) bool {
	if codeview.IsMarkdownPath(p) {
		return true
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".txt", ".text":
		return true
	}
	return false
}

func countWords(s string) int {
	n := 0
	in, word := false, false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if in && word {
				n++
			}
			in, word = false, false
			continue
		}
		in = true
		if !word && makesWord(r) {
			word = true
		}
	}
	if in && word {
		n++
	}
	return n
}

func makesWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func groupThousands(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	head := len(s) % 3
	b.WriteString(s[:head])
	for i := head; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func wordsText(selected, total int, selecting bool) string {
	unit := " words"
	if total == 1 {
		unit = " word"
	}
	if selecting {
		return groupThousands(selected) + " of " + groupThousands(total) + unit
	}
	return groupThousands(total) + unit
}

func (u *UI) wordsStatus(st *codeview.EditorState) string {
	if st.Buf == nil || u.state.Settings.Editor.NoWordCount || !countsWords(st.Path) {
		return ""
	}
	w := &st.Words
	ver := st.Buf.Version()
	if !w.Have || w.Ver != ver {
		total := 0
		for i := range st.Buf.LineCount() {
			total += countWords(st.Buf.Line(i))
		}
		w.Total, w.Ver, w.Have = total, ver, true
	}
	selecting := false
	if st.Rendered && !st.LiveSelection() {
		sel := ""
		if st.Doc != nil {
			sel = st.Doc.MdSelectedText()
		}
		selecting = sel != ""
		if sel != w.DocSel {
			w.DocSel, w.Selected = sel, countWords(sel)
		}
		w.Sels = w.Sels[:0]
	} else {
		for _, s := range st.Sels {
			if !s.Range().Empty() {
				selecting = true
				break
			}
		}
		if w.SelVer != ver || w.DocSel != "" || !slices.Equal(w.Sels, st.Sels) {
			n := 0
			for _, s := range st.Sels {
				if r := s.Range(); !r.Empty() {
					n += countWords(st.Buf.Slice(r))
				}
			}
			w.Selected, w.SelVer, w.DocSel = n, ver, ""
			w.Sels = append(w.Sels[:0], st.Sels...)
		}
	}
	selected := -1
	if selecting {
		selected = w.Selected
	}
	if key := [2]int{selected, w.Total}; w.Text == "" || w.Shown != key {
		w.Text, w.Shown = wordsText(w.Selected, w.Total, selecting), key
	}
	return w.Text
}
