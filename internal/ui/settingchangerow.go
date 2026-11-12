package ui

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type CardSecrets interface {
	PasteSecret(item core.ID, value string)
}

func (u *UI) SetCardSecrets(s CardSecrets) { u.cardSecrets = s }

type settingRowWidgets struct {
	showIn, useIt, valueBtn, readAgain widget.Clickable
	valueMenu                          menu
	secret                             widget.Editor
	sent                               string
	ids                                map[string]string
	idsFor                             string
	words                              settingWords
	wordsOf                            core.SettingChange
	hasWords                           bool
	list                               *widget.Editor
	listSeen, listSent                 string
}

func (w *settingRowWidgets) at(id, suffix string) string {
	if w.idsFor != id {
		w.idsFor, w.ids = id, map[string]string{}
	}
	l, ok := w.ids[suffix]
	if !ok {
		l = id + suffix
		w.ids[suffix] = l
	}
	return l
}

type settingWords struct {
	place, label, old, now, loosens, tightens, why string
	yours                                          string
	pick                                           string
	choices                                        bool
}

func (w *settingRowWidgets) wordsFor(ch core.SettingChange) *settingWords {
	if w.hasWords && w.wordsOf == ch {
		return &w.words
	}
	w.hasWords, w.wordsOf = true, ch
	x := settingWords{old: listWords(cmpOr(ch.OldLabel, changeValueLabel(ch, ch.Old))), now: listWords(cmpOr(ch.ValueLabel, changeValueLabel(ch, ch.Value)))}
	x.place, x.label = changePlace(ch)
	x.pick = changeValueLabel(ch, ch.Value)
	if ch.Value == "" && ch.After != "" {
		x.pick = x.now
	}
	switch {
	case ch.Secret:
		x.loosens = "⚠ loosens · " + cmpOr(ch.Lets, "the agents get this secret: its value goes to your Keychain, the file names the item, and the Concierge never sees it")
	case ch.Looser():
		x.loosens = loosensLine(ch)
	case ch.Direction == core.DirectionTighter:
		x.tightens = "tightens · " + cmpOr(ch.Lets, changeHelp(ch))
	}
	if ch.Why != "" {
		x.why = "why: " + ch.Why
	}
	if ch.Yours != "" {
		x.yours = "yours (" + changeValueLabel(ch, ch.Yours) + ") stays in effect for you: this changes what teammates get"
	}
	x.choices = len(changeChoices(ch)) > 0
	w.words = x
	return &w.words
}

type settingChoice struct{ value, label string }

func changeChoices(ch core.SettingChange) []settingChoice {
	var out []settingChoice
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			return nil
		}
		for _, v := range r.Values() {
			out = append(out, settingChoice{v, r.ValueLabel(v)})
		}
		return out
	}
	r, ok := spacesettings.Find(ch.Key)
	if !ok {
		return nil
	}
	for _, c := range r.Choices() {
		out = append(out, settingChoice{c.Value, c.Label})
	}
	return out
}

func changeValueLabel(ch core.SettingChange, v string) string {
	if ch.ThisMac() {
		if r, ok := appsettings.Find(ch.Key); ok {
			return cmpOr(r.ValueLabel(v), "not set")
		}
		return cmpOr(v, "not set")
	}
	if r, ok := spacesettings.Find(ch.Key); ok {
		return listWords(r.ValueLabel(v))
	}
	return cmpOr(v, "not set")
}

func sizeRowKey(key string) bool {
	r, ok := spacesettings.Find(key)
	return ok && r.SizeRow()
}

func isListValue(text string) bool { return strings.HasPrefix(strings.TrimSpace(text), "[") }

func listYAML(typed string) string {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, item := range strings.Split(typed, ",") {
		if item = strings.TrimSpace(item); item != "" {
			n := &yaml.Node{Kind: yaml.ScalarNode, Value: item, Style: yaml.DoubleQuotedStyle}
			if _, err := strconv.Atoi(item); err == nil {
				n.Style = 0
			}
			seq.Content = append(seq.Content, n)
		}
	}
	if len(seq.Content) == 0 {
		return ""
	}
	b, err := yaml.Marshal(seq)
	if err != nil {
		return typed
	}
	return strings.TrimSpace(string(b))
}

func (u *UI) listValueField(card core.ApprovalCard, it core.ApprovalItem, w *settingRowWidgets, editable bool) *widget.Editor {
	if w.list == nil {
		w.list = &widget.Editor{SingleLine: true}
		w.listSeen = "\x00"
	}
	v := it.Param(core.ChangeParamValue)
	show, read := listWords, listYAML
	if r, ok := spacesettings.Find(it.Param(core.ChangeParamKey)); ok && it.Param(core.ChangeParamSpace) != "" && r.SizeRow() {
		show = func(v string) string {
			if strings.TrimSpace(v) == "" {
				return ""
			}
			return r.ValueLabel(v)
		}
		read = strings.TrimSpace
	}
	same := func(text string) bool {
		return spacefile.SameValue(read(text), v) || strings.TrimSpace(text) == show(v)
	}
	if v != w.listSeen {
		w.listSeen, w.listSent = v, v
		if !same(w.list.Text()) {
			w.list.SetText(show(v))
		}
	}
	w.list.ReadOnly = !editable
	if typed := read(w.list.Text()); editable && !same(w.list.Text()) && typed != w.listSent {
		w.listSent = typed
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: typed})
	}
	u.noteDrawn(card.ID, it.ID, core.ChangeParamValue, v)
	return w.list
}

func listWords(text string) string {
	if !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "{") {
		return text
	}
	var items []string
	if yaml.Unmarshal([]byte(text), &items) == nil && len(items) > 0 {
		return strings.Join(items, ", ")
	}
	if n, ok := structuredNode(text); ok {
		return nodeWords(n)
	}
	return text
}

func structuredValue(text string) bool {
	_, ok := structuredNode(text)
	return ok
}

func structuredNode(text string) (*yaml.Node, bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "[") && !strings.HasPrefix(t, "{") {
		return nil, false
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(t), &doc) != nil || len(doc.Content) == 0 {
		return nil, false
	}
	n := doc.Content[0]
	switch n.Kind {
	case yaml.MappingNode:
		return n, true
	case yaml.SequenceNode:
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return n, true
			}
		}
	}
	return nil, false
}

func nodeWords(n *yaml.Node) string {
	nested := func(c *yaml.Node) string {
		if c.Kind == yaml.ScalarNode || c.Kind == yaml.SequenceNode && len(c.Content) == 1 && c.Content[0].Kind == yaml.ScalarNode {
			return nodeWords(c)
		}
		return "(" + nodeWords(c) + ")"
	}
	switch n.Kind {
	case yaml.ScalarNode:
		switch {
		case n.Tag == "!!bool" && n.Value == "true":
			return "yes"
		case n.Tag == "!!bool" && n.Value == "false":
			return "no"
		}
		return n.Value
	case yaml.MappingNode:
		var pairs []string
		for i := 0; i+1 < len(n.Content); i += 2 {
			pairs = append(pairs, n.Content[i].Value+": "+nested(n.Content[i+1]))
		}
		return strings.Join(pairs, ", ")
	case yaml.SequenceNode:
		sep := ", "
		var items []string
		for _, c := range n.Content {
			if c.Kind == yaml.MappingNode {
				sep = " · "
				items = append(items, nodeWords(c))
				continue
			}
			items = append(items, nested(c))
		}
		return strings.Join(items, sep)
	}
	return n.Value
}

func changePlace(ch core.SettingChange) (place, label string) {
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			return "This Mac", ch.Label
		}
		return "This Mac › " + r.Page, strings.TrimPrefix(ch.Label, r.Page+" › ")
	}
	page := "Sandbox"
	if r, ok := spacesettings.Find(ch.Key); ok {
		page = r.Page()
	}
	return ch.SpaceName + " › " + page, ch.Label
}

func loosensLine(ch core.SettingChange) string {
	return "⚠ loosens · " + cmpOr(ch.Lets, cmpOr(changeHelp(ch), "bento can't judge this change, so it counts as looser"))
}

func changeHelp(ch core.SettingChange) string {
	help := ""
	if ch.ThisMac() && ch.Side == "" {
		if r, ok := appsettings.Find(ch.Key); ok {
			help = r.Help
		}
	} else if r, ok := spacesettings.Find(ch.Key); ok {
		help = r.Help
	}
	return lowerFirst(strings.TrimSuffix(strings.TrimSpace(help), "."))
}

func changeSource(ch core.SettingChange) spacesettings.Source {
	switch {
	case ch.ThisMac():
		return spacesettings.ThisMac
	case ch.Side == core.SideTeam:
		return spacesettings.Team
	}
	return spacesettings.You
}

func (u *UI) showSettingRow(ch core.SettingChange) {
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			u.openSettings()
			return
		}
		for _, p := range settingsPages {
			if p.name == r.Page {
				u.openSettingsAt(p.page)
				return
			}
		}
		u.openSettings()
		return
	}
	sp, ok := u.state.Space(ch.SpaceID)
	if !ok {
		return
	}
	tab := spaceTabSandbox
	if r, ok := spacesettings.Find(ch.Key); ok {
		for _, p := range spacePageOrder {
			if p.name == r.Page() {
				tab = p.tab
			}
		}
	}
	u.openSpaceSettingsAt(sp, tab, ch.Key)
}

type settingHead struct {
	space  core.ID
	place  string
	source spacesettings.Source
}

func (u *UI) settingHeadOf(card core.ApprovalCard, it core.ApprovalItem, large bool) (settingHead, bool) {
	ch, ok := core.SettingChangeOf(it)
	if !ok {
		return settingHead{}, false
	}
	return settingHead{space: ch.SpaceID, place: u.rowOf(card, it, large).setting.wordsFor(ch).place, source: changeSource(ch)}, true
}

func (u *UI) settingHeadPlace(card core.ApprovalCard, it core.ApprovalItem, large bool) (under, off bool) {
	i := -1
	for n := range card.Items {
		if card.Items[n].ID == it.ID {
			i = n
			break
		}
	}
	head, ok := u.settingHeadOf(card, it, large)
	if !ok || i < 0 || !card.Open() {
		return false, it.Off
	}
	if i > 0 {
		if above, ok := u.settingHeadOf(card, card.Items[i-1], large); ok && above == head {
			return true, it.Off
		}
	}
	off = it.Off
	for _, next := range card.Items[i+1:] {
		if h, ok := u.settingHeadOf(card, next, large); !ok || h != head {
			break
		}
		off = off && next.Off
	}
	return false, off
}

func (u *UI) underSettingHead(card core.ApprovalCard, it core.ApprovalItem, large bool) bool {
	if it.Kind != core.KindChangeSetting || !card.Open() {
		return false
	}
	under, _ := u.settingHeadPlace(card, it, large)
	return under
}

func (u *UI) settingChangeOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, large)
	u.rowInput(gtx, card, it, r)
	w := &r.setting
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	ch, _ := core.SettingChangeOf(it)
	if w.showIn.Clicked(gtx) {
		u.showSettingRow(ch)
	}
	proposed, yours := valueYours(it)
	if w.useIt.Clicked(gtx) && yours && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: proposed})
	}
	if w.readAgain.Clicked(gtx) && card.Open() {
		u.sink.Push(core.ReadCardAgain{CardID: card.ID})
	}
	words := w.wordsFor(ch)
	place, label := words.place, words.label
	yoursLine := core.AddedByYou
	if !it.ByUser && yours {
		yoursLine = "the Concierge proposed " + changeValueLabel(ch, proposed)
	}
	ink := theme.Text
	if it.Off {
		ink = theme.TextFaint
	}
	x := &rowView{card: card, it: it, r: r, id: id, wide: large}
	under, headOff := u.settingHeadPlace(card, it, large)
	head := func(gtx layout.Context) layout.Dimensions {
		headInk := theme.Text
		if headOff {
			headInk = theme.TextFaint
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(layout.Spacer{Width: 24}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.settings, 15, theme.TextDim)
			}),
			hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSize, headInk, place)
				l.MaxLines = 1
				return u.area(w.at(id, ":title"), l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.sourceTag(gtx, w.at(id, ":tag"), changeSource(ch))
				})
			}),
		)
	}
	change := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.area(w.at(id, ":label"), func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSizeNote, ink, label)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			vspace(3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.changeValues(gtx, card, it, ch, r, id)
			}),
		}
		if yours && card.Open() {
			children = append(children, vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.cardTag(gtx, "Yours", sourceInk(spacesettings.You))
					}),
					hspace(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.area(w.at(id, ":yours"), func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, sourceInk(spacesettings.You), yoursLine)
								l.MaxLines = 1
								return l.Layout(gtx)
							})),
							hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if it.ByUser {
									return u.link(gtx, &w.useIt, w.at(id, ":take-out"), "Take It Out")
								}
								return u.link(gtx, &w.useIt, w.at(id, ":use-it"), "Use It")
							}),
						)
					}),
				)
			}))
		}
		if newer, ok := it.Newer[core.ChangeParamValue]; ok && card.Open() {
			use, ok := r.use[core.ChangeParamValue]
			if !ok {
				use = &widget.Clickable{}
				r.use[core.ChangeParamValue] = use
			}
			children = append(children, vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area(w.at(id, ":newer"), u.noteColour(u.cardCallee(card)+" proposed something else: "+changeValueLabel(ch, newer)+" · your value stays", theme.TextDim))),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, use, w.at(id, ":use"), "Use This") }),
				)
			}))
		}
		if since, ok := it.ChangedSince(); ok && card.Open() {
			children = append(children, vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area(w.at(id, ":since"), u.noteColour("changed since the proposal: now "+since, theme.Danger))),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &w.readAgain, w.at(id, ":read-again"), "Read Again")
					}),
				)
			}))
		}
		if card.Open() && it.Problem != "" {
			ink := theme.Danger
			if ch.Secret && it.Problem == core.SecretWaits {
				ink = theme.Batch
			}
			children = append(children, vspace(3), layout.Rigid(u.area(w.at(id, ":problem"), u.noteColour(upperFirst(it.Problem), ink))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	effect := func(gtx layout.Context) layout.Dimensions {
		var lines []layout.FlexChild
		switch {
		case words.loosens != "":
			lines = append(lines, layout.Rigid(u.area(w.at(id, ":loosens"), u.noteColour(words.loosens, theme.Batch))))
		case words.tightens != "":
			lines = append(lines, layout.Rigid(u.area(w.at(id, ":tightens"), u.noteColour(words.tightens, theme.PROpen))))
		}
		if ch.Effect != "" {
			lines = append(lines, layout.Rigid(u.area(w.at(id, ":reach"), u.noteColour(ch.Effect, theme.TextDim))))
		}
		if words.yours != "" {
			lines = append(lines, layout.Rigid(u.area(w.at(id, ":yours-stays"), u.noteColour(words.yours, sourceInk(spacesettings.You)))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	links := func(gtx layout.Context) layout.Dimensions {
		var parts []layout.FlexChild
		if u.suggestShown(card, it) {
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &r.suggest, w.at(id, ":suggest"), "Suggest a Change…", theme.TextSizeSmall)
			}), hspace(14))
		}
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, &w.showIn, w.at(id, ":show-in-settings"), "Show in Settings ›", theme.TextSizeSmall)
		}))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, parts...)
	}
	body := []layout.FlexChild{
		layout.Rigid(u.area(x.secID("change", ""), change)),
		vspace(4),
		layout.Rigid(u.area(x.secID("effect", ""), effect)),
	}
	if ch.Why != "" {
		body = append(body, vspace(2), layout.Rigid(u.area(x.secID("why", ""), func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words.why)
			l.MaxLines = 3
			return u.area(w.at(id, ":why"), l.Layout)(gtx)
		})))
	}
	body = append(body, vspace(6), layout.Rigid(links))
	gutter := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(46)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ic, c := u.icons.checked, theme.Accent
				if it.Off {
					ic, c = u.icons.unchecked, theme.TextFaint
				}
				return r.tick.Layout(gtx, labelled(w.at(id, ":tick"), func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, ic, 16, c)
				}))
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if _, steps := card.TeamCommitRow(); steps {
					return u.stepNumber(gtx, stepOf(card, it), theme.TextDim)
				}
				return layout.Dimensions{}
			}),
		)
	}
	top, gap := unit.Dp(6), unit.Dp(4)
	if under {
		top, gap = 2, 0
	}
	return layout.Inset{Left: 12, Right: 12, Top: top, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if under {
					return layout.Dimensions{}
				}
				return head(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(gutter),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sug := u.rowSuggestion(card, it, r, id, large, 46); sug != nil {
					return sug(gtx)
				}
				return layout.Dimensions{}
			}),
		)
	})
}

func (u *UI) changeValues(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, r *approvalRow, id string) layout.Dimensions {
	w := &r.setting
	words := w.wordsFor(ch)
	old := words.old
	editable := card.Open() && slices.Contains(it.Editable, core.ChangeParamValue)
	after := func(gtx layout.Context) layout.Dimensions {
		switch {
		case ch.Secret:
			return u.secretField(gtx, card, it, w, id)
		case structuredValue(ch.Value) || structuredValue(ch.Old):
			l := u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, words.now)
			l.MaxLines = 4
			return u.area(w.at(id, ":value"), l.Layout)(gtx)
		case !editable:
			return u.area(w.at(id, ":value"), u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, words.now).Layout)(gtx)
		}
		if words.choices {
			w.valueMenu.area.Activation = pointer.ButtonPrimary
			w.valueBtn.Clicked(gtx)
			now := it.Param(core.ChangeParamValue)
			return w.valueMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				width := min(250, int(float32(gtx.Constraints.Max.X)/gtx.Metric.PxPerDp))
				return u.dropdown(gtx, &w.valueBtn, w.at(id, ":value"), words.pick, width)
			}, func() []menuItem {
				choices := changeChoices(ch)
				items := make([]menuItem, 0, len(choices))
				for _, c := range choices {
					c := c
					items = append(items, menuItem{id: "value:" + c.value, label: c.label, ticked: c.value == now, action: func() {
						if c.value != now {
							u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: c.value})
						}
					}})
				}
				return items
			})
		}
		var ed *widget.Editor
		if isListValue(ch.Value) || isListValue(ch.Old) || !ch.ThisMac() && sizeRowKey(ch.Key) {
			ed = u.listValueField(card, it, w, editable)
		} else {
			ed, _ = u.fieldOf(card, it, r, core.ChangeParamValue, false)
		}
		u.textField(ed, areaConcierge)
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		return u.inputBox(gtx, fieldBorder(gtx, ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			es := u.editor(ed, "")
			es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextSelection
			return u.area(w.at(id, ":value"), es.Layout)(gtx)
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.area(w.at(id, ":old"), u.struck(old, theme.TextDim))),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "  →  ").Layout),
		layout.Flexed(1, after),
	)
}

func (u *UI) secretField(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, w *settingRowWidgets, id string) layout.Dimensions {
	ed := &w.secret
	ed.SingleLine, ed.Mask = true, '•'
	ed.ReadOnly = !card.Open()
	u.textField(ed, areaConcierge)
	text := ed.Text()
	pasted := strings.TrimSpace(text) != ""
	if card.Open() && text != w.sent {
		w.sent = text
		if u.cardSecrets != nil {
			u.cardSecrets.PasteSecret(it.ID, text)
		}
	}
	if card.Open() && pasted == (it.Problem == core.SecretWaits) {
		u.sink.Push(core.MarkSecretPasted{CardID: card.ID, ItemID: it.ID, Pasted: pasted})
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
	gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
	return u.inputBox(gtx, fieldBorder(gtx, ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.editor(ed, "Paste the value")
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
		return u.area(w.at(id, ":secret"), es.Layout)(gtx)
	})
}

func fieldBorder(gtx layout.Context, ed *widget.Editor) colour {
	if gtx.Source.Focused(ed) {
		return theme.Accent
	}
	return theme.BorderLight
}

func (u *UI) struck(text string, c colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, c, text)
		l.MaxLines = 1
		dims := l.Layout(gtx)
		y := dims.Size.Y * 11 / 20
		fillRectAt(gtx, image.Rect(0, y, dims.Size.X, y+max(1, gtx.Dp(1))), c)
		return dims
	}
}
