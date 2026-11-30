package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type issuePicker struct {
	field  core.IssueActionKind
	repo   string
	site   string
	search widget.Editor
	ticks  map[string]*widget.Bool
	had    []string
	list   widget.List
}

func newIssuePicker(field core.IssueActionKind, repo string, has []string) *issuePicker {
	p := &issuePicker{field: field, repo: repo, ticks: map[string]*widget.Bool{}, had: slices.Clone(has)}
	p.search.SingleLine = true
	p.list.Axis = layout.Vertical
	for _, h := range has {
		p.ticks[h] = &widget.Bool{Value: true}
	}
	return p
}

type pickerOption struct {
	value  string
	colour string
}

const noMilestone = "No milestone"

func (p *issuePicker) options(ch forge.RepoChoices) []pickerOption {
	var all []pickerOption
	switch p.field {
	case core.IssueLabels:
		for _, l := range ch.Labels {
			all = append(all, pickerOption{value: l.Name, colour: l.Color})
		}
	case core.IssueAssignees:
		for _, x := range ch.People {
			all = append(all, pickerOption{value: x})
		}
	case core.IssueMilestone:
		all = append(all, pickerOption{value: noMilestone})
		for _, m := range ch.Milestones {
			all = append(all, pickerOption{value: m.Title})
		}
	}
	slices.SortStableFunc(all, func(a, b pickerOption) int {
		ai, bi := slices.Contains(p.had, a.value), slices.Contains(p.had, b.value)
		switch {
		case ai && !bi:
			return -1
		case bi && !ai:
			return 1
		}
		return 0
	})
	return all
}

func (p *issuePicker) tick(v string) *widget.Bool {
	b, ok := p.ticks[v]
	if !ok {
		b = &widget.Bool{}
		p.ticks[v] = b
	}
	return b
}

func (p *issuePicker) picked(opts []pickerOption) []string {
	var out []string
	for _, o := range opts {
		if b, ok := p.ticks[o.value]; ok && b.Value && o.value != noMilestone {
			out = append(out, o.value)
		}
	}
	return out
}

func (p *issuePicker) update(gtx layout.Context, opts []pickerOption) {
	for _, o := range opts {
		b := p.tick(o.value)
		if b.Update(gtx) && p.field == core.IssueMilestone && b.Value {
			for v, other := range p.ticks {
				if v != o.value {
					other.Value = false
				}
			}
		}
	}
}

func (p *issuePicker) noun() string {
	switch p.field {
	case core.IssueLabels:
		return "labels"
	case core.IssueAssignees:
		return "people who can be assigned"
	}
	return "open milestones"
}

func (u *UI) issuePickerBody(gtx layout.Context, p *issuePicker) layout.Dimensions {
	var ch forge.RepoChoices
	state := "not signed in to " + cmp.Or(p.site, "GitHub")
	if u.pulls != nil {
		ch, state = u.pulls.RepoChoices(p.repo)
	}
	opts := p.options(ch)
	p.update(gtx, opts)
	q := strings.ToLower(strings.TrimSpace(p.search.Text()))
	var shown []pickerOption
	for _, o := range opts {
		if q == "" || strings.Contains(strings.ToLower(o.value), q) {
			shown = append(shown, o)
		}
	}
	id := "picker-" + string(p.field)
	say := func(text string, ink kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 0
			return layout.Inset{Top: 8}.Layout(gtx, kit.LabelledBox(id+":say", l.Layout))
		})
	}
	children := []layout.FlexChild{layout.Rigid(u.Field("field:"+id+"-search", "", &p.search, "Filter "+p.noun(), false))}
	switch {
	case state == "reading":
		children = append(children, say("Reading "+p.repo+"'s "+p.noun()+"…", theme.TextDim))
	case state != "":
		children = append(children, say(uiview.UpperFirst(state)+".", theme.Danger))
	case len(opts) == 0 || p.field == core.IssueMilestone && len(opts) == 1:
		children = append(children, say(p.repo+" has no "+p.noun()+" on "+cmp.Or(p.site, "GitHub")+".", theme.TextDim))
	case len(shown) == 0:
		children = append(children, say("Nothing matches.", theme.TextDim))
	}
	children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(300))
		return kit.LayoutList(gtx, &p.list.List, len(shown), func(gtx layout.Context, i int) layout.Dimensions {
			o := shown[i]
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Checkbox("checkbox:"+id+":"+o.value, p.tick(o.value), o.value)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if o.colour == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							s := gtx.Dp(10)
							kit.FillRoundRect(gtx, image.Pt(s, s), uiview.HexColour(o.colour), s/2)
							return layout.Dimensions{Size: image.Pt(s, s)}
						})
					}),
				)
			})
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

type pickerForm struct {
	spec uiview.PickerSpec
	p    *issuePicker
}

func (u *UI) OpenPicker(spec uiview.PickerSpec) {
	has := spec.Has
	if spec.Field == core.IssueMilestone && len(has) == 0 {
		has = []string{noMilestone}
	}
	f := &pickerForm{spec: spec, p: newIssuePicker(spec.Field, spec.Repo, has)}
	f.p.site = u.WordsOf(spec.WorktreeID).Site
	u.dialog = &dialogState{kind: uiview.DialogPicker, pick: f}
}

func (u *UI) pickerAction(f *pickerForm) (core.IssueAction, bool) {
	var ch forge.RepoChoices
	if u.pulls != nil {
		ch, _ = u.pulls.RepoChoices(f.spec.Repo)
	}
	picked := f.p.picked(f.p.options(ch))
	s := f.spec
	act := core.IssueAction{SpaceID: s.SpaceID, WorktreeID: s.WorktreeID, Repo: s.Repo, Number: s.Number, Kind: s.Field, Link: s.Link}
	if s.Field == core.IssueMilestone {
		was := ""
		if len(s.Has) > 0 {
			was = s.Has[0]
		}
		now := ""
		if len(picked) > 0 {
			now = picked[0]
		}
		if now == was {
			return act, false
		}
		if now != "" {
			n, ok := forge.MilestoneNumber(ch.Milestones, now)
			if !ok {
				return act, false
			}
			act.Milestone, act.MilestoneTitle = n, now
		}
		return act, true
	}
	for _, x := range picked {
		if !slices.Contains(s.Has, x) {
			act.Add = append(act.Add, x)
		}
	}
	for _, x := range s.Has {
		if !slices.Contains(picked, x) {
			act.Remove = append(act.Remove, x)
		}
	}
	return act, len(act.Add)+len(act.Remove) > 0
}

func pickerTitle(f *pickerForm) string {
	name := map[core.IssueActionKind]string{core.IssueLabels: "Labels", core.IssueAssignees: "Assignees", core.IssueMilestone: "Milestone"}[f.spec.Field]
	return fmt.Sprintf("%s of #%d", name, f.spec.Number)
}

func (u *UI) submitPicker() bool {
	act, ok := u.pickerAction(u.dialog.pick)
	if !ok {
		return true
	}
	u.sink.Push(act)
	return true
}

type newIssueForm struct {
	space    core.ID
	wt       core.ID
	repo     string
	title    widget.Editor
	body     widget.Editor
	preview  uiview.WritePreview
	pickers  [3]*issuePicker
	choose   [3]widget.Clickable
	done     widget.Clickable
	choosing *issuePicker
	run      uiview.ActionRun
}

func (u *UI) OpenNewIssue(wt core.Worktree) {
	for _, sp := range u.state.Spaces {
		if sp.NoGit && slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == wt.ID }) {
			u.sayNoGit(sp)
			return
		}
	}
	repo := ""
	if u.pulls != nil {
		if list, ok := u.pulls.PullRequests(wt.ID); ok && list.Repo.Owner != "" {
			repo = list.Repo.String()
		}
	}
	if repo == "" {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "New Issue", Body: "bento hasn't read the space's repository on " + u.WordsOf(wt.ID).Site + " yet: sign in in the Pull Requests panel, or wait for its list"}})
		return
	}
	space := core.ID("")
	for _, sp := range u.state.Spaces {
		if slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == wt.ID }) {
			space = sp.ID
		}
	}
	f := &newIssueForm{space: space, wt: wt.ID, repo: repo}
	f.title.SingleLine, f.title.Submit = true, true
	for i, field := range []core.IssueActionKind{core.IssueLabels, core.IssueAssignees, core.IssueMilestone} {
		has := []string(nil)
		if field == core.IssueMilestone {
			has = []string{noMilestone}
		}
		f.pickers[i] = newIssuePicker(field, repo, has)
		f.pickers[i].site = u.WordsOf(wt.ID).Site
	}
	u.dialog = &dialogState{kind: uiview.DialogNewIssue, target: wt.ID, ni: f}
}

func (u *UI) newIssueCreate(f *newIssueForm) core.IssueCreate {
	var ch forge.RepoChoices
	if u.pulls != nil {
		ch, _ = u.pulls.RepoChoices(f.repo)
	}
	c := core.IssueCreate{SpaceID: f.space, WorktreeID: f.wt, Repo: f.repo, Title: strings.TrimSpace(f.title.Text()), Body: f.body.Text()}
	c.Labels = f.pickers[0].picked(f.pickers[0].options(ch))
	c.Assignees = f.pickers[1].picked(f.pickers[1].options(ch))
	if m := f.pickers[2].picked(f.pickers[2].options(ch)); len(m) > 0 {
		c.Milestone, _ = forge.MilestoneNumber(ch.Milestones, m[0])
	}
	return c
}

func newIssueWhy(f *newIssueForm) string {
	if f.choosing != nil {
		return "press Done first"
	}
	if strings.TrimSpace(f.title.Text()) == "" {
		return "write the title"
	}
	return ""
}

func (u *UI) updateNewIssue(gtx layout.Context, d *dialogState) {
	f := d.ni
	if _, done, ok := f.run.Poll(u, gtx); done && ok {
		u.CloseDialog()
		return
	}
	for i := range f.choose {
		if f.choose[i].Clicked(gtx) {
			f.choosing = f.pickers[i]
		}
	}
	if f.done.Clicked(gtx) {
		f.choosing = nil
	}
	for {
		ev, ok := f.title.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			gtx.Execute(key.FocusCmd{Tag: &f.body})
		}
	}
	if sent, _ := uiview.SubmitChord(gtx, &f.body); sent {
		u.submitDialog()
	}
}

func (u *UI) submitNewIssue() bool {
	f := u.dialog.ni
	if f.run.Active || newIssueWhy(f) != "" {
		return false
	}
	f.run.StartAt(u, u.now, u.newIssueCreate(f))
	return false
}

func (f *newIssueForm) targets() []event.Tag {
	if f.choosing != nil {
		return []event.Tag{&f.choosing.search, &f.done}
	}
	return []event.Tag{&f.title, &f.body, &f.choose[0], &f.choose[1], &f.choose[2]}
}

func (u *UI) newIssueBody(gtx layout.Context) layout.Dimensions {
	f := u.dialog.ni
	if p := f.choosing; p != nil {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, map[core.IssueActionKind]string{core.IssueLabels: "Labels", core.IssueAssignees: "Assignees", core.IssueMilestone: "Milestone"}[p.field]).Layout),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.issuePickerBody(gtx, p) }),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &f.done, "btn:new-issue-picker-done", "Done", false)
				}))
			}),
		)
	}
	var ch forge.RepoChoices
	if u.pulls != nil {
		ch, _ = u.pulls.RepoChoices(f.repo)
	}
	row := func(i int, name string) layout.FlexChild {
		p := f.pickers[i]
		val := strings.Join(p.picked(p.options(ch)), ", ")
		if val == "" {
			val = map[int]string{0: "None", 1: "Nobody", 2: noMilestone}[i]
		}
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(90)
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
					}),
					layout.Flexed(1, u.Area("new-issue:"+strings.ToLower(name), u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, val).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.choose[i], "new-issue:choose-"+strings.ToLower(name), "Choose…")
					}),
				)
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Field("field:new-issue-title", "Title", &f.title, "Title", false)),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return writeOrPreview(u, gtx, "new-issue-body", &f.preview, f.body.Text(), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(120)
				gtx.Constraints.Max.Y = gtx.Dp(260)
				return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					u.TextField(&f.body, uiview.AreaPane)
					es := u.Editor(&f.body, "Describe the issue (Markdown)")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:new-issue-body", es.Layout)(gtx)
				})
			})
		}),
		kit.Vspace(6),
		row(0, "Labels"),
		row(1, "Assignees"),
		row(2, "Milestone"),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Opens on "+u.WordsOf(f.wt).Site+" in "+f.repo+", as you.")
			return layout.Inset{Top: 10}.Layout(gtx, kit.LabelledBox("new-issue:note", l.Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.Refusal(gtx, "new-issue", &f.run) })
		}),
	)
}

func writeOrPreview(u *UI, gtx layout.Context, id string, wp *uiview.WritePreview, text string, field layout.Widget) layout.Dimensions {
	return u.CodeView.WriteOrPreview(gtx, id, wp, text, field, func(link string) { u.pulls.OpenURL(link) })
}
