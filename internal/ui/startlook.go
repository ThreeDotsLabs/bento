package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var fontMonoValue = font.Font{Typeface: theme.FontMono.Typeface, Weight: font.Medium}

func (u *UI) lookWords(text string, mono, off bool) layout.Widget {
	f, size, ink := theme.FontUIMedium, theme.TextSize, theme.Text
	if mono {
		f, size = fontMonoValue, theme.TextSizeMono
	}
	if off {
		ink = theme.TextFaint
	}
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(f, size, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *UI) lookProse(text string, ink kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func lookClickOf(r *uiview.ApprovalRow, param string) *widget.Clickable {
	if r.Texts == nil {
		r.Texts = map[string]*widget.Clickable{}
	}
	c, ok := r.Texts[param]
	if !ok {
		c = &widget.Clickable{}
		r.Texts[param] = c
	}
	return c
}

func (u *UI) lookEditing(gtx layout.Context, r *uiview.ApprovalRow, param string, c *widget.Clickable, ed *widget.Editor, editable bool) bool {
	if editable && c != nil && c.Clicked(gtx) {
		r.EditKey, r.EditFocused, r.EditAsked = param, false, false
		ed.SetCaret(ed.Len(), ed.Len())
		gtx.Execute(key.FocusCmd{Tag: ed})
	}
	if r.EditKey != param || !editable {
		return false
	}
	focused := gtx.Focused(ed)
	switch {
	case r.EditFocused && !focused:
		r.EditKey, r.EditFocused = "", false
		return false
	case focused:
		r.EditFocused = true
	case !r.EditAsked:
		r.EditAsked = true
		gtx.Execute(key.FocusCmd{Tag: ed})
	}
	return true
}

func (u *UI) lookEdit(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, param, id string, multi, mono bool, words layout.Widget) layout.Dimensions {
	ed, editable := u.FieldOf(card, it, r, param, multi)
	editable = editable && !it.Off
	c := lookClickOf(r, param)
	if u.lookEditing(gtx, r, param, c, ed, editable) {
		return u.lookField(gtx, id, ed, multi, mono)
	}
	if !editable {
		return u.Area(id, words)(gtx)
	}
	return u.RingedLine(gtx, c, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorText.Add(gtx.Ops)
			return words(gtx)
		}))
	})
}

func (u *UI) lookField(gtx layout.Context, id string, ed *widget.Editor, multi, mono bool) layout.Dimensions {
	u.TextField(ed, uiview.AreaConcierge)
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	face, size := theme.FontUI, theme.TextSizeNote
	if mono {
		face, size = theme.FontMono, theme.TextSizeMono
	}
	editor := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = face, size, theme.Text, theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	}
	if !multi {
		return u.InputBox(gtx, border, editor)
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(200))
	return u.BoxPadded(gtx, border, theme.Bg, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(36)
		return editor(gtx)
	})
}

func (u *UI) lookMenuValue(gtx layout.Context, m *menus.Menu, id string, words layout.Widget, build func() []menus.MenuItem) layout.Dimensions {
	m.Area.Activation = pointer.ButtonPrimary
	width := gtx.Constraints.Max.X
	trigger := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return kit.ValueFace(gtx, &m.Over, m.IsOpen(), words)
		})(gtx)
	}
	return m.LayoutLazy(u.MenusOf(), gtx, trigger, build)
}

func (u *UI) cautionTop(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Caution(gtx, id, kit.CautionSizeSmall)
			})
		}),
		layout.Flexed(1, w),
	)
}

func (u *UI) lookPart(gtx layout.Context, kindW int, id, kind string, off bool, content layout.Widget) layout.Dimensions {
	ink := theme.TextDim
	if off {
		ink = theme.TextFaint
	}
	return layout.Inset{Bottom: 6}.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = kindW, kindW
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, kind)
				l.MaxLines = 2
				return layout.Inset{Top: 1}.Layout(gtx, l.Layout)
			}),
			layout.Rigid(layout.Spacer{Width: asksheet.KindGap}.Layout),
			layout.Flexed(1, content),
		)
	}))
}

func shownOptions(it core.ApprovalItem) []core.UseOption {
	options := shipview.UseOptions(it)
	for i := range options {
		options[i] = it.OptionShown(options[i])
	}
	return options
}

func useLook(u *UI, x *uiview.RowView) lookParts {
	it := x.It
	if core.ProposesSpace(it) {
		return u.spaceLook(it)
	}
	title, detail := u.state.UseWords(it)
	value := stripWord(title, "Use space")
	if o, ok := it.PickedOption(); ok {
		value = it.OptionShown(o).Label
		if detail == "" {
			detail = it.OptionShown(o).Reason
		}
	}
	if it.Param(core.UseParamPick) == "" && it.Param(core.UseParamOptions) != "" {
		value = "nothing picked yet: pick where the work happens"
	}
	switch pick, _ := core.ParseUsePick(it.Param(core.UseParamPick)); {
	case pick.Folder != "":
		if runs := u.useRuns(it); len(runs) > 0 {
			detail = joinDot(detail, runs[0].Text)
			for _, l := range runs[1:] {
				if l.Id == "file" {
					detail = joinDot(detail, l.Text)
				}
			}
		}
	case pick.Clone:
		detail = joinDot(detail, "its scripts ask before they first run on your Mac")
		detail = joinDot(detail, "space.yml "+core.CloneWaitsWords)
	}
	if pick, _ := core.ParseUsePick(it.Param(core.UseParamPick)); pick.Clone || pick.Folder != "" {
		if seen := u.state.NewSpaceSeenBy(useNewName(it)); seen != "" {
			detail = joinDot(detail, seen)
		}
	}
	return lookParts{value: value, sub: detail}
}

func joinDot(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " · " + b
}

func (u *UI) spaceLook(it core.ApprovalItem) lookParts {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	folder := uiview.TildeUI(u.Home(), kit.CmpOr(it.Param(core.UseParamPath), pick.Folder))
	p := lookParts{value: folder, mono: monoValue(folder)}
	if name := it.Param(core.UseParamName); name != "" && name != filepath.Base(folder) {
		p.aside = "as " + name
	}
	if pick.Clone {
		p.aside = "a clone of " + it.Param(core.UseParamRepo) + ", made on Approve"
	}
	runs, _ := core.SandboxOfRuns(it.Param(core.UseParamRuns))
	how := "Docker"
	for _, pr := range sandbox.Presets {
		if pr.Type == runs {
			how = pr.Name()
		}
	}
	if runs == core.SandboxNone {
		how, p.caution = "No sandbox: its agents read your whole home folder", true
	}
	p.sub = joinDot(how, it.Param(core.UseParamAccount))
	if pick.Clone {
		p.sub = joinDot(p.sub, "space.yml "+core.CloneWaitsWords)
	} else if f, ok := it.NewSpaceFactsIn(); ok && f.WaitsWords() != "" {
		p.sub = joinDot(p.sub, f.WaitsWords())
	}
	return p
}

func (u *UI) useRowByKind(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	if !card.Open() || !u.CardWidgets(card.ID).Look {
		return u.UseOnCard(gtx, card, it, large)
	}
	cw := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	prefix := "card:" + string(card.Caller)
	id := prefix + ":row:" + string(it.ID)
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large, KindW: cw.LookKindW}
	r.Look = asksheet.Row{ID: string(it.ID), Kind: core.ItemWord(it), Faint: it.Off, Facts: r.Look.Facts[:0]}
	row := &r.Look
	if cw.LookTicks {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	p := useLook(u, &r.View)
	row.Value, row.Mono, row.Aside, row.Sub, row.Caution = p.value, p.mono, p.aside, p.sub, p.caution
	if core.ProposesSpace(it) {
		row.Kind = "Space"
		if settings := core.NewSpaceSettings(it); len(settings) > 0 {
			row.Below = func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(settings))
				for _, ch := range settings {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						f := asksheet.Fact{Kind: ch.Label, Value: uiview.ListWords(kit.CmpOr(ch.ValueLabel, ch.Value)), Caution: ch.Looser()}
						return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return asksheet.DrawFact(u.MenusOf(), gtx, &f, id+":setting:"+ch.Key, it.Off, cw.LookKindW)
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}
		}
		return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
	}
	u.useValueField(row, card, it, r, id, id+":value", nil)
	if path := strings.TrimSpace(it.Param(core.UseParamPath)); card.Open() && path != "" && strings.HasPrefix(it.Problem, path+" exists") {
		row.Facts = append(row.Facts, asksheet.Fact{ID: "path-problem", Kind: "Can't yet", Value: uiview.UpperFirst(it.Problem), Lost: true})
	}
	return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
}

func (u *UI) useValueField(row *asksheet.Row, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id, valueID string, s *shipview.StartSheetState) {
	options := shownOptions(it)
	editable := card.Open() && hasString(it.Editable, core.UseParamPick) && !it.Off
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	value := row.Value
	words := u.lookWords(value, row.Mono, it.Off)
	if it.Param(core.UseParamPick) == "" {
		words = u.lookProse(value, theme.TextDim)
	}
	row.Field = func(gtx layout.Context) layout.Dimensions {
		if pick.Clone && r.EditKey == core.UseParamPath {
			return u.lookEdit(gtx, card, it, r, core.UseParamPath, id+":"+core.UseParamPath, false, true, words)
		}
		if !editable || len(options) == 0 && s == nil {
			return u.Area(valueID, words)(gtx)
		}
		return u.lookMenuValue(gtx, &r.Pick, valueID, words, func() []menus.MenuItem {
			return u.useMenu(card, it, r, id, s, options)
		})
	}
}

func (u *UI) useMenu(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, s *shipview.StartSheetState, options []core.UseOption) []menus.MenuItem {
	picked := it.Param(core.UseParamPick)
	items := make([]menus.MenuItem, 0, len(options)+2)
	for _, o := range options {
		items = append(items, menus.MenuItem{Id: id + ":pick:" + o.Pick, Label: middleCut(o.Label, 72), Line: o.Reason, Radio: true, Ticked: o.Pick == picked, Action: func() {
			if !card.Open() || o.Pick == picked {
				return
			}
			if s != nil {
				s.Choosing = false
			}
			if o.Pick == "clone" && o.Path != "" {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.UseParamPath, Value: o.Path})
			}
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.UseParamPick, Value: o.Pick})
		}})
	}
	if s != nil {
		items = append(items, menus.MenuItem{Id: id + ":pick:folder", Label: "Choose a Folder…", Line: "a folder you choose, added as a space", Action: func() {
			s.Choosing = true
			r.EditKey, r.EditFocused, r.EditAsked = "folder", false, false
		}})
	}
	if pick, _ := core.ParseUsePick(picked); pick.Clone && hasString(it.Editable, core.UseParamPath) {
		items = append(items, menus.Separator(), menus.MenuItem{Id: id + ":clone-folder", Label: "Change Where It Clones…", Line: "Settings › GitHub sets where clones go by default", Action: func() {
			r.EditKey, r.EditFocused, r.EditAsked = core.UseParamPath, false, false
		}})
	}
	return items
}

func remoteLook(u *UI, x *uiview.RowView) lookParts {
	return lookParts{value: lookTitle(x.It), sub: u.remoteWrites(x.Card, x.It)}
}

func (u *UI) remoteWrites(card core.ApprovalCard, it core.ApprovalItem) string {
	url := it.Param(core.AddRemoteParamURL)
	if url == "" {
		return "reading which address origin uses…"
	}
	kind := "HTTPS"
	if remoteIsSSH(url) {
		kind = "SSH"
	}
	u.NoteDrawn(card.ID, it.ID, core.AddRemoteParamURL, url)
	return url + " · " + kind + ", as origin is"
}

func worktreeLook(u *UI, x *uiview.RowView) lookParts {
	card, it := x.Card, x.It
	_, detail := u.WorktreeHead(card, it)
	from, _, _ := strings.Cut(detail, " · ")
	from = strings.TrimSuffix(from, " ()")
	p := lookParts{value: it.Param("branch"), mono: monoValue(it.Param("branch")), aside: from}
	agent := u.worktreeAgentLine(card, it)
	p.sub, p.caution = joinDot(startModelWords(it), agent.Text), u.state.RowMarked(it)
	switch {
	case core.Continues(it):
		w := u.continueWords(card, it)
		p.sub = strings.Join(strings.Fields(w.Who+" "+w.WhoRest), " ")
		p.caution = false
	case core.InWorktree(it):
		p.aside = "there already"
		p.sub = joinDot(core.KeepsWords(len(core.KeptFiles(it))), agent.Text)
	case core.ByHand(it):
		p.sub = kit.CmpOr(it.Param(core.ParamByHandWhy), it.Error)
	case it.Param(core.ParamAskedFor) != "":
		if lines := u.askedLines(x); len(lines) > 0 {
			p.sub = lines[0].Text
		}
	}
	return p
}

func (u *UI) worktreeOnCardLook(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	cw := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	id := r.Label
	if id == "" {
		id = uiview.RowLabel(card, it)
		r.Label = id
	}
	prefix := id[:strings.LastIndex(id, ":row:")]
	if r.Chevron.Clicked(gtx) {
		r.Editing = !r.Editing
	}
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large, KindW: cw.LookKindW}
	x := &r.View
	r.Look = asksheet.Row{ID: string(it.ID), Kind: core.ItemWord(it), Faint: it.Off, Facts: r.Look.Facts[:0]}
	row := &r.Look
	if cw.LookTicks {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	p := worktreeLook(u, x)
	row.Value, row.Mono, row.Aside, row.Sub, row.Caution = p.value, p.mono, p.aside, p.sub, p.caution
	if it.Note != "" {
		row.Sub = it.Note
	}
	if core.Continues(it) {
		if w := u.continueWords(card, it); w.Shells != "" {
			row.Facts = append(row.Facts, asksheet.Fact{ID: "stops", Kind: "Stops", Value: strings.TrimSpace(w.Shells + " " + w.ShellCmds), Lost: true})
		}
	}
	fields := u.lookFields(card, it)
	n := 0
	for _, f := range fields {
		if f.Key != "prompt" {
			fields[n] = f
			n++
		}
	}
	fields = fields[:n]
	if len(fields) > 0 || hasString(it.Editable, "mode") && card.Open() {
		row.Click = &r.Chevron
	}
	kindW := cw.LookKindW
	parts := r.Parts[:0]
	if r.Editing {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.worktreeFields(gtx, card, it, r, id, fields, large)
			})
		})
	}
	if shipview.StartsFromLink(it) {
		if from, by := startIssueWords(it); from != "" {
			byInk := theme.TextDim
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return u.lookPart(gtx, kindW, id+":issue-line", "Issue", it.Off, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Area(id+":issue-from", u.lookProse(from, theme.Text))),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if by == "" {
								return layout.Dimensions{}
							}
							return u.Area(id+":by", u.lookProse(by, byInk))(gtx)
						}),
					)
				})
			})
		}
	}
	if core.Continues(it) {
		parts = append(parts, u.continueLookParts(card, it, r, x)...)
	}
	if !core.NoAgent(it) {
		if r.MessagePart == nil {
			r.MessagePart = func(gtx layout.Context) layout.Dimensions {
				x := &r.View
				return u.lookPart(gtx, x.KindW, x.SecID("message", ""), "First message", x.It.Off, func(gtx layout.Context) layout.Dimensions {
					return u.lookFirstMessage(gtx, x.Card, x.It, r, x.Id, r.ID(x.Id, ":prompt"), "")
				})
			}
		}
		parts = append(parts, r.MessagePart)
	}
	if it.Param(core.ParamImages) != "" {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return u.lookPart(gtx, kindW, x.SecID("images", ""), "Images", it.Off, u.lookProse(imageLines(u, x)[0].Text, theme.Text))
		})
	}
	if core.ByHand(it) {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, u.Area(x.SecID("byhand", ""), func(gtx layout.Context) layout.Dimensions { return u.byHandOpen(gtx, x) }))
		})
	}
	shared, first, starts := shipview.PlanSharesWhere(card, it)
	if words, _ := pushesWords(it, false); words != "" && (!shared || first) {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return u.lookPart(gtx, kindW, x.SecID("where", ""), "Pushes", it.Off, func(gtx layout.Context) layout.Dimensions {
				if !shared {
					return u.lookPushes(gtx, card, it, r, &r.Facts, id, true)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.lookPushes(gtx, card, it, r, &r.Facts, id, true) }),
					layout.Rigid(u.Area(id+":all", u.lookProse("the same for all "+uiview.Itoa(starts)+" worktrees", theme.TextDim))),
				)
			})
		})
	}
	if reads := kit.CmpOr(it.Param(core.ParamReads), shipview.ReadLine(it)); reads != "" && !core.NoAgent(it) {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return u.lookPart(gtx, kindW, x.SecID("reads", ""), "Reads", it.Off, u.Area(r.ID(id, ":reads"), u.lookProse(reads, theme.Text)))
		})
	}
	if problem := it.Problem; problem != "" && card.Open() {
		row.Facts = append(row.Facts, asksheet.Fact{ID: "problem", Kind: "Can't yet", Value: uiview.UpperFirst(problem), Lost: true})
	}
	r.Parts = parts
	if r.BelowParts == nil {
		r.BelowParts = func(gtx layout.Context) layout.Dimensions {
			children := r.Kids[:0]
			for _, part := range r.Parts {
				children = append(children, layout.Rigid(part))
			}
			r.Kids = children
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
	}
	if len(parts) > 0 {
		row.Below = r.BelowParts
	}
	return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
}

func startIssueWords(it core.ApprovalItem) (from, by string) {
	from = shipview.StartRef(it)
	if from == "" {
		return "", ""
	}
	if t := it.Param(core.ParamIssueTitle); t != "" {
		from += ", “" + t + "”"
	}
	if a := it.Param(core.ParamIssueAuthor); a != "" {
		by = "by " + a
		if s := it.Param(core.ParamIssueStanding); s != "" {
			by += " · " + s
		}
		if strings.EqualFold(it.Param(core.ParamIssueState), "closed") {
			by += " · closed"
		}
	}
	return from, by
}

func (u *UI) worktreeFields(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, fields []uiview.ParamField, large bool) layout.Dimensions {
	var form []layout.FlexChild
	for _, f := range fields {
		ed, editable := u.FieldOf(card, it, r, f.Key, f.Multi)
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ParamRow(gtx, id+":"+f.Key, f, ed, editable, large)
			})
		}))
		if newer, ok := it.Newer[f.Key]; ok {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CompareRow(gtx, card, r, id+":"+f.Key, f.Key, newer)
			}))
		}
	}
	if card.Open() && proposesStart(it) {
		c := u.proposalOpenClick(it.ID)
		if c.Clicked(gtx) {
			u.openProposalAt(card, it)
		}
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.Button(gtx, c, id+":open-field", "Open in New Worktree…", false)
			})
		}))
	}
	if hasString(it.Editable, "mode") && card.Open() {
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			on := 0
			if it.Param("mode") == "plan" {
				on = 1
			}
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.SegmentedSmall(gtx, id+":mode", []*widget.Clickable{&r.Mode[0], &r.Mode[1]}, []string{"Default mode", "Plan mode"}, []string{"default", "plan"}, on)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, form...)
}

func (u *UI) continueLookParts(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, x *uiview.RowView) []layout.Widget {
	w := u.continueWords(card, it)
	kindW := x.KindW
	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return u.lookPart(gtx, kindW, x.SecID("files", ""), "Files", it.Off, u.Area(x.SecID("files", "files"), u.lookProse(w.Files, theme.Text)))
	}}
	parts = append(parts, func(gtx layout.Context) layout.Dimensions {
		return u.lookPart(gtx, kindW, x.SecID("open", ""), "", it.Off, func(gtx layout.Context) layout.Dimensions {
			return u.lookOpenTick(gtx, card, it, r, x.Id, w.Open)
		})
	})
	if w.Grants != "" {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return u.lookPart(gtx, kindW, x.SecID("grants", ""), "Grants", it.Off, u.Area(x.SecID("grants", "grants"), u.lookProse(w.Grants, theme.TextDim)))
		})
	}
	return parts
}

func (u *UI) lookOpenTick(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, on bool) layout.Dimensions {
	if r.OpenOn.Update(gtx) && card.Open() {
		u.FlipOpen(card, it)
	}
	r.OpenOn.Value = on
	state := "off"
	if on {
		state = "on"
	}
	if !card.Open() {
		return asksheet.TickLine(u.MenusOf(), gtx.Disabled(), &r.OpenOn, id+":open:"+state, "Open it when it starts", true)
	}
	return asksheet.TickLine(u.MenusOf(), gtx, &r.OpenOn, id+":open:"+state, "Open it when it starts", it.Off)
}

func (u *UI) byHandOpen(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	return u.WindowView.ByHandOpen(gtx, x)
}

func (u *UI) askedLines(x *uiview.RowView) []uiview.MergeLine {
	for _, s := range kindSpecOf(core.KindCreateWorktree).sections {
		if s.name == "asked" && s.lines != nil {
			return s.lines(u, x)
		}
	}
	return nil
}

func (u *UI) lookFirstMessage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id, editorID, hint string) layout.Dimensions {
	m := u.firstMessageParts(card, it)
	instruction := strings.TrimRight(it.Param("prompt"), "\n")
	words := u.lookProse(instruction, theme.Text)
	if strings.TrimSpace(instruction) == "" {
		if hint == "" {
			hint = "Leave it empty: " + uiview.FirstMessageAgent(card, it) + " gets only what bento adds"
		}
		words = u.lookProse(hint, theme.TextDim)
	} else if it.Off {
		words = u.lookProse(instruction, theme.TextFaint)
	}
	gtx.Constraints.Min.Y = 0
	d := u.lookEdit(gtx, card, it, r, "prompt", editorID, true, false, words)
	y := d.Size.Y
	if card.Open() && it.Problem != "" && it.Problem == core.FirstMessageMissing(uiview.FirstMessageAgent(card, it)) {
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		pd := layout.Inset{Top: 3}.Layout(gtx, u.Area(id+":message-problem", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, it.Problem).Layout))
		st.Pop()
		y += pd.Size.Y
	}
	if block, ok := u.firstMessageBlock(it, m, &r.Message, id, u.startNeedsTicks(card, it)); ok {
		st := &r.Message
		if st.Added.Clicked(gtx) {
			st.AddedOpen = !st.AddedOpen
		}
		mark := " ›"
		if st.AddedOpen {
			mark = " ⌄"
		}
		line := "bento adds " + kit.Plural(firstMessageLines(m.After()), "line", "lines") + mark
		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		ld := layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, &st.Added, id+":message-added", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, line).Layout)
		})
		off.Pop()
		y += ld.Size.Y
		if st.AddedOpen {
			off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			bd := layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, block)
			})
			off.Pop()
			y += bd.Size.Y
		}
	}
	base := 0
	if d.Baseline > 0 {
		base = y - (d.Size.Y - d.Baseline)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y), Baseline: base}
}

func pushesWords(row core.ApprovalItem, sheet bool) (words string, caution bool) {
	if task, ok := taskFact(row.Facts); ok {
		return task.Text, task.Warn
	}
	var facts []core.RowFact
	for _, f := range row.Facts {
		switch f.Kind {
		case core.FactIssueAuthor, core.FactLinkedPR:
			continue
		case core.FactSignIn:
			if sheet {
				continue
			}
		}
		facts = append(facts, f)
		if f.Warn {
			return f.Text, true
		}
	}
	if len(facts) == 0 {
		return "", false
	}
	return factsSummary(facts, kit.CmpOr(row.Param(core.ParamSpaceRepo), row.Param("repo"))), false
}

func (u *UI) lookPushes(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *uiview.ApprovalRow, fold *uiview.FactsFold, id string, signIn bool) layout.Dimensions {
	if fold.Details.Clicked(gtx) {
		fold.Open = !fold.Open
	}
	if fold.CheckAgain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.RecheckStartWork{CardID: card.ID})
	}
	if r.SignIn.Clicked(gtx) {
		u.StartLogin()
	}
	words, caution := pushesWords(row, !signIn)
	if words == "" {
		if row.Param(core.ParamChecked) != "" || !card.Open() {
			return layout.Dimensions{}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.spinnerSmall(theme.TextDim)),
			kit.Hspace(8),
			layout.Rigid(u.Area(id+":checking", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Checking the sign-in, the permission and a push…").Layout)),
		)
	}
	offer := false
	for _, f := range row.Facts {
		offer = offer || f.Offer == core.OfferSignIn
	}
	opens := func(gtx layout.Context) layout.Dimensions {
		return fold.Details.Layout(gtx, u.Area(id+":details", func(gtx layout.Context) layout.Dimensions {
			mark := "›"
			if fold.Open {
				mark = "⌄"
			}
			markInk := theme.TextDim
			if fold.Details.Hovered() {
				markInk = theme.Text
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.Area(id+":work-sentence", u.lookProse(words, theme.Text))),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, markInk, mark).Layout),
			)
		}))
	}
	sentence := func(gtx layout.Context) layout.Dimensions { return u.RingedLine(gtx, &fold.Details, opens) }
	lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if !caution {
			return sentence(gtx)
		}
		return u.cautionTop(gtx, id+":work", sentence)
	})}
	if offer && signIn {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.SignIn, id+":sign-in", core.GitHubSignInLabel, theme.TextSizeNote)
			})
		}))
	}
	if fold.Open {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.pushesOpened(gtx, card, row, r, fold, id)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) pushesOpened(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *uiview.ApprovalRow, fold *uiview.FactsFold, id string) layout.Dimensions {
	agent := uiview.StartAgentName(card, row)
	var places []core.RowFact
	for _, f := range row.Facts {
		if f.Kind == core.FactPlace {
			places = append(places, f)
		}
	}
	if _, ok := taskFact(row.Facts); ok && len(places) > 0 {
		return u.pushPlaces(gtx, card, row, fold, id, agent, places)
	}
	var lines []layout.FlexChild
	i := 0
	for _, f := range row.Facts {
		if f.Kind == core.FactIssueAuthor || f.Kind == core.FactLinkedPR || f.Kind == core.FactTask {
			continue
		}
		n := i
		i++
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.startFact(gtx, r, id, n, f)
		}))
	}
	if card.Open() {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &fold.CheckAgain, id+":check-again", "Check Again", theme.TextSizeSmall)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) startLookRows(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, hasUse bool, wr *uiview.ApprovalRow, s *shipview.StartSheetState, id string, inline bool) []asksheet.Row {
	rows := s.Rows[:0]
	if s.SignIn.Clicked(gtx) {
		if uiview.OnGitHub(u.startRowHost(row).Words) {
			u.StartLogin()
		} else {
			u.OpenGitLabSignIn(uiview.LinkHost(row.Param(core.ParamLink)))
		}
	}
	if note := row.Param(core.ParamSignedIn); note != "" {
		rows = append(rows, asksheet.Row{ID: "issue", Kind: "Issue", Value: note})
	}
	if signedOut(row) {
		signInLabel := core.GitHubSignInLabel
		if !uiview.OnGitHub(u.startRowHost(row).Words) {
			signInLabel = uiview.GitLabTokenLabel
		}
		rows = append(rows, asksheet.Row{ID: "issue", Kind: "Issue", Caution: true,
			Value: "unknown: bento can't read it, so its author and text are unknown; " + uiview.StartAgentName(card, row) + " gets the link only",
			Sub:   signInLabel, SubClick: &s.SignIn})
	}
	if hasUse && !inline {
		rows = append(rows, u.startWorkInRow(gtx, card, use, s, id))
		if g, ok := u.startGuardRow(gtx, card, use, s, id); ok {
			rows = append(rows, g)
		}
	}
	for _, it := range card.Items {
		if it.Kind != core.KindAddRemote || inline {
			continue
		}
		r := u.RowOf(card, it, true)
		if r.Tick.Clicked(gtx) && card.Open() {
			u.sink.Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID})
		}
		rows = append(rows, asksheet.Row{ID: "remote:" + string(it.ID), Kind: "Add remote", Value: lookTitle(it), Faint: it.Off,
			Check: asksheet.Check{Click: &r.Tick, On: !it.Off}, Sub: u.remoteWrites(card, it)})
	}
	rows = append(rows, u.startBranchRow(card, row, use, wr, id))
	rows = append(rows, u.startAgentRow(card, row, use, wr, id))
	if !core.NoAgent(row) {
		u.startNeedsFill(card, row)
		msg := asksheet.Row{ID: "message", Kind: "First message"}
		msg.Field = func(gtx layout.Context) layout.Dimensions {
			return u.Area(uiview.RowLabel(card, row)+":sec:message", func(gtx layout.Context) layout.Dimensions {
				return u.lookFirstMessage(gtx, card, row, wr, id, id+":instruction", startNeedsHint(card, row))
			})(gtx)
		}
		rows = append(rows, msg)
	}
	if words, _ := pushesWords(row, true); words != "" || row.Param(core.ParamChecked) == "" && card.Open() {
		rows = append(rows, asksheet.Row{ID: "pushes", Kind: "Pushes", Field: u.Area(uiview.RowLabel(card, row)+":sec:where", func(gtx layout.Context) layout.Dimensions {
			return u.lookPushes(gtx, card, row, wr, &s.Facts, id, false)
		})})
	}
	if reads := kit.CmpOr(row.Param(core.ParamReads), shipview.ReadLine(row)); reads != "" {
		rows = append(rows, asksheet.Row{ID: "reads", Kind: "Reads", Field: u.Area(uiview.RowLabel(card, row)+":sec:reads", u.Area(id+":reads", u.lookProse(reads, theme.Text)))})
	}
	if hasUse && !inline {
		if scripts := u.startScripts(use); scripts != "" {
			rows = append(rows, asksheet.Row{ID: "scripts", Kind: "Scripts", Field: u.Area(id+":scripts", u.lookProse(scripts, theme.Text))})
		}
	}
	s.Rows = rows
	return rows
}

func (u *UI) startWorkInRow(gtx layout.Context, card core.ApprovalCard, use core.ApprovalItem, s *shipview.StartSheetState, id string) asksheet.Row {
	r := u.RowOf(card, use, true)
	x := &uiview.RowView{Card: card, It: use, R: r, Id: uiview.RowLabel(card, use)}
	p := useLook(u, x)
	row := asksheet.Row{ID: "work-in", Kind: "Work in", Value: p.value, Sub: p.sub}
	folder, folderPicked := strings.CutPrefix(use.Param(core.UseParamPick), "folder:")
	if folderPicked {
		row.Sub = "a folder you chose, added as a space"
		row.Value = folder
	}
	if s.UseFolder.Clicked(gtx) && card.Open() {
		if p := strings.TrimSpace(s.Folder.Text()); p != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamPick, Value: "folder:" + p})
			s.Choosing = false
			r.EditKey = ""
		}
	}
	u.useValueField(&row, card, use, r, id, id+":work-in", s)
	if s.Choosing {
		pick := row.Field
		row.Field = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(pick),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.startFolderField(gtx, r, s, id)
					})
				}),
			)
		}
	}
	if path := strings.TrimSpace(use.Param(core.UseParamPath)); card.Open() && path != "" && strings.HasPrefix(use.Problem, path+" exists") {
		row.Facts = append(row.Facts, asksheet.Fact{ID: "path-problem", Kind: "Can't yet", Value: uiview.UpperFirst(use.Problem), Lost: true})
	}
	return row
}

var startFolderOpts = uiview.PathOpts{Kind: filepick.Folder, Title: "The folder to work in, added as a space", Button: "Choose Folder"}

func (u *UI) startFolderField(gtx layout.Context, r *uiview.ApprovalRow, s *shipview.StartSheetState, id string) layout.Dimensions {
	u.TextField(&s.Folder, uiview.AreaConcierge)
	if r.EditKey == "folder" && !r.EditAsked {
		r.EditAsked = true
		gtx.Execute(key.FocusCmd{Tag: &s.Folder})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, u.PathAround(id+":folder", &s.Folder, startFolderOpts, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if gtx.Source.Focused(&s.Folder) {
				border = theme.Accent
			}
			return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := u.Editor(&s.Folder, "~/src/a-checkout-of-it")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
				return u.Area(id+":folder", es.Layout)(gtx)
			})
		})),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &s.UseFolder, id+":use-folder", "Use This Folder", false)
		}),
	)
}

func (u *UI) startGuardRow(gtx layout.Context, card core.ApprovalCard, use core.ApprovalItem, s *shipview.StartSheetState, id string) (asksheet.Row, bool) {
	if pick, _ := core.ParseUsePick(use.Param(core.UseParamPick)); !pick.Clone {
		return asksheet.Row{}, false
	}
	guard := use.Param(core.UseParamGuard)
	if guard == "" {
		why := use.Param(core.UseParamGuardUnread)
		if why == "" {
			return asksheet.Row{}, false
		}
		return asksheet.Row{ID: "guard", Kind: "Starts with", Value: "its own command, if its .bento/space.yml names one",
			Sub: guardUnreadWords(why)}, true
	}
	r := u.RowOf(card, use, true)
	site, ref := use.PRWords().SiteName(), kit.CmpOr(use.Param(core.UseParamGuardRef), "HEAD")
	files := strings.Split(use.Param(core.UseParamGuardFiles), ",")
	picked := use.Param(core.UseParamGuardPick)
	row := asksheet.Row{ID: "guard", Kind: "Starts with", Caution: picked != core.GuardPlain,
		Sub: "its .bento/space.yml names it · read from " + site + "'s copy on " + ref + ", nothing cloned yet"}
	value, mono := "its own command or plain claude: pick one", false
	switch picked {
	case core.GuardIts:
		value, mono = guard, true
	case core.GuardPlain:
		value = "plain claude, as bento starts it; kept for you in space.local.yml"
	}
	words := u.lookWords(value, mono, false)
	if picked == "" {
		words = u.lookProse(value, theme.Text)
	}
	row.Field = func(gtx layout.Context) layout.Dimensions {
		return u.lookMenuValue(gtx, &r.Guard, id+":guard", words, func() []menus.MenuItem {
			items := []menus.MenuItem{
				{Id: id + ":guard:" + core.GuardIts, Label: "Its Command", Line: "runs on your Mac as you: " + guard, Radio: true, Ticked: picked == core.GuardIts, Caution: true, Action: func() {
					if card.Open() {
						u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamGuardPick, Value: core.GuardIts})
					}
				}},
				{Id: id + ":guard:" + core.GuardPlain, Label: "Plain claude", Line: "as bento starts it; kept for you in space.local.yml", Radio: true, Ticked: picked == core.GuardPlain, Action: func() {
					if card.Open() {
						u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: use.ID, Key: core.UseParamGuardPick, Value: core.GuardPlain})
					}
				}},
				menus.Separator(),
			}
			for _, f := range files {
				items = append(items, menus.MenuItem{Id: id + ":guard-file:" + f, Label: "Open " + f + " on " + site, Line: site + "'s copy on " + ref + ", read-only", Action: func() {
					u.OpenPage(use.GuardFilePage(f))
				}})
			}
			return items
		})
	}
	return row, true
}

func (u *UI) startBranchRow(card core.ApprovalCard, row, use core.ApprovalItem, wr *uiview.ApprovalRow, id string) asksheet.Row {
	b := asksheet.Row{ID: "branch", Kind: "Branch"}
	base := kit.CmpOr(row.Param("base"), "main")
	if o, ok := use.PickedOption(); ok && o.Base != "" && row.Param("base") == "" {
		base = o.Base
	}
	aside := "from " + base
	if n := row.Param("pull_request"); n != "" {
		aside = "starts at #" + n + "'s head"
		if h := row.Param(core.ParamPRHead); h != "" && h == row.Param("branch") {
			aside = "#" + n + "'s branch, from " + kit.CmpOr(row.Param("remote"), "origin")
		}
	}
	b.Field = func(gtx layout.Context) layout.Dimensions {
		baseEd, baseOK := u.FieldOf(card, row, wr, "base", false)
		baseClick := lookClickOf(wr, "base")
		editingBase := row.Param("pull_request") == "" && u.lookEditing(gtx, wr, "base", baseClick, baseEd, baseOK)
		branch := func(gtx layout.Context) layout.Dimensions {
			return u.lookEdit(gtx, card, row, wr, "branch", id+":branch", false, true, u.lookWords(row.Param("branch"), true, false))
		}
		from := func(gtx layout.Context) layout.Dimensions {
			if editingBase {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(180))
				return u.lookField(gtx, id+":base", baseEd, false, true)
			}
			words := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, aside)
			if row.Param("pull_request") != "" || !baseOK {
				return u.Area(id+":branch-note", words.Layout)(gtx)
			}
			return u.RingedLine(gtx, baseClick, func(gtx layout.Context) layout.Dimensions {
				return baseClick.Layout(gtx, u.Area(id+":base", func(gtx layout.Context) layout.Dimensions {
					pointer.CursorText.Add(gtx.Ops)
					return words.Layout(gtx)
				}))
			})
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, branch),
			kit.Hspace(10),
			layout.Rigid(from),
		)
	}
	return b
}

func (u *UI) startCommand(card core.ApprovalCard, row, use core.ApprovalItem) string {
	o, picked := use.PickedOption()
	switch {
	case picked && o.Pick == "clone" && use.Param(core.UseParamGuard) != "":
		switch use.Param(core.UseParamGuardPick) {
		case core.GuardIts:
			return use.Param(core.UseParamGuard)
		case core.GuardPlain:
			return string(core.AgentClaude)
		}
		return ""
	case picked && o.Command != "":
		return o.Command
	case picked:
		command := uiview.StartAgentName(card, row)
		if p, _ := core.ParseUsePick(o.Pick); p.Space != "" {
			if sp, ok := u.state.Space(p.Space); ok {
				command = kit.CmpOr(u.SpaceConfigOf(sp, u.now).Agent.Command, command)
			}
		}
		return command
	}
	command := uiview.StartAgentName(card, row)
	if sp, ok := u.state.Space(core.ID(row.Param("space"))); ok {
		command = kit.CmpOr(u.SpaceConfigOf(sp, u.now).Agent.Command, command)
	}
	return command
}

func (u *UI) startAgentRow(card core.ApprovalCard, row, use core.ApprovalItem, wr *uiview.ApprovalRow, id string) asksheet.Row {
	command := u.startCommand(card, row, use)
	mode := "default mode"
	if row.Param("mode") == "plan" {
		mode = "plan mode"
	}
	if e := row.Param("effort"); e != "" {
		mode += " · effort " + e
	}
	if b := core.StartBudgetWords(row.Param("budget")); b != "" {
		mode += " · " + b
	}
	words, amber, note := u.startRunsIn(use, command)
	amber = amber || row.Param("budget") == core.BudgetParamUnlimited
	if _, ok := use.PickedOption(); ok && note != "the space's sandbox" {
		words = joinDot(words, "Settings' default for a new space")
	}
	a := asksheet.Row{ID: "agent", Kind: "Agent", Caution: amber, Sub: words}
	value := u.lookWords(command, true, false)
	if command == "" {
		value = u.lookProse("waits for the choice above", theme.TextDim)
	}
	now := row.Param("mode")
	a.Field = func(gtx layout.Context) layout.Dimensions {
		trigger := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, value),
				kit.Hspace(10),
				layout.Rigid(u.Area(id+":mode", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, mode).Layout),
						kit.Hspace(4),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
						}),
					)
				})),
			)
		}
		if !card.Open() || !hasString(row.Editable, "mode") {
			return u.Area(id+":agent", trigger)(gtx)
		}
		return u.lookMenuValue(gtx, &wr.ModeMenu, id+":agent", trigger, func() []menus.MenuItem {
			pick := func(m, label, line string) menus.MenuItem {
				return menus.MenuItem{Id: id + ":mode:" + m, Label: label, Line: line, Radio: true, Ticked: m == kit.CmpOr(now, "default"), Action: func() {
					if card.Open() && row.Param("mode") != m {
						u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: "mode", Value: m})
					}
				}}
			}
			return []menus.MenuItem{
				pick("default", "Default Mode", "it works as its settings allow"),
				pick("plan", "Plan Mode", "it plans first and asks before it changes anything"),
			}
		})
	}
	return a
}

func (u *UI) startScripts(use core.ApprovalItem) string {
	pick, _ := core.ParseUsePick(use.Param(core.UseParamPick))
	switch {
	case pick.Clone || pick.Folder != "":
		return "ask before they first run on your Mac"
	case pick.Space != "":
		sp, ok := u.state.Space(pick.Space)
		if !ok {
			return ""
		}
		if n := settingsview.AllowedScripts(u.state.Sandboxing, sp.Repo()); n > 0 {
			return fmt.Sprintf("%d allowed on your Mac; the others ask before they first run", n)
		}
		return "ask before they first run on your Mac"
	}
	return ""
}

func (u *UI) startLookWell(gtx layout.Context, card core.ApprovalCard, row, use core.ApprovalItem, hasUse bool, wr *uiview.ApprovalRow, s *shipview.StartSheetState, id string) layout.Dimensions {
	rows := u.startLookRows(gtx, card, row, use, hasUse, wr, s, id, false)
	ticks := asksheet.HasTicks(rows)
	kindW := s.Col.Width(u.MenusOf(), gtx, rows)
	grant := func(i int) bool {
		switch rows[i].ID {
		case "pushes", "reads", "scripts":
			return true
		}
		return false
	}
	return asksheet.RowGroups(gtx, len(rows), ticks, func(i int) bool { return grant(i) && !grant(i-1) }, func(gtx layout.Context, i int) layout.Dimensions {
		return asksheet.DrawRow(u.MenusOf(), gtx, id, &rows[i], ticks, kindW)
	})
}
