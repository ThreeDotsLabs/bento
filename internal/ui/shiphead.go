package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) stepNumber(gtx layout.Context, n int, ink colour) layout.Dimensions {
	px := gtx.Dp(17)
	size := image.Pt(px, px)
	u.strokes.ellipse(gtx, size, float32(gtx.Dp(1)), ink)
	ngtx := gtx
	ngtx.Constraints = layout.Exact(size)
	id := "ordinal:step"
	if n < len(ordinalIDs) {
		id = ordinalIDs[n]
	}
	layout.Center.Layout(ngtx, labelledBox(id, u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, itoa(n)).Layout))
	return layout.Dimensions{Size: size, Baseline: px / 4}
}

var ordinalIDs = [...]string{"ordinal:0", "ordinal:1", "ordinal:2", "ordinal:3", "ordinal:4", "ordinal:5", "ordinal:6", "ordinal:7", "ordinal:8", "ordinal:9"}

func (u *UI) shipCheckedLine(gtx layout.Context, c *shipCtx) layout.Dimensions {
	if c.card.Stale == "" && strings.HasSuffix(shipChecked(c), "nothing moved") {
		return layout.Dimensions{}
	}
	ink := theme.TextDim
	if c.card.Stale != "" {
		ink = theme.Batch
	}
	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, ink, shipChecked(c))
				l.MaxLines = 2
				return u.area("ship:checked", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.card.Stale == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &c.st.readAgain, "ship:read-again", "Read Again", theme.TextSizeNote)
				})
			}),
		)
	})
}

func (u *UI) shipMoved(gtx layout.Context, c *shipCtx) layout.Dimensions {
	if !c.card.Open() {
		return layout.Dimensions{}
	}
	newer := 0
	if c.wt.Changes.From == c.card.ID {
		newer = len(c.wt.Changes.NewerOnDisk())
	}
	exited := u.callerExited(c.card)
	working := c.hasAg && worksOnSomethingElse(c.ag) && !exited
	rolled := c.card.ShipRolledBackOf()
	if newer == 0 && !working && !exited && len(rolled) == 0 {
		return layout.Dimensions{}
	}
	rows := make([]layout.FlexChild, 0, 3+len(rolled))
	if exited {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, c.callee+" exited · approving still runs the steps here, and "+c.callee+" hears how they went when it is back")
				l.MaxLines = 2
				return u.area("ship:caller-exited", l.Layout)(gtx)
			})
		}))
	}
	if newer > 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:newer", plural(newer, "file is", "files are")+" newer on disk than what you reviewed", &c.st.takeNewer, "ship:take-newer", "Take Newer")
			})
		}))
	}
	for _, r := range rolled {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:rolled-back:"+r.Path, rolledBackWords(c, r), nil, "", "")
			})
		}))
	}
	if working {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:working", c.callee+" is working: files may change", nil, "", "")
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) shipNews(gtx layout.Context, c *shipCtx) layout.Dimensions {
	card := c.card
	n := max(card.Proposal, 1)
	line := c.st.newsLine(card)
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, line)
				l.MaxLines = 2
				return u.area("ship:news", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !shipHasWas(card) {
					return layout.Dimensions{}
				}
				label := fmt.Sprintf("Compare with Proposal %d", n-1)
				if c.st.comparing {
					label = "Hide the Comparison"
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &c.st.compare, "ship:compare", label, theme.TextSizeNote)
				})
			}),
		)
	})}
	if c.st.comparing && shipHasWas(card) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipCompare(gtx, c) })
		}))
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (st *shipState) newsLine(card core.ApprovalCard) string {
	ch := &st.changed
	if ch.newsFor == card.Proposal && ch.newsCard == card.ID && ch.news != "" {
		return ch.news
	}
	n := max(card.Proposal, 1)
	var line string
	switch {
	case len(card.Changed) > 0 && card.AfterUser == core.AfterMessage:
		line = "After your message: " + shipChangedWords(card)
	case len(card.Changed) > 0 && card.AfterUser == core.AfterRevise:
		line = "After your note: " + shipChangedWords(card)
	case len(card.Changed) > 0:
		line = fmt.Sprintf("Changed since proposal %d: %s", n-1, shipChangedWords(card))
	default:
		line = fmt.Sprintf("The same as proposal %d", n-1)
	}
	ch.newsFor, ch.newsCard, ch.news = card.Proposal, card.ID, line
	return line
}

func (u *UI) callerExited(card core.ApprovalCard) bool {
	if core.IsShipCaller(card.Caller) {
		return false
	}
	t := u.shells(card.Caller)
	if t == nil {
		return false
	}
	_, exited := t.ExitCode()
	return exited
}

const shipHeadInset unit.Dp = 28

func rolledBackWords(c *shipCtx, r core.RolledBack) string {
	if core.IsShipCaller(c.card.Caller) {
		return r.Words()
	}
	return r.Words() + " · " + c.callee + " hears it with your decision"
}

func (u *UI) shipCallerSaid(gtx layout.Context, c *shipCtx) layout.Dimensions {
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, u.callerSaidWords(c.card))
		l.MaxLines = 3
		return u.area("ship:caller-said", l.Layout)(gtx)
	})
}
