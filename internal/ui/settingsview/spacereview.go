package settingsview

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
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ReviewSource interface {
	RepoPatterns(root string) ([]review.Pattern, bool)
	PatternMatches(root, glob string) (review.Matches, bool)
	MatchedFiles(root, glob string) (review.MatchedFiles, bool)
	PathFacts(root, path string) (header string, symlink bool)
}

func (u *SettingsView) SetReviewSource(s ReviewSource) { u.ReviewSrc = s }

type SpaceReviewForm struct {
	root   string
	loaded spaceconfig.Review
	own    []spaceconfig.ReviewPattern
	off    map[string]bool
	rules  map[string]spaceconfig.ReviewRule
	reload bool

	tabs       [6]widget.Clickable
	Filter     widget.Editor
	source     string
	sourceMenu menus.Menu
	sourceBtn  widget.Clickable
	rows       map[string]*patternRowState
	more       widget.Clickable
	moreOpen   bool

	AddGlob   widget.Editor
	addIs     review.Is
	addShared bool
	kindMenu  menus.Menu
	kindBtn   widget.Clickable
	add       widget.Clickable
	addErr    string

	Test         widget.Editor
	factsPath    string
	factsHeader  string
	factsLink    bool
	verdictKey   string
	verdictText  string
	ruleRows     map[string]*ruleRowState
	overrideMenu menus.Menu
	overrideBtn  widget.Clickable
	openMenu     menus.Menu
	openBtn      widget.Clickable
	copyAttrs    widget.Clickable
	list         widget.List
}

type patternRowState struct {
	tick, remove, kindBtn widget.Clickable
	kindMenu              menus.Menu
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

func (f *SpaceReviewForm) load(u *SettingsView, root string) {
	f.root, f.reload = root, false
	loaded := spaceconfig.Review{}
	if u.SpaceConfig() != nil && root != "" {
		if cfg, err := u.SpaceConfig().SpaceConfig(root); err == nil {
			loaded = cfg.Review
		}
	}
	f.LoadFrom(loaded)
}

func (f *SpaceReviewForm) LoadFrom(loaded spaceconfig.Review) {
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
	f.Filter.SingleLine = true
	f.AddGlob.SingleLine, f.AddGlob.Submit = true, true
	f.Test.SingleLine = true
	if f.addIs == "" {
		f.addIs = review.IsGenerated
	}
	f.list.Axis = layout.Vertical
}

func (f *SpaceReviewForm) settle() {
	f.loaded.Patterns = slices.Clone(f.own)
	f.loaded.Disabled = nil
	for _, g := range slices.Sorted(maps.Keys(f.off)) {
		if f.off[g] {
			f.loaded.Disabled = append(f.loaded.Disabled, spaceconfig.ReviewDisabled{Glob: g})
		}
	}
	f.loaded.Rules = maps.Clone(f.rules)
}

func (f *SpaceReviewForm) restore(r spaceconfig.Review) {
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

func (f *SpaceReviewForm) row(key string) *patternRowState {
	r, ok := f.rows[key]
	if !ok {
		r = &patternRowState{}
		f.rows[key] = r
	}
	return r
}

func (f *SpaceReviewForm) ruleRow(rule string) *ruleRowState {
	r, ok := f.ruleRows[rule]
	if !ok {
		r = &ruleRowState{}
		f.ruleRows[rule] = r
	}
	return r
}

func SourceOf(l spaceconfig.Layer) review.Source {
	if l == spaceconfig.LayerLocal {
		return review.FromLocal
	}
	return review.FromProject
}

func (f *SpaceReviewForm) ownPatterns() []review.Pattern {
	var out []review.Pattern
	for _, p := range f.own {
		out = append(out, review.Pattern{Glob: p.Glob, Is: review.Is(p.Is), From: SourceOf(p.Layer)})
	}
	return out
}

func (f *SpaceReviewForm) patternRows(u *SettingsView) []patternRow {
	var rows []patternRow
	for _, p := range f.own {
		rows = append(rows, patternRow{Pattern: review.Pattern{Glob: p.Glob, Is: review.Is(p.Is), From: SourceOf(p.Layer)}, layer: p.Layer, own: true})
	}
	if u.ReviewSrc != nil {
		attrs, _ := u.ReviewSrc.RepoPatterns(f.root)
		for _, p := range attrs {
			rows = append(rows, patternRow{Pattern: p})
		}
	}
	for _, p := range review.BuiltinPatterns() {
		rows = append(rows, patternRow{Pattern: p})
	}
	return rows
}

func (f *SpaceReviewForm) commands(space core.ID) []core.Command {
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

func (f *SpaceReviewForm) addStaged() bool {
	g, err := review.ParseGlob(f.AddGlob.Text())
	if err != nil {
		f.addErr = uiview.Capitalise(err.Error())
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
	f.AddGlob.SetText("")
	f.addErr = ""
	return true
}

func (f *SpaceReviewForm) config(u *SettingsView) review.Config {
	cfg := ReviewConfig(u.State().Settings.Review)
	for name, r := range f.rules {
		cfg.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(r.Effect), Points: r.Points}
	}
	return cfg
}

func (f *SpaceReviewForm) verdict(u *SettingsView, p string) string {
	var attrs []review.Pattern
	if u.ReviewSrc != nil {
		attrs, _ = u.ReviewSrc.RepoPatterns(f.root)
		if p != f.factsPath {
			f.factsPath = p
			f.factsHeader, f.factsLink = u.ReviewSrc.PathFacts(f.root, p)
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
			effect = "lowered " + uiview.Signed(v.Points)
		}
		text = v.Rule.Label() + " · " + v.Why + " · " + effect
	}
	f.verdictKey, f.verdictText = key, text
	return text
}

func (f *SpaceReviewForm) gitattributesLines() string {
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

func (u *SettingsView) ChangeFiles() []string {
	wt, ok := u.State().ActiveWorktree()
	if !ok || u.Changes() == nil {
		return nil
	}
	ch, _ := u.Changes().Changes(wt.ID)
	paths := make([]string, len(ch.Files))
	for i, file := range ch.Files {
		paths[i] = file.Path
	}
	return paths
}

func (u *SettingsView) spaceReviewBody(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	f := d.Review()
	f.sourceMenu.Area.Activation = pointer.ButtonPrimary
	f.kindMenu.Area.Activation = pointer.ButtonPrimary
	f.overrideMenu.Area.Activation = pointer.ButtonPrimary
	f.openMenu.Area.Activation = pointer.ButtonPrimary
	if f.reload {
		sp, _ := u.State().Space(d.Target())
		f.load(u, sp.Path)
	}
	for _, ed := range []*widget.Editor{&f.Filter, &f.Test} {
		for {
			if _, ok := ed.Update(gtx); !ok {
				break
			}
		}
	}
	for {
		ev, ok := f.AddGlob.Update(gtx)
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
		u.SetPendingCopy(f.gitattributesLines())
	}

	rows := f.patternRows(u)
	filter := strings.ToLower(strings.TrimSpace(f.Filter.Text()))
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
	var wells []int
	add := func(well int, w layout.Widget) { items, wells = append(items, w), append(wells, well) }
	padded := func(top, bottom unit.Dp, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: top, Bottom: bottom, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, w)
		}
	}
	add(0, u.lookHeading("space-section:review-patterns", "Files that need less review", nil))
	bare := len(shown) == 0 && filter == "" && f.source == ""
	filterLine := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.PlainInput(gtx, "space-review:filter", &f.Filter, "Filter patterns", false)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := "All sources"
					if f.source != "" {
						label = f.source
					}
					var menuItems []menus.MenuItem
					for _, s := range []string{"", string(review.FromGitattributes), string(review.FromBuiltin), string(review.FromProject), string(review.FromLocal)} {
						s := s
						name := s
						if s == "" {
							name = "All sources"
						}
						menuItems = append(menuItems, menus.MenuItem{Id: "source-" + strings.TrimPrefix(strings.ReplaceAll(name, " ", "-"), "."), Label: name, Radio: true, Ticked: f.source == s, Action: func() { f.source = s }})
					}
					return f.sourceMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Dropdown(gtx, &f.sourceBtn, "space-review:source", label, 150)
					}, menuItems)
				}),
			)
		})
	}
	if !bare {
		add(0, filterLine)
		add(1, padded(8, 2, u.patternHeader))
	}
	for _, r := range shown {
		r := r
		add(1, padded(3, 3, func(gtx layout.Context) layout.Dimensions {
			return u.patternTableRow(gtx, f, r)
		}))
	}
	if hiddenAttrs+hiddenBuiltin > 0 {
		pad, more := unit.Dp(4), "more "
		if bare {
			pad, more = lookRowPadY, ""
		}
		add(1, padded(pad, pad, func(gtx layout.Context) layout.Dimensions {
			var parts []string
			if hiddenAttrs > 0 {
				parts = append(parts, fmt.Sprintf("%d %sfrom .gitattributes", hiddenAttrs, more))
			}
			if hiddenBuiltin > 0 {
				parts = append(parts, fmt.Sprintf("%d %sbuilt-in (lock files, *.pb.go, *.gen.go, vendor/, …)", hiddenBuiltin, more))
			}
			return u.RingedLine(gtx, &f.more, func(gtx layout.Context) layout.Dimensions {
				return f.more.Layout(gtx, kit.LabelledBox("space-review:more", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return uiview.SmallIcon(gtx, u.Icons().Collapsed, theme.IconChevron)
						}),
						kit.Hspace(6),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(parts, ", ")).Layout),
					)
				}))
			})
		}))
	}
	add(1, padded(lookRowPadY, lookRowPadY, func(gtx layout.Context) layout.Dimensions { return u.addPatternRow(gtx, f) }))
	add(0, layout.Spacer{Height: 12}.Layout)
	add(2, func(gtx layout.Context) layout.Dimensions {
		p := strings.TrimSpace(f.Test.Text())
		var line layout.Widget
		if p != "" {
			line = u.Area("space-review:verdict", u.NoteColour(f.verdict(u, p), theme.Text))
		}
		return u.LookRowView(gtx, LookRow{ID: "space-review:test-row", Label: "Test a path", LineW: line, Control: fieldAs(420, func(gtx layout.Context) layout.Dimensions {
			return u.lookEditor(gtx, "space-review:test", &f.Test, "acorn/backend/…/models.go", kit.FieldCode)
		})})
	})
	u.spaceRulesItems(gtx, f, add)
	add(0, func(gtx layout.Context) layout.Dimensions { return u.spaceReviewFooter(gtx, f) })

	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	defer u.scrollEdge(gtx, &f.list.List, pageWall)
	return u.PageList(gtx, &f.list, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Max.X -= gtx.Dp(pageGutter)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return InWell(gtx, wellOf(wells, i), items[i])
	})
}

const (
	colTick  = 28
	colIs    = 150
	colFrom  = 110
	colFiles = 64
	colX     = 40
)

func (u *SettingsView) patternHeader(gtx layout.Context) layout.Dimensions {
	h := func(text string, w int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(w))
			return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout(gtx)
		})
	}
	return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(layout.Spacer{Width: colTick}.Layout),
			layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Pattern").Layout),
			h("It is", colIs), h("From", colFrom),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(colFiles), gtx.Dp(colFiles)
				return layout.E.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Files").Layout)
			}),
			layout.Rigid(layout.Spacer{Width: colX}.Layout),
		)
	})
}

func (u *SettingsView) patternTableRow(gtx layout.Context, f *SpaceReviewForm, r patternRow) layout.Dimensions {
	key := fmt.Sprintf("%s:%s:%s", r.From, r.File, r.Glob)
	st := f.row(key)
	st.kindMenu.Area.Activation = pointer.ButtonPrimary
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
	return u.Area("space-pattern:"+string(r.From)+":"+r.Glob, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(kit.ControlSmall.Height())
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				fixed(colTick, func(gtx layout.Context) layout.Dimensions {
					return u.TickBox(&st.tick, "space-pattern-tick:"+r.Glob, !off, kit.WordsElsewhere()).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeSmall, textColour, glob)
					l.MaxLines = 1
					return kit.TickPress(&st.tick, l.Layout)(gtx)
				}),
				fixed(colIs, func(gtx layout.Context) layout.Dimensions {
					if !r.own {
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Is.Label()).Layout(gtx)
					}
					var items []menus.MenuItem
					for _, k := range review.Kinds {
						k := k
						items = append(items, menus.MenuItem{Id: "kind-" + string(k), Label: k.Label(), Action: func() {
							for i, p := range f.own {
								if p.Glob == r.Glob && p.Layer == r.layer {
									f.own[i].Is = string(k)
								}
							}
						}})
					}
					return st.kindMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Dropdown(gtx, &st.kindBtn, "space-pattern-kind:"+r.Glob, r.Is.Label(), colIs-10)
					}, items)
				}),
				fixed(colFrom, func(gtx layout.Context) layout.Dimensions {
					return u.sourceWordOf(gtx, r.From)
				}),
				fixedAt(layout.E, colFiles, func(gtx layout.Context) layout.Dimensions {
					text := "…"
					if u.ReviewSrc != nil {
						if m, ok := u.ReviewSrc.PatternMatches(f.root, r.Glob); ok {
							text = fmt.Sprintf("%d", m.Count)
						}
					}
					return u.Area("space-pattern-count:"+r.Glob+":"+text, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, text).Layout)(gtx)
				}),
				fixed(colX, func(gtx layout.Context) layout.Dimensions {
					if !r.own {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return st.remove.Layout(gtx, kit.LabelledBox("space-pattern-remove:"+r.Glob, func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Close, theme.IconChevron, theme.TextDim)
						}))
					})
				}),
			)
		})
	})(gtx)
}

func (u *SettingsView) sourceWordOf(gtx layout.Context, from review.Source) layout.Dimensions {
	word := string(from)
	switch from {
	case review.FromProject:
		word = spacesettings.Team.Pill()
	case review.FromLocal:
		word = spacesettings.You.Pill()
	}
	return kit.LabelledBox("badge:"+string(from), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, word).Layout)(gtx)
}

const patternHelp = "** is any folders, * any part of a name. A ! before it: always review."

func (u *SettingsView) addPatternRow(gtx layout.Context, f *SpaceReviewForm) layout.Dimensions {
	text := strings.TrimSpace(f.AddGlob.Text())
	g, err := review.ParseGlob(text)
	kinds := make([]menus.MenuItem, 0, len(review.Kinds))
	for _, k := range review.Kinds {
		k := k
		kinds = append(kinds, menus.MenuItem{Id: "kind-" + string(k), Label: k.Label(), Action: func() { f.addIs = k }})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.lookEditor(gtx, "space-review:add-glob", &f.AddGlob, "Add a pattern: **/index-raw.md", kit.FieldCodeAsked)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.kindMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Dropdown(gtx, &f.kindBtn, "space-review:add-kind", f.addIs.Label(), 130)
					}, kinds)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if text == "" || err != nil {
						why := "Type a pattern first, such as **/index-raw.md"
						if err != nil {
							why = "The pattern doesn't read: " + err.Error()
						}
						return u.Tipped(gtx, "tooltip:btn:space-review-add", why, func(gtx layout.Context) layout.Dimensions {
							return u.disabledRowButton(gtx, "btn:space-review-add", "Add")
						})
					}
					return u.rowButton(gtx, &f.add, "btn:space-review-add", "Add")
				}),
			)
		}),
	}
	switch {
	case text == "":
		children = append(children, kit.Vspace(4), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, patternHelp).Layout))
	case err != nil:
		children = append(children, kit.Vspace(4), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, uiview.Capitalise(err.Error())).Layout))
	default:
		children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.liveMatches(gtx, f, g)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) liveMatches(gtx layout.Context, f *SpaceReviewForm, g review.Glob) layout.Dimensions {
	if u.ReviewSrc == nil {
		return layout.Dimensions{}
	}
	m, ok := u.ReviewSrc.PatternMatches(f.root, g.Text)
	if !ok {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Counting…").Layout(gtx)
	}
	here := review.CountMatches(g, u.ChangeFiles(), 0).Count
	summary := "Matches " + kit.Plural(m.Count, "tracked file", "tracked files")
	if here > 0 {
		summary += fmt.Sprintf(", %d of them in the change that is open", here)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, summary).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, patternHelp).Layout),
			)
		}),
	}
	for _, p := range m.First[:min(2, len(m.First))] {
		children = append(children, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, p).Layout))
	}
	if rest := m.Count - min(2, len(m.First)); rest > 0 {
		children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d more…", rest)).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) spaceRulesItems(gtx layout.Context, f *SpaceReviewForm, add func(int, layout.Widget)) {
	personal := ReviewConfig(u.State().Settings.Review)
	var overrides []menus.MenuItem
	for _, rule := range review.Rules {
		rule := rule
		if _, ok := f.rules[string(rule)]; ok {
			continue
		}
		overrides = append(overrides, menus.MenuItem{Id: "override-" + string(rule), Label: rule.Label(), Action: func() {
			set := personal.Rule(rule)
			layer := spaceconfig.LayerLocal
			if f.addShared {
				layer = spaceconfig.LayerShared
			}
			f.rules[string(rule)] = spaceconfig.ReviewRule{Effect: string(set.Effect), Points: set.Points, Layer: layer}
		}})
	}
	add(0, layout.Spacer{Height: 18}.Layout)
	add(0, u.lookHeading("space-section:review-rules", "Rules in this space", func(gtx layout.Context) layout.Dimensions {
		if len(overrides) == 0 {
			return layout.Dimensions{}
		}
		return f.overrideMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &f.overrideBtn, "space-review:override", "Override a Rule…", false)
		}, overrides)
	}))
	any := false
	order := []int{2, 1, 0}
	ids, words := []string{"off", "lower", "fold"}, []string{"Off", "Lower", "Fold"}
	for _, rule := range review.Rules {
		rule := rule
		name := string(rule)
		set, ok := f.rules[name]
		if !ok {
			continue
		}
		any = true
		st := f.ruleRow(name)
		pick := func(e review.Effect) {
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
		if st.remove.Clicked(gtx) {
			delete(f.rules, name)
			continue
		}
		on := -1
		for i, k := range order {
			if review.Effects[k] == review.Effect(set.Effect) {
				on = i
			}
		}
		p := personal.Rule(rule)
		settingsText := "Settings › Review says " + uiview.Capitalise(string(p.Effect))
		if p.Effect == review.EffectLower {
			settingsText += " " + uiview.Signed(p.Points)
		}
		from := SourceOf(set.Layer)
		add(3, u.Area("space-rule:"+name, func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: "space-rule-row:" + name, Label: rule.Label(), Line: settingsText,
				Control: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LookTrack(gtx, "space-rule:"+name, ids, words, on, kit.ArrowChooses, func(i int) { pick(review.Effects[order[i]]) })
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sourceWordOf(gtx, from) }),
						kit.Hspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return st.remove.Layout(gtx, kit.LabelledBox("space-rule-remove:"+name, func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Close, theme.IconChevron, theme.TextDim)
							}))
						}),
					)
				}})
		}))
	}
	if !any {
		link := u.Settings.Win.Sp.Click("btn:space-rules-settings")
		if link.Clicked(gtx) {
			u.OpenSettingsAt(uiview.PageReview)
			return
		}
		add(3, inGroupRow(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("space-rules:none", u.NoteColour("No rules of its own. It follows your settings for every space.", theme.TextDim))),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.moreLink(gtx, link, "btn:space-rules-settings", "Review")
				}),
			)
		}))
	}
}

func (u *SettingsView) spaceReviewFooter(gtx layout.Context, f *SpaceReviewForm) layout.Dimensions {
	shared := spacefile.Project.Rel()
	local := spacefile.Mine.Rel()
	files := []menus.MenuItem{
		{Id: "open-project", Label: shared, Line: "the team's", Action: func() { u.OpenInBento(filepath.Join(f.root, shared), 0) }},
		{Id: "open-local", Label: local, Line: "yours", Action: func() { u.OpenInBento(filepath.Join(f.root, local), 0) }},
	}
	return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.openMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &f.openBtn, "space-review:open", "Open in Editor", false)
				}, files)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &f.copyAttrs, "space-review:copy-attributes", "Copy as .gitattributes Lines", false)
			}),
		)
	})
}

func (u *SettingsView) Dropdown(gtx layout.Context, c *widget.Clickable, id, value string, width int) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(width)), gtx.Dp(unit.Dp(width))
	return u.Ringed(gtx, c, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return u.dropdownFace(gtx, c, id, value)
	})
}

func (u *SettingsView) dropdownFace(gtx layout.Context, c *widget.Clickable, id, value string) layout.Dimensions {
	return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.widePopUpFaceIn(gtx, theme.BorderLight, value, c.Hovered(), u.Held(c, id))
	}))
}

func (u *SettingsView) PlainInput(gtx layout.Context, id string, ed *widget.Editor, hint string, mono bool) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	return u.InputBoxSized(gtx, kit.ControlSmall, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, hint)
		es.Font = theme.FontUI
		if mono {
			es.Font = theme.FontMono
		}
		es.TextSize = theme.TextSizeSmall
		es.TextSize = theme.TextSize
		if mono {
			es.TextSize = theme.TextSizeMono
		}
		es.Color = theme.Text
		es.HintColor = theme.TextFaint
		es.SelectionColor = theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
}
