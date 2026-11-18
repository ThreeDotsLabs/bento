package uiview

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func WroteShows(card core.ApprovalCard) bool {
	return card.Open() && !card.UserWrote.IsZero() && !card.Revising()
}

const stillRevisingAfter = 10 * time.Second

func StagedSoFar(card core.ApprovalCard, now time.Time) string {
	titles := make([]string, 0, len(card.Next))
	for _, it := range card.Next {
		titles = append(titles, it.Title)
	}
	s := "Staged so far: " + strings.Join(titles, ", ")
	if len(titles) == 0 {
		s = "Nothing staged yet"
	}
	if d := now.Sub(card.RevisingSince); d >= stillRevisingAfter {
		s += " · " + strconv.Itoa(int(d/time.Second)) + " s · Discard ends it"
	}
	return s
}

func RevisingWake(card core.ApprovalCard, now time.Time) time.Time {
	d := now.Sub(card.RevisingSince)
	if d < stillRevisingAfter {
		return card.RevisingSince.Add(stillRevisingAfter)
	}
	return now.Add(time.Second - d%time.Second)
}

type MomentsOf struct {
	Compare   widget.Clickable
	Comparing bool
	Restore   map[core.ID]*widget.Clickable
	Undo      widget.Clickable
}

func (m *MomentsOf) RestoreOf(id core.ID) *widget.Clickable {
	if m.Restore == nil {
		m.Restore = map[core.ID]*widget.Clickable{}
	}
	c, ok := m.Restore[id]
	if !ok {
		c = &widget.Clickable{}
		m.Restore[id] = c
	}
	return c
}
