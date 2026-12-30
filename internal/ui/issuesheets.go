package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type issuePicker struct {
	field    core.IssueActionKind
	repo     string
	site     string
	search   widget.Editor
	ticks    map[string]*widget.Bool
	had      []string
	list     widget.List
	at, over int
	q        string
	long     bool
	keys     bool
	wants    bool
	chose    bool
}

func newIssuePicker(field core.IssueActionKind, repo string, has []string) *issuePicker {
	p := &issuePicker{field: field, repo: repo, ticks: map[string]*widget.Bool{}, had: slices.Clone(has), wants: true}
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
	about  string
}

const noMilestone = "No milestone"

func (p *issuePicker) options(ch forge.RepoChoices) []pickerOption {
	var all []pickerOption
	switch p.field {
	case core.IssueLabels:
		for _, l := range ch.Labels {
			all = append(all, pickerOption{value: l.Name, colour: l.Color, about: l.Description})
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

func (p *issuePicker) pick(o pickerOption) {
	b := p.tick(o.value)
	p.chose = true
	if p.field != core.IssueMilestone {
		b.Value = !b.Value
		return
	}
	for _, other := range p.ticks {
		other.Value = false
	}
	b.Value = true
}

func (p *issuePicker) tag() event.Tag {
	if p.long {
		return &p.search
	}
	return &p.keys
}

func (p *issuePicker) update(gtx layout.Context, shown []pickerOption) {
	for _, o := range shown {
		b := p.tick(o.value)
		if was := b.Value; b.Update(gtx) {
			b.Value = was
			p.pick(o)
			p.wants = true
		}
	}
	tag := p.tag()
	filters := []event.Filter{
		key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow},
		key.Filter{Focus: tag, Name: key.NameReturn}, key.Filter{Focus: tag, Name: key.NameEnter},
	}
	if !p.long {
		filters = append(filters, key.FocusFilter{Target: tag}, key.Filter{Focus: tag, Name: key.NameSpace})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || len(shown) == 0 {
			continue
		}
		switch e.Name {
		case key.NameUpArrow:
			p.at = max(p.at-1, 0)
		case key.NameDownArrow:
			p.at = min(p.at+1, len(shown)-1)
		default:
			p.pick(shown[p.at])
		}
		kit.ShowRow(&p.list.List, p.at, gtx.Dp(pickerHeight(len(shown))))
	}
}

func (p *issuePicker) matching(opts []pickerOption) []pickerOption {
	q := strings.ToLower(strings.TrimSpace(p.search.Text()))
	if q != p.q {
		p.q, p.at, p.over, p.list.Position = q, 0, 0, layout.Position{}
	}
	shown := opts
	if q != "" {
		shown = nil
		for _, o := range opts {
			if strings.Contains(strings.ToLower(o.value), q) {
				shown = append(shown, o)
			}
		}
	}
	p.at = min(p.at, max(len(shown)-1, 0))
	return shown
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

const (
	pickerRow  unit.Dp = 30
	pickerRows         = 10
	pickerSide unit.Dp = 12
)

func pickerHeight(n int) unit.Dp {
	if n > pickerRows {
		return pickerRow*pickerRows - pickerRow/2
	}
	return pickerRow * unit.Dp(n)
}

func (u *UI) issuePickerBody(gtx layout.Context, p *issuePicker, card bool) layout.Dimensions {
	var ch forge.RepoChoices
	state := "not signed in to " + cmp.Or(p.site, "GitHub")
	if u.pulls != nil {
		ch, state = u.pulls.RepoChoices(p.repo)
	}
	opts := p.options(ch)
	if long := len(opts) > pickerRows; long != p.long {
		p.wants = p.wants || gtx.Source.Focused(p.tag())
		p.long = long
	}
	shown := p.matching(opts)
	p.update(gtx, shown)
	if p.wants {
		p.wants = false
		gtx.Execute(key.FocusCmd{Tag: p.tag()})
	}
	id := "picker-" + string(p.field)
	say, ink := "", theme.TextDim
	switch {
	case state == "reading":
		say = "Reading " + p.repo + "'s " + p.noun() + "…"
	case state != "":
		say, ink = uiview.UpperFirst(state)+".", theme.Danger
	case len(opts) == 0 || p.field == core.IssueMilestone && len(opts) == 1:
		say = p.repo + " has no " + p.noun() + " on " + cmp.Or(p.site, "GitHub") + "."
	case len(shown) == 0:
		say = "Nothing matches."
	}
	if !p.long {
		event.Op(gtx.Ops, &p.keys)
	}
	rows := func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		if say != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8, Left: pickerSide, Right: pickerSide}.Layout(gtx, kit.LabelledBox(id+":say", u.NoteColour(say, ink)))
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(shown) == 0 {
				return layout.Dimensions{}
			}
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(pickerHeight(len(shown))))
			return kit.LayoutList(gtx, &p.list.List, len(shown), func(gtx layout.Context, i int) layout.Dimensions {
				return u.pickerRow(gtx, p, "checkbox:"+id+":"+shown[i].value, shown[i], i, card)
			})
		}))
		return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if card {
		on := rows
		rows = func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, groupGround, func(gtx layout.Context) layout.Dimensions { return on(kit.OnSurface(gtx)) })
		}
	}
	if !p.long {
		return rows(gtx)
	}
	in := layout.Inset{Top: 8, Left: 8, Right: 8, Bottom: 3}
	if card {
		in = layout.Inset{Bottom: 8}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.UIField(gtx, "field:"+id+"-search", &p.search, "Filter "+p.noun())
			})
		}),
		layout.Rigid(rows),
	)
}

func groupGround(gtx layout.Context) layout.Dimensions {
	kit.GroupFace(gtx, gtx.Constraints.Min)
	return layout.Dimensions{Size: gtx.Constraints.Min}
}

func (u *UI) pickerRow(gtx layout.Context, p *issuePicker, id string, o pickerOption, i int, card bool) layout.Dimensions {
	b := p.tick(o.value)
	switch over := b.Hovered(); {
	case over && p.over != i+1:
		p.at, p.over = i, i+1
	case !over && p.over == i+1:
		p.over = 0
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(pickerRow)))
	return b.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		if i == p.at {
			keyed := gtx.Source.Focused(p.tag())
			lit := kit.ChosenFill(theme.Popup, keyed)
			if card {
				lit = kit.GroupChosenFill(keyed)
			}
			kit.RowFace(gtx, size, lit)
		}
		layout.Inset{Left: pickerSide, Right: pickerSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			var parts [6]layout.FlexChild
			row := parts[:0]
			if o.colour != "" {
				row = append(row, layout.Rigid(u.labelDot(o.colour)), kit.Hspace(8))
			}
			row = append(row,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					return u.pickerWords(gtx, o)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !b.Value {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(theme.IconInline), 0)}
					}
					return kit.LabelledBox(id+":on", func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Tick, theme.IconInline, theme.Text)
					})(gtx)
				}),
			)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		})
		return layout.Dimensions{Size: size}
	}))
}

func (u *UI) pickerWords(gtx layout.Context, o pickerOption) layout.Dimensions {
	name := u.Label(theme.FontUI, theme.TextSize, theme.Text, o.value)
	name.MaxLines = 1
	if o.about == "" {
		return name.Layout(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(name.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if gtx.Constraints.Max.X < gtx.Dp(40) {
				return layout.Dimensions{}
			}
			about := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, o.about)
			about.MaxLines = 1
			return layout.Inset{Left: theme.Pad}.Layout(gtx, about.Layout)
		}),
	)
}

func (u *UI) labelDot(colour string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		s := gtx.Dp(10)
		kit.FillRoundRect(gtx, image.Pt(s, s), uiview.HexColour(colour), s/2)
		edge := theme.Text
		edge.A = 0x30
		u.Strokes.Rrect(gtx, image.Rectangle{Max: image.Pt(s, s)}, s/2, 1, edge)
		return layout.Dimensions{Size: image.Pt(s, s)}
	}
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

const newIssueWidth unit.Dp = 520

type newIssueForm struct {
	space    core.ID
	wt       core.ID
	repo     string
	title    widget.Editor
	body     widget.Editor
	preview  uiview.WritePreview
	pickers  [3]*issuePicker
	choose   [3]widget.Clickable
	choosing *issuePicker
	dismiss  bool
	back     *widget.Clickable
	run      uiview.ActionRun
}

func (u *UI) issueRepo(wt core.ID) string {
	if u.pulls != nil {
		if list, ok := u.pulls.PullRequests(wt); ok && list.Repo.Owner != "" {
			return list.Repo.String()
		}
	}
	return ""
}

func (u *UI) issueNotRead(wt core.ID) core.Notice {
	return core.Notice{Title: "New Issue", Body: u.RepoNotRead(wt)}
}

func (u *UI) OpenNewIssue(wt core.Worktree) {
	for _, sp := range u.state.Spaces {
		if sp.NoGit && slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == wt.ID }) {
			u.sayNoGit(sp)
			return
		}
	}
	repo := u.issueRepo(wt.ID)
	if repo == "" {
		u.sink.Push(core.AddNotice{Notice: u.issueNotRead(wt.ID)})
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
			was := f.choosing
			if f.closeChoosing(); was != f.pickers[i] {
				f.choosing, f.back = f.pickers[i], &f.choose[i]
				f.choosing.wants, f.choosing.chose, f.choosing.at = true, false, 0
			}
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.dismiss, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			f.closeChoosing()
		}
	}
	if p := f.choosing; p != nil && p.field == core.IssueMilestone && p.chose {
		f.closeChoosing()
	}
	if f.choosing == nil && f.back != nil {
		gtx.Execute(key.FocusCmd{Tag: f.back})
		f.back = nil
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

func (f *newIssueForm) closeChoosing() bool {
	if f == nil || f.choosing == nil {
		return false
	}
	f.choosing.search.SetText("")
	f.choosing = nil
	return true
}

func (f *newIssueForm) targets() []event.Tag {
	if f.choosing != nil {
		return []event.Tag{f.choosing.tag()}
	}
	return []event.Tag{&f.title, &f.body, &f.choose[0], &f.choose[1], &f.choose[2]}
}

func (u *UI) newIssueBody(gtx layout.Context) layout.Dimensions {
	f := u.dialog.ni
	var ch forge.RepoChoices
	if u.pulls != nil {
		ch, _ = u.pulls.RepoChoices(f.repo)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.UIField(gtx, "field:new-issue-title", &f.title, "Title")
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return writeOrPreview(u, gtx, "new-issue-body", &f.preview, f.body.Text(), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(120)
				gtx.Constraints.Max.Y = gtx.Dp(260)
				edge := theme.BorderLight
				if gtx.Source.Focused(&f.body) {
					edge = theme.Accent
				}
				return u.AreaWell(gtx, edge, func(gtx layout.Context) layout.Dimensions {
					u.TextField(&f.body, uiview.AreaPane)
					es := u.Editor(&f.body, "Describe it")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					es.LineHeightScale = theme.Leading
					return u.Area("field:new-issue-body", es.Layout)(gtx)
				})
			})
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, groupGround, func(gtx layout.Context) layout.Dimensions {
				gtx = kit.OnSurface(gtx)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.newIssueRow(gtx, f, ch, 0, "Labels", "None") }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.newIssueRow(gtx, f, ch, 1, "Assignees", "Nobody") }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.newIssueRow(gtx, f, ch, 2, "Milestone", "None") }),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.Refusal(gtx, "new-issue", &f.run) })
		}),
	)
}

const (
	propertyRow  unit.Dp = 36
	propertyName unit.Dp = 110
	propertySide unit.Dp = 14
	pickerWidth  unit.Dp = 320
)

func (u *UI) newIssueRow(gtx layout.Context, f *newIssueForm, ch forge.RepoChoices, i int, name, none string) layout.Dimensions {
	p := f.pickers[i]
	opts := p.options(ch)
	id := strings.ToLower(name)
	var picked []uiview.FlowItem
	for _, v := range p.picked(opts) {
		value := u.Label(theme.FontUI, theme.TextSize, theme.Text, v)
		value.MaxLines = 1
		face := layout.Widget(value.Layout)
		if at := slices.IndexFunc(opts, func(o pickerOption) bool { return o.value == v }); at >= 0 && opts[at].colour != "" {
			face = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.labelDot(opts[at].colour)), kit.Hspace(6), layout.Rigid(value.Layout))
			}
		}
		picked = append(picked, uiview.FlowItem{W: face})
	}
	c, row := &f.choose[i], "new-issue:choose-"+id
	open := f.choosing == p
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(propertyRow))
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: propertySide, Right: pickerSide, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(propertyName)
				return u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout(gtx)
			}),
			layout.Flexed(1, u.Area("new-issue:"+id, func(gtx layout.Context) layout.Dimensions {
				width := gtx.Constraints.Max.X
				gtx.Constraints.Min = image.Point{}
				rec := op.Record(gtx.Ops)
				var dims layout.Dimensions
				if len(picked) == 0 {
					dims = u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, none).Layout(gtx)
				} else {
					dims = uiview.Flow(gtx, gtx.Dp(14), gtx.Dp(5), false, picked)
				}
				value := rec.Stop()
				at := op.Offset(image.Pt(max(0, width-dims.Size.X), 0)).Push(gtx.Ops)
				value.Add(gtx.Ops)
				at.Pop()
				dims.Size.X = width
				return dims
			})),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Dropdown, theme.IconInline, theme.TextDim)
				})
			}),
		)
	})
	words := m.Stop()
	size := image.Pt(gtx.Constraints.Max.X, max(dims.Size.Y, gtx.Dp(propertyRow)))
	gtx.Constraints = layout.Exact(size)
	u.Ringed(gtx, c, gtx.Dp(theme.RadiusGroup), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, u.Area(row, func(gtx layout.Context) layout.Dimensions {
			if held := open || u.Held(c, row); held || c.Hovered() && f.choosing == nil {
				kit.GroupRowFace(gtx, size, kit.GroupRowOver(held))
			}
			words.Add(gtx.Ops)
			return layout.Dimensions{Size: size}
		}))
	})
	if open {
		u.dropPicker(gtx, f, p)
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) dropPicker(gtx layout.Context, f *newIssueForm, p *issuePicker) {
	m := op.Record(gtx.Ops)
	far := 1 << 20
	st := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &f.dismiss)
	st.Pop()
	kit.Defer(gtx, m.Stop())

	m = op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(pickerWidth), 0), Max: image.Pt(gtx.Dp(pickerWidth), gtx.Dp(pickerRow*pickerRows+60))}
	dims := u.Surface(g, surfaceList(), u.Area("new-issue:picker", func(gtx layout.Context) layout.Dimensions {
		return u.issuePickerBody(gtx, p, false)
	}))
	panel := m.Stop()
	m = op.Record(gtx.Ops)
	at := op.Offset(image.Pt(max(0, gtx.Constraints.Max.X-dims.Size.X), -dims.Size.Y-gtx.Dp(2))).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	at.Pop()
	kit.Defer(gtx, m.Stop())
}

func writeOrPreview(u *UI, gtx layout.Context, id string, wp *uiview.WritePreview, text string, field layout.Widget) layout.Dimensions {
	return u.CodeView.WriteOrPreview(gtx, id, wp, text, field, func(link string) { u.pulls.OpenURL(link) })
}
