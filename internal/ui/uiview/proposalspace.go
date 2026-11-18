package uiview

import (
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const ProposedSpacePrefix = "proposed:"

func IsProposedSpace(id core.ID) bool { return strings.HasPrefix(string(id), ProposedSpacePrefix) }

func ProposedSpaceRow(card core.ApprovalCard, id core.ID) (core.ApprovalItem, bool) {
	if !IsProposedSpace(id) {
		return core.ApprovalItem{}, false
	}
	it, ok := card.Item(core.ID(strings.TrimPrefix(string(id), ProposedSpacePrefix)))
	if !ok || it.Off || !core.ProposesSpace(it) {
		return core.ApprovalItem{}, false
	}
	return it, true
}

func (p *ProposalWin) NameEditor(id core.ID) *widget.Editor {
	if p.names == nil {
		p.names = map[core.ID]*widget.Editor{}
	}
	ed := p.names[id]
	if ed == nil {
		ed = &widget.Editor{SingleLine: true, Submit: true}
		p.names[id] = ed
	}
	return ed
}
