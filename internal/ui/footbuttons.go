package ui

import (
	"cmp"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) CardFootButtons(card core.ApprovalCard, w *shipview.CardWidgets, batch int, newer core.ApprovalCard, now time.Time) []uiview.FootButton {
	behind := newer.ID != ""
	noting := u.NoteHere(card, "card")
	held := ""
	if behind {
		held = uiview.ShowFirst(newer)
	}
	var out []uiview.FootButton
	switch {
	case noting:
	case behind:
		if !card.Posts() {
			out = append(out, uiview.FootButton{Name: "revise", Label: "Revise…", Why: held, Click: &w.Revise})
		}
	case card.Revising() || !u.ReviseIsNote(card):
	case card.IsShip() && u.SendBackShows(card):
		out = append(out, uiview.FootButton{Name: "send-back", Label: "Revise…", Click: &w.SendBack, Do: func() { u.OpenSendBack(card) }})
	default:
		out = append(out, uiview.FootButton{Name: "revise", Label: "Revise…", Click: &w.Revise, Do: func() { u.reviseFromAsk(card) }})
	}
	if u.ConfigureCard(card) && !noting {
		out = append(out, uiview.FootButton{Name: "review-settings", Label: "Review in Settings…", Why: held, Click: &w.Proposal.Review, Do: func() { u.ReviewInSettings(card) }})
	}
	if u.ToolCardOpens(card) && !noting {
		out = append(out, uiview.FootButton{Name: "open-in-settings", Label: settingsview.OpenToolLabel, Why: held, Click: &w.OpenTool, Do: func() { u.OpenToolInSettings(card) }})
	}
	discard := uiview.FootButton{Name: "reject", Label: "Discard", Why: held, Click: &w.Reject, Do: func() {
		u.sink.Push(core.RejectCard{CardID: card.ID, At: now})
	}}
	approveWhy := uiview.UpperFirst(cmp.Or(shipview.BlockerWords(card), u.GitHubRefusesWhy(card), u.ShipSignInWaits(card)))
	if !behind && !noting {
		if b, ok := u.ShipSignInButton(card); ok {
			out = append(out, b)
		}
	}
	if behind {
		approveWhy = held
	} else if card.HasFeedbackRow() && !u.feedbackSignedIn() {
		approveWhy = core.FeedbackSignInFirst
		out = append(out, uiview.FootButton{Name: uiview.FeedbackSignInName, Label: core.GitHubSignInLabel, Do: u.StartLogin})
	} else if card.HasFeedbackRow() && u.state.FeedbackWaits() {
		approveWhy = core.FeedbackReviewOff
	}
	_, handOnly := card.HandRows()
	row, handFoot := uiview.HandInFoot(card)
	open := func(primary bool) uiview.FootButton {
		return uiview.FootButton{Name: uiview.HandOpenName, Label: uiview.HandOpenLabel, Why: held, Primary: primary, Chord: primary, Click: &w.HandOpen, Do: func() {
			u.OpenAskedWorktree(card, row)
		}}
	}
	if batch > 0 {
		threads, _ := u.CardBatch(card)
		if !handOnly {
			out = append(out, uiview.FootButton{Name: "approve", Label: "Approve As It Is", Why: approveWhy, Approves: true, Click: &w.Approve})
		}
		out = append(out, discard)
		if handFoot {
			out = append(out, open(false))
		}
		out = append(out,
			uiview.FootButton{Name: "send", Label: uiview.SendLabelOf(batch, u.CardCallee(card)), Why: held, Primary: !noting, Chord: !behind, Click: &w.Send, Do: func() {
				u.sink.Push(core.ReviseCard{CardID: card.ID, Threads: threads, At: now})
			}})
		return out
	}
	switch {
	case handFoot:
		return append(out, discard, open(!noting))
	case handOnly:
		return append(out, discard)
	}
	return append(out, discard, uiview.FootButton{Name: "approve", Label: u.LiveCard(card).ActionLabel(), Why: approveWhy, Primary: !noting, Approves: true, Chord: true, Click: &w.Approve})
}

func (u *UI) ShipFootButtons(c *shipview.ShipCtx, why string) []uiview.FootButton {
	card, w := c.Card, u.CardWidgets(c.Card.ID)
	held := ""
	if c.Behind {
		held = why
	}
	primary := !u.ShipNoting(c)
	out := []uiview.FootButton{}
	if c.Batch > 0 {
		out = append(out, uiview.FootButton{Name: "approve", Label: "Approve As It Is", Why: why, Approves: true, Click: &c.St.AsIs})
	}
	if card.CannotNow() {
		wt := card.ShipFor()
		if page := ssoPage(card); page != "" && u.pulls != nil {
			out = append(out, uiview.FootButton{Name: "sso", Label: ssoLabel, Click: &c.St.SSO, Do: func() { u.pulls.OpenURL(page) }})
		}
		if !u.state.ShipDrafting(wt) {
			out = append(out, uiview.FootButton{Name: "look-again", Label: "Retry", Click: &c.St.LookAgain, Do: func() {
				u.sink.Push(core.ShipWorktree{WorktreeID: wt})
			}})
		}
	}
	out = append(out, uiview.FootButton{Name: "reject", Label: "Discard", Why: held, Click: &c.St.Reject, Do: func() {
		u.sink.Push(core.RejectCard{CardID: card.ID, At: c.Now})
	}})
	if !c.Behind && u.SendBackShows(card) {
		out = append(out, uiview.FootButton{Name: "send-back", Label: shipview.SendBackLabel(c.Callee), Tip: shipview.SendBackTip(c.Callee), Click: &w.SendBack, Do: func() {
			u.OpenSendBack(card)
		}})
	}
	if c.Batch > 0 {
		return append(out, uiview.FootButton{Name: "send", Label: uiview.SendLabelOf(c.Batch, c.Callee), Primary: primary, Chord: true, Click: &w.Send, Do: func() { u.ShipSendBack(c) }})
	}
	return append(out, uiview.FootButton{Name: "approve", Label: u.LiveCard(card).ActionLabel(), Why: why, Primary: primary, Approves: true, Chord: true, Click: &w.Approve})
}

func (u *UI) askFootActions(card core.ApprovalCard, foot []uiview.FootButton, review uiview.StripAction) []uiview.StripAction {
	id := "card:" + string(card.Caller)
	var out []uiview.StripAction
	for _, b := range foot {
		if b.Approves {
			continue
		}
		a := uiview.StripAction{Id: id + ":" + b.Name, Label: b.Label, Tip: b.Tip, Off: b.Why, Do: b.Do}
		if b.Name == "send-back" {
			a.Keeps = true
		}
		out = append(out, a)
	}
	return append(out, review)
}

func (u *UI) shipAskCtx(card core.ApprovalCard, now time.Time) *shipview.ShipCtx {
	c := &shipview.ShipCtx{Card: card, St: u.ShipOf(card.ID), Callee: u.CardCallee(card), Now: now}
	c.Threads, c.Batch = u.CardBatch(card)
	if core.IsShipCaller(card.Caller) {
		c.Threads, c.Batch, c.Callee = nil, 0, ""
	}
	return c
}

func (u *UI) reviseFromAsk(card core.ApprovalCard) {
	u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: true})
	u.cardNoteComposer(card)
	u.WakeAt(u.now)
}

const ssoLabel = "Authorise on GitHub ↗"

func ssoPage(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if it.CannotNow && it.Way == core.StopWaySSO {
			return it.SSOPage()
		}
	}
	return ""
}
