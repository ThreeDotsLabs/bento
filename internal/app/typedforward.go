package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
)

func (a *App) forwardTyped(now time.Time, ev core.ForwardTypedRequested) {
	r := a.ForwardPort(ev.PaneID, ev.Port, ev.Address, ev.MacPort)
	if r.Cant != nil || !r.IsForwarded() {
		why := forward.NotForwardedWords
		if r.Cant != nil {
			why = forward.CantWords(*r.Cant, a.forwardHolderWords(r))
		}
		a.apply(now, core.TypedPortRefused{PaneID: ev.PaneID, Port: ev.Port, Why: why + "."})
		return
	}
	a.apply(now, core.TypedPortForwarded{PaneID: ev.PaneID, Port: ev.Port, At: forward.AddressWords(r.Address, r.MacPort), Sentence: ev.Sentence})
}
