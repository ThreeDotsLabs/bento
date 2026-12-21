package app

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

func (a *App) LinkTarget(wt core.ID, path, link string) int {
	a.lang.mu.Lock()
	a.lang.last++
	id := a.lang.last
	if a.lang.results == nil {
		a.lang.results = map[int]*navResult{}
	}
	r := &navResult{}
	a.lang.results[id] = r
	a.lang.mu.Unlock()
	uri, line := linkPlace(link)
	loc := lsp.Location{URI: uri, Range: lsp.Range{Start: lsp.Position{Line: max(line-1, 0)}, End: lsp.Position{Line: max(line-1, 0)}}}
	s, _, c, _ := a.docOf(wt, path)
	class := strings.HasPrefix(uri, "jdt:") || strings.HasPrefix(uri, "jar:")
	if class && c == nil {
		a.lang.mu.Lock()
		r.done, r.err = true, "the language server is not running"
		a.lang.mu.Unlock()
		return id
	}
	a.background(func() {
		locs := []lsp.Location{loc}
		var err error
		if class && s.remEnv == "" {
			ctx, cancel := context.WithTimeout(context.Background(), navWithin)
			defer cancel()
			var cerr error
			locs, cerr = classFiles(ctx, a.Files, a.classFilesDir(), c, locs)
			if cerr != nil && len(locs) == 0 {
				err = cerr
			}
		}
		out := outsideOnRemEnv(s, lang.Definition, locs, a.locationsOf(s, locs))
		a.post(func() {
			a.lang.mu.Lock()
			r.locs, r.done = out, true
			if err != nil && s != nil {
				r.err = navFailed(err, lang.TitleOf(s.adapter))
			}
			a.lang.mu.Unlock()
		})
	})
	return id
}

func linkPlace(link string) (uri string, line int) {
	uri, frag, _ := strings.Cut(link, "#")
	if strings.HasPrefix(uri, "file:/") && !strings.HasPrefix(uri, "file://") {
		uri = "file://" + strings.TrimPrefix(uri, "file:")
	}
	frag = strings.TrimPrefix(frag, "L")
	end := 0
	for end < len(frag) && frag[end] >= '0' && frag[end] <= '9' {
		end++
	}
	line, _ = strconv.Atoi(frag[:end])
	return uri, line
}

func withoutPlaces(locs, drop []lsp.Location) []lsp.Location {
	var out []lsp.Location
	for _, l := range locs {
		same := false
		for _, d := range drop {
			if l.URI == d.URI && l.Range.Start.Line == d.Range.Start.Line {
				same = true
				break
			}
		}
		if !same {
			out = append(out, l)
		}
	}
	return out
}

func (d *langDoc) wordAt(line, col int) string {
	if line < 0 || line >= len(d.lines) {
		return ""
	}
	r := []rune(d.lines[line])
	name := func(c rune) bool { return c == '_' || c == '$' || unicode.IsLetter(c) || unicode.IsDigit(c) }
	if col < 0 || col > len(r) {
		return ""
	}
	from, to := col, col
	for from > 0 && name(r[from-1]) {
		from--
	}
	for to < len(r) && name(r[to]) {
		to++
	}
	return string(r[from:to])
}
