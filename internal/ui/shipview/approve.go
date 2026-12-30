package shipview

import "github.com/ThreeDotsLabs/bento/internal/core"

func (u *ShipView) ApproveCard(cmd core.ApproveCard) bool {
	if card, ok := u.State().Card(cmd.CardID); ok {
		if p := u.ShipEditWaits(card); p != "" {
			u.SayEditWaits(p)
			return false
		}
		if it, ok := u.signInStep(card); ok {
			u.saySignInWaits(card, it)
			return false
		}
	}
	u.Sink().Push(cmd)
	return true
}
