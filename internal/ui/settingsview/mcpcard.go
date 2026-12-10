package settingsview

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type mcpSchemaProp struct {
	Type        any      `json:"type"`
	Description string   `json:"description"`
	Enum        []any    `json:"enum"`
	Format      string   `json:"format"`
	MaxLength   *int     `json:"maxLength"`
	Items       any      `json:"items"`
	Properties  any      `json:"properties"`
	AnyOf       []any    `json:"anyOf"`
	OneOf       []any    `json:"oneOf"`
	Examples    []any    `json:"examples"`
	Default     any      `json:"default"`
	Required    []string `json:"required"`
}

func (p mcpSchemaProp) typ() string {
	switch t := p.Type.(type) {
	case string:
		return t
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok && s != "null" {
				return s
			}
		}
	}
	return ""
}

func (u *SettingsView) McpToolOf(it core.ApprovalItem) (mcp.Tool, bool) {
	if u.McpSrc == nil || it.Param("url") == "" {
		return mcp.Tool{}, false
	}
	name := it.Param(core.MCPParamTool)
	for _, t := range u.McpSrc.MCPTools(it.Param("url")) {
		if t.Name == name {
			return t, true
		}
	}
	return mcp.Tool{}, false
}

func (u *SettingsView) McpFieldsOf(it core.ApprovalItem) []uiview.McpField {
	var schema struct {
		Properties map[string]mcpSchemaProp `json:"properties"`
		Required   []string                 `json:"required"`
	}
	if t, ok := u.McpToolOf(it); ok && len(t.Schema) > 0 {
		_ = json.Unmarshal(t.Schema, &schema)
	}
	sent := map[string]bool{}
	for k := range it.Params {
		if name, ok := strings.CutPrefix(k, "arg."); ok {
			sent[name] = true
		}
	}
	var names []string
	for _, r := range schema.Required {
		if sent[r] && !slices.Contains(names, r) {
			names = append(names, r)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(sent)) {
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	out := make([]uiview.McpField, 0, len(names))
	for _, n := range names {
		p, known := schema.Properties[n]
		v := it.Param("arg." + n)
		f := uiview.McpField{Key: "arg." + n, Label: n}
		var notes []string
		switch typ := p.typ(); {
		case typ == "boolean" || !known && (v == "true" || v == "false"):
			f.Check = true
		case typ == "object" || typ == "array":
			f.Multi = true
			notes = append(notes, typ+", as JSON")
		case typ == "string" || typ == "" && known:
			long := p.MaxLength == nil || *p.MaxLength > 120
			f.Multi = len(p.Enum) == 0 && long && (strings.Contains(v, "\n") || utf8.RuneCountInString(v) > 60 || mcpTextName(n))
			if typ != "" {
				notes = append(notes, typ)
			}
		case !known:
			f.Multi = strings.Contains(v, "\n") || utf8.RuneCountInString(v) > 60
		default:
			notes = append(notes, typ)
		}
		if slices.Contains(schema.Required, n) {
			notes = append(notes, "required")
		}
		if len(p.Enum) > 0 {
			var opts []string
			for _, e := range p.Enum {
				b, _ := json.Marshal(e)
				opts = append(opts, strings.Trim(string(b), `"`))
			}
			notes = append(notes, "one of "+strings.Join(opts, ", "))
		}
		if d := strings.TrimSpace(p.Description); d != "" {
			notes = append(notes, uiview.FirstLineOf(d))
		}
		f.Note = strings.Join(notes, " · ")
		out = append(out, f)
	}
	return out
}

func mcpTextName(n string) bool {
	n = strings.ToLower(n)
	for _, w := range []string{"text", "body", "content", "message", "description", "comment", "markdown", "html"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

func (u *SettingsView) McpWhyAsks(card core.ApprovalCard, it core.ApprovalItem) string {
	if why := it.Param(core.MCPParamWhy); why != "" {
		return "Asks: " + why + "."
	}
	if it.Param(core.MCPParamTier) == core.MCPTierDestructive {
		return "Asks: its server marks it destructive."
	}
	return "Asks because its server doesn't mark it read-only."
}

func mcpCheckOf(r *uiview.ApprovalRow, key string) *widget.Bool {
	if r.Bools == nil {
		r.Bools = map[string]*widget.Bool{}
	}
	b, ok := r.Bools[key]
	if !ok {
		b = &widget.Bool{}
		r.Bools[key] = b
	}
	return b
}

func (u *SettingsView) mcpFixedWhy(id string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 58, Top: 2}.Layout(gtx, u.Area(id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Not editable: the call is sent with it as it stands").Layout))
	})
}

func (u *SettingsView) McpForm(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, large bool) []layout.FlexChild {
	var form []layout.FlexChild
	for _, f := range u.McpFieldsOf(it) {
		f := f
		if f.Check {
			b := mcpCheckOf(r, f.Key)
			editable := card.Open() && slices.Contains(it.Editable, f.Key)
			if b.Update(gtx) && editable {
				v := "false"
				if b.Value {
					v = "true"
				}
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: f.Key, Value: v})
			} else {
				b.Value = it.Param(f.Key) == "true"
			}
			u.NoteDrawn(card.ID, it.ID, f.Key, it.Param(f.Key))
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !editable {
					gtx = gtx.Disabled()
				}
				label := f.Label
				if f.Note != "" {
					label += " · " + f.Note
				}
				return layout.Inset{Top: 4}.Layout(gtx, u.CheckboxSmall(id+":"+f.Key, b, label))
			}))
			if !editable {
				form = append(form, u.mcpFixedWhy(id+":"+f.Key+":why"))
			}
			continue
		}
		ed, editable := u.FieldOf(card, it, r, f.Key, f.Multi)
		pf := uiview.ParamField{Key: f.Key, Label: f.Label, Multi: f.Multi}
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ParamRow(gtx, id+":"+f.Key, pf, ed, editable, large)
			})
		}))
		if !editable {
			form = append(form, u.mcpFixedWhy(id+":"+f.Key+":why"))
		}
		if f.Note != "" {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 58, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.Note)
					l.MaxLines = 2
					return l.Layout(gtx)
				})
			}))
		}
		if newer, ok := it.Newer[f.Key]; ok && card.Open() {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CompareRow(gtx, card, r, id+":"+f.Key, f.Key, newer)
			}))
		}
	}
	return form
}
