package markdown

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

func ParseHTML(src string) []Block {
	root := htmlTree(src)
	root.settle()
	c := htmlReader{last: strings.Count(src, "\n") + 1}
	return c.blocks(root.kids, style{}, 0)
}

const htmlMaxDepth = 200

type hnode struct {
	tag            string
	text           string
	attrs          []html.Attribute
	kids           []*hnode
	line, from, to int
	block          bool
}

func (n *hnode) attr(key string) (string, bool) {
	for _, a := range n.attrs {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func (n *hnode) settle() {
	n.block = htmlBlocks[n.tag]
	for _, k := range n.kids {
		k.settle()
		n.to = max(n.to, k.to)
		n.block = n.block || k.block
	}
}

func set(names string) map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(names) {
		m[n] = true
	}
	return m
}

var (
	htmlVoid                 = set("area base br col embed hr img input link meta param source track wbr")
	htmlBlocks               = set("address article aside blockquote body caption center dd details dialog dir div dl dt fieldset figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup hr html li main menu nav ol p pre section summary table tbody td tfoot th thead tr ul")
	htmlDropped              = set("applet area audio base canvas datalist embed frame frameset head iframe input link map math meta noembed noframes noscript object optgroup option param plaintext script select source style svg template textarea title track video xmp")
	htmlEndsP                = set("address article aside blockquote center dd details dialog dir div dl dt fieldset figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup hr li main menu nav ol p pre section summary table ul")
	htmlPScope               = set("button caption table td th")
	htmlTableTags            = set("caption table tbody td tfoot th thead tr")
	htmlEndScope             = set("caption table td th")
	htmlP, htmlLi, htmlLists = set("p"), set("li"), set("ul ol menu dir table")
	htmlTerms, htmlTermLists = set("dd dt"), set("dl table")
	htmlRow, htmlTable       = set("tr"), set("table")
	htmlCells, htmlRows      = set("td th"), set("tr table")
	htmlSections             = set("thead tbody tfoot")
)

var newline = []byte("\n")

func htmlTree(src string) *hnode {
	root := &hnode{tag: "#root", line: 1, from: 1, to: 1}
	stack := []*hnode{root}
	open := func(names, stops map[string]bool) int {
		for i := len(stack) - 1; i >= 1; i-- {
			switch t := stack[i].tag; {
			case names[t]:
				return i
			case stops[t]:
				return 0
			}
		}
		return 0
	}
	closeOpen := func(names, stops map[string]bool) {
		if i := open(names, stops); i > 0 {
			stack = stack[:i]
		}
	}
	z := html.NewTokenizer(strings.NewReader(src))
	line := 1
	for {
		tt := z.Next()
		raw := z.Raw()
		at := line
		line += bytes.Count(raw, newline)
		top := stack[len(stack)-1]
		switch tt {
		case html.ErrorToken:
			return root
		case html.TextToken:
			n := &hnode{line: at, from: at, to: at}
			if trimmed := bytes.TrimLeft(raw, " \t\r\n\f"); len(trimmed) > 0 {
				n.from = at + bytes.Count(raw[:len(raw)-len(trimmed)], newline)
				n.to = n.from + bytes.Count(bytes.TrimRight(trimmed, " \t\r\n\f"), newline)
			}
			n.text = string(z.Text())
			top.kids = append(top.kids, n)
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			n := &hnode{tag: string(name), line: at, from: at, to: line}
			for more {
				var k, v []byte
				k, v, more = z.TagAttr()
				n.attrs = append(n.attrs, html.Attribute{Key: string(k), Val: string(v)})
			}
			switch n.tag {
			case "li":
				closeOpen(htmlLi, htmlLists)
			case "dd", "dt":
				closeOpen(htmlTerms, htmlTermLists)
			case "tr":
				closeOpen(htmlRow, htmlTable)
			case "td", "th":
				closeOpen(htmlCells, htmlRows)
			case "thead", "tbody", "tfoot":
				closeOpen(htmlSections, htmlTable)
			}
			if htmlEndsP[n.tag] {
				closeOpen(htmlP, htmlPScope)
			}
			top = stack[len(stack)-1]
			top.kids = append(top.kids, n)
			if tt == html.StartTagToken && !htmlVoid[n.tag] && len(stack) <= htmlMaxDepth {
				stack = append(stack, n)
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			for i := len(stack) - 1; i >= 1; i-- {
				t := stack[i].tag
				if t == tag {
					stack[i].to = line
					stack = stack[:i]
					break
				}
				if htmlEndScope[t] && !htmlTableTags[tag] || t == "table" {
					break
				}
			}
		}
	}
}

type htmlReader struct{ last int }

func (c htmlReader) at(b Block, from, to int) Block {
	b.From = min(max(from, 1), c.last)
	b.To = min(max(to, b.From), c.last)
	return b
}

func (c htmlReader) skip(n *hnode) bool {
	if htmlDropped[n.tag] {
		return true
	}
	if _, ok := n.attr("hidden"); ok {
		return true
	}
	css := squashed(n)
	return strings.Contains(css, "display:none") || strings.Contains(css, "visibility:hidden") || strings.Contains(css, "mso-hide:all")
}

func squashed(n *hnode) string {
	css, ok := n.attr("style")
	if !ok {
		return ""
	}
	return strings.ToLower(strings.Join(strings.Fields(css), ""))
}

func styled(n *hnode, st style) style {
	switch n.tag {
	case "a":
		if href, _ := n.attr("href"); safeLink(href, true) != "" {
			st.link = safeLink(href, true)
		}
	case "b", "strong":
		st.bold = true
	case "i", "em", "cite", "dfn", "var":
		st.italic = true
	case "s", "strike", "del":
		st.strike = true
	case "code", "kbd", "samp", "tt":
		st.code = true
	}
	return st
}

func safeLink(link string, mail bool) string {
	link = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, strings.TrimFunc(link, func(r rune) bool { return r <= ' ' }))
	switch {
	case link == "" || link[0] == '#' || link[0] == '@':
		return ""
	case strings.HasPrefix(link, "//"):
		return "https:" + link
	}
	if i := strings.IndexAny(link, ":/?#"); i >= 0 && link[i] == ':' {
		switch strings.ToLower(link[:i]) {
		case "http", "https":
		case "mailto":
			if !mail {
				return ""
			}
		default:
			return ""
		}
	}
	return link
}

var pixelRE = regexp.MustCompile(`(^|;)(max-)?(width|height):[01](px)?(!important)?(;|$)`)

func tracker(n *hnode) bool {
	for _, k := range []string{"width", "height"} {
		v, ok := n.attr(k)
		if !ok {
			continue
		}
		digits := strings.TrimSpace(v)
		if i := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }); i >= 0 {
			digits = digits[:i]
		}
		if px, err := strconv.Atoi(digits); err == nil && px <= 1 {
			return true
		}
	}
	return pixelRE.MatchString(squashed(n))
}

type inlineRun struct {
	out      []Inline
	from, to int
	blank    bool
}

func newRun() *inlineRun { return &inlineRun{blank: true} }

func (r *inlineRun) add(in Inline, from, to int) {
	if n := len(r.out); n > 0 && !in.Image && sameStyle(r.out[n-1], in) {
		r.out[n-1].Text += in.Text
	} else {
		r.out = append(r.out, in)
	}
	if strings.TrimSpace(in.Text) == "" {
		return
	}
	if r.from == 0 {
		r.from = from
	}
	r.to = max(r.to, to)
}

func (r *inlineRun) text(s string, st style, from, to int) {
	var b strings.Builder
	for _, c := range s {
		switch c {
		case ' ', '\t', '\n', '\r', '\f':
			if !r.blank {
				b.WriteByte(' ')
				r.blank = true
			}
		default:
			b.WriteRune(c)
			r.blank = false
		}
	}
	if b.Len() > 0 {
		r.add(Inline{Text: b.String(), Bold: st.bold, Italic: st.italic, Strike: st.strike, Code: st.code, Link: st.link}, from, to)
	}
}

func (r *inlineRun) space() {
	if n := len(r.out); n > 0 && !r.blank {
		r.out[n-1].Text += " "
		r.blank = true
	}
}

func (r *inlineRun) feed() {
	n := len(r.out)
	if n == 0 {
		return
	}
	r.out[n-1].Text = strings.TrimRight(r.out[n-1].Text, " ") + "\n"
	r.blank = true
}

func (r *inlineRun) finish() []Inline {
	for n := len(r.out); n > 0; n = len(r.out) {
		last := &r.out[n-1]
		last.Text = strings.TrimRight(last.Text, " \n")
		if last.Text != "" {
			break
		}
		r.out = r.out[:n-1]
	}
	return r.out
}

func (c htmlReader) inline(n *hnode, st style, r *inlineRun) {
	if n.tag == "" {
		r.text(n.text, st, n.from, n.to)
		return
	}
	if c.skip(n) {
		return
	}
	switch n.tag {
	case "br":
		r.feed()
		return
	case "img":
		c.image(n, st, r)
		return
	}
	st = styled(n, st)
	if htmlBlocks[n.tag] {
		r.space()
	}
	for _, k := range n.kids {
		c.inline(k, st, r)
	}
	if htmlBlocks[n.tag] {
		r.space()
	}
}

func (c htmlReader) image(n *hnode, st style, r *inlineRun) {
	raw, _ := n.attr("src")
	alt, _ := n.attr("alt")
	alt = strings.Join(strings.Fields(alt), " ")
	src := safeLink(raw, false)
	switch {
	case strings.TrimSpace(raw) == "" || tracker(n):
		return
	case src == "":
		r.text(alt, st, n.from, n.to)
		return
	}
	w, _ := n.attr("width")
	h, _ := n.attr("height")
	r.add(Inline{Text: "🖼 " + alt + " ↗", Bold: st.bold, Italic: st.italic, Strike: st.strike, Code: st.code, Link: src, Image: true, Alt: alt,
		Width: pixels(w), Height: pixels(h)}, n.from, n.to)
	r.blank = false
}

func (c htmlReader) flat(n *hnode, st style) []Inline {
	r := newRun()
	for _, k := range n.kids {
		c.inline(k, st, r)
	}
	return r.finish()
}

func (c htmlReader) blocks(kids []*hnode, st style, ordered int) []Block {
	var out []Block
	run := newRun()
	flush := func() {
		if in := run.finish(); len(in) > 0 {
			out = append(out, c.at(Block{Kind: Paragraph, Inlines: in}, run.from, run.to))
		}
		run = newRun()
	}
	for _, n := range kids {
		if !n.block {
			c.inline(n, st, run)
			continue
		}
		if c.skip(n) {
			continue
		}
		flush()
		out = append(out, c.block(n, st, ordered)...)
	}
	flush()
	return out
}

func (c htmlReader) block(n *hnode, st style, ordered int) []Block {
	text := func(b Block, st style) []Block {
		if b.Inlines = c.flat(n, st); len(b.Inlines) == 0 {
			return nil
		}
		return []Block{c.at(b, n.from, n.to)}
	}
	switch n.tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return text(Block{Kind: Heading, Level: int(n.tag[1] - '0')}, st)
	case "p":
		return text(Block{Kind: Paragraph}, st)
	case "dt":
		st.bold = true
		return text(Block{Kind: Paragraph}, st)
	case "hr":
		return []Block{c.at(Block{Kind: Rule}, n.from, n.to)}
	case "pre":
		return c.pre(n)
	case "ul", "ol", "menu", "dir":
		return c.list(n, st, ordered)
	case "blockquote":
		if kids := c.blocks(n.kids, st, ordered); len(kids) > 0 {
			return []Block{c.at(Block{Kind: Quote, Children: kids}, n.from, n.to)}
		}
		return nil
	case "details":
		d := Block{Kind: Details, Summary: "Details"}
		var rest []*hnode
		for _, k := range n.kids {
			if k.tag == "summary" && d.Summary == "Details" && !c.skip(k) {
				if s := plainInlines(c.flat(k, style{})); s != "" {
					d.Summary = strings.ReplaceAll(s, "\n", " ")
				}
				continue
			}
			rest = append(rest, k)
		}
		d.Children = c.blocks(rest, st, ordered)
		return []Block{c.at(d, n.from, n.to)}
	case "table":
		if rows := dataRows(n); rows != nil {
			return c.table(n, rows, st)
		}
	}
	return c.blocks(n.kids, styled(n, st), ordered)
}

func (c htmlReader) list(n *hnode, st style, ordered int) []Block {
	l := Block{Kind: List, Ordered: n.tag == "ol"}
	inside := ordered
	if l.Ordered {
		l.Start, l.Nested = 1, ordered
		if v, _ := n.attr("start"); v != "" {
			if start, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				l.Start = start
			}
		}
		inside++
	}
	var loose []*hnode
	item := func(kids []*hnode, from, to int) {
		it := Item{Blocks: c.blocks(kids, st, inside)}
		for _, k := range kids {
			if k.tag == "" && strings.TrimSpace(k.text) == "" {
				continue
			}
			if kind, _ := k.attr("type"); k.tag == "input" && strings.EqualFold(kind, "checkbox") {
				_, checked := k.attr("checked")
				it.Task = &checked
			}
			break
		}
		for _, b := range it.Blocks {
			to = max(to, b.To)
		}
		span := c.at(Block{}, from, to)
		it.From, it.To = span.From, span.To
		l.Items = append(l.Items, it)
	}
	flush := func() {
		if len(loose) > 0 && len(c.blocks(loose, st, inside)) > 0 {
			item(loose, loose[0].from, loose[len(loose)-1].to)
		}
		loose = nil
	}
	for _, k := range n.kids {
		if k.tag != "li" {
			loose = append(loose, k)
			continue
		}
		flush()
		if !c.skip(k) {
			item(k.kids, k.from, k.to)
		}
	}
	flush()
	if len(l.Items) == 0 {
		return nil
	}
	return []Block{c.at(l, n.from, n.to)}
}

var classLangRE = regexp.MustCompile(`(?:^|\s)lang(?:uage)?-([\w+#.-]+)`)

func (c htmlReader) pre(n *hnode) []Block {
	var b strings.Builder
	first, lang := 0, ""
	var walk func(*hnode)
	walk = func(n *hnode) {
		switch {
		case n.tag == "":
			if first == 0 {
				first = n.line
			}
			b.WriteString(n.text)
			return
		case c.skip(n):
			return
		case n.tag == "br":
			b.WriteByte('\n')
			return
		}
		if class, _ := n.attr("class"); lang == "" {
			if m := classLangRE.FindStringSubmatch(class); m != nil {
				lang = m[1]
			}
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(n)
	text := strings.ReplaceAll(b.String(), "\r\n", "\n")
	if strings.HasPrefix(text, "\n") {
		text = text[1:]
		first++
	}
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	code := c.at(Block{Kind: Code, Lang: lang}, n.from, n.to)
	code.TextLine = min(max(first, code.From), code.To)
	lines := strings.Split(text, "\n")
	if room := code.To - code.TextLine + 1; len(lines) > room {
		lines = append(lines[:room-1], strings.Join(lines[room-1:], " "))
	}
	code.Text = strings.Join(lines, "\n")
	return []Block{code}
}

func tableRows(n *hnode) []*hnode {
	var rows []*hnode
	for _, k := range n.kids {
		switch k.tag {
		case "tr":
			rows = append(rows, k)
		case "thead", "tbody", "tfoot":
			for _, r := range k.kids {
				if r.tag == "tr" {
					rows = append(rows, r)
				}
			}
		}
	}
	return rows
}

func cellsOf(row *hnode) []*hnode {
	var cells []*hnode
	for _, k := range row.kids {
		if k.tag == "td" || k.tag == "th" {
			cells = append(cells, k)
		}
	}
	return cells
}

func spanOf(cell *hnode) int {
	v, _ := cell.attr("colspan")
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 1
	}
	return min(max(n, 1), 100)
}

func dataRows(n *hnode) []*hnode {
	if role, _ := n.attr("role"); strings.EqualFold(role, "presentation") || strings.EqualFold(role, "none") {
		return nil
	}
	rows := tableRows(n)
	header, columns := false, 0
	for _, k := range n.kids {
		header = header || k.tag == "thead" || k.tag == "caption"
	}
	for _, row := range rows {
		width := 0
		for _, cell := range cellsOf(row) {
			for _, k := range cell.kids {
				if k.block {
					return nil
				}
			}
			header = header || cell.tag == "th"
			width += spanOf(cell)
		}
		columns = max(columns, width)
	}
	if columns < 2 || !header && len(rows) < 2 {
		return nil
	}
	return rows
}

func (c htmlReader) table(n *hnode, rows []*hnode, st style) []Block {
	t := c.at(Block{Kind: Table}, n.from, n.to)
	columns := 0
	for i, row := range rows {
		var cells []Cell
		for _, cell := range cellsOf(row) {
			if c.skip(cell) {
				continue
			}
			if i == 0 {
				t.Aligns = append(t.Aligns, alignOf(cell))
			}
			cells = append(cells, Cell(c.flat(cell, st)))
			for range spanOf(cell) - 1 {
				cells = append(cells, nil)
				if i == 0 {
					t.Aligns = append(t.Aligns, AlignNone)
				}
			}
		}
		columns = max(columns, len(cells))
		t.Rows = append(t.Rows, cells)
		t.RowLines = append(t.RowLines, c.at(Block{}, row.from, row.from).From)
	}
	if columns == 0 {
		return nil
	}
	for i := range t.Rows {
		for len(t.Rows[i]) < columns {
			t.Rows[i] = append(t.Rows[i], nil)
		}
	}
	for len(t.Aligns) < columns {
		t.Aligns = append(t.Aligns, AlignNone)
	}
	return []Block{t}
}

func alignOf(cell *hnode) Align {
	align, _ := cell.attr("align")
	css := squashed(cell)
	switch {
	case strings.EqualFold(align, "center") || strings.Contains(css, "text-align:center"):
		return AlignCenter
	case strings.EqualFold(align, "right") || strings.Contains(css, "text-align:right"):
		return AlignRight
	case strings.EqualFold(align, "left") || strings.Contains(css, "text-align:left"):
		return AlignLeft
	}
	return AlignNone
}

var tagNameRE = regexp.MustCompile(`^</?([a-zA-Z][a-zA-Z0-9-]*)`)

var htmlInline = set("a abbr b bdi bdo big cite code data del dfn em font i ins kbd label mark nobr q s samp small span strike strong sub sup time tt u var")

func knownTag(name string) bool {
	return htmlInline[name] || htmlBlocks[name] || htmlDropped[name] || htmlVoid[name] || htmlTableTags[name]
}

func htmlTag(raw string) (*hnode, bool) {
	m := tagNameRE.FindStringSubmatch(raw)
	if m == nil {
		return nil, false
	}
	name := strings.ToLower(m[1])
	if !knownTag(name) {
		return nil, false
	}
	if kids := htmlTree(raw).kids; len(kids) == 1 && kids[0].tag == name {
		return kids[0], true
	}
	return &hnode{tag: name}, true
}

func closed(tag string, st, base style) style {
	switch was := styled(&hnode{tag: tag}, style{}); {
	case tag == "a":
		st.link = base.link
	case was.bold:
		st.bold = base.bold
	case was.italic:
		st.italic = base.italic
	case was.strike:
		st.strike = base.strike
	case was.code:
		st.code = base.code
	}
	return st
}

func htmlBlock(raw string, from, to int) []Block {
	for _, m := range tagRE.FindAllString(raw, -1) {
		if _, known := htmlTag(m); !known {
			return []Block{{Kind: Paragraph, Inlines: []Inline{{Text: raw}}, From: from, To: to}}
		}
	}
	doc := ParseHTML(raw)
	shiftLines(doc, from-1, to)
	return doc
}

func shiftLines(doc []Block, by, last int) {
	at := func(line int) int { return min(line+by, last) }
	for i := range doc {
		b := &doc[i]
		b.From, b.To = at(b.From), at(b.To)
		if b.TextLine > 0 {
			b.TextLine = at(b.TextLine)
		}
		for k := range b.RowLines {
			b.RowLines[k] = at(b.RowLines[k])
		}
		for k := range b.Items {
			b.Items[k].From, b.Items[k].To = at(b.Items[k].From), at(b.Items[k].To)
			shiftLines(b.Items[k].Blocks, by, last)
		}
		shiftLines(b.Children, by, last)
	}
}

func pixels(v string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), "px"))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
