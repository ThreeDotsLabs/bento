package ui

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ReviewSource interface {
	RepoPatterns(root string) ([]review.Pattern, bool)
	PatternMatches(root, glob string) (review.Matches, bool)
	MatchedFiles(root, glob string) (review.MatchedFiles, bool)
	PathFacts(root, path string) (header string, symlink bool)
}

func (u *UI) SetReviewSource(s ReviewSource) { u.reviewSrc = s }

type spaceReviewForm struct {
	root   string
	loaded spaceconfig.Review
	own    []spaceconfig.ReviewPattern
	off    map[string]bool
	rules  map[string]spaceconfig.ReviewRule
	reload bool

	tabs       [6]widget.Clickable
	filter     widget.Editor
	source     string
	sourceMenu menu
	sourceBtn  widget.Clickable
	rows       map[string]*patternRowState
	more       widget.Clickable
	moreOpen   bool

	addGlob   widget.Editor
	addIs     review.Is
	addShared bool
	kindMenu  menu
	kindBtn   widget.Clickable
	add       widget.Clickable
	addErr    string

	test         widget.Editor
	factsPath    string
	factsHeader  string
	factsLink    bool
	verdictKey   string
	verdictText  string
	ruleRows     map[string]*ruleRowState
	overrideMenu menu
	overrideBtn  widget.Clickable
	openMenu     menu
	openBtn      widget.Clickable
	copyAttrs    widget.Clickable
	list         widget.List
}

type patternRowState struct {
	tick, remove, kindBtn widget.Clickable
	kindMenu              menu
}

type ruleRowState struct {
	effects [3]widget.Clickable
	remove  widget.Clickable
}

type patternRow struct {
	review.Pattern
	layer spaceconfig.Layer
	own   bool
}

func (f *spaceReviewForm) load(u *UI, root string) {
	f.root, f.reload = root, false
	loaded := spaceconfig.Review{}
	if u.spaceConfig != nil && root != "" {
		if cfg, err := u.spaceConfig.SpaceConfig(root); err == nil {
			loaded = cfg.Review
		}
	}
	f.loadFrom(loaded)
}

func (f *spaceReviewForm) loadFrom(loaded spaceconfig.Review) {
	f.loaded = loaded
	f.own = slices.Clone(f.loaded.Patterns)
	f.off = map[string]bool{}
	for _, d := range f.loaded.Disabled {
		f.off[d.Glob] = true
	}
	f.rules = map[string]spaceconfig.ReviewRule{}
	for k, r := range f.loaded.Rules {
		f.rules[k] = r
	}
	if f.rows == nil {
		f.rows, f.ruleRows = map[string]*patternRowState{}, map[string]*ruleRowState{}
	}
	f.filter.SingleLine = true
	f.addGlob.SingleLine, f.addGlob.Submit = true, true
	f.test.SingleLine = true
	if f.addIs == "" {
		f.addIs = review.IsGenerated
	}
	f.list.Axis = layout.Vertical
}

func (f *spaceReviewForm) settle() {
	f.loaded.Patterns = slices.Clone(f.own)
	f.loaded.Disabled = nil
	for _, g := range slices.Sorted(maps.Keys(f.off)) {
		if f.off[g] {
			f.loaded.Disabled = append(f.loaded.Disabled, spaceconfig.ReviewDisabled{Glob: g})
		}
	}
	f.loaded.Rules = maps.Clone(f.rules)
}

func (f *spaceReviewForm) restore(r spaceconfig.Review) {
	f.own = slices.Clone(r.Patterns)
	f.off = map[string]bool{}
	for _, d := range r.Disabled {
		f.off[d.Glob] = true
	}
	f.rules = map[string]spaceconfig.ReviewRule{}
	for k, v := range r.Rules {
		f.rules[k] = v
	}
}

func (f *spaceReviewForm) row(key string) *patternRowState {
	r, ok := f.rows[key]
	if !ok {
		r = &patternRowState{}
		f.rows[key] = r
	}
	return r
}

func (f *spaceReviewForm) ruleRow(rule string) *ruleRowState {
	r, ok := f.ruleRows[rule]
	if !ok {
		r = &ruleRowState{}
		f.ruleRows[rule] = r
	}
	return r
}

func sourceOf(l spaceconfig.Layer) review.Source {
	if l == spaceconfig.LayerLocal {
		return review.FromLocal
	}
	return review.FromProject
}

func (f *spaceReviewForm) ownPatterns() []review.Pattern {
	var out []review.Pattern
	for _, p := range f.own {
		out = append(out, review.Pattern{Glob: p.Glob, Is: review.Is(p.Is), From: sourceOf(p.Layer)})
	}
	return out
}

func (f *spaceReviewForm) patternRows(u *UI) []patternRow {
	var rows []patternRow
	for _, p := range f.own {
		rows = append(rows, patternRow{Pattern: review.Pattern{Glob: p.Glob, Is: review.Is(p.Is), From: sourceOf(p.Layer)}, layer: p.Layer, own: true})
	}
	if u.reviewSrc != nil {
		attrs, _ := u.reviewSrc.RepoPatterns(f.root)
		for _, p := range attrs {
			rows = append(rows, patternRow{Pattern: p})
		}
	}
	for _, p := range review.BuiltinPatterns() {
		rows = append(rows, patternRow{Pattern: p})
	}
	return rows
}

func (f *spaceReviewForm) commands(space core.ID) []core.Command {
	var out []core.Command
	edit := func(e core.EditSpaceReview) {
		e.SpaceID = space
		out = append(out, e)
	}
	find := func(list []spaceconfig.ReviewPattern, p spaceconfig.ReviewPattern) (spaceconfig.ReviewPattern, bool) {
		for _, q := range list {
			if q.Glob == p.Glob && q.Layer == p.Layer {
				return q, true
			}
		}
		return spaceconfig.ReviewPattern{}, false
	}
	for _, p := range f.loaded.Patterns {
		if _, ok := find(f.own, p); !ok {
			edit(core.EditSpaceReview{Op: core.ReviewRemovePattern, Glob: p.Glob, Project: p.Layer == spaceconfig.LayerShared})
		}
	}
	for _, p := range f.own {
		if was, ok := find(f.loaded.Patterns, p); !ok || was.Is != p.Is {
			glob := p.Glob
			if p.Is == string(review.IsAlways) {
				glob = "!" + glob
			}
			edit(core.EditSpaceReview{Op: core.ReviewAddPattern, Glob: glob, Is: p.Is, Project: p.Layer == spaceconfig.LayerShared})
		}
	}
	wasOff := map[string]bool{}
	for _, d := range f.loaded.Disabled {
		wasOff[d.Glob] = true
	}
	globs := make([]string, 0, len(f.off)+len(wasOff))
	for g := range f.off {
		globs = append(globs, g)
	}
	for g := range wasOff {
		if !f.off[g] {
			globs = append(globs, g)
		}
	}
	sort.Strings(globs)
	for _, g := range globs {
		switch {
		case f.off[g] && !wasOff[g]:
			edit(core.EditSpaceReview{Op: core.ReviewDisablePattern, Glob: g})
		case !f.off[g] && wasOff[g]:
			edit(core.EditSpaceReview{Op: core.ReviewEnablePattern, Glob: g})
		}
	}
	for _, rule := range review.Rules {
		name := string(rule)
		want, on := f.rules[name]
		have, had := f.loaded.Rules[name]
		switch {
		case on && (!had || want.Effect != have.Effect || want.Points != have.Points):
			edit(core.EditSpaceReview{Op: core.ReviewSetRule, Rule: name, Effect: want.Effect, Points: want.Points, Project: want.Layer == spaceconfig.LayerShared})
		case !on && had:
			edit(core.EditSpaceReview{Op: core.ReviewSetRule, Rule: name, Project: have.Layer == spaceconfig.LayerShared})
		}
	}
	return out
}

func (f *spaceReviewForm) addStaged() bool {
	g, err := review.ParseGlob(f.addGlob.Text())
	if err != nil {
		f.addErr = capitalise(err.Error())
		return false
	}
	is := string(f.addIs)
	if g.Always {
		is = string(review.IsAlways)
	}
	layer := spaceconfig.LayerLocal
	if f.addShared {
		layer = spaceconfig.LayerShared
	}
	p := spaceconfig.ReviewPattern{Glob: g.Text, Is: is, Layer: layer}
	if i := slices.IndexFunc(f.own, func(q spaceconfig.ReviewPattern) bool { return q.Glob == p.Glob && q.Layer == p.Layer }); i >= 0 {
		f.own[i] = p
	} else {
		f.own = append(f.own, p)
	}
	f.addGlob.SetText("")
	f.addErr = ""
	return true
}

func (f *spaceReviewForm) config(u *UI) review.Config {
	cfg := reviewConfig(u.state.Settings.Review)
	for name, r := range f.rules {
		cfg.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(r.Effect), Points: r.Points}
	}
	return cfg
}

func (f *spaceReviewForm) verdict(u *UI, p string) string {
	var attrs []review.Pattern
	if u.reviewSrc != nil {
		attrs, _ = u.reviewSrc.RepoPatterns(f.root)
		if p != f.factsPath {
			f.factsPath = p
			f.factsHeader, f.factsLink = u.reviewSrc.PathFacts(f.root, p)
		}
	}
	var disabled []string
	for g, off := range f.off {
		if off {
			disabled = append(disabled, g)
		}
	}
	sort.Strings(disabled)
	cfg := f.config(u)
	key := fmt.Sprint(p, f.factsHeader, f.factsLink, f.own, disabled, cfg.Rules, len(attrs))
	if key == f.verdictKey {
		return f.verdictText
	}
	all := append(append(f.ownPatterns(), attrs...), review.BuiltinPatterns()...)
	v := review.Explain(review.NewPatternSet(all, disabled), cfg, p, f.factsHeader, f.factsLink)
	text := ""
	switch {
	case v.Always != "":
		text = "Always review · " + v.Always
	case v.Rule == "":
		text = "No rule applies"
	default:
		effect := "folded"
		if v.Effect == review.EffectLower {
			effect = "lowered " + signed(v.Points)
		}
		text = v.Rule.Label() + " · " + v.Why + " · " + effect
	}
	f.verdictKey, f.verdictText = key, text
	return text
}

func (f *spaceReviewForm) gitattributesLines() string {
	var lines []string
	for _, p := range f.own {
		switch review.Is(p.Is) {
		case review.IsGenerated:
			lines = append(lines, p.Glob+" linguist-generated=true")
		case review.IsVendored:
			lines = append(lines, p.Glob+" linguist-vendored=true")
		}
	}
	return strings.Join(lines, "\n")
}

func (u *UI) changeFiles() []string {
	wt, ok := u.state.ActiveWorktree()
	if !ok || u.changes == nil {
		return nil
	}
	ch, _ := u.changes.Changes(wt.ID)
	paths := make([]string, len(ch.Files))
	for i, file := range ch.Files {
		paths[i] = file.Path
	}
	return paths
}

func (u *UI) spaceReviewBody(gtx layout.Context, d *dialogState) layout.Dimensions {
	f := &d.review
	f.sourceMenu.area.Activation = pointer.ButtonPrimary
	f.kindMenu.area.Activation = pointer.ButtonPrimary
	f.overrideMenu.area.Activation = pointer.ButtonPrimary
	f.openMenu.area.Activation = pointer.ButtonPrimary
	if f.reload {
		sp, _ := u.state.Space(d.target)
		f.load(u, sp.Path)
	}
	for _, ed := range []*widget.Editor{&f.filter, &f.test} {
		for {
			if _, ok := ed.Update(gtx); !ok {
				break
			}
		}
	}
	for {
		ev, ok := f.addGlob.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			f.addStaged()
		}
	}
	if f.add.Clicked(gtx) {
		f.addStaged()
	}
	if f.more.Clicked(gtx) {
		f.moreOpen = !f.moreOpen
	}
	f.sourceBtn.Clicked(gtx)
	f.kindBtn.Clicked(gtx)
	f.overrideBtn.Clicked(gtx)
	f.openBtn.Clicked(gtx)
	if f.copyAttrs.Clicked(gtx) {
		u.pendingCopy = f.gitattributesLines()
	}

	rows := f.patternRows(u)
	filter := strings.ToLower(strings.TrimSpace(f.filter.Text()))
	var shown []patternRow
	hiddenAttrs, hiddenBuiltin := 0, 0
	attrsShown := 0
	for _, r := range rows {
		if f.source != "" && string(r.From) != f.source {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(r.Glob), filter) {
			continue
		}
		folds := filter == "" && f.source == "" && !f.moreOpen && !r.own && !f.off[r.Glob]
		switch {
		case folds && r.From == review.FromGitattributes && attrsShown >= 3:
			hiddenAttrs++
			continue
		case folds && r.From == review.FromBuiltin:
			hiddenBuiltin++
			continue
		}
		if r.From == review.FromGitattributes {
			attrsShown++
		}
		shown = append(shown, r)
	}

	var items []layout.Widget
	items = append(items, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Files that need less review in this space").Layout),
			vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "A pattern only says what a file is. What happens to generated, vendored or fixture files is decided by the rules (below, or Settings › Review). Untick a pattern to switch it off here, also one from .gitattributes or a built-in one.")
				l.MaxLines = 3
				return l.Layout(gtx)
			}),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.plainInput(gtx, "space-review:filter", &f.filter, "Filter patterns", false)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label := "All sources"
						if f.source != "" {
							label = f.source
						}
						var menuItems []menuItem
						for _, s := range []string{"", string(review.FromGitattributes), string(review.FromBuiltin), string(review.FromProject), string(review.FromLocal)} {
							s := s
							name := s
							if s == "" {
								name = "All sources"
							}
							menuItems = append(menuItems, menuItem{id: "source-" + strings.TrimPrefix(strings.ReplaceAll(name, " ", "-"), "."), label: name, action: func() { f.source = s }})
						}
						return f.sourceMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
							return u.dropdown(gtx, &f.sourceBtn, "space-review:source", label, 150)
						}, menuItems)
					}),
				)
			}),
			vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.patternHeader(gtx)
			}),
		)
	})
	for _, r := range shown {
		r := r
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return u.patternTableRow(gtx, f, r)
		})
	}
	if hiddenAttrs+hiddenBuiltin > 0 {
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			var parts []string
			if hiddenAttrs > 0 {
				parts = append(parts, fmt.Sprintf("%d more from .gitattributes", hiddenAttrs))
			}
			if hiddenBuiltin > 0 {
				parts = append(parts, fmt.Sprintf("%d more built-in (lock files, *.pb.go, *.gen.go, vendor/, …)", hiddenBuiltin))
			}
			return f.more.Layout(gtx, labelledBox("space-review:more", func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6, Bottom: 6, Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIcon(gtx, u.icons.collapsed, theme.IconChevron)
						}),
						hspace(6),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(parts, " · ")).Layout),
					)
				})
			}))
		})
	}
	items = append(items, func(gtx layout.Context) layout.Dimensions { return u.addPatternRow(gtx, f) })
	items = append(items, func(gtx layout.Context) layout.Dimensions {
		p := strings.TrimSpace(f.test.Text())
		return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(90)
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Test a path").Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.plainInput(gtx, "space-review:test", &f.test, "acorn/backend/…/models.go", true)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if p == "" {
						return layout.Dimensions{}
					}
					text := f.verdict(u, p)
					return layout.Inset{Top: 6, Left: 90}.Layout(gtx, u.area("space-review:verdict", u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout))
				}),
			)
		})
	})
	items = append(items, func(gtx layout.Context) layout.Dimensions { return u.spaceRulesSection(gtx, f) })
	items = append(items, func(gtx layout.Context) layout.Dimensions { return u.spaceReviewFooter(gtx, f) })

	h := min(gtx.Constraints.Max.Y, gtx.Dp(560))
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return u.materialList(gtx, &f.list, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Right: 10}.Layout(gtx, items[i])
	})
}

const (
	colTick  = 28
	colIs    = 150
	colFrom  = 110
	colFiles = 64
	colX     = 24
)

func (u *UI) patternHeader(gtx layout.Context) layout.Dimensions {
	h := func(text string, w int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(w))
			return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout(gtx)
		})
	}
	return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(layout.Spacer{Width: colTick}.Layout),
			layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Pattern").Layout),
			h("It is", colIs), h("From", colFrom), h("Files", colFiles), layout.Rigid(layout.Spacer{Width: colX}.Layout),
		)
	})
}

func (u *UI) patternTableRow(gtx layout.Context, f *spaceReviewForm, r patternRow) layout.Dimensions {
	key := fmt.Sprintf("%s:%s:%s", r.From, r.File, r.Glob)
	st := f.row(key)
	st.kindMenu.area.Activation = pointer.ButtonPrimary
	st.kindBtn.Clicked(gtx)
	if st.tick.Clicked(gtx) {
		if f.off[r.Glob] {
			delete(f.off, r.Glob)
		} else {
			f.off[r.Glob] = true
		}
	}
	if st.remove.Clicked(gtx) && r.own {
		f.own = slices.DeleteFunc(f.own, func(p spaceconfig.ReviewPattern) bool { return p.Glob == r.Glob && p.Layer == r.layer })
	}
	off := f.off[r.Glob]
	textColour := theme.Text
	if off {
		textColour = theme.TextFaint
	}
	if r.Is == review.IsAlways && !off {
		textColour = theme.StatusColor(core.Done)
	}
	glob := r.Glob
	if r.Is == review.IsAlways {
		glob = "!" + glob
	}
	fixedAt := func(dir layout.Direction, w int, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(w))
			return dir.Layout(gtx, content)
		})
	}
	fixed := func(w int, content layout.Widget) layout.FlexChild { return fixedAt(layout.W, w, content) }
	return u.area("space-pattern:"+string(r.From)+":"+r.Glob, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				fixed(colTick, func(gtx layout.Context) layout.Dimensions {
					ic, c := u.icons.checked, theme.Accent
					if off {
						ic, c = u.icons.unchecked, theme.TextFaint
					}
					return st.tick.Layout(gtx, labelledBox("space-pattern-tick:"+r.Glob, func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, ic, 16, c)
					}))
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontMono, theme.TextSizeSmall, textColour, glob)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				fixed(colIs, func(gtx layout.Context) layout.Dimensions {
					if !r.own {
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Is.Label()).Layout(gtx)
					}
					var items []menuItem
					for _, k := range review.Kinds {
						k := k
						items = append(items, menuItem{id: "kind-" + string(k), label: k.Label(), action: func() {
							for i, p := range f.own {
								if p.Glob == r.Glob && p.Layer == r.layer {
									f.own[i].Is = string(k)
								}
							}
						}})
					}
					return st.kindMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.dropdown(gtx, &st.kindBtn, "space-pattern-kind:"+r.Glob, r.Is.Label(), colIs-10)
					}, items)
				}),
				fixed(colFrom, func(gtx layout.Context) layout.Dimensions {
					return u.sourceBadge(gtx, r.From)
				}),
				fixedAt(layout.E, colFiles, func(gtx layout.Context) layout.Dimensions {
					text := "…"
					if u.reviewSrc != nil {
						if m, ok := u.reviewSrc.PatternMatches(f.root, r.Glob); ok {
							text = fmt.Sprintf("%d", m.Count)
						}
					}
					return u.area("space-pattern-count:"+r.Glob+":"+text, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text).Layout)(gtx)
				}),
				fixed(colX, func(gtx layout.Context) layout.Dimensions {
					if !r.own {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return st.remove.Layout(gtx, labelledBox("space-pattern-remove:"+r.Glob, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.close, theme.IconChevron, theme.TextDim)
						}))
					})
				}),
			)
		})
	})(gtx)
}

func (u *UI) sourceBadge(gtx layout.Context, from review.Source) layout.Dimensions {
	c := theme.TextDim
	switch from {
	case review.FromProject:
		c = theme.Accent
	case review.FromLocal:
		c = theme.StatusColor(core.Working)
	}
	return u.outlineTag(gtx, "badge:"+string(from), string(from), c)
}

func (u *UI) addPatternRow(gtx layout.Context, f *spaceReviewForm) layout.Dimensions {
	text := strings.TrimSpace(f.addGlob.Text())
	g, err := review.ParseGlob(text)
	kinds := make([]menuItem, 0, len(review.Kinds))
	for _, k := range review.Kinds {
		k := k
		kinds = append(kinds, menuItem{id: "kind-" + string(k), label: k.Label(), action: func() { f.addIs = k }})
	}
	return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Accent, gtx.Dp(6))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					children := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return u.plainInput(gtx, "space-review:add-glob", &f.addGlob, "**/index-raw.md", true)
								}),
								hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return f.kindMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
										return u.dropdown(gtx, &f.kindBtn, "space-review:add-kind", f.addIs.Label(), 130)
									}, kinds)
								}),
								hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if text == "" || err != nil {
										why := "Type a pattern first, such as **/index-raw.md"
										if err != nil {
											why = "The pattern doesn't read: " + err.Error()
										}
										return u.disabledButton(gtx, "btn:space-review-add", "Add Pattern", why)
									}
									return u.button(gtx, &f.add, "btn:space-review-add", "Add Pattern", true)
								}),
							)
						}),
					}
					switch {
					case text == "":
						children = append(children, vspace(6), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "** any directories · * within a name · ! always review").Layout))
					case err != nil:
						children = append(children, vspace(6), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, capitalise(err.Error())).Layout))
					default:
						children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.liveMatches(gtx, f, g)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	})
}

func (u *UI) liveMatches(gtx layout.Context, f *spaceReviewForm, g review.Glob) layout.Dimensions {
	if u.reviewSrc == nil {
		return layout.Dimensions{}
	}
	m, ok := u.reviewSrc.PatternMatches(f.root, g.Text)
	if !ok {
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Counting…").Layout(gtx)
	}
	here := review.CountMatches(g, u.changeFiles(), 0).Count
	summary := "Matches " + plural(m.Count, "tracked file", "tracked files")
	if here > 0 {
		summary += fmt.Sprintf(" · %d in the change that is open", here)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, summary).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "** any directories · * within a name · ! always review").Layout),
			)
		}),
	}
	for _, p := range m.First[:min(2, len(m.First))] {
		children = append(children, layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, p).Layout))
	}
	if rest := m.Count - min(2, len(m.First)); rest > 0 {
		children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d more…", rest)).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) spaceRulesSection(gtx layout.Context, f *spaceReviewForm) layout.Dimensions {
	personal := reviewConfig(u.state.Settings.Review)
	var overrides []menuItem
	for _, rule := range review.Rules {
		rule := rule
		if _, ok := f.rules[string(rule)]; ok {
			continue
		}
		overrides = append(overrides, menuItem{id: "override-" + string(rule), label: rule.Label(), action: func() {
			set := personal.Rule(rule)
			layer := spaceconfig.LayerLocal
			if f.addShared {
				layer = spaceconfig.LayerShared
			}
			f.rules[string(rule)] = spaceconfig.ReviewRule{Effect: string(set.Effect), Points: set.Points, Layer: layer}
		}})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Rules in this space").Layout),
		vspace(4),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "As in Settings › Review unless overridden here.").Layout),
		vspace(8),
	}
	for _, rule := range review.Rules {
		rule := rule
		name := string(rule)
		set, ok := f.rules[name]
		if !ok {
			continue
		}
		st := f.ruleRow(name)
		for i, e := range review.Effects {
			if st.effects[i].Clicked(gtx) {
				set.Effect = string(e)
				set.Points = 0
				if e == review.EffectLower {
					set.Points = review.LowerPoints(rule)
					if p := personal.Rule(rule); p.Effect == review.EffectLower {
						set.Points = p.Points
					}
				}
				f.rules[name] = set
			}
		}
		if st.remove.Clicked(gtx) {
			delete(f.rules, name)
			continue
		}
		on := slices.Index(review.Effects, review.Effect(set.Effect))
		p := personal.Rule(rule)
		settingsText := "Settings: " + capitalise(string(p.Effect))
		if p.Effect == review.EffectLower {
			settingsText += " " + signed(p.Points)
		}
		children = append(children, layout.Rigid(u.area("space-rule:"+name, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.ruleIcon(rule), theme.IconInline, theme.TextDim)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(180)
						return u.label(theme.FontUIBold, theme.TextSize, theme.Text, rule.Label()).Layout(gtx)
					}),
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, settingsText).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.sourceBadge(gtx, sourceOf(set.Layer))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.segmented(gtx, "space-rule:"+name, []*widget.Clickable{&st.effects[0], &st.effects[1], &st.effects[2]}, []string{"Fold", "Lower", "Off"}, []string{"fold", "lower", "off"}, on)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return st.remove.Layout(gtx, labelledBox("space-rule-remove:"+name, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.close, theme.IconChevron, theme.TextDim)
						}))
					}),
				)
			})
		})))
	}
	if len(overrides) > 0 {
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return f.overrideMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &f.overrideBtn, "space-review:override", "+ Override a rule for this space")
			}, overrides)
		}))
	}
	return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) spaceReviewFooter(gtx layout.Context, f *spaceReviewForm) layout.Dimensions {
	shared := spacefile.Project.Rel()
	local := spacefile.Mine.Rel()
	files := []menuItem{
		{id: "open-project", label: shared + " (project)", action: func() { u.openInBento(filepath.Join(f.root, shared), 0) }},
		{id: "open-local", label: local + " (only me)", action: func() { u.openInBento(filepath.Join(f.root, local), 0) }},
	}
	return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, shared+" · "+local).Layout),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.openMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &f.openBtn, "space-review:open", "Open in Editor")
				}, files)
			}),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &f.copyAttrs, "space-review:copy-attributes", "Copy as .gitattributes lines")
			}),
		)
	})
}

func (u *UI) dropdown(gtx layout.Context, c *widget.Clickable, id, value string, width int) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(width)), gtx.Dp(unit.Dp(width))
	return c.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return u.inputBox(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, value)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "⌄").Layout),
			)
		})
	}))
}

func (u *UI) plainInput(gtx layout.Context, id string, ed *widget.Editor, hint string, mono bool) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.editor(ed, hint)
		es.Font = theme.FontUI
		if mono {
			es.Font = theme.FontMono
		}
		es.TextSize = theme.TextSizeSmall
		es.Color = theme.Text
		es.HintColor = theme.TextFaint
		es.SelectionColor = theme.TextSelection
		return u.area(id, es.Layout)(gtx)
	})
}
