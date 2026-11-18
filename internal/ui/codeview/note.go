package codeview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type NoteMoving struct{ Wt, Thread core.ID }

func quotesText(ctx core.ThreadContext, quote []string) bool {
	return len(quote) > 0 && (ctx.Kind != core.ContextCard || ctx.Field != "")
}

func NoteOnWords(ctx core.ThreadContext, path string, start, end int) string {
	switch {
	case ctx.Kind == core.ContextCard:
		return core.CardPlaceWords(ctx)
	case end > start:
		return fmt.Sprintf("lines %d–%d", start, end)
	}
	return fmt.Sprintf("line %d", start)
}
