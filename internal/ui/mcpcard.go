package ui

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
)

type mcpField struct {
	key, label string
	multi      bool
	check      bool
	note       string
}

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

func (u *UI) mcpToolOf(it core.ApprovalItem) (mcp.Tool, bool) {
	if u.mcpSrc == nil || it.Param("url") == "" {
		return mcp.Tool{}, false
	}
	name := it.Param(core.MCPParamTool)
	for _, t := range u.mcpSrc.MCPTools(it.Param("url")) {
		if t.Name == name {
			return t, true
		}
	}
	return mcp.Tool{}, false
}

func (u *UI) mcpFieldsOf(it core.ApprovalItem) []mcpField {
	var schema struct {
		Properties map[string]mcpSchemaProp `json:"properties"`
		Required   []string                 `json:"required"`
	}
	if t, ok := u.mcpToolOf(it); ok && len(t.Schema) > 0 {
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
	out := make([]mcpField, 0, len(names))
	for _, n := range names {
		p, known := schema.Properties[n]
		v := it.Param("arg." + n)
		f := mcpField{key: "arg." + n, label: n}
		var notes []string
		switch typ := p.typ(); {
		case typ == "boolean" || !known && (v == "true" || v == "false"):
			f.check = true
		case typ == "object" || typ == "array":
			f.multi = true
			notes = append(notes, typ+", as JSON")
		case typ == "string" || typ == "" && known:
			long := p.MaxLength == nil || *p.MaxLength > 120
			f.multi = len(p.Enum) == 0 && long && (strings.Contains(v, "\n") || utf8.RuneCountInString(v) > 60 || mcpTextName(n))
			if typ != "" {
				notes = append(notes, typ)
			}
		case !known:
			f.multi = strings.Contains(v, "\n") || utf8.RuneCountInString(v) > 60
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
			notes = append(notes, firstLineOf(d))
		}
		f.note = strings.Join(notes, " · ")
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

func (u *UI) mcpWhyAsks(card core.ApprovalCard, it core.ApprovalItem) string {
	if why := it.Param(core.MCPParamWhy); why != "" {
		return "Asks: " + why + "."
	}
	if it.Param(core.MCPParamTier) == core.MCPTierDestructive {
		return "Asks: its server marks it destructive."
	}
	return "Asks because its server doesn't mark it read-only."
}

func mcpCheckOf(r *approvalRow, key string) *widget.Bool {
	if r.bools == nil {
		r.bools = map[string]*widget.Bool{}
	}
	b, ok := r.bools[key]
	if !ok {
		b = &widget.Bool{}
		r.bools[key] = b
	}
	return b
}

func (u *UI) mcpForm(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string, large bool) []layout.FlexChild {
	var form []layout.FlexChild
	for _, f := range u.mcpFieldsOf(it) {
		f := f
		if f.check {
			b := mcpCheckOf(r, f.key)
			editable := card.Open() && slices.Contains(it.Editable, f.key)
			if b.Update(gtx) && editable {
				v := "false"
				if b.Value {
					v = "true"
				}
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: f.key, Value: v})
			} else {
				b.Value = it.Param(f.key) == "true"
			}
			u.noteDrawn(card.ID, it.ID, f.key, it.Param(f.key))
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !editable {
					gtx = gtx.Disabled()
				}
				label := f.label
				if f.note != "" {
					label += " · " + f.note
				}
				return layout.Inset{Top: 4}.Layout(gtx, u.checkboxSmall(id+":"+f.key, b, label))
			}))
			continue
		}
		ed, editable := u.fieldOf(card, it, r, f.key, f.multi)
		pf := paramField{key: f.key, label: f.label, multi: f.multi}
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.paramRow(gtx, id+":"+f.key, pf, ed, editable, large)
			})
		}))
		if f.note != "" {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 58, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.note)
					l.MaxLines = 2
					return l.Layout(gtx)
				})
			}))
		}
		if newer, ok := it.Newer[f.key]; ok && card.Open() {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.compareRow(gtx, card, r, id+":"+f.key, f.key, newer)
			}))
		}
	}
	return form
}
