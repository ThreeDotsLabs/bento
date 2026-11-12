package ui

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type wordCount struct {
	total    int
	ver      uint64
	have     bool
	selected int
	selVer   uint64
	sels     []buffer.Selection
	docSel   string
	text     string
	shown    [2]int
}

func countsWords(p string) bool {
	if isMarkdownPath(p) {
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

func (u *UI) wordsStatus(st *editorState) string {
	if st.buf == nil || u.state.Settings.Editor.NoWordCount || !countsWords(st.path) {
		return ""
	}
	w := &st.words
	ver := st.buf.Version()
	if !w.have || w.ver != ver {
		total := 0
		for i := range st.buf.LineCount() {
			total += countWords(st.buf.Line(i))
		}
		w.total, w.ver, w.have = total, ver, true
	}
	selecting := false
	if st.rendered {
		sel := ""
		if st.doc != nil {
			sel = st.doc.mdSelectedText()
		}
		selecting = sel != ""
		if sel != w.docSel {
			w.docSel, w.selected = sel, countWords(sel)
		}
		w.sels = w.sels[:0]
	} else {
		for _, s := range st.sels {
			if !s.Range().Empty() {
				selecting = true
				break
			}
		}
		if w.selVer != ver || w.docSel != "" || !slices.Equal(w.sels, st.sels) {
			n := 0
			for _, s := range st.sels {
				if r := s.Range(); !r.Empty() {
					n += countWords(st.buf.Slice(r))
				}
			}
			w.selected, w.selVer, w.docSel = n, ver, ""
			w.sels = append(w.sels[:0], st.sels...)
		}
	}
	selected := -1
	if selecting {
		selected = w.selected
	}
	if key := [2]int{selected, w.total}; w.text == "" || w.shown != key {
		w.text, w.shown = wordsText(w.selected, w.total, selecting), key
	}
	return w.text
}
