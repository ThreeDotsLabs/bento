package app

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

type hoverResult struct {
	hover lang.Hover
	done  bool
	err   string
}

type formatResult struct {
	edits []lang.Edit
	done  bool
	err   string
}

const formatWithin = 20 * time.Second

func canOf(s *langSession) lang.Can {
	if s == nil || !s.ready {
		return lang.Can{}
	}
	return lang.Can{Known: true, Hover: bool(s.caps.HoverProvider), Format: bool(s.caps.FormattingProvider), FormatPart: bool(s.caps.RangeFormattingProvider)}
}

func (a *App) Hover(wt core.ID, path string, line, col int) int {
	a.lang.mu.Lock()
	a.lang.last++
	id := a.lang.last
	if a.lang.hovers == nil {
		a.lang.hovers = map[int]*hoverResult{}
	}
	r := &hoverResult{}
	a.lang.hovers[id] = r
	a.lang.mu.Unlock()
	s, d, c, uri := a.docOf(wt, path)
	if s == nil || d == nil || c == nil {
		a.lang.mu.Lock()
		r.done, r.err = true, "the language server is not running"
		a.lang.mu.Unlock()
		return id
	}
	a.lang.mu.Lock()
	pos, sent := d.position(line, col), d.sent
	a.lang.mu.Unlock()
	asked := time.Now()
	ctx, done := a.askContext(id, s, navWithin)
	a.background(func() {
		defer done()
		waitSent(sent)
		h, err := c.Hover(ctx, uri, pos)
		var hover lang.Hover
		if err == nil {
			a.noteTook(s, "hover", time.Since(asked))
			text, plain := strings.TrimSpace(h.Contents.Value), h.Contents.Kind == "plaintext"
			hover = lang.Hover{Text: text, Plain: plain}
			if text != "" {
				hover.Docs = lang.ReadDocs(s.adapter, text, plain)
			}
		}
		a.post(func() {
			a.lang.mu.Lock()
			defer a.lang.mu.Unlock()
			r.done = true
			if err != nil {
				r.err = askFailed(ctx, err, lang.TitleOf(s.adapter), navWithin)
				return
			}
			r.hover = hover
		})
	})
	return id
}

func (a *App) HoverResult(id int) (h lang.Hover, done bool, errMsg string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	r, ok := a.lang.hovers[id]
	if !ok {
		return lang.Hover{}, true, "no such request"
	}
	if r.done {
		delete(a.lang.hovers, id)
	}
	return r.hover, r.done, r.err
}

func (a *App) Format(wt core.ID, path string, part *lang.Span) int {
	a.lang.mu.Lock()
	a.lang.last++
	id := a.lang.last
	if a.lang.formats == nil {
		a.lang.formats = map[int]*formatResult{}
	}
	r := &formatResult{}
	a.lang.formats[id] = r
	a.lang.mu.Unlock()
	fail := func(msg string) int {
		a.lang.mu.Lock()
		r.done, r.err = true, msg
		a.lang.mu.Unlock()
		return id
	}
	s, d, c, uri := a.docOf(wt, path)
	if s == nil || d == nil || c == nil {
		return fail("the language server is not running")
	}
	name := lang.TitleOf(s.adapter)
	a.lang.mu.Lock()
	can := canOf(s)
	lines, text, sent := d.lines, d.text, d.sent
	var rng lsp.Range
	if part != nil {
		rng = lsp.Range{Start: d.position(part.Line, part.Col), End: d.position(part.EndLine, part.EndCol)}
	}
	a.lang.mu.Unlock()
	if !can.Format {
		return fail(name + " doesn't format " + lang.ForPath(path).Name + " files")
	}
	if part != nil && !can.FormatPart {
		part = nil
	}
	where := a.optionsWhere(wt, path)
	asked := time.Now()
	ctx, done := a.askContext(id, s, formatWithin)
	a.background(func() {
		defer done()
		opts := where.options(a, text)
		waitSent(sent)
		var edits []lsp.TextEdit
		var err error
		if part != nil {
			edits, err = c.RangeFormatting(ctx, uri, rng, opts)
		} else {
			edits, err = c.Formatting(ctx, uri, opts)
		}
		out, cerr := editsOf(edits, lines)
		if err == nil {
			a.noteTook(s, "format", time.Since(asked))
		}
		a.post(func() {
			a.lang.mu.Lock()
			defer a.lang.mu.Unlock()
			r.done = true
			switch {
			case err != nil:
				r.err = askFailed(ctx, err, name, formatWithin)
			case cerr != nil:
				r.err = cerr.Error()
			default:
				r.edits = out
			}
		})
	})
	return id
}

func (a *App) FormatResult(id int) (edits []lang.Edit, done bool, errMsg string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	r, ok := a.lang.formats[id]
	if !ok {
		return nil, true, "no such request"
	}
	if r.done {
		delete(a.lang.formats, id)
	}
	return r.edits, r.done, r.err
}

func editsOf(edits []lsp.TextEdit, lines []string) ([]lang.Edit, error) {
	out := make([]lang.Edit, 0, len(edits))
	col := func(p lsp.Position) (int, bool) {
		switch {
		case p.Line < len(lines):
			return lsp.FromUTF16(lines[p.Line], p.Character), true
		case p.Line == len(lines) && p.Character == 0:
			return 0, true
		}
		return 0, false
	}
	for _, e := range edits {
		c0, ok0 := col(e.Range.Start)
		c1, ok1 := col(e.Range.End)
		if !ok0 || !ok1 {
			return nil, fmt.Errorf("the server's edits fall outside the file (line %d)", max(e.Range.Start.Line, e.Range.End.Line)+1)
		}
		l0, l1 := e.Range.Start.Line, e.Range.End.Line
		if l0 == len(lines) {
			l0, c0 = len(lines)-1, len([]rune(lines[len(lines)-1]))
		}
		if l1 == len(lines) {
			l1, c1 = len(lines)-1, len([]rune(lines[len(lines)-1]))
		}
		out = append(out, lang.Edit{Span: lang.Span{Line: l0, Col: c0, EndLine: l1, EndCol: c1}, Text: strings.ReplaceAll(e.NewText, "\r\n", "\n")})
	}
	return out, nil
}

type optionsAt struct{ full, root string }

func (a *App) optionsWhere(wt core.ID, path string) optionsAt {
	full, ok := a.filePath(wt, path)
	_, w, have := a.worktreeOf(wt)
	if !ok || !have {
		return optionsAt{}
	}
	return optionsAt{full: full, root: filepath.Clean(expandPath(a.Files, w.Path))}
}

func (o optionsAt) options(a *App, text string) lsp.FormattingOptions {
	opts := indentationOf(text)
	if o.root == "" {
		return opts
	}
	full, root := o.full, o.root
	r, err := a.Files.OpenRoot(root)
	if err != nil {
		return opts
	}
	defer r.Close()
	read := func(p string) (string, bool) {
		rel, err := filepath.Rel(root, p)
		if err != nil || !filepath.IsLocal(rel) {
			return "", false
		}
		b, err := files.ReadIn(r, rel, 64<<10)
		return string(b), err == nil
	}
	return editorConfig(full, root, read, opts)
}

func indentationOf(text string) lsp.FormattingOptions {
	tabs, spaced := 0, 0
	steps := map[int]int{}
	prev := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		switch {
		case line[0] == '\t':
			tabs++
		case line[0] == ' ':
			spaced++
			n := len(line) - len(strings.TrimLeft(line, " "))
			if d := n - prev; d > 0 {
				steps[d]++
			}
			prev = n
			continue
		}
		prev = 0
	}
	if tabs >= spaced {
		return lsp.FormattingOptions{TabSize: 4, InsertSpaces: tabs == 0 && spaced > 0}
	}
	best, most := 4, 0
	for d, n := range steps {
		if n > most || (n == most && d < best) {
			best, most = d, n
		}
	}
	return lsp.FormattingOptions{TabSize: best, InsertSpaces: true}
}

func editorConfig(file, root string, read func(string) (string, bool), opts lsp.FormattingOptions) lsp.FormattingOptions {
	var style, size string
	dir := filepath.Dir(file)
	for {
		if text, ok := read(filepath.Join(dir, ".editorconfig")); ok {
			st, sz, isRoot := editorConfigFor(text, file, dir)
			if style == "" {
				style = st
			}
			if size == "" {
				size = sz
			}
			if isRoot {
				break
			}
		}
		if dir == root || root == "" || !strings.HasPrefix(dir, root) {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	switch style {
	case "tab":
		opts.InsertSpaces = false
	case "space":
		opts.InsertSpaces = true
	}
	if n, err := strconv.Atoi(size); err == nil && n > 0 {
		opts.TabSize = n
	}
	return opts
}

func editorConfigFor(text, file, dir string) (style, size string, root bool) {
	rel, err := filepath.Rel(dir, file)
	if err != nil {
		return "", "", false
	}
	rel = filepath.ToSlash(rel)
	match, preamble := false, true
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' && strings.HasSuffix(line, "]") {
			preamble = false
			match = editorConfigMatch(line[1:len(line)-1], rel)
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.ToLower(strings.TrimSpace(v))
		switch {
		case preamble && k == "root":
			root = v == "true"
		case match && k == "indent_style":
			style = v
		case match && k == "indent_size":
			size = v
		}
	}
	return style, size, root
}

func editorConfigMatch(glob, rel string) bool {
	if i := strings.Index(glob, "{"); i >= 0 {
		if j := strings.Index(glob[i:], "}"); j > 0 {
			for _, alt := range strings.Split(glob[i+1:i+j], ",") {
				if editorConfigMatch(glob[:i]+alt+glob[i+j+1:], rel) {
					return true
				}
			}
			return false
		}
	}
	glob = strings.ReplaceAll(glob, "**", "*")
	if !strings.Contains(glob, "/") {
		ok, _ := path.Match(glob, path.Base(rel))
		return ok
	}
	ok, _ := path.Match(strings.TrimPrefix(glob, "/"), rel)
	return ok
}

func (a *App) LangRan() []string {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	var out []string
	for _, s := range a.lang.sessions {
		if !slices.Contains(out, s.group) {
			out = append(out, s.group)
		}
	}
	slices.Sort(out)
	return out
}
