package settingsview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func (w *settingsWin) noteSpaceBase(id core.ID, s *spacesettings.Space) {
	if w.Base == nil {
		w.Base = map[core.ID]*spacesettings.Space{}
	}
	if _, ok := w.Base[id]; !ok {
		w.Base[id] = s
	}
}
