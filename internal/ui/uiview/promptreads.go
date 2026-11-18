package uiview

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (p *PromptDraw) GroupRefs() []core.AskRef {
	refs := make([]core.AskRef, len(p.Group))
	for i, m := range p.Group {
		refs[i] = m.Ref
	}
	return refs
}

func (p *PromptDraw) inGroup(ref core.AskRef) bool {
	return slices.ContainsFunc(p.Group, func(m PromptAsk) bool { return m.Ref == ref })
}

func GroupObjects(group []PromptAsk) []string {
	out := make([]string, len(group))
	for i, m := range group {
		out[i] = m.Read.Object()
	}
	return out
}
