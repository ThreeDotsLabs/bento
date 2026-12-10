package shipview

import (
	"fmt"
	"image"
	"path"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const StepNumberSide unit.Dp = 18

func (u *ShipView) StepNumber(gtx layout.Context, n int, ink kit.Colour) layout.Dimensions {
	id := "ordinal:step"
	if n < len(ordinalIDs) {
		id = ordinalIDs[n]
	}
	px := gtx.Dp(StepNumberSide)
	size := image.Pt(px, px)
	u.Strokes.Ellipse(gtx, size, float32(max(1, gtx.Dp(1))), ink)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: size}
	rec := op.Record(gtx.Ops)
	d := kit.LabelledBox(id, u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, uiview.Itoa(n)).Layout)(lgtx)
	call := rec.Stop()
	off := f32.Pt(float32(px-d.Size.X)/2, float32(px-d.Size.Y)/2)
	st := op.Affine(f32.Affine2D{}.Offset(off)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: size, Baseline: px / 4}
}

var ordinalIDs = [...]string{"ordinal:0", "ordinal:1", "ordinal:2", "ordinal:3", "ordinal:4", "ordinal:5", "ordinal:6", "ordinal:7", "ordinal:8", "ordinal:9"}

func (u *ShipView) shipCheckedLine(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	if c.Card.Stale == "" && strings.HasSuffix(shipChecked(c), "nothing moved") {
		return layout.Dimensions{}
	}
	ink := theme.TextDim
	if c.Card.Stale != "" {
		ink = theme.Batch
	}
	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, shipChecked(c))
				l.MaxLines = 2
				return u.Area("ship:checked", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.Card.Stale == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &c.St.readAgain, "ship:read-again", "Read Again", theme.TextSizeNote)
				})
			}),
		)
	})
}

func (u *ShipView) shipMoved(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	if !c.Card.Open() {
		return layout.Dimensions{}
	}
	newer := 0
	if c.Wt.Changes.From == c.Card.ID {
		newer = len(c.Wt.Changes.NewerOnDisk())
	}
	exited := u.callerExited(c.Card)
	working := c.hasAg && worksOnSomethingElse(c.ag) && !exited
	rolled := c.Card.ShipRolledBackOf()
	changed := len(c.Card.ChangedAfter) > 0
	if newer == 0 && !working && !exited && len(rolled) == 0 && !changed {
		return layout.Dimensions{}
	}
	rows := make([]layout.FlexChild, 0, 4+len(rolled))
	if changed {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipChangedAfter(gtx, c) })
		}))
	}
	if exited {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, c.Callee+" exited · approving still runs the steps here, and "+c.Callee+" hears how they went when it is back")
				l.MaxLines = 2
				return u.Area("ship:caller-exited", l.Layout)(gtx)
			})
		}))
	}
	if newer > 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:newer", kit.Plural(newer, "file is", "files are")+" newer on disk than what you reviewed", &c.St.takeNewer, "ship:take-newer", "Take Newer")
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
				return u.shipAmber(gtx, "ship:working", c.Callee+" is working: files may change", nil, "", "")
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) shipChangedAfter(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	return u.shipAmber(gtx, "ship:changed-after", ChangedAfterLine(c.Card), nil, "", "")
}

func ChangedAfterLine(card core.ApprovalCard) string {
	names := make([]string, 0, 3)
	for _, n := range card.ChangedAfter[:min(len(card.ChangedAfter), 3)] {
		names = append(names, path.Base(n))
	}
	what := ""
	switch rest := len(card.ChangedAfter) - len(names); {
	case rest > 0:
		what = strings.Join(names, ", ") + " and " + uiview.Itoa(rest) + " more"
	case len(names) > 1:
		what = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	default:
		what = strings.Join(names, "")
	}
	return fmt.Sprintf("%s changed after proposal %d: %s", what, max(card.Proposal, 1), notInShip(card))
}

func notInShip(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if it.Off || it.Step == nil {
			continue
		}
		if it.Kind == core.KindCommit {
			return "not in the commit it proposes"
		}
	}
	for _, it := range card.Items {
		if it.Off || it.Step == nil || it.Kind != core.KindPush {
			continue
		}
		for _, cm := range it.Step.Commits {
			if !cm.Pushed {
				return "not in " + cm.Short
			}
		}
	}
	return "not in this ship"
}

func (u *ShipView) shipNews(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	card := c.Card
	n := max(card.Proposal, 1)
	line := c.St.newsLine(card)
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, line)
				l.MaxLines = 2
				words := gtx
				words.Constraints.Min.X = 0
				dims := u.Area("ship:news", l.Layout)(words)
				dims.Size.X = max(dims.Size.X, gtx.Constraints.Min.X)
				return dims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !shipHasWas(card) {
					return layout.Dimensions{}
				}
				label := fmt.Sprintf("Compare with Proposal %d", n-1)
				if c.St.comparing {
					label = "Hide the Comparison"
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &c.St.compare, "ship:compare", label, theme.TextSizeNote)
				})
			}),
		)
	})}
	if c.St.comparing && shipHasWas(card) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipCompare(gtx, c) })
		}))
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (st *ShipState) newsLine(card core.ApprovalCard) string {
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

func (u *ShipView) callerExited(card core.ApprovalCard) bool {
	if core.IsShipCaller(card.Caller) {
		return false
	}
	t := u.Shells()(card.Caller)
	if t == nil {
		return false
	}
	_, exited := t.ExitCode()
	return exited
}

const shipHeadInset unit.Dp = 28

func rolledBackWords(c *ShipCtx, r core.RolledBack) string {
	if core.IsShipCaller(c.Card.Caller) {
		return r.Words()
	}
	return r.Words() + " · " + c.Callee + " hears it with your decision"
}

func (u *ShipView) shipCallerSaid(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, u.CallerSaidWords(c.Card))
		l.MaxLines = 3
		return u.Area("ship:caller-said", l.Layout)(gtx)
	})
}
