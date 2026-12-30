package codeview

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type formatRequest struct {
	id      int
	sent    bool
	version uint64
	part    *lang.Span
	server  string
	at      buffer.Pos
	asked   time.Time
}

type statusWord struct {
	text  string
	until time.Time
}

const formatSaidFor = 4 * time.Second

func (st *EditorState) FormatText(now time.Time) string {
	if r := st.format; r != nil {
		if !r.sent {
			return "Waiting for " + r.server + "…"
		}
		return "Reformatting…"
	}
	if st.formatSaid.text != "" && now.Before(st.formatSaid.until) {
		return st.formatSaid.text
	}
	return ""
}

func (u *CodeView) sayFormat(st *EditorState, text string) {
	st.formatSaid = statusWord{text: text, until: u.Now().Add(formatSaidFor)}
	u.WakeAt(st.formatSaid.until)
}

func reformatPart(st *EditorState, s lang.Status, whole bool) *lang.Span {
	if whole || !s.Can.FormatPart || len(st.Sels) == 0 {
		return nil
	}
	r := st.Sels[0].Range()
	if r.Empty() {
		return nil
	}
	return &lang.Span{Line: r.Start.Line, Col: r.Start.Col, EndLine: r.End.Line, EndCol: r.End.Col}
}

func (u *CodeView) formatWhy(st *EditorState) string {
	switch {
	case st.rev != "":
		return "A past revision isn't reformatted"
	case st.locked():
		return "A read-only file isn't reformatted"
	}
	s := u.LangStatus(st)
	switch s.State {
	case "none":
		return "No language server formats " + s.Language + " files"
	case "off":
		return s.Server + " is turned off in Settings › Editor"
	case "missing", "outdated":
		return "Install " + s.Server + " to reformat " + s.Language + " files"
	case "needs":
		return s.Server + " needs " + needsWhat(s)
	}
	if s.Can.Known && !s.Can.Format {
		return s.Server + " doesn't format " + s.Language + " files"
	}
	return ""
}

func (v *EditorPane) reformat(u *CodeView, st *EditorState, whole bool) {
	if u.LangSrc == nil || st.Buf == nil || st.locked() {
		return
	}
	if why := u.formatWhy(st); why != "" {
		u.sayFormat(st, why)
		return
	}
	s := u.LangStatus(st)
	v.openDocument(u, st)
	if st.docVersion != st.Buf.Version() {
		st.docVersion = st.Buf.Version()
		u.LangSrc.ChangeDocument(st.Wt, st.Path, st.Buf.Text())
	}
	req := &formatRequest{version: st.Buf.Version(), part: reformatPart(st, s, whole), server: s.Who(), at: st.Caret(), asked: u.Now()}
	switch s.State {
	case "ready", "loading":
		v.sendFormat(u, st, req)
	case "starting", "locating", "installing":
	case "stopped", "failed":
		u.LangSrc.RestartServer(st.Wt, st.Path)
	default:
		u.noServer(st, s)
		return
	}
	st.format, st.formatSaid = req, statusWord{}
	u.WakeAt(time.Now().Add(30 * time.Millisecond))
}

func (v *EditorPane) sendFormat(u *CodeView, st *EditorState, req *formatRequest) {
	req.id = u.LangSrc.Format(st.Wt, st.Path, req.part)
	req.sent = true
}

func (v *EditorPane) pollFormat(u *CodeView, st *EditorState, gtx layout.Context) {
	r := st.format
	if r == nil || u.LangSrc == nil {
		return
	}
	if st.Buf == nil || st.Buf.Version() != r.version {
		st.format = nil
		u.sayFormat(st, "Not reformatted: the file changed while "+r.server+" worked. "+keymap.Spell(u.Hint(keymap.EditorReformat))+" again.")
		return
	}
	if !r.sent {
		switch s := u.LangStatus(st); s.State {
		case "ready", "loading":
			if !s.Can.Format && s.Can.Known {
				st.format = nil
				u.sayFormat(st, s.Server+" doesn't format "+s.Language+" files")
				return
			}
			v.sendFormat(u, st, r)
		case "starting", "locating", "installing":
			u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
			return
		default:
			st.format = nil
			u.noServer(st, s)
			return
		}
	}
	edits, done, errMsg := u.LangSrc.FormatResult(r.id)
	if !done {
		u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	st.format = nil
	switch {
	case errMsg != "":
		u.sayFormat(st, r.server+" couldn't format: "+errMsg)
		return
	case len(edits) == 0:
		u.sayFormat(st, "Already formatted")
		return
	}
	be, ok := bufferEdits(st.Buf, edits)
	if !ok {
		u.sayFormat(st, "Not reformatted: "+r.server+"'s edits don't fit the file")
		return
	}
	be = narrowEdits(st.Buf, be)
	if len(be) == 0 {
		u.sayFormat(st, "Already formatted")
		return
	}
	st.Buf.BreakUndo()
	v.applyKeepingCarets(u, st, be, gtx.Now)
	st.Buf.BreakUndo()
	u.sayFormat(st, fmt.Sprintf("Reformatted %s · %s", linesWord(changedLines(be)), keymap.Spell("⌘Z")))
}

func bufferEdits(b *buffer.Buffer, edits []lang.Edit) ([]buffer.Edit, bool) {
	out := make([]buffer.Edit, 0, len(edits))
	valid := func(p buffer.Pos) bool {
		return p.Line >= 0 && p.Line < b.LineCount() && p.Col >= 0 && p.Col <= len([]rune(b.Line(p.Line)))
	}
	for _, e := range edits {
		r := buffer.Range{Start: buffer.Pos{Line: e.Line, Col: e.Col}, End: buffer.Pos{Line: e.EndLine, Col: e.EndCol}}
		if !valid(r.Start) || !valid(r.End) || r.End.Less(r.Start) {
			return nil, false
		}
		out = append(out, buffer.Edit{Range: r, Text: e.Text})
	}
	sorted := slices.Clone(out)
	slices.SortFunc(sorted, func(a, b buffer.Edit) int {
		if a.Range.Start.Less(b.Range.Start) {
			return -1
		}
		if b.Range.Start.Less(a.Range.Start) {
			return 1
		}
		return 0
	})
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Range.Start.Less(sorted[i-1].Range.End) {
			return nil, false
		}
	}
	return out, true
}

func narrowEdits(b *buffer.Buffer, edits []buffer.Edit) []buffer.Edit {
	out := make([]buffer.Edit, 0, len(edits))
	for _, e := range edits {
		old, nw := []rune(b.Slice(e.Range)), []rune(e.Text)
		p := 0
		for p < len(old) && p < len(nw) && old[p] == nw[p] {
			p++
		}
		s := 0
		for s < len(old)-p && s < len(nw)-p && old[len(old)-1-s] == nw[len(nw)-1-s] {
			s++
		}
		if p == len(old) && p == len(nw) {
			continue
		}
		start := advance(e.Range.Start, old[:p])
		end := advance(start, old[p:len(old)-s])
		out = append(out, buffer.Edit{Range: buffer.Range{Start: start, End: end}, Text: string(nw[p : len(nw)-s])})
	}
	return out
}

func advance(p buffer.Pos, text []rune) buffer.Pos {
	for _, r := range text {
		if r == '\n' {
			p.Line, p.Col = p.Line+1, 0
			continue
		}
		p.Col++
	}
	return p
}

func changedLines(edits []buffer.Edit) int {
	seen := map[int]bool{}
	for _, e := range edits {
		for l := e.Range.Start.Line; l <= e.Range.End.Line; l++ {
			seen[l] = true
		}
	}
	return len(seen)
}

func linesWord(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

func (v *EditorPane) reformatItems(u *CodeView, st *EditorState) []menus.MenuItem {
	why := u.formatWhy(st)
	s := u.LangStatus(st)
	part := why == "" && reformatPart(st, s, false) != nil
	label := "Reformat File"
	if part {
		label = "Reformat Selection"
	}
	main := menus.MenuItem{Id: "editor-reformat", Label: label, Hint: u.Hint(keymap.EditorReformat), Of: keymap.EditorReformat,
		Disabled: why != "", Line: why, Action: func() { v.reformat(u, st, false) }}
	if why == "" && len(st.Sels) > 0 && !st.Sels[0].Range().Empty() && !s.Can.FormatPart && s.Can.Known {
		main.Line = s.Server + " formats whole files"
	}
	items := append(v.navItems(u, st), v.docsItem(u, st), main)
	if part {
		items = append(items, menus.MenuItem{Id: "editor-reformat-file", Label: "Reformat File", Hint: u.Hint(keymap.EditorReformatFile), Of: keymap.EditorReformatFile,
			Action: func() { v.reformat(u, st, true) }})
	}
	return items
}

func (v *EditorPane) docsItem(u *CodeView, st *EditorState) menus.MenuItem {
	it := menus.MenuItem{Id: "editor-show-docs", Label: "Show Documentation", Hint: u.Hint(keymap.EditorShowDocs), Of: keymap.EditorShowDocs,
		Action: func() { v.showDocs(u, st) }}
	s := u.LangStatus(st)
	switch s.State {
	case "none":
		it.Disabled, it.Line = true, "No language server for "+s.Language+" files"
	case "off":
		it.Disabled, it.Line = true, s.Server+" is turned off in Settings › Editor"
	case "missing", "outdated":
		it.Disabled, it.Line = true, "Install "+s.Server+" for the documentation of "+s.Language+" names"
	case "needs":
		it.Disabled, it.Line = true, s.Server+" needs "+needsWhat(s)
	default:
		if s.Can.Known && !s.Can.Hover {
			it.Disabled, it.Line = true, s.Server+" has no documentation"
		}
	}
	return it
}

const formatSaveWait = 2 * time.Second

type formatSave struct {
	id                int
	version           uint64
	until             time.Time
	server, formatter string
}

func (st *EditorState) SaveFormatText() string {
	if st.saving == nil {
		return ""
	}
	return "Formatting with " + st.saving.formatter + "…"
}

func (v *EditorPane) formatAtSave(u *CodeView, st *EditorState) bool {
	if u.LangSrc == nil || st.locked() || st.saving != nil {
		return false
	}
	l := lang.ForPath(st.Path)
	if l.Server == nil || !u.State().Settings.Editor.FormatsOnSave(lang.ServerGroup(l)) {
		return false
	}
	s := u.LangStatus(st)
	if s.State != "ready" && s.State != "loading" || !s.Can.Format {
		return false
	}
	v.openDocument(u, st)
	if st.docVersion != st.Buf.Version() {
		st.docVersion = st.Buf.Version()
		u.LangSrc.ChangeDocument(st.Wt, st.Path, st.Buf.Text())
	}
	formatter, _ := lang.FormatterOf(l.Server)
	st.saving = &formatSave{id: u.LangSrc.Format(st.Wt, st.Path, nil), version: st.Buf.Version(), until: u.Now().Add(formatSaveWait),
		server: s.Who(), formatter: cmp.Or(formatter, s.Server)}
	u.WakeAt(u.Now().Add(20 * time.Millisecond))
	return true
}

func (v *EditorPane) pollFormatSave(u *CodeView, st *EditorState) {
	w := st.saving
	if w == nil || u.LangSrc == nil {
		return
	}
	asTyped := func(say string) {
		st.saving = nil
		v.write(u, st)
		if say != "" {
			u.sayFormat(st, say)
		}
	}
	if st.Buf == nil || st.Buf.Version() != w.version {
		asTyped("")
		return
	}
	edits, done, errMsg := u.LangSrc.FormatResult(w.id)
	if !done {
		if !u.Now().Before(w.until) {
			asTyped(fmt.Sprintf("%s didn't format in %d s; saved as typed", w.server, int(formatSaveWait/time.Second)))
			return
		}
		next := u.Now().Add(40 * time.Millisecond)
		if w.until.Before(next) {
			next = w.until
		}
		u.WakeAt(next)
		return
	}
	switch {
	case errMsg != "":
		asTyped(w.server + " couldn't format: " + errMsg + "; saved as typed")
		return
	case len(edits) == 0:
		asTyped("")
		return
	}
	be, ok := bufferEdits(st.Buf, edits)
	if !ok {
		asTyped("Not formatted: " + w.server + "'s edits don't fit the file; saved as typed")
		return
	}
	if be = narrowEdits(st.Buf, be); len(be) > 0 {
		st.Buf.BreakUndo()
		v.applyKeepingCarets(u, st, be, u.Now())
		st.Buf.BreakUndo()
	}
	st.saving = nil
	v.write(u, st)
	if len(be) > 0 {
		u.sayFormat(st, "Formatted by "+w.formatter)
	}
}

func needsWhat(s lang.Status) string {
	if s.Needs != nil && s.Needs.What != "" {
		return s.Needs.What
	}
	return "what's missing on this computer"
}
