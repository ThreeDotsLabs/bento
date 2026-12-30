package review

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const SummaryRows = 8

const summaryColours = 5

type Summary struct {
	Files                                       int
	Code                                        int
	Tests                                       int
	Generated                                   int
	GeneratedFiles                              int
	CodeDeleted, TestsDeleted, GeneratedDeleted int
	Added, Deleted                              int
	NoLines                                     int
	Binary, Images, Moved                       int
	Start                                       string
	Rows                                        []SummaryRow
	Rest                                        []SummaryRow
	Languages                                   []SummaryLanguage
	Other                                       SummaryLanguage
	OtherNames                                  []string
	OtherEndings                                []string
}

func (s Summary) Lines() int { return s.Code + s.Tests + s.Generated }

func (s Summary) RestRow() SummaryRow {
	sum := SummaryRow{}
	parts := map[string]SummaryPart{}
	for _, r := range s.Rest {
		sum.Files += r.Files
		sum.Added += r.Added
		sum.Deleted += r.Deleted
		sum.Generated += r.Generated
		sum.Made.Generated += r.Made.Generated
		sum.Made.Lock += r.Made.Lock
		sum.Made.Vendored += r.Made.Vendored
		for _, p := range r.Parts {
			at := parts[p.Language]
			at.Language, at.Slot = p.Language, p.Slot
			at.Lines += p.Lines
			parts[p.Language] = at
		}
	}
	for _, l := range s.Languages {
		if p, ok := parts[l.Name]; ok {
			sum.Parts = append(sum.Parts, p)
		}
	}
	if p, ok := parts[""]; ok {
		sum.Parts = append(sum.Parts, p)
	}
	return sum
}

type SummaryRow struct {
	Path           string
	Own            bool
	Files          int
	Added, Deleted int
	Generated      int
	Made           SummaryMade
	Parts          []SummaryPart
}

type SummaryMade struct{ Generated, Lock, Vendored int }

func (r SummaryRow) Lines() int { return r.Added + r.Deleted }

func (r SummaryRow) Written() int { return r.Lines() - r.Generated }

func (r SummaryRow) Name(start string) string {
	name := strings.TrimPrefix(r.Path+"/", start)
	if r.Path == "" || name == "" {
		return "./"
	}
	if !r.Own {
		name = strings.TrimSuffix(name, "/")
	}
	return name
}

type SummaryPart struct {
	Language string
	Slot     int
	Lines    int
}

type SummaryLanguage struct {
	Name      string
	Slot      int
	Written   int
	Generated int
	Files     int
}

func (sc Score) IsGenerated() bool { return sc.Made != "" }

type sumFile struct {
	path      string
	added     int
	deleted   int
	generated bool
	made      Rule
	test      bool
	language  string
}

func (f sumFile) lines() int { return f.added + f.deleted }

type sumCount struct {
	files, added, deleted int
	generated             int
	made                  SummaryMade
	written               map[string]int
}

func (c *sumCount) add(f sumFile) {
	c.files++
	c.added += f.added
	c.deleted += f.deleted
	if f.generated {
		c.generated += f.lines()
		switch f.made {
		case RuleLock:
			c.made.Lock += f.lines()
		case RuleVendored:
			c.made.Vendored += f.lines()
		default:
			c.made.Generated += f.lines()
		}
		return
	}
	if c.written == nil {
		c.written = map[string]int{}
	}
	c.written[f.language] += f.lines()
}

func (c sumCount) lines() int { return c.added + c.deleted }

type sumDir struct {
	path  string
	dirs  map[string]*sumDir
	files []sumFile
	all   sumCount
	own   bool
}

func (d *sumDir) ownCount() sumCount {
	var c sumCount
	for _, f := range d.files {
		c.add(f)
	}
	return c
}

func (d *sumDir) compact() *sumDir {
	for len(d.dirs) == 1 && len(d.files) == 0 {
		for _, only := range d.dirs {
			d = only
		}
	}
	return d
}

func (d *sumDir) kids() []*sumDir {
	var out []*sumDir
	for _, k := range d.dirs {
		out = append(out, k.compact())
	}
	if len(d.dirs) > 0 && len(d.files) > 0 {
		out = append(out, &sumDir{path: d.path, files: d.files, all: d.ownCount(), own: true})
	}
	return out
}

func Summarize(files []gitdiff.File, scores map[string]Score, language func(path string) string, order []string) Summary {
	var s Summary
	root := &sumDir{dirs: map[string]*sumDir{}}
	type langCount struct{ written, generated, files int }
	langs := map[string]*langCount{}
	unknown := map[string]int{}
	for _, gf := range files {
		s.Files++
		if gf.Binary || gf.Added+gf.Deleted <= 0 {
			s.NoLines++
			switch {
			case gf.Binary:
				s.Binary++
				if isPicture(gf.Path) {
					s.Images++
				}
			case gf.Kind == gitdiff.Renamed:
				s.Moved++
			}
			continue
		}
		sc := scores[gf.Path]
		f := sumFile{path: gf.Path, added: gf.Added, deleted: gf.Deleted, generated: sc.IsGenerated(), made: sc.Made, test: sc.Kind == KindTest}
		if language != nil {
			f.language = language(gf.Path)
		}
		s.Added += f.added
		s.Deleted += f.deleted
		lc := langs[f.language]
		if lc == nil {
			lc = &langCount{}
			langs[f.language] = lc
		}
		lc.files++
		switch {
		case f.generated:
			s.Generated += f.lines()
			s.GeneratedDeleted += f.deleted
			s.GeneratedFiles++
			lc.generated += f.lines()
		case f.test:
			s.Tests += f.lines()
			s.TestsDeleted += f.deleted
			lc.written += f.lines()
		default:
			s.Code += f.lines()
			s.CodeDeleted += f.deleted
			lc.written += f.lines()
		}
		if f.language == "" && !f.generated {
			unknown[ending(f.path)] += f.lines()
		}
		at := root
		at.all.add(f)
		segs := strings.Split(f.path, "/")
		for i := 0; i < len(segs)-1; i++ {
			next := at.dirs[segs[i]]
			if next == nil {
				next = &sumDir{path: strings.Join(segs[:i+1], "/"), dirs: map[string]*sumDir{}}
				at.dirs[segs[i]] = next
			}
			next.all.add(f)
			at = next
		}
		at.files = append(at.files, f)
	}
	total := root.all.lines()
	if total == 0 {
		return s
	}

	var names []string
	for name, lc := range langs {
		if name != "" && lc.written > 0 {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(langs[b].written, langs[a].written), cmp.Compare(a, b))
	})
	named := names
	if len(named) > summaryColours {
		named = named[:summaryColours]
	}
	slot := languageSlots(named, order)
	for _, name := range named {
		lc := langs[name]
		s.Languages = append(s.Languages, SummaryLanguage{Name: name, Slot: slot[name], Written: lc.written, Generated: lc.generated, Files: lc.files})
	}
	s.Other.Slot = -1
	for name, lc := range langs {
		if _, ok := slot[name]; ok {
			continue
		}
		s.Other.Written += lc.written
		s.Other.Generated += lc.generated
		s.Other.Files += lc.files
	}
	s.OtherNames = append(s.OtherNames, names[len(named):]...)
	for end := range unknown {
		s.OtherEndings = append(s.OtherEndings, end)
	}
	slices.SortFunc(s.OtherEndings, func(a, b string) int {
		return cmp.Or(cmp.Compare(unknown[b], unknown[a]), cmp.Compare(a, b))
	})

	base := root.compact()
	start := base.path
	if len(base.dirs) == 0 {
		start = ""
		if i := strings.LastIndexByte(base.path, '/'); i >= 0 {
			start = base.path[:i]
		}
	}
	if start != "" {
		s.Start = start + "/"
	}

	rows := base.kids()
	if len(rows) == 0 {
		rows = []*sumDir{base}
	}
	for range 12 {
		var big *sumDir
		for _, r := range rows {
			if r.own || len(r.dirs) == 0 || r.all.lines()*3 <= total {
				continue
			}
			if own := r.ownCount(); own.lines()*2 >= r.all.lines() {
				continue
			}
			if big == nil || r.all.lines() > big.all.lines() || (r.all.lines() == big.all.lines() && r.path < big.path) {
				big = r
			}
		}
		if big == nil {
			break
		}
		rows = slices.DeleteFunc(rows, func(r *sumDir) bool { return r == big })
		rows = append(rows, big.kids()...)
	}

	bySize := slices.Clone(rows)
	slices.SortFunc(bySize, func(a, b *sumDir) int {
		return cmp.Or(cmp.Compare(b.all.lines(), a.all.lines()), cmp.Compare(a.path, b.path), cmp.Compare(btoi(a.own), btoi(b.own)))
	})
	keep := min(len(bySize), SummaryRows)
	for keep > 0 && bySize[keep-1].all.lines()*50 < total {
		keep--
	}
	if keep == 0 {
		keep = min(len(bySize), SummaryRows)
	}
	if len(bySize)-keep == 1 {
		keep++
	}
	toRow := func(d *sumDir) SummaryRow {
		row := SummaryRow{Path: d.path, Own: d.own, Files: d.all.files, Added: d.all.added, Deleted: d.all.deleted, Generated: d.all.generated, Made: d.all.made}
		other := 0
		for name, n := range d.all.written {
			if _, ok := slot[name]; !ok {
				other += n
			}
		}
		for _, l := range s.Languages {
			if n := d.all.written[l.Name]; n > 0 {
				row.Parts = append(row.Parts, SummaryPart{Language: l.Name, Slot: l.Slot, Lines: n})
			}
		}
		if other > 0 {
			row.Parts = append(row.Parts, SummaryPart{Slot: -1, Lines: other})
		}
		return row
	}
	for _, d := range bySize[:keep] {
		s.Rows = append(s.Rows, toRow(d))
	}
	for _, d := range bySize[keep:] {
		s.Rest = append(s.Rest, toRow(d))
	}
	sortByWritten(s.Rows)
	sortByWritten(s.Rest)
	return s
}

func sortByWritten(rows []SummaryRow) {
	slices.SortStableFunc(rows, func(a, b SummaryRow) int {
		return cmp.Or(cmp.Compare(b.Written(), a.Written()), cmp.Compare(b.Lines(), a.Lines()))
	})
}

func ending(p string) string {
	base := p[strings.LastIndexByte(p, '/')+1:]
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		return strings.ToLower(base[i:])
	}
	return base
}

func languageSlots(named, order []string) map[string]int {
	slot := map[string]int{}
	taken := make([]bool, summaryColours)
	for i, name := range order {
		if i >= summaryColours {
			break
		}
		if slices.Contains(named, name) {
			slot[name] = i
			taken[i] = true
		}
	}
	for _, name := range named {
		if _, ok := slot[name]; ok {
			continue
		}
		for i := range taken {
			if !taken[i] {
				slot[name] = i
				taken[i] = true
				break
			}
		}
	}
	return slot
}

var pictures = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".heic", ".bmp", ".ico", ".tif", ".tiff"}

func isPicture(p string) bool {
	i := strings.LastIndexByte(p, '.')
	return i >= 0 && slices.Contains(pictures, strings.ToLower(p[i:]))
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func LanguageOrder(paths []string, language func(path string) string) []string {
	count := map[string]int{}
	for _, p := range paths {
		if name := language(p); name != "" {
			count[name]++
		}
	}
	names := make([]string, 0, len(count))
	for name := range count {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b))
	})
	return names
}
