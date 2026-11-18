package ui

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
)

type markChoice struct {
	id, label         string
	globs             []string
	op                core.ReviewEditOp
	always            bool
	ownLayer, project bool
	custom            bool
	sub               string
}

func nameEnding(base string) (end string, compound bool) {
	ext := path.Ext(base)
	if ext == "" || ext == base {
		return "", false
	}
	stem := strings.TrimSuffix(base, ext)
	if mid := path.Ext(stem); mid != "" && mid != stem && isWord(mid[1:]) {
		return mid + ext, true
	}
	if i := strings.LastIndex(stem, "_"); i > 0 && isWord(stem[i+1:]) {
		return stem[i:] + ext, false
	}
	return ext, false
}

func isWord(s string) bool {
	if len(s) == 0 || len(s) > 8 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

func fileGlob(p string) string {
	if !strings.Contains(p, "/") {
		return "/" + p
	}
	return p
}

const customChoiceID = "custom"

func customChoice(label string, always bool) markChoice {
	return markChoice{id: customChoiceID, label: label, op: core.ReviewAddPattern, always: always, custom: true}
}

func generatedChoices(p string) ([]markChoice, int) {
	add := func(id, label string, globs ...string) markChoice {
		return markChoice{id: id, label: label, globs: globs, op: core.ReviewAddPattern}
	}
	dir, base := path.Dir(p), path.Base(p)
	end, compound := nameEnding(base)
	out := []markChoice{add("file", "Only this file", fileGlob(p))}
	pick := 0
	if end != "" {
		if dir != "." {
			if compound {
				pick = len(out)
			}
			out = append(out, add("end-dir", "This ending, in this directory", dir+"/*"+end))
		}
		out = append(out, add("end", "This ending, everywhere", "**/*"+end))
	}
	if dir != "." {
		out = append(out,
			add("dir", "This directory", dir+"/**"),
			add("dirs", fmt.Sprintf("Every directory named “%s”", path.Base(dir)), "**/"+path.Base(dir)+"/**"),
		)
	}
	out = append(out, add("name", "This file name, everywhere", "**/"+base), customChoice("Custom pattern", false))
	return out, pick
}

func directoryChoices(dir string, under []string) []markChoice {
	dir = strings.TrimSuffix(dir, "/")
	add := func(id, label, glob string) markChoice {
		return markChoice{id: id, label: label, globs: []string{glob}, op: core.ReviewAddPattern}
	}
	out := []markChoice{
		add("dir", "This directory", dir+"/**"),
		add("dirs", fmt.Sprintf("Every directory named “%s”", path.Base(dir)), "**/"+path.Base(dir)+"/**"),
	}
	if end := commonestEnding(under); end != "" {
		out = append(out, add("end-dir", fmt.Sprintf("Files ending “%s” in it", end), dir+"/**/*"+end))
	}
	return append(out, customChoice("Custom pattern", false))
}

func commonestEnding(paths []string) string {
	counts := map[string]int{}
	for _, p := range paths {
		if end, _ := nameEnding(path.Base(p)); end != "" {
			counts[end]++
		}
	}
	best := ""
	for end, n := range counts {
		if n > counts[best] || n == counts[best] && end < best {
			best = end
		}
	}
	return best
}

func selectionChoices(paths []string) []markChoice {
	paths = slices.Clone(paths)
	sort.Strings(paths)
	globs := make([]string, len(paths))
	for i, p := range paths {
		globs[i] = fileGlob(p)
	}
	add := func(id, label string, globs ...string) markChoice {
		return markChoice{id: id, label: label, globs: globs, op: core.ReviewAddPattern}
	}
	out := []markChoice{add("files", fmt.Sprintf("Only these %d files", len(paths)), globs...)}
	dir, sameDir := path.Dir(paths[0]), true
	end, _ := nameEnding(path.Base(paths[0]))
	for _, p := range paths[1:] {
		if path.Dir(p) != dir {
			sameDir = false
		}
		if e, _ := nameEnding(path.Base(p)); e != end {
			end = ""
		}
	}
	if !sameDir {
		dir = commonDir(paths)
	}
	if end != "" && dir != "." {
		glob := dir + "/**/*" + end
		if sameDir {
			glob = dir + "/*" + end
		}
		out = append(out, add("end-dir", "Their ending, in their directory", glob))
	}
	if end != "" {
		out = append(out, add("end", "Their ending, everywhere", "**/*"+end))
	}
	if dir != "." {
		out = append(out, add("dir", "Their directory", dir+"/**"))
	}
	return append(out, customChoice("Custom pattern", false))
}

func commonDir(paths []string) string {
	common := strings.Split(path.Dir(paths[0]), "/")
	for _, p := range paths[1:] {
		parts := strings.Split(path.Dir(p), "/")
		n := 0
		for n < len(common) && n < len(parts) && common[n] == parts[n] {
			n++
		}
		common = common[:n]
	}
	if len(common) == 0 {
		return "."
	}
	return strings.Join(common, "/")
}

func notGeneratedChoices(p string, pat review.Pattern, byPattern bool) []markChoice {
	out := []markChoice{{id: "file", label: "Only this file", globs: []string{fileGlob(p)}, op: core.ReviewAddPattern, always: true}}
	if dir := path.Dir(p); dir != "." {
		out = append(out, markChoice{id: "dir", label: "This directory", globs: []string{dir + "/**"}, op: core.ReviewAddPattern, always: true})
	}
	if byPattern {
		switch pat.From {
		case review.FromLocal, review.FromProject:
			out = append(out, markChoice{id: "remove", label: "Remove the pattern", globs: []string{pat.Glob}, op: core.ReviewRemovePattern,
				ownLayer: true, project: pat.From == review.FromProject, sub: pat.Glob + " · " + string(pat.From)})
		default:
			out = append(out, markChoice{id: "stop", label: fmt.Sprintf("Stop using %s in this space", pat.Glob), globs: []string{pat.Glob},
				op: core.ReviewDisablePattern, sub: "the " + string(pat.From) + " pattern is switched off"})
		}
	}
	return append(out, customChoice("Custom exception", true))
}

func (c markChoice) edits(is review.Is, shared bool) []core.EditSpaceReview {
	if c.ownLayer {
		shared = c.project
	}
	out := make([]core.EditSpaceReview, 0, len(c.globs))
	for _, g := range c.globs {
		e := core.EditSpaceReview{Op: c.op, Glob: g, Project: shared}
		if c.op == core.ReviewAddPattern {
			e.Is = string(is)
			if c.always {
				e.Glob, e.Is = "!"+g, string(review.IsAlways)
			}
		}
		out = append(out, e)
	}
	return out
}

type reviewTable struct {
	own      []spaceconfig.ReviewPattern
	rest     []review.Pattern
	disabled []string
}

func (t reviewTable) set() review.PatternSet {
	all := make([]review.Pattern, 0, len(t.own)+len(t.rest))
	for _, p := range t.own {
		all = append(all, review.Pattern{Glob: p.Glob, Is: review.Is(p.Is), From: settingsview.SourceOf(p.Layer)})
	}
	return review.NewPatternSet(append(all, t.rest...), t.disabled)
}

func layerOf(project bool) spaceconfig.Layer {
	if project {
		return spaceconfig.LayerShared
	}
	return spaceconfig.LayerLocal
}

func (t reviewTable) with(edits []core.EditSpaceReview) reviewTable {
	out := reviewTable{own: slices.Clone(t.own), rest: t.rest, disabled: slices.Clone(t.disabled)}
	for _, e := range edits {
		glob, layer := strings.TrimPrefix(e.Glob, "!"), layerOf(e.Project)
		same := func(p spaceconfig.ReviewPattern) bool { return p.Glob == glob && p.Layer == layer }
		switch e.Op {
		case core.ReviewAddPattern:
			p := spaceconfig.ReviewPattern{Glob: glob, Is: e.Is, Layer: layer}
			if i := slices.IndexFunc(out.own, same); i >= 0 {
				out.own[i] = p
			} else {
				out.own = append(out.own, p)
			}
		case core.ReviewRemovePattern:
			out.own = slices.DeleteFunc(out.own, same)
		case core.ReviewDisablePattern:
			out.disabled = append(out.disabled, glob)
		case core.ReviewEnablePattern:
			out.disabled = slices.DeleteFunc(out.disabled, func(g string) bool { return g == glob })
		}
	}
	return out
}

func (t reviewTable) undo(edits []core.EditSpaceReview) []core.EditSpaceReview {
	var out []core.EditSpaceReview
	for _, e := range edits {
		glob, layer := strings.TrimPrefix(e.Glob, "!"), layerOf(e.Project)
		was := slices.IndexFunc(t.own, func(p spaceconfig.ReviewPattern) bool { return p.Glob == glob && p.Layer == layer })
		back := func() core.EditSpaceReview {
			p := t.own[was]
			g := p.Glob
			if p.Is == string(review.IsAlways) {
				g = "!" + g
			}
			return core.EditSpaceReview{Op: core.ReviewAddPattern, Glob: g, Is: p.Is, Project: e.Project}
		}
		switch e.Op {
		case core.ReviewAddPattern:
			if was >= 0 {
				out = append(out, back())
			} else {
				out = append(out, core.EditSpaceReview{Op: core.ReviewRemovePattern, Glob: glob, Project: e.Project})
			}
		case core.ReviewRemovePattern:
			if was >= 0 {
				out = append(out, back())
			}
		case core.ReviewDisablePattern:
			out = append(out, core.EditSpaceReview{Op: core.ReviewEnablePattern, Glob: glob})
		}
	}
	return out
}

type previewRow struct {
	path    string
	here    bool
	file    gitdiff.File
	changes bool
	keep    string
}

type markPreview struct {
	rows                              []previewRow
	changing, hereChanging, unchanged int
	matched, hereMatched, dirs        int
}

func (p markPreview) hereRows() int {
	n := 0
	for _, r := range p.rows {
		if r.here {
			n++
		}
	}
	return n
}

type previewInput struct {
	before, after review.PatternSet
	cfg           review.Config
	target        review.Rule
	on            bool
	globs         []review.Glob
	tracked       []string
	change        []gitdiff.File
	headers       map[string]string
}

func buildPreview(in previewInput) markPreview {
	var out markPreview
	seen := map[string]bool{}
	dirs := map[string]bool{}
	row := func(p string, here bool, f gitdiff.File) {
		if seen[p] {
			return
		}
		seen[p] = true
		out.matched++
		dirs[path.Dir(p)] = true
		if here {
			out.hereMatched++
		}
		was := review.Explain(in.before, in.cfg, p, in.headers[p], false)
		is := review.Explain(in.after, in.cfg, p, in.headers[p], false)
		wasIt, isIt := was.Rule == in.target, is.Rule == in.target
		r := previewRow{path: p, here: here, file: f}
		switch {
		case in.on:
			r.changes = !wasIt && isIt
			switch {
			case r.changes:
			case wasIt:
				r.keep = "already " + ruleWord(in.target, 1) + " · " + shortWhy(was.Why)
			case is.Always != "":
				r.keep = "kept by " + shortWhy(is.Always)
			case is.Rule != "":
				r.keep = ruleWord(is.Rule, 1) + " · " + shortWhy(is.Why)
			default:
				r.keep = "the rule is off"
			}
		case !wasIt:
			return
		default:
			r.changes = !isIt
			if !r.changes {
				r.keep = "stays " + ruleWord(in.target, 1) + " · " + shortWhy(is.Why)
			}
		}
		if r.changes {
			out.changing++
			if here {
				out.hereChanging++
			}
		} else {
			out.unchanged++
		}
		out.rows = append(out.rows, r)
	}
	matches := func(p string) bool {
		return slices.ContainsFunc(in.globs, func(g review.Glob) bool { return g.Match(p) })
	}
	change := slices.Clone(in.change)
	sort.Slice(change, func(i, j int) bool { return change[i].Path < change[j].Path })
	for _, f := range change {
		if matches(f.Path) {
			row(f.Path, true, f)
		}
	}
	for _, p := range in.tracked {
		row(p, false, gitdiff.File{})
	}
	out.dirs = len(dirs)
	return out
}

func ruleWord(r review.Rule, n int) string {
	switch r {
	case review.RuleLock:
		if n == 1 {
			return "a lock file"
		}
		return "lock files"
	case review.RuleFixture:
		if n == 1 {
			return "a fixture"
		}
		return "fixtures"
	case review.RuleVendored:
		return "vendored"
	case review.RuleSymlink:
		if n == 1 {
			return "a symbolic link"
		}
		return "symbolic links"
	}
	return "generated"
}

func shortWhy(why string) string {
	if rest, ok := strings.CutPrefix(why, "pattern "); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(why, "header "); ok {
		if g := review.Generator(rest); g != "" {
			return "header " + g
		}
		return "its header"
	}
	return why
}

const wideAbove = 20

func (p markPreview) wide(changeFiles int) bool {
	return p.matched > wideAbove || p.hereMatched >= 3 && p.hereMatched*3 > changeFiles
}
