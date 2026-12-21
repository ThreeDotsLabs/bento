package ui

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/keyslist"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) keysHereRows() ([]keyslist.Row, keyPlace) {
	place := u.line.place
	spec, ok := keyPlaces[place]
	if !ok || spec.none != "" {
		return nil, place
	}
	km := u.Km()
	var keys []keyslist.HereKey
	entries := hereEntries(spec.entriesNow(u))
	for i := range entries {
		e := &entries[i]
		k := keyslist.HereKey{Entry: e.id, Label: e.name, Action: e.action, Lit: e.isLit(u)}
		switch {
		case e.says != nil:
			continue
		case e.typed:
			k.Caps = []keyslist.Cap{{Text: "A"}, {Text: "…", Dots: true}, {Text: "Z"}}
		case e.action != "":
			if actionKeyWords(km, e.action) == "" {
				if e.hereOnly {
					continue
				}
			} else {
				k.Caps = keyslist.ChordCaps(km, km.Chord(e.action))
			}
		default:
			for _, n := range e.keys {
				k.Caps = append(k.Caps, keyslist.Cap{Text: strings.TrimSpace(lineKeyWord(n))})
			}
		}
		if e.wordOf != nil && e.action == "" {
			k.Label = e.wordOf(u)
		}
		keys = append(keys, k)
	}
	return keyslist.Here(spec.title(u), keys), place
}

func hereEntries(entries []lineEntry) []lineEntry {
	var out []lineEntry
	for _, e := range entries {
		if len(e.pair) > 0 {
			out = append(out, e.pair...)
			continue
		}
		out = append(out, e)
	}
	return out
}

func (u *UI) hereEntry(place keyPlace, id string) *lineEntry {
	spec := keyPlaces[place]
	entries := hereEntries(spec.entriesNow(u))
	for i := range entries {
		if entries[i].id == id {
			return &entries[i]
		}
	}
	return nil
}

func (u *UI) runHereRow(r keyslist.Row) bool {
	p := &u.popup
	e := u.hereEntry(p.keysPlace, r.HereKey)
	if e == nil || !e.isLit(u) {
		return false
	}
	u.dismissPopup()
	u.line.byKey = true
	if len(e.keys) > 1 || e.hereOnly {
		return true
	}
	u.line.pending = e
	return true
}

func (u *UI) keysHereFoot(r keyslist.Row) []kit.FootKey {
	e := u.hereEntry(u.popup.keysPlace, r.HereKey)
	switch {
	case e == nil:
		return []kit.FootKey{kit.FootEsc("Close")}
	case !e.isLit(u):
		return []kit.FootKey{kit.FootSays("Does nothing on this row"), kit.FootEsc("Close")}
	case len(e.keys) > 1 || e.hereOnly:
		return []kit.FootKey{
			kit.FootKeyOf("move", "Move", key.NameUpArrow, key.NameDownArrow),
			kit.FootKeyOf("return", "Back to "+keyPlaces[u.popup.keysPlace].title(u)+", where the key works", key.NameReturn),
			kit.FootEsc("Close"),
		}
	}
	return keysFootRun()
}

func (p *popupState) keysFirst() int {
	for i, h := range p.keysHits {
		if !h.Head {
			return i
		}
	}
	return 0
}

func (p *popupState) keysStep(at, step int) int {
	n := len(p.keysHits)
	if n == 0 {
		return 0
	}
	for range n {
		at = ((at+step)%n + n) % n
		if !p.keysHits[at].Head {
			return at
		}
	}
	return at
}

func (u *UI) keysHereHead(gtx layout.Context, place string) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RoomyRowHeight))
	gtx.Constraints = layout.Exact(size)
	return kit.LabelBox(gtx, "keys:here", func(gtx layout.Context) layout.Dimensions {
		return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: keysRowSide, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Here: ").Layout),
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, place).Layout),
				)
			})
		})
	})
}

func (u *UI) keysHereEnd(gtx layout.Context) {
	y := gtx.Dp(theme.RoomyRowHeight) - 1
	kit.FillRoundRectAt(gtx, image.Rect(gtx.Dp(keysRowSide), y, gtx.Constraints.Max.X-gtx.Dp(keysRowSide), y+1), theme.Border, 0)
}

func hereKey(e *lineEntry) key.Name {
	if len(e.keys) == 1 {
		return e.keys[0]
	}
	return ""
}
