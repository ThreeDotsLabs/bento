package vim

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type cmdLine struct {
	prompt rune
	text   []rune
	from   Mode
	op     bool
}

func (e *Engine) CmdLine() (active bool, prompt string, text string) {
	if e.mode != CmdLine {
		return false, "", ""
	}
	return true, string(e.cmd.prompt), string(e.cmd.text)
}

func cmdColon(c *cmdCtx) {
	e := c.e
	if isVisual(e.mode) {
		e.exitVisual()
	}
	e.clearPending()
	e.startCmd(':')
}

func (e *Engine) startCmd(prompt rune) {
	e.cmd = cmdLine{prompt: prompt, from: e.mode, op: e.op != nil}
	e.mode = CmdLine
}

func (e *Engine) cmdKey(k Key) bool {
	if e.cmd.op {
		e.recKeys = append(e.recKeys, k)
	}
	switch k.token() {
	case "<Esc>", "<C-c>":
		e.mode = e.cmd.from
		e.clearPending()
	case "<CR>":
		e.runCmd()
	case "<BS>":
		if len(e.cmd.text) == 0 {
			e.mode = e.cmd.from
			e.clearPending()
			return true
		}
		e.cmd.text = e.cmd.text[:len(e.cmd.text)-1]
	case "<C-u>":
		e.cmd.text = nil
	case "<C-w>":
		t := e.cmd.text
		for len(t) > 0 && isWhite(t[len(t)-1]) {
			t = t[:len(t)-1]
		}
		for len(t) > 0 && !isWhite(t[len(t)-1]) {
			t = t[:len(t)-1]
		}
		e.cmd.text = t
	default:
		if ch := k.char(); ch != 0 {
			e.cmd.text = append(e.cmd.text, ch)
		}
	}
	return true
}

func (e *Engine) runCmd() {
	text := string(e.cmd.text)
	prompt := e.cmd.prompt
	e.mode = e.cmd.from
	if prompt == ':' {
		e.clearPending()
		e.ex(text)
		return
	}
	s := e.search
	if text != "" {
		re := translatePattern(text)
		if _, err := regexp.Compile(re); err != nil {
			e.t.Notify("E383: Invalid search string: " + text)
			e.clearPending()
			return
		}
		s = searchState{raw: text, re: re}
	}
	if s.re == "" {
		e.t.Notify("E35: No previous regular expression")
		e.clearPending()
		return
	}
	s.forward = prompt == '/'
	e.setSearch(s)
	e.runMotion(mSearchNext(false), 0)
}

func (e *Engine) ex(text string) {
	s := strings.TrimSpace(strings.TrimPrefix(text, ":"))
	switch {
	case s == "":
		return
	case s == "$":
		e.gotoLine(e.doc().last())
		return
	}
	if n, err := strconv.Atoi(s); err == nil {
		e.gotoLine(n - 1)
		return
	}
	name, bang := strings.CutSuffix(s, "!")
	for i := range table {
		r := &table[i]
		if r.Kind == KindEx && slices.Contains(r.names, name) {
			if err := r.ex(e, bang); err != nil {
				e.t.Notify(err.Error())
			}
			return
		}
	}
	e.t.Notify("E492: Not an editor command: " + s)
}

func (e *Engine) gotoLine(l int) {
	d := e.doc()
	l = clampInt(l, 0, d.last())
	e.setCarets([]buffer.Selection{buffer.Caret(Pos{Line: l, Col: d.firstNonBlank(l)})})
}

func bangArg(bang bool) string {
	if bang {
		return "!"
	}
	return ""
}

func exSave(e *Engine, bang bool) error  { return e.t.Command("save", bangArg(bang)) }
func exClose(e *Engine, bang bool) error { return e.t.Command("close", bangArg(bang)) }
func exHelp(e *Engine, _ bool) error     { return e.t.Command("help", "") }

func exSaveClose(e *Engine, bang bool) error {
	if err := exSave(e, bang); err != nil {
		return err
	}
	return exClose(e, bang)
}

func exNoHighlight(e *Engine, _ bool) error {
	e.t.SetSearchHighlight("")
	return nil
}

type searchState struct {
	raw     string
	re      string
	forward bool
}

func (e *Engine) setSearch(s searchState) {
	e.search = s
	e.t.SetSearchHighlight(s.re)
}

func translatePattern(p string) string {
	var sb strings.Builder
	upper := false
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			if rs[i+1] == '<' || rs[i+1] == '>' {
				sb.WriteString(`\b`)
			} else {
				sb.WriteRune(rs[i])
				sb.WriteRune(rs[i+1])
			}
			i++
			continue
		}
		upper = upper || unicode.IsUpper(rs[i])
		sb.WriteRune(rs[i])
	}
	if !upper {
		return "(?i)" + sb.String()
	}
	return sb.String()
}

func mSearchNext(reverse bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		s := m.e.search
		if s.re == "" {
			m.e.t.Notify("E35: No previous regular expression")
			return mres{}
		}
		return m.e.searchFrom(d, from, s.forward != reverse, m.count)
	}
}

func mStar(forward bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		word, start, keyword, ok := wordUnder(d, from)
		if !ok {
			m.e.t.Notify("E348: No string under cursor")
			return mres{}
		}
		s := searchState{raw: word, re: regexp.QuoteMeta(word), forward: forward}
		if keyword {
			s.raw, s.re = `\<`+word+`\>`, `\b`+s.re+`\b`
		}
		m.e.setSearch(s)
		if !forward {
			from = start
		}
		return m.e.searchFrom(d, from, forward, m.count)
	}
}

func (e *Engine) searchFrom(d *doc, from Pos, forward bool, count int) mres {
	p := from
	for i := 0; i < count; i++ {
		var r buffer.Range
		var ok bool
		if forward {
			r, ok = e.t.Find(e.search.re, searchStart(d, p), true, true)
		} else {
			r, ok = e.t.Find(e.search.re, p, false, true)
		}
		if !ok {
			e.t.Notify("E486: Pattern not found: " + e.search.raw)
			return mres{}
		}
		p = r.Start
	}
	return at(p)
}

func searchStart(d *doc, p Pos) Pos {
	switch {
	case p.Col < d.length(p.Line):
		return Pos{Line: p.Line, Col: p.Col + 1}
	case p.Line < d.last():
		return Pos{Line: p.Line + 1}
	}
	return Pos{}
}

func wordUnder(d *doc, p Pos) (word string, start Pos, keyword, ok bool) {
	l := d.line(p.Line)
	for _, kw := range []bool{true, false} {
		in := func(r rune) bool { return isWordChar(r) == kw && !isWhite(r) }
		if !kw {
			in = func(r rune) bool { return !isWhite(r) }
		}
		i := minInt(p.Col, len(l))
		for i < len(l) && !in(l[i]) {
			i++
		}
		if i == len(l) {
			continue
		}
		s := i
		for s > 0 && in(l[s-1]) {
			s--
		}
		e := i
		for e < len(l) && in(l[e]) {
			e++
		}
		return string(l[s:e]), Pos{Line: p.Line, Col: s}, kw, true
	}
	return "", Pos{}, false, false
}
