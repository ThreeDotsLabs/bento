package ui

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CardSecrets interface {
	PasteSecret(item core.ID, value string)
}

func (u *UI) SetCardSecrets(s CardSecrets) { u.cardSecrets = s }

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

func (u *UI) listValueField(card core.ApprovalCard, it core.ApprovalItem, w *uiview.SettingRowWidgets, editable bool) *widget.Editor {
	if w.List == nil {
		w.List = &widget.Editor{SingleLine: true}
		w.ListSeen = "\x00"
	}
	v := it.Param(core.ChangeParamValue)
	show, read := uiview.ListWords, listYAML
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
	if v != w.ListSeen {
		w.ListSeen, w.ListSent = v, v
		if !same(w.List.Text()) {
			w.List.SetText(show(v))
		}
	}
	w.List.ReadOnly = !editable
	if typed := read(w.List.Text()); editable && !same(w.List.Text()) && typed != w.ListSent {
		w.ListSent = typed
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: typed})
	}
	u.NoteDrawn(card.ID, it.ID, core.ChangeParamValue, v)
	return w.List
}

func structuredValue(text string) bool {
	_, ok := uiview.StructuredNode(text)
	return ok
}

func (u *UI) ShowSettingRow(ch core.SettingChange) {
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			u.OpenSettingsWhereItWas()
			return
		}
		for _, p := range uiview.SettingsPages {
			if p.Name == r.Page {
				u.OpenSettingsAt(p.Page)
				return
			}
		}
		u.OpenSettingsWhereItWas()
		return
	}
	sp, ok := u.state.Space(ch.SpaceID)
	if !ok {
		return
	}
	tab := uiview.SpaceTabSandbox
	if r, ok := spacesettings.Find(ch.Key); ok {
		for _, p := range uiview.SpacePageOrder {
			if p.Name == r.Page() {
				tab = p.Tab
			}
		}
	}
	u.OpenSpaceSettingsAt(sp, tab, ch.Key)
}

func (u *UI) UnderSettingHead(card core.ApprovalCard, it core.ApprovalItem, large bool) bool {
	return false
}

func (u *UI) changeValueControl(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, r *uiview.ApprovalRow, id string) layout.Dimensions {
	w := &r.Setting
	words := w.WordsFor(ch)
	editable := card.Open() && slices.Contains(it.Editable, core.ChangeParamValue)
	{
		switch {
		case ch.Secret:
			return u.secretField(gtx, card, it, w, id)
		case structuredValue(ch.Value) || structuredValue(ch.Old):
			l := u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, words.Now)
			l.MaxLines = 4
			return u.Area(w.At(id, ":value"), l.Layout)(gtx)
		case !editable:
			return u.Area(w.At(id, ":value"), u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, words.Now).Layout)(gtx)
		}
		if words.Choices {
			w.ValueMenu.Corner = 6
			w.ValueMenu.Area.Activation = pointer.ButtonPrimary
			w.ValueBtn.Clicked(gtx)
			now := it.Param(core.ChangeParamValue)
			return w.ValueMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				width := min(250, int(float32(gtx.Constraints.Max.X)/gtx.Metric.PxPerDp))
				return u.Dropdown(gtx, &w.ValueBtn, w.At(id, ":value"), words.Pick, width)
			}, func() []menus.MenuItem {
				choices := uiview.ChangeChoices(u.State(), ch)
				items := make([]menus.MenuItem, 0, len(choices))
				for _, c := range choices {
					c := c
					items = append(items, menus.MenuItem{Id: "value:" + c.Value, Label: c.Label, Radio: true, Ticked: c.Value == now, Action: func() {
						if c.Value != now {
							u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: c.Value})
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
			ed, _ = u.FieldOf(card, it, r, core.ChangeParamValue, false)
		}
		u.TextField(ed, uiview.AreaConcierge)
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		return u.InputBox(gtx, fieldBorder(gtx, ed), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			es := u.Editor(ed, "")
			es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextSelection
			return u.Area(w.At(id, ":value"), es.Layout)(gtx)
		})
	}
}

func (u *UI) valueEditor(card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, r *uiview.ApprovalRow) *widget.Editor {
	editable := card.Open() && slices.Contains(it.Editable, core.ChangeParamValue)
	if ch.Secret || structuredValue(ch.Value) || structuredValue(ch.Old) || !editable || r.Setting.WordsFor(ch).Choices {
		return nil
	}
	if isListValue(ch.Value) || isListValue(ch.Old) || !ch.ThisMac() && sizeRowKey(ch.Key) {
		return u.listValueField(card, it, &r.Setting, editable)
	}
	ed, _ := u.FieldOf(card, it, r, core.ChangeParamValue, false)
	return ed
}

func (u *UI) secretField(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, w *uiview.SettingRowWidgets, id string) layout.Dimensions {
	ed := &w.Secret
	ed.SingleLine, ed.Mask = true, '•'
	ed.ReadOnly = !card.Open()
	u.TextField(ed, uiview.AreaConcierge)
	text := ed.Text()
	pasted := strings.TrimSpace(text) != ""
	if card.Open() && text != w.Sent {
		w.Sent = text
		if u.cardSecrets != nil {
			u.cardSecrets.PasteSecret(it.ID, text)
		}
	}
	if card.Open() && pasted == (it.Problem == core.SecretWaits) {
		u.sink.Push(core.MarkSecretPasted{CardID: card.ID, ItemID: it.ID, Pasted: pasted})
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
	gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
	return u.InputBox(gtx, fieldBorder(gtx, ed), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, "Paste the value")
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
		return u.Area(w.At(id, ":secret"), u.FieldEditor(es, kit.FieldCodeAsked))(gtx)
	})
}

func fieldBorder(gtx layout.Context, ed *widget.Editor) kit.Colour {
	if gtx.Source.Focused(ed) {
		return theme.Accent
	}
	return theme.BorderLight
}

func (u *UI) Struck(text string, c kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, c, text)
		l.MaxLines = 1
		dims := l.Layout(gtx)
		y := dims.Size.Y * 11 / 20
		kit.FillRectAt(gtx, image.Rect(0, y, dims.Size.X, y+max(1, gtx.Dp(1))), c)
		return dims
	}
}
