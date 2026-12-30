package uiview

import (
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"go.yaml.in/yaml/v3"
)

func ListWords(text string) string {
	if !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "{") {
		return text
	}
	var items []string
	if yaml.Unmarshal([]byte(text), &items) == nil && len(items) > 0 {
		return strings.Join(items, ", ")
	}
	if n, ok := StructuredNode(text); ok {
		return NodeWords(n)
	}
	return text
}

func StructuredNode(text string) (*yaml.Node, bool) {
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

func NodeWords(n *yaml.Node) string {
	nested := func(c *yaml.Node) string {
		if c.Kind == yaml.ScalarNode || c.Kind == yaml.SequenceNode && len(c.Content) == 1 && c.Content[0].Kind == yaml.ScalarNode {
			return NodeWords(c)
		}
		return "(" + NodeWords(c) + ")"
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
				items = append(items, NodeWords(c))
				continue
			}
			items = append(items, nested(c))
		}
		return strings.Join(items, sep)
	}
	return n.Value
}

func ChangePlace(ch core.SettingChange) (place, label string) {
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			return "", ch.Label
		}
		return r.Page, r.PlaceOf(ch.Label)
	}
	page := "Sandbox"
	if r, ok := spacesettings.Find(ch.Key); ok {
		page = r.Page()
	}
	return ch.SpaceName + " › " + page, ch.Label
}

const LoosensWord = "loosens · "

func LoosensLine(ch core.SettingChange) string {
	return LoosensWord + kit.CmpOr(ch.Lets, kit.CmpOr(ChangeHelp(ch), "bento can't judge this change, so it counts as looser"))
}

func ChangeHelp(ch core.SettingChange) string {
	help := ""
	if ch.ThisMac() && ch.Side == "" {
		if r, ok := appsettings.Find(ch.Key); ok {
			help = r.Help
		}
	} else if r, ok := spacesettings.Find(ch.Key); ok {
		help = r.Help
	}
	return kit.LowerFirst(strings.TrimSuffix(strings.TrimSpace(help), "."))
}

func ChangeSource(ch core.SettingChange) spacesettings.Source {
	switch {
	case ch.ThisMac():
		return spacesettings.ThisMac
	case ch.Side == core.SideTeam:
		return spacesettings.Team
	}
	return spacesettings.You
}

type SettingRowWidgets struct {
	ShowIn, UseIt, ValueBtn, ReadAgain widget.Clickable
	Test                               widget.Clickable
	TestOutput                         widget.Clickable
	ValueMenu                          menus.Menu
	Secret                             widget.Editor
	Sent                               string
	ids                                map[string]string
	idsFor                             string
	words                              SettingWords
	wordsOf                            core.SettingChange
	hasWords                           bool
	List                               *widget.Editor
	ListSeen, ListSent                 string
	Value                              widget.Clickable
	Editing, Focused                   bool
}

func (w *SettingRowWidgets) At(id, suffix string) string {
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

type SettingWords struct {
	Place, Label, Old, Now, Loosens, Tightens, Why string
	Yours                                          string
	Pick                                           string
	Choices                                        bool
}

func (w *SettingRowWidgets) WordsFor(ch core.SettingChange) *SettingWords {
	if w.hasWords && w.wordsOf == ch {
		return &w.words
	}
	w.hasWords, w.wordsOf = true, ch
	x := SettingWords{Old: ListWords(kit.CmpOr(ch.OldLabel, ChangeValueLabel(ch, ch.Old))), Now: ListWords(kit.CmpOr(ch.ValueLabel, ChangeValueLabel(ch, ch.Value)))}
	x.Place, x.Label = ChangePlace(ch)
	x.Pick = ChangeValueLabel(ch, ch.Value)
	if ch.Value == "" && ch.After != "" {
		x.Pick = x.Now
	}
	switch {
	case ch.Secret:
		x.Loosens = LoosensWord + kit.CmpOr(ch.Lets, "the agents get this secret: its value goes to your Keychain, the file names the item, and the Concierge never sees it")
	case ch.Looser():
		x.Loosens = LoosensLine(ch)
	case ch.Direction == core.DirectionTighter:
		x.Tightens = "tightens · " + kit.CmpOr(ch.Lets, ChangeHelp(ch))
	}
	if ch.Why != "" {
		x.Why = "why: " + ch.Why
	}
	if ch.Yours != "" {
		x.Yours = "space.local.yml's " + ChangeValueLabel(ch, ch.Yours) + " stays in effect for you: this changes what teammates get"
	}
	x.Choices = changeHasChoices(ch)
	w.words = x
	return &w.words
}

func changeHasChoices(ch core.SettingChange) bool {
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		return ok && (r.Type == appsettings.Switch || r.Type == appsettings.OneOf)
	}
	r, ok := spacesettings.Find(ch.Key)
	return ok && len(r.Choices()) > 0
}

type settingChoice struct{ Value, Label string }

func ChangeChoices(s *core.State, ch core.SettingChange) []settingChoice {
	var out []settingChoice
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			return nil
		}
		for _, v := range r.ValuesOn(s, ch.Key) {
			out = append(out, settingChoice{Value: v, Label: r.ValueLabel(v)})
		}
		return out
	}
	r, ok := spacesettings.Find(ch.Key)
	if !ok {
		return nil
	}
	for _, c := range r.Choices() {
		out = append(out, settingChoice{Value: c.Value, Label: c.Label})
	}
	return out
}

func ChangeValueLabel(ch core.SettingChange, v string) string {
	if ch.ThisMac() {
		if r, ok := appsettings.Find(ch.Key); ok {
			return kit.CmpOr(r.ValueLabel(v), "not set")
		}
		return kit.CmpOr(v, "not set")
	}
	if r, ok := spacesettings.Find(ch.Key); ok {
		return ListWords(r.ValueLabel(v))
	}
	return kit.CmpOr(v, "not set")
}
