package codeview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const islandContext = 3

type threadPlace struct {
	side       core.ThreadSide
	start, end int
	outdated   bool
}

type threadPlaces struct {
	threads   []core.Thread
	sig       string
	at        []threadPlace
	gen       int
	rowsKey   string
	rowsGen   int
	rows      map[int][]int
	islands   map[int][][2]int
	islandGen int
}

func (v *DiffPane) syncPlaces(u *CodeView, wt core.ID, sel string, d gitdiff.FileDiff, rendered bool) {
	p := &v.places
	ctx := v.contextKey()
	p.threads = u.ThreadsFor(wt, ctx, sel)
	if len(p.threads) == 0 {
		if p.sig != "" {
			p.sig, p.at, p.rows = "", nil, nil
			p.gen++
			p.setIslands(nil)
		}
		return
	}
	editing := v.Edit.ready() && !rendered
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%d\x00%t\x00%d\x00%t\x00%d\x00%s", wt, sel, ctx.Kind, ctx.PR, v.TextOK, len(v.Text), rendered, len(v.Md.oldText), hunkKey(d))
	for _, t := range p.threads {
		fmt.Fprintf(&b, "\x00%s:%d:%d:%s", t.ID, t.Start, t.End, t.Side)
	}
	if sig := b.String(); sig != p.sig || editing {
		p.sig = sig
		p.place(v, d, ctx, editing, rendered)
	}
}

func (p *threadPlaces) place(v *DiffPane, d gitdiff.FileDiff, ctx core.ThreadContext, editing, rendered bool) {
	var sides [2][]core.NumberedLine
	var have [2]bool
	lines := func(side core.ThreadSide) []core.NumberedLine {
		i := sideIndex(side)
		if !have[i] {
			have[i] = true
			sides[i] = v.sideText(d, side, rendered)
		}
		return sides[i]
	}
	at := make([]threadPlace, len(p.threads))
	var islands map[int][][2]int
	for i, t := range p.threads {
		span := t.End - t.Start
		pl := threadPlace{}
		if editing && t.Side != core.SideOld {
			if et, ok := v.Edit.St.threads[t.ID]; ok && !et.outdated {
				if first, last, ok := v.Edit.St.threadLines(t.ID); ok {
					pl = threadPlace{side: core.SideNew, start: first + 1, end: last + 1}
				}
			}
		}
		other := core.SideOld
		if t.Side == core.SideOld {
			other = core.SideNew
		}
		for _, side := range []core.ThreadSide{t.Side, other} {
			if pl.side != "" {
				break
			}
			if start, ok := core.PlaceThread(lines(side), t); ok {
				pl = threadPlace{side: side, start: start, end: start + span}
			}
		}
		if pl.side == "" && (t.Context.Same(ctx) || ctx.Kind == core.ContextChanges && t.Context.Kind == core.ContextFile) {
			pl = threadPlace{side: t.Side, start: t.Start, end: t.End, outdated: true}
		}
		at[i] = pl
		if pl.side == core.SideNew && !pl.outdated && v.TextOK && !rendered {
			if g, i, ok := gapWith(d, pl.end, len(v.Text)); ok {
				if islands == nil {
					islands = map[int][][2]int{}
				}
				islands[i] = append(islands[i], [2]int{max(g.start, pl.start-islandContext), min(g.end, pl.end+islandContext)})
			}
		}
	}
	if !slices.Equal(at, p.at) {
		p.at = at
		p.gen++
	}
	p.setIslands(islands)
}

func (p *threadPlaces) setIslands(islands map[int][][2]int) {
	same := len(islands) == len(p.islands)
	for i, spans := range islands {
		same = same && slices.Equal(spans, p.islands[i])
	}
	if !same {
		p.islands = islands
		p.islandGen++
	}
}

func gapWith(d gitdiff.FileDiff, no, total int) (gap, int, bool) {
	for i := 0; i <= len(d.Hunks); i++ {
		if g := gapOf(d, i, total); no >= g.start && no <= g.end {
			return g, i, true
		}
	}
	return gap{}, 0, false
}

func (v *DiffPane) sideText(d gitdiff.FileDiff, side core.ThreadSide, rendered bool) []core.NumberedLine {
	var whole []string
	switch {
	case side != core.SideOld && v.TextOK:
		whole = v.Text
	case side == core.SideOld && rendered && len(v.Md.oldText) > 0:
		whole = v.Md.oldText
	}
	if whole != nil {
		out := make([]core.NumberedLine, len(whole))
		for i, s := range whole {
			out[i] = core.NumberedLine{No: i + 1, Text: s}
		}
		return out
	}
	var out []core.NumberedLine
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			switch {
			case side == core.SideOld && l.Kind != gitdiff.AddedLine:
				out = append(out, core.NumberedLine{No: l.OldNo, Text: l.Text})
			case side != core.SideOld && l.Kind != gitdiff.Removed:
				out = append(out, core.NumberedLine{No: l.NewNo, Text: l.Text})
			}
		}
	}
	return out
}

func (p *threadPlaces) placedThread(i int) core.Thread {
	t := p.threads[i]
	t.Start, t.End, t.Side, t.Outdated = p.at[i].start, p.at[i].end, p.at[i].side, p.at[i].outdated
	return t
}

func (p *threadPlaces) placeOf(id core.ID) (threadPlace, bool) {
	for i, t := range p.threads {
		if t.ID == id && i < len(p.at) && p.at[i].side != "" {
			return p.at[i], true
		}
	}
	return threadPlace{}, false
}

func (v *DiffPane) rowThreads() {
	p := &v.places
	if p.rowsKey == v.key && p.rowsGen == p.gen && p.rows != nil {
		return
	}
	p.rowsKey, p.rowsGen = v.key, p.gen
	type target struct {
		old bool
		no  int
	}
	need := map[target][]int{}
	for i, pl := range p.at {
		if pl.side != "" {
			k := target{pl.side == core.SideOld, pl.end}
			need[k] = append(need[k], i)
		}
	}
	p.rows = map[int][]int{}
	if len(need) == 0 {
		return
	}
	for i, r := range v.Rows {
		if r.Kind != DiffLine {
			continue
		}
		if _, no := r.LineOn(core.SideOld, v.Unified); no != 0 {
			p.rows[i] = append(p.rows[i], need[target{true, no}]...)
		}
		if _, no := r.LineOn(core.SideNew, v.Unified); no != 0 {
			p.rows[i] = append(p.rows[i], need[target{false, no}]...)
		}
		if len(p.rows[i]) == 0 {
			delete(p.rows, i)
		}
	}
}

func (v *DiffPane) threadsUnder(i int) []core.Thread {
	p := &v.places
	if len(p.threads) == 0 || len(p.at) != len(p.threads) {
		return nil
	}
	v.rowThreads()
	idx := p.rows[i]
	if len(idx) == 0 {
		return nil
	}
	out := make([]core.Thread, len(idx))
	for j, k := range idx {
		out[j] = p.placedThread(k)
	}
	return out
}
