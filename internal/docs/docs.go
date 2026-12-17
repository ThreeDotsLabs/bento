package docs

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
)

//go:embed pages
var embedded embed.FS

type Page struct {
	ID          string
	Title       string
	Description string
	URL         string
	Kind        string
	Sections    []Section
	Markdown    string
}

type Section struct {
	Anchor     string
	Heading    string
	Depth      int
	Trail      []string
	Own        string
	start, end int
}

type Library struct {
	pages []*Page
	byID  map[string]*Page
	index *index
}

var (
	loadOnce = sync.OnceValues(func() (*Library, error) {
		sub, err := fs.Sub(embedded, "pages")
		if err != nil {
			return nil, err
		}
		return New(sub)
	})
)

func Bento() (*Library, error) { return loadOnce() }

func New(fsys fs.FS) (*Library, error) {
	lib := &Library{byID: map[string]*Page{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		page, err := parsePage(strings.TrimSuffix(p, ".md"), string(b))
		if err != nil {
			return fmt.Errorf("docs page %s: %w", p, err)
		}
		lib.pages = append(lib.pages, page)
		lib.byID[page.ID] = page
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(lib.pages) == 0 {
		return nil, errors.New("no docs pages: make docs writes them")
	}
	slices.SortFunc(lib.pages, func(a, b *Page) int { return strings.Compare(a.ID, b.ID) })
	lib.index = newIndex(lib.pages)
	return lib, nil
}

func (l *Library) Pages() []*Page { return l.pages }

var (
	headingLine = regexp.MustCompile(`^(#{1,6}) +(.*?)(?: +\{#([^}]+)\})? *$`)
	fenceLine   = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
)

func parsePage(id, md string) (*Page, error) {
	p := &Page{ID: id, Kind: kindOf(id), Markdown: md}
	lines := strings.Split(md, "\n")
	lede := Section{Depth: 1}
	var fence string
	var stack []Section
	cur := &lede
	var sections []Section
	flush := func(end int) {
		cur.end = end
		cur.Own = strings.TrimSpace(strings.Join(ownLines(lines[cur.start:end], cur.Depth > 1), "\n"))
		sections = append(sections, *cur)
	}
	for i, line := range lines {
		if f := fenceLine.FindStringSubmatch(line); f != nil {
			switch {
			case fence == "":
				fence = f[1]
			case strings.HasPrefix(f[1], fence):
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		m := headingLine.FindStringSubmatch(line)
		if m == nil {
			if p.Title != "" && cur == &lede {
				if d, ok := strings.CutPrefix(line, "> "); ok && p.Description == "" {
					p.Description = strings.TrimSpace(d)
				}
				if u, ok := strings.CutPrefix(line, "Page: "); ok && p.URL == "" {
					p.URL = strings.TrimSpace(u)
				}
			}
			continue
		}
		depth := len(m[1])
		if depth == 1 {
			if p.Title == "" {
				p.Title = plain(m[2])
				lede.start = i + 1
			}
			continue
		}
		flush(i)
		for len(stack) > 0 && stack[len(stack)-1].Depth >= depth {
			stack = stack[:len(stack)-1]
		}
		trail := []string{p.Title}
		for _, s := range stack {
			trail = append(trail, s.Heading)
		}
		s := Section{Anchor: m[3], Heading: plain(m[2]), Depth: depth, Trail: trail, start: i}
		stack = append(stack, s)
		cur = &s
	}
	if p.Title == "" {
		return nil, errors.New("no # title")
	}
	if p.URL == "" {
		return nil, errors.New("no Page: line")
	}
	flush(len(lines))
	lede = sections[0]
	lede.Heading, lede.Trail = p.Title, nil
	lede.Own = strings.TrimSpace(strings.Join(dropHead(ownLines(lines[lede.start:lede.end], false)), "\n"))
	sections[0] = lede
	p.Sections = sections
	return p, nil
}

func ownLines(lines []string, hasHeading bool) []string {
	if hasHeading && len(lines) > 0 {
		return lines[1:]
	}
	return lines
}

func dropHead(lines []string) []string {
	out := lines[:0:0]
	for _, l := range lines {
		if strings.HasPrefix(l, "> ") || strings.HasPrefix(l, "Page: ") {
			continue
		}
		out = append(out, l)
	}
	return out
}

func kindOf(id string) string {
	folder, _, _ := strings.Cut(id, "/")
	switch folder {
	case "start":
		return "Tutorial"
	case "use-cases":
		return "Use case"
	case "guides":
		return "Feature guide"
	case "how-it-works":
		return "How it works"
	case "reference":
		return "Reference"
	}
	return "Overview"
}

func (p *Page) anchorOf(i int) string {
	if p.Sections[i].Anchor != "" {
		return p.Sections[i].Anchor
	}
	depth := p.Sections[i].Depth
	for j := i - 1; j > 0; j-- {
		if p.Sections[j].Depth >= depth {
			continue
		}
		if p.Sections[j].Anchor != "" {
			return p.Sections[j].Anchor
		}
		depth = p.Sections[j].Depth
	}
	return ""
}

func (p *Page) address(i int) (id, url string) {
	a := p.anchorOf(i)
	if a == "" {
		return p.ID, p.URL
	}
	return p.ID + "#" + a, p.URL + "#" + a
}

func (p *Page) spanOf(i int) (start, end int) {
	s := p.Sections[i]
	end = s.end
	for j := i + 1; j < len(p.Sections) && p.Sections[j].Depth > s.Depth; j++ {
		end = p.Sections[j].end
	}
	return s.start, end
}

func Address(s string) (id, anchor string) {
	s = strings.TrimSpace(s)
	s, anchor, _ = strings.Cut(s, "#")
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
		if j := strings.IndexByte(s, '/'); j >= 0 {
			s = s[j:]
		} else {
			s = ""
		}
	}
	s, _, _ = strings.Cut(s, "?")
	s = strings.Trim(s, "/")
	s = strings.TrimSuffix(s, ".md")
	s = strings.TrimSuffix(s, "/index")
	if s == "docs" || s == "" || s == "index" {
		return "index", strings.TrimSpace(anchor)
	}
	s = strings.TrimPrefix(s, "docs/")
	return strings.ToLower(s), strings.TrimSpace(anchor)
}

func (l *Library) Page(addr string) (*Page, string, error) {
	id, anchor := Address(addr)
	if p, ok := l.byID[id]; ok {
		return p, anchor, nil
	}
	return nil, "", l.noPage(id)
}

func (l *Library) noPage(id string) error {
	type near struct {
		id    string
		score int
	}
	var nears []near
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '/' || r == '-' })
	for _, p := range l.pages {
		score := 0
		for _, w := range words {
			if strings.Contains(p.ID, w) {
				score++
			}
		}
		if score > 0 {
			nears = append(nears, near{p.ID, score})
		}
	}
	slices.SortStableFunc(nears, func(a, b near) int { return b.score - a.score })
	msg := fmt.Sprintf("bento's docs have no page %q", id)
	if len(nears) > 0 {
		ids := make([]string, 0, 3)
		for _, n := range nears[:min(3, len(nears))] {
			ids = append(ids, n.id)
		}
		msg += "; near it: " + strings.Join(ids, ", ")
	}
	return errors.New(msg + ". list_docs lists every page, search_docs finds a section by its words")
}

func (p *Page) Section(want string) (int, error) {
	want = strings.TrimSpace(strings.TrimPrefix(want, "#"))
	if want == "" {
		return 0, nil
	}
	for i, s := range p.Sections {
		if i > 0 && s.Anchor == want {
			return i, nil
		}
	}
	norm := strings.ToLower(want)
	for i, s := range p.Sections {
		if i > 0 && (strings.EqualFold(s.Heading, want) || slug(s.Heading) == slug(norm)) {
			return i, nil
		}
	}
	var have []string
	for i, s := range p.Sections {
		if i > 0 && s.Anchor != "" && s.Depth == 2 {
			have = append(have, s.Anchor)
		}
	}
	msg := fmt.Sprintf("%s has no section %q", p.ID, want)
	if len(have) > 0 {
		msg += "; its sections: " + strings.Join(have, ", ")
	}
	return -1, errors.New(msg)
}

func (p *Page) Text(i int) string {
	lines := strings.Split(p.Markdown, "\n")
	start, end := p.spanOf(i)
	if i == 0 {
		start, end = 0, p.Sections[0].end
	}
	return strings.TrimSpace(strings.Join(lines[start:end], "\n"))
}

type Outline struct {
	Anchor  string `json:"anchor,omitempty"`
	Heading string `json:"heading"`
	Depth   int    `json:"depth"`
}

func (p *Page) Outline(depth int) []Outline {
	var out []Outline
	for _, s := range p.Sections[1:] {
		if s.Depth <= depth {
			out = append(out, Outline{Anchor: s.Anchor, Heading: s.Heading, Depth: s.Depth})
		}
	}
	return out
}

func (p *Page) OutlineUnder(i int) []Outline {
	var out []Outline
	for j := i + 1; j < len(p.Sections) && p.Sections[j].Depth > p.Sections[i].Depth; j++ {
		s := p.Sections[j]
		out = append(out, Outline{Anchor: s.Anchor, Heading: s.Heading, Depth: s.Depth})
	}
	return out
}

func (l *Library) Under(folder string) []*Page {
	folder = strings.Trim(strings.TrimPrefix(strings.Trim(folder, "/ "), "docs/"), "/")
	if folder == "" || folder == "docs" {
		return l.pages
	}
	var out []*Page
	for _, p := range l.pages {
		if p.ID == folder || strings.HasPrefix(p.ID, folder+"/") || path.Dir(p.ID) == folder {
			out = append(out, p)
		}
	}
	return out
}

var (
	codeSpan = regexp.MustCompile("`([^`]*)`")
	marks    = strings.NewReplacer("**", "", "__", "", "\\<", "<", "\\~", "~", "\\_", "_", "\\*", "*")
)

func plain(s string) string {
	return strings.TrimSpace(marks.Replace(codeSpan.ReplaceAllString(s, "$1")))
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || isWordRune(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}
