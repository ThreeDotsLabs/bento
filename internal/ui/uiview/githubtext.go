package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func (r *ApprovalRow) Preview(key string) *WritePreview {
	if r.previews == nil {
		r.previews = map[string]*WritePreview{}
	}
	wp, ok := r.previews[key]
	if !ok {
		wp = &WritePreview{Preview: true}
		r.previews[key] = wp
	}
	return wp
}

type NotePlace struct {
	Card, Agent core.ID
	Ref, Field  string
}

func (p NotePlace) TakesNotes() bool { return p.Card != "" && p.Agent != "" }
