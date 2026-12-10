package app

import (
	"cmp"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) applyTypedSetting(now time.Time, ev core.TypedSettingRequested) {
	ch := ev.Change
	before := a.lastChangeID(ch)
	restore := a.actAs(changeBy{by: core.SetByTyping, why: ev.Sentence})
	err := a.writeSettingChange(now, ch)
	restore()
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't change " + cmp.Or(ch.Label, ch.Key), Body: sentenceCap(fullStop(said.Of(err))), Until: now.Add(refusedFor)}})
		return
	}
	out := a.changeOut(ch, before)
	if out == nil {
		return
	}
	a.apply(now, core.NoteTypedSetting{Sentence: ev.Sentence, IDs: []core.ID{core.ID(out[core.ChangeOutHistory])}, Before: ch.OldLabel, After: ch.ValueLabel})
}
