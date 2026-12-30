package ui

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) lookRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	prefix := "card:" + string(card.Caller)
	id := prefix + ":row:" + string(it.ID)
	if r.Chevron.Clicked(gtx) {
		r.Editing = !r.Editing
	}
	r.Look = asksheet.Row{ID: string(it.ID), Kind: core.ItemWord(it), Faint: it.Off, Facts: r.Look.Facts[:0]}
	row := &r.Look
	if w.LookTicks && it.Cannot != "" {
		row.TickGreyed = it.Cannot
	} else if w.LookTicks {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	row.Prefix, row.Value = u.lookValue(card, it)
	row.Mono = codeValue(row.Value) || monoValue(row.Value) && (it.Kind == core.KindNewBranch || it.Kind == core.KindPush)
	row.Sub = lookDetail(card, it)
	var described layout.Widget
	switch {
	case it.Kind == core.KindCommit && it.Step != nil:
		row.Value, row.Mono = uiview.FirstLineOf(it.CommitMessage()), false
		if n := len(it.Step.Files); n > 0 {
			if r.Files.Clicked(gtx) {
				if card.ShipFor() == it.Step.Worktree {
					u.ReviewShip(card, w.InCard)
				} else {
					u.sink.Push(core.OpenShip{WorktreeID: it.Step.Worktree})
				}
			}
			row.Aside, row.AsideClick = kit.Plural(n, "file", "files")+" ›", &r.Files
		}
	case it.Kind == core.KindOpenPR:
		row.Mono = false
		row.Sub = "into " + kit.CmpOr(it.Param("base"), "its base")
		if body := strings.TrimSpace(it.Param("body")); body != "" {
			if r.Description.Clicked(gtx) {
				r.Described = !r.Described
			}
			mark := "›"
			if r.Described {
				mark = "⌄"
			}
			row.Sub += " · Description, " + kit.Plural(strings.Count(body, "\n")+1, "line", "lines") + " " + mark
			row.SubClick = &r.Description
			if r.Described {
				described = u.Area(id+":description", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, body)
					l.MaxLines = 0
					return l.Layout(gtx)
				})
			}
		}
	}
	worktree := it.Kind == core.KindCreateWorktree
	if worktree {
		title, detail := u.WorktreeHead(card, it)
		row.Value, row.Mono = it.Param("branch"), true
		if core.InWorktree(it) || core.Continues(it) {
			row.Value, row.Mono = stripWord(title, core.ItemWord(it)), false
		}
		row.Sub = detail
		if it.Note != "" || it.Off && it.OffWhy != "" {
			row.Sub = lookDetail(card, it)
		}
	}
	if row.Sub == row.Value {
		row.Sub = ""
	}
	fields := u.lookFields(card, it)
	option := it.Kind == core.KindMoveChanges && card.Open() && hasString(it.Editable, core.MoveParamAgent)
	if option {
		if r.Option.Update(gtx) {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.MoveParamAgent, Value: strconv.FormatBool(r.Option.Value)})
		} else {
			r.Option.Value = it.Param(core.MoveParamAgent) == "true"
		}
	}
	if len(fields) > 0 || option {
		row.Click = &r.Chevron
	}
	if it.Edited() {
		row.Aside = "yours"
	}
	if needs := u.ShipRowSignIn(card, it); needs != "" {
		row.Aside = uiview.JoinNonEmpty(" · ", needs, row.Aside)
		row.AsideAmber = true
	}
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large, KindW: w.LookKindW}
	x := &r.View
	if look := kindSpecOf(it.Kind).look; look != nil {
		p := look(u, x)
		row.Prefix, row.Value, row.Mono, row.Caution = p.prefix, p.value, p.mono, p.caution
		if p.kind != "" {
			row.Kind = p.kind
		}
		if w.LookTicks && !it.Off && u.state.RowMarked(it) {
			row.Caution = true
		}
		if row.Sub == it.Detail || row.Sub == "" {
			row.Sub = p.sub
		}
		if p.aside != "" && row.Aside == "" {
			row.Aside = p.aside
			if p.opens {
				if r.Description.Clicked(gtx) {
					r.Described = !r.Described
				}
				if r.Described {
					row.Aside += " ⌄"
				} else {
					row.Aside += " ›"
				}
				row.AsideClick = &r.Description
			}
		}
		row.Facts = append(row.Facts, p.lost...)
	}
	shares := w.Shares(it)
	if it.ID != w.SharedEdit {
		r.Also = r.Also[:0]
	}
	secs := u.sectionsOf(x)
	if shares {
		secs = u.sectionsOf(x, "text")
		row.Kind, row.Click = "", &r.Chevron
		if ag, _, ok := u.rowAgent(it); ok && it.Note == "" && !it.Off && it.Param(core.ParamAskedBy) == "" {
			row.Prefix, row.Sub, row.Aside = "", "", kit.CmpOr(row.Aside, u.landsShort(ag))
		}
	}
	var facts, message layout.Widget
	if worktree {
		facts = u.StartFacts(card, it, r, id)
		if !core.NoAgent(it) {
			message = u.Area(id+":sec:message", func(gtx layout.Context) layout.Dimensions {
				return u.FirstMessage(gtx, card, it, r, id, id+":prompt", "")
			})
		}
	}
	var form []layout.FlexChild
	for _, f := range fields {
		f := f
		if r.Editing {
			ed, editable := u.FieldOf(card, it, r, f.Key, f.Multi)
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if core.IsGitHubMarkdown(it.Kind, f.Key) {
						return u.GithubRowField(gtx, card, it, r, id+":"+f.Key, f, ed, editable)
					}
					return u.ParamRow(gtx, id+":"+f.Key, f, ed, editable, large)
				})
			}))
		}
		if newer, ok := it.Newer[f.Key]; ok {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CompareRow(gtx, card, r, id+":"+f.Key, f.Key, newer)
			}))
		}
	}
	if r.Editing {
		if worktree && hasString(it.Editable, "mode") {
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
		if option {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return asksheet.TickLine(u.MenusOf(), gtx, &r.Option, id+":agent", moveAgentWords, it.Off)
				})
			}))
		}
	}
	if problem := it.Problem; problem != "" && !(message != nil && strings.Contains(problem, "first message")) {
		row.Facts = append(row.Facts, asksheet.Fact{ID: "problem", Kind: "Can't yet", Value: uiview.UpperFirst(problem), Lost: true})
	}
	parts := []layout.Widget{described, facts, message, secs}
	if core.Continues(it) {
		parts = []layout.Widget{secs, message, facts}
	}
	if described != nil || facts != nil || message != nil || secs != nil || len(form) > 0 {
		row.Below = func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 4)
			for _, p := range parts {
				if p != nil {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 4}.Layout(gtx, p)
					}))
				}
			}
			if len(form) > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, form...)
				}))
			}
			if kindSpecOf(it.Kind).look != nil {
				left := unit.Dp(float32(w.LookKindW)/gtx.Metric.PxPerDp) + asksheet.KindGap
				return layout.Inset{Left: left}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
	}
	if it.ID == w.SharedLead {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sharedPrompt(gtx, card, w, large) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.HeadedRow(gtx, "card:"+string(card.Caller), "To", true, func(gtx layout.Context) layout.Dimensions {
					return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, w.LookTicks, w.LookKindW)
				})
			}),
		)
	}
	return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, w.LookTicks, w.LookKindW)
}

func (u *UI) sharedPrompt(gtx layout.Context, card core.ApprovalCard, w *shipview.CardWidgets, large bool) layout.Dimensions {
	i := slices.IndexFunc(card.Items, func(it core.ApprovalItem) bool { return it.ID == w.SharedEdit })
	if i < 0 {
		return layout.Dimensions{}
	}
	it := card.Items[i]
	r := u.RowOf(card, it, large)
	r.Also = r.Also[:0]
	for _, o := range card.Items {
		if o.ID != it.ID && w.Shares(o) {
			r.Also = append(r.Also, o.ID)
		}
	}
	id := "card:" + string(card.Caller) + ":prompt"
	row := asksheet.Row{ID: "prompt", Kind: shipview.SharedPromptKind, Field: func(gtx layout.Context) layout.Dimensions {
		return u.LookPlainText(gtx, card, it, r, "text", id, false)
	}}
	return asksheet.DrawRow(u.MenusOf(), gtx, "card:"+string(card.Caller), &row, w.LookTicks, w.LookKindW)
}

func (u *UI) lookFields(card core.ApprovalCard, it core.ApprovalItem) []uiview.ParamField {
	if !card.Open() {
		return nil
	}
	if len(it.Editable) == 0 {
		return nil
	}
	fields := uiview.RowFields(it)
	drawn := u.SectionFields(card, it)
	out := fields[:0]
	for _, f := range fields {
		if !hasString(drawn, f.Key) && hasString(it.Editable, f.Key) {
			out = append(out, f)
		}
	}
	return out
}

func hasString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (u *UI) lookValue(card core.ApprovalCard, it core.ApprovalItem) (prefix, value string) {
	switch it.Kind {
	case core.KindSendPrompt:
		if ag, _, ok := u.rowAgent(it); ok {
			return "to ", u.agentIn(ag)
		}
	case core.KindNewBranch:
		return "", it.Param(core.ParamNewBranch)
	case core.KindCommit:
		if m := it.Param("message"); m != "" {
			return "", m
		}
	case core.KindPush:
		if b := it.Param("branch"); b != "" {
			return "to ", kit.CmpOr(it.Param("remote"), "origin") + "/" + b
		}
	case core.KindOpenPR:
		if t := it.Param("title"); t != "" {
			return "", t
		}
	}
	return "", lookTitle(it)
}

func lookTitle(it core.ApprovalItem) string {
	return stripWord(it.Title, core.ItemWord(it), it.Kind.Verb(1))
}

func stripWord(title string, words ...string) string {
	for _, w := range words {
		if w == "" || len(title) <= len(w) {
			continue
		}
		if strings.EqualFold(title[:len(w)], w) && (title[len(w)] == ' ' || title[len(w)] == ':') {
			return strings.TrimSpace(strings.TrimLeft(title[len(w):], ": "))
		}
	}
	return title
}

func editsRowLine(it core.ApprovalItem, ch core.SettingChange) string {
	if !it.Off {
		return ch.Lets
	}
	return "Not ticked: agents ask before each edit and command, as today. Ticked: " + kit.LowerFirst(ch.Lets)
}

func lookDetail(card core.ApprovalCard, it core.ApprovalItem) string {
	switch {
	case it.Note != "":
		return it.Note
	case it.Off && core.ByHand(it):
		return it.OffWhy
	case it.OffReason() != "" && it.CannotShort != "":
		words, _ := card.ReasonHere(it)
		return words
	case it.Off && it.OffWhy != "":
		return it.OffLine()
	case it.Alone:
		return uiview.UpperFirst(it.TickWhy)
	}
	return it.Detail
}

func monoValue(v string) bool {
	return v != "" && len(v) <= 64 && !strings.ContainsAny(v, " \n")
}

func codeValue(v string) bool {
	return monoValue(v) && strings.ContainsAny(v, "/\\._-:@=~$*{}[]\"`")
}

func (u *UI) lookSettingRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	cw := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	w := &r.Setting
	prefix := "card:" + string(card.Caller)
	id := prefix + ":row:" + string(it.ID)
	ch, standing := spacesettings.ChangeOnCard(u.state, card, it)
	proposed, yours := uiview.ValueYours(it)
	if w.UseIt.Clicked(gtx) && yours && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: proposed})
	}
	if w.ReadAgain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.ReadCardAgain{CardID: card.ID})
	}
	words := w.WordsFor(ch)
	r.Look = asksheet.Row{ID: string(it.ID), Kind: core.SettingKindWord(ch), Faint: it.Off, Facts: r.Look.Facts[:0]}
	row := &r.Look
	team := core.TeamAllows(it)
	if cw.LookTicks && !team {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	name := ch.Key[strings.LastIndexByte(ch.Key, '.')+1:]
	switch {
	case strings.HasPrefix(ch.Key, "sandbox.env.") || strings.HasPrefix(ch.Key, "sandbox.image.args.") || ch.Secret:
		row.Prefix, row.Value, row.Mono = name+"=", words.Now, true
		if ch.Secret {
			row.Value = ""
		}
	default:
		row.Value = words.Now
		row.Mono = codeValue(words.Now) && !words.Choices
	}
	var aside []string
	if ch.Old != "" || ch.OldLabel != "" && ch.OldLabel != "not set" {
		aside = append(aside, "was "+words.Old)
	}
	if yours && !it.ByUser {
		aside = append(aside, "yours")
	}
	row.Aside = strings.Join(aside, " · ")
	widens := cw.LookTicks && !team && (ch.Looser() || ch.Reach == core.ReachOutside || ch.Reach == core.ReachEvery)
	row.Caution, row.CautionRoom = widens && !it.Off, widens
	if ch.Key == core.EditsAndCommandsKey && widens && card.Open() {
		row.Caution, row.Option, row.Faint = true, true, false
	}
	if ch.ThisMac() || ch.Reach != "" || card.Caller == core.CallerConcierge {
		row.Sub = words.Place
	}
	if ch.Key == core.RepoTrustKey && ch.Lets != "" {
		row.Sub = ch.Lets
	}
	if ch.Key == core.EditsAndCommandsKey && ch.Looser() {
		row.Sub = editsRowLine(it, ch)
	}
	if standing {
		row.Sub, row.SubCaution = uiview.UpperFirst(ch.Lets), !it.Off
	}
	if ch.Key == core.RepoTrustKey && ch.Value == core.RepoTrustTrusted && !it.Off {
		row.Caution = true
	}
	if team {
		row.Sub = it.Param(core.ChangeParamTeamGroup)
		if ch.Lets != "" {
			row.Sub = kit.CmpOr(row.Sub+" · ", "") + ch.Lets
		}
	}
	if r, ok := appsettings.Find(ch.Key); ok && ch.ThisMac() && r.CardLineOf(ch.Value) != "" {
		row.Sub = r.CardLineOf(ch.Value)
	}
	ed := u.valueEditor(card, it, ch, r)
	editable := ed != nil || words.Choices && card.Open() && hasString(it.Editable, core.ChangeParamValue)
	if editable && w.Value.Clicked(gtx) {
		w.Editing, w.Focused = true, false
		if ed != nil {
			gtx.Execute(key.FocusCmd{Tag: ed})
		}
	}
	if ed != nil && w.Editing {
		focused := gtx.Focused(ed)
		if w.Focused && !focused {
			w.Editing = false
		}
		w.Focused = focused
	}
	switch {
	case ch.Secret || w.Editing && editable:
		row.Field = func(gtx layout.Context) layout.Dimensions {
			return u.changeValueControl(gtx, card, it, ch, r, id)
		}
	case editable:
		row.Click = &w.Value
	}
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large, KindW: cw.LookKindW}
	x := &r.View
	var below []layout.FlexChild
	note := func(label, text string, ink kit.Colour, link *widget.Clickable, factID, linkID, linkLabel string) {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				f := asksheet.Fact{Kind: label, Value: text}
				if ink == theme.Danger {
					f.Lost = true
				}
				if link == nil {
					return asksheet.DrawFact(u.MenusOf(), gtx, &f, w.At(id, factID), it.Off, cw.LookKindW)
				}
				ink := theme.TextDim
				if f.Lost {
					ink = theme.Danger
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(layout.Spacer{Width: unit.Dp(float32(cw.LookKindW)/gtx.Metric.PxPerDp) + asksheet.KindGap}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = 0
								said := func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
									l.MaxLines = 2
									return u.Area(w.At(id, factID), l.Layout)(gtx)
								}
								if factID != testFactID {
									return said(gtx)
								}
								if f.Lost {
									return u.StepBefore(gtx, w.At(id, factID), kit.StepFailed, u.Area(w.At(id, factID), u.Said(theme.TextSizeNote, ink, text, w.At(id, factID+"-said"), reasonLines)))
								}
								if t, ok := u.AccountsSrc().AccountTestOf(core.CardTestID(it.ID)); ok && t.OK && !t.Running {
									return u.StepBefore(gtx, w.At(id, factID), kit.StepDone, said)
								}
								return said(gtx)
							}),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.LinkSized(gtx, link, w.At(id, linkID), linkLabel, theme.TextSizeSmall)
							}),
						)
					}),
				)
			})
		}))
	}
	if yours && card.Open() {
		if it.ByUser {
			note("Yours", core.AddedByYou, theme.TextDim, &w.UseIt, ":yours", ":take-out", "Take It Out")
		} else {
			was := uiview.ChangeValueLabel(ch, proposed)
			use := "Use " + was
			if len([]rune(was)) > 16 {
				use = "Use It"
			}
			note("Proposed", u.CardCallee(card)+" proposed "+was, theme.TextDim, &w.UseIt, ":yours", ":use-it", use)
		}
	}
	if words.Yours != "" {
		note("Yours", words.Yours, theme.TextDim, nil, ":yours-stays", "", "")
	}
	if strings.HasPrefix(ch.Key, core.AccountNameKeyPrefix) && ch.ThisMac() && ch.Lets != "" {
		note("Spaces", ch.Lets, theme.TextDim, nil, ":spaces", "", "")
	}
	if newer, ok := it.Newer[core.ChangeParamValue]; ok && card.Open() {
		use, ok := r.Use[core.ChangeParamValue]
		if !ok {
			use = &widget.Clickable{}
			r.Use[core.ChangeParamValue] = use
		}
		note("Newer", u.CardCallee(card)+" proposed something else: "+uiview.ChangeValueLabel(ch, newer)+" · your value stays", theme.TextDim, use, ":newer", ":use", "Use This")
	}
	if since, ok := it.ChangedSince(); ok && card.Open() {
		note("Changed since", "changed since the proposal: now "+since, theme.Danger, &w.ReadAgain, ":since", ":read-again", "Read Again")
	}
	if acc, ok := proposedAccount(it, ch); ok && card.Open() && u.AccountsSrc() != nil {
		if w.Test.Clicked(gtx) {
			u.AccountsSrc().TestAccount(acc, "")
		}
		text, ink, label := u.cardTestWords(acc.ID)
		note("Test", text, ink, &w.Test, testFactID, ":test-btn", label)
		if t, ok := u.AccountsSrc().AccountTestOf(acc.ID); ok && settingsview.TestOutputShown(t) && u.dialog.kind == uiview.DialogNone {
			if w.TestOutput.Clicked(gtx) {
				u.sink.Push(core.OpenOutputTab{Name: settingsview.TestOutputName(acc), Text: t.Output})
			}
			below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(layout.Spacer{Width: unit.Dp(float32(cw.LookKindW)/gtx.Metric.PxPerDp) + asksheet.KindGap}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &w.TestOutput, w.At(id, ":test")+":open-output", "Open Output in a Tab", theme.TextSizeSmall)
						}),
					)
				})
			}))
		}
	}
	if card.Open() && it.Problem != "" && !(ch.Secret && it.Problem == core.SecretWaits) {
		note("Can't yet", uiview.UpperFirst(it.Problem), theme.Danger, nil, ":problem", "", "")
	}
	if len(below) > 0 {
		row.Sub = ""
		row.Below = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, below...)
		}
	}
	if wrote := it.Param(core.ChangeParamTeamWrote); team && wrote != "" && len(below) == 0 {
		row.Below = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(layout.Spacer{Width: unit.Dp(float32(cw.LookKindW)/gtx.Metric.PxPerDp) + asksheet.KindGap}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.CautionBefore(gtx, w.At(id, ":wrote"), u.Area(w.At(id, ":wrote"), u.NoteColour(wrote, uiview.SbAmber())))
					}),
				)
			})
		}
	}
	return u.Area(x.SecID("change", ""), func(gtx layout.Context) layout.Dimensions {
		return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
	})(gtx)
}

const testFactID = ":test"

const reasonLines = 6

func proposedAccount(it core.ApprovalItem, ch core.SettingChange) (core.Account, bool) {
	var name string
	switch {
	case strings.HasPrefix(ch.Key, core.MacAccountKeyPrefix) && ch.ThisMac():
		name = strings.TrimPrefix(ch.Key, core.MacAccountKeyPrefix)
	case !ch.ThisMac() && strings.HasPrefix(ch.Key, "accounts."):
		parts := spacefile.SplitPath(ch.Key)
		if len(parts) != 2 {
			return core.Account{}, false
		}
		name = parts[1]
	default:
		return core.Account{}, false
	}
	acc, err := spacefile.ParseAccount(name, ch.Value)
	if err != nil {
		return core.Account{}, false
	}
	acc.ID = core.CardTestID(it.ID)
	if !ch.ThisMac() {
		acc.SpaceID = ch.SpaceID
	}
	return acc, true
}

func (u *UI) cardTestWords(id core.ID) (string, kit.Colour, string) {
	t, ok := u.AccountsSrc().AccountTestOf(id)
	switch {
	case !ok:
		return "Not tested yet", theme.TextDim, "Test"
	case t.Running:
		return "Testing…", theme.TextDim, "Test"
	case t.OK:
		return t.Line, theme.TextDim, "Test Again"
	}
	return t.Line, theme.Danger, "Test Again"
}
