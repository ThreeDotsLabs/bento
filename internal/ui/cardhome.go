package ui

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const proposalGuard = 400 * time.Millisecond

type homeKind uint8

const (
	homeColumn homeKind = iota
	homeSheet
	homeOverview
	homeShip
	homeOverviewShip
	homeKinds
)

func (k homeKind) holds() bool { return k != homeOverview && k != homeOverviewShip }

type cardHome struct {
	shown  int
	held   core.ApprovalCard
	last   core.ApprovalCard
	frame  uint64
	landed time.Time
	show   widget.Clickable
	list   widget.List
	morph  rowMorph
}

func (w *cardWidgets) home(k homeKind) *cardHome {
	h := &w.homes[k]
	h.list.Axis = layout.Vertical
	return h
}

func (u *UI) see(gtx layout.Context, h *cardHome, k homeKind, card core.ApprovalCard, auto bool) (shown, newer core.ApprovalCard) {
	onScreen := h.frame != 0 && (h.frame+1 == u.frameN || h.frame == u.frameN) && h.last.ID == card.ID
	if h.show.Clicked(gtx) && h.held.ID != "" && card.Open() {
		from := h.held
		h.held, h.shown, h.landed = core.ApprovalCard{}, card.Proposal, gtx.Now
		h.morph.land(u, gtx, from, card)
		u.wakeAt(gtx.Now)
	}
	switch {
	case !card.Open() || !onScreen || h.shown == 0:
		h.held, h.shown = core.ApprovalCard{}, card.Proposal
		if !onScreen || !card.Open() {
			h.morph.reset()
		}
	case card.Proposal > h.shown && h.held.ID == "":
		holds := k.holds() && card.Caller != core.CallerStart && !core.IsShipCaller(card.Caller)
		if !holds || auto && card.AfterUser != "" {
			from := h.last
			h.shown, h.landed = card.Proposal, gtx.Now
			h.morph.land(u, gtx, from, card)
		} else {
			h.held = h.last
			h.held.RevisingSince, h.held.Next = time.Time{}, nil
		}
	case card.Proposal < h.shown:
		h.shown = card.Proposal
	}
	h.frame = u.frameN
	u.cardDrawn(card.ID)
	if h.held.ID != "" {
		h.last = h.held
		return h.held, card
	}
	h.last = card
	return card, core.ApprovalCard{}
}

func (u *UI) guarded(h *cardHome, now time.Time) bool {
	if h.landed.IsZero() {
		return false
	}
	left := proposalGuard - now.Sub(h.landed)
	if left <= 0 {
		return false
	}
	u.wakeAt(now.Add(left))
	return true
}

func (u *UI) cardDeaf(card core.ApprovalCard, now time.Time) bool {
	w := u.cards[card.ID]
	if w == nil {
		return false
	}
	for k := range w.homes {
		h := &w.homes[k]
		if h.frame == 0 || h.frame+1 < u.frameN {
			continue
		}
		if h.held.ID != "" || u.guarded(h, now) {
			return true
		}
	}
	return false
}

func newerWords(newer core.ApprovalCard) string {
	text := "Proposal " + strconv.Itoa(newer.Proposal) + " arrived"
	if parts := changedParts(newer); len(parts) > 0 {
		return text + " · " + strings.Join(parts, " · ")
	}
	return text + " · nothing changed since " + strconv.Itoa(newer.Proposal-1)
}

func showFirst(newer core.ApprovalCard) string {
	return "Proposal " + strconv.Itoa(newer.Proposal) + " arrived: show it first"
}

func (u *UI) proposalBar(gtx layout.Context, id, showID string, newer core.ApprovalCard, show *widget.Clickable, side unit.Dp) layout.Dimensions {
	label := "Show Proposal " + strconv.Itoa(newer.Proposal)
	gtx.Constraints.Min.Y = 0
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.WarnTint)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: side, Right: side, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.info, 15, theme.Batch) }),
					hspace(theme.PadSmall+2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, newerWords(newer))
						l.MaxLines = 3
						return u.area(id, l.Layout)(gtx)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, show, showID, label, true)
					}),
				)
			})
		},
	)
}
