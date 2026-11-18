package ui

import (
	"fmt"
	"image"
	"path"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	markDialogWidth  unit.Dp = 860
	markChoicesWidth unit.Dp = 368
	markPreviewH     unit.Dp = 300
	markListed               = 50
	markTypingPause          = 250 * time.Millisecond
)

var markKinds = []review.Is{review.IsGenerated, review.IsVendored, review.IsLock, review.IsFixture}

type markForm struct {
	on      bool
	subject string
	started []string
	why     string

	space  core.ID
	root   string
	table  reviewTable
	cfg    review.Config
	change uiview.MarkChange

	choices   []markChoice
	compiled  [][]review.Glob
	here      []int
	choice    int
	is        review.Is
	shared    bool
	wasShared bool

	rows    []widget.Clickable
	custom  widget.Editor
	command widget.Editor
	typed   string
	typedAt time.Time
	glob    string
	globErr string

	kindMenu, layerMenu menus.Menu
	kindBtn, layerBtn   widget.Clickable
	patterns            widget.Clickable
	showAll             widget.Clickable
	all                 bool
	list                widget.List

	previewKey   string
	preview      markPreview
	previewReady bool
	totals       map[int]int
}

func (f *markForm) init(u *UI, choices []markChoice, pick int) {
	sp, table, cfg := u.reviewSetup()
	f.space, f.root, f.table, f.cfg = sp.ID, sp.Path, table, cfg
	f.shared, f.wasShared = sp.ReviewProject, sp.ReviewProject
	f.is = review.IsGenerated
	f.choices, f.choice = choices, pick
	f.rows = make([]widget.Clickable, len(choices))
	f.compiled = make([][]review.Glob, len(choices))
	f.here = make([]int, len(choices))
	f.totals = map[int]int{}
	f.custom.SingleLine, f.custom.Submit = true, true
	f.command.SingleLine, f.command.Submit = true, true
	f.list.Axis = layout.Vertical
	for i, c := range choices {
		for _, g := range c.globs {
			f.compiled[i] = append(f.compiled[i], review.MustGlob(g))
		}
		f.here[i] = f.countHere(f.compiled[i])
	}
}

func (f *markForm) countHere(globs []review.Glob) int {
	n := 0
	for _, file := range f.change.Files {
		if matchesAny(globs, file.Path) {
			n++
		}
	}
	return n
}

func matchesAny(globs []review.Glob, p string) bool {
	for _, g := range globs {
		if g.Match(p) {
			return true
		}
	}
	return false
}

func (u *UI) reviewSetup() (core.Space, reviewTable, review.Config) {
	u.forgetSpaceConfig()
	sp, cfg := u.activeSpaceConfig(u.now)
	t := reviewTable{own: cfg.Review.Patterns}
	for _, d := range cfg.Review.Disabled {
		t.disabled = append(t.disabled, d.Glob)
	}
	if u.ReviewSrc != nil {
		attrs, _ := u.ReviewSrc.RepoPatterns(sp.Path)
		t.rest = append(t.rest, attrs...)
	}
	t.rest = append(t.rest, review.BuiltinPatterns()...)
	rc := settingsview.ReviewConfig(u.state.Settings.Review)
	for name, r := range cfg.Review.Rules {
		rc.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(r.Effect), Points: r.Points}
	}
	return sp, t, rc
}

func (u *UI) openMarkGenerated(paths []string, change uiview.MarkChange) {
	if len(paths) == 0 {
		return
	}
	f := markForm{on: true, started: paths, change: change}
	if len(paths) == 1 {
		f.subject = paths[0]
		choices, pick := generatedChoices(paths[0])
		f.init(u, choices, pick)
	} else {
		f.subject = kit.Plural(len(paths), "file", "files")
		f.init(u, selectionChoices(paths), 0)
	}
	u.dialog = &dialogState{kind: uiview.DialogMark, mark: f}
}

func (u *UI) openMarkDirectory(dir string, change uiview.MarkChange) {
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		return
	}
	var under []string
	for _, file := range change.Files {
		if strings.HasPrefix(file.Path, dir+"/") {
			under = append(under, file.Path)
		}
	}
	f := markForm{on: true, subject: dir + "/ · directory", started: under, change: change}
	f.init(u, directoryChoices(dir, under), 0)
	u.dialog = &dialogState{kind: uiview.DialogMark, mark: f}
}

func (u *UI) MarkNotGenerated(p string, change uiview.MarkChange) {
	sp, table, _ := u.reviewSetup()
	pat, matched := table.set().Match(p)
	byPattern := matched && pat.Is == review.IsGenerated
	own := byPattern && (pat.From == review.FromLocal || pat.From == review.FromProject)
	if own && (pat.Glob == p || pat.Glob == fileGlob(p)) {
		layer := pat.From == review.FromProject
		edits := []core.EditSpaceReview{{Op: core.ReviewRemovePattern, Glob: pat.Glob, Project: layer}}
		u.pushReviewEdits(sp, table, edits, path.Base(p)+" is not generated any more", "removed "+pat.Glob+" · "+string(pat.From))
		return
	}
	f := markForm{subject: p, started: []string{p}, change: change}
	switch {
	case byPattern && pat.From == review.FromBuiltin:
		f.why = fmt.Sprintf("Generated because it matches %s, a built-in pattern.", pat.Glob)
	case byPattern && pat.From == review.FromGitattributes:
		f.why = fmt.Sprintf("Generated because it matches %s in %s.", pat.Glob, pat.File)
	case byPattern && pat.From == review.FromProject:
		f.why = fmt.Sprintf("Generated because it matches %s, the project's pattern.", pat.Glob)
	case byPattern:
		f.why = fmt.Sprintf("Generated because it matches %s, your pattern (only me).", pat.Glob)
	default:
		f.why = "Generated because of its header."
		if h, ok := strings.CutPrefix(change.Scores[p].Why, "header "); ok {
			f.why = "Generated because of its header: " + h
		}
	}
	f.init(u, notGeneratedChoices(p, pat, byPattern), 0)
	u.dialog = &dialogState{kind: uiview.DialogMark, mark: f}
}

func (u *UI) pushReviewEdits(sp core.Space, table reviewTable, edits []core.EditSpaceReview, title, body string) {
	done := core.Notice{Title: title, Body: body, Info: true, Kind: core.ReviewNoticeKind, SpacePath: sp.Path}
	if undo := table.undo(edits); len(undo) > 0 {
		done.Open, done.OpenLabel = core.EditSpaceReviews{SpaceID: sp.ID, Edits: undo}, "Undo"
	}
	u.sink.Push(core.EditSpaceReviews{SpaceID: sp.ID, Edits: edits, Done: &done})
	u.forgetSpaceConfig()
}

func (u *UI) MarkItems(p string, sc review.Score, change func() uiview.MarkChange) []menus.MenuItem {
	if sc.Kind == review.KindGenerated {
		return []menus.MenuItem{
			{Id: "mark-why", Label: "Generated · " + shortWhy(sc.Why), Disabled: true},
			{Id: "mark-not-generated", Label: "Mark as Not Generated…", Action: func() { u.MarkNotGenerated(p, change()) }},
		}
	}
	items := []menus.MenuItem{
		{Id: "mark-generated", Label: "Mark as Generated…", Action: func() { u.openMarkGenerated([]string{p}, change()) }},
	}
	if sc.Fold != "" || len(sc.Lowered) > 0 {
		items = append(items, menus.MenuItem{Id: "always-review", Label: "Always Review This File", Action: func() { u.AlwaysReview(p) }})
	}
	return items
}

func (u *UI) MarkSelectionItem(paths []string, change func() uiview.MarkChange) menus.MenuItem {
	return menus.MenuItem{Id: "selection-mark-generated", Label: fmt.Sprintf("Mark %s as Generated…", kit.Plural(len(paths), "File", "Files")), Action: func() {
		u.openMarkGenerated(paths, change())
	}}
}

func (u *UI) MarkDirectoryItem(dir string, change func() uiview.MarkChange) menus.MenuItem {
	return menus.MenuItem{Id: "dir-mark-generated", Label: "Mark Directory as Generated…", Action: func() { u.openMarkDirectory(dir, change()) }}
}

func (f *markForm) chosen() (markChoice, []review.Glob, bool) {
	if f.choice >= len(f.choices) {
		return markChoice{}, nil, false
	}
	c := f.choices[f.choice]
	if !c.custom {
		return c, f.compiled[f.choice], true
	}
	if f.glob == "" || f.globErr != "" {
		return c, nil, false
	}
	c.globs = []string{f.glob}
	return c, []review.Glob{review.MustGlob(f.glob)}, true
}

func (f *markForm) target() review.Rule {
	if !f.on {
		return review.RuleGenerated
	}
	return f.is.Rule()
}

func (u *UI) markMatched(f *markForm, globs []string) ([]string, map[string]string, bool) {
	headers := map[string]string{}
	for _, file := range f.change.Files {
		if h, ok := strings.CutPrefix(f.change.Scores[file.Path].Why, "header "); ok {
			headers[file.Path] = h
		}
	}
	if u.ReviewSrc == nil {
		return nil, headers, true
	}
	var tracked []string
	ready := true
	for _, g := range globs {
		m, ok := u.ReviewSrc.MatchedFiles(f.root, g)
		if !ok {
			ready = false
			continue
		}
		tracked = append(tracked, m.Paths...)
		for p, h := range m.Headers {
			headers[p] = h
		}
	}
	return tracked, headers, ready
}

func (u *UI) currentPreview(f *markForm) (markPreview, bool) {
	c, globs, ok := f.chosen()
	if !ok {
		return markPreview{}, true
	}
	tracked, headers, ready := u.markMatched(f, c.globs)
	key := fmt.Sprint(f.choice, c.globs, f.is, f.shared, ready, len(tracked))
	if key == f.previewKey {
		return f.preview, f.previewReady
	}
	edits := c.edits(f.is, f.shared)
	f.preview = buildPreview(previewInput{
		before: f.table.set(), after: f.table.with(edits).set(), cfg: f.cfg,
		target: f.target(), on: f.on, globs: globs, tracked: tracked, change: f.change.Files, headers: headers,
	})
	f.previewKey, f.previewReady = key, ready
	return f.preview, ready
}

func (u *UI) markTotal(f *markForm, i int) (int, bool) {
	if n, ok := f.totals[i]; ok {
		return n, true
	}
	c := f.choices[i]
	if c.custom {
		return 0, false
	}
	tracked, _, ready := u.markMatched(f, c.globs)
	if !ready {
		return 0, false
	}
	seen := map[string]bool{}
	for _, p := range tracked {
		seen[p] = true
	}
	for _, file := range f.change.Files {
		if matchesAny(f.compiled[i], file.Path) {
			seen[file.Path] = true
		}
	}
	f.totals[i] = len(seen)
	return len(seen), true
}

func kindTitle(is review.Is, n int) string {
	switch is {
	case review.IsLock:
		if n == 1 {
			return "a Lock File"
		}
		return "Lock Files"
	case review.IsFixture:
		if n == 1 {
			return "a Fixture"
		}
		return "Fixtures"
	case review.IsVendored:
		return "Vendored"
	}
	return "Generated"
}

func (f *markForm) title() string {
	if !f.on {
		return "Mark as not generated"
	}
	return "Mark as " + ruleWord(f.is.Rule(), 1)
}

func (u *UI) markOKLabel(f *markForm) string {
	c, _, ok := f.chosen()
	p, ready := u.currentPreview(f)
	counted := ok && ready && p.changing > 0
	switch {
	case ok && c.op == core.ReviewDisablePattern:
		return "Stop Using " + c.globs[0]
	case ok && c.op == core.ReviewRemovePattern:
		return "Remove the Pattern"
	case !f.on && counted:
		return fmt.Sprintf("Mark %s as Not Generated", kit.Plural(p.changing, "File", "Files"))
	case !f.on:
		return "Mark as Not Generated"
	case counted:
		return fmt.Sprintf("Mark %s as %s", kit.Plural(p.changing, "File", "Files"), kindTitle(f.is, p.changing))
	}
	return "Mark as " + kindTitle(f.is, 2)
}

func (u *UI) submitMark() bool {
	f := &u.dialog.mark
	c, _, ok := f.chosen()
	sp, found := u.state.Space(f.space)
	if !ok || !found {
		return false
	}
	p, ready := u.currentPreview(f)
	edits := c.edits(f.is, f.shared)
	command := ""
	if f.takesCommand() {
		command = strings.TrimSpace(f.command.Text())
	}
	for i := range edits {
		if edits[i].Op == core.ReviewAddPattern && edits[i].Is == string(review.IsGenerated) {
			edits[i].Command = command
		}
	}
	layer := "only me"
	if edits[0].Project {
		layer = "project"
	}
	what := c.globs[0]
	if len(c.globs) > 1 {
		what = kit.Plural(len(c.globs), "pattern", "patterns")
	}
	var title string
	switch {
	case c.op == core.ReviewDisablePattern:
		title, what = "Stopped using "+c.globs[0], "switched off in this space"
	case c.op == core.ReviewRemovePattern:
		title, what = "Removed the pattern", "removed "+what
	case !f.on && ready && p.changing > 0:
		title, what = fmt.Sprintf("Marked %s as not generated", kit.Plural(p.changing, "file", "files")), "!"+what
	case !f.on:
		title, what = "Added the exception", "!"+what
	case ready && p.changing > 0:
		title = fmt.Sprintf("Marked %s as %s", kit.Plural(p.changing, "file", "files"), ruleWord(f.is.Rule(), p.changing))
	default:
		title = "Added " + kit.Plural(len(c.globs), "pattern", "patterns")
	}
	if command != "" {
		what += " · made by " + command
	}
	u.pushReviewEdits(sp, f.table, edits, title, what+" · "+layer)
	if command != "" && edits[0].Project {
		var allow []core.Script
		for _, e := range edits {
			if e.Command != "" {
				allow = append(allow, core.GeneratorScript(e.Glob, e.Command))
			}
		}
		u.sink.Push(core.AllowScripts{Repo: sp.Repo(), Scripts: allow})
	}
	if !c.ownLayer && f.shared != f.wasShared {
		u.sink.Push(core.SetSpaceReviewLayer{SpaceID: f.space, Project: f.shared})
	}
	return true
}

func (u *UI) updateMark(gtx layout.Context) bool {
	d := u.dialog
	f := &d.mark
	pick := func(i int) {
		f.choice = i
		if f.choices[i].custom {
			gtx.Execute(key.FocusCmd{Tag: &f.custom})
		} else {
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
		}
		f.all = false
		f.list.Position = layout.Position{}
	}
	for i := range f.rows {
		if f.rows[i].Clicked(gtx) {
			pick(i)
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &d.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &d.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &f.custom, Name: key.NameUpArrow},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == key.NameUpArrow && f.choice > 0:
			pick(f.choice - 1)
		case e.Name == key.NameDownArrow && f.choice < len(f.choices)-1:
			pick(f.choice + 1)
		}
	}
	if f.showAll.Clicked(gtx) {
		f.all = true
	}
	if f.patterns.Clicked(gtx) {
		if sp, ok := u.state.Space(f.space); ok {
			u.CloseDialog()
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabReview)
			return false
		}
	}
	submit := false
	for _, ed := range []*widget.Editor{&f.custom, &f.command} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				submit = true
			}
		}
	}
	text := strings.TrimPrefix(strings.TrimSpace(f.custom.Text()), "!")
	if text != f.typed {
		f.typed, f.typedAt = text, gtx.Now
	}
	if f.glob != f.typed {
		if due := f.typedAt.Add(markTypingPause); gtx.Now.Before(due) && !submit {
			u.WakeAt(due)
		} else {
			f.glob, f.globErr = f.typed, ""
			if f.glob != "" {
				if _, err := review.ParseGlob(f.glob); err != nil {
					f.globErr = err.Error()
				}
			}
			f.all = false
		}
	}
	return submit
}

func (f *markForm) takesCommand() bool {
	c, _, ok := f.chosen()
	return f.on && f.is == review.IsGenerated && (!ok || c.op == core.ReviewAddPattern && !c.always)
}

func (f *markForm) ready() bool {
	_, _, ok := f.chosen()
	return ok
}

func (f *markForm) notReadyWhy() string {
	switch {
	case f.choice >= len(f.choices):
		return "Choose how far the mark reaches first"
	case f.globErr != "":
		return "The pattern doesn't read: " + f.globErr
	}
	return "Type a pattern first"
}

func (u *UI) markBody(gtx layout.Context) layout.Dimensions {
	f := &u.dialog.mark
	f.kindMenu.Area.Activation = pointer.ButtonPrimary
	f.layerMenu.Area.Activation = pointer.ButtonPrimary
	f.kindBtn.Clicked(gtx)
	f.layerBtn.Clicked(gtx)
	intro := f.why
	if f.on {
		intro = "Pick how far the mark reaches. The files on the right change: they are treated as " + ruleWord(f.target(), 2) + " from then on."
	}
	left, right := "Pattern", "What changes"
	if !f.on {
		left = "What to change"
	}
	head := func(s string) layout.Widget {
		return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.LabelledBox("mark:subject", u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, uiview.ShortPath(f.subject, 100)).Layout)),
		kit.Vspace(4),
		layout.Rigid(kit.LabelledBox("mark:intro", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, intro)
			l.MaxLines = 2
			return l.Layout(gtx)
		})),
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(markChoicesWidth)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					rows := []layout.FlexChild{layout.Rigid(head(left)), kit.Vspace(6)}
					for i := range f.choices {
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.markChoiceRow(gtx, f, i) }))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				}),
				kit.Hspace(16),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(head(right)),
						kit.Vspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.markPreviewBox(gtx, f) }),
					)
				}),
			)
		}),
		kit.Vspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.markSaveRow(gtx, f) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.markCommandRow(gtx, f) }),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Info, theme.IconInline, theme.TextFaint)
				}),
				kit.Hspace(6),
				layout.Flexed(1, u.Area("mark:effect", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.markEffect(f))
					l.MaxLines = 2
					return l.Layout(gtx)
				})),
			)
		}),
	)
}

func (u *UI) markCommandRow(gtx layout.Context, f *markForm) layout.Dimensions {
	if !f.takesCommand() {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Command").Layout),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.PlainInput(gtx, "field:mark-command", &f.command, "buf generate · optional", true)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "What made these files, run from the worktree's root: kept with the pattern, so a ship that carries them can run it again and compare.")
				l.MaxLines = 2
				return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox("mark:command-hint", l.Layout))
			}),
		)
	})
}

func (u *UI) markChoiceRow(gtx layout.Context, f *markForm, i int) layout.Dimensions {
	c := f.choices[i]
	on := i == f.choice
	count, here := "", ""
	if !c.custom || on && f.glob != "" && f.globErr == "" {
		hereN := f.here[i]
		total, ok := u.markTotal(f, i)
		if c.custom {
			p, ready := u.currentPreview(f)
			hereN, total, ok = p.hereMatched, p.matched, ready
		}
		count = "…"
		if ok {
			count = kit.Plural(total, "file", "files")
		}
		here = fmt.Sprintf("%d in this change", hereN)
	}
	second := func(gtx layout.Context) layout.Dimensions {
		switch {
		case c.custom && on:
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.PlainInput(gtx, "field:mark-pattern", &f.custom, "web/src/**/*.gen.ts", true)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						text, colour := "** any directories · * and ? within a name · no slash: the name in any directory", theme.TextDim
						if f.globErr != "" {
							text, colour = f.globErr, theme.Danger
						}
						return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox("mark:pattern-hint", func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, colour, text)
							l.MaxLines = 2
							return l.Layout(gtx)
						}))
					}),
				)
			})
		case c.custom:
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "type a glob, the preview follows").Layout(gtx)
		}
		text := c.sub
		font := theme.FontUI
		if text == "" {
			font = theme.FontMono
			text = c.globs[0]
			if c.always {
				text = "!" + text
			}
			if len(c.globs) > 1 {
				font, text = theme.FontUI, kit.Plural(len(c.globs), "pattern", "patterns")+", one for each file"
			}
		}
		l := u.Label(font, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	return f.rows[i].Layout(gtx, kit.LabelledBox("mark-choice:"+c.id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if on {
					kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Hover, gtx.Dp(5))
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 5, Bottom: 5, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.RadioDot(gtx, on) })
						}),
						kit.Hspace(10),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.label)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(second),
							)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
								layout.Rigid(kit.LabelledBox("mark-count:"+c.id, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, count).Layout)),
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, here).Layout),
							)
						}),
					)
				})
			},
		)
	}))
}

func (f *markForm) heading(c markChoice, p markPreview) (string, string) {
	n := p.changing
	var main, rest string
	switch {
	case f.on:
		main = kit.Plural(n, "file becomes", "files become") + " " + ruleWord(f.target(), n)
		switch {
		case p.unchanged == 1:
			rest = "1 stays as it is"
		case p.unchanged > 1:
			rest = fmt.Sprintf("%d stay as they are", p.unchanged)
		}
	case c.op == core.ReviewAddPattern:
		main = kit.Plural(n, "file is", "files are") + " reviewed again"
	default:
		main = kit.Plural(n, "file stops", "files stop") + " being generated"
	}
	if !f.on && p.unchanged > 0 {
		rest = kit.Plural(p.unchanged, "stays", "stay")
	}
	return main, rest
}

func (f *markForm) warnings(c markChoice, globs []review.Glob, p markPreview, ready bool) []string {
	var out []string
	if f.cfg.Rule(f.target()).Effect == review.EffectOff {
		out = append(out, fmt.Sprintf("The %s rule is off here, so nothing changes in the trees until it is on.", f.target().Label()))
	}
	if !f.on {
		return out
	}
	if c.custom && len(f.started) > 0 {
		missed := 0
		for _, s := range f.started {
			if !matchesAny(globs, s) {
				missed++
			}
		}
		switch {
		case missed == len(f.started) && missed == 1:
			out = append(out, fmt.Sprintf("The pattern does not match %s, the file you started from.", path.Base(f.started[0])))
		case missed == len(f.started):
			out = append(out, "The pattern matches none of the files you started from.")
		}
	}
	if ready && p.wide(len(f.change.Files)) {
		text := fmt.Sprintf("A wide pattern: %s in %s", kit.Plural(p.matched, "file", "files"), kit.Plural(p.dirs, "directory", "directories"))
		if p.hereMatched > 0 {
			text += fmt.Sprintf(", and %d of the %s of this change", p.hereMatched, kit.Plural(len(f.change.Files), "file", "files"))
		}
		out = append(out, text+".")
	}
	return out
}

type previewItem struct {
	group, note string
	n           int
	row         previewRow
	more        int
}

func (u *UI) markPreviewBox(gtx layout.Context, f *markForm) layout.Dimensions {
	h := gtx.Dp(markPreviewH)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	c, globs, ok := f.chosen()
	p, ready := u.currentPreview(f)
	var items []previewItem
	main, rest := "Type a pattern to see what it changes", ""
	var warns []string
	if c.custom && f.globErr != "" {
		main = "The pattern does not compile"
	}
	if ok {
		main, rest = f.heading(c, p)
		if !ready {
			rest = "reading the repository…"
		}
		warns = f.warnings(c, globs, p, ready)
		hereRows := p.hereRows()
		items = append(items, previewItem{group: "In this change", n: hereRows})
		if hereRows == 0 {
			items = append(items, previewItem{note: "No file of this change " + map[bool]string{true: "matches.", false: "changes."}[f.on]})
		}
		for _, r := range p.rows[:hereRows] {
			items = append(items, previewItem{row: r})
		}
		others := p.rows[hereRows:]
		shown := others
		if !f.all && len(shown) > markListed {
			shown = shown[:markListed]
		}
		head := previewItem{group: "Elsewhere in the repository", n: len(others)}
		switch {
		case !ready:
			head.n = -1
			items = append(items, head, previewItem{note: "Looking through the repository…"})
		case len(others) == 0:
			items = append(items, head, previewItem{note: "No other file changes."})
		default:
			items = append(items, head)
			for _, r := range shown {
				items = append(items, previewItem{row: r})
			}
			if len(shown) < len(others) {
				items = append(items, previewItem{more: len(others) - len(shown)})
			}
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			kit.FillRoundRect(gtx, r.Max, theme.Bg, gtx.Dp(6))
			u.Strokes.Rrect(gtx, r, gtx.Dp(6), 1, theme.BorderLight)
			return layout.Dimensions{Size: r.Max}
		},
		kit.LabelledBox("mark-preview", func(gtx layout.Context) layout.Dimensions {
			defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, gtx.Dp(6)).Push(gtx.Ops).Pop()
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 7, Bottom: 7, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(kit.LabelledBox("mark-heading", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, main).Layout)),
							kit.Hspace(8),
							layout.Rigid(kit.LabelledBox("mark-heading-rest", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, rest).Layout)),
						)
					})
				}),
			}
			for _, w := range warns {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 6, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), "▲").Layout),
							kit.Hspace(6),
							layout.Flexed(1, kit.LabelledBox("mark-warning", func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), w)
								l.MaxLines = 2
								return l.Layout(gtx)
							})),
						)
					})
				}))
			}
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				return u.MaterialList(gtx, &f.list, len(items), func(gtx layout.Context, i int) layout.Dimensions {
					return u.markPreviewItem(gtx, f, items[i])
				})
			}))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}),
	)
}

func (u *UI) markPreviewItem(gtx layout.Context, f *markForm, it previewItem) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	switch {
	case it.group != "":
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Min}, theme.Surface)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					count := kit.Plural(it.n, "file", "files")
					if it.n < 0 {
						count = "…"
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, it.group).Layout),
						kit.Hspace(6),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout),
					)
				})
			},
		)
	case it.note != "":
		return layout.Inset{Top: 6, Bottom: 6, Left: 34, Right: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.note).Layout)
	case it.more > 0:
		return layout.Inset{Top: 4, Bottom: 6, Left: 34, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kit.Plural(it.more, "more file", "more files")+" ·").Layout),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &f.showAll, "mark:show-all", "Show all")
				}),
			)
		})
	}
	r := it.row
	name, dir := path.Base(r.path), path.Dir(r.path)
	if dir == "." {
		dir = ""
	}
	nameColour := theme.Text
	if !r.changes {
		nameColour = theme.TextFaint
	}
	state := "changes"
	if !r.changes {
		state = "stays"
	}
	return layout.Inset{Top: 3, Bottom: 3, Left: 10, Right: 10}.Layout(gtx, kit.LabelledBox("mark-file:"+state+":"+r.path, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(14)
				letter := ""
				if r.here {
					letter = string(r.file.Kind)
				}
				return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, letter).Layout(gtx)
			}),
			layout.Rigid(u.FileIcon("mark:"+r.path, r.path, theme.IconInline)),
			kit.Hspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, nameColour, name)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			kit.Hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				dirColour := theme.TextDim
				if !r.changes {
					dirColour = theme.TextFaint
				}
				l := u.Label(theme.FontUI, theme.TextSizeSmall, dirColour, dir)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.keep != "" {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.keep)
					l.MaxLines = 1
					return l.Layout(gtx)
				}
				if r.here && (r.file.Added > 0 || r.file.Deleted > 0) {
					return u.Stats(r.file.Added, r.file.Deleted)(gtx)
				}
				return layout.Dimensions{}
			}),
		)
	}))
}

func (u *UI) markSaveRow(gtx layout.Context, f *markForm) layout.Dimensions {
	c, _, _ := f.chosen()
	var kinds []menus.MenuItem
	for _, k := range markKinds {
		kinds = append(kinds, menus.MenuItem{Id: "mark-kind-" + string(k), Label: k.Label(), Action: func() { f.is = k; f.totals = map[int]int{} }})
	}
	layerLabel, file := "Only me", ".bento/space.local.yml"
	if f.shared {
		layerLabel, file = "Project", ".bento/space.yml · committed"
	}
	layers := []menus.MenuItem{
		{Id: "mark-layer-local", Label: "Only me", Action: func() { f.shared = false }},
		{Id: "mark-layer-project", Label: "Project", Action: func() { f.shared = true }},
	}
	dim := func(s string) layout.Widget {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	children := []layout.FlexChild{}
	if f.on {
		children = append(children,
			layout.Rigid(dim("Mark as")),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.kindMenu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Dropdown(gtx, &f.kindBtn, "mark:kind", f.is.Label(), 130)
				}, kinds)
			}),
			kit.Hspace(14),
		)
	}
	if !c.ownLayer {
		children = append(children,
			layout.Rigid(dim("Save for")),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.layerMenu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Dropdown(gtx, &f.layerBtn, "mark:layer", layerLabel, 110)
				}, layers)
			}),
			kit.Hspace(8),
			layout.Rigid(kit.LabelledBox("mark:file", u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, file).Layout)),
		)
	}
	children = append(children,
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &f.patterns, "mark:patterns", "Review Patterns…")
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) markEffect(f *markForm) string {
	c, _, ok := f.chosen()
	if !ok {
		return "The pattern is saved in the space's review settings; the trees follow at once."
	}
	p, _ := u.currentPreview(f)
	if !f.on {
		stays := false
		for _, r := range p.rows {
			if r.here && !r.changes && len(f.started) == 1 && r.path == f.started[0] {
				stays = true
			}
		}
		switch {
		case stays:
			return "This file stays generated, so pick \"Only this file\" to review it."
		case c.op == core.ReviewDisablePattern:
			return "The pattern stays in Space Settings › Review, switched off; it can be switched on there."
		case c.op == core.ReviewRemovePattern && c.project:
			return "The pattern is removed from .bento/space.yml, which is committed."
		case c.op == core.ReviewRemovePattern:
			return "The pattern is removed from .bento/space.local.yml."
		}
		return "An exception keeps every rule away from the file; Space Settings lists it as \"Always review\"."
	}
	set := f.cfg.Rule(f.target())
	n := p.hereChanging
	switch set.Effect {
	case review.EffectLower:
		return fmt.Sprintf("%s of this change %s.", kit.Plural(n, "file", "files"), map[bool]string{true: "loses points", false: "lose points"}[n == 1])
	case review.EffectOff:
		return "No file of this change moves: the rule is off."
	}
	return fmt.Sprintf("%s of this change %s into No review needed.", kit.Plural(n, "file", "files"), map[bool]string{true: "folds", false: "fold"}[n == 1])
}
